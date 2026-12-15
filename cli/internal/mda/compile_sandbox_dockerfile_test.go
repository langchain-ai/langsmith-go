package mda

// Ports the unit tests of the Rust CLI's compile/sandbox_dockerfile.rs, and
// adds tests for what the Go port wrote by hand where Rust uses a crate: the
// tar bytes (the `tar` crate) and the glob matcher in globset.go (the
// `globset` crate).

import (
	"archive/tar"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func dockerfileTestWrite(t *testing.T, root, rel, contents string, mode os.FileMode) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(path, mode); err != nil {
		t.Fatal(err)
	}
}

func dockerfileTestProject(root string, files ...string) *Project {
	listed := make([]string, len(files))
	for index, file := range files {
		listed[index] = filepath.FromSlash(file)
	}
	return &Project{Root: root, Language: Python, AgentFile: "agent.py", Files: listed}
}

// dockerfileTestUnsetUploadLimit clears the upload limit for the test.
func dockerfileTestUnsetUploadLimit(t *testing.T) {
	t.Helper()
	t.Setenv(maxUploadMBEnv, "")
	if err := os.Unsetenv(maxUploadMBEnv); err != nil {
		t.Fatal(err)
	}
}

// dockerfileTestTarPaths is the entry paths archive/tar reads from archive.
func dockerfileTestTarPaths(t *testing.T, archive []byte) []string {
	t.Helper()
	var paths []string
	reader := tar.NewReader(bytes.NewReader(archive))
	for {
		header, err := reader.Next()
		if errors.Is(err, io.EOF) {
			return paths
		}
		if err != nil {
			t.Fatalf("reading the tar: %v", err)
		}
		paths = append(paths, header.Name)
	}
}

type dockerfileTestRawEntry struct {
	header []byte
	data   []byte
}

// dockerfileTestRawEntries splits archive into its header blocks and their
// data, without interpreting extension entries.
func dockerfileTestRawEntries(t *testing.T, archive []byte) []dockerfileTestRawEntry {
	t.Helper()
	if len(archive)%tarBlockSize != 0 || len(archive) < 2*tarBlockSize {
		t.Fatalf("tar length %d is not a whole number of blocks with an end marker", len(archive))
	}
	end := len(archive) - 2*tarBlockSize
	if !bytes.Equal(archive[end:], make([]byte, 2*tarBlockSize)) {
		t.Fatal("tar does not end with two zero blocks")
	}
	var entries []dockerfileTestRawEntry
	for offset := 0; offset < end; {
		header := archive[offset : offset+tarBlockSize]
		size, err := strconv.ParseUint(string(header[124:135]), 8, 64)
		if err != nil {
			t.Fatalf("size field %q: %v", header[124:136], err)
		}
		data := archive[offset+tarBlockSize : offset+tarBlockSize+int(size)]
		entries = append(entries, dockerfileTestRawEntry{header: header, data: data})
		padded := (int(size) + tarBlockSize - 1) / tarBlockSize * tarBlockSize
		offset += tarBlockSize + padded
	}
	return entries
}

// dockerfileTestAssertGNUHeader checks header against the bytes Rust's `tar`
// crate writes for a `Header::new_gnu()` with size, mode and mtime(0) set.
func dockerfileTestAssertGNUHeader(t *testing.T, header []byte, name, mode string, size int, typeflag byte) {
	t.Helper()
	field := func(label string, got []byte, want string) {
		t.Helper()
		if string(got) != want {
			t.Errorf("%s: %s field = %q, want %q", name, label, got, want)
		}
	}
	zeros := func(count int) string { return strings.Repeat("\x00", count) }
	field("name", header[0:100], name+zeros(100-len(name)))
	field("mode", header[100:108], mode)
	field("size", header[124:136], fmt.Sprintf("%011o\x00", size))
	field("mtime", header[136:148], "00000000000\x00")
	if header[156] != typeflag {
		t.Errorf("%s: typeflag = %q, want %q", name, header[156], typeflag)
	}
	field("linkname", header[157:257], zeros(100))
	field("magic", header[257:263], "ustar ")
	field("version", header[263:265], " \x00")
	field("rest", header[265:], zeros(tarBlockSize-265))
	var sum int
	for index, b := range header {
		if index >= 148 && index < 156 {
			sum += ' '
		} else {
			sum += int(b)
		}
	}
	field("checksum", header[148:156], fmt.Sprintf("%07o\x00", sum))
}

