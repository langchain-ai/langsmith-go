package mda

// Port of crates/mda/src/compile/requirements.rs: the connector, MCP
// connection and channel requirements a compiled project declares. They are
// read by importing the generated `_mda_connectors` / `_mda_channels`
// aggregators in a Node (tsx) or Python subprocess that writes a JSON file
// into the build directory.
//
// The install stamps are fingerprints of the manifests an emit tree was
// installed from. They only have to agree with what this CLI wrote earlier, so
// they are SHA-256 here rather than the Rust CLI's SipHash: a build directory
// last used by the other CLI reinstalls its emit dependencies once.

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/procutil"
)

// The emit scripts are the Rust crate's, byte for byte. They carry a .txt
// suffix so source formatters leave them alone.
//
//go:embed emit_scripts
var emitScripts embed.FS

func emitScript(name string) string {
	contents, err := emitScripts.ReadFile("emit_scripts/" + name + ".txt")
	if err != nil {
		panic(err)
	}
	return string(contents)
}

const (
	// ConnectorRequirementsFile is the build-relative path for emitted
	// connector requirements.
	ConnectorRequirementsFile = "connector-manifests.json"
	// ChannelRequirementsFile is the build-relative path for emitted channel
	// requirements.
	ChannelRequirementsFile = "channel-manifests.json"
	// McpConnectionsFile is the build-relative path for emitted MCP
	// connection declarations.
	McpConnectionsFile = "mcp-connections.json"

	// typescriptEmitStamp is the marker inside `node_modules` naming the
	// manifests the emit install came from. Living in the tree it describes,
	// it disappears with it instead of vouching for an install that is gone.
	typescriptEmitStamp = ".mda-emit-deps-stamp"
	// emitTsxSpec is the tsx installed next to the emit deps so runTsx runs
	// it with `node` directly. Without it, emit falls back to `npx --yes
	// tsx`, whose package resolution costs about a second on every emit.
	// Pinned so the emit tree is reproducible; part of the stamp
	// fingerprint, so a bump reinstalls.
	emitTsxSpec = "tsx@4.23.15"
	// pythonEmitStamp is the marker inside pythonEmitSiteDir naming the
	// interpreter and runtime manifest its packages were installed for.
	pythonEmitStamp = ".mda-emit-stamp"

	// reservedConnectionPrefix: connection names under `mda/` belong to MDA.
	// A channel's setup provides them, such as `mda/github-token`, the GitHub
	// App's installation token. They are not workspace connections, so deploy
	// neither checks for them nor creates them.
	reservedConnectionPrefix = "mda/"
)

// ConnectorRequirements maps a connector (or channel) name to the manifest it
// declares, as parsed JSON. Iterate it with sortedKeys for the Rust order.
type ConnectorRequirements map[string]any

// ChannelRequirements has the shape of ConnectorRequirements.
type ChannelRequirements = ConnectorRequirements

