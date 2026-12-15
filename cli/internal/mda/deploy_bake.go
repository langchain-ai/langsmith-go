package mda

// Port of crates/mda/src/deploy/bake.rs, and of the bake step in
// crates/mda/src/deploy/mod.rs: bake a deployment's sandbox recipe snapshot
// from `setup.sh`, the `sandbox/Dockerfile` build context, and bake bases.
//
// Fail closed: a non-zero setup exit or a snapshot that never becomes `ready`
// aborts deploy before the recipe pointer is persisted.

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// defaultDockerFsCapacityBytes is the filesystem capacity of a snapshot
	// built from a Docker image when the project declares none.
	defaultDockerFsCapacityBytes uint64 = 1 << 30
	// dockerSnapshotTimeout bounds create-from-docker-image readiness.
	dockerSnapshotTimeout = 300 * time.Second
	// builderTimeoutSecs bounds the wait for a builder sandbox.
	builderTimeoutSecs uint64 = 180
	// builderIdleTTLSecs is short: a bake should finish well before it.
	builderIdleTTLSecs uint64 = 900
	// setupTimeoutSecs bounds `setup.sh`.
	setupTimeoutSecs uint64 = 600
	// contextUploadTimeoutSecs is the shortest build context upload timeout.
	contextUploadTimeoutSecs uint64 = 300
	// contextUploadSecsPerMiB is the upload time allowed per MiB of context,
	// for a slow connection (about 0.3 MiB/s). A large context gets more than
	// the shortest timeout.
	contextUploadSecsPerMiB uint64 = 3
	// dockerfileBuildTimeoutSecs bounds the `sandbox/Dockerfile` build.
	dockerfileBuildTimeoutSecs uint64 = 1800
	// imageBuilderIdleTTLSecs covers a build that uses its whole timeout.
	imageBuilderIdleTTLSecs = dockerfileBuildTimeoutSecs + 600
	// dockerHubAuthKey is the key for Docker Hub credentials in a Docker
	// `config.json`.
	dockerHubAuthKey = "https://index.docker.io/v1/"
	// dockerfileSnapshotTimeout bounds exporting the built image as a
	// snapshot.
	dockerfileSnapshotTimeout = 600 * time.Second
	// bakeErrorOutputLimit is how many bytes of command output a bake error
	// quotes.
	bakeErrorOutputLimit = 2_000
)

// RecipeSpec is the inputs that identify and provision a recipe snapshot.
type RecipeSpec struct {
	// SetupScript is the contents of `sandbox/setup.sh` (may be empty).
	SetupScript string
	// SnapshotName is the author bake base as a LangSmith snapshot name.
	SnapshotName *string
	// SnapshotID is the author bake base as a LangSmith snapshot id.
	SnapshotID *string
	// DockerImage is the author bake base as a Docker image.
	DockerImage *string
	// Registry is the secret-safe private registry declaration.
	Registry *SandboxRegistryManifest
	// FsCapacityBytes is the filesystem capacity for a snapshot built from
	// DockerImage or `sandbox/Dockerfile`.
	FsCapacityBytes *uint64
	// DockerfileContext is the `sandbox/Dockerfile` build context.
	DockerfileContext *DockerfileContext
}

func (s *RecipeSpec) dockerFsCapacityBytes() uint64 {
	if s.FsCapacityBytes != nil {
		return *s.FsCapacityBytes
	}
	return defaultDockerFsCapacityBytes
}

// BakePhase is a coarse stage of a bake, reported so a multi-minute cold bake
// shows which step is running.
type BakePhase int

const (
	// BakeCheckingRecipe: looking for a ready recipe snapshot for the current
	// digest.
	BakeCheckingRecipe BakePhase = iota
	// BakeStoringRegistry: storing the private registry credential on Host.
	BakeStoringRegistry
	// BakeBuildingFromImage: building a snapshot from the author's Docker
	// image.
	BakeBuildingFromImage
	// BakeBuildingFromDockerfile: building the image from `sandbox/Dockerfile`
	// on a builder sandbox.
	BakeBuildingFromDockerfile
	// BakeStartingBuilder: creating the builder sandbox that `setup.sh` runs
	// on.
	BakeStartingBuilder
	// BakeRunningSetup: executing `setup.sh` on the builder.
	BakeRunningSetup
	// BakeCapturingSnapshot: capturing the builder filesystem as the recipe
	// snapshot.
	BakeCapturingSnapshot
	// BakeCleaningUp: tearing down temporary bake resources.
	BakeCleaningUp
)

