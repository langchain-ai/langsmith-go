package mda

// Port of crates/mda/src/deploy/helpers.rs: the pure helpers of deploy. They
// name a deployment's sandboxes, bake snapshots and registry (deploy and the
// runtimes create resources under these names; delete finds them again by the
// same rules), turn a project's env vars into deployment secrets, and read
// fields off host-backend deployment objects. Endpoint resolution is in
// endpoints.go, deployment lookup in deployments.go, the Context Hub base URL
// in context_hub.go and the recipe digest in compile_sandbox_recipe.go.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/langchain-ai/langsmith-go/cli/internal/projectauth"
)

const (
	// recipeDigestLength is the hex length of a recipe digest.
	recipeDigestLength = 16
	// sandboxNameSeparator joins a deployment name to what it owns.
	sandboxNameSeparator = "--"
	// recipeSetupSegment follows the separator in a recipe snapshot name.
	recipeSetupSegment = "setup-"
	// hostSandboxNameLimit is Host's limit on sandbox and snapshot names.
	hostSandboxNameLimit = 63
	// maxRecipeDeploymentComponentLength keeps `{component}--setup-{digest}`
	// within hostSandboxNameLimit.
	maxRecipeDeploymentComponentLength = hostSandboxNameLimit - len(sandboxNameSeparator) - len(recipeSetupSegment) - recipeDigestLength

	// sandboxDigestLength is the hex length of the identity digest the
	// runtimes append to a sandbox name.
	sandboxDigestLength = 12
	// fallbackSuffixLength is the hex length of the collision-fallback suffix
	// the runtimes add when a deterministic sandbox name is already taken.
	fallbackSuffixLength = 8
	// Deployment component lengths that keep primary and fallback names within
	// Host's limit.
	maxPrimaryDeploymentComponentLength  = 49
	maxFallbackDeploymentComponentLength = 40
	// sandboxDeploymentDigestLength is the hex length that distinguishes
	// truncated deployment names.
	sandboxDeploymentDigestLength = 8
)

// intermediateSnapshotKinds are the temporary base snapshots a bake creates
// before setup.sh runs: dockerbase (built from dockerImage) and sourcebase
// (captured from an existing sandbox).
var intermediateSnapshotKinds = []string{"dockerbase", "sourcebase"}

// sandboxDeploymentComponent is the deployment name as it appears in the
// names of what it owns: itself when it fits, else a prefix and a digest.
func sandboxDeploymentComponent(deploymentName string, maxLength int) string {
	if utf8.RuneCountInString(deploymentName) <= maxLength {
		return deploymentName
	}
	digest := sha256.Sum256([]byte(deploymentName))
	prefix := []rune(deploymentName)[:maxLength-sandboxDeploymentDigestLength-1]
	return string(prefix) + "-" + hex.EncodeToString(digest[:])[:sandboxDeploymentDigestLength]
}

// sandboxRegistryName is the deployment-owned Host registry for private
// Docker pulls.
func sandboxRegistryName(deployment string) string {
	return deployment + sandboxNameSeparator + "registry"
}

// recipeSnapshotPrefix is the prefix shared by every recipe snapshot of a
// deployment.
func recipeSnapshotPrefix(deployment string) string {
	return sandboxDeploymentComponent(deployment, maxRecipeDeploymentComponentLength) + sandboxNameSeparator + recipeSetupSegment
}

// isDeploymentRecipeSnapshot reports whether name is a recipe snapshot owned
// by deployment.
func isDeploymentRecipeSnapshot(name, deployment string) bool {
	digest, ok := strings.CutPrefix(name, recipeSnapshotPrefix(deployment))
	return ok && digest != "" && !strings.Contains(digest, sandboxNameSeparator)
}

func intermediateSnapshotPrefix(deployment, kind string) string {
	maxComponent := hostSandboxNameLimit - len(sandboxNameSeparator) - len(kind) - 1 - recipeDigestLength
	return sandboxDeploymentComponent(deployment, maxComponent) + sandboxNameSeparator + kind + "-"
}

// isDeploymentIntermediateSnapshot reports whether name is a temporary bake
// base snapshot owned by deployment. It requires an exact recipe digest after
// the prefix, so a neighbour deployment whose name merely shares a prefix is
// not swept up.
func isDeploymentIntermediateSnapshot(name, deployment string) bool {
	for _, kind := range intermediateSnapshotKinds {
		if digest, ok := strings.CutPrefix(name, intermediateSnapshotPrefix(deployment, kind)); ok && isRecipeDigest(digest) {
			return true
		}
	}
	return false
}

