package mda

// `[tool.mda.sandbox] setup_secrets`: the deployment secrets a sandbox
// deployment's `sandbox/setup.sh` reads in the image build, declared in
// `pyproject.toml`.
//
// `mda deploy` sends each with `build: true, runtime: false`, so LangSmith
// passes it to the build and keeps it out of the snapshot and every thread's
// box; the build mounts it for the setup step alone. Mirrors the Rust crate's
// `compile/setup_secrets.rs`.

import (
	"fmt"
	"path/filepath"
	"slices"
)

const setupSecretsKey = "[tool.mda.sandbox] setup_secrets"

// ProjectSetupSecrets are the names the project's `setup_secrets` lists,
// checked and sorted; nil when it lists none.
func ProjectSetupSecrets(project *Project) ([]string, error) {
	if project.Language != Python {
		return nil, nil
	}
	runtime, err := ProjectAgentRuntime(project)
	if err != nil {
		return nil, err
	}
	return setupSecretsConfig(project.Root, runtime)
}

// setupSecretsConfig is `setup_secrets` from the project's `pyproject.toml`,
// checked and sorted; nil when it's absent.
func setupSecretsConfig(projectRoot string, runtime AgentRuntime) ([]string, error) {
	path := filepath.Join(projectRoot, "pyproject.toml")
	if !isRegularFile(path) {
		return nil, nil
	}
	contents, err := readUTF8File(path)
	if err != nil {
		return nil, err
	}
	doc, err := parseTomlDocument(contents)
	if err != nil {
		return nil, fmt.Errorf("failed to parse %s: %w", path, err)
	}
	item := doc.root.get("tool").get("mda").get("sandbox").get("setup_secrets")
	if item == nil {
		return nil, nil
	}
	if runtime != AgentRuntimeSandbox {
		return nil, fmt.Errorf(
			"%s in %s names the secrets a sandbox deployment's setup.sh gets in its image build, "+
				"but this build is for an Agent Server. Set [tool.mda] runtime = \"sandbox\", or "+
				"remove it (an Agent Server's sandbox setup gets the deployment's secrets)",
			setupSecretsKey, path,
		)
	}
	var names []string
	if item.kind == tomlItemValue {
		names, _ = tomlStrings(item.value)
	}
	if item.kind != tomlItemValue || names == nil {
		return nil, fmt.Errorf("%s must be an array of secret names", setupSecretsKey)
	}
	for _, name := range names {
		if !setupSecretIDPattern.MatchString(name) {
			return nil, fmt.Errorf("%s names %q, which isn't an environment variable's name", setupSecretsKey, name)
		}
		if isReservedEnvVar(name) {
			return nil, fmt.Errorf("%s names %s, which LangSmith or the CLI sets: it can't be a setup secret", setupSecretsKey, name)
		}
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// markSetupSecrets sends each of names among secrets for the image build
// alone (`build: true, runtime: false`). On a sandbox deployment, every other
// secret is marked `build: false, runtime: true` so removing a name from
// `setup_secrets` restores it to runtime on redeploy instead of preserving a
// prior build-only flag. Each listed name must be set in envPath, which
// secrets come from.
func markSetupSecrets(secrets []Secret, names []string, agentRuntime AgentRuntime, envPath string) ([]Secret, error) {
	setup := map[string]bool{}
	for _, name := range names {
		setup[name] = true
	}
	t, f := true, false
	marked := make([]Secret, 0, len(secrets))
	for _, secret := range secrets {
		if setup[secret.Name] {
			secret.Build, secret.Runtime = &t, &f
			delete(setup, secret.Name)
		} else if agentRuntime == AgentRuntimeSandbox {
			secret.Build, secret.Runtime = &f, &t
		}
		marked = append(marked, secret)
	}
	if len(setup) > 0 {
		missing := make([]string, 0, len(setup))
		for name := range setup {
			missing = append(missing, name)
		}
		slices.Sort(missing)
		return nil, fmt.Errorf("%s names %s, which %s doesn't set", setupSecretsKey, joinNames(missing), envPath)
	}
	return marked, nil
}
