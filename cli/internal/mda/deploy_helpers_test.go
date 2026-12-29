package mda

// Port of the tests in crates/mda/src/deploy/helpers.rs. The endpoint,
// deployment lookup, Context Hub and recipe digest tests are next to the code
// they cover (endpoints_test.go, delete_test.go, context_hub_test.go,
// compile_sandbox_recipe_test.go).

import (
	"context"
	"errors"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

const longDeployment = "mda-integ-sandbox-recipe-ts-pr-339-abcdef"

func TestIntermediateSnapshotsMatchOnlyTheirOwnDeployment(t *testing.T) {
	const digest = "0123456789abcdef"
	for _, kind := range intermediateSnapshotKinds {
		if !isDeploymentIntermediateSnapshot("agent--"+kind+"-"+digest, "agent") {
			t.Errorf("%s base not recognized", kind)
		}
		if isDeploymentIntermediateSnapshot("agent--"+kind+"-"+digest+"--setup-"+digest, "agent") {
			t.Errorf("%s: a neighbour's recipe was matched", kind)
		}
		name := intermediateSnapshotPrefix(longDeployment, kind) + digest
		if len(name) > hostSandboxNameLimit || !isDeploymentIntermediateSnapshot(name, longDeployment) {
			t.Errorf("%s: long name %q", kind, name)
		}
		if isDeploymentIntermediateSnapshot(name, "mda-integ-sandbox-recipe-ts-pr-339-abcdeg") {
			t.Errorf("%s: %q matched a neighbour", kind, name)
		}
	}
	for _, name := range []string{"agent--dockerbase-abc", "agent--setup-640ecb01b34ba969"} {
		if isDeploymentIntermediateSnapshot(name, "agent") {
			t.Errorf("%q matched", name)
		}
	}
}

func TestBakeSnapshotListPrefixCoversRecipesAndIntermediates(t *testing.T) {
	for _, deployment := range []string{"agent", longDeployment} {
		prefix := bakeSnapshotListPrefix(deployment)
		if prefix == "" || !strings.HasPrefix(recipeSnapshotPrefix(deployment), prefix) {
			t.Errorf("%s: prefix %q", deployment, prefix)
		}
		for _, kind := range intermediateSnapshotKinds {
			if !strings.HasPrefix(intermediateSnapshotPrefix(deployment, kind), prefix) {
				t.Errorf("%s: %s base outside %q", deployment, kind, prefix)
			}
		}
	}
	if got := bakeSnapshotListPrefix("agent"); got != "agent--" {
		t.Errorf("prefix = %q", got)
	}
}

func TestRecipeSnapshotNames(t *testing.T) {
	if got := recipeSnapshotPrefix("my-agent") + "abcd1234efgh5678"; got != "my-agent--setup-abcd1234efgh5678" {
		t.Errorf("name = %q", got)
	}
	// Same literal as the Rust crate and the integration-test helper's mirror
	// of this rule: the three must agree on how a long name is shortened.
	name := recipeSnapshotPrefix(longDeployment) + "0123456789abcdef"
	if name != "mda-integ-sandbox-recipe-ts-pr-61ebbf7d--setup-0123456789abcdef" {
		t.Errorf("long name = %q", name)
	}
	if !isDeploymentRecipeSnapshot(name, longDeployment) || !isDeploymentBakeSnapshot(name, longDeployment) {
		t.Errorf("%q not recognized", name)
	}
	for _, other := range []string{"my-agent--setup-", "my-agent--setup-abc--setup-def", "my-agent-staging--setup-abc"} {
		if isDeploymentRecipeSnapshot(other, "my-agent") {
			t.Errorf("%q matched", other)
		}
	}
	if got := sandboxRegistryName("my-agent"); got != "my-agent--registry" {
		t.Errorf("registry = %q", got)
	}
}

func TestSandboxNamePrefixes(t *testing.T) {
	prefix := sandboxNamePrefix("my-agent")
	if prefix != "my-agent--" {
		t.Fatalf("prefix = %q", prefix)
	}
	// The doubled separator is what keeps a sibling deployment out.
	if strings.HasPrefix("my-agent-staging--abc123", prefix) {
		t.Error("sibling deployment matched")
	}
	const deployment = "mda-integ-sandbox-recipe-ts-pr-339-4d66e3"
	prefixes := sandboxNamePrefixes(deployment)
	if len(prefixes) != 2 || prefixes[0] != deployment+"--" {
		t.Fatalf("prefixes = %v", prefixes)
	}
	if !isDeploymentSandbox(prefixes[0]+"0123456789ab", deployment) || !isDeploymentSandbox(prefixes[1]+"0123456789ab-0a1b2c3d", deployment) {
		t.Error("long deployment's sandboxes not recognized")
	}
}

func TestIsDeploymentSandbox(t *testing.T) {
	for name, want := range map[string]bool{
		"my-agent--0123456789ab": true,
		// Collision fallback suffix.
		"my-agent--0123456789ab-0a1b2c3d": true,
		// A neighbour whose own name contains the separator would otherwise be
		// swept up by the `my-agent--` prefix.
		"my-agent--foo--0123456789ab":    false,
		"my-agent-staging--0123456789ab": false,
		"other--0123456789ab":            false,
		// Hand-named sandboxes that merely start with the deployment name are
		// not ours to delete.
		"my-agent--scratch":          false,
		"my-agent--0123456789":       false,
		"my-agent--0123456789abc":    false,
		"my-agent--0123456789AB":     false,
		"my-agent--0123456789ab-xyz": false,
		"my-agent":                   false,
	} {
		if got := isDeploymentSandbox(name, "my-agent"); got != want {
			t.Errorf("%q = %v, want %v", name, got, want)
		}
	}
}

func TestDeploymentRuntimeURL(t *testing.T) {
	url, ok := deploymentRuntimeURL(map[string]any{
		"deployment_url": "https://runtime.example.com/",
		"url":            "https://dashboard.example.com",
	})
	if !ok || url != "https://runtime.example.com" {
		t.Errorf("url = %q, %v", url, ok)
	}
	url, ok = deploymentRuntimeURL(map[string]any{"source_config": map[string]any{"custom_url": "https://custom.example.com/"}})
	if !ok || url != "https://custom.example.com" {
		t.Errorf("nested url = %q, %v", url, ok)
	}
	// A deployment that never finished building has no Agent Server.
	if url, ok := deploymentRuntimeURL(map[string]any{"id": "dep-1", "name": "my-agent"}); ok {
		t.Errorf("url = %q", url)
	}
}

func TestInterruptedStatusIsTerminalButNotFailed(t *testing.T) {
	if !isTerminalStatus("INTERRUPTED") || !isInterruptedStatus("INTERRUPTED") || isFailedStatus("INTERRUPTED") {
		t.Error("INTERRUPTED must be terminal and interrupted, not failed")
	}
	if isInterruptedStatus("DEPLOYED") || isInterruptedStatus("BUILD_FAILED") {
		t.Error("only INTERRUPTED is interrupted")
	}
	for _, status := range []string{"CREATE_FAILED", "BUILD_FAILED", "DEPLOY_FAILED"} {
		if !isTerminalStatus(status) || !isFailedStatus(status) {
			t.Errorf("%s must be terminal and failed", status)
		}
	}
	if !isTerminalStatus("DEPLOYED") || !isTerminalStatus("SKIPPED") || isFailedStatus("DEPLOYED") || isTerminalStatus("BUILDING") {
		t.Error("terminal statuses")
	}
}

func secretNames(secrets []Secret) []string {
	names := []string{}
	for _, secret := range secrets {
		names = append(names, secret.Name)
	}
	return names
}

func TestSecretsSkipReservedAndEmpty(t *testing.T) {
	secrets := secretsFromEnv(map[string]string{
		"OPENAI_API_KEY":            "sk-123",
		"LANGSMITH_API_KEY":         "ls-secret",
		"LANGSMITH_GATEWAY_API_KEY": "gateway-secret",
		sandboxAPIKeyEnv:            "hosted-key",
		"EMPTY":                     "",
	})
	want := []Secret{{Name: "LANGSMITH_GATEWAY_API_KEY", Value: "gateway-secret"}, {Name: "OPENAI_API_KEY", Value: "sk-123"}}
	if !reflect.DeepEqual(secrets, want) {
		t.Errorf("secrets = %v", secretNames(secrets))
	}
}

func TestDeployOwnedNamesAreNotForwardedFromEnv(t *testing.T) {
	for name, value := range map[string]string{
		ffResumeDrainedRunsEnv: "false",
		// Host rejects LANGSMITH_ENDPOINT as a user secret (HTTP 400 reserved).
		EndpointEnv:                 "https://eu.api.smith.langchain.com",
		mdaSandboxAPIEndpointEnv:    "https://untrusted.example/v2/sandboxes",
		mdaSandboxRecipeSnapshotEnv: "my-agent--setup-abc",
		mdaDeploymentNameEnv:        "some-other-agent",
	} {
		if secrets := secretsFromEnv(map[string]string{name: value}); len(secrets) != 0 {
			t.Errorf("%s was forwarded", name)
		}
	}
}

func TestDroppedReservedEnvVarsSkipsCLIInputsAndEmptyValues(t *testing.T) {
	got := droppedReservedEnvVars(map[string]string{
		EndpointEnv:           "https://dev.example",
		"LANGSMITH_PROJECT":   "mine",
		"LANGCHAIN_ENDPOINT":  "",
		"LANGSMITH_API_KEY":   "key",
		"MDA_SLACK_BOT_TOKEN": "xoxb",
		"OPENAI_API_KEY":      "sk",
	})
	if want := []string{EndpointEnv, "LANGSMITH_PROJECT"}; !reflect.DeepEqual(got, want) {
		t.Errorf("dropped = %v", got)
	}
}

func TestGeneratedHandoffSecretIsInjectedUnderDeployOwnedName(t *testing.T) {
	secrets := setMdaHandoffSecret(nil, "generated-secret")
	if want := []Secret{{Name: mdaHandoffSecretEnv, Value: "generated-secret"}}; !reflect.DeepEqual(secrets, want) {
		t.Errorf("secrets = %v", secrets)
	}
	secrets = setMdaHandoffSecret(secrets, "rotated")
	if want := []Secret{{Name: "MDA_HANDOFF_SECRET", Value: "rotated"}}; !reflect.DeepEqual(secrets, want) {
		t.Errorf("replaced = %v", secrets)
	}
}

func TestSetWorkspaceIDSecret(t *testing.T) {
	// Injected when missing.
	secrets := setWorkspaceIDSecret([]Secret{{Name: "OPENAI_API_KEY", Value: "sk"}}, "ws-1")
	if want := []Secret{{Name: "OPENAI_API_KEY", Value: "sk"}, {Name: WorkspaceIDEnv, Value: "ws-1"}}; !reflect.DeepEqual(secrets, want) {
		t.Errorf("injected = %v", secrets)
	}
	// Replaces an existing value.
	secrets = setWorkspaceIDSecret([]Secret{{Name: WorkspaceIDEnv, Value: "ws-old"}}, "ws-new")
	if want := []Secret{{Name: WorkspaceIDEnv, Value: "ws-new"}}; !reflect.DeepEqual(secrets, want) {
		t.Errorf("replaced = %v", secrets)
	}
	// An empty ID changes nothing.
	secrets = setWorkspaceIDSecret([]Secret{{Name: WorkspaceIDEnv, Value: "ws-old"}}, "")
	if want := []Secret{{Name: WorkspaceIDEnv, Value: "ws-old"}}; !reflect.DeepEqual(secrets, want) {
		t.Errorf("empty = %v", secrets)
	}
}

func TestDeployOwnedSecretsInjectAndOverwrite(t *testing.T) {
	cases := []struct {
		name, env, want string
		ensure          func([]Secret) []Secret
	}{
		{"sandbox API endpoint", mdaSandboxAPIEndpointEnv, "https://self-hosted.example/v2/sandboxes", func(s []Secret) []Secret {
			return ensureSandboxAPIEndpointSecret(s, "https://self-hosted.example/")
		}},
		{"assistant ID", mdaAssistantIDEnv, "gmail-typescript-example", func(s []Secret) []Secret {
			return ensureAssistantIDSecret(s, "gmail-typescript-example")
		}},
		{"resume drained runs", ffResumeDrainedRunsEnv, "true", ensureResumeDrainedRunsSecret},
		{"LangSmith URL", mdaLangsmithURLEnv, "https://eu.smith.langchain.com", func(s []Secret) []Secret {
			return ensureLangsmithURLSecret(s, "https://eu.smith.langchain.com")
		}},
		// A stale or copied env file value would otherwise name this
		// deployment's sandboxes after a different deployment.
		{"deployment name", mdaDeploymentNameEnv, "my-agent", func(s []Secret) []Secret {
			return ensureDeploymentNameSecret(s, "my-agent")
		}},
		{"recipe snapshot", mdaSandboxRecipeSnapshotEnv, "my-agent--setup-abc", func(s []Secret) []Secret {
			return ensureRecipeSnapshotSecret(s, "my-agent--setup-abc")
		}},
	}
	for _, tc := range cases {
		want := []Secret{{Name: tc.env, Value: tc.want}}
		if got := tc.ensure(nil); !reflect.DeepEqual(got, want) {
			t.Errorf("%s injected = %v", tc.name, got)
		}
		if got := tc.ensure([]Secret{{Name: tc.env, Value: "stale"}}); !reflect.DeepEqual(got, want) {
			t.Errorf("%s overwrote = %v", tc.name, got)
		}
	}
	for name, got := range map[string][]Secret{
		"deployment name":      ensureDeploymentNameSecret(nil, ""),
		"recipe snapshot":      ensureRecipeSnapshotSecret(nil, ""),
		"assistant ID":         ensureAssistantIDSecret(nil, ""),
		"LangSmith URL":        ensureLangsmithURLSecret(nil, ""),
		"sandbox API endpoint": ensureSandboxAPIEndpointSecret(nil, " / "),
	} {
		if len(got) != 0 {
			t.Errorf("%s: an empty value was injected: %v", name, got)
		}
	}
	if got := clearRecipeSnapshotSecret([]Secret{{Name: mdaSandboxRecipeSnapshotEnv, Value: "my-agent--setup-abc"}}); len(got) != 0 {
		t.Errorf("cleared = %v", got)
	}
}

func TestIntermediateSnapshotName(t *testing.T) {
	const digest = "640ecb01b34ba969"
	for _, kind := range intermediateSnapshotKinds {
		name := intermediateSnapshotName("agent", kind, digest)
		if name != "agent--"+kind+"-"+digest {
			t.Errorf("name = %q", name)
		}
		if !isDeploymentIntermediateSnapshot(name, "agent") || !isDeploymentBakeSnapshot(name, "agent") {
			t.Errorf("%q not recognized", name)
		}
		// Neighbours that share a prefix with `agent`.
		if isDeploymentIntermediateSnapshot(name, "agent--x") ||
			isDeploymentIntermediateSnapshot(intermediateSnapshotName("agent--x", kind, digest), "agent") ||
			isDeploymentIntermediateSnapshot(intermediateSnapshotName("agent-x", kind, digest), "agent") {
			t.Errorf("%s: a neighbour matched", kind)
		}
		long := intermediateSnapshotName(longDeployment, kind, "0123456789abcdef")
		if len(long) > hostSandboxNameLimit || !isDeploymentIntermediateSnapshot(long, longDeployment) {
			t.Errorf("long name %q", long)
		}
		if !strings.HasPrefix(long, bakeSnapshotListPrefix(longDeployment)) {
			t.Errorf("%q outside the list prefix", long)
		}
	}
}

func TestRecipeSnapshotName(t *testing.T) {
	if got := recipeSnapshotName("my-agent", "abcd1234efgh5678"); got != "my-agent--setup-abcd1234efgh5678" {
		t.Errorf("name = %q", got)
	}
	name := recipeSnapshotName(longDeployment, "0123456789abcdef")
	if len(name) > hostSandboxNameLimit || name != "mda-integ-sandbox-recipe-ts-pr-61ebbf7d--setup-0123456789abcdef" {
		t.Errorf("long name = %q (%d)", name, len(name))
	}
	if !strings.HasPrefix(name, bakeSnapshotListPrefix(longDeployment)) {
		t.Errorf("%q outside the list prefix", name)
	}
	for name, want := range map[string]bool{
		"my-agent--setup-abcd1234efgh5678":         true,
		"my-agent--setup-":                         false,
		"my-agent-staging--setup-abcd1234efgh5678": false,
		"my-agent--0123456789ab":                   false,
		"other--setup-abcd1234efgh5678":            false,
	} {
		if got := isDeploymentRecipeSnapshot(name, "my-agent"); got != want {
			t.Errorf("isDeploymentRecipeSnapshot(%q) = %v", name, got)
		}
	}
}

func TestRecipeSnapshotReference(t *testing.T) {
	const name = "my-agent--setup-abc"
	cases := []struct {
		tags []string
		want string
	}{
		// A Docker-built recipe inherits the image tag, so the bare name would
		// resolve as `…:latest` and 404 at thread create.
		{[]string{"0.1.1"}, name + ":0.1.1"},
		{[]string{"latest"}, name},
		{[]string{"0.1.1", "latest"}, name},
		{nil, name},
		{[]string{"  "}, name},
	}
	for _, tc := range cases {
		if got := recipeSnapshotReference(name, tc.tags); got != tc.want {
			t.Errorf("tags %q: reference = %q", tc.tags, got)
		}
	}
}

func TestSandboxPrefixPreservesLongDeploymentWhenPrimaryNameFits(t *testing.T) {
	const deployment = "mda-integ-sandbox-recipe-ts-pr-339-4d66e3"
	if got := sandboxNamePrefix(deployment); got != deployment+"--" {
		t.Errorf("prefix = %q", got)
	}
}

func TestResolveCORSAllowOriginsMergesExactOrigins(t *testing.T) {
	got := resolveCORSAllowOrigins(map[string]string{
		mdaPublicAppURLEnv: "https://app.example.com/",
		mdaCorsOriginsEnv:  "http://localhost:4900, https://preview.example.com/",
	})
	want := []string{"http://localhost:4900", "https://app.example.com", "https://preview.example.com"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("origins = %v", got)
	}
}

func TestEnsureCORSAllowOrigins(t *testing.T) {
	env := map[string]string{mdaPublicAppURLEnv: "https://app.example.com"}
	secrets := ensureCORSAllowOrigins(nil, env)
	if want := []Secret{{Name: corsAllowOriginsEnv, Value: "https://app.example.com"}}; !reflect.DeepEqual(secrets, want) {
		t.Errorf("injected = %v", secrets)
	}
	// An explicit allowlist is kept.
	secrets = ensureCORSAllowOrigins([]Secret{{Name: corsAllowOriginsEnv, Value: "https://explicit.example.com"}}, env)
	if want := []Secret{{Name: "CORS_ALLOW_ORIGINS", Value: "https://explicit.example.com"}}; !reflect.DeepEqual(secrets, want) {
		t.Errorf("explicit = %v", secrets)
	}
	if secrets := ensureCORSAllowOrigins(nil, map[string]string{}); len(secrets) != 0 {
		t.Errorf("no origins = %v", secrets)
	}
}

func TestResolveHTTPSPublicAPIURL(t *testing.T) {
	cases := []struct {
		env  map[string]string
		want publicAPIURL
	}{
		{map[string]string{mdaPublicAPIURLEnv: "https://abc.trycloudflare.com/"}, publicAPIURL{publicAPIURLHTTPS, "https://abc.trycloudflare.com"}},
		{map[string]string{}, publicAPIURL{Kind: publicAPIURLMissing}},
		{map[string]string{mdaPublicAPIURLEnv: " / "}, publicAPIURL{Kind: publicAPIURLMissing}},
		{map[string]string{mdaPublicAPIURLEnv: "http://localhost:2024"}, publicAPIURL{publicAPIURLNotHTTPS, "http://localhost:2024"}},
	}
	for _, tc := range cases {
		if got := resolveHTTPSPublicAPIURL(tc.env); got != tc.want {
			t.Errorf("%v: %+v", tc.env, got)
		}
	}
}

func TestEnsurePublicAPIURL(t *testing.T) {
	secrets := ensurePublicAPIURL(nil, "https://slack-abc.us.langgraph.app/")
	if want := []Secret{{Name: mdaPublicAPIURLEnv, Value: "https://slack-abc.us.langgraph.app"}}; !reflect.DeepEqual(secrets, want) {
		t.Errorf("injected = %v", secrets)
	}
	// Loopback and an existing value are left alone.
	if secrets := ensurePublicAPIURL(nil, "http://localhost:5557"); len(secrets) != 0 {
		t.Errorf("loopback = %v", secrets)
	}
	secrets = ensurePublicAPIURL([]Secret{{Name: mdaPublicAPIURLEnv, Value: "https://already.set"}}, "https://other.example.com")
	if want := []Secret{{Name: "MDA_PUBLIC_API_URL", Value: "https://already.set"}}; !reflect.DeepEqual(secrets, want) {
		t.Errorf("existing = %v", secrets)
	}
}

func TestIsRequestTimeout(t *testing.T) {
	for _, err := range []error{
		errors.New("POST /v2/deployments request failed: operation timed out"),
		fmt.Errorf("POST /v2/deployments request failed: %w", context.DeadlineExceeded),
		fmt.Errorf("GET /v2/deployments request failed: %w", os.ErrDeadlineExceeded),
	} {
		if !isRequestTimeout(err) {
			t.Errorf("%v is a timeout", err)
		}
	}
	if isRequestTimeout(errors.New("deployment not found")) || isRequestTimeout(nil) {
		t.Error("not a timeout")
	}
}

func TestDeploymentIsManagedDeepAgent(t *testing.T) {
	cases := []struct {
		deployment map[string]any
		want       bool
	}{
		{map[string]any{"is_managed_deep_agent": true}, true},
		{map[string]any{}, false},
		{map[string]any{"is_managed_deep_agent": false}, false},
		// The request-side spelling.
		{map[string]any{"managed_deep_agent": true}, true},
		{map[string]any{"is_managed_deep_agent": "true"}, false},
	}
	for _, tc := range cases {
		if got := deploymentIsManagedDeepAgent(tc.deployment); got != tc.want {
			t.Errorf("%v = %v", tc.deployment, got)
		}
	}
}

func TestDeploymentTenantIDRequiresANonblankTenant(t *testing.T) {
	if id, ok := deploymentTenantID(map[string]any{"tenant_id": "t-1"}); !ok || id != "t-1" {
		t.Errorf("tenant = %q, %v", id, ok)
	}
	for _, deployment := range []map[string]any{{}, {"tenant_id": "  "}} {
		if id, ok := deploymentTenantID(deployment); ok {
			t.Errorf("%v: tenant = %q", deployment, id)
		}
	}
}

func TestPlanUpgradeURL(t *testing.T) {
	url, ok := planUpgradeURL("https://smith.langchain.com", "7109fb64-c8b8-48d5-a107-4ab03748e980")
	if !ok || url != "https://smith.langchain.com/o/7109fb64-c8b8-48d5-a107-4ab03748e980/settings/payments" {
		t.Errorf("url = %q, %v", url, ok)
	}
	// A configured LANGSMITH_WORKSPACE_ID reaches this unvalidated, and a link
	// is only worth printing when the ID cannot reshape the path.
	for _, workspaceID := range []string{
		"",
		"not-a-uuid",
		"../../settings",
		"7109fb64-c8b8-48d5-a107-4ab03748e980/x",
		"7109fb64c8b848d5a1074ab03748e980",
		"7109fb64-c8b8-48d5-a107-4ab03748e98g",
	} {
		if url, ok := planUpgradeURL("https://smith.langchain.com", workspaceID); ok {
			t.Errorf("%q: link %q", workspaceID, url)
		}
	}
}

func TestValidatedAgentServerURL(t *testing.T) {
	parsed, err := validatedAgentServerURL("https://agent.example.com/base")
	if err != nil || parsed.Host != "agent.example.com" || parsed.Path != "/base" {
		t.Errorf("url = %v, %v", parsed, err)
	}
	const shape = "Agent Server URL must be absolute HTTPS without credentials, query, or fragment"
	for _, raw := range []string{
		"http://agent.example.com",
		"https://user@agent.example.com",
		"https://user:pass@agent.example.com",
		"https://agent.example.com/?x=1",
		"https://agent.example.com/?",
		"https://agent.example.com/#top",
		"https://agent.example.com/#",
		"https:agent.example.com",
		"https://",
	} {
		if _, err := validatedAgentServerURL(raw); err == nil || err.Error() != shape {
			t.Errorf("%q: %v", raw, err)
		}
	}
	for _, raw := range []string{"agent.example.com", "/path", "https://bad host/"} {
		if _, err := validatedAgentServerURL(raw); err == nil || !strings.HasPrefix(err.Error(), "Agent Server URL is invalid: ") {
			t.Errorf("%q: %v", raw, err)
		}
	}
}