func isRecipeDigest(value string) bool {
	return len(value) == recipeDigestLength && isLowercaseHex(value)
}

// isDeploymentBakeSnapshot reports whether name is any bake snapshot (recipe
// or temporary base) owned by deployment.
func isDeploymentBakeSnapshot(name, deployment string) bool {
	return isDeploymentRecipeSnapshot(name, deployment) || isDeploymentIntermediateSnapshot(name, deployment)
}

// bakeSnapshotListPrefix is a prefix that lists every bake snapshot deployment
// owns in one request. Neighbour deployments can share it; filter results with
// isDeploymentBakeSnapshot.
func bakeSnapshotListPrefix(deployment string) string {
	shared := recipeSnapshotPrefix(deployment)
	for _, kind := range intermediateSnapshotKinds {
		shared = commonPrefix(shared, intermediateSnapshotPrefix(deployment, kind))
	}
	return shared
}

func commonPrefix(left, right string) string {
	end := 0
	for end < len(left) {
		l, size := utf8.DecodeRuneInString(left[end:])
		r, _ := utf8.DecodeRuneInString(right[min(end, len(right)):])
		if end >= len(right) || l != r {
			break
		}
		end += size
	}
	return left[:end]
}

// sandboxNamePrefix is the stable primary-name prefix shared by every managed
// sandbox a deployment creates.
func sandboxNamePrefix(deploymentName string) string {
	return sandboxDeploymentComponent(deploymentName, maxPrimaryDeploymentComponentLength) + sandboxNameSeparator
}

// sandboxNamePrefixes are the prefixes delete must query for primary and
// shortened fallback names. Collision fallback names reserve nine characters
// for `-<8 hex>`, so their deployment component may be shorter than the stable
// primary component.
func sandboxNamePrefixes(deploymentName string) []string {
	primary := sandboxNamePrefix(deploymentName)
	fallback := sandboxDeploymentComponent(deploymentName, maxFallbackDeploymentComponentLength) + sandboxNameSeparator
	if fallback == primary {
		return []string{primary}
	}
	return []string{primary, fallback}
}

// isDeploymentSandbox reports whether sandboxName is one this deployment's
// runtime created.
//
// The prefix alone is not conclusive: a deployment may itself be named with a
// `--` in it, so `my-agent--` would otherwise sweep up sandboxes belonging to
// a separate `my-agent--foo` deployment. Requiring the remainder to be exactly
// the digest the runtimes generate (optionally plus their collision-fallback
// suffix) keeps teardown from deleting a neighbour's sandbox.
func isDeploymentSandbox(sandboxName, deploymentName string) bool {
	for _, prefix := range sandboxNamePrefixes(deploymentName) {
		if suffix, ok := strings.CutPrefix(sandboxName, prefix); ok && isManagedSandboxSuffix(suffix) {
			return true
		}
	}
	return false
}

func isManagedSandboxSuffix(suffix string) bool {
	digest, fallback, hasFallback := strings.Cut(suffix, "-")
	if len(digest) != sandboxDigestLength || !isLowercaseHex(digest) {
		return false
	}
	return !hasFallback || (len(fallback) == fallbackSuffixLength && isLowercaseHex(fallback))
}

func isLowercaseHex(value string) bool {
	if value == "" {
		return false
	}
	for _, ch := range value {
		if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') {
			return false
		}
	}
	return true
}

// deploymentRuntimeURL extracts the deployed Agent Server URL from a
// host-backend deployment payload.
func deploymentRuntimeURL(deployment map[string]any) (string, bool) {
	topLevelKeys := []string{"deployment_url", "api_url", "runtime_url", "host_url", "app_url", "url"}
	for _, key := range topLevelKeys {
		if url, ok := httpURL(deployment[key]); ok {
			return url, true
		}
	}
	for _, nestedKey := range []string{"source_config", "active_revision", "latest_revision"} {
		object, ok := deployment[nestedKey].(map[string]any)
		if !ok {
			continue
		}
		for _, key := range append(topLevelKeys[:len(topLevelKeys):len(topLevelKeys)], "custom_url") {
			if url, ok := httpURL(object[key]); ok {
				return url, true
			}
		}
	}
	return "", false
}

func httpURL(value any) (string, bool) {
	text, ok := value.(string)
	if !ok {
		return "", false
	}
	url := strings.TrimRight(strings.TrimSpace(text), "/")
	return url, strings.HasPrefix(url, "http://") || strings.HasPrefix(url, "https://")
}