func (r ConnectorRequirements) sortedKeys() []string {
	keys := make([]string, 0, len(r))
	for key := range r {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

// McpConnectionEntry is one connection declaration extracted from a live
// `defineMcp(...)` / `define_mcp(...)` module.
type McpConnectionEntry struct {
	ConnectorName string `json:"connector_name"`
	ServerName    string `json:"server_name"`
	URL           string `json:"url"`
	Slug          string `json:"slug"`
	OwnerPolicy   string `json:"owner_policy"`
}

// declaredSlugs is the string entries of manifest[field].
func declaredSlugs(manifest any, field string) []string {
	object, ok := manifest.(map[string]any)
	if !ok {
		return nil
	}
	entries, ok := object[field].([]any)
	if !ok {
		return nil
	}
	var slugs []string
	for _, entry := range entries {
		if slug, ok := entry.(string); ok {
			slugs = append(slugs, slug)
		}
	}
	return slugs
}

func uniqueSorted(values []string) []string {
	slices.Sort(values)
	return slices.Compact(values)
}

func collectDeclared(requirements ConnectorRequirements, field string, keep func(string) bool) []string {
	out := []string{}
	for _, manifest := range requirements {
		for _, slug := range declaredSlugs(manifest, field) {
			if keep == nil || keep(slug) {
				out = append(out, slug)
			}
		}
	}
	return uniqueSorted(out)
}

// RequiredEnvFromConnectorRequirements is the unique `requiredEnv` entries of
// compiled connector requirements, sorted.
func RequiredEnvFromConnectorRequirements(requirements ConnectorRequirements) []string {
	return collectDeclared(requirements, "requiredEnv", nil)
}

func isChannelReservedAgentConnection(slug string) bool {
	return strings.HasPrefix(slug, reservedConnectionPrefix)
}

// ChannelProvidedConnections is the `mda/` agent connections the project's
// channels say their setup provides, such as `mda/github-token`, each with
// the name of the channel that provides it.
func ChannelProvidedConnections(channels ChannelRequirements) map[string]string {
	provided := map[string]string{}
	for _, channel := range channels.sortedKeys() {
		for _, slug := range declaredSlugs(channels[channel], "agentConnections") {
			if isChannelReservedAgentConnection(slug) {
				provided[slug] = channel
			}
		}
	}
	return provided
}

// UnprovidedReservedConnections is the `mda/` agent connections the project's
// connectors read that none of its channels provides, so reading them fails
// at runtime.
func UnprovidedReservedConnections(connectors ConnectorRequirements, channels ChannelRequirements) []string {
	provided := ChannelProvidedConnections(channels)
	return collectDeclared(connectors, "agentConnections", func(slug string) bool {
		_, ok := provided[slug]
		return isChannelReservedAgentConnection(slug) && !ok
	})
}

// ReservedUserConnectionError is why a project cannot declare slug as a user
// connection, or "" when it can: names under `mda/` are agent connections a
// channel's setup provides, and reading an app's token as the person running
// the agent is not supported yet. provided is what ChannelProvidedConnections
// returns.
func ReservedUserConnectionError(slug string, provided map[string]string) string {
	if !isChannelReservedAgentConnection(slug) {
		return ""
	}
	if channel, ok := provided[slug]; ok {
		return fmt.Sprintf(
			"'%s' is not supported as a user connection yet: the %s channel's app "+
				"provides it as an agent connection. Use connections.get(\"%s\", { type: "+
				"\"agent\" }) to act as the app.", slug, channel, slug)
	}
	return fmt.Sprintf(
		"'%s' cannot be a user connection: names under mda/ are reserved for the "+
			"agent connections channels provide. Use connections.get(\"%s\", { type: "+
			"\"agent\" }) for a channel's token, or rename the connection.", slug, slug)
}

// UserConnectionsFromConnectorRequirements is the unique user-owned
// connection slugs of compiled connector requirements, sorted.
func UserConnectionsFromConnectorRequirements(requirements ConnectorRequirements) []string {
	return collectDeclared(requirements, "userConnections", nil)
}

// AgentConnectionsFromConnectorRequirements is the unique agent-owned
// connection slugs of compiled connector requirements, sorted, without the
// ones a channel provides.
func AgentConnectionsFromConnectorRequirements(requirements ConnectorRequirements) []string {
	return collectDeclared(requirements, "agentConnections", func(slug string) bool {
		return !isChannelReservedAgentConnection(slug)
	})
}

// ReferencedConnectionSlugs is the unique connection slugs referenced by
// compiled connector requirements, sorted.
func ReferencedConnectionSlugs(requirements ConnectorRequirements) []string {
	return uniqueSorted(append(
		UserConnectionsFromConnectorRequirements(requirements),
		AgentConnectionsFromConnectorRequirements(requirements)...))
}

// ConnectionOwnerPolicyForSlug resolves the owner policy for one slug from
// compiled connector requirements. ok is false when the slug is absent from
// the manifest or listed under both agent and user ownership.
func ConnectionOwnerPolicyForSlug(requirements ConnectorRequirements, slug string) (policy ConnectionOwnerPolicy, ok bool) {
	isAgent := slices.Contains(AgentConnectionsFromConnectorRequirements(requirements), slug)
	isUser := slices.Contains(UserConnectionsFromConnectorRequirements(requirements), slug)
	switch {
	case isAgent && !isUser:
		return OwnerAgent, true
	case isUser && !isAgent:
		return OwnerUser, true
	}
	return "", false
}

// LoadConnectorRequirements loads the requirements previously written by
// EmitConnectorRequirementsForEntries.
func LoadConnectorRequirements(outDir string) (ConnectorRequirements, error) {
	return loadRequirements(outDir, ConnectorRequirementsFile)
}

// LoadChannelRequirements loads the requirements previously written by
// EmitChannelRequirementsForEntries.
func LoadChannelRequirements(outDir string) (ChannelRequirements, error) {
	return loadRequirements(outDir, ChannelRequirementsFile)
}

// LoadMcpConnectionEntries loads the MCP connection entries previously
// written by EmitMcpConnectionEntriesForEntries.
func LoadMcpConnectionEntries(outDir string) ([]McpConnectionEntry, error) {
	path := filepath.Join(outDir, McpConnectionsFile)
	if _, err := os.Stat(path); err != nil {
		return []McpConnectionEntry{}, nil
	}
	text, err := readUTF8File(path)
	if err != nil {
		return nil, err
	}
	entries := []McpConnectionEntry{}
	if err := json.Unmarshal([]byte(text), &entries); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	return entries, nil
}

func loadRequirements(outDir, fileName string) (ConnectorRequirements, error) {
	path := filepath.Join(outDir, fileName)
	if _, err := os.Stat(path); err != nil {
		return ConnectorRequirements{}, nil
	}
	text, err := readUTF8File(path)
	if err != nil {
		return nil, err
	}
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s must be a JSON object", fileName)
	}
	return ConnectorRequirements(object), nil
}

// emitEntryNames is the sorted, unique names of the discovered modules.
func emitEntryNames(entries []string, kind, duplicate string) ([]string, error) {
	names := make([]string, 0, len(entries))
	for _, rel := range entries {
		name, err := entryStemName(rel, kind)
		if err != nil {
			return nil, err
		}
		if slices.Contains(names, name) {
			return nil, fmt.Errorf(duplicate, name)
		}
		names = append(names, name)
	}
	slices.Sort(names)
	return names, nil
}

// EmitChannelRequirementsForEntries emits channel requirements from the live
// `_mda_channels` aggregator.
func EmitChannelRequirementsForEntries(ctx context.Context, project *Project, outDir string, entries []string) (ChannelRequirements, error) {
	names, err := emitEntryNames(entries, "channel", "duplicate channel name '%s' from channels/")
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		_ = os.Remove(filepath.Join(outDir, ChannelRequirementsFile))
		return ChannelRequirements{}, nil
	}
	if err := runEmit(ctx, project, outDir, emitChannelRequirements); err != nil {
		return nil, err
	}
	return LoadChannelRequirements(outDir)
}

