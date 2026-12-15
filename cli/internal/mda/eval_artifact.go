package mda

// Port of crates/mda/src/eval/artifact.rs: eval artifact compilation and
// manifest helpers.

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"time"
)

const (
	evalManifestSchema = "mda.eval-artifact/v2"
	evalManifestFile   = "mda-eval-manifest.json"
	evalArchiveFile    = "project.tar.gz"
)

type evalArtifactInputs struct {
	langgraphAPIVersion string
	// pythonVersion is the resolved Python runtime for the build, for Python
	// projects only. Kept here so the manifest cannot claim a different
	// interpreter than the one `langgraph.json` pins.
	pythonVersion  optionalString
	sourceRevision optionalString
	dirty          bool
	// runtimeVersion is the bundled runtime's package version.
	runtimeVersion string
}

func resolveEvalArtifactInputs(ctx context.Context, project *Project, runtimeVersion string) (evalArtifactInputs, error) {
	apiVersion, err := ResolvedLanggraphAPIVersion()
	if err != nil {
		return evalArtifactInputs{}, err
	}
	inputs := evalArtifactInputs{langgraphAPIVersion: apiVersion, runtimeVersion: runtimeVersion, dirty: true}
	// TypeScript evals ignore the Python runtime, so its configuration is not
	// read or validated for them.
	if project.Language == Python {
		python, err := resolvedPythonVersion(project.Root)
		if err != nil {
			return evalArtifactInputs{}, err
		}
		inputs.pythonVersion = someString(python.version)
	}
	if revision, err := gitRevision(ctx, project.Root); err == nil {
		inputs.sourceRevision = someString(revision)
	}
	if dirty, err := gitDirty(ctx, project.Root); err == nil {
		inputs.dirty = dirty
	}
	return inputs, nil
}

func optionalJSON(value optionalString) any {
	if !value.set {
		return nil
	}
	return value.value
}

func expectedEvalManifest(project *Project, artifactSHA256, projectTreeHash, graph string, modelName, modelOverride optionalString, inputs evalArtifactInputs) *OrderedObject {
	manifest := NewOrderedObject()
	manifest.Set("schema_version", evalManifestSchema)
	manifest.Set("artifact_sha256", artifactSHA256)
	manifest.Set("project_tree_hash", projectTreeHash)
	if project.Language == Python {
		manifest.Set("language", "python")
		manifest.Set("node_version", nil)
		manifest.Set("python_version", optionalJSON(inputs.pythonVersion))
	} else {
		manifest.Set("language", "typescript")
		manifest.Set("node_version", "22")
		manifest.Set("python_version", nil)
	}
	manifest.Set("graph", graph)
	manifest.Set("adapter_protocol_version", 1)
	manifest.Set("model_name", optionalJSON(modelName))
	manifest.Set("model_override", optionalJSON(modelOverride))
	manifest.Set("langgraph_api_version", inputs.langgraphAPIVersion)
	manifest.Set("source_revision", optionalJSON(inputs.sourceRevision))
	manifest.Set("dirty", inputs.dirty)
	manifest.Set("runtime_version", inputs.runtimeVersion)
	return manifest
}

// buildEvalArtifact compiles the managed agent into a stable eval artifact at
// artifactDir (`.mda/evals/artifact/`), reusing the one already there when
// nothing it was built from has changed.
func buildEvalArtifact(ctx context.Context, out io.Writer, project *Project, bundled Runtime, modelName, modelOverride optionalString, artifactDir string, compile evalCompileFunc) (string, error) {
	inputs, err := resolveEvalArtifactInputs(ctx, project, bundled.Version)
	if err != nil {
		return "", err
	}
	digest, err := projectDigest(project, projectDigestInputs{
		modelOverride:       modelOverride,
		runtimeSource:       bundled.Source,
		runtimeVersion:      bundled.Version,
		langgraphAPIVersion: inputs.langgraphAPIVersion,
		pythonVersion:       inputs.pythonVersion,
		sourceRevision:      inputs.sourceRevision,
		dirty:               inputs.dirty,
	})
	if err != nil {
		return "", err
	}
	projectDir := filepath.Join(artifactDir, "project")
	manifestPath := filepath.Join(artifactDir, evalManifestFile)

	artifactExists := false
	info, err := os.Lstat(artifactDir)
	switch {
	case errors.Is(err, fs.ErrNotExist):
	case err != nil:
		return "", fmt.Errorf("failed to inspect %s: %w", artifactDir, err)
	case info.Mode()&fs.ModeSymlink != 0:
		return "", fmt.Errorf("eval artifact path must not be a symlink: %s", artifactDir)
	case info.IsDir():
		current, err := evalCacheIsCurrent(project, artifactDir, digest, modelName, modelOverride, inputs)
		if err != nil {
			return "", err
		}
		if current {
			logInfo(out, fmt.Sprintf("Using cached eval artifact (%s)", digest))
			return artifactDir, nil
		}
		artifactExists = true
	default:
		return "", fmt.Errorf("eval artifact path is not a directory: %s", artifactDir)
	}

	if artifactExists {
		if err := os.RemoveAll(artifactDir); err != nil {
			return "", fmt.Errorf("failed to clear %s: %w", artifactDir, err)
		}
	}
	if err := os.Mkdir(artifactDir, 0o755); err != nil {
		return "", fmt.Errorf("failed to create %s: %w", artifactDir, err)
	}
	summary, err := compile(ctx, projectDir, inputs.langgraphAPIVersion)
	if err != nil {
		logStepFailed(out, "Eval artifact compile failed")
		return "", err
	}
	projectTreeHash, err := treeDigest(projectDir)
	if err != nil {
		return "", err
	}

	manifest, err := serdeJSONPretty(expectedEvalManifest(project, digest, projectTreeHash, summary.AssistantID, modelName, modelOverride, inputs))
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(manifestPath, []byte(manifest+"\n"), 0o644); err != nil {
		return "", err
	}
	if err := writeEvalArchive(filepath.Join(artifactDir, evalArchiveFile), projectDir); err != nil {
		return "", err
	}
	logStep(out, fmt.Sprintf("Compiled eval artifact (%s, graph `%s`)", digest, summary.AssistantID))
	return artifactDir, nil
}

