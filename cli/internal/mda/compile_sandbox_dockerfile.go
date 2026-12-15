package mda

// Port of the Rust CLI's compile/sandbox_dockerfile.rs: the build context for
// `sandbox/Dockerfile`, the image a sandbox recipe starts from. The context is
// every file under `sandbox/` except env files and the files that
// `sandbox/.dockerignore` leaves out.

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// sandboxDockerfile is the Dockerfile name under sandbox/.
	sandboxDockerfile = "Dockerfile"
	// maxUploadMBEnv overrides the largest build context the CLI uploads, in MB.
	maxUploadMBEnv = "MDA_SANDBOX_MAX_UPLOAD_MB"
	// defaultMaxUploadMB is the default for maxUploadMBEnv. The context is held
	// in memory and uploaded in one request, so the limit protects the author's
	// machine and connection, not LangSmith.
	defaultMaxUploadMB uint64 = 200
	bytesPerMB         uint64 = 1024 * 1024
	tarBlockSize              = 512
)

// maxUploadMB is the upload limit in MB, from the value of maxUploadMBEnv when
// set.
func maxUploadMB(configured string, set bool) (uint64, error) {
	if !set {
		return defaultMaxUploadMB, nil
	}
	value, err := parseRustU64(strings.TrimSpace(configured))
	if err != nil {
		return 0, fmt.Errorf("%s must be a whole number of MB: %w", maxUploadMBEnv, err)
	}
	return value, nil
}

// parseRustU64 parses text as Rust's `str::parse::<u64>` does, with its error
// wording.
func parseRustU64(text string) (uint64, error) {
	if text == "" {
		return 0, errors.New("cannot parse integer from empty string")
	}
	digits := strings.TrimPrefix(text, "+")
	if digits == "" {
		return 0, errors.New("invalid digit found in string")
	}
	for index := 0; index < len(digits); index++ {
		if digits[index] < '0' || digits[index] > '9' {
			return 0, errors.New("invalid digit found in string")
		}
	}
	value, err := strconv.ParseUint(digits, 10, 64)
	if err != nil {
		return 0, errors.New("number too large to fit in target type")
	}
	return value, nil
}

// DockerfileContext is the `sandbox/Dockerfile` build context, packed for
// upload.
type DockerfileContext struct {
	// Tar is the uncompressed tar of the context, with paths relative to
	// `sandbox/`.
	Tar []byte
	// Digest is the hex SHA-256 of Tar. The tar is deterministic, so this
	// changes only when a context file's path, contents, or executable bit
	// changes.
	Digest string
}

// hasSandboxDockerfile reports whether the project has a `sandbox/Dockerfile`.
func hasSandboxDockerfile(project *Project) bool {
	return slices.Contains(project.Files, filepath.Join(sandboxDir, sandboxDockerfile))
}

// ReadDockerfileContext packs the `sandbox/Dockerfile` build context, or
// returns nil when the project has none.
func ReadDockerfileContext(project *Project) (*DockerfileContext, error) {
	if !hasSandboxDockerfile(project) {
		return nil, nil
	}
	configured, set := os.LookupEnv(maxUploadMBEnv)
	limit, err := maxUploadMB(configured, set)
	if err != nil {
		return nil, err
	}
	return packDockerfileContext(project, limit)
}

