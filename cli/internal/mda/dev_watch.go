package mda

// Port of crates/mda/src/dev/watch.rs: project-root file classification and
// debounced watching for `mda dev`.
//
// LangGraph only watches `.mda/dev`. This file watches the authoring tree,
// classifies each change, and tells `dev` whether to recompile, sync the local
// Context Hub mock, restage env, or ignore the event.
//
// The Rust CLI watches each root recursively through the notify crate. fsnotify
// watches one directory at a time, so projectWatcher registers every directory
// under a root itself, skipping the ones whose changes are always ignored, and
// follows directories as they appear and disappear.

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"
)

// watchDebounce is the window for coalescing editor save storms.
const watchDebounce = 200 * time.Millisecond

// watchAction is the action to take for one or more project-root file
// changes. The values are ordered weakest to strongest.
type watchAction int

const (
	// watchIgnore: nothing relevant changed.
	watchIgnore watchAction = iota
	// watchEnvRestage restages the project env file (`.env` / `.env.local`,
	// or `--env-file`) into `.mda/dev`.
	watchEnvRestage
	// watchHubSync syncs `skills/**` into the local Context Hub mock (no
	// worker reload).
	watchHubSync
	// watchHubSyncReload syncs hub content that the running worker must
	// re-read (`instructions.md`).
	watchHubSyncReload
	// watchRecompile compiles incrementally into `.mda/dev` (LangGraph reload
	// picks it up).
	watchRecompile
)

// coalesce prefers the strongest action when several paths change in one
// burst.
func (a watchAction) coalesce(b watchAction) watchAction { return max(a, b) }

// watchClassifyContext is the paths that map to hub sync or env restage
// rather than a graph rebuild.
type watchClassifyContext struct {
	// instructionsRel is the deploy-owned instructions path relative to the
	// project root (usually `instructions.md`, or next to a nested agent
	// entry).
	instructionsRel string
	// skillsRel is the deploy-owned skills directory relative to the project
	// root.
	skillsRel string
	// envPaths are the batch paths that restage env: `.env` / `.env.local`,
	// or the `--env-file`, relative when it lives under the project root,
	// else absolute (as projectWatcher reports it).
	envPaths []string
}

// defaultEnvFiles are the env files `mda dev` stages when no `--env-file` is
// given.
var defaultEnvFiles = []string{".env", ".env.local"}

// watchClassifyContextFromAgentFile builds the classify context from the
// agent entry path, relative to the project root.
func watchClassifyContextFromAgentFile(agentFile string) watchClassifyContext {
	instructionsRel, skillsRel := InstructionsFile, SkillsDir
	if parent := filepath.Dir(agentFile); parent != "." {
		instructionsRel = filepath.Join(parent, InstructionsFile)
		skillsRel = filepath.Join(parent, SkillsDir)
	}
	return watchClassifyContext{
		instructionsRel: instructionsRel,
		skillsRel:       skillsRel,
		envPaths:        slices.Clone(defaultEnvFiles),
	}
}

// withEnvFile restages on `--env-file` changes instead of `.env` /
// `.env.local`. An empty envFile leaves the defaults.
func (c watchClassifyContext) withEnvFile(projectRoot, envFile string) watchClassifyContext {
	if envFile == "" {
		return c
	}
	path, ok := relativizeWatchPath(projectRoot, envFile)
	if !ok {
		path = filepath.Clean(envFile)
	}
	c.envPaths = []string{path}
	return c
}

// cleanWatchPath normalizes a batch path so two spellings of it compare
// equal. The empty path (the watched root itself) stays empty.
func cleanWatchPath(path string) string {
	if path == "" {
		return ""
	}
	if path = filepath.Clean(path); path == "." {
		return ""
	}
	return path
}