// validatedAgentServerURL parses the Agent Server URL channel webhooks point
// at: absolute HTTPS without credentials, query, or fragment.
func validatedAgentServerURL(raw string) (*url.URL, error) {
	parsed, err := url.Parse(raw)
	if err != nil {
		return nil, fmt.Errorf("Agent Server URL is invalid: %w", err)
	}
	if parsed.Scheme == "" {
		return nil, errors.New("Agent Server URL is invalid: relative URL without a base")
	}
	password, _ := parsed.User.Password()
	hasCredentials := parsed.User.Username() != "" || password != ""
	if parsed.Scheme != "https" || parsed.Hostname() == "" || hasCredentials ||
		parsed.RawQuery != "" || parsed.ForceQuery || strings.Contains(raw, "#") || parsed.Opaque != "" {
		return nil, errors.New("Agent Server URL must be absolute HTTPS without credentials, query, or fragment")
	}
	return parsed, nil
}

// Env vars deploy and `mda dev` read or set.
const (
	// mdaSandboxAPIEndpointEnv is the deploy-owned full endpoint for the
	// LangSmith managed-sandbox API.
	mdaSandboxAPIEndpointEnv = "MDA_SANDBOX_API_ENDPOINT"
	// sandboxEndpointEnv is `mda dev` only: a LangSmith API whose sandboxes the
	// local Agent Server uses, when the LangSmith it runs against has none. The
	// runtime reads the same name, and `mda dev` bakes the recipe there.
	sandboxEndpointEnv = projectauth.SandboxEndpointEnv
	// sandboxAPIKeyEnv is `mda dev` only: the key for sandboxEndpointEnv.
	sandboxAPIKeyEnv = projectauth.SandboxAPIKeyEnv
	// sandboxWorkspaceIDEnv is `mda dev` only: the workspace for
	// sandboxEndpointEnv.
	sandboxWorkspaceIDEnv = "LANGSMITH_SANDBOX_WORKSPACE_ID"
	// buildArtifactsTokenEnv is the deploy-owned token the runtime reads build
	// artifacts with.
	buildArtifactsTokenEnv = "MDA_BUILD_ARTIFACTS_TOKEN"
	// mdaHandoffSecretEnv is the deploy-owned credential for internal MDA
	// loopback calls.
	mdaHandoffSecretEnv = "MDA_HANDOFF_SECRET"
	// mdaDeploymentNameEnv is the deploy-time deployment name handed to the
	// runtime for resource attribution.
	mdaDeploymentNameEnv = "MDA_DEPLOYMENT_NAME"
	// mdaSandboxRecipeSnapshotEnv is the deploy-owned recipe snapshot name the
	// runtime clones for new thread sandboxes.
	mdaSandboxRecipeSnapshotEnv = "MDA_SANDBOX_RECIPE_SNAPSHOT"
	// mdaAssistantIDEnv is the LangGraph graphs / assistant ID (langgraph.json
	// graphs key). Channel ingress (Slack, GitHub) reads it so runs target the
	// compiled graph instead of the hardcoded "agent" fallback.
	mdaAssistantIDEnv = "MDA_ASSISTANT_ID"
	// ffResumeDrainedRunsEnv is the Agent Server flag that pauses in-flight
	// Python runs at a superstep boundary on shutdown and re-queues them, so
	// another replica resumes them from their checkpoint instead of cancelling
	// them after the grace period. Needs langgraph>=1.2.15; the server ignores
	// it for TypeScript graphs.
	ffResumeDrainedRunsEnv = "FF_RESUME_DRAINED_RUNS"
	// mdaLangsmithURLEnv is the LangSmith UI of the environment the deployment
	// runs in, for links that channels post into LangSmith Studio.
	mdaLangsmithURLEnv = "MDA_LANGSMITH_URL"
	// corsAllowOriginsEnv is the LangGraph Agent Server CORS allowlist (exact
	// origins, comma-separated).
	corsAllowOriginsEnv = "CORS_ALLOW_ORIGINS"
	// mdaPublicAppURLEnv is the public browser origin used for Connect
	// redirects and CORS derivation.
	mdaPublicAppURLEnv = "MDA_PUBLIC_APP_URL"
	// mdaPublicAPIURLEnv is the public Agent Server base URL used for Slack
	// OAuth redirect_uri.
	mdaPublicAPIURLEnv = "MDA_PUBLIC_API_URL"
	// mdaCorsOriginsEnv is an optional comma-separated list of extra browser
	// origins for CORS.
	mdaCorsOriginsEnv = "MDA_CORS_ORIGINS"
)