func packDockerfileContext(project *Project, maxUploadMB uint64) (*DockerfileContext, error) {
	if !hasSandboxDockerfile(project) {
		return nil, nil
	}
	sandboxRoot := filepath.Join(project.Root, sandboxDir)
	ignore, err := readDockerIgnore(sandboxRoot)
	if err != nil {
		return nil, err
	}
	maxBytes := maxUploadMB * bytesPerMB
	if maxUploadMB != 0 && maxBytes/bytesPerMB != maxUploadMB {
		maxBytes = ^uint64(0)
	}
	var archive []byte
	var contextBytes uint64
	// Sorted, so the tar is deterministic.
	var walk func(dir, rel string) error
	walk = func(dir, rel string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			path := filepath.Join(dir, entry.Name())
			entryRel := filepath.Join(rel, entry.Name())
			if entry.IsDir() {
				if err := walk(path, entryRel); err != nil {
					return err
				}
				continue
			}
			if !entry.Type().IsRegular() ||
				!inBuildContext(project, filepath.Join(sandboxDir, entryRel)) ||
				ignore.excludes(entryRel) {
				continue
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			contextBytes += uint64(info.Size())
			if contextBytes > maxBytes {
				// Keep the total going for the error, without reading more
				// files.
				continue
			}
			contents, err := os.ReadFile(path)
			if err != nil {
				return fmt.Errorf("failed to read %s: %w", path, err)
			}
			mode, err := contextFileMode(path)
			if err != nil {
				return err
			}
			archive = appendGNUTarFile(archive, filepath.ToSlash(entryRel), contents, mode)
		}
		return nil
	}
	if err := walk(sandboxRoot, ""); err != nil {
		return nil, err
	}
	if contextBytes > maxBytes {
		megabytes := contextBytes / bytesPerMB
		if contextBytes%bytesPerMB != 0 {
			megabytes++
		}
		return nil, fmt.Errorf(
			"the sandbox/ build context is %d MB, larger than the %d MB upload limit. Leave out files with sandbox/.dockerignore, or set %s.",
			megabytes, maxBytes/bytesPerMB, maxUploadMBEnv,
		)
	}
	// The end-of-archive marker.
	archive = append(archive, make([]byte, 2*tarBlockSize)...)
	sum := sha256.Sum256(archive)
	return &DockerfileContext{Tar: archive, Digest: hex.EncodeToString(sum[:])}, nil
}

// tarOctal writes value into field as the Rust `tar` crate does: zero-padded
// octal digits followed by a NUL.
func tarOctal(field []byte, value uint64) {
	digits := strconv.FormatUint(value, 8)
	last := len(field) - 1
	field[last] = 0
	for index := last - 1; index >= 0; index-- {
		offset := last - 1 - index
		if offset < len(digits) {
			field[index] = digits[len(digits)-1-offset]
		} else {
			field[index] = '0'
		}
	}
}

// newGNUTarHeader is `tar::Header::new_gnu()`.
func newGNUTarHeader() []byte {
	header := make([]byte, tarBlockSize)
	copy(header[257:263], "ustar ")
	copy(header[263:265], " \x00")
	tarOctal(header[136:148], 0)
	return header
}

func setTarChecksum(header []byte) {
	var sum uint64
	for index, b := range header {
		if index >= 148 && index < 156 {
			sum += ' '
		} else {
			sum += uint64(b)
		}
	}
	tarOctal(header[148:156], sum)
}

func appendTarEntry(archive, header, data []byte) []byte {
	archive = append(archive, header...)
	archive = append(archive, data...)
	if remainder := len(data) % tarBlockSize; remainder != 0 {
		archive = append(archive, make([]byte, tarBlockSize-remainder)...)
	}
	return archive
}

// appendGNUTarFile appends one regular file exactly as the Rust CLI's
// `tar::Builder::append_data` does with a `Header::new_gnu()` whose size, mode
// and mtime are set: Go's archive/tar writes other header bytes, and the
// context digest covers every byte.
func appendGNUTarFile(archive []byte, name string, contents []byte, mode uint64) []byte {
	header := newGNUTarHeader()
	tarOctal(header[124:136], uint64(len(contents)))
	tarOctal(header[100:108], mode)
	tarOctal(header[136:148], 0)
	stored := name
	if len(name) > 100 {
		// The GNU long-name extension: the full path goes in an entry of its
		// own, and the header keeps a truncated copy.
		stored = name[:100]
		for !utf8.ValidString(stored) {
			stored = stored[:len(stored)-1]
		}
		long := newGNUTarHeader()
		copy(long[0:100], "././@LongLink")
		tarOctal(long[100:108], 0o644)
		tarOctal(long[108:116], 0)
		tarOctal(long[116:124], 0)
		tarOctal(long[136:148], 0)
		tarOctal(long[124:136], uint64(len(name))+1)
		long[156] = 'L'
		setTarChecksum(long)
		archive = appendTarEntry(archive, long, append([]byte(name), 0))
	}
	copy(header[0:100], stored)
	setTarChecksum(header)
	return appendTarEntry(archive, header, contents)
}

// dockerignoreFiles are the ignore files in the order BuildKit looks for them:
// the one for this Dockerfile replaces the general one.
var dockerignoreFiles = []string{"Dockerfile.dockerignore", ".dockerignore"}