// classifyWatchPath classifies a path relative to the project root.
func classifyWatchPath(rel string, ctx watchClassifyContext) watchAction {
	rel = cleanWatchPath(rel)
	// First: an `--env-file` may sit outside the root, under `skills/`, or
	// in a directory the project denylist skips.
	if isEnvWatchPath(rel, ctx) {
		return watchEnvRestage
	}
	if filepath.IsAbs(rel) {
		return watchRecompile
	}
	// Skills must be classified before the project denylist: names like
	// `build` / `dist` / `evals` / `memories` are valid under `skills/**`
	// (same rule as skills sync / Context Hub collection).
	if pathStartsWith(rel, ctx.skillsRel) {
		if shouldIgnoreSkillWatchPath(rel) {
			return watchIgnore
		}
		return watchHubSync
	}
	if shouldIgnoreWatchPath(rel) {
		return watchIgnore
	}
	if rel == ctx.instructionsRel {
		return watchHubSyncReload
	}
	return watchRecompile
}

// classifyWatchPaths reduces a batch of relative paths to a single action.
func classifyWatchPaths(paths []string, ctx watchClassifyContext) watchAction {
	action := watchIgnore
	for _, path := range paths {
		action = action.coalesce(classifyWatchPath(path, ctx))
	}
	return action
}

func shouldIgnoreWatchPath(rel string) bool {
	if rel == "" {
		return true
	}
	if slices.ContainsFunc(pathComponents(rel), isIgnoredDir) {
		return true
	}
	return isIgnoredFile(rel) || isJunkFile(rel) || isCodingAgentFile(rel)
}

// shouldIgnoreSkillWatchPath is the junk-only filter for paths under
// `skills/**` (not the project denylist).
func shouldIgnoreSkillWatchPath(rel string) bool {
	if rel == "" {
		return true
	}
	return slices.ContainsFunc(pathComponents(rel), isJunkDir) || isJunkFile(rel)
}

// batchIncludesEnvPath reports whether any path in the batch is the staged
// env file.
func batchIncludesEnvPath(paths []string, ctx watchClassifyContext) bool {
	return slices.ContainsFunc(paths, func(path string) bool {
		return isEnvWatchPath(cleanWatchPath(path), ctx)
	})
}

func isEnvWatchPath(path string, ctx watchClassifyContext) bool {
	return slices.Contains(ctx.envPaths, path)
}

// externalEnvFile is an `--env-file` outside the project root. Its changes
// are kept as the absolute path withEnvFile stores, so classifyWatchPath can
// match them.
type externalEnvFile struct {
	path string
	// dir is its directory, canonicalized like the project root so the
	// paths a canonical watch reports strip against it directly.
	dir string
}

// newExternalEnvFile returns nil when the file lives under the project root,
// whose changes already relativize.
func newExternalEnvFile(projectRoot, envFile string) *externalEnvFile {
	if _, ok := relativizeWatchPath(projectRoot, envFile); ok {
		return nil
	}
	envFile = filepath.Clean(envFile)
	dir := filepath.Dir(envFile)
	if dir == envFile {
		return nil
	}
	if resolved, ok := canonicalize(dir); ok {
		dir = resolved
	}
	return &externalEnvFile{path: envFile, dir: dir}
}

func (e *externalEnvFile) matches(path string) bool {
	name := filepath.Base(e.path)
	if filepath.Base(path) != name {
		return false
	}
	rel, ok := relativizeWatchPath(e.dir, path)
	return ok && rel == name
}

// isWatchedBy reports whether a recursive local-package watch already covers
// the file's directory, which then needs no watch of its own.
func (e *externalEnvFile) isWatchedBy(localPackageRoots []string) bool {
	return slices.ContainsFunc(localPackageRoots, func(root string) bool {
		return pathStartsWith(e.dir, root)
	})
}