// Label is a short, lower-case description for the CLI sub-line.
func (p BakePhase) Label() string {
	switch p {
	case BakeCheckingRecipe:
		return "checking for a ready recipe snapshot"
	case BakeStoringRegistry:
		return "storing registry credentials"
	case BakeBuildingFromImage:
		return "building snapshot from Docker image"
	case BakeBuildingFromDockerfile:
		return "building image from sandbox/Dockerfile"
	case BakeStartingBuilder:
		return "starting builder sandbox"
	case BakeRunningSetup:
		return "running setup.sh"
	case BakeCapturingSnapshot:
		return "capturing recipe snapshot"
	default:
		return "cleaning up"
	}
}

// BakeOutcome is the result of bakeRecipe.
type BakeOutcome struct {
	// RecipeName is the deterministic recipe snapshot name
	// (`{deployment}--setup-{digest}`).
	//
	// It is the bookkeeping identity: name matching and stale-recipe cleanup.
	// It is not what the runtime resolves; that is RecipeReference.
	RecipeName string
	// RecipeReference is what the runtime clones from, tagged when Host did
	// not tag the snapshot `latest` (recipeSnapshotReference).
	RecipeReference string
	// Skipped is true when a ready snapshot with that name already existed.
	Skipped bool
}

// bakeRecipe bakes or reuses the recipe snapshot for deployment.
//
// envVars are non-reserved project secrets forwarded onto the builder sandbox
// so `setup.sh` can reach private registries and APIs without embedding
// secrets in the script.
//
// progress is called as the bake enters each BakePhase.
func bakeRecipe(ctx context.Context, client *Client, deployment string, spec *RecipeSpec, envVars map[string]string, progress func(BakePhase)) (BakeOutcome, error) {
	var registryDigest *string
	if spec.Registry != nil {
		input := spec.Registry.DigestInput()
		registryDigest = &input
	}
	var contextDigest *string
	if spec.DockerfileContext != nil {
		contextDigest = &spec.DockerfileContext.Digest
	}
	digest := recipeDigestWithDockerfile(
		recipeDigest([]byte(spec.SetupScript), spec.SnapshotName, spec.SnapshotID, spec.DockerImage, registryDigest, spec.FsCapacityBytes),
		contextDigest,
	)
	recipeName := recipeSnapshotName(deployment, digest)
	outcome := func(tags []string, skipped bool) BakeOutcome {
		return BakeOutcome{RecipeName: recipeName, RecipeReference: recipeSnapshotReference(recipeName, tags), Skipped: skipped}
	}

	progress(BakeCheckingRecipe)
	existing, found, err := client.FindReadySnapshotByName(ctx, recipeName)
	if err != nil {
		return BakeOutcome{}, err
	}
	if found {
		return outcome(existing.Tags, true), nil
	}

	// A Dockerfile is the whole recipe: compile rejects it next to `setup.sh`
	// or a declared base.
	if spec.DockerfileContext != nil {
		snapshot, err := buildSnapshotFromDockerfile(ctx, client, deployment, digest, recipeName, spec.DockerfileContext, spec, envVars, progress)
		if err != nil {
			return BakeOutcome{}, err
		}
		return outcome(snapshot.Tags, false), nil
	}

	registryID, err := resolveRegistryID(ctx, client, deployment, spec, envVars, progress)
	if err != nil {
		return BakeOutcome{}, err
	}

	// Docker image with an empty setup: the docker-built snapshot *is* the
	// recipe.
	if spec.DockerImage != nil && strings.TrimSpace(spec.SetupScript) == "" && spec.SnapshotName == nil && spec.SnapshotID == nil {
		progress(BakeBuildingFromImage)
		snapshot, err := client.CreateSnapshotFromDockerImage(ctx, recipeName, *spec.DockerImage, spec.dockerFsCapacityBytes(), dockerSnapshotTimeout, registryID)
		if err != nil {
			return BakeOutcome{}, err
		}
		return outcome(snapshot.Tags, false), nil
	}

	baseSnapshotName, baseSnapshotID, intermediate, err := resolveBuilderBase(ctx, client, deployment, digest, spec, registryID, progress)
	if err != nil {
		return BakeOutcome{}, err
	}

	builderName := builderSandboxName(deployment, "bake", digest)
	// Drop a leftover builder from a previous interrupted bake.
	_ = client.DeleteSandboxBox(ctx, builderName)

	progress(BakeStartingBuilder)
	builder, err := client.CreateSandboxBox(ctx, builderName, CreateSandboxBoxOptions{
		SnapshotName:   baseSnapshotName,
		SnapshotID:     baseSnapshotID,
		EnvVars:        envVars,
		TimeoutSecs:    builderTimeoutSecs,
		IdleTTLSeconds: builderIdleTTLSecs,
	})
	if err != nil {
		return BakeOutcome{}, fmt.Errorf("failed to create bake builder '%s': %w", builderName, err)
	}

	tags, bakeErr := func() ([]string, error) {
		if strings.TrimSpace(spec.SetupScript) != "" {
			if builder.DataplaneURL == "" {
				return nil, errors.New("bake builder is missing dataplane_url")
			}
			progress(BakeRunningSetup)
			if err := runSetupScript(ctx, client, builder.DataplaneURL, spec.SetupScript); err != nil {
				return nil, err
			}
		}
		progress(BakeCapturingSnapshot)
		captured, err := client.CaptureSnapshot(ctx, builderName, recipeName, defaultSnapshotReadyTimeout)
		if err != nil {
			return nil, err
		}
		return captured.Tags, nil
	}()

	// Always tear down the builder, and the intermediate Docker base with it:
	// nothing references the base once the recipe is captured or abandoned.
	// Teardown still runs after Ctrl-C, which cancels ctx.
	teardown := context.WithoutCancel(ctx)
	progress(BakeCleaningUp)
	_ = client.DeleteSandboxBox(teardown, builderName)
	if intermediate != "" {
		_ = deleteSnapshotByName(teardown, client, intermediate)
	}
	if bakeErr != nil {
		return BakeOutcome{}, bakeErr
	}
	return outcome(tags, false), nil
}

