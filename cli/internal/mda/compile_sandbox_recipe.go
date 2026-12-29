package mda

// Port of the Rust CLI's compile/sandbox_recipe.rs: emit
// `.mda/build/sandbox-recipe.json` for deploy/dev bake.
//
// Digests cover `setup.sh` bytes, the `sandbox/Dockerfile` build context, and
// optional author bake bases extracted from `defineSandbox` / `define_sandbox`
// (string literals only). recipeDigest and recipeDigestWithDockerfile are the
// functions of those names in deploy/helpers.rs.

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// SandboxRecipeFile is the build artifact next to `langgraph.json`.
const SandboxRecipeFile = "sandbox-recipe.json"

// SandboxRegistryManifest is the secret-safe private registry declaration
// compiled from the authoring API.
type SandboxRegistryManifest struct {
	URL      string `json:"url"`
	Username string `json:"username"`
	// PasswordEnv is the environment variable read by `mda deploy` /
	// `mda dev`.
	PasswordEnv string `json:"passwordEnv"`
}

// DigestInput is the non-secret registry identity included in the recipe
// digest.
func (r SandboxRegistryManifest) DigestInput() string {
	return r.URL + "\x00" + r.Username + "\x00" + r.PasswordEnv
}

// SandboxRecipeManifest is the author bake bases + setup metadata written at
// compile time.
type SandboxRecipeManifest struct {
	HasSetupScript bool `json:"hasSetupScript"`
	// SetupShaPreview is the first 16 hex chars of the setup SHA (preview
	// only; the full digest is Digest).
	SetupShaPreview *string `json:"setupShaPreview"`
	SnapshotName    *string `json:"snapshotName"`
	SnapshotID      *string `json:"snapshotId"`
	DockerImage     *string `json:"dockerImage"`
	// Registry is the private registry declaration. Contains only an env-var
	// name, not a secret.
	Registry *SandboxRegistryManifest `json:"registry"`
	// FsCapacityBytes is the filesystem size for a snapshot built from
	// DockerImage.
	FsCapacityBytes *uint64 `json:"fsCapacityBytes,omitempty"`
	// DockerfileContextDigest is the SHA-256 of the `sandbox/Dockerfile` build
	// context, when there is one.
	DockerfileContextDigest *string `json:"dockerfileContextDigest,omitempty"`
	// Digest is recipeDigest over setup bytes + bake bases + Dockerfile
	// context.
	Digest string `json:"digest"`
}

// serialized is the manifest as serde writes it.
func (m SandboxRecipeManifest) serialized() *OrderedObject {
	optional := func(value *string) any {
		if value == nil {
			return nil
		}
		return *value
	}
	object := NewOrderedObject()
	object.Set("hasSetupScript", m.HasSetupScript)
	object.Set("setupShaPreview", optional(m.SetupShaPreview))
	object.Set("snapshotName", optional(m.SnapshotName))
	object.Set("snapshotId", optional(m.SnapshotID))
	object.Set("dockerImage", optional(m.DockerImage))
	if m.Registry == nil {
		object.Set("registry", nil)
	} else {
		object.Set("registry", orderedObjectOf(
			"url", m.Registry.URL, "username", m.Registry.Username, "passwordEnv", m.Registry.PasswordEnv,
		))
	}
	if m.FsCapacityBytes != nil {
		object.Set("fsCapacityBytes", *m.FsCapacityBytes)
	}
	if m.DockerfileContextDigest != nil {
		object.Set("dockerfileContextDigest", *m.DockerfileContextDigest)
	}
	object.Set("digest", m.Digest)
	return object
}

// recipeDigest is the short digest naming a baked sandbox recipe.
func recipeDigest(setup []byte, snapshotName, snapshotID, dockerImage, registry *string, fsCapacityBytes *uint64) string {
	text := func(value *string) string {
		if value == nil {
			return ""
		}
		return *value
	}
	hasher := sha256.New()
	hasher.Write(setup)
	hasher.Write([]byte{0})
	hasher.Write([]byte(text(snapshotName)))
	hasher.Write([]byte{0})
	hasher.Write([]byte(text(snapshotID)))
	hasher.Write([]byte{0})
	hasher.Write([]byte(text(dockerImage)))
	if registry != nil {
		hasher.Write([]byte{0})
		hasher.Write([]byte(*registry))
	}
	if fsCapacityBytes != nil {
		hasher.Write([]byte("\x00fs_capacity_bytes="))
		hasher.Write([]byte(strconv.FormatUint(*fsCapacityBytes, 10)))
	}
	return hex.EncodeToString(hasher.Sum(nil))[:recipeDigestLength]
}

