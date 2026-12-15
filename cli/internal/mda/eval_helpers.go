package mda

// Port of crates/mda/src/eval/helpers.rs: project digests and small eval
// utilities.
//
// The digests are Rust's std `DefaultHasher` (SipHash-1-3 with a zero key)
// over the byte stream Rust's `Hash` implementations feed it, so that this
// CLI and the Rust CLI name the same inputs with the same 16 hex digits. The
// manifest calls the value `artifact_sha256`; it has never been a SHA-256.

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"math/bits"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
)

// rustHasher is Rust's `DefaultHasher::new()`. The write methods mirror what
// `Hash` writes for each Rust type on a 64-bit target.
type rustHasher struct {
	v0, v1, v2, v3 uint64
	tail           [8]byte
	ntail          int
	length         uint64
}

func newRustHasher() *rustHasher {
	return &rustHasher{
		v0: 0x736f6d6570736575,
		v1: 0x646f72616e646f6d,
		v2: 0x6c7967656e657261,
		v3: 0x7465646279746573,
	}
}

func (h *rustHasher) round() {
	h.v0 += h.v1
	h.v1 = bits.RotateLeft64(h.v1, 13)
	h.v1 ^= h.v0
	h.v0 = bits.RotateLeft64(h.v0, 32)
	h.v2 += h.v3
	h.v3 = bits.RotateLeft64(h.v3, 16)
	h.v3 ^= h.v2
	h.v0 += h.v3
	h.v3 = bits.RotateLeft64(h.v3, 21)
	h.v3 ^= h.v0
	h.v2 += h.v1
	h.v1 = bits.RotateLeft64(h.v1, 17)
	h.v1 ^= h.v2
	h.v2 = bits.RotateLeft64(h.v2, 32)
}

func (h *rustHasher) block(word uint64) {
	h.v3 ^= word
	h.round()
	h.v0 ^= word
}

func (h *rustHasher) write(data []byte) {
	h.length += uint64(len(data))
	if h.ntail > 0 {
		copied := copy(h.tail[h.ntail:], data)
		h.ntail += copied
		data = data[copied:]
		if h.ntail < 8 {
			return
		}
		h.block(binary.LittleEndian.Uint64(h.tail[:]))
		h.ntail = 0
	}
	for len(data) >= 8 {
		h.block(binary.LittleEndian.Uint64(data))
		data = data[8:]
	}
	h.ntail = copy(h.tail[:], data)
}

func (h *rustHasher) finish() uint64 {
	var last [8]byte
	copy(last[:], h.tail[:h.ntail])
	word := binary.LittleEndian.Uint64(last[:]) | h.length<<56
	v := *h
	v.block(word)
	v.v2 ^= 0xff
	v.round()
	v.round()
	v.round()
	return v.v0 ^ v.v1 ^ v.v2 ^ v.v3
}

func (h *rustHasher) digest() string { return fmt.Sprintf("%016x", h.finish()) }

func (h *rustHasher) writeU8(value uint8) { h.write([]byte{value}) }

func (h *rustHasher) writeU32(value uint32) {
	h.write(binary.LittleEndian.AppendUint32(nil, value))
}

// writeUsize is `usize`/`isize` on a 64-bit target.
func (h *rustHasher) writeUsize(value uint64) {
	h.write(binary.LittleEndian.AppendUint64(nil, value))
}

func (h *rustHasher) writeBool(value bool) {
	if value {
		h.writeU8(1)
	} else {
		h.writeU8(0)
	}
}

// writeStr is `str`: the bytes, then 0xff.
func (h *rustHasher) writeStr(text string) {
	h.write([]byte(text))
	h.writeU8(0xff)
}

// writeOptionStr is `Option<&str>`: the variant index, then the value.
func (h *rustHasher) writeOptionStr(value optionalString) {
	if !value.set {
		h.writeUsize(0)
		return
	}
	h.writeUsize(1)
	h.writeStr(value.value)
}

// writeBytes is `Vec<u8>`: the length, then the bytes.
func (h *rustHasher) writeBytes(data []byte) {
	h.writeUsize(uint64(len(data)))
	h.write(data)
}

// writePath is `Path`: each component's bytes, skipping separators and `.`
// components, then a word that depends on where the components split. A
// Windows drive or UNC prefix is not treated specially; the paths hashed here
// are relative.
func (h *rustHasher) writePath(path string) {
	data := []byte(path)
	isSep := func(b byte) bool { return b == '/' || (runtime.GOOS == "windows" && b == '\\') }
	start := 0
	var chunkBits uint64
	chunk := func(component []byte) {
		chunkBits = bits.RotateLeft64(chunkBits+uint64(len(component)), -2)
		h.write(component)
	}
	for index := 0; index < len(data); index++ {
		if !isSep(data[index]) {
			continue
		}
		if index > start {
			chunk(data[start:index])
		}
		start = index + 1
		tail := data[start:]
		if len(tail) >= 1 && tail[0] == '.' && (len(tail) == 1 || isSep(tail[1])) {
			start++
		}
	}
	if start < len(data) {
		chunk(data[start:])
	}
	h.writeUsize(chunkBits)
}