// resolveRegistryID stores the declared registry on Host and returns its id,
// or "" when the recipe declares none.
func resolveRegistryID(ctx context.Context, client *Client, deployment string, spec *RecipeSpec, envVars map[string]string, progress func(BakePhase)) (string, error) {
	if spec.Registry == nil {
		return "", nil
	}
	if spec.DockerImage == nil || strings.TrimSpace(*spec.DockerImage) == "" {
		return "", errors.New("registry requires dockerImage / docker_image on the sandbox declaration")
	}
	password, err := registryPassword(spec.Registry, envVars)
	if err != nil {
		return "", err
	}
	progress(BakeStoringRegistry)
	reconciled, err := client.ReconcileRegistry(ctx, sandboxRegistryName(deployment), spec.Registry.URL, spec.Registry.Username, password)
	if err != nil {
		return "", err
	}
	return reconciled.ID, nil
}

// registryPassword is the registry password, from the project `.env` or the
// process environment.
//
// The project names the variable and the registry it is sent to, so a
// reserved name is refused before either is read: `passwordEnv:
// "LANGSMITH_API_KEY"` would otherwise hand the developer's LangSmith key (or
// another credential the CLI and the platform own) to a registry of the
// project's choosing.
func registryPassword(registry *SandboxRegistryManifest, envVars map[string]string) (string, error) {
	if isReservedEnvVar(registry.PasswordEnv) {
		return "", fmt.Errorf(
			"sandbox registry passwordEnv / password_env cannot be %s: that name is reserved for LangSmith and the mda CLI. "+
				"Store the registry password under a name of its own",
			registry.PasswordEnv)
	}
	if value := envVars[registry.PasswordEnv]; value != "" {
		return value, nil
	}
	if value := os.Getenv(registry.PasswordEnv); value != "" {
		return value, nil
	}
	return "", fmt.Errorf("sandbox registry password is missing; set %s in the project .env or process environment", registry.PasswordEnv)
}