// recipeDigestWithDockerfile folds the `sandbox/Dockerfile` build context
// digest into a recipe digest.
//
// Without a Dockerfile the digest is returned unchanged, so recipes baked
// before Dockerfile support keep their name and are not rebaked.
func recipeDigestWithDockerfile(digest string, contextDigest *string) string {
	if contextDigest == nil {
		return digest
	}
	hasher := sha256.New()
	hasher.Write([]byte(digest))
	hasher.Write([]byte("\x00dockerfile_context="))
	hasher.Write([]byte(*contextDigest))
	return hex.EncodeToString(hasher.Sum(nil))[:recipeDigestLength]
}

// ProjectUsesSandbox reports whether the project needs LangSmith sandboxes: a
// sandbox declaration, or a factory whose `setup.sh` or `sandbox/Dockerfile`
// bakes a recipe without one.
//
// Matches what writeSandboxRecipeManifest bakes, so preflights that run before
// compile see the same projects the bake does.
func ProjectUsesSandbox(project *Project) (bool, error) {
	if _, ok := findSandboxEntry(project); ok {
		return true, nil
	}
	setup, _, err := readSetupScript(project)
	if err != nil {
		return false, err
	}
	if strings.TrimSpace(setup) == "" && !hasSandboxDockerfile(project) {
		return false, nil
	}
	config, err := ReadAgentStaticConfig(project)
	if err != nil {
		return false, err
	}
	return config.IsFactory, nil
}

// writeSandboxRecipeManifest probes the sandbox declaration and writes
// `sandbox-recipe.json` when present.
//
// A factory may select its sandbox per run without a static declaration, so
// its `setup.sh` or `sandbox/Dockerfile` alone is a recipe.
//
// Returns nil (and removes a stale file) when there is nothing to bake.
func writeSandboxRecipeManifest(project *Project, outDir string, factory bool, runtime AgentRuntime) (*SandboxRecipeManifest, error) {
	path := filepath.Join(outDir, SandboxRecipeFile)
	setup, _, err := readSetupScript(project)
	if err != nil {
		return nil, err
	}
	hasSetupScript := strings.TrimSpace(setup) != ""
	dockerfile, err := ReadDockerfileContext(project)
	if err != nil {
		return nil, err
	}
	var bases bakeBases
	entry, hasEntry := findSandboxEntry(project)
	switch {
	case hasEntry:
		bases, err = extractSandboxBases(project, entry, dockerfile != nil, targetName(runtime))
		if err != nil {
			return nil, err
		}
	case factory && (hasSetupScript || dockerfile != nil):
	default:
		_ = os.Remove(path)
		return nil, nil
	}
	if !hasSetupScript && bases.isEmpty() && dockerfile == nil {
		_ = os.Remove(path)
		return nil, nil
	}
	if dockerfile != nil && (hasSetupScript || bases.hasBase()) {
		return nil, fmt.Errorf(
			"sandbox/Dockerfile cannot be combined with sandbox/setup.sh or a sandbox %s / %s / %s. Move the setup steps into RUN lines and name the base in FROM.",
			project.Language.ident("snapshotName", "snapshot_name"),
			project.Language.ident("snapshotId", "snapshot_id"),
			project.Language.ident("dockerImage", "docker_image"),
		)
	}
	var contextDigest *string
	if dockerfile != nil {
		contextDigest = &dockerfile.Digest
	}
	var registryDigest *string
	if bases.registry != nil {
		input := bases.registry.DigestInput()
		registryDigest = &input
	}
	digest := recipeDigestWithDockerfile(
		recipeDigest([]byte(setup), bases.snapshotName, bases.snapshotID, bases.dockerImage, registryDigest, bases.fsCapacityBytes),
		contextDigest,
	)
	var setupShaPreview *string
	if hasSetupScript {
		preview := recipeDigest([]byte(setup), nil, nil, nil, nil, nil)
		setupShaPreview = &preview
	}
	manifest := &SandboxRecipeManifest{
		HasSetupScript:          hasSetupScript,
		SetupShaPreview:         setupShaPreview,
		SnapshotName:            bases.snapshotName,
		SnapshotID:              bases.snapshotID,
		DockerImage:             bases.dockerImage,
		Registry:                bases.registry,
		FsCapacityBytes:         bases.fsCapacityBytes,
		DockerfileContextDigest: contextDigest,
		Digest:                  digest,
	}
	text, err := serdeJSONPretty(manifest.serialized())
	if err != nil {
		return nil, fmt.Errorf("failed to serialize sandbox-recipe.json: %w", err)
	}
	if _, err := writeIfChanged(path, []byte(text+"\n")); err != nil {
		return nil, fmt.Errorf("failed to write %s: %w", path, err)
	}
	return manifest, nil
}

