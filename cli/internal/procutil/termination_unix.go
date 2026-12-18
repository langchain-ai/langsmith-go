//go:build unix

package procutil

import (
	"os"
	"os/signal"
	"sync"
	"syscall"
)

// InstallTermination starts the termination watcher. Call it once, early; the
// returned function stops it.
//
// A signal the process was started ignoring stays ignored, so a command under
// nohup still survives its terminal closing.
func InstallTermination() (stop func()) {
	var watched []os.Signal
	for _, sig := range []os.Signal{syscall.SIGTERM, syscall.SIGHUP} {
		if !signal.Ignored(sig) {
			watched = append(watched, sig)
		}
	}
	if len(watched) == 0 {
		return func() {}
	}
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, watched...)
	quit := make(chan struct{})
	go func() {
		select {
		case sig := <-signals:
			number, _ := sig.(syscall.Signal)
			terminate(&terminating, liveGroups, int(number), os.Exit)
		case <-quit:
		}
	}()
	var once sync.Once
	return func() {
		once.Do(func() {
			signal.Stop(signals)
			close(quit)
		})
	}
}