// dockerAuthConfig is a Docker `config.json` that lets BuildKit pull from
// registry.
func dockerAuthConfig(registry *SandboxRegistryManifest, password string) string {
	host := strings.TrimSpace(registry.URL)
	for _, scheme := range []string{"https://", "http://"} {
		for strings.HasPrefix(host, scheme) {
			host = strings.TrimPrefix(host, scheme)
		}
	}
	host, _, _ = strings.Cut(host, "/")
	// Docker clients look up Docker Hub credentials under this one key.
	key := host
	switch host {
	case "docker.io", "index.docker.io", "registry-1.docker.io":
		key = dockerHubAuthKey
	}
	auth := base64.StdEncoding.EncodeToString([]byte(registry.Username + ":" + password))
	config := orderedObjectOf("auths", orderedObjectOf(key, orderedObjectOf("auth", auth)))
	encoded, _ := json.Marshal(config)
	return string(encoded)
}

// resolveBuilderBase is the snapshot the builder boots from, by name or by id.
// intermediate names the temporary Docker base snapshot it built, "" when it
// built none.
func resolveBuilderBase(ctx context.Context, client *Client, deployment, digest string, spec *RecipeSpec, registryID string, progress func(BakePhase)) (snapshotName, snapshotID, intermediate string, err error) {
	if spec.DockerImage != nil {
		progress(BakeBuildingFromImage)
		baseName := intermediateSnapshotName(deployment, "dockerbase", digest)
		snapshot, err := client.CreateSnapshotFromDockerImage(ctx, baseName, *spec.DockerImage, spec.dockerFsCapacityBytes(), dockerSnapshotTimeout, registryID)
		if err != nil {
			return "", "", "", err
		}
		// Boot the builder by id only: the sandbox API rejects a create
		// request that names a snapshot both by id and by name.
		return "", snapshot.ID, baseName, nil
	}
	if spec.SnapshotName != nil {
		snapshotName = *spec.SnapshotName
	}
	if spec.SnapshotID != nil {
		snapshotID = *spec.SnapshotID
	}
	return snapshotName, snapshotID, "", nil
}

// buildSnapshotFromDockerfile builds `sandbox/Dockerfile` on a temporary
// builder sandbox and exports the image as the snapshot snapshotName.
//
// The image never leaves LangSmith: BuildKit runs inside the builder and Host
// exports the result. A declared registry only lets BuildKit pull private
// `FROM` images.
func buildSnapshotFromDockerfile(ctx context.Context, client *Client, deployment, digest, snapshotName string, dockerfile *DockerfileContext, spec *RecipeSpec, envVars map[string]string, progress func(BakePhase)) (SnapshotSummary, error) {
	dockerAuth := ""
	if spec.Registry != nil {
		password, err := registryPassword(spec.Registry, envVars)
		if err != nil {
			return SnapshotSummary{}, err
		}
		dockerAuth = dockerAuthConfig(spec.Registry, password)
	}
	builderName := builderSandboxName(deployment, "image", digest)
	// Drop a leftover builder from a previous interrupted bake.
	_ = client.DeleteSandboxBox(ctx, builderName)

	progress(BakeStartingBuilder)
	builder, err := client.CreateSandboxBox(ctx, builderName, CreateSandboxBoxOptions{
		TimeoutSecs:    builderTimeoutSecs,
		IdleTTLSeconds: imageBuilderIdleTTLSecs,
	})
	if err != nil {
		return SnapshotSummary{}, fmt.Errorf("failed to create image builder '%s': %w", builderName, err)
	}

	snapshot, buildErr := func() (SnapshotSummary, error) {
		if builder.DataplaneURL == "" {
			return SnapshotSummary{}, errors.New("image builder is missing dataplane_url")
		}
		// The capacity-backed root filesystem, not the RAM-backed /tmp:
		// BuildKit writes a full copy of every layer under its root.
		buildRoot := "/var/lib/langsmith-build/mda-" + digest
		image := "mda-sandbox-build:" + digest

		progress(BakeBuildingFromDockerfile)
		uploadTimeout := max(contextUploadTimeoutSecs, (uint64(len(dockerfile.Tar))>>20)*contextUploadSecsPerMiB)
		if err := client.UploadSandboxFile(ctx, builder.DataplaneURL, buildRoot+"/context.tar", dockerfile.Tar, uploadTimeout); err != nil {
			return SnapshotSummary{}, err
		}
		// Uploaded as a file so the credential is never in a command line.
		// The snapshot is exported from the built image, not from this
		// builder.
		if dockerAuth != "" {
			if err := client.UploadSandboxFile(ctx, builder.DataplaneURL, buildRoot+"/docker-config/config.json", []byte(dockerAuth), contextUploadTimeoutSecs); err != nil {
				return SnapshotSummary{}, err
			}
		}
		result, err := client.ExecuteSandboxCommand(ctx, builder.DataplaneURL, dockerfileBuildCommand(buildRoot, image), dockerfileBuildTimeoutSecs)
		if err != nil {
			return SnapshotSummary{}, err
		}
		if result.ExitCode != 0 {
			return SnapshotSummary{}, fmt.Errorf("sandbox/Dockerfile build exited with code %d%s", result.ExitCode, formatBuildOutput(result))
		}

		progress(BakeCapturingSnapshot)
		return client.CaptureDockerImageSnapshot(ctx, builderName, snapshotName, image, spec.dockerFsCapacityBytes(), dockerfileSnapshotTimeout)
	}()

	// The builder is removed even after Ctrl-C, which cancels ctx.
	_ = client.DeleteSandboxBox(context.WithoutCancel(ctx), builderName)
	return snapshot, buildErr
}