// EmitConnectorRequirementsForEntries imports `_mda_connectors`, calls
// `requirementsFromConnectors` / `requirements_from_connectors`, and writes
// ConnectorRequirementsFile.
//
// Requires a successful compile that vendored `managed-deepagents` and copied
// the project's connector modules into outDir. Not every discovered connector
// declares requirements, so a discovered name missing from the result is not
// an error.
func EmitConnectorRequirementsForEntries(ctx context.Context, project *Project, outDir string, entries []string) (ConnectorRequirements, error) {
	names, err := emitEntryNames(entries, "connector", "duplicate connector name '%s'")
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		_ = os.Remove(filepath.Join(outDir, ConnectorRequirementsFile))
		return ConnectorRequirements{}, nil
	}
	if err := runEmit(ctx, project, outDir, emitConnectorRequirements); err != nil {
		return nil, err
	}
	return LoadConnectorRequirements(outDir)
}

// EmitMcpConnectionEntriesForEntries imports `_mda_connectors`, reads each
// `defineMcp(...)` declaration's named servers, and writes
// McpConnectionsFile.
func EmitMcpConnectionEntriesForEntries(ctx context.Context, project *Project, outDir string, entries []string) ([]McpConnectionEntry, error) {
	names, err := emitEntryNames(entries, "connector", "duplicate connector name '%s'")
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		_ = os.Remove(filepath.Join(outDir, McpConnectionsFile))
		return []McpConnectionEntry{}, nil
	}
	if err := runEmit(ctx, project, outDir, emitMcpConnections); err != nil {
		return nil, err
	}
	return LoadMcpConnectionEntries(outDir)
}

