package output

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOutputJSON(t *testing.T) {
	// Test stdout output (just ensure it doesn't panic)
	data := map[string]any{
		"id":   "123",
		"name": "test",
	}
	if err := OutputJSON(data, ""); err != nil {
		t.Fatalf("OutputJSON: %v", err)
	}
}

func TestOutputJSONToFile(t *testing.T) {
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "test.json")

	data := []map[string]any{
		{"id": "1", "name": "first"},
		{"id": "2", "name": "second"},
	}

	if err := OutputJSON(data, fpath); err != nil {
		t.Fatalf("OutputJSON: %v", err)
	}

	content, err := os.ReadFile(fpath)
	if err != nil {
		t.Fatalf("failed to read output file: %v", err)
	}

	if !strings.Contains(string(content), `"name": "first"`) {
		t.Errorf("output file should contain first item, got: %s", content)
	}
}

func TestOutputJSONL(t *testing.T) {
	tmpDir := t.TempDir()
	fpath := filepath.Join(tmpDir, "test.jsonl")

	items := []map[string]any{
		{"id": "1", "name": "first"},
		{"id": "2", "name": "second"},
	}

	if err := OutputJSONL(items, fpath); err != nil {
		t.Fatalf("OutputJSONL: %v", err)
	}

	content, err := os.ReadFile(fpath)
	if err != nil {
		t.Fatalf("failed to read output file: %v", err)
	}

	lines := strings.Split(strings.TrimSpace(string(content)), "\n")
	if len(lines) != 2 {
		t.Errorf("expected 2 lines, got %d", len(lines))
	}
}

func TestOutputJSONReturnsWriteError(t *testing.T) {
	err := OutputJSON(map[string]any{"status": "ok"}, t.TempDir())
	if err == nil {
		t.Fatal("expected an error when output path is a directory")
	}
}

func TestOutputJSONLReturnsEncodingError(t *testing.T) {
	err := OutputJSONL([]map[string]any{{"invalid": make(chan int)}}, "")
	if err == nil {
		t.Fatal("expected an error for an unsupported JSON value")
	}
}

func TestFormatDuration(t *testing.T) {
	tests := []struct {
		ms       *int64
		expected string
	}{
		{nil, "N/A"},
		{int64Ptr(5), "5ms"},
		{int64Ptr(999), "999ms"},
		{int64Ptr(1000), "1.00s"},
		{int64Ptr(2500), "2.50s"},
	}

	for _, tt := range tests {
		got := FormatDuration(tt.ms)
		if got != tt.expected {
			t.Errorf("FormatDuration(%v) = %q, want %q", tt.ms, got, tt.expected)
		}
	}
}

func TestPrintRunsTable(t *testing.T) {
	var buf bytes.Buffer

	runs := []map[string]any{
		{
			"start_time": "2024-01-15T10:30:00Z",
			"name":       "ChatOpenAI",
			"run_type":   "llm",
			"trace_id":   "abc123def456789012",
			"run_id":     "run123def456789012",
		},
	}

	PrintRunsTable(&buf, runs, false, "Test Runs")

	output := buf.String()
	if !strings.Contains(output, "Test Runs") {
		t.Error("expected title in output")
	}
	if !strings.Contains(output, "ChatOpenAI") {
		t.Error("expected run name in output")
	}
}

func TestOutputTree(t *testing.T) {
	ms := int64(5000)
	runs := []RunTreeData{
		{ID: "root-1", ParentRunID: "", Name: "Agent", RunType: "chain", DurationMs: &ms},
		{ID: "child-1", ParentRunID: "root-1", Name: "LLM Call", RunType: "llm", DurationMs: &ms},
		{ID: "child-2", ParentRunID: "root-1", Name: "Tool Call", RunType: "tool", DurationMs: &ms, HasError: true},
	}

	// Just ensure it doesn't panic
	OutputTree(runs, "")
}

func int64Ptr(v int64) *int64 {
	return &v
}

func TestJSONWritersPrintEmptyListsAsArrays(t *testing.T) {
	var none []map[string]any
	for _, tt := range []struct {
		name  string
		jq    string
		write func(w *bytes.Buffer) error
	}{
		{"WriteJSON", "", func(w *bytes.Buffer) error { return WriteJSON(w, none) }},
		{"WriteJSONLine", "", func(w *bytes.Buffer) error { return WriteJSONLine(w, none) }},
		{"WriteJSON with --jq", ".", func(w *bytes.Buffer) error { return WriteJSON(w, none) }},
		{"RenderJQ", "", func(w *bytes.Buffer) error { return RenderJQ(w, none, "length") }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			SetJQ(tt.jq)
			t.Cleanup(func() { SetJQ("") })
			var buf bytes.Buffer
			if err := tt.write(&buf); err != nil {
				t.Fatal(err)
			}
			got := strings.TrimSpace(buf.String())
			want := "[]"
			if tt.name == "RenderJQ" {
				want = "0"
			}
			if got != want {
				t.Errorf("got %q, want %q", got, want)
			}
		})
	}

	fpath := filepath.Join(t.TempDir(), "empty.json")
	if err := OutputJSON(none, fpath); err != nil {
		t.Fatal(err)
	}
	if content, _ := os.ReadFile(fpath); strings.TrimSpace(string(content)) != "[]" {
		t.Errorf("OutputJSON file = %q, want []", content)
	}
}
