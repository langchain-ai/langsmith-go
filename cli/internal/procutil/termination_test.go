package procutil

import (
	"testing"
	"time"
)

func TestHandOverReturnsWhenNothingIsTerminating(t *testing.T) {
	done := make(chan struct{})
	go func() {
		HandOverIfTerminating()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("HandOverIfTerminating blocked with no termination in progress")
	}
}

func TestInstalledTerminationStopsTwice(t *testing.T) {
	stop := InstallTermination()
	stop()
	stop()
}
