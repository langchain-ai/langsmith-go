package mda

// Port of crates/mda/src/compile/runtime.rs: vendoring the installed
// `managed-deepagents` runtime into the build output so the deployed app
// carries the exact runtime that matches the CLI.

import (
	"fmt"
	"os"
	"path/filepath"
)

// vendorRuntime copies the `managed-deepagents` runtime at source into the
// build output's `__runtime__/`. version is the runtime's package version,
// written into the vendored manifest.
func vendorRuntime(language Language, source, outDir, version string) error {
	target := filepath.Join(outDir, runtimeDir)
	if err := os.MkdirAll(target, 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", target, err)
	}
	if language == Python {
		return vendorPythonRuntime(source, target, version)
	}
	return vendorTypeScriptRuntime(source, target, version)
}

// vendorPythonRuntime copies the installed `managed_deepagents` package into
// `__runtime__/managed_deepagents/` and writes a pyproject.toml beside it, so
// the directory installs as the `managed-deepagents` distribution.
func vendorPythonRuntime(sourcePkg, target, version string) error {
	pkgDir := filepath.Join(target, "managed_deepagents")
	if err := os.MkdirAll(pkgDir, 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", pkgDir, err)
	}
	// Copy the full package tree so subpackages (e.g. `connectors/`) and
	// package data (e.g. `py.typed`) resolve in the vendored runtime. Skip
	// cache dirs and the platform-specific CLI binary bundled for local
	// installs.
	if err := copyPkgDirRecursive(sourcePkg, pkgDir); err != nil {
		return err
	}
	// Keep vendored dependencies aligned with packages/pypi/pyproject.toml.
	pyproject := "[project]\n" +
		"name = \"managed-deepagents\"\n" +
		"version = " + rustDebugString(version) + "\n" +
		"requires-python = \">=3.11\"\n" +
		"dependencies = [\n" +
		"\"pydantic>=2.7.4,<2.15\",\n" +
		"\"httpx>=0.28.1,<1\",\n" +
		"\"typing-extensions>=4.12.2,<5\",\n" +
		"\"deepagents>=0.7.45,<1\",\n" +
		"\"langchain>=1.4.6,<2\",\n" +
		"\"langchain-core>=1.9.0,<2\",\n" +
		"\"langgraph>=1.2.20,<2\",\n" +
		"\"langgraph-prebuilt>=1.1.1,<2\",\n" +
		"\"langgraph-sdk>=0.4.14,<0.5\",\n" +
		"]\n" +
		"\n" +
		"[build-system]\n" +
		"requires = [\"setuptools>=61\"]\n" +
		"build-backend = \"setuptools.build_meta\"\n"
	if _, err := writeIfChanged(filepath.Join(target, "pyproject.toml"), []byte(pyproject)); err != nil {
		return fmt.Errorf("failed to write vendored pyproject.toml: %w", err)
	}
	return nil
}

// copyPkgDirRecursive copies a Python package tree, leaving out bytecode
// caches and the bundled CLI binaries.
func copyPkgDirRecursive(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", src, err)
	}
	for _, entry := range entries {
		name := entry.Name()
		path := filepath.Join(src, name)
		info, err := os.Stat(path)
		if err == nil && info.IsDir() {
			if name == "__pycache__" || name == "_binaries" {
				continue
			}
			sub := filepath.Join(dst, name)
			if err := os.MkdirAll(sub, 0o755); err != nil {
				return fmt.Errorf("failed to create %s: %w", sub, err)
			}
			if err := copyPkgDirRecursive(path, sub); err != nil {
				return err
			}
			continue
		}
		if filepath.Ext(name) == ".pyc" {
			continue
		}
		if err := copyFileIfChanged(path, filepath.Join(dst, name)); err != nil {
			return err
		}
	}
	return nil
}

// vendorTypeScriptRuntime copies the runtime files (the package's `dist/`
// contents) into `__runtime__/` and writes a minimal package.json so the
// directory is a valid npm workspace package named `managed-deepagents`.
func vendorTypeScriptRuntime(sourceDist, target, version string) error {
	if err := copyDirRecursive(sourceDist, target); err != nil {
		return err
	}
	// Keep subpath exports aligned with packages/npm/package.json so the
	// runtime barrel (`managed-deepagents/runtime`, …) resolves from the
	// vendored copy.
	exports := NewOrderedObject()
	exports.Set(".", "./index.js")
	exports.Set("./runtime", "./runtime/index.js")
	pkg := NewOrderedObject()
	pkg.Set("name", "managed-deepagents")
	pkg.Set("version", version)
	pkg.Set("type", "module")
	pkg.Set("main", "./index.js")
	pkg.Set("exports", exports)
	out, err := serdeJSONPretty(pkg)
	if err != nil {
		return fmt.Errorf("failed to serialize vendored package.json: %w", err)
	}
	if _, err := writeIfChanged(filepath.Join(target, "package.json"), []byte(out+"\n")); err != nil {
		return fmt.Errorf("failed to write vendored package.json: %w", err)
	}
	return nil
}

// copyDirRecursive copies the files and directories under src into dst,
// following symlinks.
func copyDirRecursive(src, dst string) error {
	entries, err := os.ReadDir(src)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", src, err)
	}
	for _, entry := range entries {
		path := filepath.Join(src, entry.Name())
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		switch {
		case info.Mode().IsRegular():
			if err := copyFileIfChanged(path, filepath.Join(dst, entry.Name())); err != nil {
				return err
			}
		case info.IsDir():
			sub := filepath.Join(dst, entry.Name())
			if err := os.MkdirAll(sub, 0o755); err != nil {
				return fmt.Errorf("failed to create %s: %w", sub, err)
			}
			if err := copyDirRecursive(path, sub); err != nil {
				return err
			}
		}
	}
	return nil
}

// copyFileIfChanged copies src onto dst without touching mtime when the bytes
// already match. A `mda dev` refresh re-vendors the whole runtime tree;
// rewriting files that did not change would wake the LangGraph watcher and
// restart the worker a second time for every source edit.
func copyFileIfChanged(src, dst string) error {
	contents, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", src, err)
	}
	if _, err := writeIfChanged(dst, contents); err != nil {
		return fmt.Errorf("failed to copy %s: %w", src, err)
	}
	return syncFilePermissions(src, dst)
}
