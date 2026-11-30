//go:build !windows

package cmd

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	langsmith "github.com/langchain-ai/langsmith-go"
)

func TestExperimentRun_TimeoutKillsChildProcesses(t *testing.T) {
	// sh waits on sleep, which inherits the stdout and stderr pipes; killing
	// only sh would leave Wait blocked until sleep exits.
	script := filepath.Join(t.TempDir(), "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nsleep 30\necho '{}'\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	s, url := newExperimentRunServer(t, "hi")
	start := time.Now()
	result, err := runExperimentWith(t, url, []string{script}, "--timeout", "300ms")
	if err != nil {
		t.Fatalf("run: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 10*time.Second {
		t.Errorf("took %s to record a 300ms timeout", elapsed)
	}
	if result["error_count"] != 1.0 {
		t.Errorf("result = %v", result)
	}
	if len(s.runs) != 1 {
		t.Fatalf("recorded %d runs, want 1", len(s.runs))
	}
	if e, _ := s.runs[0]["error"].(string); !strings.Contains(e, "timed out") {
		t.Errorf("run error = %q, want a timeout", e)
	}
}

func TestRunExampleCommand_InterruptAfterExitKeepsFailure(t *testing.T) {
	// The command exits 1 while a background child keeps its output pipes
	// open; the interrupt lands while Run is still draining them.
	script := filepath.Join(t.TempDir(), "run.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nsleep 2 &\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	time.AfterFunc(700*time.Millisecond, cancel)
	res := runExampleCommand(ctx, []string{script}, langsmith.Example{ID: "ex"}, 0)
	if res.canceled {
		t.Fatal("a command that failed before the interrupt was marked canceled")
	}
	if !strings.Contains(res.errorText, "command failed") {
		t.Errorf("errorText = %q, want the command failure", res.errorText)
	}
}
