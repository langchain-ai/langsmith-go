package mda

// Port of crates/mda/src/deploy/api_key_check.rs: the preflight check that
// LangSmith accepts the resolved credentials.
//
// LangSmith answers a bad key with a bare 403 on most endpoints, which is
// indistinguishable from a real entitlement or role refusal. Asking the
// identity endpoint first lets those 403s mean what they say.
//
// The sources differ from the Rust CLI's: there is no cached browser sign-in
// here, and credentials can also come from --api-key or a langsmith profile.
// The remedies point at `langsmith auth login` instead of mda's own sign-in.

import (
	"context"
	"errors"
	"fmt"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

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

func (s CredentialSource) describe() string {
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

func (s CredentialSource) remedy() string {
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

// KeyCheck is what the identity endpoint said about the credentials.
type KeyCheck int

const (
	// KeyAccepted means the credentials authenticate, so a later 403 really is
	// about permissions.
	KeyAccepted KeyCheck = iota
	// KeyRejected means LangSmith refused the credentials outright.
	KeyRejected
	// KeyUnverified means the check could not run or did not answer, so the
	// credentials could still be the cause of a later failure.
	KeyUnverified
)

// VerifyAPIKey fails with an authentication error when LangSmith refuses c's
// credentials, naming where they came from and how to replace them. It
// returns the check's outcome otherwise.
func VerifyAPIKey(ctx context.Context, c *Client, source CredentialSource, workspaceID string) (KeyCheck, error) {
	check, status := c.CheckAPIKey(ctx)
	if check != KeyRejected {
		return check, nil
	}
	message := rejectedKeyMessage(source, status, c.PlatformBase(), workspaceID)
	return check, exitcode.WithCode(errors.New(message), exitcode.Auth)
}

func rejectedKeyMessage(source CredentialSource, status int, platformURL, workspaceID string) string {
	message := fmt.Sprintf("LangSmith rejected %s (HTTP %d from %s).\n"+
		"The key is invalid, expired, or was created for another LangSmith region or "+
		"installation. If it belongs to another region, set LANGSMITH_ENDPOINT to that "+
		"region's API, for example https://eu.api.smith.langchain.com.",
		source.describe(), status, platformURL)
	if workspaceID != "" {
		message += fmt.Sprintf("\nIt may also be a key that cannot access workspace %s "+
			"(LANGSMITH_WORKSPACE_ID or --workspace-id).", workspaceID)
	}
	return message + "\n" + source.remedy()
}
