package mda

// Port of crates/mda/src/deploy/env_file.rs (reading only). The dotenv parser
// it uses lives in internal/envfile. Writing keys back is not ported: this CLI
// never saves a credential to a .env.

import (
	"fmt"
	"os"
	"path/filepath"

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

func parseEnv(data string, processEnv func(string) (string, bool)) map[string]string {
	return envfile.Parse(data, processEnv)
}