type dockerIgnoreRule struct {
	glob    globMatcher
	exclude bool
}

// dockerIgnore is the rules of the ignore file BuildKit uses for the build, in
// file order.
//
// BuildKit applies the file to the build. Applying it here too keeps ignored
// files out of the upload and out of the recipe digest.
type dockerIgnore []dockerIgnoreRule

func readDockerIgnore(sandboxRoot string) (dockerIgnore, error) {
	var path string
	for _, name := range dockerignoreFiles {
		candidate := filepath.Join(sandboxRoot, name)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			path = candidate
			break
		}
	}
	if path == "" {
		return nil, nil
	}
	text, err := readUTF8File(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	var rules dockerIgnore
	for _, line := range rustLines(text) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		pattern, exclude := line, true
		if rest, ok := strings.CutPrefix(line, "!"); ok {
			pattern, exclude = strings.TrimSpace(rest), false
		}
		// Patterns are relative to the context root.
		for strings.HasPrefix(pattern, "./") {
			pattern = pattern[2:]
		}
		pattern = strings.Trim(pattern, "/")
		if pattern == "" {
			continue
		}
		matcher, err := dockerGlob(pattern)
		if err != nil {
			return nil, fmt.Errorf("invalid pattern '%s' in %s: %w", line, path, err)
		}
		rules = append(rules, dockerIgnoreRule{glob: matcher, exclude: exclude})
	}
	return rules, nil
}

