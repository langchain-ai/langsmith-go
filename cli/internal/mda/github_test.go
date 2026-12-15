package mda

import (
	"fmt"
	"strings"
	"testing"
)

const testGitHubPEM = "-----BEGIN RSA " + "PRIVATE KEY-----\nMIIabc\n-----END RSA PRIVATE KEY-----\n"

func TestPrivateKeyRequiresPEM(t *testing.T) {
	key, err := parseGitHubPrivateKeyPem(testGitHubPEM)
	if err != nil || key.expose() != testGitHubPEM {
		t.Fatalf("key = %q, err = %v", key.expose(), err)
	}
	if _, err := parseGitHubPrivateKeyPem("-----BEGIN " + "PRIVATE KEY-----\nx\n-----END PRIVATE KEY-----"); err != nil {
		t.Fatal(err)
	}
	if _, err := parseGitHubPrivateKeyPem("not a key"); err == nil {
		t.Fatal("accepted text that is not a key")
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q"} {
		if got := fmt.Sprintf(verb, key); got != "PrivateKeyPem([redacted])" {
			t.Errorf("%s printed %q", verb, got)
		}
		if got := fmt.Sprintf(verb, struct{ key githubPrivateKeyPem }{key}); strings.Contains(got, "MIIabc") {
			t.Errorf("%s printed the key inside a struct: %q", verb, got)
		}
	}
}

func TestLoginValidation(t *testing.T) {
	for _, valid := range []string{"acme", "a", "acme-inc", "A1"} {
		if err := validateGitHubLogin(valid); err != nil {
			t.Errorf("%s: %v", valid, err)
		}
	}
	for _, invalid := range []string{"", "-acme", "acme-", "ac--me", "acme/inc", strings.Repeat("a", 40)} {
		if err := validateGitHubLogin(invalid); err == nil {
			t.Errorf("%q was accepted", invalid)
		}
	}
}
