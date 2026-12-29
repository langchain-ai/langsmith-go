package mda

// Port of the Python-only parts of crates/mda/src/compile/mod.rs: resolving
// the deployment's Python version from `requires-python`, `[tool.mda]` and
// the environment; the checks a sandbox-runtime deployment has to pass; and
// the uv.lock bookkeeping of a refresh build.

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// pythonSeries is a `major.minor` Python release series.
type pythonSeries struct{ major, minor uint32 }

func (s pythonSeries) String() string { return fmt.Sprintf("%d.%d", s.major, s.minor) }

// supportedPythonVersions are the Python series LangGraph ships an image for,
// oldest first.
var supportedPythonVersions = []pythonSeries{{3, 11}, {3, 12}, {3, 13}, {3, 14}}

// defaultPythonSeries is the runtime built when a project declares no
// `requires-python`.
var defaultPythonSeries = pythonSeries{3, 14}

// PythonVersionEnv overrides the Python version a build targets.
const PythonVersionEnv = "MDA_PYTHON_VERSION"

// resolvedPython is a resolved runtime, plus anything the author should know
// about how it was chosen.
type resolvedPython struct {
	// version is `major.minor`, as written into `langgraph.json`.
	version string
	// warning is set when the specifier asked for precision an image tag
	// cannot carry. Returned rather than printed so resolution stays pure.
	warning string
}

// resolvedPythonVersion resolves the deployment target from the environment,
// `[tool.mda]`, or the newest supported series allowed by `requires-python`,
// in that order.
func resolvedPythonVersion(projectRoot string) (resolvedPython, error) {
	config, err := readPyprojectConfig(projectRoot)
	if err != nil {
		return resolvedPython{}, err
	}
	env, hasEnv := os.LookupEnv(PythonVersionEnv)
	return resolvePythonVersion(
		optionalString{config.requiresPython, config.hasRequiresPython},
		optionalString{config.pythonVersion, config.hasPythonVersion},
		optionalString{env, hasEnv},
	)
}

// optionalString is a string that may be absent.
type optionalString struct {
	value string
	set   bool
}

func someString(value string) optionalString { return optionalString{value, true} }

func resolvePythonVersion(requiresPython, configured, env optionalString) (resolvedPython, error) {
	spec := strings.TrimSpace(requiresPython.value)
	hasSpec := requiresPython.set && spec != ""
	var specifiers pepSpecifiers
	if hasSpec {
		parsed, err := parsePepSpecifiers(spec)
		if err != nil {
			return resolvedPython{}, fmt.Errorf(
				"failed to parse requires-python %s in pyproject.toml: %w", rustDebugString(spec), err)
		}
		specifiers = parsed
	}

	raw, source, explicit := "", "", false
	if trimmed := strings.TrimSpace(env.value); env.set && trimmed != "" {
		raw, source, explicit = trimmed, PythonVersionEnv, true
	} else if configured.set {
		raw, source, explicit = strings.TrimSpace(configured.value), "[tool.mda] python-version", true
	}
	var selected pythonSeries
	switch {
	case explicit:
		parsed, err := parsePythonVersion(raw, source)
		if err != nil {
			return resolvedPython{}, err
		}
		if !slices.Contains(supportedPythonVersions, parsed) {
			return resolvedPython{}, fmt.Errorf(
				"Python %s from %s is not supported; LangGraph ships images for %s",
				parsed, source, supportedVersionsList())
		}
		if hasSpec && !seriesCanSatisfy(specifiers, parsed) {
			return resolvedPython{}, fmt.Errorf(
				"%s=%s contradicts requires-python %s in pyproject.toml; `pip install -e .` would fail in the built image",
				source, raw, rustDebugString(spec))
		}
		selected = parsed
	case hasSpec:
		found := false
		for i := len(supportedPythonVersions) - 1; i >= 0; i-- {
			if seriesCanSatisfy(specifiers, supportedPythonVersions[i]) {
				selected, found = supportedPythonVersions[i], true
				break
			}
		}
		if !found {
			return resolvedPython{}, fmt.Errorf(
				"requires-python %s in pyproject.toml allows no Python that LangGraph ships an image for (%s)",
				rustDebugString(spec), supportedVersionsList())
		}
	default:
		selected = defaultPythonSeries
	}
	resolved := resolvedPython{version: selected.String()}
	if hasSpec && !seriesAlwaysSatisfies(specifiers, selected) {
		resolved.warning = fmt.Sprintf(
			"requires-python %s constrains the patch level, which LangGraph images do not pin; "+
				"building Python %s, whose patch comes from the image and may not satisfy it",
			rustDebugString(spec), selected)
	}
	return resolved, nil
}

// seriesCanSatisfy reports whether any stable patch in the series could
// satisfy the specifier.
func seriesCanSatisfy(specifiers pepSpecifiers, series pythonSeries) bool {
	return slices.ContainsFunc(seriesPatchBoundaries(specifiers, series), specifiers.contains)
}

