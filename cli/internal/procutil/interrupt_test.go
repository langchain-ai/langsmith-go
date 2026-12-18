package procutil

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

// requestedInterruptFlag is an Interrupt somebody has already raised.
func requestedInterruptFlag() *Interrupt {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	return &Interrupt{ctx: ctx, stop: cancel}
}

func TestOnlyASecondSignalForcesAnExit(t *testing.T) {
	var requested atomic.Bool
	forced := 0

	onInterruptSignal(&requested, func() { forced++ })
	if !requested.Load() {
		t.Fatal("the first signal should set the flag")
	}
	if forced != 0 {
		t.Fatalf("forced = %d after the first signal, want 0", forced)
	}

	onInterruptSignal(&requested, func() { forced++ })
	if forced != 1 {
		t.Fatalf("forced = %d after the second signal, want 1", forced)
	}
}

func TestRequestedInterruptDoesNotSleep(t *testing.T) {
	started := time.Now()

	requestedInterruptFlag().Sleep(30 * time.Second)

	if elapsed := time.Since(started); elapsed >= time.Second {
		t.Fatalf("slept %s", elapsed)
	}
}

func TestPendingInterruptSleepsForTheRequestedDuration(t *testing.T) {
	total := 150 * time.Millisecond
	started := time.Now()

	interruptForTest(false).Sleep(total)

	if elapsed := time.Since(started); elapsed < total {
		t.Fatalf("slept %s, want at least %s", elapsed, total)
	}
}

// Stopping ends the listening and, as before, leaves the flag raised.
func TestInstalledInterruptStopsWithItsParentOrOnStop(t *testing.T) {
	interrupt := InstallInterrupt(context.Background())
	if interrupt.Requested() {
		t.Fatal("nothing asked it to stop")
	}
	interrupt.Stop()
	interrupt.Stop()
	if !interrupt.Requested() {
		t.Fatal("a stopped interrupt should read as requested")
	}

	parent, cancel := context.WithCancel(context.Background())
	interrupt = InstallInterrupt(parent)
	defer interrupt.Stop()
	cancel()
	select {
	case <-interrupt.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("the interrupt outlived its parent")
	}
}

func interruptForTest(requested bool) *Interrupt {
	ctx, cancel := context.WithCancel(context.Background())
	if requested {
		cancel()
	}
	return InterruptFrom(ctx, cancel)
}