// emitKind is one of the three emit scripts and the words its failures use.
type emitKind struct {
	// script is the emit script's name without its extension, in the build
	// directory and in emit_scripts.
	script, embedded string
	// what names the emit in "failed to emit <what> via ...".
	what string
	// pythonRun names the emit in "failed to run <python> for <pythonRun>".
	pythonRun string
	// typescriptHint and pythonHint close the failure message.
	typescriptHint, pythonHint string
}

var (
	emitConnectorRequirements = emitKind{
		script: "_mda_emit_connector_requirements", embedded: "connector_requirements",
		what: "connector requirements", pythonRun: "connector requirements emit",
		typescriptHint: "Ensure `tools/mcp` exports a valid `mcp` declaration and that project dependencies are installed.",
		pythonHint:     "Install project deps (`uv sync`) and ensure `tools/mcp.py` exports a valid `mcp` declaration.",
	}
	emitMcpConnections = emitKind{
		script: "_mda_emit_mcp_connections", embedded: "mcp_connections",
		what: "MCP connection entries", pythonRun: "MCP connection entry emit",
		typescriptHint: "Ensure `tools/mcp` exports a valid `mcp` declaration and that project dependencies are installed.",
		pythonHint:     "Ensure `tools/mcp` exports a valid `mcp` declaration and that project dependencies are installed.",
	}
	emitChannelRequirements = emitKind{
		script: "_mda_emit_channel_requirements", embedded: "channel_requirements",
		what: "channel requirements", pythonRun: "channel requirements emit",
		typescriptHint: "Ensure `channels/*` exports branded Channel objects and that project dependencies are installed.",
		pythonHint:     "Install project deps (`uv sync`) and ensure `channels/*` exports branded Channel objects.",
	}
)

func runEmit(ctx context.Context, project *Project, outDir string, kind emitKind) error {
	if project.Language == Python {
		return runPythonEmit(ctx, project, outDir, kind)
	}
	return runTypeScriptEmit(ctx, outDir, kind)
}

func runTypeScriptEmit(ctx context.Context, outDir string, kind emitKind) error {
	// Compile only materializes a lockfile (`npm install
	// --package-lock-only`). Connector modules import `managed-deepagents`,
	// whose connector factories pull runtime deps. Install the build's
	// production deps so emit can resolve them locally — the same tree the
	// remote builder gets after `npm ci`.
	if err := installTypeScriptBuildDeps(ctx, outDir); err != nil {
		return err
	}
	// TS builds expose the runtime as an npm workspace. If install did not
	// link it (partial tree), symlink so emit can `import
	// "managed-deepagents/…"`.
	if err := ensureVendoredRuntimeNodeLink(outDir); err != nil {
		return err
	}
	scriptName := kind.script + ".mts"
	scriptPath := filepath.Join(outDir, scriptName)
	if err := os.WriteFile(scriptPath, []byte(emitScript(kind.embedded+".mts")), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", scriptPath, err)
	}
	output, err := runTsx(ctx, outDir, scriptName)
	if err != nil {
		return err
	}
	if !output.Success() {
		return childFailed(output.Stderr, fmt.Sprintf(
			"failed to emit %s via Node/tsx (exit %d). %s", kind.what, output.ExitCode, kind.typescriptHint))
	}
	return nil
}