// LoadSandboxRecipeManifest loads a previously written recipe manifest from
// the build directory, or nil when there is none.
func LoadSandboxRecipeManifest(outDir string) (*SandboxRecipeManifest, error) {
	path := filepath.Join(outDir, SandboxRecipeFile)
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() {
		return nil, nil
	}
	text, err := readUTF8File(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", path, err)
	}
	var manifest SandboxRecipeManifest
	if err := json.Unmarshal([]byte(text), &manifest); err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	return &manifest, nil
}

type bakeBases struct {
	snapshotName    *string
	snapshotID      *string
	dockerImage     *string
	registry        *SandboxRegistryManifest
	fsCapacityBytes *uint64
}

// hasBase reports whether the declaration names an image or snapshot to start
// from.
func (b bakeBases) hasBase() bool {
	return b.snapshotName != nil || b.snapshotID != nil || b.dockerImage != nil
}

func (b bakeBases) isEmpty() bool { return !b.hasBase() && b.registry == nil }

// sandboxTarget is the build's target as deployment_runtime() names it, for
// reading the branch of the sandbox declaration that target takes.
func sandboxTarget(project *Project) (string, error) {
	runtime, err := ProjectAgentRuntime(project)
	if err != nil {
		return "", err
	}
	return targetName(runtime), nil
}

// targetName is runtime as deployment_runtime() names it.
func targetName(runtime AgentRuntime) string {
	if runtime == AgentRuntimeSandbox {
		return "sandbox"
	}
	return "agent-server"
}

// extractSandboxConfig reads the selected keys of the sandbox declaration.
// target is the build's (sandboxTarget), or empty for the project's own.
func extractSandboxConfig(project *Project, source, entry, target string, keys []string) (*OrderedObject, error) {
	if project.Language == TypeScript {
		return ExtractTypeScriptSelectedObjectConfig(source, entry, "sandbox", "defineSandbox", keys)
	}
	if target == "" {
		var err error
		if target, err = sandboxTarget(project); err != nil {
			return nil, err
		}
	}
	config, err := ExtractPythonSandboxConfig(source, entry, target, keys, true)
	if err != nil {
		return nil, err
	}
	object, ok := config.(*OrderedObject)
	if !ok || object == nil {
		return NewOrderedObject(), nil
	}
	return object, nil
}

func extractSandboxBases(project *Project, entry string, hasDockerfile bool, target string) (bakeBases, error) {
	path := filepath.Join(project.Root, entry)
	source, err := readUTF8File(path)
	if err != nil {
		return bakeBases{}, fmt.Errorf("failed to read %s: %w", path, err)
	}
	keys := []string{"snapshotName", "snapshotId", "dockerImage", "registry"}
	if project.Language == Python {
		keys = []string{"snapshot_name", "snapshot_id", "docker_image", "registry"}
	}
	config, err := extractSandboxConfig(project, source, entry, target, keys)
	if err != nil {
		return bakeBases{}, err
	}
	bases, err := basesFromConfig(config, project.Language)
	if err != nil {
		return bakeBases{}, err
	}
	if bases.registry != nil && bases.dockerImage == nil && !hasDockerfile {
		return bakeBases{}, fmt.Errorf(
			"sandbox registry requires %s or sandbox/Dockerfile", project.Language.ident("dockerImage", "docker_image"),
		)
	}
	if bases.dockerImage != nil || hasDockerfile {
		bases.fsCapacityBytes, err = extractDockerFsCapacityBytes(project, source, entry, target)
		if err != nil {
			return bakeBases{}, err
		}
	}
	return bases, nil
}