// seriesAlwaysSatisfies reports whether every stable patch in the series
// satisfies the specifier.
func seriesAlwaysSatisfies(specifiers pepSpecifiers, series pythonSeries) bool {
	return !slices.ContainsFunc(seriesPatchBoundaries(specifiers, series), func(probe pepVersion) bool {
		return !specifiers.contains(probe)
	})
}

// seriesPatchBoundaries is the probes that decide a series: for stable
// X.Y.patch versions, a constraint can change membership only at its patch
// boundary or the next patch. Checking those points and patch zero covers
// each interval, including exact pins, exclusions, and bounded ranges.
func seriesPatchBoundaries(specifiers pepSpecifiers, series pythonSeries) []pepVersion {
	patches := []uint64{0}
	for _, specifier := range specifiers {
		release := specifier.version.release
		if len(release) >= 2 && release[0] == uint64(series.major) && release[1] == uint64(series.minor) {
			var patch uint64
			if len(release) > 2 {
				patch = release[2]
			}
			patches = append(patches, patch)
			if patch != ^uint64(0) {
				patches = append(patches, patch+1)
			}
		}
	}
	slices.Sort(patches)
	patches = slices.Compact(patches)
	probes := make([]pepVersion, 0, len(patches))
	for _, patch := range patches {
		probes = append(probes, newPepVersion(uint64(series.major), uint64(series.minor), patch))
	}
	return probes
}

func supportedVersionsList() string {
	names := make([]string, 0, len(supportedPythonVersions))
	for _, series := range supportedPythonVersions {
		names = append(names, series.String())
	}
	return strings.Join(names, ", ")
}

// parsePythonVersion parses a bare `major.minor` runtime version from an
// explicit override.
//
// Rebuilding the output from the parsed integers is what keeps the value safe
// to interpolate into `_INTERNAL_docker_tag`: registry syntax (`/`, `:`,
// `@`), whitespace, and tag suffixes like `-wolfi` cannot survive it, so an
// override can never redirect the image reference somewhere else.
func parsePythonVersion(raw, source string) (pythonSeries, error) {
	parts := strings.Split(raw, ".")
	if len(parts) != 2 {
		return pythonSeries{}, fmt.Errorf(
			"invalid Python version %s from %s: use bare `major.minor` (e.g. \"3.14\"), "+
				"without a patch version or image suffix", rustDebugString(raw), source)
	}
	major, errMajor := parseRustU32(parts[0])
	minor, errMinor := parseRustU32(parts[1])
	if errMajor != nil || errMinor != nil {
		return pythonSeries{}, fmt.Errorf(
			"invalid Python version %s from %s: `major.minor` components must be numbers (e.g. \"3.14\")",
			rustDebugString(raw), source)
	}
	return pythonSeries{major, minor}, nil
}

// parseRustU32 is `str::parse::<u32>`: an optional `+`, then ASCII digits.
func parseRustU32(text string) (uint32, error) {
	text = strings.TrimPrefix(text, "+")
	if text == "" || strings.ContainsFunc(text, func(r rune) bool { return r < '0' || r > '9' }) {
		return 0, errors.New("invalid digit")
	}
	n, err := strconv.ParseUint(text, 10, 32)
	return uint32(n), err
}

// CheckSandboxRuntimeSupported refuses what a sandbox deployment can't run
// yet. Deploy checks it before it writes anything (Context Hub included), and
// compile again. It reads only the project's files.
//
//   - Schedules: every schedule's runs carry context, which the sandbox
//     deployments cron API refuses.
//   - Slack on the Channel Service: its approval and sign-in cards, status and
//     post-once reply records go through an in-process Agent Server, which a
//     thread program doesn't have.
//   - A browser: its handoff starts runs of a watcher graph on an in-process
//     Agent Server, which a thread program doesn't have.
func CheckSandboxRuntimeSupported(project *Project) error {
	if len(languageDirEntries(project, "schedules")) > 0 {
		return errors.New(
			"a sandbox deployment can't run schedules yet: its cron API refuses the context " +
				"a schedule's runs carry. Remove the schedules or the `[tool.mda] runtime = " +
				"\"sandbox\"` setting")
	}
	if project.Language == Python {
		channels, err := scanExportedChannels(project)
		if err != nil {
			return err
		}
		if channels.slackChannelService {
			return errors.New(
				"Slack on the Channel Service (`channels.slack(transport=\"channel_service\")`) " +
					"is not yet supported on the sandbox runtime, coming soon. Use the default " +
					"Trigger Server Slack channel, or remove the `[tool.mda] runtime = \"sandbox\"` " +
					"setting")
		}
	}
	if _, ok := findBrowserEntry(project); ok {
		return errors.New(
			"a sandbox deployment can't hand off a browser yet: the handoff runs on an " +
				"Agent Server, which serves no thread program. Remove the root browser " +
				"declaration or the `[tool.mda] runtime = \"sandbox\"` setting")
	}
	return nil
}