// installTypeScriptBuildDeps installs production deps from the
// compile-generated lockfile into outDir.
func installTypeScriptBuildDeps(ctx context.Context, outDir string) error {
	if !isRegularFile(filepath.Join(outDir, "package.json")) {
		return fmt.Errorf(
			"missing package.json in %s (compile must rewrite dependencies before connector requirements emit)", outDir)
	}
	if !isRegularFile(filepath.Join(outDir, "package-lock.json")) {
		return fmt.Errorf(
			"missing package-lock.json in %s (compile must materialize a lockfile before connector requirements emit)", outDir)
	}
	// Connector, MCP, and channel emit each need this tree, and a deploy runs
	// all three back to back. Install once per lockfile, not once per emit.
	stamp := filepath.Join(outDir, "node_modules", typescriptEmitStamp)
	ready, err := typescriptEmitDepsReady(outDir, stamp)
	if err != nil || ready {
		return err
	}
	// Ignore lifecycle scripts (CLI optional binaries are irrelevant for
	// emit). `--no-save` adds tsx for the emit scripts without touching the
	// manifests the remote builder installs from.
	args := []string{"install", "--omit=dev", "--ignore-scripts", "--no-save", emitTsxSpec}
	command := npmProgram() + " " + strings.Join(args, " ")
	output, err := procutil.OutputOf(ctx, outDir, nil, npmProgram(), args...)
	if err != nil {
		return childStartError(err, fmt.Sprintf("failed to run %s for connector requirements emit", command))
	}
	if !output.Success() {
		return childFailed(output.Stderr, command+" failed (needed to resolve connector imports)")
	}
	// Fingerprint after the install: npm may normalize the lockfile it read.
	fingerprint, err := typescriptEmitFingerprint(outDir)
	if err != nil {
		return err
	}
	return writeStamp(stamp, fingerprint)
}

// childStartError wraps the error of a child that could not be run, leaving a
// cancellation as it is.
func childStartError(err error, message string) error {
	if IsCancellation(err) {
		return err
	}
	return fmt.Errorf("%s: %w", message, err)
}

// typescriptEmitDepsReady: the stamp alone is not enough. `mda dev` emits
// into `.mda/dev`, and its plain `npm install` prunes the `--no-save` tsx
// while leaving the stamp in place.
func typescriptEmitDepsReady(outDir, stamp string) (bool, error) {
	if !isRegularFile(localTsxCLI(outDir)) {
		return false, nil
	}
	fingerprint, err := typescriptEmitFingerprint(outDir)
	if err != nil {
		return false, err
	}
	return stampMatches(stamp, fingerprint), nil
}

func localTsxCLI(outDir string) string {
	return filepath.Join(outDir, "node_modules", "tsx", "dist", "cli.mjs")
}

func typescriptEmitFingerprint(outDir string) (string, error) {
	manifest, err := readIfPresent(filepath.Join(outDir, "package.json"))
	if err != nil {
		return "", err
	}
	lockfile, err := readIfPresent(filepath.Join(outDir, "package-lock.json"))
	if err != nil {
		return "", err
	}
	return emitFingerprint([]byte(emitTsxSpec), manifest, lockfile), nil
}