type projectDigestInputs struct {
	modelOverride optionalString
	runtimeSource string
	// runtimeVersion is the bundled runtime's package version, so artifact
	// caches invalidate when MDA upgrades without project changes.
	runtimeVersion      string
	langgraphAPIVersion string
	pythonVersion       optionalString
	sourceRevision      optionalString
	dirty               bool
}

func projectDigest(project *Project, inputs projectDigestInputs) (string, error) {
	hasher := newRustHasher()
	hasher.writeStr(evalArtifactFormat)
	hasher.writeStr(inputs.runtimeVersion)
	if project.Language == Python {
		hasher.writeUsize(1)
	} else {
		hasher.writeUsize(0)
	}
	hasher.writeOptionStr(inputs.modelOverride)
	hasher.writeStr(inputs.langgraphAPIVersion)
	hasher.writeOptionStr(inputs.pythonVersion)
	hasher.writeOptionStr(inputs.sourceRevision)
	hasher.writeBool(inputs.dirty)
	for _, rel := range project.Files {
		hasher.writePath(rel)
		path := filepath.Join(project.Root, rel)
		contents, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("failed to read %s: %w", path, err)
		}
		hasher.writeBytes(contents)
	}
	if err := hashRuntimeDir(inputs.runtimeSource, inputs.runtimeSource, hasher); err != nil {
		return "", err
	}
	return hasher.digest(), nil
}

func treeDigest(root string) (string, error) {
	hasher := newRustHasher()
	if err := hashRuntimeDir(root, root, hasher); err != nil {
		return "", err
	}
	return hasher.digest(), nil
}

func hashRuntimeDir(root, dir string, hasher *rustHasher) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("failed to read bundled runtime directory %s: %w", dir, err)
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		relative, err := filepath.Rel(root, path)
		if err != nil {
			return fmt.Errorf("bundled runtime entry %s escaped %s: %w", path, root, err)
		}
		info, err := os.Lstat(path)
		if err != nil {
			return fmt.Errorf("failed to inspect bundled runtime entry %s: %w", path, err)
		}
		hasher.writePath(relative)
		switch mode := info.Mode(); {
		case mode&fs.ModeSymlink != 0:
			hasher.writeU8(0)
			hashPermissions(mode, hasher)
			target, err := os.Readlink(path)
			if err != nil {
				return fmt.Errorf("failed to read bundled runtime symlink %s: %w", path, err)
			}
			hasher.writePath(target)
		case mode.IsDir():
			hasher.writeU8(1)
			if err := hashRuntimeDir(root, path, hasher); err != nil {
				return err
			}
		case mode.IsRegular():
			hasher.writeU8(2)
			hashPermissions(mode, hasher)
			contents, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("failed to read bundled runtime file %s: %w", path, err)
			}
			hasher.writeBytes(contents)
		default:
			hasher.writeU8(3)
			hashPermissions(mode, hasher)
		}
	}
	return nil
}

// hashPermissions hashes what Rust reads from the entry's metadata: the whole
// Unix st_mode, or on Windows whether the entry is read-only.
func hashPermissions(mode fs.FileMode, hasher *rustHasher) {
	if runtime.GOOS == "windows" {
		hasher.writeBool(mode.Perm()&0o200 == 0)
		return
	}
	hasher.writeU32(unixStMode(mode))
}

// unixStMode is the st_mode a Unix lstat reports for mode.
func unixStMode(mode fs.FileMode) uint32 {
	stMode := uint32(mode.Perm())
	switch {
	case mode&fs.ModeSymlink != 0:
		stMode |= 0o120000
	case mode.IsDir():
		stMode |= 0o040000
	case mode&fs.ModeNamedPipe != 0:
		stMode |= 0o010000
	case mode&fs.ModeSocket != 0:
		stMode |= 0o140000
	case mode&fs.ModeCharDevice != 0:
		stMode |= 0o020000
	case mode&fs.ModeDevice != 0:
		stMode |= 0o060000
	case mode.IsRegular():
		stMode |= 0o100000
	}
	if mode&fs.ModeSetuid != 0 {
		stMode |= 0o4000
	}
	if mode&fs.ModeSetgid != 0 {
		stMode |= 0o2000
	}
	if mode&fs.ModeSticky != 0 {
		stMode |= 0o1000
	}
	return stMode
}

func gitRevision(ctx context.Context, root string) (string, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", root, "rev-parse", "HEAD").Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return "", errors.New("git rev-parse failed")
		}
		return "", err
	}
	return string(bytes.TrimSpace(output)), nil
}

func gitDirty(ctx context.Context, root string) (bool, error) {
	output, err := exec.CommandContext(ctx, "git", "-C", root, "status", "--porcelain").Output()
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			return false, errors.New("git status failed")
		}
		return false, err
	}
	return len(output) > 0, nil
}

func looksLikeProjectRoot(dir string) bool {
	return isRegularFile(filepath.Join(dir, "agent.ts")) ||
		isRegularFile(filepath.Join(dir, "agent.tsx")) ||
		isRegularFile(filepath.Join(dir, "agent.py"))
}