func TestContextHoldsTheFilesUnderSandboxExceptEnvFiles(t *testing.T) {
	dockerfileTestUnsetUploadLimit(t)
	root := t.TempDir()
	// Not listed: discovery drops `dist/` and `.env`, and `--env-file`
	// removes its file.
	files := []string{"agent.py", "sandbox/Dockerfile", "sandbox/tools/cli.py"}
	unlisted := []string{"sandbox/dist/cli.js", "sandbox/.env", "sandbox/secrets.txt"}
	for _, rel := range slices.Concat(files, unlisted) {
		dockerfileTestWrite(t, root, rel, rel, 0o644)
	}
	project := dockerfileTestProject(root, files...)

	context, err := ReadDockerfileContext(project)
	if err != nil || context == nil {
		t.Fatalf("ReadDockerfileContext() = %v, %v", context, err)
	}

	paths := dockerfileTestTarPaths(t, context.Tar)
	if want := []string{"Dockerfile", "dist/cli.js", "tools/cli.py"}; !slices.Equal(paths, want) {
		t.Fatalf("paths = %q, want %q", paths, want)
	}
}

func TestDockerignoreFollowsDockerRules(t *testing.T) {
	root := t.TempDir()
	dockerfileTestWrite(t, root, ".dockerignore", "*.log\nassets\n", 0o644)
	// BuildKit reads only this file when it is there.
	dockerfileTestWrite(t, root, "Dockerfile.dockerignore",
		"# comment\n*.log\nnode_modules\ndocs/**\n!docs/keep.md\n!docs[^x]include.md\nDockerfile\n{a,b}\nconfig/**\n!config/\\{prod\\}.json\n"+
			"logs[^.]*\noutput[/]index\ncache[.-0]index\nrelease[^/]index\nartifacts?index\n"+
			"bundle[!0-9]index\nrange[!-0]index\nsingle[!]index\n"+
			"!config/.json\nconfig[!-\\$].json\nescaped[!-\\/]index\nclosing[!-\\]]index\n"+
			"file[!-\\x24].txt\nhex-slash[!-\\x2F]index\nhex-closing[!-\\x5d]index\n",
		0o644)
	dockerignore, err := readDockerIgnore(root)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		path     string
		excluded bool
	}{
		// `*` stays in one directory, as in Docker and unlike `.gitignore`.
		{"debug.log", true},
		{"tools/debug.log", false},
		{"node_modules/pkg/index.js", true},
		{"docs/guide/intro.md", true},
		{"docs/keep.md", false},
		{"docs/include.md", false},
		{"Dockerfile", false},
		{"tools/cli.py", false},
		{"assets/logo.png", false},
		// Braces are literal in Docker.
		{"{a,b}", true},
		{"a", false},
		{"config/dev.json", true},
		{"config/{prod}.json", false},
		{"logs/output", true},
		{"logs.txt", false},
		{"output/index", true},
		{"cache/index", true},
		{"cache0index", true},
		{"release/index", false},
		{"artifacts/index", false},
		{"bundle/index", false},
		{"bundle!index", true},
		{"bundle0index", true},
		{"range/index", true},
		{"range!index", true},
		{"single!index", true},
		{"config-.json", false},
		{"config!.json", true},
		{"config$.json", true},
		{"config/.json", false},
		{"escaped/index", true},
		{"closing]index", true},
		{"closing/index", true},
		{"filem.txt", false},
		{"file$.txt", true},
		{"file4.txt", false},
		{"hex-slash/index", true},
		{"hex-closing]index", true},
	}
	for _, tc := range cases {
		if got := dockerignore.excludes(filepath.FromSlash(tc.path)); got != tc.excluded {
			t.Errorf("excludes(%q) = %v, want %v", tc.path, got, tc.excluded)
		}
	}
}

