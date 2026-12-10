package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/langchain-ai/langsmith-go/cli/internal/cache"
	"github.com/langchain-ai/langsmith-go/cli/internal/cmdutil"
	"github.com/langchain-ai/langsmith-go/cli/internal/usage"
	"github.com/spf13/cobra"
)

// setupHintEnabled is false in tests that don't exercise the hint or the
// installed-skills check, so they don't depend on the coding agent running
// them or touch the real cache.
var setupHintEnabled = true

// recordSkillsInstalled reports to LangSmith whether a coding agent that
// `langsmith setup` supports has the LangSmith skills installed, so usage can
// separate agents running without skills from agents not using them.
func recordSkillsInstalled() {
	if !setupHintEnabled {
		return
	}
	agent := usage.Agent()
	if _, ok := setupHintAgents[agent]; !ok {
		return
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	usage.SetSkillsInstalled(agentSkillsInstalled(agent, home))
}

const (
	setupHintInterval = 24 * time.Hour
	// setupHintOffEnv turns the hint off, for agents set up some other way.
	setupHintOffEnv = "LANGSMITH_NO_SETUP_HINT"
)

// setupHintAgents names the coding agents `langsmith setup` installs skills
// for, keyed by the agent usage.Agent reports.
var setupHintAgents = map[string]string{
	"claude-code": "Claude Code",
	"codex":       "Codex",
	"cursor":      "Cursor",
}

// setupHintSkippedCommands are top-level commands that never show the hint:
// setup itself, and commands about the CLI rather than LangSmith data.
var setupHintSkippedCommands = []string{"setup", "help", "completion", "report", "feedback", "auth", "update", "version"}

// showSetupHint tells a coding agent that runs the CLI without the LangSmith
// skills installed how to add them, at most once a day per agent. It writes
// one stderr line, a JSON notice under JSON output; stdout is never written.
func showSetupHint(cmd *cobra.Command, args []string) {
	if cmd == nil || !setupHintEnabled || !cmd.HasParent() {
		return
	}
	agent := usage.Agent()
	name, ok := setupHintAgents[agent]
	if !ok || skillRequested(args) || os.Getenv("CI") != "" || os.Getenv(setupHintOffEnv) != "" {
		return
	}
	if f := cmd.Flags().Lookup("yes"); f != nil && f.Changed {
		return
	}
	// Generated commands parse their own flags, so --yes is still in args.
	if cmd.DisableFlagParsing && slices.Contains(argsBeforeDashes(args), "--yes") {
		return
	}
	top := cmd
	for top.Parent().HasParent() {
		top = top.Parent()
	}
	if slices.Contains(setupHintSkippedCommands, top.Name()) {
		return
	}
	// Without a home directory the cache falls back to the shared temp dir,
	// where another local user could plant the marker path, so skip the hint.
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return
	}
	marker := filepath.Join(cache.DefaultDir(), "setup-hint-"+agent)
	if info, err := os.Stat(marker); err == nil && time.Since(info.ModTime()) < setupHintInterval {
		return
	}
	if agentSkillsInstalled(agent, home) {
		return
	}
	message := fmt.Sprintf("LangSmith skills aren't installed for %s. Run 'langsmith setup' to add them", name)
	w := cmd.ErrOrStderr()
	if flagJSON || strings.EqualFold(flagOutputFormat, "json") || cmdutil.ResolveJQ(cmd) != "" || noticesAsJSON() || (cmd.DisableFlagParsing && generatedOutputJSON(args)) {
		b, _ := json.Marshal(map[string]string{"notice": cmdutil.NoticeSetup, "message": message, "agent": agent})
		fmt.Fprintln(w, string(b))
	} else {
		fmt.Fprintf(w, "Tip: %s.\n", message)
	}
	_ = cache.Write(marker, nil)
}

// skillRequested reports whether a skill is running this command: --skill or
// LANGSMITH_SKILL was set. Generated commands parse their own flags after this
// runs, so their raw arguments are checked too.
func skillRequested(args []string) bool {
	if usage.Skill() != "" {
		return true
	}
	for _, arg := range args {
		if arg == "--" {
			break
		}
		if arg == "--"+usage.SkillFlag || strings.HasPrefix(arg, "--"+usage.SkillFlag+"=") {
			return true
		}
	}
	return false
}

