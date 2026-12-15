package mda

// Port of crates/mda/src/eval/init.rs: evaluation workspace initialization.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// EvalInit initializes the authored and generated evaluation workspace for a
// project. It makes no LangSmith request.
func EvalInit(options EvalInitOptions) (*EvalInitSummary, error) {
	installation, err := InstallationFromEnv()
	if err != nil {
		return nil, err
	}
	project, err := installation.LoadProject(options.Path)
	if err != nil {
		return nil, err
	}
	bundled, err := ResolveRuntime(installation, project)
	if err != nil {
		return nil, err
	}
	projectRoot, ok := canonicalize(project.Root)
	if !ok {
		return nil, fmt.Errorf("failed to resolve project root %s", project.Root)
	}
	if err := validateProjectDirectoryPath(projectRoot, evalDatasetDir); err != nil {
		return nil, err
	}
	if err := validateProjectDirectoryPath(projectRoot, generatedEvalDir); err != nil {
		return nil, err
	}
	if err := validateGeneratedFile(filepath.Join(projectRoot, filepath.FromSlash(generatedEvalDir), "runtime.json")); err != nil {
		return nil, err
	}
	if err := validateHarborAdapterPaths(projectRoot); err != nil {
		return nil, err
	}
	if err := rejectLegacyJobConfig(projectRoot); err != nil {
		return nil, err
	}
	datasetDir, err := ensureProjectDirectory(projectRoot, evalDatasetDir)
	if err != nil {
		return nil, err
	}
	generatedDir, err := ensureProjectDirectory(projectRoot, generatedEvalDir)
	if err != nil {
		return nil, err
	}
	if _, err := stageHarborAdapter(projectRoot); err != nil {
		return nil, err
	}
	if err := writeEvalRuntimeSettings(projectRoot, generatedDir, installation, project.Language, bundled, options.Executable); err != nil {
		return nil, err
	}
	jobConfigPath, err := writeJobConfigIfMissing(projectRoot, datasetDir)
	if err != nil {
		return nil, err
	}
	return &EvalInitSummary{
		ProjectRoot:   projectRoot,
		Language:      project.Language,
		DatasetDir:    datasetDir,
		JobConfigPath: jobConfigPath,
	}, nil
}

// workspaceComponents splits a slash-separated path relative to the project
// root into its components, refusing anything but plain names.
func workspaceComponents(relative string) ([]string, error) {
	display := filepath.FromSlash(relative)
	if filepath.IsAbs(display) || strings.HasPrefix(relative, "/") {
		return nil, fmt.Errorf("workspace path must be relative: %s", display)
	}
	var components []string
	for _, component := range strings.Split(relative, "/") {
		switch component {
		case "":
		case ".", "..":
			return nil, fmt.Errorf("workspace path has an invalid component: %s", display)
		default:
			components = append(components, component)
		}
	}
	return components, nil
}

func validateProjectDirectoryPath(projectRoot, relative string) error {
	components, err := workspaceComponents(relative)
	if err != nil {
		return err
	}
	current := projectRoot
	for _, component := range components {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			return nil
		case err != nil:
			return fmt.Errorf("failed to inspect %s: %w", current, err)
		case info.Mode()&fs.ModeSymlink != 0:
			return fmt.Errorf("workspace path must not be a symlink: %s", current)
		case !info.IsDir():
			return fmt.Errorf("workspace path is not a directory: %s", current)
		}
	}
	return nil
}

// ensureProjectDirectory creates the directories of relative under the
// project root that are missing, following no symlink, and returns the path.
func ensureProjectDirectory(projectRoot, relative string) (string, error) {
	if err := validateProjectDirectoryPath(projectRoot, relative); err != nil {
		return "", err
	}
	components, err := workspaceComponents(relative)
	if err != nil {
		return "", err
	}
	current := projectRoot
	for _, component := range components {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := os.Mkdir(current, 0o755); err != nil {
				return "", fmt.Errorf("failed to create %s: %w", current, err)
			}
		case err != nil:
			return "", fmt.Errorf("failed to inspect %s: %w", current, err)
		case !info.IsDir():
			return "", fmt.Errorf("workspace path is not a directory: %s", current)
		}
	}
	return current, nil
}

func validateGeneratedFile(path string) error {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil
	case err != nil:
		return fmt.Errorf("failed to inspect %s: %w", path, err)
	case info.Mode()&fs.ModeSymlink != 0:
		return fmt.Errorf("generated file must not be a symlink: %s", path)
	case !info.Mode().IsRegular():
		return fmt.Errorf("generated file is not a regular file: %s", path)
	}
	return nil
}

func writeGeneratedFile(path, contents string) error {
	if err := validateGeneratedFile(path); err != nil {
		return err
	}
	if err := os.WriteFile(path, []byte(contents), 0o644); err != nil {
		return fmt.Errorf("failed to write %s: %w", path, err)
	}
	return nil
}

