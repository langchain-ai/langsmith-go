package procutil

// Port of crates/mda/src/interrupt.rs: the user's request to stop.

import (
	"context"
	"os"
	"os/signal"
	"sync"
	"sync/atomic"
	"time"
)

// Interrupt is a handle on this process's Ctrl-C request. Commands poll it and
// return normally rather than exiting from a handler.
type Interrupt struct {
	ctx  context.Context
	stop context.CancelFunc
}

// InstallInterrupt starts listening for Ctrl-C. The first one only sets the
// flag. A second one means the command did not stop, such as during a long
// request, so it takes the children down and exits at once. Ending the
// process the default way instead would leave them running: owned children
// are in their own process groups, where the terminal's Ctrl-C does not reach.
//
// Listening lasts until Stop, or until parent is done.
func InstallInterrupt(parent context.Context) *Interrupt {
	ctx, cancel := context.WithCancel(parent)
	signals := make(chan os.Signal, 2)
	signal.Notify(signals, os.Interrupt)
	quit := make(chan struct{})
	var once sync.Once
	stop := func() {
		once.Do(func() {
			signal.Stop(signals)
			close(quit)
		})
		cancel()
	}
	go func() {
		var requested atomic.Bool
		for {
			select {
			case <-signals:
				onInterruptSignal(&requested, forceExit)
				cancel()
			case <-parent.Done():
				stop()
				return
			case <-quit:
				return
			}
		}
	}()
	return &Interrupt{ctx: ctx, stop: stop}
}

// onInterruptSignal sets the flag on the first signal, and calls force on any
// after it.
func onInterruptSignal(requested *atomic.Bool, force func()) {
	if requested.Swap(true) {
		force()
	}
}

// forceExit takes down every child group, as a termination signal would, and
// exits with the conventional 128 + SIGINT.
func forceExit() {
	terminateRegisteredChildren()
	os.Exit(130)
}

// Stop stops listening for Ctrl-C.
func (i *Interrupt) Stop() { i.stop() }

// Done is closed once the user has asked the command to stop.
func (i *Interrupt) Done() <-chan struct{} { return i.ctx.Done() }

// Requested reports whether the user has asked the command to stop.
func (i *Interrupt) Requested() bool { return i.ctx.Err() != nil }

// Sleep sleeps up to total, returning as soon as Ctrl-C arrives.
func (i *Interrupt) Sleep(total time.Duration) {
	timer := time.NewTimer(total)
	defer timer.Stop()
	select {
	case <-i.ctx.Done():
	case <-timer.C:
	}
}

// InterruptFrom is an Interrupt that listens for no signal: it is requested
// once ctx is done, and Stop calls stop. For a command driven by something
// other than the terminal, and for tests.
func InterruptFrom(ctx context.Context, stop func()) *Interrupt {
	return &Interrupt{ctx: ctx, stop: stop}
}

// Context is done once the user has asked the command to stop, so requests
// and prompts given it end when Ctrl-C arrives.
func (i *Interrupt) Context() context.Context { return i.ctx }
