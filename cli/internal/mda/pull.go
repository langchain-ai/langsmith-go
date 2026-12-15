package mda

// Port of crates/mda/src/pull.rs: `mda pull` replaces the project's local
// instructions and skills with the ones in the deployment's Context Hub repo.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"unicode"
)

// PullOptions are the user-facing options of `mda pull`.
type PullOptions struct {
	// Path is the existing Deep Agent project.
	Path string
	// Target picks the Agent Server, and so the Context Hub repo.
	Target HubTargetOptions
	// DryRun previews additions, overwrites and deletions without changing
	// files.
	DryRun bool
	// Yes replaces local instructions and skills without asking.
	Yes bool

	// Terminal asks for confirmation and receives the report.
	Terminal *Terminal
}

// RunPull runs the pull command end to end.
func RunPull(ctx context.Context, opts PullOptions) error {
	installation, err := InstallationFromEnv()
	if err != nil {
		return err
	}
	project, err := installation.LoadProject(opts.Path)
	if err != nil {
		return err
	}
	target, err := opts.Target.Resolve(ctx, opts.Path, project)
	if err != nil {
		return err
	}
	hub, err := target.Context.ContextHubClient()
	if err != nil {
		return err
	}
	snapshot, err := hub.GetDirectory(ctx, target.Name)
	if err != nil {
		return err
	}
	root := projectContextRoot(project)
	changes, err := planPull(root, snapshot.Files)
	if err != nil {
		return err
	}
	out := opts.Terminal.Stderr
	if len(changes) == 0 {
		logSuccess(out, "Local instructions and skills already match Context Hub.")
		return nil
	}
	for _, change := range changes {
		logInfo(out, change.action()+" "+change.path)
	}
	if opts.DryRun {
		return nil
	}
	if !opts.Yes {
		if !opts.Terminal.StdinIsTerminal {
			return errors.New("Pull would replace local context. Inspect with --dry-run, then pass --yes to apply.")
		}
		confirmed, err := opts.Terminal.confirm("Replace local instructions and skills with these Hub files? Local-only skills will be deleted.")
		if err != nil {
			return err
		}
		if !confirmed {
			return errCancelled
		}
	}
	if err := applyPull(root, changes); err != nil {
		return err
	}
	logSuccess(out, fmt.Sprintf("Pulled instructions and skills from '%s'.", target.Name))
	return nil
}

// pullChange is one local file pull would add, overwrite or delete.
type pullChange struct {
	path string
	// before is the local content; nil when the file does not exist.
	before []byte
	// after is the Hub content; nil when the Hub has no such file.
	after *string
	// existed distinguishes an empty local file from a missing one.
	existed bool
}

func (c pullChange) action() string {
	switch {
	case !c.existed:
		return "Add"
	case c.after == nil:
		return "Delete"
	}
	return "Overwrite"
}

func validatePullPath(p string) error {
	if p != InstructionsFile && !strings.HasPrefix(p, SkillsDir+"/") {
		return fmt.Errorf("Not a pull-owned path: %q", p)
	}
	for _, part := range strings.Split(p, "/") {
		unsafe := part == "" || part == "." || part == ".." ||
			strings.ContainsFunc(part, func(r rune) bool { return unicode.IsControl(r) || r == '\\' || r == ':' })
		if unsafe {
			return fmt.Errorf("Unsafe Context Hub path: %q", p)
		}
	}
	return nil
}

// checkedPullPath maps a Hub path to its local file, refusing symlinks and
// anything that is not a plain file under plain directories.
func checkedPullPath(root, p string) (string, error) {
	if err := validatePullPath(p); err != nil {
		return "", err
	}
	target := root
	parts := strings.Split(p, "/")
	for index, part := range parts {
		target = filepath.Join(target, part)
		info, err := os.Lstat(target)
		switch {
		case err == nil:
			last := index+1 == len(parts)
			if info.Mode()&fs.ModeSymlink != 0 || (!last && !info.IsDir()) || (last && !info.Mode().IsRegular()) {
				return "", fmt.Errorf("Refusing symlink or incompatible local path: %s", target)
			}
		case errors.Is(err, fs.ErrNotExist):
		default:
			return "", fmt.Errorf("could not inspect local context path: %w", err)
		}
	}
	return target, nil
}

func readLocalPull(root, p string) (content []byte, existed bool, err error) {
	target, err := checkedPullPath(root, p)
	if err != nil {
		return nil, false, err
	}
	content, err = os.ReadFile(target)
	switch {
	case err == nil:
		return content, true, nil
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	}
	return nil, false, fmt.Errorf("could not read local context: %w", err)
}