func TestUploadLimitComesFromTheEnvValueOrTheDefault(t *testing.T) {
	if got, err := maxUploadMB("", false); err != nil || got != defaultMaxUploadMB {
		t.Fatalf("maxUploadMB(unset) = %d, %v, want %d", got, err, defaultMaxUploadMB)
	}
	if got, err := maxUploadMB(" 300 ", true); err != nil || got != 300 {
		t.Fatalf("maxUploadMB(\" 300 \") = %d, %v, want 300", got, err)
	}
	if _, err := maxUploadMB("big", true); err == nil {
		t.Fatal("maxUploadMB(\"big\") did not fail")
	}
}

func TestContextOverTheUploadLimitIsRejected(t *testing.T) {
	root := t.TempDir()
	dockerfileTestWrite(t, root, "sandbox/Dockerfile", "FROM scratch\n", 0o644)
	project := dockerfileTestProject(root, "sandbox/Dockerfile")

	if context, err := packDockerfileContext(project, 1); err != nil || context == nil {
		t.Fatalf("packDockerfileContext(1 MB) = %v, %v", context, err)
	}
	_, err := packDockerfileContext(project, 0)
	if err == nil {
		t.Fatal("packDockerfileContext(0 MB) did not fail")
	}
	if !strings.Contains(err.Error(), maxUploadMBEnv) {
		t.Fatalf("unexpected error: %v", err)
	}
}

// The context digest covers every tar byte, so the bytes must be the ones the
// Rust CLI's `tar::Builder` writes for a `Header::new_gnu()` with size, mode
// and mtime(0) set.
func TestPackedContextIsByteStableAndMatchesTheRustTarHeader(t *testing.T) {
	root := t.TempDir()
	dockerfile := "FROM scratch\nCOPY run.sh /run.sh\n"
	script := "#!/bin/sh\necho ready\n"
	dockerfileTestWrite(t, root, "sandbox/Dockerfile", dockerfile, 0o600)
	dockerfileTestWrite(t, root, "sandbox/run.sh", script, 0o700)
	project := dockerfileTestProject(root, "sandbox/Dockerfile", "sandbox/run.sh")

	first, err := packDockerfileContext(project, defaultMaxUploadMB)
	if err != nil || first == nil {
		t.Fatalf("packDockerfileContext() = %v, %v", first, err)
	}
	second, err := packDockerfileContext(project, defaultMaxUploadMB)
	if err != nil || second == nil {
		t.Fatalf("packDockerfileContext() = %v, %v", second, err)
	}
	if !bytes.Equal(first.Tar, second.Tar) || first.Digest != second.Digest {
		t.Fatal("packing the same context twice gave different bytes")
	}
	sum := sha256.Sum256(first.Tar)
	if want := hex.EncodeToString(sum[:]); first.Digest != want {
		t.Fatalf("digest = %s, want the SHA-256 of the tar %s", first.Digest, want)
	}

	entries := dockerfileTestRawEntries(t, first.Tar)
	if len(entries) != 2 {
		t.Fatalf("tar has %d entries, want 2", len(entries))
	}
	// Three header and data blocks, and the two-block end marker.
	if want := 6 * tarBlockSize; len(first.Tar) != want {
		t.Fatalf("tar is %d bytes, want %d", len(first.Tar), want)
	}
	scriptMode := "0000755\x00"
	if !unixFileModes {
		scriptMode = "0000644\x00"
	}
	dockerfileTestAssertGNUHeader(t, entries[0].header, "Dockerfile", "0000644\x00", len(dockerfile), 0)
	dockerfileTestAssertGNUHeader(t, entries[1].header, "run.sh", scriptMode, len(script), 0)
	for index, entry := range entries {
		// uid and gid are never set, so they stay NUL rather than octal zero.
		if want := make([]byte, 16); !bytes.Equal(entry.header[108:124], want) {
			t.Errorf("entry %d: uid/gid fields = %q, want all NUL", index, entry.header[108:124])
		}
	}
	if string(entries[0].data) != dockerfile || string(entries[1].data) != script {
		t.Fatalf("data = %q, %q", entries[0].data, entries[1].data)
	}
	// The digest of the tar the Rust `tar` crate (0.4.46) writes for these
	// two files.
	if want := "4bc11dc5bbeec3eecf21ebd9541ecb41a42751448c9ae209984c7e36648048e9"; unixFileModes && first.Digest != want {
		t.Errorf("digest = %s, want the Rust CLI's %s", first.Digest, want)
	}
	if paths, want := dockerfileTestTarPaths(t, first.Tar), []string{"Dockerfile", "run.sh"}; !slices.Equal(paths, want) {
		t.Fatalf("paths = %q, want %q", paths, want)
	}
}

