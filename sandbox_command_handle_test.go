package langsmith

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/langchain-ai/langsmith-go/option"
	"github.com/stretchr/testify/require"
	"golang.org/x/net/websocket"
)

func TestSandboxCommandHandleNextContextCancellation(t *testing.T) {
	handle := &SandboxCommandHandle{
		chunks: make(chan SandboxOutputChunk),
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Millisecond)
	defer cancel()

	_, ok, err := handle.Next(ctx)
	if ok {
		t.Fatal("expected no chunk after context cancellation")
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected context deadline error, got %T: %v", err, err)
	}
}

func TestSandboxCommandHandleErrAndDone(t *testing.T) {
	errDone := errors.New("stream failed")
	handle := &SandboxCommandHandle{
		done: make(chan struct{}),
	}
	handle.setErr(errDone)
	close(handle.done)

	if got := handle.Err(); !errors.Is(got, errDone) {
		t.Fatalf("expected stored error, got %v", got)
	}
	select {
	case <-handle.Done():
	case <-time.After(time.Second):
		t.Fatal("expected Done channel to be closed")
	}
}

func TestSandboxCommandHandleCloseWithUnreadOutput(t *testing.T) {
	t.Parallel()
	blocked := make(chan struct{})
	url, _ := ackingServer(t, func(int64) string { return "cmd-123" }, func(ws *websocket.Conn, _ int64) {
		for i := range 65 {
			if err := websocket.JSON.Send(ws, map[string]any{"type": "stdout", "data": "x", "offset": i}); err != nil {
				return
			}
		}
	})
	client := NewClient(option.WithAPIKey("test-api-key"))
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	var received int
	handle, err := client.Sandboxes.Boxes.StartCommandWithDataplaneURLAndCallbacks(ctx, url,
		SandboxCommandStartParams{Command: String("echo output")}, SandboxCommandCallbacks{
			OnStdout: func(string) {
				received++
				if received == 65 {
					close(blocked)
				}
			},
		})
	require.NoError(t, err)
	defer func() { _ = handle.Close() }()
	select {
	case <-blocked:
	case <-ctx.Done():
		t.Fatal("reader did not receive enough output to fill the queue")
	}
	require.NoError(t, handle.Close())
	select {
	case <-handle.Done():
	case <-ctx.Done():
		t.Fatal("closing the handle did not release the output reader")
	}
}