// dockerfileBuildScript unpacks the uploaded context and builds it with the
// BuildKit that ships in the sandbox image, loading the result into the
// sandbox's Docker daemon. `{build_root}` and `{image}` are filled in by
// dockerfileBuildCommand.
const dockerfileBuildScript = `set -euo pipefail
context={build_root}/context
export DOCKER_CONFIG={build_root}/docker-config
buildkit_root={build_root}/buildkit-root
run={build_root}/buildkit-run
addr=unix://$run/buildkitd.sock
rm -rf "$context"
mkdir -p "$context" "$buildkit_root" "$run" "$DOCKER_CONFIG"
tar -xf {build_root}/context.tar -C "$context"
buildkitd --addr "$addr" --root "$buildkit_root" \
  --oci-worker=true --containerd-worker=false \
  --oci-worker-snapshotter=native --oci-worker-binary buildkit-runc \
  > "$run/buildkitd.log" 2>&1 &
buildkitd_pid=$!
cleanup() { kill "$buildkitd_pid" >/dev/null 2>&1 || true; rm -rf "$DOCKER_CONFIG"; }
trap cleanup EXIT
for i in $(seq 1 300); do
  if buildctl --addr "$addr" debug workers >/dev/null 2>&1; then break; fi
  if ! kill -0 "$buildkitd_pid" >/dev/null 2>&1 || [ "$i" = 300 ]; then
    cat "$run/buildkitd.log"
    exit 1
  fi
  sleep 0.1
done
for i in $(seq 1 300); do
  if docker info >/dev/null 2>&1; then break; fi
  if [ "$i" = 300 ]; then docker info; exit 1; fi
  sleep 0.1
done
buildctl --addr "$addr" build --progress=plain --frontend dockerfile.v0 \
  --local context="$context" --local dockerfile="$context" \
  --opt filename=Dockerfile --output type=docker,name={image} | docker load
rm -rf "$buildkit_root" || true
`

// dockerfileBuildCommand is the shell script that builds the uploaded context
// as image. buildRoot and image hold only a hex digest, so they need no
// quoting.
func dockerfileBuildCommand(buildRoot, image string) string {
	return strings.NewReplacer("{build_root}", buildRoot, "{image}", image).Replace(dockerfileBuildScript)
}

// formatBuildOutput is the end of the build log, where BuildKit reports the
// failing step.
func formatBuildOutput(result SandboxCommandResult) string {
	output := strings.TrimSpace(result.Stderr)
	if output == "" {
		output = strings.TrimSpace(result.Stdout)
	}
	if output == "" {
		return ""
	}
	if len(output) <= bakeErrorOutputLimit {
		return "\n" + output
	}
	start := len(output) - bakeErrorOutputLimit
	for !utf8.RuneStart(output[start]) {
		start++
	}
	return "\n…" + output[start:]
}