// pythonEmitFingerprint is keyed on the interpreter as well as the manifest:
// a site installed for one Python is not importable from another (compiled
// wheels, ABI tags).
//
// The emit interpreter is a venv's `bin/python`, whose path survives a venv
// rebuilt on another Python (`uv sync` after a `.python-version` bump). So
// the identity also covers what that path resolves to (usually a versioned
// `python3.X`) and the venv's `pyvenv.cfg`, which records the version even
// where the venv copies the binary instead of linking it.
func pythonEmitFingerprint(outDir, python string) (string, error) {
	// An interpreter that cannot be resolved here fails at install time; the
	// raw path is enough to key the (never-matching) stamp until then.
	resolved, ok := canonicalize(python)
	if !ok {
		resolved = python
	}
	pyvenvCfg, err := readIfPresent(filepath.Join(filepath.Dir(filepath.Dir(python)), "pyvenv.cfg"))
	if err != nil {
		return "", err
	}
	runtimeManifest, err := readIfPresent(filepath.Join(outDir, runtimeDir, "pyproject.toml"))
	if err != nil {
		return "", err
	}
	version, _ := PackageVersion()
	return emitFingerprint([]byte(version), []byte(python), []byte(resolved), pyvenvCfg, runtimeManifest), nil
}

func emitFingerprint(parts ...[]byte) string {
	hasher := sha256.New()
	for _, part := range parts {
		fmt.Fprintf(hasher, "%d:", len(part))
		hasher.Write(part)
	}
	return hex.EncodeToString(hasher.Sum(nil))
}

func readIfPresent(path string) ([]byte, error) {
	contents, err := os.ReadFile(path)
	switch {
	case err == nil:
		return contents, nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, nil
	}
	return nil, fmt.Errorf("failed to read %s: %w", path, err)
}

// stampMatches: a stamp that is missing or unreadable never matches, so the
// caller reinstalls rather than trusting an install it cannot vouch for.
func stampMatches(stamp, fingerprint string) bool {
	recorded, err := os.ReadFile(stamp)
	return err == nil && strings.TrimSpace(string(recorded)) == fingerprint
}

func writeStamp(stamp, fingerprint string) error {
	if err := os.WriteFile(stamp, []byte(fingerprint+"\n"), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", stamp, err)
	}
	return nil
}

// ensureVendoredRuntimeNodeLink symlinks `node_modules/managed-deepagents` →
// `../__runtime__` for local emit.
func ensureVendoredRuntimeNodeLink(outDir string) error {
	vendored := filepath.Join(outDir, runtimeDir)
	if !isDirectory(vendored) {
		return fmt.Errorf(
			"missing vendored runtime at %s (compile must vendor managed-deepagents before connector requirements emit)", vendored)
	}
	nodeModules := filepath.Join(outDir, "node_modules")
	if err := os.MkdirAll(nodeModules, 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", nodeModules, err)
	}
	link := filepath.Join(nodeModules, runtimePackage)
	if info, err := os.Lstat(link); err == nil {
		// Already present (prior emit, or a real install). Leave a real
		// directory install alone; replace a symlink so it always points at
		// this build's `__runtime__`.
		switch {
		case info.Mode()&fs.ModeSymlink != 0:
			if err := os.Remove(link); err != nil {
				return fmt.Errorf("failed to remove stale link %s: %w", link, err)
			}
		case info.IsDir():
			return nil
		default:
			if err := os.Remove(link); err != nil {
				return fmt.Errorf("failed to remove %s: %w", link, err)
			}
		}
	}
	// Relative to `node_modules/managed-deepagents`.
	target := filepath.Join("..", runtimeDir)
	if err := os.Symlink(target, link); err != nil {
		return fmt.Errorf("failed to symlink %s -> %s: %w", link, target, err)
	}
	return nil
}

