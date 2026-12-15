package mda

// Port of crates/mda/src/github.rs: GitHub values the CLI handles while
// setting up a GitHub channel.
//
// The CLI makes no GitHub API calls: Agent Auth creates the App, keeps its
// private key, and records the installation. What remains here is input
// validation for values the developer types or points at.

import (
	"errors"
	"fmt"
	"strings"
)

// githubPrivateKeyPem is a GitHub App private key in PEM form. Formatting it
// never prints the key; expose returns it. The key is held by pointer because
// fmt reads the unexported fields of an enclosing struct directly, without
// calling Format: a pointer prints as an address there, a string as itself.
type githubPrivateKeyPem struct{ pem *string }

// parseGitHubPrivateKeyPem accepts PEM text that looks like a private key.
func parseGitHubPrivateKeyPem(value string) (githubPrivateKeyPem, error) {
	trimmed := strings.TrimSpace(value)
	if !strings.HasPrefix(trimmed, "-----BEGIN") || !strings.Contains(trimmed, "PRIVATE KEY-----") {
		return githubPrivateKeyPem{}, errors.New("The file is not a PEM private key. Download a private key from the GitHub App's settings page.")
	}
	pem := trimmed + "\n"
	return githubPrivateKeyPem{pem: &pem}, nil
}

// expose is the key itself, for the request that stores it in Agent Auth.
func (k githubPrivateKeyPem) expose() string {
	if k.pem == nil {
		return ""
	}
	return *k.pem
}

// Format prints nothing of the key, whatever the verb.
func (githubPrivateKeyPem) Format(state fmt.State, _ rune) {
	fmt.Fprint(state, "PrivateKeyPem([redacted])")
}

// validateGitHubLogin checks a GitHub login: 1–39 ASCII alphanumerics or
// single hyphens, not at either end.
func validateGitHubLogin(login string) error {
	valid := login != "" &&
		len(login) <= 39 &&
		!strings.HasPrefix(login, "-") &&
		!strings.HasSuffix(login, "-") &&
		!strings.Contains(login, "--") &&
		!strings.ContainsFunc(login, func(c rune) bool {
			return !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-')
		})
	if !valid {
		return fmt.Errorf("'%s' is not a valid GitHub account name.", login)
	}
	return nil
}
