package mda

// Port of crates/mda/src/deploy/github_app/app_input.rs: what a person or the
// CLI-only env vars say about the GitHub App: where a new App is created, or
// the ID, key and webhook secret of an App they bring.

import (
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

const (
	// githubWebhookSecretEnv is CLI-only: a brought App's webhook secret,
	// which deploy stores in Agent Auth with the App.
	githubWebhookSecretEnv = "MDA_GITHUB_WEBHOOK_SECRET"
	// githubAppIDEnv and githubPrivateKeyFileEnv are CLI-only: an existing
	// App to bring instead of creating one, with githubWebhookSecretEnv.
	githubAppIDEnv          = "MDA_GITHUB_APP_ID"
	githubPrivateKeyFileEnv = "MDA_GITHUB_APP_PRIVATE_KEY_FILE"
	// githubAppOwnerEnv is where a new App is created: an organization login,
	// or githubPersonalOwner. Without a terminal deploy cannot ask, so this
	// must be set.
	githubAppOwnerEnv   = "MDA_GITHUB_APP_OWNER"
	githubPersonalOwner = "@me"

	githubAppIDHint = "Enter the numeric App ID from the App's settings page."
)

// githubExistingAppEnv is an existing App from the CLI-only env vars.
type githubExistingAppEnv struct {
	appID         string
	privateKey    githubPrivateKeyPem
	webhookSecret string
}

// Format prints the App's ID and nothing of its key or secret, whatever the
// verb.
func (e githubExistingAppEnv) Format(state fmt.State, _ rune) {
	fmt.Fprintf(state, "ExistingAppEnv { app_id: %q, .. }", e.appID)
}

// githubAppSource is where a deployment without an App gets one.
type githubAppSource int

const (
	// githubAppSourceNew: created from the channel's manifest.
	githubAppSourceNew githubAppSource = iota
	// githubAppSourceExisting: brought by its ID, key and webhook secret.
	githubAppSourceExisting
)

// githubAppEnv is what the CLI-only env vars say about the App, all checked:
// a new App's owner, or an existing App, never both. Each is nil when unset.
type githubAppEnv struct {
	owner    *githubAppOwner
	existing *githubExistingAppEnv
}

// Format prints what the env vars choose and nothing of an existing App's key
// or secret, whatever the verb: fmt would otherwise read them through the
// pointer.
func (e githubAppEnv) Format(state fmt.State, _ rune) {
	owner, existing := "None", "None"
	switch {
	case e.owner == nil:
	case e.owner.isPersonal():
		owner = "Personal"
	default:
		owner = fmt.Sprintf("Organization(%q)", e.owner.organization)
	}
	if e.existing != nil {
		existing = fmt.Sprint(*e.existing)
	}
	fmt.Fprintf(state, "AppEnv { owner: %s, existing: %s }", owner, existing)
}

// readGitHubAppEnv reads and checks the CLI-only env vars about the App.
func readGitHubAppEnv(env Env) (githubAppEnv, error) {
	var owner *githubAppOwner
	if value, ok := overrideValue(githubAppOwnerEnv, env); ok {
		parsed, err := parseGitHubAppOwner(value)
		if err != nil {
			return githubAppEnv{}, err
		}
		owner = &parsed
	}
	existing, err := existingGitHubAppEnv(env)
	if err != nil {
		return githubAppEnv{}, err
	}
	if owner != nil && existing != nil {
		return githubAppEnv{}, fmt.Errorf("Set %s to create a new GitHub App, or %s, %s and %s to use an existing one, not both.", githubAppOwnerEnv, githubAppIDEnv, githubPrivateKeyFileEnv, githubWebhookSecretEnv)
	}
	return githubAppEnv{owner: owner, existing: existing}, nil
}

// source is the source the env vars choose, so nobody is asked; false when
// they choose none.
func (e githubAppEnv) source() (githubAppSource, bool) {
	switch {
	case e.existing != nil:
		return githubAppSourceExisting, true
	case e.owner != nil:
		return githubAppSourceNew, true
	}
	return 0, false
}

// existingGitHubAppEnv is githubAppIDEnv and githubPrivateKeyFileEnv, both or
// neither (nil), checked, with githubWebhookSecretEnv, which bringing an App
// needs.
func existingGitHubAppEnv(env Env) (*githubExistingAppEnv, error) {
	appID, hasID := overrideValue(githubAppIDEnv, env)
	keyFile, hasKey := overrideValue(githubPrivateKeyFileEnv, env)
	switch {
	case !hasID && !hasKey:
		return nil, nil
	case !hasID || !hasKey:
		return nil, fmt.Errorf("Set both %s and %s, or neither.", githubAppIDEnv, githubPrivateKeyFileEnv)
	}
	id, err := parseGitHubID(appID, githubAppIDHint)
	if err != nil {
		return nil, fmt.Errorf("%s is not valid: %w", githubAppIDEnv, err)
	}
	privateKey, err := readGitHubPrivateKey(strings.TrimSpace(keyFile))
	if err != nil {
		return nil, fmt.Errorf("%s does not name a usable private key: %w", githubPrivateKeyFileEnv, err)
	}
	webhookSecret, ok := githubWebhookSecretFromEnv(env)
	if !ok {
		return nil, fmt.Errorf("%s brings an existing GitHub App, which needs its webhook secret too: set %s.", githubAppIDEnv, githubWebhookSecretEnv)
	}
	return &githubExistingAppEnv{
		appID:         strconv.FormatUint(id, 10),
		privateKey:    privateKey,
		webhookSecret: webhookSecret,
	}, nil
}

// githubWebhookSecretFromEnv is githubWebhookSecretEnv, trimmed; false when
// it is unset or blank.
func githubWebhookSecretFromEnv(env Env) (string, bool) {
	secret, _ := overrideValue(githubWebhookSecretEnv, env)
	secret = strings.TrimSpace(secret)
	return secret, secret != ""
}

// parseGitHubAppOwner reads `MDA_GITHUB_APP_OWNER`: an organization login, or
// `@me`.
func parseGitHubAppOwner(value string) (githubAppOwner, error) {
	value = strings.TrimSpace(value)
	if value == githubPersonalOwner {
		return githubAppOwnerPersonal, nil
	}
	if err := validateGitHubLogin(value); err != nil {
		return githubAppOwner{}, fmt.Errorf("%s must be a GitHub organization name or %s.: %w", githubAppOwnerEnv, githubPersonalOwner, err)
	}
	return githubAppOwnerOrganization(value), nil
}

// parseGitHubID reads a GitHub App or installation ID; hint says where to
// find it.
func parseGitHubID(value, hint string) (uint64, error) {
	value = strings.TrimSpace(value)
	digits := value != "" && !strings.ContainsFunc(value, func(c rune) bool { return c < '0' || c > '9' })
	if id, err := strconv.ParseUint(value, 10, 64); digits && err == nil && id > 0 {
		return id, nil
	}
	return 0, errors.New(hint)
}

func readGitHubPrivateKey(path string) (githubPrivateKeyPem, error) {
	value, err := valueFromFile(path)
	if err != nil {
		return githubPrivateKeyPem{}, err
	}
	return parseGitHubPrivateKeyPem(value)
}

// githubOwnerFromRemote is the owner of the project's `origin` remote when it
// is hosted on github.com.
func githubOwnerFromRemote(root string) (string, bool) {
	command := exec.Command("git", "config", "--get", "remote.origin.url")
	command.Dir = root
	output, err := command.Output()
	if err != nil {
		return "", false
	}
	return parseGitHubOwner(strings.TrimSpace(string(output)))
}

func parseGitHubOwner(remote string) (string, bool) {
	for _, prefix := range []string{"git@github.com:", "ssh://git@github.com/", "https://github.com/", "http://github.com/"} {
		path, ok := strings.CutPrefix(remote, prefix)
		if !ok {
			continue
		}
		owner, _, _ := strings.Cut(path, "/")
		if validateGitHubLogin(owner) != nil {
			return "", false
		}
		return owner, true
	}
	return "", false
}

// githubAskLine asks for one line, again until validate finds nothing wrong
// with it. placeholder, when not empty, hints at what to type.
func githubAskLine(term *Terminal, prompt, placeholder string, validate func(string) error) (string, error) {
	if placeholder != "" {
		prompt = fmt.Sprintf("%s (%s)", prompt, placeholder)
	}
	for {
		fmt.Fprintf(term.Stderr, "%s: ", prompt)
		value, err := term.readLine()
		if err != nil {
			return "", err
		}
		problem := validate(value)
		if problem == nil {
			return value, nil
		}
		fmt.Fprintln(term.Stderr, problem)
	}
}

// askGitHubAppIDAndKey asks for an existing App's ID and private key.
func askGitHubAppIDAndKey(term *Terminal) (string, githubPrivateKeyPem, error) {
	appID, err := githubAskLine(term, "GitHub App ID", "shown under About on the App's settings page", func(value string) error {
		_, err := parseGitHubID(value, githubAppIDHint)
		return err
	})
	if err != nil {
		return "", githubPrivateKeyPem{}, fmt.Errorf("failed to read the GitHub App ID: %w", err)
	}
	path, err := githubAskLine(term, "Path to the App's private key (.pem)", "", func(value string) error {
		_, err := readGitHubPrivateKey(strings.TrimSpace(value))
		return err
	})
	if err != nil {
		return "", githubPrivateKeyPem{}, fmt.Errorf("failed to read the private key path: %w", err)
	}
	id, err := parseGitHubID(appID, githubAppIDHint)
	if err != nil {
		return "", githubPrivateKeyPem{}, err
	}
	privateKey, err := readGitHubPrivateKey(strings.TrimSpace(path))
	if err != nil {
		return "", githubPrivateKeyPem{}, err
	}
	return strconv.FormatUint(id, 10), privateKey, nil
}

// askGitHubWebhookSecret asks for an existing App's webhook secret, without
// echoing it.
func askGitHubWebhookSecret(term *Terminal, label string) (string, error) {
	secret, err := askSlackSecret(term, label, func(value string) string {
		if strings.TrimSpace(value) == "" {
			return "Enter the webhook secret. If the App has none, set one on its settings page first."
		}
		return ""
	})
	if err != nil {
		return "", fmt.Errorf("failed to read the webhook secret: %w", err)
	}
	return secret, nil
}

// askGitHubAppOwner asks where to register the new App. No GitHub lookup: the
// user says whether it belongs to an organization, and GitHub's own page
// reports an org that does not exist or that the user cannot create Apps in.
func askGitHubAppOwner(term *Terminal, projectRoot string) (githubAppOwner, error) {
	suggested, hasSuggestion := githubOwnerFromRemote(projectRoot)
	var options []selectOption
	if hasSuggestion {
		options = append(options, selectOption{label: "Organization " + suggested, hint: "from this repository"})
	}
	other := len(options)
	options = append(options,
		selectOption{label: "Another organization…"},
		selectOption{label: "My personal GitHub account", hint: "the account signed in to GitHub in your browser"},
	)
	choice, err := term.selectOne("Where should the GitHub App be created?", options)
	if err != nil {
		return githubAppOwner{}, fmt.Errorf("failed to choose where to create the GitHub App: %w", err)
	}
	switch {
	case choice < other:
		return githubAppOwnerOrganization(suggested), nil
	case choice > other:
		return githubAppOwnerPersonal, nil
	}
	org, err := githubAskLine(term, "Organization name", "e.g. acme", func(value string) error {
		return validateGitHubLogin(strings.TrimSpace(value))
	})
	if err != nil {
		return githubAppOwner{}, fmt.Errorf("failed to read the organization name: %w", err)
	}
	return githubAppOwnerOrganization(strings.TrimSpace(org)), nil
}