func runTsx(ctx context.Context, outDir, scriptName string) (procutil.Output, error) {
	// Run tsx via `node` with a path relative to outDir. npm `.bin/tsx` is
	// often a symlink to `cli.mjs`; execing that shim while the working
	// directory is outDir breaks when the shim path is absolute or
	// repo-relative.
	if tsxCLI := localTsxCLI(outDir); isRegularFile(tsxCLI) {
		resolved, ok := canonicalize(tsxCLI)
		if !ok {
			return procutil.Output{}, fmt.Errorf("failed to resolve %s", tsxCLI)
		}
		output, err := procutil.OutputOf(ctx, outDir, nil, nodeProgram(), resolved, scriptName)
		if err != nil {
			return output, childStartError(err, fmt.Sprintf("failed to run %s via %s", resolved, nodeProgram()))
		}
		return output, nil
	}
	binDir := filepath.Join(outDir, "node_modules", ".bin")
	if localTsx, ok := npmBin(binDir, "tsx"); ok {
		// Windows `.cmd` shims are not Node scripts; run them relative to
		// outDir.
		shim := filepath.Join("node_modules", ".bin", filepath.Base(localTsx))
		program := shim
		if runtime.GOOS != "windows" {
			// A relative program with a separator resolves against the
			// child's working directory.
			program = "." + string(filepath.Separator) + shim
		}
		output, err := procutil.OutputOf(ctx, outDir, nil, program, scriptName)
		if err != nil {
			return output, childStartError(err, fmt.Sprintf("failed to run %s", shim))
		}
		return output, nil
	}
	output, err := procutil.OutputOf(ctx, outDir, nil, npxProgram(), "--yes", "tsx", scriptName)
	if err != nil {
		return output, childStartError(err, fmt.Sprintf("failed to run %s tsx for connector requirements emit", npxProgram()))
	}
	return output, nil
}

func runPythonEmit(ctx context.Context, project *Project, outDir string, kind emitKind) error {
	// Compile vendors source under `__runtime__/` but does not install its
	// declared deps (pydantic). Connector factories import through the
	// package barrel and need those at emit time — the same role as
	// installTypeScriptBuildDeps for the TS path.
	python, err := pythonForEmit(project.Root, outDir)
	if err != nil {
		return err
	}
	if err := installPythonEmitDeps(ctx, outDir, python); err != nil {
		return err
	}
	scriptName := kind.script + ".py"
	scriptPath := filepath.Join(outDir, scriptName)
	if err := os.WriteFile(scriptPath, []byte(emitScript(kind.embedded+".py")), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", scriptPath, err)
	}
	env := []string{"PYTHONPATH=" + pythonpathWith(outDir, os.Getenv("PYTHONPATH"))}
	output, err := procutil.OutputOf(ctx, outDir, env, python, scriptName)
	if err != nil {
		return childStartError(err, fmt.Sprintf("failed to run %s for %s", python, kind.pythonRun))
	}
	if !output.Success() {
		return childFailed(output.Stderr, fmt.Sprintf(
			"failed to emit %s via %s (exit %d). %s", kind.what, python, output.ExitCode, kind.pythonHint))
	}
	return nil
}