// sandboxRefusedAsyncSubagentKeys are the async subagent keys a sandbox
// deployment refuses, each with what replaces it there.
var sandboxRefusedAsyncSubagentKeys = [...]struct{ key, instead string }{
	{"notify_parent", "the agent always hears when a task ends, as a message in its conversation"},
	{"webhook", "a sandbox deployment calls no webhook when a task ends; the agent hears of it as a " +
		"message in its conversation"},
	{"update_strategy", "a message to a running task is delivered as the task's own steering decides, or as " +
		"`message_task`'s `delivery` asks"},
}

// checkSandboxAsyncSubagents refuses an async subagent spec that sets a key a
// sandbox deployment can't honour, naming the key and what to do instead.
func checkSandboxAsyncSubagents(specs []AsyncSubagentKeys) error {
	for _, spec := range specs {
		for _, refused := range sandboxRefusedAsyncSubagentKeys {
			if !slices.Contains(spec.Keys, refused.key) {
				continue
			}
			which := "an async subagent"
			if spec.Name != nil {
				which = fmt.Sprintf("async subagent `%s`", *spec.Name)
			}
			return fmt.Errorf(
				"%s sets `%s`, which a sandbox deployment doesn't take: %s. "+
					"Remove `%s` from the subagent, or the `[tool.mda] runtime = \"sandbox\"` setting",
				which, refused.key, refused.instead, refused.key,
			)
		}
	}
	return nil
}

// CheckSandboxDeployment is everything a sandbox deployment refuses that its
// project's files show: CheckSandboxRuntimeSupported, async subagent keys it
// can't honour, and a sandbox declaration its thread box can't honour. Deploy
// runs it before it changes anything remote, and compile again for any other
// caller.
func CheckSandboxDeployment(project *Project, agent AgentStaticConfig) error {
	if err := CheckSandboxRuntimeSupported(project); err != nil {
		return err
	}
	if err := checkSandboxAsyncSubagents(agent.AsyncSubagentKeys); err != nil {
		return err
	}
	return checkThreadBoxSandbox(project)
}

// ProjectAgentRuntime is where the project's deployment runs, from
// `[tool.mda] runtime`; only a Python project can run as a thread program.
func ProjectAgentRuntime(project *Project) (AgentRuntime, error) {
	if project.Language != Python {
		return AgentRuntimeAgentServer, nil
	}
	config, err := readPyprojectConfig(project.Root)
	if err != nil {
		return AgentRuntimeAgentServer, err
	}
	return config.runtime, nil
}

// isBuildOwnedLockfile reports the lockfiles the copy loop leaves alone.
//
// The build generates package-lock.json itself. A Python refresh skips
// `uv.lock` while the author's copy is unchanged: `mda dev` runs `uv sync` in
// the build directory, which rewrites the lock there, and copying the
// author's lock back on every source-only refresh would dirty the deps stamp
// and bounce the LangGraph worker.
//
// The author's last-copied lock is recorded in lockInputMarker. A refresh
// copies `uv.lock` again only when that marker no longer matches, so an
// intentional author lock edit still reaches `uv sync`.
func isBuildOwnedLockfile(rel string, project *Project, mode CompileMode, outDir string) bool {
	if project.Language == TypeScript {
		return rel == "package-lock.json"
	}
	if mode != CompileRefresh || rel != "uv.lock" {
		return false
	}
	if !isRegularFile(filepath.Join(outDir, rel)) {
		return false
	}
	return pythonAuthorLockUnchanged(project.Root, outDir)
}

// pythonAuthorLockUnchanged reports whether the project `uv.lock` still
// matches the last copy recorded in the build. A missing marker (an upgraded
// CLI over an older build) is treated as unchanged so the first refresh does
// not clobber a synced lock.
func pythonAuthorLockUnchanged(projectRoot, outDir string) bool {
	author, err := os.ReadFile(filepath.Join(projectRoot, "uv.lock"))
	if err != nil {
		return true
	}
	marker, err := os.ReadFile(filepath.Join(outDir, lockInputMarker))
	if err != nil {
		return true
	}
	return bytes.Equal(marker, author)
}

// recordPythonLockInput remembers the author's `uv.lock` bytes so a later
// refresh can tell a source-only rebuild from an intentional lock edit.
func recordPythonLockInput(project *Project, outDir string) error {
	if project.Language != Python {
		return nil
	}
	author := filepath.Join(project.Root, "uv.lock")
	if !isRegularFile(author) {
		return nil
	}
	contents, err := os.ReadFile(author)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", author, err)
	}
	_, err = writeIfChanged(filepath.Join(outDir, lockInputMarker), contents)
	return err
}
