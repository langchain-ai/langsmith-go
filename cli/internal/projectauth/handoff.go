package projectauth

// No Rust counterpart: what the langsmith CLI puts in the environment of the
// packaged Rust mda for the commands that still run there. It resolves the
// endpoint, workspace and credentials in the order ResolveContext uses for
// native commands, so a command gives the same answer on either side.

import (
	"fmt"
	"strings"
)

// Handoff is the LangSmith environment to give the packaged mda.
//
// mda reads the process environment before the project env file, so a
// variable is set only when langsmith's own flags, the shell or the profile
// chose its value. Anything the env file decides is left for mda to read
// there, as it does when run directly.
type Handoff struct {
	// Untouched reports that langsmith has no API key to offer (no key, or an
	// OAuth profile, whose token mda cannot use), so mda keeps the environment
	// it was started with.
	Untouched bool
	// APIKey is LANGSMITH_API_KEY to set; "" leaves the shell's or the env
	// file's key in place.
	APIKey string
	// Endpoint is LANGSMITH_ENDPOINT to set; "" leaves it to the env file or
	// mda's default.
	Endpoint string
	// WorkspaceID is LANGSMITH_WORKSPACE_ID to set; "" leaves it to the shell
	// or the env file.
	WorkspaceID string
	// Warning is a line for stderr, "" for none.
	Warning string
}

// ResolveHandoff resolves what the packaged mda is given for the project whose
// env file is env.File (at envPath). workspaceFlag is the command's own
// --workspace-id, "" when it has none.
//
// A profile's stored API key is handed over only together with the
// installation it belongs to, and never when the env file names a different
// one (checkProfileCredentialsTarget): the endpoint is then always set, to the
// default when the profile names none, so no env file can redirect the key.
// An env file's LANGSMITH_SANDBOX_ENDPOINT is held to the same rule unless a
// LANGSMITH_SANDBOX_API_KEY comes with it (checkProfileCredentialsSandboxTarget).
func ResolveHandoff(env Env, envPath string, auth CLIAuth, hostOverride, workspaceFlag string) (Handoff, error) {
	if err := checkWorkspaceSelection(env, auth, workspaceFlag); err != nil {
		return Handoff{}, err
	}
	var out Handoff
	endpoint, source := ResolvePlatformEndpoint(env, auth)

	_, keyOrigin, shellOrFileKey := env.LookupWithOrigin(APIKeyEnv)
	profileCredentials := false
	switch {
	case strings.TrimSpace(auth.APIKeyFlag) != "":
		out.APIKey = strings.TrimSpace(auth.APIKeyFlag)
		warnOwnKeyToFileEndpoint(env, envPath, auth, hostOverride, SourceFlag)
	case shellOrFileKey:
		// mda finds this key where langsmith did.
		if keyOrigin == EnvOriginShell {
			warnOwnKeyToFileEndpoint(env, envPath, auth, hostOverride, SourceProcessEnv)
		}
	case strings.TrimSpace(auth.Profile.APIKey) != "":
		credentials := Credentials{Source: CredentialSource{Kind: SourceProfile, Profile: auth.ProfileName}}
		if err := checkProfileCredentialsTarget(env, envPath, auth, hostOverride, credentials); err != nil {
			return Handoff{}, err
		}
		if err := checkProfileCredentialsSandboxTarget(env, envPath, auth, hostOverride); err != nil {
			return Handoff{}, err
		}
		out.APIKey = strings.TrimSpace(auth.Profile.APIKey)
		profileCredentials = true
		if source == EndpointEnvFile || source == EndpointDefault {
			// The env file agrees with the profile's installation, or nothing
			// chose one. Pin the profile's own either way.
			endpoint, _ = profileInstallation(env, auth, hostOverride)
			if endpoint == "" {
				endpoint = DefaultAPIURL
			}
			source = EndpointProfile
		}
	default:
		out.Untouched = true
		if auth.ProfileErr != nil {
			if auth.ProfilePinned {
				return Handoff{}, auth.ProfileErr
			}
			out.Warning = fmt.Sprintf("warning: %v; mda runs without credentials from langsmith", auth.ProfileErr)
		}
		return out, nil
	}

	if source != EndpointEnvFile && source != EndpointDefault {
		out.Endpoint = NormalizePlatformAPIURL(endpoint)
	}

	out.WorkspaceID = HandoffWorkspaceID(env, auth, hostOverride, profileCredentials, workspaceFlag)
	return out, nil
}

// HandoffWorkspaceID is LANGSMITH_WORKSPACE_ID to set, in ResolveContext's
// order. A value from the shell's LANGSMITH_WORKSPACE_ID or from the env file
// is already where mda and the dev server look, so it gives "" for those.
// The profile's workspace follows ProfileWorkspaceID: it is not paired with a
// key and an installation that are not the profile's.
func HandoffWorkspaceID(env Env, auth CLIAuth, hostOverride string, profileCredentials bool, workspaceFlag string) string {
	override := strings.TrimSpace(workspaceFlag)
	if override == "" {
		override = strings.TrimSpace(auth.WorkspaceFlag)
	}
	if override != "" {
		return override
	}
	if _, inShellOrFile := env.Lookup(WorkspaceIDEnv); inShellOrFile {
		return ""
	}
	// mda rejects LANGSMITH_TENANT_ID; langsmith reads it as the workspace.
	if workspaceID := strings.TrimSpace(env.Getenv(TenantIDEnv)); workspaceID != "" {
		return workspaceID
	}
	return ProfileWorkspaceID(env, auth, hostOverride, profileCredentials)
}

// Apply returns environ with this handoff's variables set. Unless the handoff
// is Untouched, LANGSMITH_TENANT_ID is dropped: mda refuses to run with it,
// and its value is carried by LANGSMITH_WORKSPACE_ID.
func (h Handoff) Apply(environ []string) []string {
	if h.Untouched {
		return environ
	}
	set := [][2]string{{APIKeyEnv, h.APIKey}, {EndpointEnv, h.Endpoint}, {WorkspaceIDEnv, h.WorkspaceID}}
	replaced := func(name string) bool {
		if strings.EqualFold(name, TenantIDEnv) {
			return true
		}
		for _, kv := range set {
			if kv[1] != "" && strings.EqualFold(name, kv[0]) {
				return true
			}
		}
		return false
	}
	out := make([]string, 0, len(environ)+len(set))
	for _, kv := range environ {
		if name, _, _ := strings.Cut(kv, "="); !replaced(name) {
			out = append(out, kv)
		}
	}
	for _, kv := range set {
		if kv[1] != "" {
			out = append(out, kv[0]+"="+kv[1])
		}
	}
	return out
}