// installPythonEmitDeps installs the vendored runtime's declared deps (today:
// pydantic) into a build-local target so emit can import connector factories
// without a full project `pip install -e .`.
func installPythonEmitDeps(ctx context.Context, outDir, python string) error {
	vendored := filepath.Join(outDir, runtimeDir)
	if !isDirectory(vendored) {
		return fmt.Errorf(
			"missing vendored runtime at %s (compile must vendor managed-deepagents before connector requirements emit)", vendored)
	}
	site := filepath.Join(outDir, pythonEmitSiteDir)
	stamp := filepath.Join(site, pythonEmitStamp)
	fingerprint, err := pythonEmitFingerprint(outDir, python)
	if err != nil {
		return err
	}
	if stampMatches(stamp, fingerprint) {
		return nil
	}
	// `pip install --target` leaves packages already in the target alone, so
	// reinstalling over a stale site would keep the stale versions.
	if _, err := os.Lstat(site); err == nil {
		if err := os.RemoveAll(site); err != nil {
			return fmt.Errorf("failed to clear stale %s: %w", site, err)
		}
	}
	if err := os.MkdirAll(site, 0o755); err != nil {
		return fmt.Errorf("failed to create %s: %w", site, err)
	}

	// Install from the vendored package so emit tracks whatever
	// `__runtime__/pyproject.toml` declares. `--target` keeps deps out of
	// the runner's global site-packages.
	//
	// Prefer a working `python -m pip` so pip.conf / PIP_* index settings
	// still apply. Only fall back to `uv pip` when the resolved interpreter
	// has no usable pip (common for `uv sync` envs).
	useUv := preferUvForPythonEmitInstall(pythonPipAvailableFor(python), uvAvailable())
	program, args := pythonEmitInstallCommand(site, useUv, python)
	installer := pythonEmitInstallerLabel(useUv, python)
	output, err := procutil.OutputOf(ctx, outDir, nil, program, args...)
	if err != nil {
		return childStartError(err, fmt.Sprintf("failed to run %s for connector requirements emit", installer))
	}
	if !output.Success() {
		return childFailed(output.Stderr, fmt.Sprintf(
			"%s --target %s ./__runtime__ failed (needed to resolve connector imports)", installer, pythonEmitSiteDir))
	}
	return writeStamp(stamp, fingerprint)
}

// preferUvForPythonEmitInstall prefers pip whenever it works, and uses uv
// only for pipless interpreters.
func preferUvForPythonEmitInstall(pipAvailable, uvAvailable bool) bool {
	return !pipAvailable && uvAvailable
}

func pythonEmitInstallCommand(site string, useUv bool, python string) (program string, args []string) {
	if useUv {
		return "uv", []string{"pip", "install", "--quiet", "--python", python, "--target", site, "./__runtime__"}
	}
	return python, []string{"-m", "pip", "install", "--quiet", "--disable-pip-version-check", "--target", site, "./__runtime__"}
}

func pythonEmitInstallerLabel(useUv bool, python string) string {
	if useUv {
		return "uv pip install --python " + python
	}
	return python + " -m pip install"
}

// pythonpathWith is the PYTHONPATH of an emit script: the build, the vendored
// runtime, the emit site, then whatever was already set.
func pythonpathWith(outDir, existing string) string {
	paths := []string{outDir}
	// Vendored runtime package root before the emit site so connector
	// imports see the compiled tree; pip `--target` also copies the package
	// into `.mda-emit-site`.
	if vendored := filepath.Join(outDir, runtimeDir); isDirectory(vendored) {
		paths = append(paths, vendored)
	}
	// Emit-installed third-party deps from installPythonEmitDeps.
	if site := filepath.Join(outDir, pythonEmitSiteDir); isDirectory(site) {
		paths = append(paths, site)
	}
	if existing != "" {
		paths = append(paths, existing)
	}
	return strings.Join(paths, string(os.PathListSeparator))
}

// ConnectorRequirementsForProject emits connector requirements for deploy
// and connection checks. It runs a full local compile first so connector
// modules and the vendored runtime are in outDir before requirements are
// emitted.
func ConnectorRequirementsForProject(ctx context.Context, project *Project, outDir string, bundled Runtime, options CompileOptions) (ConnectorRequirements, error) {
	summary, err := Compile(ctx, project, outDir, bundled, options)
	if err != nil {
		return nil, err
	}
	return EmitConnectorRequirementsForEntries(ctx, project, outDir, summary.Connectors)
}

// McpConnectionEntriesForProject emits the project's MCP connection
// declarations, after a full local compile into outDir.
func McpConnectionEntriesForProject(ctx context.Context, project *Project, outDir string, bundled Runtime, options CompileOptions) ([]McpConnectionEntry, error) {
	summary, err := Compile(ctx, project, outDir, bundled, options)
	if err != nil {
		return nil, err
	}
	return EmitMcpConnectionEntriesForEntries(ctx, project, outDir, summary.Connectors)
}
