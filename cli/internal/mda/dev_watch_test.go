package mda

import (
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
)

func devWatchRootCtx() watchClassifyContext {
	return watchClassifyContextFromAgentFile("agent.ts")
}

// devWatchAbs turns a slash-separated rooted path into an absolute path on
// this platform.
func devWatchAbs(path string) string {
	if runtime.GOOS == "windows" {
		return `C:` + filepath.FromSlash(path)
	}
	return path
}

// devWatchCanonicalDir is a fresh temp directory with symlinks resolved, like
// a loaded project's root.
func devWatchCanonicalDir(t *testing.T) string {
	t.Helper()
	dir, ok := canonicalize(t.TempDir())
	if !ok {
		t.Fatal("cannot canonicalize the temp directory")
	}
	return dir
}

func devWatchWrite(t *testing.T, path, contents string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertWatchAction(t *testing.T, path string, ctx watchClassifyContext, want watchAction) {
	t.Helper()
	if got := classifyWatchPath(path, ctx); got != want {
		t.Errorf("classifyWatchPath(%q) = %d, want %d", path, got, want)
	}
}

func TestDevWatchReplacesLocalPackageWatchesAtTheRootBudget(t *testing.T) {
	project, oldPackage, newPackage := "project", "old-package", "new-package"
	env := &externalEnvFile{
		path: filepath.Join(newPackage, "config", "dev.env"),
		dir:  filepath.Join(newPackage, "config"),
	}
	active := map[string]watchMode{
		project:    watchRecursive,
		oldPackage: watchRecursive,
		env.dir:    watchNonRecursive,
	}
	budget := len(active)
	var current []watchedPath
	for path, mode := range active {
		current = append(current, watchedPath{path: path, mode: mode})
	}

	for _, op := range watchUpdates(current, project, []string{newPackage}, env) {
		if op.unwatch {
			delete(active, op.path)
		} else {
			active[op.path] = op.mode
		}
		if len(active) > budget {
			t.Fatal("update exceeded the root budget")
		}
		if mode, ok := active[project]; !ok || mode != watchRecursive {
			t.Fatal("the project root lost its recursive watch")
		}
	}
	want := map[string]watchMode{project: watchRecursive, newPackage: watchRecursive}
	if !maps.Equal(active, want) {
		t.Fatalf("active = %v, want %v", active, want)
	}
}

func TestDevWatchReplacesCoveringPackageWithoutExposingRetainedRootsAtTheBudget(t *testing.T) {
	temp := t.TempDir()
	project := filepath.Join(temp, "project")
	vendor := filepath.Join(temp, "vendor")
	legacy := filepath.Join(vendor, "legacy")
	a := filepath.Join(legacy, "a")
	b := filepath.Join(legacy, "b")
	unrelated := filepath.Join(temp, "unrelated")
	replacement := filepath.Join(temp, "replacement")
	for _, path := range []string{project, a, b, unrelated, replacement} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	active := map[string]struct{}{project: {}, legacy: {}, a: {}, b: {}, unrelated: {}}
	var current []watchedPath
	for path := range active {
		current = append(current, watchedPath{path: path, mode: watchRecursive})
	}
	packages := []string{vendor, a, b, replacement}
	budget := 3

	hasWatchedAncestor := func(path string) bool {
		for child, ancestor := path, filepath.Dir(path); ancestor != child; child, ancestor = ancestor, filepath.Dir(ancestor) {
			if _, ok := active[ancestor]; ok {
				return true
			}
		}
		return false
	}
	for _, op := range watchUpdates(current, project, packages, nil) {
		if op.unwatch {
			delete(active, op.path)
		} else {
			if op.mode != watchRecursive {
				t.Fatalf("watch of %s is not recursive", op.path)
			}
			active[op.path] = struct{}{}
		}
		streamRoots := 0
		for path := range active {
			if !hasWatchedAncestor(path) {
				streamRoots++
			}
		}
		if streamRoots > budget {
			t.Fatal("update exceeded the stream-root budget")
		}
		if _, ok := active[project]; !ok {
			t.Fatal("the project root lost its watch")
		}
		covered := false
		for root := range active {
			covered = covered || pathStartsWith(filepath.Join(vendor, "legacy", "a"), root)
		}
		if !covered {
			t.Fatal("a retained root lost its watch")
		}
	}
	want := map[string]struct{}{project: {}, vendor: {}, a: {}, b: {}, replacement: {}}
	if !maps.Equal(active, want) {
		t.Fatalf("active = %v, want %v", active, want)
	}
}

func TestDevWatchClassifiesLocalPackagePathsAsRecompile(t *testing.T) {
	assertWatchAction(t, devWatchAbs("/work/dep/src/index.ts"), devWatchRootCtx(), watchRecompile)
	assertWatchAction(t, devWatchAbs("/work/build/dep/index.ts"), devWatchRootCtx(), watchRecompile)
}

func TestDevWatchLocalPackageWatchPathKeepsOnlyVendoredFiles(t *testing.T) {
	roots := []string{devWatchAbs("/work/dep")}
	kept := devWatchAbs("/work/dep/src/index.ts")
	if got, ok := localPackageWatchPath(roots, kept); !ok || got != kept {
		t.Errorf("localPackageWatchPath(%q) = %q, %v", kept, got, ok)
	}
	for _, path := range []string{
		"/work/dep/node_modules/zod/index.js",
		"/work/dep/.env",
		"/work/other/a.ts",
	} {
		if got, ok := localPackageWatchPath(roots, devWatchAbs(path)); ok {
			t.Errorf("localPackageWatchPath(%q) = %q, want none", path, got)
		}
	}
}

func TestDevWatchClassifiesAgentSourceAsRecompile(t *testing.T) {
	ctx := devWatchRootCtx()
	for _, path := range []string{
		"agent.ts",
		"tools/query.ts",
		"connectors/mcp.ts",
		"tools/mcp.ts",
		"package.json",
		"pyproject.toml",
		"uv.lock",
	} {
		assertWatchAction(t, path, ctx, watchRecompile)
	}
}

func TestDevWatchIgnoresOtherPackageManagerLockfiles(t *testing.T) {
	ctx := devWatchRootCtx()
	for _, path := range []string{
		"pnpm-lock.yaml",
		"yarn.lock",
		"bun.lock",
		"bun.lockb",
		"npm-shrinkwrap.json",
		"packages/ui/pnpm-lock.yaml",
	} {
		assertWatchAction(t, path, ctx, watchIgnore)
	}
}

func TestDevWatchIgnoresOnlyTheRootAgentsMd(t *testing.T) {
	ctx := devWatchRootCtx()
	assertWatchAction(t, "AGENTS.md", ctx, watchIgnore)
	assertWatchAction(t, "tools/AGENTS.md", ctx, watchRecompile)
}

func TestDevWatchClassifiesHubAndEnvPaths(t *testing.T) {
	ctx := devWatchRootCtx()
	assertWatchAction(t, "instructions.md", ctx, watchHubSyncReload)
	assertWatchAction(t, "skills/research/SKILL.md", ctx, watchHubSync)
	assertWatchAction(t, ".env", ctx, watchEnvRestage)
	assertWatchAction(t, ".env.local", ctx, watchEnvRestage)
}

func TestDevWatchSkillNestedLayoutNamesAreHubSyncNotIgnored(t *testing.T) {
	ctx := devWatchRootCtx()
	// Project denylist names are valid skill content (matches Context Hub).
	for _, path := range []string{
		"skills/release/build/template.md",
		"skills/release/dist/notes.md",
		"skills/release/evals/rubric.md",
		"skills/release/memories/hints.md",
	} {
		assertWatchAction(t, path, ctx, watchHubSync)
	}
	// Real junk under skills still ignored.
	assertWatchAction(t, "skills/foo/__pycache__/x.pyc", ctx, watchIgnore)
	assertWatchAction(t, "skills/foo/.DS_Store", ctx, watchIgnore)
}

func TestDevWatchIgnoresBuildOutputMemoryEvalsAndJunk(t *testing.T) {
	ctx := devWatchRootCtx()
	for _, path := range []string{
		".mda/build/agent.ts",
		"memories/agent/AGENTS.md",
		"evals/scaffold/README.md",
		"node_modules/foo/index.js",
		".DS_Store",
	} {
		assertWatchAction(t, path, ctx, watchIgnore)
	}
}

func TestDevWatchCoalescePrefersStrongestAction(t *testing.T) {
	ctx := devWatchRootCtx()
	for _, tc := range []struct {
		paths []string
		want  watchAction
	}{
		{[]string{".env", "skills/a/SKILL.md", "agent.ts"}, watchRecompile},
		{[]string{".env", "instructions.md"}, watchHubSyncReload},
		{[]string{"skills/a/SKILL.md", ".env"}, watchHubSync},
	} {
		if got := classifyWatchPaths(tc.paths, ctx); got != tc.want {
			t.Errorf("classifyWatchPaths(%v) = %d, want %d", tc.paths, got, tc.want)
		}
	}
}

func TestDevWatchNestedAgentUsesAdjacentInstructionsAndSkills(t *testing.T) {
	ctx := watchClassifyContextFromAgentFile(filepath.FromSlash("src/agent.ts"))
	assertWatchAction(t, "src/instructions.md", ctx, watchHubSyncReload)
	assertWatchAction(t, "src/skills/research/SKILL.md", ctx, watchHubSync)
	assertWatchAction(t, "instructions.md", ctx, watchRecompile)
}

// fsnotify has no access events to report, so the Rust test's access case is
// an event with no operation.
func TestDevWatchAccessEventsAreNotContentChanges(t *testing.T) {
	if isContentChange(0) {
		t.Error("an event with no operation is a content change")
	}
	for _, op := range []fsnotify.Op{fsnotify.Write, fsnotify.Chmod, fsnotify.Create, fsnotify.Remove, fsnotify.Rename} {
		if !isContentChange(op) {
			t.Errorf("%s is not a content change", op)
		}
	}
}

func TestDevWatchBatchIncludesEnvPathDetectsDotenv(t *testing.T) {
	ctx := devWatchRootCtx()
	if !batchIncludesEnvPath([]string{"agent.ts", ".env"}, ctx) {
		t.Error("missed .env")
	}
	if !batchIncludesEnvPath([]string{".env.local"}, ctx) {
		t.Error("missed .env.local")
	}
	if batchIncludesEnvPath([]string{"agent.ts", "instructions.md"}, ctx) {
		t.Error("found an env path in a batch without one")
	}
}

func TestDevWatchEnvFileInsideRootReplacesDefaultEnvPaths(t *testing.T) {
	root := devWatchCanonicalDir(t)
	ctx := devWatchRootCtx().withEnvFile(root, filepath.Join(root, "config", ".env.staging"))

	staging := filepath.Join("config", ".env.staging")
	if !slices.Equal(ctx.envPaths, []string{staging}) {
		t.Fatalf("envPaths = %v", ctx.envPaths)
	}
	assertWatchAction(t, "config/.env.staging", ctx, watchEnvRestage)
	// The default files are not staged with `--env-file`, so their edits
	// fall back to the project denylist.
	for _, path := range []string{".env", ".env.local"} {
		assertWatchAction(t, path, ctx, watchIgnore)
		if batchIncludesEnvPath([]string{path}, ctx) {
			t.Errorf("%s still counts as the env file", path)
		}
	}
	if !batchIncludesEnvPath([]string{"agent.ts", "config/.env.staging"}, ctx) {
		t.Error("missed the --env-file")
	}
}

func TestDevWatchEnvFileInAnIgnoredDirStillRestages(t *testing.T) {
	root := devWatchCanonicalDir(t)
	ctx := devWatchRootCtx().withEnvFile(root, filepath.Join(root, "build", "staging.env"))

	assertWatchAction(t, "build/staging.env", ctx, watchEnvRestage)
}

func TestDevWatchEnvFileOutsideRootIsMatchedByAbsolutePath(t *testing.T) {
	root := t.TempDir()
	secrets := t.TempDir()
	envFile := filepath.Join(secrets, ".env.staging")
	ctx := devWatchRootCtx().withEnvFile(root, envFile)

	if !slices.Equal(ctx.envPaths, []string{envFile}) {
		t.Fatalf("envPaths = %v", ctx.envPaths)
	}
	assertWatchAction(t, envFile, ctx, watchEnvRestage)
	if !batchIncludesEnvPath([]string{envFile}, ctx) {
		t.Error("missed the --env-file")
	}
	// Other absolute paths are still local package edits.
	assertWatchAction(t, filepath.Join(secrets, "index.ts"), ctx, watchRecompile)
	assertWatchAction(t, ".env", ctx, watchIgnore)
}

func TestDevWatchExternalEnvFileMatchesOnlyItsOwnFile(t *testing.T) {
	root := t.TempDir()
	secrets := t.TempDir()
	envFile := filepath.Join(secrets, ".env.staging")
	devWatchWrite(t, envFile, "OPENAI_API_KEY=test\n")
	external := newExternalEnvFile(root, envFile)
	if external == nil {
		t.Fatal("an env file outside the root is not external")
	}

	if !external.matches(envFile) {
		t.Error("did not match its own path")
	}
	// The watcher can report the canonical directory (`/private/var` on macOS).
	canonical, ok := canonicalize(secrets)
	if !ok {
		t.Fatal("cannot canonicalize the temp directory")
	}
	if !external.matches(filepath.Join(canonical, ".env.staging")) {
		t.Error("did not match its canonical path")
	}
	if external.matches(filepath.Join(secrets, ".env")) {
		t.Error("matched a sibling file")
	}
	if external.matches(filepath.Join(root, ".env.staging")) {
		t.Error("matched a same-named file in the project root")
	}
	if external.isWatchedBy(nil) {
		t.Error("watched by no roots")
	}
}

func TestDevWatchEnvFileUnderTheProjectRootNeedsNoExtraWatch(t *testing.T) {
	root := devWatchCanonicalDir(t)
	if newExternalEnvFile(root, filepath.Join(root, ".env.staging")) != nil {
		t.Error("an env file under the root is external")
	}
}

// `.env*` files are never vendored, so a local package watch alone would drop
// the change; the env file is still matched, just not re-watched.
func TestDevWatchEnvFileInALocalPackageIsMatchedWithoutASecondWatch(t *testing.T) {
	root := t.TempDir()
	pkg := devWatchCanonicalDir(t)
	envFile := filepath.Join(pkg, ".env.staging")
	roots := []string{pkg}

	if got, ok := localPackageWatchPath(roots, envFile); ok {
		t.Errorf("localPackageWatchPath kept %q", got)
	}
	external := newExternalEnvFile(root, envFile)
	if external == nil {
		t.Fatal("an env file outside the root is not external")
	}
	if !external.isWatchedBy(roots) {
		t.Error("not covered by the package root")
	}
	if !external.matches(envFile) {
		t.Error("did not match its own path")
	}
}

// The tests below have no Rust counterpart: they cover the per-directory
// watching that stands in for notify's recursive watches.

// devWatchStart starts a watcher that is closed with the test.
func devWatchStart(t *testing.T, root string, packages []string, envFile string) *projectWatcher {
	t.Helper()
	watcher, err := startProjectWatcher(root, packages, envFile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(watcher.close)
	return watcher
}

// devWatchAwait polls until every wanted path has been reported and returns
// everything reported up to then.
func devWatchAwait(t *testing.T, watcher *projectWatcher, want ...string) []string {
	t.Helper()
	missing := map[string]struct{}{}
	for _, path := range want {
		missing[path] = struct{}{}
	}
	var seen []string
	deadline := time.Now().Add(20 * time.Second)
	for len(missing) > 0 {
		if time.Now().After(deadline) {
			t.Fatalf("no change reported for %v; saw %v", slices.Sorted(maps.Keys(missing)), seen)
		}
		poll := watcher.recvTimeout(250 * time.Millisecond)
		switch poll.kind {
		case watchPollDisconnected:
			t.Fatal("watcher disconnected")
		case watchPollPaths:
			if !slices.IsSortedFunc(poll.paths, comparePaths) {
				t.Errorf("batch is not sorted: %v", poll.paths)
			}
			seen = append(seen, poll.paths...)
			for _, path := range poll.paths {
				delete(missing, path)
			}
		}
	}
	return seen
}

func TestDevWatchReportsProjectChangesRelativeToTheRoot(t *testing.T) {
	root := devWatchCanonicalDir(t)
	devWatchWrite(t, filepath.Join(root, "agent.ts"), "one\n")
	devWatchWrite(t, filepath.Join(root, "tools", "query.ts"), "one\n")
	devWatchWrite(t, filepath.Join(root, "skills", "release", "build", "template.md"), "one\n")
	devWatchWrite(t, filepath.Join(root, "node_modules", "zod", "index.js"), "one\n")
	watcher := devWatchStart(t, root, nil, "")

	if poll := watcher.recvTimeout(50 * time.Millisecond); poll.kind != watchPollTimeout {
		t.Fatalf("poll before any change = %+v, want a timeout", poll)
	}

	// The ignored write comes first, so it would be in the batch if its
	// directory were watched.
	devWatchWrite(t, filepath.Join(root, "node_modules", "zod", "index.js"), "two\n")
	devWatchWrite(t, filepath.Join(root, "agent.ts"), "two\n")
	devWatchWrite(t, filepath.Join(root, "tools", "query.ts"), "two\n")
	devWatchWrite(t, filepath.Join(root, "skills", "release", "build", "template.md"), "two\n")
	seen := devWatchAwait(t, watcher,
		"agent.ts",
		filepath.Join("tools", "query.ts"),
		filepath.Join("skills", "release", "build", "template.md"),
	)
	for _, path := range seen {
		if filepath.IsAbs(path) || pathStartsWith(path, "node_modules") {
			t.Errorf("reported %q", path)
		}
	}
}

func TestDevWatchReportsFilesInNewAndReplacedDirectories(t *testing.T) {
	root := devWatchCanonicalDir(t)
	devWatchWrite(t, filepath.Join(root, "agent.ts"), "one\n")
	watcher := devWatchStart(t, root, nil, "")

	// Written right after the directories appear, before they can be watched.
	nested := filepath.Join("tools", "search", "index.ts")
	devWatchWrite(t, filepath.Join(root, nested), "one\n")
	devWatchAwait(t, watcher, nested)

	// The new directories are watched from then on.
	devWatchWrite(t, filepath.Join(root, nested), "two\n")
	devWatchAwait(t, watcher, nested)

	// A directory deleted and created again under the same name is watched
	// again.
	if err := os.RemoveAll(filepath.Join(root, "tools")); err != nil {
		t.Fatal(err)
	}
	devWatchAwait(t, watcher, "tools")
	added := filepath.Join("tools", "query.ts")
	devWatchWrite(t, filepath.Join(root, added), "one\n")
	devWatchAwait(t, watcher, added)
	devWatchWrite(t, filepath.Join(root, added), "two\n")
	devWatchAwait(t, watcher, added)
}

func TestDevWatchReportsEnvFilesOutsideAndInIgnoredDirs(t *testing.T) {
	t.Run("outside the root", func(t *testing.T) {
		root := devWatchCanonicalDir(t)
		envFile := filepath.Join(t.TempDir(), ".env.staging")
		devWatchWrite(t, envFile, "A=1\n")
		watcher := devWatchStart(t, root, nil, envFile)
		ctx := devWatchRootCtx().withEnvFile(root, envFile)

		devWatchWrite(t, envFile, "A=2\n")
		seen := devWatchAwait(t, watcher, envFile)
		if !batchIncludesEnvPath(seen, ctx) {
			t.Errorf("batch %v does not include the env file", seen)
		}
	})
	t.Run("in an ignored directory", func(t *testing.T) {
		root := devWatchCanonicalDir(t)
		envFile := filepath.Join(root, "build", "staging.env")
		devWatchWrite(t, envFile, "A=1\n")
		watcher := devWatchStart(t, root, nil, envFile)
		ctx := devWatchRootCtx().withEnvFile(root, envFile)

		devWatchWrite(t, envFile, "A=2\n")
		seen := devWatchAwait(t, watcher, filepath.Join("build", "staging.env"))
		if got := classifyWatchPaths(seen, ctx); got != watchEnvRestage {
			t.Errorf("classifyWatchPaths(%v) = %d, want an env restage", seen, got)
		}
	})
}

func TestDevWatchUpdateLocalPackagesSwitchesPackageRoots(t *testing.T) {
	root := devWatchCanonicalDir(t)
	oldPackage := devWatchCanonicalDir(t)
	newPackage := devWatchCanonicalDir(t)
	oldFile := filepath.Join(oldPackage, "src", "index.ts")
	newFile := filepath.Join(newPackage, "src", "index.ts")
	skipped := filepath.Join(newPackage, "node_modules", "zod", "index.js")
	for _, path := range []string{filepath.Join(root, "agent.ts"), oldFile, newFile, skipped} {
		devWatchWrite(t, path, "one\n")
	}
	watcher := devWatchStart(t, root, []string{oldPackage}, "")

	devWatchWrite(t, oldFile, "two\n")
	devWatchAwait(t, watcher, oldFile)

	if err := watcher.updateLocalPackages([]string{newPackage}); err != nil {
		t.Fatal(err)
	}
	devWatchWrite(t, oldFile, "three\n")
	devWatchWrite(t, skipped, "two\n")
	devWatchWrite(t, newFile, "two\n")
	devWatchWrite(t, filepath.Join(root, "agent.ts"), "two\n")
	seen := devWatchAwait(t, watcher, newFile, "agent.ts")
	for _, path := range seen {
		if path == oldFile || path == skipped {
			t.Errorf("reported %q", path)
		}
	}
}

func TestDevWatchStartFailsForAMissingRoot(t *testing.T) {
	_, err := startProjectWatcher(filepath.Join(t.TempDir(), "missing"), nil, "")
	if err == nil {
		t.Fatal("watching a missing root succeeded")
	}
	if want := "failed to register project file watches: "; len(err.Error()) < len(want) || err.Error()[:len(want)] != want {
		t.Errorf("error = %q, want the prefix %q", err, want)
	}
}

func TestDevWatchCloseDisconnectsPolls(t *testing.T) {
	watcher, err := startProjectWatcher(devWatchCanonicalDir(t), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	watcher.close()
	if poll := watcher.recvTimeout(10 * time.Second); poll.kind != watchPollDisconnected {
		t.Errorf("poll after close = %+v, want disconnected", poll)
	}
}

func TestDevWatchHubInputsFingerprintTracksInstructionsAndSkills(t *testing.T) {
	root := t.TempDir()
	ctx := devWatchRootCtx()
	devWatchWrite(t, filepath.Join(root, "instructions.md"), "be brief\n")
	devWatchWrite(t, filepath.Join(root, "skills", "research", "SKILL.md"), "one\n")
	base := hubInputsFingerprint(root, ctx)
	if base != hubInputsFingerprint(root, ctx) {
		t.Fatal("fingerprint is not stable")
	}

	// Junk and files outside the hub inputs leave it alone.
	devWatchWrite(t, filepath.Join(root, "skills", "research", ".DS_Store"), "junk")
	devWatchWrite(t, filepath.Join(root, "skills", "research", "__pycache__", "x.pyc"), "junk")
	devWatchWrite(t, filepath.Join(root, "agent.ts"), "export {}\n")
	if got := hubInputsFingerprint(root, ctx); got != base {
		t.Error("fingerprint changed for files that are not hub inputs")
	}

	devWatchWrite(t, filepath.Join(root, "skills", "research", "build", "template.md"), "one\n")
	withSkill := hubInputsFingerprint(root, ctx)
	if withSkill == base {
		t.Error("fingerprint ignored a new skill file")
	}
	devWatchWrite(t, filepath.Join(root, "instructions.md"), "be thorough\n")
	if hubInputsFingerprint(root, ctx) == withSkill {
		t.Error("fingerprint ignored an instructions edit")
	}
}
