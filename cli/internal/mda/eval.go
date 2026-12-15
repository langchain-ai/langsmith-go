package mda

// Port of crates/mda/src/eval/mod.rs: evaluation setup and artifact
// compilation for `mda evals`.
//
// Initialization owns the user config and Harbor adapter. Compilation only
// builds the managed agent artifact under `.mda/evals/artifact/`. Neither
// makes a LangSmith request or reads a credential: the generated Harbor job
// config names environment variables for Harbor to resolve on the host when
// it runs, and never holds a value.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/google/uuid"
	"github.com/langchain-ai/langsmith-go/cli/internal/exitcode"
)

// EvalCompile compiles the project into the deterministic eval artifact
// directory and prints where it is.
func EvalCompile(ctx context.Context, options EvalCompileOptions) (*EvalCompileSummary, error) {
	out := options.Stderr
	if out == nil {
		out = os.Stderr
	}
	installation, err := InstallationFromEnv()
	if err != nil {
		return nil, err
	}
	project, err := installation.LoadProject(options.Path)
	if err != nil {
		return nil, err
	}
	if !looksLikeProjectRoot(project.Root) {
		return nil, fmt.Errorf("%s does not look like an MDA project (expected agent.ts/agent.py)", project.Root)
	}

	var modelOverride, modelName optionalString
	if options.HasModel {
		modelOverride = someString(strings.TrimSpace(options.Model))
		if modelOverride.value == "" {
			return nil, exitcode.WithCode(errors.New("eval model override must not be blank"), exitcode.Input)
		}
		modelName = modelOverride
	} else {
		model, found, err := readAgentModel(project)
		if err != nil {
			return nil, err
		}
		modelName = optionalString{model, found}
	}

	artifactRelative := generatedEvalDir + "/artifact"
	if options.ArtifactID != "" {
		artifactID, err := uuid.Parse(options.ArtifactID)
		if err != nil {
			return nil, exitcode.WithCode(fmt.Errorf("invalid eval artifact ID %s: %w", rustDebug(options.ArtifactID), err), exitcode.Input)
		}
		artifactRelative = generatedEvalDir + "/artifacts/" + artifactID.String()
	}
	bundled, err := ResolveRuntime(installation, project)
	if err != nil {
		return nil, err
	}
	if err := validateProjectDirectoryPath(project.Root, artifactRelative); err != nil {
		return nil, err
	}
	parentRelative, artifactName := filepath.Split(filepath.FromSlash(artifactRelative))
	artifactParent, err := ensureProjectDirectory(project.Root, filepath.ToSlash(parentRelative))
	if err != nil {
		return nil, err
	}
	artifactDir := filepath.Join(artifactParent, artifactName)
	compile := func(ctx context.Context, outDir, apiVersion string) (*CompileSummary, error) {
		return CompileForEval(ctx, project, outDir, bundled, apiVersion, modelOverride.value,
			CompileOptions{Stderr: out, lockfile: options.lockfile})
	}
	artifactDir, err = buildEvalArtifact(ctx, out, project, bundled, modelName, modelOverride, artifactDir, compile)
	if err != nil {
		return nil, err
	}
	manifest, err := readEvalArtifactManifest(artifactDir)
	if err != nil {
		return nil, err
	}
	artifactSHA256, ok := manifest.str("artifact_sha256")
	if !ok {
		return nil, errors.New("eval artifact manifest is missing artifact_sha256")
	}

	summary := &EvalCompileSummary{
		ArtifactDir:    artifactDir,
		ModelName:      modelName.value,
		HasModelName:   modelName.set,
		ArtifactSHA256: artifactSHA256,
	}
	if err := ShowSequence(out, evalCompileResultItems(project.Root, summary)); err != nil {
		return nil, err
	}
	return summary, nil
}

func evalCompileResultItems(projectRoot string, summary *EvalCompileSummary) []SequenceItem {
	model := "authored (dynamic)"
	if summary.HasModelName {
		model = summary.ModelName
	}
	return []SequenceItem{Section(
		"Eval artifact ready",
		evalRelativePath(projectRoot, summary.ArtifactDir),
		"Model: "+model,
		"Digest: "+summary.ArtifactSHA256,
	)}
}

// readAgentModel reads the static `model` string of the project's agent
// definition, when it has one (crates/mda/src/compile/model.rs).
func readAgentModel(project *Project) (string, bool, error) {
	path := filepath.Join(project.Root, project.AgentFile)
	source, err := os.ReadFile(path)
	if err != nil {
		return "", false, fmt.Errorf("failed to read %s: %w", path, err)
	}
	if project.Language == Python {
		return runPythonExtractor(pythonScriptModel, string(source), project.AgentFile, "the agent model")
	}
	return ExtractModelFromTypeScriptSource(string(source), project.AgentFile)
}