// planPull compares the Hub's instructions and skills with the local ones.
func planPull(root string, remote map[string]any) ([]pullChange, error) {
	desired := map[string]*string{}
	remotePaths := make([]string, 0, len(remote))
	for p := range remote {
		remotePaths = append(remotePaths, p)
	}
	slices.Sort(remotePaths)
	for _, p := range remotePaths {
		if p != InstructionsFile && !strings.HasPrefix(p, SkillsDir+"/") {
			continue
		}
		if err := validatePullPath(p); err != nil {
			return nil, err
		}
		entry, _ := remote[p].(map[string]any)
		if kind, _ := entry["type"].(string); kind != "file" {
			return nil, fmt.Errorf("Context Hub path is not a text file: %q", p)
		}
		text, ok := entry["content"].(string)
		if !ok {
			return nil, fmt.Errorf("Context Hub file has no text content: %q", p)
		}
		desired[p] = &text
	}
	if _, ok := desired[InstructionsFile]; !ok {
		return nil, errors.New("Remote instructions.md is missing; no local files were changed. Check the Agent Server name and workspace.")
	}

	skills := filepath.Join(root, SkillsDir)
	info, err := os.Lstat(skills)
	switch {
	case err == nil:
		if !info.IsDir() || info.Mode()&fs.ModeSymlink != 0 {
			return nil, errors.New("Local skills must be a directory, not a symlink or file")
		}
		// Deploy never uploads OS junk or bytecode, so it is not "local-only".
		err := filepath.WalkDir(skills, func(entryPath string, entry fs.DirEntry, err error) error {
			if err != nil {
				return fmt.Errorf("could not inspect local skills: %w", err)
			}
			if entry.IsDir() {
				if isJunkDir(entryPath) {
					return filepath.SkipDir
				}
				return nil
			}
			if isJunkFile(entryPath) {
				return nil
			}
			rel, err := filepath.Rel(root, entryPath)
			if err != nil {
				return err
			}
			p := filepath.ToSlash(rel)
			if _, err := checkedPullPath(root, p); err != nil {
				return err
			}
			if _, ok := desired[p]; !ok {
				desired[p] = nil
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	case errors.Is(err, fs.ErrNotExist):
	default:
		return nil, fmt.Errorf("could not inspect local skills directory: %w", err)
	}

	paths := make([]string, 0, len(desired))
	for p := range desired {
		paths = append(paths, p)
	}
	slices.Sort(paths)
	for _, p := range paths {
		for parent := path.Dir(p); parent != "." && parent != "/"; parent = path.Dir(parent) {
			if after, ok := desired[parent]; ok && after != nil {
				return nil, fmt.Errorf("Conflicting remote file and directory: %q", p)
			}
		}
	}

	var changes []pullChange
	for _, p := range paths {
		after := desired[p]
		before, existed, err := readLocalPull(root, p)
		if err != nil {
			return nil, err
		}
		same := existed == (after != nil) && (after == nil || bytes.Equal(before, []byte(*after)))
		if !same {
			changes = append(changes, pullChange{path: p, before: before, after: after, existed: existed})
		}
	}
	return changes, nil
}

// applyPull writes the planned changes, after checking that nothing changed
// locally since they were planned.
func applyPull(root string, changes []pullChange) error {
	for _, change := range changes {
		before, existed, err := readLocalPull(root, change.path)
		if err != nil {
			return err
		}
		if existed != change.existed || !bytes.Equal(before, change.before) {
			return errors.New("Local context changed during pull; rerun to review the new changes.")
		}
	}
	for _, change := range changes {
		target, err := checkedPullPath(root, change.path)
		if err != nil {
			return err
		}
		if change.after == nil {
			if err := os.Remove(target); err != nil {
				return err
			}
			continue
		}
		if err := writePulledFile(target, *change.after); err != nil {
			return fmt.Errorf("could not write %s: %w", change.path, err)
		}
	}
	return nil
}

// writePulledFile replaces target through a new temporary file next to it, so
// an interrupted pull never leaves a half-written file.
func writePulledFile(target, text string) error {
	parent := filepath.Dir(target)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return err
	}
	suffix := make([]byte, 16)
	if _, err := rand.Read(suffix); err != nil {
		return err
	}
	temp := filepath.Join(parent, ".mda-pull-"+hex.EncodeToString(suffix))
	file, err := os.OpenFile(temp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return err
	}
	_, err = io.WriteString(file, text)
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(temp, target)
	}
	if err != nil {
		_ = os.Remove(temp)
	}
	return err
}