// agentSkillsInstalled reports whether the LangSmith skills are installed for
// agent, for the user or in the current project, by `langsmith setup` or by
// hand. Old skill names count, since they still work.
func agentSkillsInstalled(agent, home string) bool {
	var dirs []string
	switch agent {
	case "claude-code":
		dir, _ := claudeConfigDir()
		if claudePluginListed(dir, skillsClaudePluginRef) || claudePluginListed(dir, legacySkillsClaudePluginRef) {
			return true
		}
		dirs = append(dirs, filepath.Join(dir, "skills"))
		dirs = append(dirs, projectSkillDirs(filepath.Join(".claude", "skills"))...)
	case "codex":
		dir, _ := codexHome()
		dirs = append(dirs, filepath.Join(dir, "skills"), filepath.Join(home, ".agents", "skills"))
		dirs = append(dirs, projectSkillDirs(filepath.Join(".codex", "skills"), filepath.Join(".agents", "skills"))...)
	case "cursor":
		dir, _ := cursorHome()
		dirs = append(dirs, filepath.Join(dir, "skills"))
		dirs = append(dirs, projectSkillDirs(filepath.Join(".cursor", "skills"))...)
	}
	for _, root := range dirs {
		for old, current := range legacySkillSuccessors {
			if pathExists(filepath.Join(root, current, "SKILL.md")) || pathExists(filepath.Join(root, old, "SKILL.md")) {
				return true
			}
		}
	}
	return false
}

// projectSkillDirs returns each relative skills directory in the working
// directory and every parent up to the repository root (the first directory
// holding .git), since agents run commands from anywhere in a project and look
// for project skills up to its root.
func projectSkillDirs(rels ...string) []string {
	dir, err := os.Getwd()
	if err != nil {
		return rels
	}
	var dirs []string
	for {
		for _, rel := range rels {
			dirs = append(dirs, filepath.Join(dir, rel))
		}
		parent := filepath.Dir(dir)
		if pathExists(filepath.Join(dir, ".git")) || parent == dir {
			return dirs
		}
		dir = parent
	}
}

// claudePluginListed reports whether Claude Code has ref installed for the
// user, or for a project that contains the current directory. A project-scope
// install elsewhere doesn't make the skills available here.
func claudePluginListed(claudeDir, ref string) bool {
	if claudePluginInstalled(claudeDir, ref) {
		return true
	}
	if claudeDir == "" {
		return false
	}
	data, err := os.ReadFile(filepath.Join(claudeDir, "plugins", "installed_plugins.json"))
	if err != nil {
		return false
	}
	var doc struct {
		Plugins map[string][]struct {
			ProjectPath string `json:"projectPath"`
		} `json:"plugins"`
	}
	if json.Unmarshal(data, &doc) != nil {
		return false
	}
	cwd, err := os.Getwd()
	if err != nil {
		return false
	}
	return slices.ContainsFunc(doc.Plugins[ref], func(install struct {
		ProjectPath string `json:"projectPath"`
	}) bool {
		return install.ProjectPath != "" && pathWithin(cwd, install.ProjectPath)
	})
}

// pathWithin reports whether path is dir or inside it.
func pathWithin(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// generatedOutputJSON reports whether a generated command writes JSON, given
// its raw arguments. Its --format defaults to auto, which prints JSON, so only
// an explicit other format turns JSON off.
func generatedOutputJSON(args []string) bool {
	if argsRequestJSON(args) {
		return true
	}
	format := "auto"
	args = argsBeforeDashes(args)
	for i, arg := range args {
		if value, ok := strings.CutPrefix(arg, "--format="); ok {
			format = value
		} else if arg == "--format" && i+1 < len(args) {
			format = args[i+1]
		}
	}
	return strings.EqualFold(format, "auto")
}

// argsBeforeDashes returns args up to a "--" separator.
func argsBeforeDashes(args []string) []string {
	if i := slices.Index(args, "--"); i >= 0 {
		return args[:i]
	}
	return args
}
