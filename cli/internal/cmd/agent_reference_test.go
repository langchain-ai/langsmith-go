package cmd

import (
	"bytes"
	"github.com/spf13/cobra"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// agentReferencePath is the committed output of `langsmith docs agents`.
var agentReferencePath = filepath.Join("..", "..", "docs", "agent-reference.md")

func TestAgentReferenceIsCurrent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the committed reference describes the non-Windows build; some commands describe themselves differently on Windows")
	}
	var got bytes.Buffer
	require.NoError(t, writeAgentReference(&got, NewRootCmd("dev", "dev")))

	want, err := os.ReadFile(agentReferencePath)
	require.NoError(t, err)
	if !bytes.Equal(got.Bytes(), want) {
		gotLines, wantLines := strings.Split(got.String(), "\n"), strings.Split(string(want), "\n")
		line := 0
		for line < len(gotLines) && line < len(wantLines) && gotLines[line] == wantLines[line] {
			line++
		}
		t.Fatalf("docs/agent-reference.md is out of date with the command tree from line %d; run `make agent-docs` in the CLI module and commit the result", line+1)
	}
}

// `docs agents --index` prints the basics and a topic list, so an agent reads
// only the section it needs; with no topic it prints the whole reference.
func TestDocsAgentsTopics(t *testing.T) {
	run := func(args ...string) (string, error) {
		root := NewRootCmd("dev", "dev")
		var out bytes.Buffer
		root.SetOut(&out)
		root.SetErr(&bytes.Buffer{})
		root.SetArgs(append([]string{"docs", "agents"}, args...))
		err := root.Execute()
		return out.String(), err
	}

	full, err := run()
	require.NoError(t, err)
	require.Contains(t, full, "## All commands")
	index, err := run("--index")
	require.NoError(t, err)
	require.Contains(t, index, "## Basics")
	require.Contains(t, index, "## Topics")
	require.Contains(t, index, "`annotation-queues` (Annotation queues)")
	require.NotContains(t, index, "## All commands")
	require.Less(t, len(index), len(full)/4)

	queues, err := run("annotation-queues")
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(queues, "## Annotation queues\n"), queues)
	require.Contains(t, full, queues)

	commands, err := run("all-commands")
	require.NoError(t, err)
	require.True(t, strings.HasPrefix(commands, "## All commands\n"), commands)

	_, err = run("no-such-topic")
	require.ErrorContains(t, err, "topics: find-traces-and-runs")
	_, err = run("feedback", "--index")
	require.Error(t, err)
}

func TestAgentReferenceChecksExamples(t *testing.T) {
	root := NewRootCmd("dev", "dev")
	for _, tc := range []struct {
		example string
		valid   bool
	}{
		{"langsmith traces list --project p --limit 5 --format json", true},
		{"langsmith traces list -n 5 --jq '.[].id'", true},
		{"langsmith feedback get --feedback-id f", true},
		{"langsmith datasets delete my-dataset --yes", true},
		{"langsmith feedback delete --feedback-id f --yes", true},
		{"langsmith traces list --no-such-flag", false},
		{"langsmith traces fetch abc", false},
		{"langsmith traces", false},
		{"langsmith feedback get --run-id r", false},
		{"langsmith traces list --api-key k", false},
		{"langsmith api sessions?limit=5", true},
		{"langsmith traces setup claude --yes", true},
		{"langsmith projects delete my-project --yes", false},
		{"langsmith sandboxes delete my-box --yes", true},
		{"langsmith sandboxes stop my-box --yes", false},
	} {
		err := checkExample(root, tc.example)
		if tc.valid {
			require.NoError(t, err, tc.example)
		} else {
			require.Error(t, err, tc.example)
		}
	}

	// Every command the root help names must exist with the flags it shows.
	var checked int
	for _, line := range strings.Split(root.Long, "\n") {
		if ex := strings.TrimSpace(line); strings.HasPrefix(ex, "langsmith ") {
			require.NoError(t, checkExample(root, ex), "root help: %s", ex)
			checked++
		}
	}
	require.NotZero(t, checked, "root help names no commands")
}

// Every `langsmith ...` command a help text or example names must exist under
// its canonical name, with the flags it shows, so help never points at a
// renamed command or an alias.
func TestHelpTextNamesRealCommands(t *testing.T) {
	root := NewRootCmd("dev", "dev")
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if c.Hidden || c.Name() == "completion" {
			return
		}
		for _, text := range []string{c.Short, c.Long, c.Example} {
			for _, err := range checkInlineCommands(root, c.CommandPath(), text) {
				t.Error(err)
			}
			for _, ex := range helpExamples(text) {
				if err := checkExample(root, ex); err != nil {
					t.Errorf("%s: %v", c.CommandPath(), err)
				}
			}
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}

// helpExamples returns the langsmith commands written one per line in text,
// without a leading "$ ", a trailing comment, or a shell redirect, and with
// each command of a pipeline on its own. Lines that continue onto the next
// one, and those that pass global flags before the command, are skipped.
func helpExamples(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimPrefix(strings.TrimSpace(line), "$ ")
		if before, _, ok := strings.Cut(line, " #"); ok {
			line = before
		}
		if strings.HasSuffix(line, `\`) {
			continue
		}
		for _, part := range strings.Split(line, " | ") {
			part = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(part), "xargs "))
			if before, _, ok := strings.Cut(part, " > "); ok {
				part = before
			}
			words := strings.Fields(part)
			if len(words) < 2 || words[0] != "langsmith" || strings.HasPrefix(words[1], "-") || strings.Contains(part, "<command>") {
				continue
			}
			out = append(out, part)
		}
	}
	return out
}
