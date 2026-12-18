package agentserver

// Port of the validate command in langgraph_cli/cli.py, and of the --config
// option every command shares.

import (
	"errors"
	"fmt"
	"io"
	"os"
)

// ErrReported is returned by a command that has already printed its failure,
// where the Python CLI raises SystemExit(1).
var ErrReported = errors.New("agent-server command failed")

// ResolveConfigPath is the --config option's click.Path(exists=True,
// dir_okay=False, resolve_path=True): the absolute path of a file that
// exists, with symlinks followed.
func ResolveConfigPath(path string) (string, error) {
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return "", usageErrorf("Invalid value for '--config' / '-c': File %s does not exist.", pyRepr(path))
	case info.IsDir():
		return "", usageErrorf("Invalid value for '--config' / '-c': File %s is a directory.", pyRepr(path))
	}
	return resolvePath(path), nil
}

// RunValidate checks a langgraph.json and says whether it is valid, with a
// warning for every top-level key it does not know. A config that is not
// valid is reported on stderr and fails with ErrReported.
func RunValidate(configPath string, stdout, stderr io.Writer) error {
	configPath, err := ResolveConfigPath(configPath)
	if err != nil {
		return err
	}
	raw, err := ReadConfigFile(configPath)
	if jsonErr, ok := errors.AsType[*JSONError](err); ok {
		return usageErrorf("Invalid JSON in %s: %s", configPath, jsonErr.Error())
	}
	if err != nil {
		return err
	}
	// Unknown keys are worked out first so they show beside an error too.
	warnings := UnknownKeyWarnings(raw)
	printWarnings := func(out io.Writer) {
		if len(warnings) == 0 {
			return
		}
		fmt.Fprintln(out)
		for _, warning := range warnings {
			fmt.Fprintf(out, "  warning: %s\n", warning)
		}
	}

	config, err := ValidateConfigFile(configPath)
	if err != nil {
		fmt.Fprintf(stderr, "Error: %s\n", err)
		printWarnings(stderr)
		return ErrReported
	}
	graphs, _ := config.Value("graphs").(*Object)
	plural := "s"
	if graphs.Len() == 1 {
		plural = ""
	}
	fmt.Fprintf(stdout, "Configuration file %s is valid. (%d graph%s found)\n", configPath, graphs.Len(), plural)
	printWarnings(stdout)
	return nil
}
