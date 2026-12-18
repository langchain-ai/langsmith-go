package projectauth

// No Rust counterpart: how a local dev server started by the langsmith CLI
// signs in as an OAuth profile.

import (
	"path/filepath"
	"strings"
)

// ProfileEnv and ConfigFileEnv select the langsmith profile, and the config
// file it is read from, for every LangSmith SDK and for the CLI itself.
const (
	ProfileEnv    = "LANGSMITH_PROFILE"
	ConfigFileEnv = "LANGSMITH_CONFIG_FILE"
)

// ProfileHandoff is what a local dev server is given to sign in as an OAuth
// profile: the profile's name and where it lives, never its tokens. The
// LangSmith SDK inside the server reads the profile and refreshes the token
// itself.
type ProfileHandoff struct {
	// Profile is LANGSMITH_PROFILE: the profile the CLI resolved.
	Profile string
	// ConfigFile is LANGSMITH_CONFIG_FILE as an absolute path, "" when the CLI
	// reads the default config file. The server may run in another directory,
	// where a relative path would name another file.
	ConfigFile string
	// Endpoint is LANGSMITH_ENDPOINT to set; "" leaves it to the shell, the
	// env file or the server's default.
	Endpoint string
	// WorkspaceID is LANGSMITH_WORKSPACE_ID to set; "" leaves it to the shell
	// or the env file.
	WorkspaceID string
}

// ResolveProfileHandoff is the OAuth profile to hand a dev server, when that
// profile is the only credential the CLI resolved. skipped names the
// installation the server would talk to when the profile is withheld because
// it belongs to another one: an OAuth session is only good for, and only sent
// to, the installation that issued it, whoever named the other (the env file,
// the shell or --api-url).
//
// The endpoint and workspace follow ResolveHandoff: a value the shell or the
// env file already supplies is left where the server finds it, and the
// default endpoint is not exported for a profile without an api_url.
func ResolveProfileHandoff(env Env, auth CLIAuth) (handoff ProfileHandoff, skipped string, ok bool) {
	name := strings.TrimSpace(auth.Profile.ProfileName)
	if name == "" || strings.TrimSpace(auth.Profile.APIKey) != "" || strings.TrimSpace(auth.APIKeyFlag) != "" {
		return ProfileHandoff{}, "", false
	}
	if _, hasKey := env.Lookup(APIKeyEnv); hasKey {
		return ProfileHandoff{}, "", false
	}
	endpoint, source := ResolvePlatformEndpoint(env, auth)
	chosen, own := EndpointsFor(endpoint, ""), EndpointsFor(auth.ProfileAPIURL, "")
	if !SameBaseURL(chosen.HostURL, own.HostURL) || !SameBaseURL(chosen.PlatformAPIURL, own.PlatformAPIURL) {
		return ProfileHandoff{}, chosen.PlatformAPIURL, false
	}
	handoff = ProfileHandoff{Profile: name, WorkspaceID: HandoffWorkspaceID(env, auth, "", true, "")}
	if source != EndpointEnvFile && source != EndpointDefault {
		handoff.Endpoint = NormalizePlatformAPIURL(endpoint)
	}
	if path := env.Getenv(ConfigFileEnv); path != "" {
		if abs, err := filepath.Abs(path); err == nil {
			path = abs
		}
		handoff.ConfigFile = path
	}
	return handoff, "", true
}
