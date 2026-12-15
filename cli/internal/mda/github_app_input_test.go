package mda

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testGitHubPrivateKey is a placeholder key: it parses and signs nothing.
const testGitHubPrivateKey = "-----BEGIN RSA " + "PRIVATE KEY-----\nMIIB\n-----END RSA PRIVATE KEY-----"

func TestTheOwnerSettingNamesAnOrganizationOrThePersonalAccount(t *testing.T) {
	if owner, err := parseGitHubAppOwner(" acme "); err != nil || owner != githubAppOwnerOrganization("acme") || owner.isPersonal() {
		t.Errorf("owner = %+v, err = %v", owner, err)
	}
	if owner, err := parseGitHubAppOwner("@me"); err != nil || owner != githubAppOwnerPersonal || !owner.isPersonal() {
		t.Errorf("owner = %+v, err = %v", owner, err)
	}
	for _, invalid := range []string{"", "-acme", "acme/web", "@you"} {
		if _, err := parseGitHubAppOwner(invalid); err == nil {
			t.Errorf("%q was accepted", invalid)
		}
	}
	_, err := parseGitHubAppOwner("acme/web")
	if want := "MDA_GITHUB_APP_OWNER must be a GitHub organization name or @me.: 'acme/web' is not a valid GitHub account name."; err.Error() != want {
		t.Errorf("err = %v", err)
	}
}

func TestGitHubIDParsing(t *testing.T) {
	if id, err := parseGitHubID(" 123 ", githubAppIDHint); err != nil || id != 123 {
		t.Errorf("id = %d, err = %v", id, err)
	}
	for _, invalid := range []string{"", "0", "-1", "12a", "+5", "99999999999999999999999"} {
		if _, err := parseGitHubID(invalid, githubAppIDHint); err == nil || err.Error() != githubAppIDHint {
			t.Errorf("%q: err = %v", invalid, err)
		}
	}
}

func TestPrivateKeyFileReading(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "app.pem")
	if err := os.WriteFile(key, []byte(testGitHubPEM), 0o600); err != nil {
		t.Fatal(err)
	}
	if read, err := readGitHubPrivateKey(key); err != nil || read.expose() != testGitHubPEM {
		t.Errorf("key = %q, err = %v", read.expose(), err)
	}

	notKey := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notKey, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{notKey, filepath.Join(dir, "missing.pem"), dir} {
		if _, err := readGitHubPrivateKey(path); err == nil {
			t.Errorf("%s was read as a key", path)
		}
	}
}

func TestGitHubOwnerFromRemoteURLs(t *testing.T) {
	for remote, want := range map[string]string{
		"git@github.com:acme/agent.git":           "acme",
		"https://github.com/acme/agent":           "acme",
		"ssh://git@github.com/acme-inc/agent.git": "acme-inc",
		"https://gitlab.com/acme/agent":           "",
		"git@github.com:-bad/agent.git":           "",
	} {
		if owner, ok := parseGitHubOwner(remote); owner != want || ok != (want != "") {
			t.Errorf("%s: owner = %q, %v", remote, owner, ok)
		}
	}
}