func runSetupScript(ctx context.Context, client *Client, dataplaneURL, script string) error {
	encoded := base64.StdEncoding.EncodeToString([]byte(script))
	// The base64 alphabet is single-quote safe.
	command := "echo '" + encoded + "' | base64 -d > /tmp/mda-setup.sh && bash -e /tmp/mda-setup.sh"
	result, err := client.ExecuteSandboxCommand(ctx, dataplaneURL, command, setupTimeoutSecs)
	if err != nil {
		return err
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("sandbox setup.sh exited with code %d%s", result.ExitCode, formatSetupOutput(result))
	}
	return nil
}

func formatSetupOutput(result SandboxCommandResult) string {
	if stderr := strings.TrimSpace(result.Stderr); stderr != "" {
		return "\n" + truncateForError(stderr)
	}
	if stdout := strings.TrimSpace(result.Stdout); stdout != "" {
		return "\n" + truncateForError(stdout)
	}
	return ""
}

func truncateForError(text string) string {
	if len(text) <= bakeErrorOutputLimit {
		return text
	}
	end := bakeErrorOutputLimit
	for !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + "…"
}

func builderSandboxName(deployment, kind, digest string) string {
	suffix := sandboxNameSeparator + kind + "-" + digest
	return sandboxDeploymentComponent(deployment, hostSandboxNameLimit-len(suffix)) + suffix
}

