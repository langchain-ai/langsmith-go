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
func writeSandboxRecipeManifest(project *Project, outDir string, factory bool) (*SandboxRecipeManifest, error) {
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
		bases, err = extractSandboxBases(project, entry, dockerfile != nil)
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

// extractSandboxConfig reads the selected keys of the sandbox declaration.
func extractSandboxConfig(source, entry string, language Language, keys []string) (*OrderedObject, error) {
	if language == TypeScript {
		return ExtractTypeScriptSelectedObjectConfig(source, entry, "sandbox", "defineSandbox", keys)
	}
	config, err := ExtractPythonSelectedKeywordConfig(source, entry, "sandbox", "define_sandbox", keys)
	if err != nil {
		return nil, err
	}
	object, ok := config.(*OrderedObject)
	if !ok || object == nil {
		return NewOrderedObject(), nil
	}
	return object, nil
}

func extractSandboxBases(project *Project, entry string, hasDockerfile bool) (bakeBases, error) {
	path := filepath.Join(project.Root, entry)
	source, err := readUTF8File(path)
	if err != nil {
		return bakeBases{}, fmt.Errorf("failed to read %s: %w", path, err)
	}
	keys := []string{"snapshotName", "snapshotId", "dockerImage", "registry"}
	if project.Language == Python {
		keys = []string{"snapshot_name", "snapshot_id", "docker_image", "registry"}
	}
	config, err := extractSandboxConfig(source, entry, project.Language, keys)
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
		bases.fsCapacityBytes, err = extractDockerFsCapacityBytes(source, entry, project.Language)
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
func extractDockerFsCapacityBytes(source, entry string, language Language) (*uint64, error) {
	key := language.ident("fsCapacityBytes", "fs_capacity_bytes")
	config, err := extractSandboxConfig(source, entry, language, []string{key})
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
	config, err := extractSandboxConfig(source, entry, project.Language, []string{"scope"})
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
