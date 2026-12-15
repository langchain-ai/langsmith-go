package mda

// Port of crates/mda/src/secret_input.rs: reading a secret in from the outside
// world, for any command that stores one.
//
// A value only travels one way. Nothing here reads a secret back, and there is
// deliberately no flag that takes one inline, which would leave it in shell
// history and `ps`. Error messages report sizes and counts, never content.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

// maxValueBytes matches the server's cap. A file is checked against its
// metadata and stdin is read through a limit, so an oversized value never
// reaches memory either way.
const maxValueBytes = 1 << 20

// ValueSource is where a secret value is read from. At most one field is set;
// neither means a masked prompt on a terminal, stdin otherwise.
type ValueSource struct {
	// FromEnv names an environment variable (shell or env file).
	FromEnv string
	// FromFile is a file holding the value.
	FromFile string
}

func (s ValueSource) isExplicit() bool {
	return s.FromEnv != "" || s.FromFile != ""
}

// resolvedValue is a resolved value and where it came from. source is a label
// for the confirmation line; the value itself never reaches a message.
type resolvedValue struct {
	value  string
	source string
}

// userInput marks a mistake in what the person passed.
func userInput(format string, args ...any) error {
	return exitcode.WithCode(fmt.Errorf(format, args...), exitcode.Input)
}

// resolveValue reads the value from source. prompt and stdinHint are the two
// strings that name the caller's own command, so every caller shares this
// without printing another command's example.
func resolveValue(source ValueSource, env Env, term *Terminal, prompt, stdinHint string) (resolvedValue, error) {
	switch {
	case source.FromEnv != "":
		name := source.FromEnv
		value, origin, ok := env.LookupWithOrigin(name)
		if !ok {
			return resolvedValue{}, userInput("%s is not set in the environment or the project .env", name)
		}
		where := "the shell"
		if origin == EnvOriginFile {
			where = ".env"
		}
		return resolvedValue{value: value, source: name + " in " + where}, nil
	case source.FromFile == "-":
		return resolvedValue{}, userInput("--secret-from-file takes a path. To read the value from stdin, redirect or pipe it instead: `%s`.", stdinHint)
	case source.FromFile != "":
		value, err := valueFromFile(source.FromFile)
		if err != nil {
			return resolvedValue{}, err
		}
		return resolvedValue{value: value, source: source.FromFile}, nil
	case term.StdinIsTerminal:
		value, err := term.password(prompt)
		if err != nil {
			if IsCancellation(err) {
				return resolvedValue{}, err
			}
			return resolvedValue{}, fmt.Errorf("failed to read the secret value: %w", err)
		}
		if err := rejectEmpty(value, "given"); err != nil {
			return resolvedValue{}, err
		}
		return resolvedValue{value: value}, nil
	default:
		value, err := valueFromReader(term.Stdin)
		if err != nil {
			return resolvedValue{}, err
		}
		return resolvedValue{value: value, source: "stdin"}, nil
	}
}

// readPipedStdinSecret reads a piped secret without treating a terminal or an
// empty pipe as a value.
//
// An unspecified ValueSource covers both "prompt on a terminal" and "read
// stdin". Call this only after ruling out OAuth flags and explicit value
// sources, so a token on stdin is not discarded by another create path.
func readPipedStdinSecret(term *Terminal) (string, bool, error) {
	if term.StdinIsTerminal {
		return "", false, nil
	}
	return optionalSecretFromReader(term.Stdin)
}

func valueFromFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", path, pathErrorCause(err))
	}
	if info.Size() > maxValueBytes {
		return "", tooLarge(path, info.Size())
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("failed to read %s: %w", path, pathErrorCause(err))
	}
	if !utf8.Valid(raw) {
		return "", fmt.Errorf("failed to read %s: stream did not contain valid UTF-8", path)
	}
	value := stripOneTrailingNewline(string(raw))
	if err := rejectEmpty(value, "in "+path); err != nil {
		return "", err
	}
	if err := rejectDotenvShaped(value, path); err != nil {
		return "", err
	}
	return value, nil
}

// pathErrorCause drops the operation and path os errors repeat, since the
// message already names the file.
func pathErrorCause(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err
	}
	return err
}

func valueFromReader(reader io.Reader) (string, error) {
	value, ok, err := optionalSecretFromReader(reader)
	if err != nil {
		return "", err
	}
	if !ok {
		return "", userInput("no secret value on stdin")
	}
	return value, nil
}

func optionalSecretFromReader(reader io.Reader) (string, bool, error) {
	raw, err := io.ReadAll(io.LimitReader(reader, maxValueBytes+1))
	if err != nil {
		return "", false, fmt.Errorf("failed to read the secret value from stdin: %w", err)
	}
	if !utf8.Valid(raw) {
		return "", false, errors.New("failed to read the secret value from stdin: stream did not contain valid UTF-8")
	}
	if len(raw) > maxValueBytes {
		return "", false, tooLarge("the value on stdin", int64(len(raw)))
	}
	value := stripOneTrailingNewline(string(raw))
	if strings.TrimSpace(value) == "" {
		return "", false, nil
	}
	if err := rejectDotenvShaped(value, "the input"); err != nil {
		return "", false, err
	}
	return value, true, nil
}

func tooLarge(what string, size int64) error {
	return userInput("%s is over the %d byte limit (%d bytes or more)", what, maxValueBytes, size)
}

func rejectEmpty(value, what string) error {
	if strings.TrimSpace(value) == "" {
		return userInput("no secret value %s", what)
	}
	return nil
}

func rejectDotenvShaped(value, what string) error {
	assignments := 0
	for _, line := range splitLines(value) {
		if isAssignment(line) {
			assignments++
		}
	}
	if assignments < 2 {
		return nil
	}
	return userInput("%s looks like a .env file: %d lines assign a variable, and "+
		"all of it would be stored as one secret. Store one value per secret, "+
		"and use --secret-from-env <VAR> to read just one variable.", what, assignments)
}

func isAssignment(line string) bool {
	line = strings.TrimLeft(line, " \t")
	line = strings.TrimLeft(strings.TrimPrefix(line, "export "), " \t")
	name, _, ok := strings.Cut(line, "=")
	if !ok || name == "" {
		return false
	}
	for i, c := range name {
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_'
		if !letter && (i == 0 || c < '0' || c > '9') {
			return false
		}
	}
	return true
}

func stripOneTrailingNewline(raw string) string {
	if strings.HasSuffix(raw, "\n") {
		raw = strings.TrimSuffix(raw[:len(raw)-1], "\r")
	}
	return raw
}