// hubInputsFingerprint is a fingerprint of the deploy-owned hub inputs
// (instructions + skills tree): SHA-256 over their paths and contents.
//
// It is used to skip no-op hub syncs when the watcher reports spurious
// modifies (or atime-like noise that still arrives as a change on some
// platforms).
func hubInputsFingerprint(projectRoot string, ctx watchClassifyContext) string {
	hasher := sha256.New()
	writeField := func(data []byte) {
		var size [8]byte
		binary.BigEndian.PutUint64(size[:], uint64(len(data)))
		hasher.Write(size[:])
		hasher.Write(data)
	}
	hashFileIfPresent := func(path string) {
		writeField([]byte(path))
		if data, err := os.ReadFile(path); err == nil {
			hasher.Write([]byte{1})
			writeField(data)
		} else {
			hasher.Write([]byte{0})
		}
	}

	hashFileIfPresent(filepath.Join(projectRoot, ctx.instructionsRel))
	skills := filepath.Join(projectRoot, ctx.skillsRel)
	if info, err := os.Stat(skills); err == nil && info.IsDir() {
		var files []string
		var walk func(dir, rel string)
		walk = func(dir, rel string) {
			entries, err := os.ReadDir(dir)
			if err != nil {
				return
			}
			for _, entry := range entries {
				name := entry.Name()
				switch {
				case entry.IsDir():
					if !isJunkDir(name) {
						walk(filepath.Join(dir, name), filepath.Join(rel, name))
					}
				case entry.Type().IsRegular() && !isJunkFile(name):
					files = append(files, filepath.Join(rel, name))
				}
			}
		}
		walk(skills, "")
		slices.SortFunc(files, comparePaths)
		for _, rel := range files {
			writeField([]byte(rel))
			hashFileIfPresent(filepath.Join(skills, rel))
		}
	}
	return hex.EncodeToString(hasher.Sum(nil))
}

// relativizeWatchPath relativizes a watch event path against the project
// root. The root itself relativizes to the empty path.
func relativizeWatchPath(projectRoot, path string) (string, bool) {
	abs := path
	if !filepath.IsAbs(path) {
		abs = filepath.Join(projectRoot, path)
	}
	if rel, ok := stripWatchPrefix(filepath.Clean(abs), filepath.Clean(projectRoot)); ok {
		return rel, true
	}
	// The watcher may yield a non-canonical absolute path while the project
	// root is canonical; retry with both sides resolved.
	root, ok := canonicalize(projectRoot)
	if !ok {
		return "", false
	}
	resolved, ok := canonicalize(abs)
	if !ok {
		return "", false
	}
	return stripWatchPrefix(resolved, root)
}

// stripWatchPrefix is Path::strip_prefix: path relative to root when root is
// path or one of its ancestors, compared by whole components.
func stripWatchPrefix(path, root string) (string, bool) {
	if path == root {
		return "", true
	}
	if !pathStartsWith(path, root) {
		return "", false
	}
	return strings.TrimLeft(strings.TrimPrefix(path, root), string(filepath.Separator)), true
}

// localPackageWatchPath keeps a change inside a local package root as an
// absolute path, so classifyWatchPath can tell it apart from project-relative
// paths.
func localPackageWatchPath(roots []string, path string) (string, bool) {
	for _, root := range roots {
		if rel, ok := stripWatchPrefix(path, root); ok && IsVendoredPath(rel) {
			return path, true
		}
	}
	return "", false
}

// isContentChange reports whether an event changes what a file or directory
// holds or is. fsnotify reports no access-only events (opens, reads, closes),
// which would otherwise re-trigger a hub sync forever on some platforms, so
// every operation it does report counts; attribute changes (Chmod) count as
// they do in the Rust CLI.
func isContentChange(op fsnotify.Op) bool {
	return op&(fsnotify.Create|fsnotify.Write|fsnotify.Remove|fsnotify.Rename|fsnotify.Chmod) != 0
}

// watchMode says whether a watched root covers its whole tree.
type watchMode int

const (
	watchRecursive watchMode = iota
	watchNonRecursive
)

// watchedPath is one registered watch root.
type watchedPath struct {
	path string
	mode watchMode
}

// watchOp registers (watch) or releases (unwatch) one watch root.
type watchOp struct {
	unwatch bool
	path    string
	mode    watchMode
}