func TestPathLongerThanTheNameFieldGetsAGNULongLinkEntry(t *testing.T) {
	root := t.TempDir()
	long := "deep/" + strings.Repeat("a", 60) + "/" + strings.Repeat("b", 60) + ".txt"
	if len(long) <= 100 {
		t.Fatalf("test path is only %d bytes", len(long))
	}
	dockerfileTestWrite(t, root, "sandbox/Dockerfile", "FROM scratch\n", 0o644)
	dockerfileTestWrite(t, root, "sandbox/"+long, "deep contents\n", 0o644)
	project := dockerfileTestProject(root, "sandbox/Dockerfile", "sandbox/"+long)

	context, err := packDockerfileContext(project, defaultMaxUploadMB)
	if err != nil || context == nil {
		t.Fatalf("packDockerfileContext() = %v, %v", context, err)
	}

	entries := dockerfileTestRawEntries(t, context.Tar)
	if len(entries) != 3 {
		t.Fatalf("tar has %d raw entries, want 3", len(entries))
	}
	dockerfileTestAssertGNUHeader(t, entries[0].header, "Dockerfile", "0000644\x00", len("FROM scratch\n"), 0)
	// The long name goes first, in an entry of its own, NUL-terminated.
	dockerfileTestAssertGNUHeader(t, entries[1].header, "././@LongLink", "0000644\x00", len(long)+1, 'L')
	if want := "0000000\x000000000\x00"; string(entries[1].header[108:124]) != want {
		t.Errorf("long-link uid/gid fields = %q, want %q", entries[1].header[108:124], want)
	}
	if want := long + "\x00"; string(entries[1].data) != want {
		t.Errorf("long-link data = %q, want %q", entries[1].data, want)
	}
	// The file's own header keeps the first 100 bytes of the name.
	dockerfileTestAssertGNUHeader(t, entries[2].header, long[:100], "0000644\x00", len("deep contents\n"), 0)
	if string(entries[2].data) != "deep contents\n" {
		t.Errorf("file data = %q", entries[2].data)
	}

	// The digest of the tar the Rust `tar` crate (0.4.46) writes for these
	// two files.
	if want := "68bc3ddd36e466d1e55c52fa364bdaaf78bf385baeebf9cb6cad2ff9a6ad6d06"; context.Digest != want {
		t.Errorf("digest = %s, want the Rust CLI's %s", context.Digest, want)
	}

	if paths, want := dockerfileTestTarPaths(t, context.Tar), []string{"Dockerfile", long}; !slices.Equal(paths, want) {
		t.Fatalf("paths = %q, want %q", paths, want)
	}
}