// isTerminalStatus reports the revision statuses that end status polling
// (success, failure, or external interruption).
func isTerminalStatus(status string) bool {
	switch status {
	case "DEPLOYED", "CREATE_FAILED", "BUILD_FAILED", "DEPLOY_FAILED", "SKIPPED", "INTERRUPTED":
		return true
	}
	return false
}

// isFailedStatus reports the statuses that mean the deployment failed.
func isFailedStatus(status string) bool {
	switch status {
	case "CREATE_FAILED", "BUILD_FAILED", "DEPLOY_FAILED":
		return true
	}
	return false
}

// isInterruptedStatus reports whether a revision was interrupted or cancelled
// from another interface (e.g. the LangSmith UI) rather than building to a
// success or failure here.
func isInterruptedStatus(status string) bool {
	return status == "INTERRUPTED"
}

// reservedEnvVars are the env vars that the platform or deploy sets on the
// deployment (auth, runtime wiring, reserved platform configuration).
var reservedEnvVars = []string{
	buildArtifactsTokenEnv,
	"LANGCHAIN_TRACING_V2",
	"LANGSMITH_TRACING_V2",
	"LANGCHAIN_ENDPOINT",
	"LANGCHAIN_PROJECT",
	"LANGSMITH_PROJECT",
	"LANGSMITH_LANGGRAPH_GIT_REPO",
	"LANGGRAPH_GIT_REPO_PATH",
	"LANGCHAIN_API_KEY",
	"LANGCHAIN_WORKSPACE_ID",
	"LANGGRAPH_HOST_API_KEY",
	"LANGSMITH_CONTROL_PLANE_API_KEY",
	"POSTGRES_URI",
	"POSTGRES_PASSWORD",
	"DATABASE_URI",
	"LANGSMITH_LANGGRAPH_GIT_REF",
	"LANGSMITH_LANGGRAPH_GIT_REF_SHA",
	"LANGGRAPH_AUTH_TYPE",
	"LANGSMITH_AUTH_ENDPOINT",
	"LANGSMITH_TENANT_ID",
	"LANGSMITH_AUTH_VERIFY_TENANT_ID",
	"LANGSMITH_HOST_PROJECT_ID",
	"LANGSMITH_HOST_PROJECT_NAME",
	"LANGSMITH_HOST_REVISION_ID",
	"LOG_JSON",
	"LOG_DICT_TRACEBACKS",
	"REDIS_URI",
	"LANGCHAIN_CALLBACKS_BACKGROUND",
	"DD_TRACE_PSYCOPG_ENABLED",
	"DD_TRACE_REDIS_ENABLED",
	"LANGSMITH_DEPLOYMENT_NAME",
	"LANGGRAPH_CLOUD_LICENSE_KEY",
	APIKeyEnv,
	EndpointEnv,
	"POSTGRES_URI_CUSTOM",
	"REDIS_URI_CUSTOM",
	"PATH",
	"PORT",
	"MOUNT_PREFIX",
	"LSD_ENV",
	"LSD_DD_API_KEY",
	"LSD_DD_ENDPOINT",
	"LSD_DEPLOYMENT_TYPE",
	// Deploy-owned, per-revision credential for internal MDA loopback calls.
	mdaHandoffSecretEnv,
	// Deploy-owned: the runtime names its sandboxes after this, and delete
	// looks them up by the real deployment name.
	mdaDeploymentNameEnv,
	// Deploy-owned: baked recipe snapshot name the runtime clones for new
	// threads.
	mdaSandboxRecipeSnapshotEnv,
	// Deploy-owned: runtime sandbox calls must use the same platform API
	// surface as deploy preflight, rather than deriving one from the tracing
	// endpoint.
	mdaSandboxAPIEndpointEnv,
	// Deploy-owned: Python deploys always resume drained runs.
	ffResumeDrainedRunsEnv,
	// `mda dev` only: it unscopes headerless local callers, so never on a
	// deployment.
	"MDA_LOCAL_DEV",
}

