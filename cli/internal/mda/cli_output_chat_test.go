package mda

import (
	"bytes"
	"strings"
	"testing"

	"github.com/langchain-ai/langsmith-go/cli/internal/output"
)

func TestRunFailureShowsTheMessageThenTheFix(t *testing.T) {
	got := runFailureText("Missing credentials.", "Add `OPENAI_API_KEY=...`", false)
	if want := "Run failed: Missing credentials.\nAdd `OPENAI_API_KEY=...`\n\n"; got != want {
		t.Fatalf("got %q", got)
	}
	if got := runFailureText("boom", "", false); got != "Run failed: boom\n\n" {
		t.Fatalf("got %q", got)
	}
}

func TestChatToolNoticesAreGreyButRepliesArePlain(t *testing.T) {
	var out bytes.Buffer
	transcript := newChatTranscript(&out, true)
	if err := transcript.text("reply"); err != nil {
		t.Fatal(err)
	}
	if err := transcript.line("tool"); err != nil {
		t.Fatal(err)
	}
	if want := "reply\n" + styled(true, styleSupporting, "tool") + "\n"; out.String() != want {
		t.Fatalf("got %q", out.String())
	}
}

func TestChatTranscriptPreservesChunkAndLineBoundaries(t *testing.T) {
	for _, chunks := range [][]string{
		{"Hey!\nHow can I help?"},
		{"He", "", "y!\n", "How can", " I help?"},
	} {
		var out bytes.Buffer
		section := newChatTranscript(&out, false)
		for _, chunk := range chunks {
			if err := section.text(chunk); err != nil {
				t.Fatal(err)
			}
		}
		_ = section.line("⚙ query_db")
		_ = section.line("↳ query_db: 3 rows…")
		_ = section.text("Done.\n")
		_ = section.finish()
		_ = section.finish()
		if want := "Hey!\nHow can I help?\n⚙ query_db\n↳ query_db: 3 rows…\nDone.\n\n"; out.String() != want {
			t.Fatalf("got %q", out.String())
		}
	}
}

func TestEmptyStreamProducesNoTranscript(t *testing.T) {
	var out bytes.Buffer
	section := newChatTranscript(&out, false)
	_ = section.text("")
	_ = section.finish()
	if out.Len() != 0 {
		t.Fatalf("got %q", out.String())
	}
}

func TestToolOutputCannotSendTerminalControlCommands(t *testing.T) {
	var out bytes.Buffer
	renderer := newTurnRenderer(&out, false)
	if err := renderer.renderMessage(chatMessage{tool: true, name: "read\x1b[2J", text: "file\x1b]52;c;YQ==\x07 content\rspoof"}); err != nil {
		t.Fatal(err)
	}
	raw := out.String()
	for _, unsafe := range []string{"\x1b[2J", "\x1b]52", "\x07", "\r"} {
		if strings.Contains(raw, unsafe) {
			t.Fatalf("unsafe output %q in %q", unsafe, raw)
		}
	}
}

func TestToolCallNamesCannotSendTerminalControlCommands(t *testing.T) {
	var out bytes.Buffer
	if err := newTurnRenderer(&out, false).renderMessage(chatMessage{toolCalls: []toolCall{{key: "call", name: "read\x1b[2J"}}}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "\x1b[2J") {
		t.Fatalf("got %q", out.String())
	}
}

func TestRendererStreamsTextThenAnnouncesToolCallsOnce(t *testing.T) {
	var out bytes.Buffer
	renderer := newTurnRenderer(&out, false)
	_ = renderer.renderMessage(chatMessage{text: "Let me check"})
	call := chatMessage{toolCalls: []toolCall{{key: "c1", name: "query_db"}}}
	_ = renderer.renderMessage(call)
	_ = renderer.renderMessage(call)
	_ = renderer.renderMessage(chatMessage{tool: true, name: "query_db", text: "3 rows\nmore"})
	_ = renderer.finish()
	if !renderer.printedText {
		t.Fatal("text was not recorded as printed")
	}
	text := out.String()
	if !strings.Contains(text, "Let me check") || strings.Count(text, "⚙ query_db") != 1 || !strings.Contains(text, "↳ query_db: 3 rows…") {
		t.Fatalf("got %q", text)
	}
}

func TestSanitizeStripsTerminalControlSequences(t *testing.T) {
	if got := output.SanitizeTerminal("ok\x1b[31m red\n\ttab"); got != "ok[31m red\n\ttab" {
		t.Fatalf("got %q", got)
	}
}

func TestPreviewKeepsTheFirstLineAndMarksCuts(t *testing.T) {
	for _, tc := range []struct {
		text  string
		limit int
		want  string
	}{
		{"short", 10, "short"},
		{"first\nsecond", 10, "first…"},
		{"abcdefghijk", 5, "abcde…"},
		{"", 5, ""},
	} {
		if got := previewText(tc.text, tc.limit); got != tc.want {
			t.Errorf("%q: got %q, want %q", tc.text, got, tc.want)
		}
	}
}

func TestFallbackIsUsedOnlyWhenNoTextWasStreamed(t *testing.T) {
	for _, streamed := range []bool{false, true} {
		var out bytes.Buffer
		renderer := newTurnRenderer(&out, false)
		want := "fallback\n\n"
		if streamed {
			_ = renderer.renderMessage(chatMessage{text: "streamed"})
			want = "streamed\n\n"
		}
		if err := renderer.finishTurn("fallback", true); err != nil {
			t.Fatal(err)
		}
		if out.String() != want {
			t.Fatalf("got %q, want %q", out.String(), want)
		}
	}
}

func TestAbsentFallbackLeavesAnEmptyTurnEmpty(t *testing.T) {
	var out bytes.Buffer
	if err := newTurnRenderer(&out, false).finishTurn("", false); err != nil {
		t.Fatal(err)
	}
	if out.Len() != 0 {
		t.Fatalf("got %q", out.String())
	}
}

func TestChatNoticeIsFollowedByABlankLine(t *testing.T) {
	var out bytes.Buffer
	showChatNotice(&out, "New thread: abc")
	if out.String() != "New thread: abc\n\n" {
		t.Fatalf("got %q", out.String())
	}
}

// The boxes are what the Rust CLI's cliclack draws for these notes.
func TestChatNoteMatchesTheRustCLI(t *testing.T) {
	got := renderChatNote("The agent paused and is waiting on you", "Proceed with the plan?", false)
	want := "" +
		"◇  The agent paused and is waiting on you ──╮\n" +
		"│                                           │\n" +
		"│  Proceed with the plan?                   │\n" +
		"├───────────────────────────────────────────╯\n" +
		"│\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
	got = renderChatNote("Run", "a much longer line than the title\nshort", false)
	want = "" +
		"◇  Run ───────────────────────────────╮\n" +
		"│                                     │\n" +
		"│  a much longer line than the title  │\n" +
		"│  short                              │\n" +
		"├─────────────────────────────────────╯\n" +
		"│\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestContinueOpenSequenceLeavesItsBarOpen(t *testing.T) {
	var out bytes.Buffer
	if err := continueOpenSequence(&out, []SequenceItem{Section("Connection", "Agent Server: http://localhost:2024", "Assistant: agent")}); err != nil {
		t.Fatal(err)
	}
	want := "◇  Connection\n│  Agent Server: http://localhost:2024\n│  Assistant: agent\n│  \n"
	if out.String() != want {
		t.Fatalf("got %q", out.String())
	}
}