// watchUpdates is the ordered operations that turn the current watch roots
// into the project root, each local package root, and the directory of an
// external env file no package root covers.
//
// A recursive root that a new ancestor root replaces is released only after
// the ancestor is registered, so its tree stays watched throughout; every
// other obsolete root is released before anything is added.
func watchUpdates(current []watchedPath, projectRoot string, localPackageRoots []string, externalEnv *externalEnvFile) []watchOp {
	desired := map[string]watchMode{projectRoot: watchRecursive}
	for _, root := range localPackageRoots {
		desired[root] = watchRecursive
	}
	if externalEnv != nil && !externalEnv.isWatchedBy(localPackageRoots) {
		desired[externalEnv.dir] = watchNonRecursive
	}

	var obsolete []watchedPath
	current = slices.Clone(current)
	slices.SortFunc(current, func(left, right watchedPath) int { return comparePaths(right.path, left.path) })
	for _, watch := range current {
		mode, wanted := desired[watch.path]
		switch {
		case !wanted:
			obsolete = append(obsolete, watch)
		case mode == watch.mode:
			delete(desired, watch.path)
		}
	}

	var ops, coveredRemovals []watchOp
	coveringAdditions := map[string]struct{}{}
	for _, watch := range obsolete {
		covering, covered := "", false
		if watch.mode == watchRecursive {
			for child, ancestor := watch.path, filepath.Dir(watch.path); ancestor != child; child, ancestor = ancestor, filepath.Dir(ancestor) {
				if mode, ok := desired[ancestor]; ok && mode == watchRecursive && sameWatchVolume(ancestor, watch.path) {
					covering, covered = ancestor, true
					break
				}
			}
		}
		if covered {
			coveringAdditions[covering] = struct{}{}
			coveredRemovals = append(coveredRemovals, watchOp{unwatch: true, path: watch.path})
		} else {
			ops = append(ops, watchOp{unwatch: true, path: watch.path})
		}
	}
	for _, path := range sortedWatchPaths(coveringAdditions) {
		ops = append(ops, watchOp{path: path, mode: watchRecursive})
	}
	ops = append(ops, coveredRemovals...)
	for path := range coveringAdditions {
		delete(desired, path)
	}
	for _, path := range sortedWatchPaths(desired) {
		ops = append(ops, watchOp{path: path, mode: desired[path]})
	}
	return ops
}

func sortedWatchPaths[V any](paths map[string]V) []string {
	sorted := make([]string, 0, len(paths))
	for path := range paths {
		sorted = append(sorted, path)
	}
	slices.SortFunc(sorted, comparePaths)
	return sorted
}

// watchesProjectDir reports whether a directory at rel under the project root
// can hold a change that is not ignored. Under any `skills` directory only
// junk directories are skipped, since the project denylist's names are valid
// skill content there; elsewhere the project denylist applies.
func watchesProjectDir(rel string) bool {
	components := pathComponents(rel)
	for i, component := range components {
		if component == SkillsDir {
			return !slices.ContainsFunc(components[i+1:], isJunkDir)
		}
		if isIgnoredDir(component) {
			return false
		}
	}
	return true
}

// watchesPackageDir reports whether a directory at rel under a local package
// root can hold a vendored file.
func watchesPackageDir(rel string) bool {
	return !slices.ContainsFunc(pathComponents(rel), func(component string) bool {
		return slices.Contains(skippedPackageDirs, component)
	})
}

// watchPollKind is the outcome of polling the project watcher.
type watchPollKind int

const (
	// watchPollTimeout: no batch arrived in time.
	watchPollTimeout watchPollKind = iota
	// watchPollDisconnected: the watcher has stopped.
	watchPollDisconnected
	// watchPollPaths: a debounced batch arrived.
	watchPollPaths
)

// watchPoll is the result of polling the project watcher. paths is set for
// watchPollPaths: sorted, relative to the project root, or absolute for a
// local package file or an env file outside the root.
type watchPoll struct {
	kind  watchPollKind
	paths []string
}

// projectWatcher is a debounced recursive watcher over a project root.
type projectWatcher struct {
	watcher     *fsnotify.Watcher
	projectRoot string
	externalEnv *externalEnvFile
	// envDir is the directory of an `--env-file` under the project root. It
	// is watched even inside a directory whose other changes are ignored.
	envDir  string
	batches chan []string
	done    chan struct{}

	// mu guards the fields below, shared by the event loop and
	// updateLocalPackages.
	mu                sync.Mutex
	localPackageRoots []string
	// roots are the registered watch roots, as watchUpdates sees them.
	roots map[string]watchMode
	// dirs are the directories fsnotify watches for those roots.
	dirs map[string]struct{}
}