// writeEvalRuntimeSettings records what the Harbor job plugin needs to
// compile the artifact again: this CLI's binary and the runtime it builds
// with. The plugin runs `<mda_executable> evals compile ...` with the channel,
// runtime path and version in the environment.
//
// Without a launcher the channel is the project's own language and the
// runtime is the project's installed managed-deepagents.
func writeEvalRuntimeSettings(projectRoot, generatedDir string, installation *Installation, language Language, bundled Runtime, executable string) error {
	if executable == "" {
		current, err := os.Executable()
		if err != nil {
			return fmt.Errorf("failed to locate the current mda executable: %w", err)
		}
		current, ok := canonicalize(current)
		if !ok {
			return errors.New("failed to resolve the current mda executable")
		}
		// The plugin runs `<mda_executable> evals compile`, and this binary's
		// command is `langsmith mda evals compile`.
		if executable, err = writeEvalMDALauncher(generatedDir, current); err != nil {
			return err
		}
	}
	executable, ok := canonicalize(executable)
	if !ok {
		return errors.New("failed to resolve the current mda executable")
	}
	bundledRuntimePath, ok := canonicalize(bundled.Source)
	if !ok {
		return fmt.Errorf("failed to resolve bundled runtime %s", bundled.Source)
	}
	channel := installation.ChannelName()
	if channel == "" {
		channel = "npm"
		if language == Python {
			channel = "pypi"
		}
	}
	settings := NewOrderedObject()
	settings.Set("project_root", projectRoot)
	settings.Set("mda_executable", executable)
	settings.Set("install_channel", channel)
	settings.Set("bundled_runtime_path", bundledRuntimePath)
	settings.Set("runtime_version", bundled.Version)
	contents, err := serdeJSONPretty(settings)
	if err != nil {
		return fmt.Errorf("failed to serialize eval runtime settings: %w", err)
	}
	return writeGeneratedFile(filepath.Join(generatedDir, "runtime.json"), contents+"\n")
}

// writeEvalMDALauncher writes the launcher the Harbor job plugin runs as mda:
// a script beside runtime.json that passes its arguments to `<langsmith> mda`.
// The plugin's adapter is the Rust crate's, unchanged, and expects an
// executable whose first argument is the mda command.
func writeEvalMDALauncher(generatedDir, langsmith string) (string, error) {
	name, contents := "mda", "#!/bin/sh\nexec '"+strings.ReplaceAll(langsmith, "'", `'\''`)+"' mda \"$@\"\n"
	if runtime.GOOS == "windows" {
		name, contents = "mda.cmd", "@\""+langsmith+"\" mda %*\r\n"
	}
	path := filepath.Join(generatedDir, name)
	if err := writeGeneratedFile(path, contents); err != nil {
		return "", err
	}
	if err := os.Chmod(path, 0o755); err != nil {
		return "", fmt.Errorf("failed to make %s executable: %w", path, err)
	}
	return path, nil
}

// evalHandoffPrompt is the skill prompt shared by noninteractive guidance and
// explicit handoff.
const evalHandoffPrompt = "Create Harbor eval tasks under evals/ using the eval-engineering skill:\n" +
	"npx skills add langchain-ai/langchain-skills --skill eval-engineering --yes\n\n" +
	"If npx isn't installed, use the skill directly from:\n" +
	"https://github.com/langchain-ai/langchain-skills/blob/main/config/skills/" +
	"eval-engineering/SKILL.md"

// EvalCodingAgentPrompt is the prompt passed to a coding agent or shown for
// the user to copy.
func EvalCodingAgentPrompt(summary *EvalInitSummary) (string, error) {
	runCommand, err := harborRunCommand(summary)
	if err != nil {
		return "", err
	}
	language := summary.Language.Label()
	return evalHandoffPrompt + "\n\n" +
		"This is a " + language + " agent. The skill's examples may be written in another " +
		"language; translate them to " + language + ". " + evalLanguageGuidance(summary.Language) + "\n" +
		"Managed Deep Agents eval reference: " + evalDocumentationURL(summary.Language) + "\n\n" +
		"To run these evals from the project root:\n" +
		runCommand + "\n", nil
}

// evalLanguageGuidance is the task environment and verifier layout for the
// project's language, so an agent following a Python-heavy skill does not
// scaffold either for the wrong runtime.
func evalLanguageGuidance(language Language) string {
	if language == Python {
		return "Base each task's `environment/Dockerfile` on `python:3.12`, and write each verifier " +
			"as `evals/<task>/tests/test_*.py` using pytest, invoked from " +
			"`evals/<task>/tests/test.sh` with `python -m pytest /tests -q`."
	}
	return "Base each task's `environment/Dockerfile` on `node:24`, and write each verifier as " +
		"`evals/<task>/tests/*.test.ts` using Node's built-in test runner, invoked from " +
		"`evals/<task>/tests/test.sh` with " +
		"`node --experimental-strip-types --test /tests/*.test.ts`."
}