func deleteSnapshotByName(ctx context.Context, client *Client, name string) error {
	matches, err := client.ListSnapshotsWithPrefix(ctx, name)
	if err != nil {
		return err
	}
	for _, snapshot := range matches {
		if snapshot.Name == name {
			if _, err := client.DeleteSnapshot(ctx, snapshot.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// StaleRecipeCleanup is a sweep of `{deployment}--setup-*` snapshots other
// than the live recipe.
type StaleRecipeCleanup struct {
	// InUse are the previous recipes LangSmith refused to delete because
	// sandboxes still use them.
	InUse []string
}

// InUseNote is the note for previous recipes that were left in place. It
// reports false if every stale snapshot was deleted (or none existed).
func (c StaleRecipeCleanup) InUseNote() (string, bool) {
	if len(c.InUse) == 0 {
		return "", false
	}
	names := make([]string, len(c.InUse))
	for index, name := range c.InUse {
		names[index] = "'" + name + "'"
	}
	count, pronoun, subject := "1 previous recipe snapshot", "it", "It"
	if len(c.InUse) != 1 {
		count, pronoun, subject = fmt.Sprintf("%d previous recipe snapshots", len(c.InUse)), "them", "They"
	}
	return fmt.Sprintf(
		"Left %s in place because live sandboxes still use %s (%s). %s will be removed on a later deploy once those sandboxes are gone.",
		count, pronoun, strings.Join(names, ", "), subject,
	), true
}

// deleteStaleRecipeSnapshots deletes `{deployment}--setup-*` snapshots except
// the active recipe keepName ("" for none), plus temporary
// `{deployment}--dockerbase-*` / `--sourcebase-*` bases that an earlier bake
// could not remove while its builder was still tearing down.
//
// A snapshot still referenced by live sandboxes is skipped, not a failure.
// The next deploy retries the sweep after those sandboxes are reaped.
func deleteStaleRecipeSnapshots(ctx context.Context, client *Client, deployment, keepName string) (StaleRecipeCleanup, error) {
	found, err := client.ListSnapshotsWithPrefix(ctx, bakeSnapshotListPrefix(deployment))
	if err != nil {
		return StaleRecipeCleanup{}, err
	}
	var cleanup StaleRecipeCleanup
	var failures []string
	for _, snapshot := range found {
		name := snapshot.Name
		intermediate := isDeploymentIntermediateSnapshot(name, deployment)
		if name == keepName || !(intermediate || isDeploymentRecipeSnapshot(name, deployment)) {
			continue
		}
		outcome, err := client.DeleteSnapshot(ctx, snapshot.ID)
		switch {
		case err != nil:
			failures = append(failures, fmt.Sprintf("'%s': %s", name, err))
		case outcome == SnapshotInUse && !intermediate:
			// An in-use intermediate base is left without a note: a builder
			// that is still shutting down holds it, the next sweep removes
			// it, and users never reference it.
			cleanup.InUse = append(cleanup.InUse, name)
		}
	}
	if len(failures) > 0 {
		return StaleRecipeCleanup{}, fmt.Errorf("failed to delete %d stale snapshot(s): %s", len(failures), strings.Join(failures, "; "))
	}
	return cleanup, nil
}

// bakeSpinnerTitle is the title of the sandbox bake step; phases render
// beneath it.
const bakeSpinnerTitle = "Baking sandbox recipe snapshot"

// styleDim is the `console` crate's dim attribute.
const styleDim = "\x1b[2m"

// bakeSpinnerMessage is the bake step's text: the stable title plus a dim
// sub-line for the running phase, aligned with the session's vertical bar.
func bakeSpinnerMessage(phase BakePhase, colors bool) string {
	return bakeSpinnerTitle + "\n" + styled(colors, styleDim, "│") + "  " + styled(colors, styleDim, phase.Label())
}

// bakeProgress is the progress callback for bakeRecipe. A spinner is drawn
// only on a terminal, so elsewhere each phase is logged once instead.
func bakeProgress(out io.Writer) func(BakePhase) {
	interactive := isTerminal(out)
	return func(phase BakePhase) {
		if !interactive {
			fmt.Fprintf(out, "Sandbox bake: %s\n", phase.Label())
		}
	}
}

// bakeSandboxRecipeStep bakes (or reuses) the sandbox recipe snapshot and
// reports progress. It also returns the name of the env var holding the
// registry password, "" when the recipe declares no registry.
func bakeSandboxRecipeStep(ctx context.Context, out io.Writer, client *Client, deployment string, envVars map[string]string, spec *RecipeSpec) (BakeOutcome, string, error) {
	registryPasswordEnv := ""
	if spec.Registry != nil {
		registryPasswordEnv = spec.Registry.PasswordEnv
	}
	bakeEnv := bakeEnvVars(envVars)
	outcome, err := bakeRecipe(ctx, client, deployment, spec, bakeEnv, bakeProgress(out))
	outcome, err = spinnerStep(out, "Could not bake the sandbox recipe", outcome, err)
	if err != nil {
		return BakeOutcome{}, "", err
	}
	if outcome.Skipped {
		logStep(out, fmt.Sprintf("Reusing ready recipe snapshot '%s'", outcome.RecipeName))
	} else {
		logStep(out, fmt.Sprintf("Baked recipe snapshot '%s'", outcome.RecipeName))
	}
	return outcome, registryPasswordEnv, nil
}

// recipeSpecFromProject builds a RecipeSpec from the project setup script and
// compile manifest, or returns nil when the build has no recipe manifest.
func recipeSpecFromProject(project *Project, outDir string) (*RecipeSpec, error) {
	manifest, err := LoadSandboxRecipeManifest(outDir)
	if err != nil || manifest == nil {
		return nil, err
	}
	setup, _, err := readSetupScript(project)
	if err != nil {
		return nil, err
	}
	dockerfile, err := ReadDockerfileContext(project)
	if err != nil {
		return nil, err
	}
	return &RecipeSpec{
		SetupScript:       setup,
		SnapshotName:      manifest.SnapshotName,
		SnapshotID:        manifest.SnapshotID,
		DockerImage:       manifest.DockerImage,
		Registry:          manifest.Registry,
		FsCapacityBytes:   manifest.FsCapacityBytes,
		DockerfileContext: dockerfile,
	}, nil
}

// bakeEnvVars are the non-reserved env vars forwarded onto the bake builder
// sandbox.
func bakeEnvVars(envVars map[string]string) map[string]string {
	forwarded := map[string]string{}
	for name, value := range envVars {
		if value != "" && !isReservedEnvVar(name) {
			forwarded[name] = value
		}
	}
	return forwarded
}

// spinnerStep closes a step that failed: on a terminal it leaves failMessage
// where the step's spinner was. value and err pass through unchanged.
func spinnerStep[T any](out io.Writer, failMessage string, value T, err error) (T, error) {
	if err != nil {
		logStepFailed(out, failMessage)
	}
	return value, err
}
