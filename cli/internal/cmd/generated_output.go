package cmd

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/urfave/cli/v3"
)

const generatedOutputUsage = "Write the output to a file instead of stdout"

// addGeneratedOutputFlags documents --output on every generated operation, as
// hand-written commands offer it. forwardGenerated removes it before the
// generated tree parses the arguments.
func addGeneratedOutputFlags(resources []*cli.Command) {
	for _, r := range resources {
		for _, op := range r.Commands {
			// The generated tree is global, and each root command adds to it.
			if slices.ContainsFunc(op.Flags, func(f cli.Flag) bool { return f.Names()[0] == "output" }) {
				continue
			}
			op.Flags = append(op.Flags, &cli.StringFlag{Name: "output", Aliases: []string{"o"}, Usage: generatedOutputUsage})
		}
	}
}

// extractGeneratedOutput removes --output and -o from args and returns the
// file named by the last of them.
func extractGeneratedOutput(args []string) ([]string, string, error) {
	rest := make([]string, 0, len(args))
	path := ""
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			rest = append(rest, args[i:]...)
			break
		}
		name, value, hasValue := strings.Cut(arg, "=")
		if name != "--output" && name != "-o" {
			rest = append(rest, arg)
			continue
		}
		if !hasValue {
			if i+1 >= len(args) {
				return nil, "", fmt.Errorf("flag needs an argument: %s", name)
			}
			value = args[i+1]
			i++
		}
		path = strings.TrimSpace(value)
	}
	return rest, path, nil
}

// checkOutputPath rejects an --output destination that can't be written, so
// the command fails before it sends a request that may change something.
func checkOutputPath(path string) error {
	if info, err := os.Stat(path); err == nil {
		if info.IsDir() {
			return fmt.Errorf("--output %q is a directory; name a file", path)
		}
		if info.Mode().IsRegular() {
			if err := checkWritable(path); err != nil {
				return fmt.Errorf("--output %q: %w", path, err)
			}
		}
	}
	dir := filepath.Dir(path)
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return fmt.Errorf("--output %q: directory %q does not exist", path, dir)
	}
	return nil
}

// listOutputAsArray reports whether a list operation's output file should be
// one JSON array, as hand-written list commands write. The generated tree
// prints list items as separate values, which is not one JSON document.
func listOutputAsArray(args []string) bool {
	switch generatedFormat(args) {
	case "", "auto", "json", "explore":
		return true
	}
	return false
}

// generatedFormat returns the --format value in args, or "" when none is given.
func generatedFormat(args []string) string {
	format := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--" {
			break
		}
		if v, ok := strings.CutPrefix(args[i], "--format="); ok {
			format = v
		} else if args[i] == "--format" && i+1 < len(args) {
			format = args[i+1]
			i++
		}
	}
	return strings.ToLower(format)
}

// generatedListFileContents turns the JSONL a list operation printed into an
// indented JSON array.
func generatedListFileContents(out []byte) ([]byte, error) {
	model, err := jqModel(out, true)
	if err != nil {
		return nil, err
	}
	data, err := json.MarshalIndent(model, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode JSON: %w", err)
	}
	return append(data, '\n'), nil
}

// writeOutputFile writes a generated command's output to path and reports it
// on stderr. It runs only after the request succeeded, so a failure says so.
func writeOutputFile(path string, data []byte, stderr io.Writer) error {
	if err := replaceFile(path, data); err != nil {
		return fmt.Errorf("the request succeeded, but writing its output to %q failed: %w", path, err)
	}
	fmt.Fprintf(stderr, `{"status": "written", "path": %q}`+"\n", path)
	return nil
}

// checkWritable opens an existing file for writing without truncating it.
func checkWritable(path string) error {
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	return f.Close()
}

// replaceFile writes data to path. An existing regular file is replaced by
// writing a temporary file beside it and renaming that over it, so a failed
// write (a full disk, say) leaves the previous file intact; it keeps its
// permissions, and a symlink to it stays a symlink. Anything else (a new file,
// a symlink to a missing file, a pipe or a device) is written in place, as
// os.WriteFile writes it.
func replaceFile(path string, data []byte) error {
	info, err := os.Stat(path)
	if err != nil || !info.Mode().IsRegular() {
		return os.WriteFile(path, data, 0o644)
	}
	if path, err = filepath.EvalSymlinks(path); err != nil {
		return err
	}
	// Renaming needs only directory permissions; keep the file's own check.
	if err := checkWritable(path); err != nil {
		return err
	}
	perm := info.Mode().Perm()
	tmp, err := createTempBeside(path, perm)
	if err != nil {
		return err
	}
	name := tmp.Name()
	defer os.Remove(name) // after a successful rename there is nothing to remove
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	// The umask applied when the temporary file was created; restore the
	// mode the file had.
	if err := os.Chmod(name, perm); err != nil {
		return err
	}
	return os.Rename(name, path)
}

// createTempBeside creates a new file in path's directory with perm (less the
// umask).
func createTempBeside(path string, perm os.FileMode) (*os.File, error) {
	dir, base := filepath.Split(path)
	for range 10 {
		name := filepath.Join(dir, fmt.Sprintf(".%s.%d.tmp", base, rand.Uint32()))
		f, err := os.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
		if !errors.Is(err, fs.ErrExist) {
			return f, err
		}
	}
	return nil, fmt.Errorf("create a temporary file beside %q: too many name collisions", path)
}

// stdoutWriter writes to whatever os.Stdout is at the time of each write.
type stdoutWriter struct{}

func (stdoutWriter) Write(p []byte) (int, error) { return os.Stdout.Write(p) }
