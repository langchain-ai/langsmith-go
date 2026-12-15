package mda

import (
	"testing"
	"time"
)

func TestHandOverReturnsWhenNothingIsTerminating(t *testing.T) {
	done := make(chan struct{})
	go func() {
		handOverIfTerminating()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("handOverIfTerminating blocked with no termination in progress")
	}
}

func TestInstalledTerminationStopsTwice(t *testing.T) {
	stop := installTermination()
	stop()
	stop()
}
