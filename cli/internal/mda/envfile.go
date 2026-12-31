package mda

// Port of crates/mda/src/deploy/env_file.rs (reading only). The dotenv parser
// it uses lives in internal/envfile. Writing keys back is not ported: this CLI
// never saves a credential to a .env.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/langchain-ai/langsmith-go/cli/internal/envfile"
)

// ProjectEnvPath is the env file a deployment-targeting command reads:
// envFile (--env-file) when given, else the project's .env.
func ProjectEnvPath(projectRoot, envFile string) string {
	if envFile != "" {
		return envFile
	}
	return filepath.Join(projectRoot, ".env")
}

// ResolveEnvFileFlag resolves an --env-file flag against the current
// directory. The file must already exist: a mistyped name would otherwise run
// the command with none of its settings.
func ResolveEnvFileFlag(path string) (string, error) {
	if path == "" {
		return "", nil
	}
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("failed to resolve --env-file %s: %w", path, err)
	}
	if info, err := os.Stat(absolute); err != nil || !info.Mode().IsRegular() {
		return "", fmt.Errorf("--env-file %s does not exist or is not a file", path)
	}
	return absolute, nil
}

// ParseEnvFile parses a .env file into KEY=VALUE pairs (see envfile.ParseFile).
func ParseEnvFile(path string) map[string]string {
	return envfile.ParseFile(path)
}

// CredentialEnv keeps unresolved workspace selections from falling back to a profile.
func CredentialEnv(path string, process func(string) string, warn io.Writer) Env {
	values, unresolved, defaulted := envfile.ParseProjectFile(path)
	env := Env{File: values, Process: process, Warn: warn, Unresolved: unresolved}
	if len(defaulted) > 0 {
		fmt.Fprintf(env.WarnWriter(), "warning: using env-file defaults for %s; substitutions ignore shell exports. Define referenced variables earlier in the file.\n", strings.Join(sortedKeys(defaulted), ", "))
	}
	return env
}

// ParseEnvFileCredentials parses a .env file without expanding variables from
// the process environment, so a project's .env cannot redirect a shell secret
// into a LangSmith credential or endpoint.
func ParseEnvFileCredentials(path string) map[string]string {
	return envfile.ParseFileWithoutProcessEnv(path)
}

func parseEnv(data string, processEnv func(string) (string, bool)) map[string]string {
	return envfile.Parse(data, processEnv)
}
