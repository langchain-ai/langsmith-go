package mda

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// What `mda evals init` prints where stderr is not a terminal, from the Rust
// CLI.
func TestEvalNonInteractiveNextStepsRenderAsTheRustCLIRendersThem(t *testing.T) {
	rendered, err := renderSequenceWithAgentNote([]SequenceItem{
		Section("Eval workspace initialized", "dataset:   evals", "config:    evals/harbor-job.json"),
		Section("Get started", "Docs: "+evalDocumentationURL(TypeScript)),
	}, "Use a coding agent to create evals. Give it this prompt:", evalHandoffPrompt, false, defaultTerminalWidth)
	if err != nil {
		t.Fatal(err)
	}
	want := "\n◇  Eval workspace initialized\n│  dataset:   evals\n│  config:    evals/harbor-job.json\n│  \n" +
		"◇  Get started\n│  Docs: https://docs.langchain.com/langsmith/javascript/managed-deep-agents-evals\n│  \n" +
		"├  Use a coding agent to create evals. Give it this prompt: ──────────────────╮\n" +
		"│                                                                             │\n" +
		"│  Create Harbor eval tasks under evals/ using the eval-engineering skill:    │\n" +
		"│  npx skills add langchain-ai/langchain-skills --skill eval-engineering      │\n" +
		"│  --yes                                                                      │\n" +
		"│                                                                             │\n" +
		"│  If npx isn't installed, use the skill directly from:                       │\n" +
		"│  https://github.com/langchain-ai/langchain-skills/blob/main/config/skills/  │\n" +
		"│  eval-engineering/SKILL.md                                                  │\n" +
		"└─────────────────────────────────────────────────────────────────────────────╯\n\n"
	if rendered != want {
		t.Errorf("rendered:\n%s\nwant:\n%s", rendered, want)
	}
}

func TestEvalInitializedDetailsAreRelativeToTheProject(t *testing.T) {
	root := filepath.Join(t.TempDir(), "research-agent")
	details := evalInitializedDetails(evalTestInitSummary(root))
	want := [2]string{"dataset:   evals", "config:    " + filepath.Join("evals", "harbor-job.json")}
	if details != want {
		t.Fatalf("details = %q, want %q", details, want)
	}
	if got := evalRelativePath(root, filepath.Join(t.TempDir(), "elsewhere")); !filepath.IsAbs(got) {
		t.Errorf("a path outside the project was shortened to %q", got)
	}
}

func TestAgentNoteSequenceRejectsEmptyContent(t *testing.T) {
	for _, tc := range []struct{ title, body string }{{"", "body"}, {"two\nlines", "body"}, {"title", ""}} {
		if _, err := renderSequenceWithAgentNote(nil, tc.title, tc.body, false, 80); err == nil {
			t.Errorf("title %q, body %q was accepted", tc.title, tc.body)
		}
	}
	if _, err := renderSequenceWithAgentNote([]SequenceItem{{Heading: "empty"}}, "title", "body", false, 80); err == nil {
		t.Error("a section without content was accepted")
	}
}

// A sequence closed by an agent note ends on the note's bottom edge
// (`sequence_closes_a_final_agent_note` in cli_output.rs).
func TestSequenceClosesAFinalAgentNote(t *testing.T) {
	rendered, err := renderSequenceWithAgentNote(nil, "Agent note", "Follow these instructions", false, 80)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasSuffix(rendered, "╯\n\n") {
		t.Errorf("rendered:\n%s", rendered)
	}
	lines := strings.Split(strings.TrimRight(rendered, "\n"), "\n")
	if !strings.HasPrefix(lines[len(lines)-1], "└") {
		t.Errorf("rendered:\n%s", rendered)
	}
}

func TestTermwrapKeepsShortLinesAndBreaksLongOnes(t *testing.T) {
	cases := []struct {
		text  string
		width int
		want  []string
	}{
		{"short line", 74, []string{"short line"}},
		{"one\n\ntwo", 74, []string{"one", "", "two"}},
		{"npx skills add langchain-ai/langchain-skills --skill eval-engineering --yes", 74,
			[]string{"npx skills add langchain-ai/langchain-skills --skill eval-engineering", "--yes"}},
		{"https://github.com/langchain-ai/langchain-skills/blob/main/config/skills/eval-engineering/SKILL.md", 74,
			[]string{"https://github.com/langchain-ai/langchain-skills/blob/main/config/skills/", "eval-engineering/SKILL.md"}},
		// A word wider than the line is cut to fit it.
		{"abcdefghij", 4, []string{"abcd", "efgh", "ij"}},
		// Hyphens split between alphanumerics only, so an option stays whole.
		{"aaa --yes-please b", 9, []string{"aaa", "--yes-", "please b"}},
	}
	for _, tc := range cases {
		if got := termwrap(tc.text, tc.width); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("termwrap(%q, %d) = %q, want %q", tc.text, tc.width, got, tc.want)
		}
	}
}