func TestTheAppEnvNamesANewAppsOwnerOrAnExistingAppNeverBoth(t *testing.T) {
	key := filepath.Join(t.TempDir(), "app.pem")
	if err := os.WriteFile(key, []byte(testGitHubPrivateKey), 0o600); err != nil {
		t.Fatal(err)
	}

	none, err := readGitHubAppEnv(fileEnv())
	if _, chosen := none.source(); err != nil || chosen || none.owner != nil || none.existing != nil {
		t.Fatalf("env = %+v, err = %v", none, err)
	}

	owned, err := readGitHubAppEnv(fileEnv(githubAppOwnerEnv, "acme"))
	if source, chosen := owned.source(); err != nil || !chosen || source != githubAppSourceNew || *owned.owner != githubAppOwnerOrganization("acme") {
		t.Fatalf("env = %+v, err = %v", owned, err)
	}

	brought, err := readGitHubAppEnv(fileEnv(githubAppIDEnv, " 42 ", githubPrivateKeyFileEnv, " "+key+" ", githubWebhookSecretEnv, " whsec "))
	if err != nil {
		t.Fatal(err)
	}
	if source, chosen := brought.source(); !chosen || source != githubAppSourceExisting {
		t.Fatalf("source = %v, %v", source, chosen)
	}
	existing := brought.existing
	if existing.appID != "42" || existing.webhookSecret != "whsec" || existing.privateKey.expose() != testGitHubPrivateKey+"\n" {
		t.Fatalf("existing = %v", existing)
	}
	for _, verb := range []string{"%v", "%+v", "%#v", "%s"} {
		for _, value := range []any{existing, *existing, brought} {
			if printed := fmt.Sprintf(verb, value); strings.Contains(printed, "MIIB") || strings.Contains(printed, "whsec") {
				t.Errorf("%s printed a secret: %s", verb, printed)
			}
		}
	}

	for _, tc := range []struct {
		pairs []string
		want  string
	}{
		{[]string{githubAppIDEnv, "42"}, "Set both MDA_GITHUB_APP_ID and MDA_GITHUB_APP_PRIVATE_KEY_FILE, or neither."},
		{[]string{githubPrivateKeyFileEnv, key}, "Set both MDA_GITHUB_APP_ID and MDA_GITHUB_APP_PRIVATE_KEY_FILE, or neither."},
		{[]string{githubAppIDEnv, "x", githubPrivateKeyFileEnv, key}, "MDA_GITHUB_APP_ID is not valid: Enter the numeric App ID from the App's settings page."},
		{[]string{githubAppIDEnv, "42", githubPrivateKeyFileEnv, key}, "MDA_GITHUB_APP_ID brings an existing GitHub App, which needs its webhook secret too: set MDA_GITHUB_WEBHOOK_SECRET."},
		{
			[]string{githubAppOwnerEnv, "@me", githubAppIDEnv, "42", githubPrivateKeyFileEnv, key, githubWebhookSecretEnv, "whsec"},
			"Set MDA_GITHUB_APP_OWNER to create a new GitHub App, or MDA_GITHUB_APP_ID, MDA_GITHUB_APP_PRIVATE_KEY_FILE and MDA_GITHUB_WEBHOOK_SECRET to use an existing one, not both.",
		},
	} {
		if _, err := readGitHubAppEnv(fileEnv(tc.pairs...)); err == nil || err.Error() != tc.want {
			t.Errorf("%v: err = %v", tc.pairs, err)
		}
	}
	missing := filepath.Join(t.TempDir(), "missing.pem")
	_, err = readGitHubAppEnv(fileEnv(githubAppIDEnv, "42", githubPrivateKeyFileEnv, missing, githubWebhookSecretEnv, "whsec"))
	if err == nil || !strings.HasPrefix(err.Error(), "MDA_GITHUB_APP_PRIVATE_KEY_FILE does not name a usable private key: failed to read "+missing) {
		t.Errorf("err = %v", err)
	}
}

func TestAnAppsOwnerAndCredentialsAreAsked(t *testing.T) {
	dir := t.TempDir()
	key := filepath.Join(dir, "app.pem")
	if err := os.WriteFile(key, []byte(testGitHubPrivateKey), 0o600); err != nil {
		t.Fatal(err)
	}
	terminal := func(answers string) (*Terminal, *strings.Builder) {
		shown := &strings.Builder{}
		return &Terminal{Stdin: strings.NewReader(answers), Stderr: shown, ReadPassword: func() (string, error) { return " whsec ", nil }}, shown
	}

	// dir is not a git repository, and git reads no other configuration here,
	// so no organization is suggested: 1 is another organization, 2 the
	// personal account.
	t.Setenv("GIT_DIR", filepath.Join(dir, "no-repository"))
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	term, shown := terminal("1\n-bad\nacme\n")
	if owner, err := askGitHubAppOwner(term, dir); err != nil || owner != githubAppOwnerOrganization("acme") {
		t.Fatalf("owner = %+v, err = %v\n%s", owner, err, shown)
	}
	if !strings.Contains(shown.String(), "'-bad' is not a valid GitHub account name.") {
		t.Errorf("the rejected name is not explained:\n%s", shown)
	}
	term, _ = terminal("2\n")
	if owner, err := askGitHubAppOwner(term, dir); err != nil || !owner.isPersonal() {
		t.Fatalf("owner = %+v, err = %v", owner, err)
	}
	term, _ = terminal("")
	if _, err := askGitHubAppOwner(term, dir); !IsCancellation(err) {
		t.Fatalf("err = %v", err)
	}

	term, shown = terminal("abc\n 42 \n" + filepath.Join(dir, "missing.pem") + "\n " + key + " \n")
	appID, privateKey, err := askGitHubAppIDAndKey(term)
	if err != nil || appID != "42" || privateKey.expose() != testGitHubPrivateKey+"\n" {
		t.Fatalf("appID = %q, err = %v\n%s", appID, err, shown)
	}
	if !strings.Contains(shown.String(), githubAppIDHint) {
		t.Errorf("the rejected ID is not explained:\n%s", shown)
	}

	term, _ = terminal("")
	if secret, err := askGitHubWebhookSecret(term, "Webhook secret"); err != nil || secret != "whsec" {
		t.Fatalf("secret = %q, err = %v", secret, err)
	}
}
