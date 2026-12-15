package mda

// Port of crates/mda/src/deploy/archive.rs: build a tar.gz of the compiled
// project for remote (internal-source) builds.
//
// The compiled build directory (.mda/build) is already a clean, minimal tree:
// it contains only the user's source files plus the generated langgraph.json
// and managed entry module. The archive therefore includes every regular file
// under it except local-only emit scratch (an isolated Python venv and pip
// --target site, and the node_modules the TypeScript emit installs to import
// channels and connectors). The remote builder reinstalls dependencies from
// package.json / package-lock.json, so shipping a host-platform node_modules
// only bloats the upload. langgraph.json lives at the archive root.

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// nodeModulesDir is the npm install tree the TypeScript emit step populates;
// it is rebuilt remotely.
const nodeModulesDir = "node_modules"

// maxArchiveSize is the archive size limit the host backend enforces (200 MB).
const maxArchiveSize = 200 * 1024 * 1024

// sourceArchive is an in-memory source archive plus what is needed to upload
// it.
type sourceArchive struct {
	// Bytes is the gzipped tarball.
	Bytes []byte
	// ConfigRel is the config path relative to the archive root (always
	// langgraph.json).
	ConfigRel string
}

// createArchive creates a gzipped tarball of the compiled build, omitting
// local emit scratch. Entries are regular files only, in name order within
// each directory, under forward-slash paths relative to buildDir.
func createArchive(buildDir string) (sourceArchive, error) {
	const configRel = "langgraph.json"
	if info, err := os.Stat(filepath.Join(buildDir, configRel)); err != nil || !info.Mode().IsRegular() {
		return sourceArchive{}, fmt.Errorf("compiled build at %s is missing langgraph.json", buildDir)
	}

	var compressed bytes.Buffer
	encoder := gzip.NewWriter(&compressed)
	builder := tar.NewWriter(encoder)

	err := filepath.WalkDir(buildDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("failed to walk build directory: %w", err)
		}
		rel, err := filepath.Rel(buildDir, path)
		if err != nil {
			return fmt.Errorf("build file outside build directory: %w", err)
		}
		if isLocalEmitScratch(rel) {
			if entry.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		// POSIX separators, for portability across platforms.
		relPosix := toUnixPath(rel)
		if err := appendArchiveFile(builder, path, relPosix); err != nil {
			return fmt.Errorf("failed to add %s to archive: %w", relPosix, err)
		}
		return nil
	})
	if err != nil {
		return sourceArchive{}, err
	}
	if err := builder.Close(); err != nil {
		return sourceArchive{}, fmt.Errorf("failed to finalize tar archive: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return sourceArchive{}, fmt.Errorf("failed to gzip archive: %w", err)
	}

	if compressed.Len() > maxArchiveSize {
		return sourceArchive{}, fmt.Errorf("source archive is %.1f MB, which exceeds the 200 MB limit",
			float64(compressed.Len())/(1024.0*1024.0))
	}
	return sourceArchive{Bytes: compressed.Bytes(), ConfigRel: configRel}, nil
}

// appendArchiveFile writes one regular file as the Rust CLI's tar builder
// does: a GNU header carrying the file's mode, owner IDs and modification
// time, and no owner names.
func appendArchiveFile(builder *tar.Writer, path, name string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return err
	}
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	header.Name = name
	header.Format = tar.FormatGNU
	header.Mode = archiveFileMode(info.Mode())
	header.ModTime = header.ModTime.Truncate(time.Second)
	header.AccessTime, header.ChangeTime = time.Time{}, time.Time{}
	header.Uname, header.Gname = "", ""
	if err := builder.WriteHeader(header); err != nil {
		return err
	}
	_, err = io.Copy(builder, io.LimitReader(file, header.Size))
	return err
}

// archiveFileMode is the mode field of a regular file's header. On Unix it is
// the file's whole st_mode, type bits included; Windows has no file modes, so
// it is 0644, or 0444 for a read-only file.
func archiveFileMode(mode fs.FileMode) int64 {
	if runtime.GOOS == "windows" {
		if mode.Perm()&0o200 == 0 {
			return 0o444
		}
		return 0o644
	}
	const regularFile = 0o100000
	bits := int64(mode.Perm()) | regularFile
	if mode&fs.ModeSetuid != 0 {
		bits |= 0o4000
	}
	if mode&fs.ModeSetgid != 0 {
		bits |= 0o2000
	}
	if mode&fs.ModeSticky != 0 {
		bits |= 0o1000
	}
	return bits
}

// isLocalEmitScratch reports the local-only entries at the top of the build:
// the connector emit venv and pip --target site, and node_modules from the
// TypeScript emit or `mda dev` (the remote builder reinstalls from the
// lockfile). rel is relative to the build directory.
func isLocalEmitScratch(rel string) bool {
	first, _, _ := strings.Cut(filepath.ToSlash(rel), "/")
	switch first {
	case pythonEmitVenvDir, pythonEmitSiteDir, nodeModulesDir:
		return true
	}
	return false
}