// startProjectWatcher starts watching projectRoot and each local package root
// recursively, plus the directory of an `--env-file` (envFile, empty for
// none) that lives outside them.
func startProjectWatcher(projectRoot string, localPackageRoots []string, envFile string) (*projectWatcher, error) {
	watcher, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, fmt.Errorf("failed to start project file watcher: %w", err)
	}
	w := &projectWatcher{
		watcher:           watcher,
		projectRoot:       filepath.Clean(projectRoot),
		batches:           make(chan []string),
		done:              make(chan struct{}),
		localPackageRoots: cleanWatchRoots(localPackageRoots),
		roots:             map[string]watchMode{},
		dirs:              map[string]struct{}{},
	}
	// The directory, not the file: an editor's atomic save replaces the
	// file, and a watch on the old inode would go quiet after one save.
	if envFile != "" {
		w.externalEnv = newExternalEnvFile(w.projectRoot, envFile)
		if rel, ok := relativizeWatchPath(w.projectRoot, envFile); ok {
			w.envDir = filepath.Join(w.projectRoot, filepath.Dir(rel))
		}
	}
	if err := w.apply(watchUpdates(nil, w.projectRoot, w.localPackageRoots, w.externalEnv)); err != nil {
		_ = watcher.Close()
		return nil, fmt.Errorf("failed to register project file watches: %w", err)
	}
	if w.envDir != "" {
		// Best effort: the directory may not exist yet.
		_ = w.addDir(w.envDir)
	}
	go w.run()
	return w, nil
}

func cleanWatchRoots(roots []string) []string {
	cleaned := make([]string, 0, len(roots))
	for _, root := range roots {
		cleaned = append(cleaned, filepath.Clean(root))
	}
	return cleaned
}

// updateLocalPackages refreshes the watch roots in place, releasing obsolete
// registrations before adding new ones.
func (w *projectWatcher) updateLocalPackages(roots []string) error {
	roots = cleanWatchRoots(roots)
	w.mu.Lock()
	defer w.mu.Unlock()
	current := make([]watchedPath, 0, len(w.roots))
	for path, mode := range w.roots {
		current = append(current, watchedPath{path: path, mode: mode})
	}
	ops := watchUpdates(current, w.projectRoot, roots, w.externalEnv)
	w.localPackageRoots = roots
	if err := w.apply(ops); err != nil {
		return fmt.Errorf("failed to update local package file watches: %w", err)
	}
	return nil
}

// recvTimeout blocks until the next debounced batch, a timeout, or watcher
// disconnect.
func (w *projectWatcher) recvTimeout(timeout time.Duration) watchPoll {
	poll := func(paths []string, ok bool) watchPoll {
		if !ok {
			return watchPoll{kind: watchPollDisconnected}
		}
		return watchPoll{kind: watchPollPaths, paths: paths}
	}
	// A batch that is already waiting wins over an elapsed timeout.
	select {
	case paths, ok := <-w.batches:
		return poll(paths, ok)
	default:
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case paths, ok := <-w.batches:
		return poll(paths, ok)
	case <-timer.C:
		return watchPoll{kind: watchPollTimeout}
	}
}

// close stops watching and waits for the event loop to exit. Later polls
// report watchPollDisconnected.
func (w *projectWatcher) close() {
	_ = w.watcher.Close()
	<-w.done
}