// writeEvalArchive writes projectDir as a gzipped tarball under `project/`:
// an entry for every directory and file, symlinks followed, each directory's
// entries in name order.
func writeEvalArchive(archivePath, projectDir string) (err error) {
	file, err := os.Create(archivePath)
	if err != nil {
		return err
	}
	defer func() {
		if closeErr := file.Close(); err == nil {
			err = closeErr
		}
	}()
	encoder := gzip.NewWriter(file)
	builder := tar.NewWriter(encoder)
	if err := appendEvalArchiveDir(builder, projectDir, "project"); err != nil {
		return fmt.Errorf("failed to write eval artifact tar archive: %w", err)
	}
	if err := builder.Close(); err != nil {
		return fmt.Errorf("failed to finish eval artifact tar archive: %w", err)
	}
	if err := encoder.Close(); err != nil {
		return fmt.Errorf("failed to finish eval artifact gzip stream: %w", err)
	}
	return nil
}

func appendEvalArchiveDir(builder *tar.Writer, dir, name string) error {
	info, err := os.Stat(dir)
	if err != nil {
		return err
	}
	header, err := tar.FileInfoHeader(info, "")
	if err != nil {
		return err
	}
	header.Name = name
	header.Format = tar.FormatGNU
	header.Mode = evalArchiveDirMode(info.Mode())
	header.ModTime = header.ModTime.Truncate(time.Second)
	header.AccessTime, header.ChangeTime = time.Time{}, time.Time{}
	header.Uname, header.Gname = "", ""
	if err := builder.WriteHeader(header); err != nil {
		return err
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		path := filepath.Join(dir, entry.Name())
		entryName := name + "/" + entry.Name()
		target, err := os.Stat(path)
		if err != nil {
			return err
		}
		if target.IsDir() {
			err = appendEvalArchiveDir(builder, path, entryName)
		} else {
			err = appendArchiveFile(builder, path, entryName)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// evalArchiveDirMode is the mode field of a directory's header: on Unix the
// whole st_mode, type bits included; on Windows 0755, or 0555 when read-only.
func evalArchiveDirMode(mode fs.FileMode) int64 {
	if runtime.GOOS == "windows" {
		if mode.Perm()&0o200 == 0 {
			return 0o555
		}
		return 0o755
	}
	return int64(unixStMode(mode))
}

func evalCacheIsCurrent(project *Project, artifactDir, digest string, modelName, modelOverride optionalString, inputs evalArtifactInputs) (bool, error) {
	projectDir := filepath.Join(artifactDir, "project")
	manifestPath := filepath.Join(artifactDir, evalManifestFile)
	if ok, err := isRealDirectory(projectDir); err != nil || !ok {
		return false, err
	}
	for _, path := range []string{
		filepath.Join(projectDir, buildMarker),
		filepath.Join(projectDir, "langgraph.json"),
		filepath.Join(artifactDir, evalArchiveFile),
		manifestPath,
	} {
		if ok, err := isRealRegularFile(path); err != nil || !ok {
			return false, err
		}
	}

	if ok, err := HasCurrentBuildMarker(projectDir); err != nil || !ok {
		return false, err
	}

	manifestBytes, err := os.ReadFile(manifestPath)
	if err != nil {
		return false, fmt.Errorf("failed to read %s: %w", manifestPath, err)
	}
	manifest, err := parseSerdeJSON(string(manifestBytes))
	if err != nil {
		return false, nil
	}
	projectTreeHash, err := treeDigest(projectDir)
	if err != nil {
		return false, err
	}
	assistantID, err := AgentAssistantID(project)
	if err != nil {
		return false, err
	}
	expected := expectedEvalManifest(project, digest, projectTreeHash, assistantID, modelName, modelOverride, inputs)
	if !evalJSONEqual(manifest, expected) {
		return false, nil
	}

	if ok, err := evalLanggraphIsCurrent(project, projectDir, assistantID); err != nil || !ok {
		return false, err
	}
	return evalArchiveIsCurrent(artifactDir)
}

// evalJSONEqual compares two JSON values as serde_json's Value does: objects
// by their entries whatever the order, numbers by kind and value.
func evalJSONEqual(a, b any) bool {
	number := func(value any) (string, bool) {
		switch typed := value.(type) {
		case json.Number:
			return serdeJSONNumber(typed), true
		case int:
			return strconv.Itoa(typed), true
		case uint64:
			return strconv.FormatUint(typed, 10), true
		case float64:
			return serdeJSONFloat(typed), true
		}
		return "", false
	}
	if left, ok := number(a); ok {
		right, ok := number(b)
		return ok && left == right
	}
	switch left := a.(type) {
	case nil:
		return b == nil
	case bool:
		right, ok := b.(bool)
		return ok && left == right
	case string:
		right, ok := b.(string)
		return ok && left == right
	case []any:
		right, ok := b.([]any)
		if !ok || len(left) != len(right) {
			return false
		}
		for index := range left {
			if !evalJSONEqual(left[index], right[index]) {
				return false
			}
		}
		return true
	case *OrderedObject:
		right, ok := b.(*OrderedObject)
		if !ok || left.Len() != right.Len() {
			return false
		}
		for _, key := range left.keys {
			other, ok := right.values[key]
			if !ok || !evalJSONEqual(left.values[key], other) {
				return false
			}
		}
		return true
	}
	return false
}

func evalLanggraphIsCurrent(project *Project, projectDir, assistantID string) (bool, error) {
	path := filepath.Join(projectDir, "langgraph.json")
	contents, err := os.ReadFile(path)
	if err != nil {
		return false, fmt.Errorf("failed to read %s: %w", path, err)
	}
	langgraph, err := parseSerdeJSON(string(contents))
	if err != nil {
		return false, nil
	}
	root, ok := langgraph.(*OrderedObject)
	if !ok {
		return false, nil
	}
	graphs, ok := root.object("graphs")
	if !ok {
		return false, nil
	}
	graph, ok := graphs.str(assistantID)
	return ok && graph == EvalGraphExport(project.Language), nil
}

// evalArchiveIsCurrent reports whether the artifact's archive reads to its
// end and holds the compiled langgraph.json.
func evalArchiveIsCurrent(artifactDir string) (bool, error) {
	path := filepath.Join(artifactDir, evalArchiveFile)
	file, err := os.Open(path)
	if err != nil {
		return false, fmt.Errorf("failed to open %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	decoder, err := gzip.NewReader(file)
	if err != nil {
		return false, nil
	}
	archive := tar.NewReader(decoder)
	containsLanggraph := false
	for {
		header, err := archive.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return false, nil
		}
		if header.Name == "project/langgraph.json" {
			containsLanggraph = true
		}
		if _, err := io.Copy(io.Discard, archive); err != nil {
			return false, nil
		}
	}
	if _, err := io.Copy(io.Discard, decoder); err != nil {
		return false, nil
	}
	return containsLanggraph, nil
}

func isRealDirectory(path string) (bool, error) {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("failed to inspect %s: %w", path, err)
	}
	return info.IsDir(), nil
}

func isRealRegularFile(path string) (bool, error) {
	info, err := os.Lstat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return false, nil
	case err != nil:
		return false, fmt.Errorf("failed to inspect %s: %w", path, err)
	}
	return info.Mode().IsRegular(), nil
}

func readEvalArtifactManifest(artifactDir string) (*OrderedObject, error) {
	manifestPath := filepath.Join(artifactDir, evalManifestFile)
	contents, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read %s: %w", manifestPath, err)
	}
	manifest, err := parseSerdeJSON(string(contents))
	if err != nil {
		return nil, fmt.Errorf("invalid eval manifest at %s: %w", manifestPath, err)
	}
	object, ok := manifest.(*OrderedObject)
	if !ok {
		// Any JSON document parses in the Rust CLI; one that is not an object
		// then has no artifact_sha256 to read.
		return NewOrderedObject(), nil
	}
	return object, nil
}