// extractDockerFsCapacityBytes is the declared size of the snapshot built from
// `docker_image` or `sandbox/Dockerfile`.
//
// Read only for those bases so other sandboxes may still compute it.
func extractDockerFsCapacityBytes(project *Project, source, entry, target string) (*uint64, error) {
	language := project.Language
	key := language.ident("fsCapacityBytes", "fs_capacity_bytes")
	config, err := extractSandboxConfig(project, source, entry, target, []string{key})
	if err != nil {
		return nil, fmt.Errorf(
			"sandbox %s sizes the %s or sandbox/Dockerfile snapshot, so it must be an integer literal or a top-level constant: %w",
			key, language.ident("dockerImage", "docker_image"), err,
		)
	}
	return fsCapacityBytes(config, language)
}

func fsCapacityBytes(config *OrderedObject, language Language) (*uint64, error) {
	key := language.ident("fsCapacityBytes", "fs_capacity_bytes")
	value, ok := config.Get(key)
	if !ok || value == nil {
		return nil, nil
	}
	invalid := fmt.Errorf("sandbox %s must be a positive integer literal", key)
	var bytes uint64
	switch number := value.(type) {
	case float64:
		// TypeScript numeric literals extract as f64.
		if number != math.Trunc(number) || number <= 0 || math.IsInf(number, 0) {
			return nil, invalid
		}
		if number >= math.MaxUint64 {
			bytes = math.MaxUint64
		} else {
			bytes = uint64(number)
		}
	case json.Number:
		parsed, err := strconv.ParseUint(number.String(), 10, 64)
		if err != nil {
			float, floatErr := number.Float64()
			if floatErr != nil || float != math.Trunc(float) || float <= 0 {
				return nil, invalid
			}
			parsed = uint64(float)
		}
		bytes = parsed
	default:
		return nil, invalid
	}
	if bytes == 0 {
		return nil, invalid
	}
	return &bytes, nil
}

// rejectRemovedSandboxScope fails the build when the sandbox declaration still
// passes the removed `scope` option, which `defineSandbox` / `define_sandbox`
// reject at startup.
func rejectRemovedSandboxScope(project *Project) error {
	entry, ok := findSandboxEntry(project)
	if !ok {
		return nil
	}
	path := filepath.Join(project.Root, entry)
	source, err := readUTF8File(path)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", path, err)
	}
	// A declaration compile cannot read statically is reported by recipe
	// extraction later in this compile, and the runtime still rejects a
	// dynamic `scope` at startup.
	config, err := extractSandboxConfig(project, source, entry, "", []string{"scope"})
	if err != nil {
		return nil
	}
	if _, declared := config.Get("scope"); declared {
		return fmt.Errorf(
			"%s passes the removed sandbox `scope` option. Sandbox reuse is always one box per thread: remove `scope` from the sandbox declaration.",
			entry,
		)
	}
	return nil
}

