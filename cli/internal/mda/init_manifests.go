package mda

// Port of crates/mda/src/init/manifests.rs: dynamic package manifests for
// scaffolded projects.

// unpinnedPackageVersion is the managed-deepagents version a scaffold asks for
// when no launcher advertises one (MDA_RUNTIME_VERSION): the newest release.
// The Rust CLI always has a version, its package's own.
const unpinnedPackageVersion = "latest"

// packageJSON builds a minimal `package.json` for a TypeScript project named
// name.
func packageJSON(name string) string {
	version, known := PackageVersion()
	if !known {
		version = unpinnedPackageVersion
	}
	return `{
  "name": "` + name + `",
  "version": "0.0.0",
  "private": true,
  "type": "module",
  "description": "A Managed Deep Agent project.",
  "dependencies": {
` + PackageJSONEntries(4, version) + `
  },
  "devDependencies": {
    "@types/node": "^26.1.1"
  }
}
`
}

// pyprojectTOML builds a minimal `pyproject.toml` for a Python project named
// name.
func pyprojectTOML(name string) string {
	deps := `    "` + userRuntimePackage + `"`
	if version, known := PackageVersion(); known {
		deps = PyprojectEntries(4, version)
	}
	return `[project]
name = "` + name + `"
version = "0.0.0"
description = "A Managed Deep Agent project."
requires-python = ">=3.11"
dependencies = [
` + deps + `
]

[tool.mda]
python-version = "3.14"
`
}

// manifestContents is the manifest for language.
func manifestContents(name string, language Language) string {
	if language == Python {
		return pyprojectTOML(name)
	}
	return packageJSON(name)
}