func TestCompileGlobMatchesAsGlobset(t *testing.T) {
	const (
		plain   = 0
		literal = 1 // literal_separator(true)
		escape  = 2 // backslash_escape(true)
	)
	cases := []struct {
		glob    string
		options int
		path    string
		want    bool
	}{
		// `*` does not cross `/` when separators are literal.
		{"*.log", literal, "debug.log", true},
		{"*.log", literal, ".log", true},
		{"*.log", literal, "tools/debug.log", false},
		{"*.log", plain, "tools/debug.log", true},
		{"a*b", literal, "a/b", false},
		{"a*b", plain, "a/b", true},
		// `**/` prefix.
		{"**/foo", literal, "foo", true},
		{"**/foo", literal, "a/foo", true},
		{"**/foo", literal, "a/b/foo", true},
		{"**/foo", literal, "afoo", false},
		{"**/foo", literal, "foo/a", false},
		// `/**` suffix.
		{"foo/**", literal, "foo/a", true},
		{"foo/**", literal, "foo/a/b", true},
		{"foo/**", literal, "foo/", true},
		{"foo/**", literal, "foo", false},
		{"foo/**", literal, "food/a", false},
		// `/**/` infix.
		{"a/**/b", literal, "a/b", true},
		{"a/**/b", literal, "a/x/b", true},
		{"a/**/b", literal, "a/x/y/b", true},
		{"a/**/b", literal, "ab", false},
		{"a/**/b", literal, "a/xb", false},
		// `**` alone matches everything; inside a component it is two `*`.
		{"**", literal, "", true},
		{"**", literal, "a/b/c", true},
		{"a**b", literal, "ab", true},
		{"a**b", literal, "axxb", true},
		{"a**b", literal, "a/b", false},
		{"a**b", plain, "a/b", true},
		// `?` is one byte.
		{"a?c", literal, "abc", true},
		{"a?c", literal, "ac", false},
		{"a?c", literal, "abbc", false},
		{"a?c", literal, "a/c", false},
		{"a?c", plain, "a/c", true},
		{"a?c", plain, "aéc", false},
		{"a??c", plain, "aéc", true},
		// Classes.
		{"[abc]x", plain, "ax", true},
		{"[abc]x", plain, "dx", false},
		{"[a-c]x", plain, "bx", true},
		{"[a-c]x", plain, "dx", false},
		{"[!a-c]x", plain, "dx", true},
		{"[!a-c]x", plain, "bx", false},
		{"[^a-c]x", plain, "dx", true},
		{"[^a-c]x", plain, "bx", false},
		{"[!a-c]x", plain, "/x", true},
		{"[!a-c]x", literal, "/x", false},
		{"[^a-c]x", literal, "/x", false},
		{"[]]", plain, "]", true},
		{"[]a]", plain, "a", true},
		{"[a-]", plain, "-", true},
		{"[a-]", plain, "a", true},
		{"[a-]", plain, "b", false},
		{"[-a]", plain, "-", true},
		{"[+-/]x", plain, "/x", true},
		{"[+-/]x", literal, "/x", false},
		{"[+-/]x", literal, ".x", true},
		{"[+-/]x", literal, "+x", true},
		{"[.-0]x", literal, "/x", false},
		{"[.-0]x", literal, "0x", true},
		{"[.-0]x", literal, ".x", true},
		{"[/]", plain, "/", true},
		{"[/]", literal, "/", false},
		// POSIX classes.
		{"[[:alpha:]]", plain, "a", true},
		{"[[:alpha:]]", plain, "Z", true},
		{"[[:alpha:]]", plain, "1", false},
		{"[[:alpha:][:digit:]_]", plain, "1", true},
		{"[[:alpha:][:digit:]_]", plain, "_", true},
		{"[[:alpha:][:digit:]_]", plain, "-", false},
		{"[![:space:]]", plain, "a", true},
		{"[![:space:]]", plain, " ", false},
		{"[[:upper:]][[:lower:]]", plain, "Ab", true},
		{"[[:upper:]][[:lower:]]", plain, "aB", false},
		// Alternates.
		{"{a,b}", plain, "a", true},
		{"{a,b}", plain, "b", true},
		{"{a,b}", plain, "c", false},
		{"{a,b}", plain, "{a,b}", false},
		{"*.{rs,go}", literal, "main.go", true},
		{"*.{rs,go}", literal, "main.rs", true},
		{"*.{rs,go}", literal, "main.py", false},
		{"{a,{b,c}}d", plain, "ad", true},
		{"{a,{b,c}}d", plain, "cd", true},
		{"{a,{b,c}}d", plain, "d", false},
		// An empty branch is dropped: empty_alternates is off.
		{"x{,y}", plain, "x", false},
		{"x{,y}", plain, "xy", true},
		{"a,b", plain, "a,b", true},
		{"[{]a,b[}]", plain, "{a,b}", true},
		// Backslash escapes.
		{`\*`, escape, "*", true},
		{`\*`, escape, "a", false},
		{`a\{b`, escape, "a{b", true},
		{`\[a\]`, escape, "[a]", true},
		{`a\?`, escape, "a?", true},
		{`a\?`, escape, "ab", false},
		{`\\`, escape, `\`, true},
		{`\*`, plain, `\abc`, true},
		{`\*`, plain, "*", false},
	}
	for _, tc := range cases {
		options := globOptions{literalSeparator: tc.options&literal != 0, backslashEscape: tc.options&escape != 0}
		matcher, err := compileGlob(tc.glob, options)
		if err != nil {
			t.Errorf("compileGlob(%q, %+v): %v", tc.glob, options, err)
			continue
		}
		if got := matcher.isMatch(tc.path); got != tc.want {
			t.Errorf("compileGlob(%q, %+v).isMatch(%q) = %v, want %v", tc.glob, options, tc.path, got, tc.want)
		}
	}
}

func TestCompileGlobErrorsAreGlobsetErrors(t *testing.T) {
	cases := []struct {
		name    string
		glob    string
		options globOptions
		want    string
	}{
		{"unclosed class", "[abc", globOptions{}, "error parsing glob '[abc': unclosed character class; missing ']'"},
		{"class closed only by its first member", "[]", globOptions{}, "error parsing glob '[]': unclosed character class; missing ']'"},
		{"invalid range", "[b-a]", globOptions{}, "error parsing glob '[b-a]': invalid range; 'b' > 'a'"},
		{"dangling backslash", `abc\`, globOptions{backslashEscape: true}, `error parsing glob 'abc\': dangling '\'`},
		{"unclosed alternate", "{a,b", globOptions{}, "error parsing glob '{a,b': unclosed alternate group; missing '}' (maybe escape '{' with '[{]'?)"},
		{"unopened alternate", "a}", globOptions{}, "error parsing glob 'a}': unopened alternate group; missing '{' (maybe escape '}' with '[}]'?)"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := compileGlob(tc.glob, tc.options)
			if err == nil {
				t.Fatalf("compileGlob(%q) did not fail", tc.glob)
			}
			if err.Error() != tc.want {
				t.Fatalf("error = %q, want %q", err.Error(), tc.want)
			}
			var parseErr *globError
			if !errors.As(err, &parseErr) {
				t.Fatalf("error is %T, want *globError", err)
			}
			if unclosed := strings.Contains(tc.want, "unclosed character class"); (parseErr.kind == globErrUnclosedClass) != unclosed {
				t.Fatalf("error kind = %v, unclosed class = %v", parseErr.kind, unclosed)
			}
		})
	}
	// Without backslash_escape a trailing backslash is a literal.
	matcher, err := compileGlob(`abc\`, globOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !matcher.isMatch(`abc\`) {
		t.Fatal(`glob 'abc\' does not match itself without backslash_escape`)
	}
}
