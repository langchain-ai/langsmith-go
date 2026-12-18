package agentserver

// Port of langgraph_cli/archive.py: the tarball of project source a remote
// build is given.

import (
	"archive/tar"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

const (
	archiveWarnSize = 50 * 1024 * 1024
	archiveMaxSize  = 200 * 1024 * 1024
)

// sourceArchive is a .tar.gz of the project in a temporary directory.
type sourceArchive struct {
	Path string
	Size int64
	// ConfigRel is the langgraph.json's path inside the archive.
	ConfigRel string
	dir       string
}

// Remove deletes the archive and its directory.
func (a *sourceArchive) Remove() {
	if a != nil && a.dir != "" {
		_ = os.RemoveAll(a.dir)
	}
}

// addArchiveDirectory adds the regular files under sourceDir to the tarball,
// below prefix when it is not empty, leaving out what the ignore spec
// matches. Symbolic links are left out, as are directories themselves.
func addArchiveDirectory(out *tar.Writer, sourceDir, prefix string, ignore *gitWildMatchSpec, names map[string]bool) error {
	var walk func(dir, rel string) error
	walk = func(dir, rel string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		var dirs []string
		for _, entry := range entries {
			relPath := entry.Name()
			if rel != "" {
				relPath = rel + "/" + entry.Name()
			}
			// A link to a directory is not entered, and a link to a file is
			// not archived.
			if entry.Type()&os.ModeSymlink != 0 {
				continue
			}
			if entry.IsDir() {
				if !ignore.matchFile(relPath + "/") {
					dirs = append(dirs, entry.Name())
				}
				continue
			}
			if ignore.matchFile(relPath) || !entry.Type().IsRegular() {
				continue
			}
			arcname := relPath
			if prefix != "" {
				arcname = prefix + "/" + relPath
			}
			if slices.Contains(strings.Split(arcname, "/"), "..") {
				continue
			}
			if err := addArchiveFile(out, filepath.Join(dir, entry.Name()), arcname); err != nil {
				return err
			}
			names[arcname] = true
		}
		for _, name := range dirs {
			next := name
			if rel != "" {
				next = rel + "/" + name
			}
			if err := walk(filepath.Join(dir, name), next); err != nil {
				return err
			}
		}
		return nil
	}
	return walk(sourceDir, "")
}

func addArchiveFile(out *tar.Writer, path, arcname string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	header.Name = arcname
	if err := out.WriteHeader(header); err != nil {
		return err
	}
	_, err = io.CopyN(out, file, info.Size())
	return err
}

// commonPath is os.path.commonpath for two absolute paths.
func commonPath(a, b string) string {
	aParts := strings.Split(filepath.ToSlash(a), "/")
	bParts := strings.Split(filepath.ToSlash(b), "/")
	n := 0
	for n < len(aParts) && n < len(bParts) && aParts[n] == bParts[n] {
		n++
	}
	common := strings.Join(aParts[:n], "/")
	if common == "" && strings.HasPrefix(filepath.ToSlash(a), "/") {
		common = "/"
	}
	return filepath.FromSlash(common)
}

// createArchive archives the langgraph.json's directory and every local
// dependency outside it (the monorepo case). Paths in the archive are
// relative to the common ancestor of those directories, so a reference such
// as `../shared-lib` still resolves after extraction. warn receives a note
// about a large archive. The caller removes the archive.
func createArchive(configPath string, config *Object, warn func(string)) (*sourceArchive, error) {
	configPath = resolvePath(configPath)
	contextDir := filepath.Dir(configPath)

	dependencies, err := dependencyStrings(config)
	if err != nil {
		return nil, err
	}
	deps, err := assembleLocalDeps(configPath, dependencies)
	if err != nil {
		return nil, err
	}
	dirs := append([]string{contextDir}, deps.additionalContexts...)
	common := contextDir
	for _, dir := range deps.additionalContexts {
		common = commonPath(common, dir)
	}

	tmpDir, err := os.MkdirTemp("", "langgraph-deploy-")
	if err != nil {
		return nil, err
	}
	archive := &sourceArchive{Path: filepath.Join(tmpDir, "source.tar.gz"), dir: tmpDir}
	fail := func(err error) (*sourceArchive, error) {
		archive.Remove()
		return nil, err
	}

	file, err := os.Create(archive.Path)
	if err != nil {
		return fail(err)
	}
	compressed := gzip.NewWriter(file)
	out := tar.NewWriter(compressed)
	names := map[string]bool{}
	added := map[string]bool{}
	for _, dir := range dirs {
		rel, ok := relativeTo(dir, common)
		if !ok {
			file.Close()
			return fail(fmt.Errorf("%s is not inside %s", dir, common))
		}
		prefix := filepath.ToSlash(rel)
		if prefix == "." {
			prefix = ""
		}
		if added[prefix] {
			continue
		}
		added[prefix] = true
		ignore, err := buildIgnoreSpec(dir, true)
		if err == nil {
			err = addArchiveDirectory(out, dir, prefix, ignore, names)
		}
		if err != nil {
			file.Close()
			return fail(err)
		}
	}
	for _, close := range []func() error{out.Close, compressed.Close, file.Close} {
		if err := close(); err != nil {
			return fail(err)
		}
	}
	info, err := os.Stat(archive.Path)
	if err != nil {
		return fail(err)
	}
	archive.Size = info.Size()

	configRel, _ := relativeTo(configPath, common)
	archive.ConfigRel = filepath.ToSlash(configRel)
	if !names[archive.ConfigRel] {
		return fail(fmt.Errorf("Archive validation failed: %s not found in archive", archive.ConfigRel))
	}
	if archive.Size > archiveMaxSize {
		return fail(fmt.Errorf("Source archive is %.1f MB, which exceeds the 200 MB limit. "+
			"Add large files to .dockerignore or .gitignore (model weights, data sets, etc.).", float64(archive.Size)/1_048_576))
	}
	if archive.Size > archiveWarnSize && warn != nil {
		warn(fmt.Sprintf("   Warning: source archive is %.1f MB. Consider adding large files to .dockerignore or .gitignore.",
			float64(archive.Size)/1_048_576))
	}
	return archive, nil
}