// apply runs watch operations in order. The caller holds mu, except before
// the event loop starts.
func (w *projectWatcher) apply(ops []watchOp) error {
	for _, op := range ops {
		if op.unwatch {
			delete(w.roots, op.path)
			for dir := range w.dirs {
				if pathStartsWith(dir, op.path) && !w.wantsDir(dir) {
					w.dropDir(dir)
				}
			}
			continue
		}
		w.roots[op.path] = op.mode
		var err error
		if op.mode == watchRecursive {
			err = w.addTree(op.path, true, nil)
		} else {
			err = w.addDir(op.path)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// wantsDir reports whether dir should be watched under the current roots.
func (w *projectWatcher) wantsDir(dir string) bool {
	if _, ok := w.roots[dir]; ok || (w.envDir != "" && dir == w.envDir) {
		return true
	}
	// Changes under the project root are always reported relative to it, so
	// the project's rule decides there even inside a local package root.
	if rel, ok := stripWatchPrefix(dir, w.projectRoot); ok {
		_, watched := w.roots[w.projectRoot]
		return watched && watchesProjectDir(rel)
	}
	for root, mode := range w.roots {
		if mode != watchRecursive {
			continue
		}
		if rel, ok := stripWatchPrefix(dir, root); ok && watchesPackageDir(rel) {
			return true
		}
	}
	return false
}

func (w *projectWatcher) addDir(dir string) error {
	if _, ok := w.dirs[dir]; ok {
		return nil
	}
	if err := w.watcher.Add(dir); err != nil {
		return err
	}
	w.dirs[dir] = struct{}{}
	return nil
}

func (w *projectWatcher) dropDir(dir string) {
	// The watch is already gone when the directory was deleted.
	_ = w.watcher.Remove(dir)
	delete(w.dirs, dir)
}

// addTree watches dir and every wanted directory beneath it, without
// following symlinks below dir. found, when set, receives each entry of the
// tree: the watch on a directory starts before its entries are listed, so an
// entry is either listed here or reported by a later event. A directory below
// the root that vanishes or cannot be read is skipped.
func (w *projectWatcher) addTree(dir string, isRoot bool, found func(path string)) error {
	if err := w.addDir(dir); err != nil {
		if !isRoot && (errors.Is(err, fs.ErrNotExist) || errors.Is(err, fs.ErrPermission)) {
			return nil
		}
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		if entry.IsDir() && !w.wantsDir(path) {
			continue
		}
		if found != nil {
			found(path)
		}
		if entry.IsDir() {
			if err := w.addTree(path, false, found); err != nil {
				return err
			}
		}
	}
	return nil
}

// run is the event loop: it collects changed paths and hands them over as one
// sorted batch once no change has arrived for watchDebounce.
func (w *projectWatcher) run() {
	defer close(w.done)
	defer close(w.batches)
	pending := map[string]struct{}{}
	// queue holds finished batches until the caller polls, so a slow caller
	// never stalls event collection.
	var queue [][]string
	timer := time.NewTimer(watchDebounce)
	timer.Stop()
	for {
		var out chan<- []string
		var next []string
		if len(queue) > 0 {
			out, next = w.batches, queue[0]
		}
		select {
		case event, ok := <-w.watcher.Events:
			if !ok {
				return
			}
			if !isContentChange(event.Op) {
				continue
			}
			w.collect(event, pending)
			timer.Reset(watchDebounce)
		case _, ok := <-w.watcher.Errors:
			if !ok {
				return
			}
		case <-timer.C:
			if len(pending) == 0 {
				continue
			}
			queue = append(queue, sortedWatchPaths(pending))
			pending = map[string]struct{}{}
		case out <- next:
			queue = queue[1:]
		}
	}
}

// collect records the paths one event changes and keeps the directory watches
// in step with the tree.
func (w *projectWatcher) collect(event fsnotify.Event, pending map[string]struct{}) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.record(event.Name, pending)

	if event.Has(fsnotify.Remove) || event.Has(fsnotify.Rename) {
		// A deleted or moved directory takes its watches with it.
		for dir := range w.dirs {
			if dir != w.projectRoot && pathStartsWith(dir, event.Name) {
				w.dropDir(dir)
			}
		}
	}
	// A directory that is new, or back under a watched name, needs watches of
	// its own. Entries created before those watches start raise no event, so
	// they are recorded here.
	if info, err := os.Lstat(event.Name); err == nil && info.IsDir() && w.wantsDir(event.Name) {
		if _, watched := w.dirs[event.Name]; !watched {
			_ = w.addTree(event.Name, false, func(path string) { w.record(path, pending) })
		}
	}
}

// record adds one changed path to the pending batch in the form
// classifyWatchPath expects.
func (w *projectWatcher) record(path string, pending map[string]struct{}) {
	if w.externalEnv != nil && w.externalEnv.matches(path) {
		pending[w.externalEnv.path] = struct{}{}
	} else if rel, ok := relativizeWatchPath(w.projectRoot, path); ok {
		pending[rel] = struct{}{}
	} else if path, ok := localPackageWatchPath(w.localPackageRoots, path); ok {
		pending[path] = struct{}{}
	}
}