func posixShellQuote(value string) string {
	plain := value != ""
	for _, char := range []byte(value) {
		alphanumeric := (char >= 'a' && char <= 'z') || (char >= 'A' && char <= 'Z') || (char >= '0' && char <= '9')
		if !alphanumeric && char != '_' && char != '-' && char != '.' {
			plain = false
		}
	}
	if plain {
		return value
	}
	return "'" + strings.ReplaceAll(value, "'", `'\''`) + "'"
}

func powershellQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}

type launchShell int

const (
	launchShellPosix launchShell = iota
	launchShellPowerShell
)

func harborRunCommand(summary *EvalInitSummary) (string, error) {
	shell := launchShellPosix
	if runtime.GOOS == "windows" {
		shell = launchShellPowerShell
	}
	return harborRunCommandForShell(summary, shell)
}

func harborRunCommandForShell(summary *EvalInitSummary, shell launchShell) (string, error) {
	// The last component of the root, whichever separator wrote it.
	projectName := summary.ProjectRoot[strings.LastIndexAny(summary.ProjectRoot, `/`+string(filepath.Separator))+1:]
	if projectName == "" || projectName == "." || projectName == ".." {
		return "", fmt.Errorf("failed to derive eval dataset name from project root %s", summary.ProjectRoot)
	}
	dataset := "mda-" + projectName + "-evals"
	envFile := ""
	if isRegularFile(filepath.Join(summary.ProjectRoot, ".env")) {
		envFile = "--env-file .env "
	}
	if shell == launchShellPowerShell {
		return "$env:HARBOR_LANGSMITH_DATASET = " + powershellQuote(dataset) + "\n" +
			"$env:PYTHONPATH = '.mda/evals/harbor-adapter'\n" +
			"uv run " + envFile + "--python 3.12 --with 'harbor[langsmith]==0.21.0' harbor run `\n" +
			"  --config evals/harbor-job.json --yes `\n" +
			"  --plugin mda_harbor.job_plugin:MDAJobPlugin `\n" +
			"  --plugin mda_harbor.langsmith_plugin:LangSmithPlugin", nil
	}
	return "HARBOR_LANGSMITH_DATASET=" + posixShellQuote(dataset) + " \\\n" +
		"PYTHONPATH=.mda/evals/harbor-adapter \\\n" +
		"uv run " + envFile + "--python 3.12 --with 'harbor[langsmith]==0.21.0' harbor run \\\n" +
		"  --config evals/harbor-job.json --yes \\\n" +
		"  --plugin mda_harbor.job_plugin:MDAJobPlugin \\\n" +
		"  --plugin mda_harbor.langsmith_plugin:LangSmithPlugin", nil
}

// ShowEvalInitialized shows the user-owned eval paths initialized in the
// project.
func ShowEvalInitialized(out io.Writer, summary *EvalInitSummary) error {
	if _, err := fmt.Fprintln(out); err != nil {
		return fmt.Errorf("failed to start eval init summary: %w", err)
	}
	colors := colorsEnabled(out)
	details := evalInitializedDetails(summary)
	logStepText(out, styled(colors, styleWhite, "Eval workspace initialized")+"\n"+
		styled(colors, styleSupporting, details[0])+"\n"+
		styled(colors, styleSupporting, details[1]))
	return nil
}

func evalInitializedDetails(summary *EvalInitSummary) [2]string {
	return [2]string{
		"dataset:   " + evalRelativePath(summary.ProjectRoot, summary.DatasetDir),
		"config:    " + evalRelativePath(summary.ProjectRoot, summary.JobConfigPath),
	}
}

// evalRelativePath is path without the project root in front, or path itself
// when it lies elsewhere.
func evalRelativePath(projectRoot, path string) string {
	if path == projectRoot {
		return ""
	}
	root := strings.TrimRight(projectRoot, string(filepath.Separator))
	if rest, ok := strings.CutPrefix(path, root+string(filepath.Separator)); ok {
		return rest
	}
	return path
}

func evalDocumentationURL(language Language) string {
	if language == Python {
		return "https://docs.langchain.com/langsmith/python/managed-deep-agents-evals"
	}
	return "https://docs.langchain.com/langsmith/javascript/managed-deep-agents-evals"
}

// ShowEvalNonInteractiveNextSteps shows eval documentation after
// non-interactive init.
func ShowEvalNonInteractiveNextSteps(out io.Writer, summary *EvalInitSummary) error {
	details := evalInitializedDetails(summary)
	return showSequenceWithAgentNote(out, []SequenceItem{
		Section("Eval workspace initialized", details[0], details[1]),
		Section("Get started", "Docs: "+evalDocumentationURL(summary.Language)),
	}, "Use a coding agent to create evals. Give it this prompt:", evalHandoffPrompt)
}