// reservedCLIEnvVars are the env vars that only the CLI reads, from the shell
// or the env file. The deployment never gets them.
var reservedCLIEnvVars = []string{
	// Sandboxes in another LangSmith, for `mda dev` only. The local Agent
	// Server reads them from the staged .env; the key never reaches a
	// deployment or a recipe's builder box.
	sandboxEndpointEnv,
	sandboxAPIKeyEnv,
	sandboxWorkspaceIDEnv,
	// Point channel app setup at another Agent Auth. The key belongs to that
	// LangSmith, never to the deployment.
	"MDA_AGENT_AUTH_URL",
	"MDA_AGENT_AUTH_API_KEY",
	"MDA_AGENT_AUTH_TENANT_ID",
	// Agent Auth's OAuth callback, which a new Linear app lists, when the CLI
	// cannot derive it (the local stack sets it).
	"MDA_AGENT_AUTH_OAUTH_CALLBACK_URL",
	// Where a new GitHub App is created, or an existing App with its webhook
	// secret and installation, without a prompt. Agent Auth keeps the App; the
	// deployment never gets them as env vars (GH_WEBHOOK_SECRET is the
	// runtime's own override and is uploaded).
	"MDA_GITHUB_APP_OWNER",
	"MDA_GITHUB_APP_ID",
	"MDA_GITHUB_APP_PRIVATE_KEY_FILE",
	"MDA_GITHUB_APP_INSTALLATION_ID",
	"MDA_GITHUB_WEBHOOK_SECRET",
	// A Linear app's credentials instead of the prompts. Agent Auth keeps
	// them; the deployment never gets them as env vars.
	"MDA_LINEAR_CLIENT_ID",
	"MDA_LINEAR_CLIENT_SECRET",
	"MDA_LINEAR_WEBHOOK_SECRET",
	"MDA_LINEAR_WORKSPACE",
	// A brought GitHub App's webhook URL that stays where it is.
	"MDA_GITHUB_WEBHOOK_ELSEWHERE",
	// The user's own Slack app's credentials instead of the prompts. Trigger
	// Server or Agent Auth keeps them; the deployment never gets them as env
	// vars.
	"MDA_SLACK_BOT_TOKEN",
	"MDA_SLACK_SIGNING_SECRET",
	// Where Slack reaches the Channel Service, when not the LangSmith API.
	"MDA_CHANNEL_INGRESS_URL",
	// The deployment name is the agent ID, and the environment is the
	// --agent-environment default. Host sets the agent environment's tracing
	// project, and the LangSmith SDK skips tracing when it also sees an agent
	// address.
	"LANGSMITH_AGENT_ID",
	agentEnvironmentEnv,
}

// isReservedEnvVar reports whether the deployment must never get name as a
// secret.
func isReservedEnvVar(name string) bool {
	return slices.Contains(reservedEnvVars, name) || slices.Contains(reservedCLIEnvVars, name)
}

