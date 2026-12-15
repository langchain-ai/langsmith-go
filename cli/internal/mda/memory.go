package mda

// Port of crates/mda/src/memory.rs: `mda memory upload` adds a folder of text
// files to a deployed agent's memory (memories/agent/ in its Context Hub repo).

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"unicode/utf8"
)

// agentMemoryDir is where the runtime mounts deployment-shared memory.
const agentMemoryDir = "memories/agent"

// MemoryUploadOptions are the user-facing options of `mda memory upload`.
type MemoryUploadOptions struct {
	// Folder holds the files that become memories/agent/<path>.
	Folder string
	// Path is the Deep Agent project.
	Path string
	// Target picks the Agent Server, and so the Context Hub repo.
	Target HubTargetOptions
	// DryRun lists what would upload and what would be skipped, without
	// writing.
	DryRun bool

	// Terminal receives the report.
	Terminal *Terminal
}

// RunMemoryUpload runs the memory upload command end to end.
func RunMemoryUpload(ctx context.Context, opts MemoryUploadOptions) error {
	local, err := readMemoryFolder(opts.Folder)
	if err != nil {
		return err
	}
	installation, err := InstallationFromEnv()
	if err != nil {
		return err
	}
	project, err := installation.LoadProject(opts.Path)
	if err != nil {
		return err
	}
	if err := requireAgentMemory(project); err != nil {
		return err
	}
	target, err := opts.Target.Resolve(ctx, opts.Path, project)
	if err != nil {
		return err
	}
	name := target.Name
	client, err := target.Context.Client()
	if err != nil {
		return err
	}
	if _, found, err := FindTargetDeployment(ctx, client, name, target.Agent); err != nil {
		return err
	} else if !found {
		return fmt.Errorf("No Agent Server named '%s' yet. Run `mda deploy` first.", name)
	}
	hub, err := target.Context.ContextHubClient()
	if err != nil {
		return err
	}
	ownership, err := hub.RepoOwnership(ctx, name)
	if err != nil {
		return err
	}
	if err := requireDeployedRepo(ownership, name); err != nil {
		return err
	}
	snapshot, err := hub.GetDirectory(ctx, name)
	if err != nil {
		return err
	}
	files, skipped := planMemoryUpload(local, snapshot.Files)
	out := opts.Terminal.Stderr
	for _, path := range slices.Sorted(maps.Keys(files)) {
		logInfo(out, "Upload "+path)
	}
	for _, path := range skipped {
		logInfo(out, "Skip "+path+" (memory already has it)")
	}
	if len(files) == 0 {
		logSuccess(out, fmt.Sprintf("'%s' already has every file in this folder.", name))
		return nil
	}
	if opts.DryRun {
		return nil
	}
	if err := hub.CreateDirectoryCommit(ctx, name, snapshot.CommitHash, files, "the upload", "mda memory upload"); err != nil {
		return err
	}
	logSuccess(out, fmt.Sprintf("Uploaded %d memory file(s) to '%s'.", len(files), name))
	return nil
}

// requireAgentMemory fails unless the project turns on agent memory: the
// runtime mounts memories/agent/ only then, so files uploaded without it would
// never reach the agent.
func requireAgentMemory(project *Project) error {
	decision, err := ResolveMemory(project)
	if err != nil {
		return err
	}
	if decision.AgentEnabled() {
		return nil
	}
	return fmt.Errorf(
		"This project doesn't turn on agent memory, so the agent would never read uploaded files. "+
			"Add memory.%s with `%s`, run `mda deploy`, then upload again.",
		project.Language.Extension(), declareMemorySnippet(project.Language))
}

// requireDeployedRepo writes only into a repo `mda deploy` created, as deploy
// does: a same-name repo something else made is someone else's data.
func requireDeployedRepo(ownership RepoOwnership, name string) error {
	switch ownership {
	case RepoManagedDeepAgent:
		return nil
	case RepoMissing:
		return fmt.Errorf("Agent Server '%s' has no Context Hub repo yet. Run `mda deploy` first.", name)
	}
	return fmt.Errorf("Context Hub repo '%s' was not created by Managed Deep Agents, so memory upload won't write to it.", name)
}

// readMemoryFolder reads the text files under folder, keyed by their
// /-separated path inside it. It skips what deploy never uploads (OS junk,
// bytecode).
func readMemoryFolder(folder string) (map[string]string, error) {
	info, err := os.Lstat(folder)
	if err != nil {
		return nil, fmt.Errorf("could not read %s: %w", folder, err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s must be a folder, not a file or symlink", folder)
	}
	files := map[string]string{}
	err = filepath.WalkDir(folder, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return fmt.Errorf("could not read %s: %w", folder, err)
		}
		if entry.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("refusing to upload symlink %s", path)
		}
		if entry.IsDir() {
			if isJunkDir(path) {
				return fs.SkipDir
			}
			return nil
		}
		if isJunkFile(path) {
			return nil
		}
		rel, err := filepath.Rel(folder, path)
		if err != nil {
			return err
		}
		content, err := os.ReadFile(path)
		if err == nil && !utf8.Valid(content) {
			err = errors.New("stream did not contain valid UTF-8")
		}
		if err != nil {
			return fmt.Errorf("could not read %s as UTF-8 text; memory holds text files only: %w", path, err)
		}
		files[filepath.ToSlash(rel)] = string(content)
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return nil, fmt.Errorf("%s has no files to upload", folder)
	}
	return files, nil
}

// planMemoryUpload returns the commit's files (memories/agent/<path>) and the
// paths skipped because the repo already has them; the agent may have edited
// those since deploy.
func planMemoryUpload(local map[string]string, remote map[string]any) (files map[string]any, skipped []string) {
	files = map[string]any{}
	for _, rel := range slices.Sorted(maps.Keys(local)) {
		path := agentMemoryDir + "/" + rel
		if _, exists := remote[path]; exists {
			skipped = append(skipped, path)
			continue
		}
		files[path] = map[string]any{"type": "file", "content": local[rel]}
	}
	return files, skipped
}
