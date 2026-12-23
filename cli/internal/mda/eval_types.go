package mda

// Port of crates/mda/src/eval/types.rs: shared types and constants for
// `mda evals`.

import (
	"context"
	_ "embed" // the Harbor adapter files below
	"io"
)

const (
	evalDatasetDir   = "evals"
	generatedEvalDir = ".mda/evals"
	// evalArtifactFormat is bumped when the eval artifact layout or compile
	// contract changes, so cached builds invalidate.
	evalArtifactFormat = "harbor-v10"
)

// The Harbor host adapter, embedded so an install works without a separately
// published `mda-harbor` package. The files are the Rust crate's
// (crates/mda/harbor/mda_harbor), byte for byte.
var (
	//go:embed eval_harbor/mda_harbor/__init__.py.txt
	harborAdapterInit string
	//go:embed eval_harbor/mda_harbor/agent.py.txt
	harborAdapterAgent string
	//go:embed eval_harbor/mda_harbor/job_plugin.py.txt
	harborJobPlugin string
	//go:embed eval_harbor/mda_harbor/langsmith_plugin.py.txt
	harborLangsmithPlugin string
	//go:embed eval_harbor/mda_harbor/runners/node_runner.mjs.txt
	harborNodeRunner string
	//go:embed eval_harbor/mda_harbor/runners/python_runner.py.txt
	harborPythonRunner string
)

// EvalInitOptions are the inputs of `mda evals init`.
type EvalInitOptions struct {
	// Path is the project root (e.g. `./myAgent` or `.`).
	Path string
	// Executable is the CLI binary recorded for the Harbor job plugin to call
	// back; the running one when empty.
	Executable string
}

// EvalInitSummary is what `mda evals init` set up.
type EvalInitSummary struct {
	ProjectRoot   string
	Language      Language
	DatasetDir    string
	JobConfigPath string
}

// EvalCompileOptions are the inputs of `mda evals compile`.
type EvalCompileOptions struct {
	// Path is the project root (e.g. `./myAgent` or `.`).
	Path string
	// Model is the explicit model override recorded in the artifact manifest,
	// when HasModel.
	Model    string
	HasModel bool
	// ArtifactID is the Harbor job UUID selecting an isolated generated
	// artifact; "" compiles into the shared one.
	ArtifactID string
	// Stderr receives progress and the result; os.Stderr when nil.
	Stderr io.Writer
	// lockfile replaces `npm install --package-lock-only` in tests.
	lockfile lockfileGenerator
}

// EvalCompileSummary is the artifact `mda evals compile` produced.
type EvalCompileSummary struct {
	ArtifactDir string
	// ModelName is the model the artifact runs, when HasModelName: the
	// override, else the authored static model. An authored dynamic model has
	// none.
	ModelName      string
	HasModelName   bool
	ArtifactSHA256 string
}

// evalCompileFunc compiles the project into an eval artifact's project
// directory, for the given langgraph-api version.
type evalCompileFunc func(ctx context.Context, outDir, apiVersion string) (*CompileSummary, error)