func basesFromConfig(config *OrderedObject, language Language) (bakeBases, error) {
	text := func(object *OrderedObject, key string) *string {
		raw, present := object.Get(key)
		value, ok := raw.(string)
		if !present || !ok {
			return nil
		}
		value = strings.TrimSpace(value)
		if value == "" {
			return nil
		}
		return &value
	}
	// Accept either spelling when present (defensive for mixed extracts).
	pick := func(camel, snake string) *string {
		if value := text(config, language.ident(camel, snake)); value != nil {
			return value
		}
		if value := text(config, camel); value != nil {
			return value
		}
		return text(config, snake)
	}
	var registry *SandboxRegistryManifest
	if raw, present := config.Get("registry"); present {
		value, ok := raw.(*OrderedObject)
		if !ok || value == nil {
			return bakeBases{}, errors.New("sandbox registry must be an object")
		}
		field := func(camel, snake, label string) (string, error) {
			var found any
			present := false
			for _, key := range []string{language.ident(camel, snake), camel, snake} {
				if found, present = value.Get(key); present {
					break
				}
			}
			if text, isString := found.(string); present && isString && strings.TrimSpace(text) != "" {
				return strings.TrimSpace(text), nil
			}
			return "", fmt.Errorf("sandbox registry.%s must be a non-empty string", label)
		}
		url, err := field("url", "url", "url")
		if err != nil {
			return bakeBases{}, err
		}
		username, err := field("username", "username", "username")
		if err != nil {
			return bakeBases{}, err
		}
		passwordEnv, err := field("passwordEnv", "password_env", language.ident("passwordEnv", "password_env"))
		if err != nil {
			return bakeBases{}, err
		}
		registry = &SandboxRegistryManifest{URL: url, Username: username, PasswordEnv: passwordEnv}
	}
	return bakeBases{
		snapshotName: pick("snapshotName", "snapshot_name"),
		snapshotID:   pick("snapshotId", "snapshot_id"),
		dockerImage:  pick("dockerImage", "docker_image"),
		registry:     registry,
	}, nil
}

// DeployUsesSandbox reports whether a deploy needs LangSmith sandboxes:
// ProjectUsesSandbox, unless the project runs as a thread program whose agent
// works in the thread's own box, without `define_sandbox(separate=True)`.
// `mda dev` and evals run on an Agent Server, so they keep the sandbox.
func DeployUsesSandbox(project *Project) (bool, error) {
	runtime, err := ProjectAgentRuntime(project)
	if err != nil {
		return false, err
	}
	if runtime == AgentRuntimeSandbox {
		separate, err := sandboxIsSeparate(project)
		if err != nil {
			return false, err
		}
		if !separate {
			return false, nil
		}
	}
	return ProjectUsesSandbox(project)
}

// sandboxIsSeparate reports whether the sandbox declaration asks for a
// LangSmith sandbox of the agent's own on a sandbox deployment:
// `define_sandbox(separate=True)`. The build bakes and checks that sandbox, so
// `separate` must be a literal. Only Python projects run as thread programs,
// so a TypeScript one is never separate.
func sandboxIsSeparate(project *Project) (bool, error) {
	if project.Language != Python {
		return false, nil
	}
	entry, ok := findSandboxEntry(project)
	if !ok {
		return false, nil
	}
	path := filepath.Join(project.Root, entry)
	source, err := readUTF8File(path)
	if err != nil {
		return false, fmt.Errorf("failed to read %s: %w", path, err)
	}
	target, err := sandboxTarget(project)
	if err != nil {
		return false, err
	}
	config, err := ExtractPythonSandboxConfig(source, entry, target, []string{"separate"}, true)
	if err != nil {
		return false, fmt.Errorf(
			"%s: `separate` decides whether the build bakes a LangSmith sandbox, so it must be True or False, written out: %w",
			entry, err,
		)
	}
	object, _ := config.(*OrderedObject)
	if object == nil {
		return false, nil
	}
	raw, present := object.Get("separate")
	if !present {
		return false, nil
	}
	switch value := raw.(type) {
	case nil:
		return false, nil
	case bool:
		return value, nil
	default:
		shown, _ := json.Marshal(value)
		return false, fmt.Errorf("%s: `separate` must be True or False, not %s", entry, shown)
	}
}

// threadBoxOptions are the sandbox options a thread box takes. On a sandbox
// deployment the agent's tools act in the thread's own box, which the platform
// creates and keeps, so only how long a command may run is the agent's to set;
// every other option configures a LangSmith sandbox. Mirrors Python's
// `THREAD_BOX_OPTIONS`.
var threadBoxOptions = []string{"default_timeout", "run_config", "separate"}

// threadBoxRunConfig are the `run_config` keys a thread box takes. Mirrors
// Python's `THREAD_BOX_RUN_CONFIG`.
var threadBoxRunConfig = []string{"env_vars"}