func sortedEnvNames(envVars map[string]string) []string {
	names := make([]string, 0, len(envVars))
	for name := range envVars {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func validateUploadSecrets(env Env) error {
	var names []string
	for _, name := range sortedKeys(env.Unresolved) {
		if env.Unresolved[name] && !isReservedEnvVar(name) {
			names = append(names, name)
		}
	}
	if len(names) > 0 {
		return fmt.Errorf("unresolved references in %s: define referenced variables earlier in the env file, not in the shell", strings.Join(names, ", "))
	}
	return nil
}

// secretsFromEnv converts env vars into deployment secrets, in name order,
// dropping reserved and empty values.
func secretsFromEnv(envVars map[string]string) []Secret {
	var secrets []Secret
	for _, name := range sortedEnvNames(envVars) {
		if value := envVars[name]; value != "" && !isReservedEnvVar(name) {
			secrets = append(secrets, Secret{Name: name, Value: value})
		}
	}
	return secrets
}

// droppedReservedEnvVars are the env file names, in order, that a user may
// expect on the deployment but that the platform sets instead. The API key is
// left out: it is the CLI's own credential.
func droppedReservedEnvVars(envVars map[string]string) []string {
	var names []string
	for _, name := range sortedEnvNames(envVars) {
		if envVars[name] != "" && slices.Contains(reservedEnvVars, name) && name != APIKeyEnv {
			names = append(names, name)
		}
	}
	return names
}

// withoutSecret drops every secret called name.
func withoutSecret(secrets []Secret, name string) []Secret {
	return slices.DeleteFunc(secrets, func(secret Secret) bool { return secret.Name == name })
}

// replaceSecret sets name to value in place when it is present, else appends
// it.
func replaceSecret(secrets []Secret, name, value string) []Secret {
	for i := range secrets {
		if secrets[i].Name == name {
			secrets[i].Value = value
			return secrets
		}
	}
	return append(secrets, Secret{Name: name, Value: value})
}

// ownSecret makes name the deploy-owned value: any copy carried over from the
// env file is dropped and the new one goes last.
func ownSecret(secrets []Secret, name, value string) []Secret {
	return append(withoutSecret(secrets, name), Secret{Name: name, Value: value})
}

func hasSecret(secrets []Secret, name string) bool {
	return slices.ContainsFunc(secrets, func(secret Secret) bool { return secret.Name == name })
}

// setMdaHandoffSecret injects a generated internal handoff credential,
// replacing any stale value.
func setMdaHandoffSecret(secrets []Secret, value string) []Secret {
	return replaceSecret(secrets, mdaHandoffSecretEnv, value)
}

// setWorkspaceIDSecret sets LANGSMITH_WORKSPACE_ID on the deployment to the
// resolved workspace ID.
//
// The runtime must be scoped to the same workspace the deployment is created
// in, so the resolved ID replaces any value carried over from the env file.
// Otherwise --workspace-id would move the deployment while leaving runtime
// sandbox / SDK calls pointed at the old workspace.
func setWorkspaceIDSecret(secrets []Secret, workspaceID string) []Secret {
	if workspaceID == "" {
		return secrets
	}
	return replaceSecret(secrets, WorkspaceIDEnv, workspaceID)
}

// ensureSandboxAPIEndpointSecret points runtime sandbox clients at the same
// platform API used by deploy.
func ensureSandboxAPIEndpointSecret(secrets []Secret, platformAPIURL string) []Secret {
	value, ok := sandboxAPIEndpoint(platformAPIURL)
	if !ok {
		return secrets
	}
	return ownSecret(secrets, mdaSandboxAPIEndpointEnv, value)
}

// sandboxAPIEndpoint builds the full managed-sandbox endpoint from a resolved
// platform API URL. ok is false when the URL is blank.
func sandboxAPIEndpoint(platformAPIURL string) (string, bool) {
	platformAPIURL = strings.TrimRight(strings.TrimSpace(platformAPIURL), "/")
	if platformAPIURL == "" {
		return "", false
	}
	return platformAPIURL + pathSandboxes, true
}

// ensureDeploymentNameSecret injects MDA_DEPLOYMENT_NAME so the runtime can
// name the sandboxes it creates after the deployment that owns them.
//
// The platform reserves LANGSMITH_DEPLOYMENT_NAME, but nothing guarantees it
// is present in the container, and it is not forwarded from the env file.
// Passing the deploy-time name explicitly is what lets delete find those
// sandboxes again.
//
// Deploy owns this value and overwrites anything already in secrets. A stale
// or copied env file entry would otherwise prefix this deployment's sandboxes
// with another deployment's name, putting them out of reach of its own delete
// and inside the blast radius of the other one's.
func ensureDeploymentNameSecret(secrets []Secret, name string) []Secret {
	if name == "" {
		return secrets
	}
	return ownSecret(secrets, mdaDeploymentNameEnv, name)
}

// ensureRecipeSnapshotSecret injects mdaSandboxRecipeSnapshotEnv so the
// runtime clones the baked recipe for new threads. Deploy owns the value, as
// in ensureDeploymentNameSecret.
func ensureRecipeSnapshotSecret(secrets []Secret, recipeName string) []Secret {
	if recipeName == "" {
		return secrets
	}
	return ownSecret(secrets, mdaSandboxRecipeSnapshotEnv, recipeName)
}

// clearRecipeSnapshotSecret drops a previously injected recipe secret when
// the project has no sandbox.
func clearRecipeSnapshotSecret(secrets []Secret) []Secret {
	return withoutSecret(secrets, mdaSandboxRecipeSnapshotEnv)
}

// recipeSnapshotName is the deterministic recipe snapshot name for a
// deployment and digest. Long deployment names are shortened the same way
// thread sandbox names are, so `{component}--setup-{16}` stays within Host's
// limit.
func recipeSnapshotName(deployment, digest string) string {
	return recipeSnapshotPrefix(deployment) + digest
}

// recipeSnapshotReference is how the runtime must reference the baked recipe,
// given the tags Host assigned.
//
// Host resolves a bare snapshot name as `{name}:latest`. A snapshot built from
// a Docker image inherits the image's tag instead (`…--setup-abc` tagged
// `0.1.1`), so staging the bare name makes every thread create fail with
// `snapshot "…:latest" not found`. The assigned tag is pinned whenever
// `latest` is absent; a captured snapshot that already carries `latest` keeps
// the bare name.
func recipeSnapshotReference(name string, tags []string) string {
	if slices.Contains(tags, "latest") {
		return name
	}
	for _, tag := range tags {
		if strings.TrimSpace(tag) != "" {
			return name + ":" + tag
		}
	}
	return name
}

// intermediateSnapshotName is the name of a temporary bake base snapshot
// (`{deployment}--{kind}-{digest}`). Long deployment names are shortened like
// recipe names, so the result stays within Host's limit and remains
// attributable to one deployment.
func intermediateSnapshotName(deployment, kind, digest string) string {
	return intermediateSnapshotPrefix(deployment, kind) + digest
}

// ensureAssistantIDSecret injects mdaAssistantIDEnv so channel ingress
// invokes the compiled graph. Deploy owns the value, as in
// ensureDeploymentNameSecret.
func ensureAssistantIDSecret(secrets []Secret, assistantID string) []Secret {
	if assistantID == "" {
		return secrets
	}
	return ownSecret(secrets, mdaAssistantIDEnv, assistantID)
}

// ensureResumeDrainedRunsSecret turns ffResumeDrainedRunsEnv on, so a
// redeploy resumes long runs rather than cancelling them. Deploy owns the
// value, as in ensureDeploymentNameSecret.
func ensureResumeDrainedRunsSecret(secrets []Secret) []Secret {
	return ownSecret(secrets, ffResumeDrainedRunsEnv, "true")
}

// ensureLangsmithURLSecret injects mdaLangsmithURLEnv so channels link to the
// deployment's own LangSmith environment, the same one deploy prints as the
// dashboard. Deploy owns the value, as in ensureDeploymentNameSecret.
func ensureLangsmithURLSecret(secrets []Secret, url string) []Secret {
	if url == "" {
		return secrets
	}
	return ownSecret(secrets, mdaLangsmithURLEnv, url)
}

// publicAPIURLKind is how MDA_PUBLIC_API_URL reads for Events / Connect URLs.
type publicAPIURLKind int

const (
	// publicAPIURLMissing means the variable is unset or blank.
	publicAPIURLMissing publicAPIURLKind = iota
	// publicAPIURLHTTPS means the value is an https URL.
	publicAPIURLHTTPS
	// publicAPIURLNotHTTPS means the value is set but not https.
	publicAPIURLNotHTTPS
)

// publicAPIURL is the outcome of reading MDA_PUBLIC_API_URL.
type publicAPIURL struct {
	Kind publicAPIURLKind
	// URL is the trimmed value; "" when missing.
	URL string
}

// resolveHTTPSPublicAPIURL reads and classifies MDA_PUBLIC_API_URL from a
// merged env map.
func resolveHTTPSPublicAPIURL(envVars map[string]string) publicAPIURL {
	raw := strings.TrimRight(strings.TrimSpace(envVars[mdaPublicAPIURLEnv]), "/")
	switch {
	case raw == "":
		return publicAPIURL{Kind: publicAPIURLMissing}
	case strings.HasPrefix(raw, "https://"):
		return publicAPIURL{Kind: publicAPIURLHTTPS, URL: raw}
	default:
		return publicAPIURL{Kind: publicAPIURLNotHTTPS, URL: raw}
	}
}

// ensurePublicAPIURL injects MDA_PUBLIC_API_URL from the known Agent Server
// runtime URL.
//
// Slack OAuth redirect_uri must be the public deployment URL; the ASGI request
// origin on LangGraph Host is often an internal loopback. Nothing is added
// when the secret is already present or runtimeURL is empty or loopback.
func ensurePublicAPIURL(secrets []Secret, runtimeURL string) []Secret {
	if hasSecret(secrets, mdaPublicAPIURLEnv) {
		return secrets
	}
	trimmed := strings.TrimRight(strings.TrimSpace(runtimeURL), "/")
	if trimmed == "" || isLoopbackHTTPURL(trimmed) {
		return secrets
	}
	return append(secrets, Secret{Name: mdaPublicAPIURLEnv, Value: trimmed})
}

func isLoopbackHTTPURL(url string) bool {
	rest, ok := strings.CutPrefix(url, "https://")
	if !ok {
		rest = strings.TrimPrefix(url, "http://")
	}
	host, _, _ := strings.Cut(rest, "/")
	hostname, _, _ := strings.Cut(host, ":")
	switch hostname {
	case "localhost", "127.0.0.1", "::1":
		return true
	}
	return false
}

// ensureCORSAllowOrigins injects CORS_ALLOW_ORIGINS from MDA_PUBLIC_APP_URL /
// MDA_CORS_ORIGINS.
//
// LangGraph owns browser CORS for the whole Agent Server (including /ok and
// custom http.app routes). The managed HTTP app must not add a second
// Access-Control-Allow-Origin. Nothing is added when CORS_ALLOW_ORIGINS is
// already present or no public origins are configured.
func ensureCORSAllowOrigins(secrets []Secret, envVars map[string]string) []Secret {
	if hasSecret(secrets, corsAllowOriginsEnv) {
		return secrets
	}
	origins := resolveCORSAllowOrigins(envVars)
	if len(origins) == 0 {
		return secrets
	}
	return append(secrets, Secret{Name: corsAllowOriginsEnv, Value: strings.Join(origins, ",")})
}

// resolveCORSAllowOrigins builds the sorted exact-origin CORS allowlist for
// LangGraph CORS_ALLOW_ORIGINS.
//
// Origins are taken verbatim from MDA_PUBLIC_APP_URL and MDA_CORS_ORIGINS
// (trailing slashes stripped). Callers must list every browser origin that
// should be allowed: there is no host-specific expansion.
func resolveCORSAllowOrigins(envVars map[string]string) []string {
	var origins []string
	add := func(value string) {
		origin := strings.TrimRight(strings.TrimSpace(value), "/")
		if origin != "" && !slices.Contains(origins, origin) {
			origins = append(origins, origin)
		}
	}
	add(envVars[mdaPublicAppURLEnv])
	for _, part := range strings.Split(envVars[mdaCorsOriginsEnv], ",") {
		add(part)
	}
	sort.Strings(origins)
	return origins
}

// isRequestTimeout reports whether an error chain represents an HTTP client
// timeout.
func isRequestTimeout(err error) bool {
	if err == nil {
		return false
	}
	var timeout interface{ Timeout() bool }
	return errors.Is(err, context.DeadlineExceeded) ||
		(errors.As(err, &timeout) && timeout.Timeout()) ||
		strings.Contains(err.Error(), "operation timed out")
}

// deploymentIsManagedDeepAgent reports whether a deployment is a known
// Managed Deep Agent. An absent marker is not a claim of ownership, so it
// reads as false; see DeploymentManagedDeepAgentMarker when the distinction
// matters.
func deploymentIsManagedDeepAgent(deployment any) bool {
	managed, present := DeploymentManagedDeepAgentMarker(deployment)
	return present && managed
}

// planUpgradeURL is the LangSmith plans-and-billing URL for a workspace's
// organization (Settings > Billing > Plans and Pricing).
//
// The dashboard's `/o/{id}` segment is a workspace ID despite its name, and
// LangSmith resolves the organization from it, so any workspace in the
// organization reaches the same billing page.
//
// ok is false unless the ID is a hyphenated UUID. The ID can come from
// LANGSMITH_WORKSPACE_ID or --workspace-id, and a link is only worth printing
// when it is well-formed: a value carrying path or whitespace characters
// would render as a misleading URL.
func planUpgradeURL(dashboardURL, workspaceID string) (string, bool) {
	if !isHyphenatedUUID(workspaceID) {
		return "", false
	}
	return dashboardURL + "/o/" + workspaceID + "/settings/payments", true
}

// isHyphenatedUUID reports the canonical 8-4-4-4-12 hex form, in either case.
func isHyphenatedUUID(value string) bool {
	if len(value) != 36 {
		return false
	}
	for i := 0; i < len(value); i++ {
		ch := value[i]
		switch i {
		case 8, 13, 18, 23:
			if ch != '-' {
				return false
			}
		default:
			if (ch < '0' || ch > '9') && (ch < 'a' || ch > 'f') && (ch < 'A' || ch > 'F') {
				return false
			}
		}
	}
	return true
}

// deploymentTenantID reads the workspace ("tenant") that owns a deployment
// off a host-backend deployment object. It is present on list, create, get,
// and patch responses alike.
func deploymentTenantID(deployment any) (string, bool) {
	fields, _ := deployment.(map[string]any)
	tenantID, _ := fields["tenant_id"].(string)
	tenantID = strings.TrimSpace(tenantID)
	return tenantID, tenantID != ""
}
