package mda

// Port of the writers in crates/mda/src/deploy/env_file.rs: set_env_key,
// remove_env_key and project_env_persist_path. `mda dev` uses them on the
// staged copy of the project env file under .mda/dev; nothing here is given a
// LangSmith credential to write.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// envLineSetsKey reports whether a .env line assigns key, with or without a
// leading `export `.
func envLineSetsKey(line, key string) bool {
	trimmed := strings.TrimLeft(line, " \t")
	trimmed = strings.TrimPrefix(trimmed, "export ")
	name, _, found := strings.Cut(trimmed, "=")
	return found && strings.TrimSpace(name) == key
}

// setEnvKey sets key to value in the .env file at path, replacing the first
// line that assigns it or appending one. It writes nothing when the file
// already parses to that value, so a restage does not bump the mtime of a file
// LangGraph watches.
func setEnvKey(path, key, value string) error {
	existing, _ := os.ReadFile(path)
	if current, ok := ParseEnvFile(path)[key]; ok && current == value {
		return nil
	}
	lines := rustLines(string(existing))
	// Keep each update on one physical line for both dotenv readers.
	// Python interpolates ${...} even inside quotes, so it cannot be
	// safely emitted as literal text.
	if strings.Contains(value, "${") || strings.ContainsRune(value, '\r') {
		return fmt.Errorf("cannot safely write %s: unresolved interpolation or carriage return", key)
	}
	if strings.ContainsAny(value, "\n\"\\") {
		value = `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(value) + `"`
	}
	newLine := key + "=" + value
	replaced := false
	for i, line := range lines {
		if envLineSetsKey(line, key) {
			lines[i] = newLine
			replaced = true
			break
		}
	}
	if !replaced {
		lines = append(lines, newLine)
	}
	if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
}

// removeEnvKey removes key from the .env file at path when present. It
// writes nothing when the key is absent, so watch restages do not bump the
// mtime.
func removeEnvKey(path, key string) error {
	existing, _ := os.ReadFile(path)
	if len(existing) == 0 {
		return nil
	}
	lines := rustLines(string(existing))
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		if !envLineSetsKey(line, key) {
			kept = append(kept, line)
		}
	}
	if len(kept) == len(lines) {
		return nil
	}
	out := strings.Join(kept, "\n")
	if out != "" {
		out += "\n"
	}
	if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
}

// projectEnvPersistPath is the project env file `mda dev` stages: --env-file
// when given; otherwise an existing .env, then an existing .env.local, then
// .env.
func projectEnvPersistPath(projectRoot, envFile string) string {
	if envFile != "" {
		return ProjectEnvPath(projectRoot, envFile)
	}
	env := filepath.Join(projectRoot, ".env")
	if isRegularFile(env) {
		return env
	}
	if local := filepath.Join(projectRoot, ".env.local"); isRegularFile(local) {
		return local
	}
	return env
}