// refusedRunConfig names what a thread box can't take in a static
// `run_config`: each key but `env_vars`, or `run_config` itself when it isn't
// an object. The runtime refuses the same (`check_thread_box_sandbox`).
func refusedRunConfig(raw any) []string {
	switch value := raw.(type) {
	case nil:
		return nil
	case *OrderedObject:
		var refused []string
		for _, key := range value.Keys() {
			if !slices.Contains(threadBoxRunConfig, key) {
				refused = append(refused, "run_config."+key)
			}
		}
		slices.Sort(refused)
		return refused
	default:
		return []string{"run_config"}
	}
}

// separateSandboxOptions are the options `define_sandbox` names that configure
// a LangSmith sandbox, read one by one when the whole declaration isn't
// static.
var separateSandboxOptions = []string{
	"idle_ttl_seconds",
	"api_key",
	"snapshot_name",
	"snapshot_id",
	"docker_image",
	"registry",
	"proxy_config",
	"resolve",
	"existing_sandbox",
	"recreate_if_missing",
	"vcpus",
	"mem_bytes",
	"fs_capacity_bytes",
}

// checkThreadBoxSandbox fails a thread program's build on a sandbox
// declaration its thread box can't honour: a `sandbox/Dockerfile`, or any
// `define_sandbox` option but `default_timeout` and `run_config`'s `env_vars`.
// The runtime refuses the same at a run's start (`check_thread_box_sandbox`),
// which also catches what compile can't read. `define_sandbox(separate=True)`
// takes them all: its agent gets a LangSmith sandbox of its own.
func checkThreadBoxSandbox(project *Project) error {
	const remove = "or set `separate=True` in `define_sandbox` for a LangSmith sandbox of the agent's own"
	separate, err := sandboxIsSeparate(project)
	if err != nil {
		return err
	}
	if separate {
		return nil
	}
	if hasSandboxDockerfile(project) {
		return fmt.Errorf(
			"sandbox/Dockerfile builds the image a LangSmith sandbox starts from, but on a "+
				"sandbox deployment the agent's tools act in the thread's own box, which runs the "+
				"program's image. Move what it installs into sandbox/setup.sh, which runs in that "+
				"image's build, %s",
			remove,
		)
	}
	entry, ok := findSandboxEntry(project)
	if !ok {
		return nil
	}
	path := filepath.Join(project.Root, entry)
	source, err := readUTF8File(path)
	if err != nil {
		return fmt.Errorf("failed to read %s: %w", path, err)
	}
	target, err := sandboxTarget(project)
	if err != nil {
		return err
	}
	var refused []string
	config, err := ExtractPythonSandboxConfig(source, entry, target, nil, false)
	if err == nil {
		if object, ok := config.(*OrderedObject); ok && object != nil {
			for _, key := range object.Keys() {
				if !slices.Contains(threadBoxOptions, key) {
					refused = append(refused, key)
				}
			}
			runConfig, _ := object.Get("run_config")
			refused = append(refused, refusedRunConfig(runConfig)...)
		}
	} else {
		// Some value isn't static: read the known options one at a time. One
		// that can't be read is present, so it is refused too.
		for _, key := range separateSandboxOptions {
			config, err := ExtractPythonSandboxConfig(source, entry, target, []string{key}, true)
			if err == nil {
				object, _ := config.(*OrderedObject)
				if object == nil {
					// A config that isn't an object has no such key.
					continue
				}
				if _, present := object.Get(key); !present {
					continue
				}
			}
			refused = append(refused, key)
		}
		// A `run_config` that can't be read is left to the runtime's check.
		config, err := ExtractPythonSandboxConfig(source, entry, target, []string{"run_config"}, true)
		if object, _ := config.(*OrderedObject); err == nil && object != nil {
			runConfig, _ := object.Get("run_config")
			refused = append(refused, refusedRunConfig(runConfig)...)
		}
	}
	if len(refused) == 0 {
		return nil
	}
	names := make([]string, len(refused))
	for index, key := range refused {
		names[index] = "`" + key + "`"
	}
	pronoun := "them"
	if len(refused) == 1 {
		pronoun = "it"
	}
	return fmt.Errorf(
		"%s sets %s, which a sandbox deployment doesn't take: its agent's tools act in the "+
			"thread's own box, so only `default_timeout` and `run_config`'s `env_vars` apply. Remove %s, %s",
		entry, strings.Join(names, ", "), pronoun, remove,
	)
}
