package projectauth

// Port of the credential sources in crates/mda/src/deploy/api_key_check.rs:
// where a command's credentials came from, for the messages that name them.

import "fmt"

// newKeyPage is where to make a new key. Named rather than linked: the
// dashboard origin comes from an authenticated lookup, which a refused key
// cannot make.
const newKeyPage = "Settings → API Keys in LangSmith"

// SourceKind is the kind of place a command's credentials came from.
type SourceKind int

const (
	// SourceEnvFile is LANGSMITH_API_KEY in the project's env file.
	SourceEnvFile SourceKind = iota
	// SourceProcessEnv is LANGSMITH_API_KEY in the process environment.
	SourceProcessEnv
	// SourceFlag is --api-key.
	SourceFlag
	// SourceProfile is a langsmith profile: its API key or OAuth session.
	SourceProfile
)

// CredentialSource is where the credentials a command uses came from.
type CredentialSource struct {
	Kind SourceKind
	// EnvPath is the env file, for SourceEnvFile.
	EnvPath string
	// Profile is the profile name, for SourceProfile.
	Profile string
}

// Describe names the credentials in a sentence.
func (s CredentialSource) Describe() string {
	switch s.Kind {
	case SourceEnvFile:
		return fmt.Sprintf("%s in %s", APIKeyEnv, s.EnvPath)
	case SourceProcessEnv:
		return APIKeyEnv + " from the environment"
	case SourceFlag:
		return "the key passed with --api-key"
	default:
		return fmt.Sprintf("the credentials of langsmith profile %q", s.Profile)
	}
}

// Remedy says how to replace credentials LangSmith refused.
func (s CredentialSource) Remedy() string {
	switch s.Kind {
	case SourceEnvFile:
		return fmt.Sprintf("Replace it with a new key from %s, or delete that line and sign in with `langsmith auth login`.", newKeyPage)
	case SourceProcessEnv:
		return fmt.Sprintf("Export a new key from %s, or unset %s and sign in with `langsmith auth login`.", newKeyPage, APIKeyEnv)
	case SourceFlag:
		return fmt.Sprintf("Pass a new key from %s, or drop --api-key and sign in with `langsmith auth login`.", newKeyPage)
	default:
		return fmt.Sprintf("Sign in again with `langsmith auth login --profile %s`, or pick another profile with --profile.", s.Profile)
	}
}