// rustLines splits text as Rust's `str::lines` does.
func rustLines(text string) []string {
	if text == "" {
		return nil
	}
	lines := strings.Split(text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for index, line := range lines {
		lines[index] = strings.TrimSuffix(line, "\r")
	}
	return lines
}

// excludes reports whether Docker leaves out the context path rel.
//
// The last rule that matches wins, and a rule that matches a directory covers
// the files under it. The Dockerfile and the ignore files always stay, because
// the builder needs them.
func (d dockerIgnore) excludes(rel string) bool {
	rel = filepath.ToSlash(rel)
	if rel == sandboxDockerfile || slices.Contains(dockerignoreFiles, rel) {
		return false
	}
	matches := func(glob globMatcher) bool {
		for path := rel; path != ""; {
			if glob.isMatch(path) {
				return true
			}
			slash := strings.LastIndexByte(path, '/')
			if slash < 0 {
				break
			}
			path = path[:slash]
		}
		return false
	}
	for index := len(d) - 1; index >= 0; index-- {
		if matches(d[index].glob) {
			return d[index].exclude
		}
	}
	return false
}

// dockerGlob keeps braces literal and lets bracket classes match separators
// without changing wildcards.
func dockerGlob(pattern string) (globMatcher, error) {
	var glob strings.Builder
	for pattern != "" {
		char, size := utf8.DecodeRuneInString(pattern)
		tail := pattern[size:]
		switch char {
		case '\\':
			end := 1
			if tail != "" {
				_, next := utf8.DecodeRuneInString(tail)
				end += next
			}
			glob.WriteString(pattern[:end])
			pattern = pattern[end:]
		case '[':
			class, end, matchesSlash, err := dockerGlobClass(pattern)
			if err != nil {
				return globMatcher{}, err
			}
			if matchesSlash {
				glob.WriteString("{/,")
			}
			glob.WriteString(class)
			if matchesSlash {
				glob.WriteByte('}')
			}
			pattern = pattern[end:]
		case '{', '}':
			glob.WriteByte('[')
			glob.WriteRune(char)
			glob.WriteByte(']')
			pattern = tail
		default:
			glob.WriteString(pattern[:size])
			pattern = tail
		}
	}
	return compileGlob(glob.String(), globOptions{literalSeparator: true, backslashEscape: true})
}

// dockerGlobClass finds the complete class and tests it without globset's
// separator restriction.
func dockerGlobClass(pattern string) (class string, end int, matchesSlash bool, err error) {
	var escapedChar rune
	var escapedRest string
	escaped := false
	if tail, ok := strings.CutPrefix(pattern, `[!-\`); ok {
		if hex, isHex := strings.CutPrefix(tail, "x"); isHex && len(hex) >= 2 && utf8.RuneStart(hex[0]) &&
			(len(hex) == 2 || utf8.RuneStart(hex[2])) && isHexByte(hex[:2]) {
			value, _ := strconv.ParseUint(hex[:2], 16, 8)
			escapedChar, escapedRest, escaped = rune(value), tail[3:], true
		} else if tail != "" {
			char, size := utf8.DecodeRuneInString(tail)
			escapedChar, escapedRest, escaped = char, tail[size:], true
		}
	}
	normalized := pattern
	switch {
	case escaped && escapedChar == ']':
		normalized = `[!-\` + escapedRest
	case escaped:
		normalized = "[!-" + string(escapedChar) + escapedRest
	}
	removedBytes := len(pattern) - len(normalized)
	for index := 0; index < len(normalized); index++ {
		if normalized[index] != ']' {
			continue
		}
		candidate := normalized[:index+1]
		leadingBang := strings.HasPrefix(candidate, "[!")
		probe := candidate
		if leadingBang {
			probe = "[!" + candidate[1:]
		}
		matcher, probeErr := compileGlob(probe, globOptions{backslashEscape: true})
		if probeErr != nil {
			var parseErr *globError
			if errors.As(probeErr, &parseErr) && parseErr.kind == globErrUnclosedClass {
				continue
			}
			return "", 0, false, probeErr
		}
		matchesSlash = matcher.isMatch("/") != leadingBang
		if leadingBang {
			class = literalClassPrefix(candidate[1:index])
			if escaped && escapedChar == ']' {
				class = `{\],` + class + "}"
			}
		} else {
			class = pattern[:index+1]
		}
		return class, index + 1 + removedBytes, matchesSlash, nil
	}
	return "", 0, false, errors.New("unclosed character class")
}

func isHexByte(digits string) bool {
	for index := 0; index < len(digits); index++ {
		char := digits[index]
		if (char < '0' || char > '9') && (char < 'a' || char > 'f') && (char < 'A' || char > 'F') {
			return false
		}
	}
	return true
}

// literalClassPrefix emits leading class metacharacters as literals without
// changing the class members.
func literalClassPrefix(members string) string {
	var branches []string
	for members != "" && (members[0] == '!' || members[0] == '^') {
		start := rune(members[0])
		span := members
		members = members[1:]
		for {
			tail, ok := strings.CutPrefix(members, "-")
			if !ok || tail == "" {
				break
			}
			end, size := utf8.DecodeRuneInString(tail)
			if end > start {
				next := "_"
				if start == '!' {
					next = `"`
				}
				branches = append(branches, "["+next+span+"]")
				return "{" + strings.Join(branches, ",") + "}"
			}
			members = members[1+size:]
		}
		branches = append(branches, string(start))
	}
	if members != "" {
		branches = append(branches, "["+members+"]")
	}
	return "{" + strings.Join(branches, ",") + "}"
}

// inBuildContext reports whether a file under `sandbox/` goes into the build
// context.
//
// Project discovery leaves out lockfiles and directories such as `dist`, which
// a build can need, so those come from disk. Any other file must be one
// discovery lists: a file it does not list is the `--env-file`, and secrets
// must not reach the image.
func inBuildContext(project *Project, rel string) bool {
	name := filepath.Base(rel)
	envFile := strings.HasSuffix(name, ".env") || strings.HasPrefix(name, ".env.")
	droppedByDiscovery := isIgnoredFile(rel)
	for dir := filepath.Dir(rel); !droppedByDiscovery && dir != "." && dir != string(filepath.Separator); dir = filepath.Dir(dir) {
		droppedByDiscovery = isIgnoredDir(dir)
	}
	return !envFile && !isJunkFile(rel) && (droppedByDiscovery || slices.Contains(project.Files, rel))
}

// contextFileMode is the normalized mode: only the executable bit survives, so
// the digest does not depend on the author's umask.
func contextFileMode(path string) (uint64, error) {
	if !unixFileModes {
		return 0o644, nil
	}
	info, err := os.Stat(path)
	if err != nil {
		return 0, fmt.Errorf("failed to read %s: %w", path, err)
	}
	if info.Mode().Perm()&0o111 != 0 {
		return 0o755, nil
	}
	return 0o644, nil
}
