package mda

// Port of the owned-child half of crates/mda/src/child.rs: child processes
// this CLI owns.
//
// An owned child runs in its own process group, so a terminal Ctrl-C reaches
// only us: every stop is one we sent, and no caller has to work out from an
// exit status whether the user or the child ended it.
//
// The flip side is that a signal sent to us alone (SIGTERM from an agent's
// timeout, SIGHUP from a closed terminal) never reaches them either. Every
// group is therefore registered while it lives, so terminateRegisteredChildren
// can take them all down from a goroutine that holds no ownedChild.
//
// Rust polls the child with try_wait. os/exec has no such call and allows one
// Wait, so a goroutine per child waits and publishes the status; poll and stop
// read it without blocking.

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"sort"
	"sync"
	"time"
)

// ownedPollInterval is how often a wait on process groups rechecks them.
const ownedPollInterval = 100 * time.Millisecond

// childOutcome is how an owned child ended.
type childOutcome struct {
	// stopped is set when we asked it to stop and it did. Otherwise it ended
	// on its own and state is its own verdict.
	stopped bool
	state   *os.ProcessState
}

// groupRegistry is the process groups this CLI started and has not reaped,
// by leader pid.
type groupRegistry struct {
	mu     sync.Mutex
	groups map[int]struct{}
	// closed is set once termination has taken its snapshot; no group may
	// join after it.
	closed bool
}

var liveGroups = &groupRegistry{}

// groupRegistration keeps a spawned child's group in the registry until it is
// released.
type groupRegistration struct {
	registry *groupRegistry
	group    int
}

// registerGroup registers a child's group, or kills it on the spot if
// termination already took its snapshot: the main goroutine keeps running
// through the grace period, and a group it starts then would otherwise
// outlive us.
func registerGroup(registry *groupRegistry, group int) *groupRegistration {
	registry.mu.Lock()
	closed := registry.closed
	if !closed {
		if registry.groups == nil {
			registry.groups = map[int]struct{}{}
		}
		registry.groups[group] = struct{}{}
	}
	registry.mu.Unlock()
	if closed {
		killLateGroup(group)
	}
	return &groupRegistration{registry: registry, group: group}
}

// release takes the group out of the registry. Releasing twice is harmless.
func (r *groupRegistration) release() {
	r.registry.mu.Lock()
	defer r.registry.mu.Unlock()
	delete(r.registry.groups, r.group)
}

// close closes the registry to new groups and returns the ones it holds, in
// one step under its lock, so no group can register between the snapshot and
// the close.
func (g *groupRegistry) close() []int {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.closed = true
	return g.snapshot()
}

// snapshot is the registered groups in ascending order. The caller holds mu.
func (g *groupRegistry) snapshot() []int {
	groups := make([]int, 0, len(g.groups))
	for group := range g.groups {
		groups = append(groups, group)
	}
	sort.Ints(groups)
	return groups
}

// terminateRegisteredChildren takes down every process group this CLI still
// owns, and any it starts from here on.
//
// For a termination signal or a second Ctrl-C, which can arrive while the main
// goroutine is blocked on a prompt or a request and will never look at the
// interrupt flag.
func terminateRegisteredChildren() {
	terminateGroups(liveGroups.close())
}

// ownedChild is a child process whose lifetime this CLI controls.
type ownedChild struct {
	cmd          *exec.Cmd
	pid          int
	registration *groupRegistration

	// done is closed once the child has been reaped; state and waitErr are
	// set before it closes.
	done    chan struct{}
	state   *os.ProcessState
	waitErr error

	stopOnce sync.Once
	// exited and stopErr are what the first stop found.
	exited  *os.ProcessState
	stopErr error
}

// spawnOwnedChild isolates cmd in its own process group, starts it and
// registers the group. The caller sets cmd's stdin, stdout and stderr
// beforehand, and gets the start error as os/exec returned it.
//
// When stdout or stderr is not a file, os/exec copies it through a pipe and
// Wait blocks until every holder of that pipe is gone. A worker that outlives
// its leader would then hide the leader's exit, so the copy is given
// stopGracePeriod (unless cmd.WaitDelay is already set) before it is cut off.
func spawnOwnedChild(cmd *exec.Cmd) (*ownedChild, error) {
	return spawnOwnedChildIn(liveGroups, cmd)
}

func spawnOwnedChildIn(registry *groupRegistry, cmd *exec.Cmd) (*ownedChild, error) {
	isolateOwnedChild(cmd)
	if cmd.WaitDelay == 0 {
		cmd.WaitDelay = stopGracePeriod
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	child := &ownedChild{cmd: cmd, pid: cmd.Process.Pid, done: make(chan struct{})}
	child.registration = registerGroup(registry, child.pid)
	go child.reap()
	return child, nil
}

// reap waits for the child and publishes its status.
func (c *ownedChild) reap() {
	err := c.cmd.Wait()
	c.state = c.cmd.ProcessState
	// An unsuccessful exit and a cut-off output copy both come with a status,
	// which is the answer; only a wait that produced none is a failure.
	if c.state == nil {
		c.waitErr = err
	}
	// Once reaped, the leader no longer holds its pid. With no member left
	// either, the id is free for reuse, and a termination signal must not find
	// it here and take down whatever unrelated group got it next.
	if !groupExists(c.pid) {
		c.registration.release()
	}
	close(c.done)
}

// exitedState is the child's status if it has exited, without blocking.
func (c *ownedChild) exitedState() (*os.ProcessState, error) {
	select {
	case <-c.done:
		return c.state, c.waitErr
	default:
		return nil, nil
	}
}

// poll reports whether the child is over, without blocking: nil while it
// runs. It takes the child's group down once it is over, whether it exited on
// its own or the interrupt made us stop it.
func (c *ownedChild) poll(interrupt *Interrupt) (*childOutcome, error) {
	state, err := c.exitedState()
	if err != nil {
		return nil, err
	}
	if state == nil && !interrupt.Requested() {
		return nil, nil
	}
	exited, err := c.stop()
	if err != nil {
		return nil, err
	}
	return &childOutcome{stopped: exited == nil, state: exited}, nil
}

// wait waits for the child, stopping it if the user interrupts first.
func (c *ownedChild) wait(interrupt *Interrupt) (childOutcome, error) {
	for {
		outcome, err := c.poll(interrupt)
		if err != nil {
			return childOutcome{}, err
		}
		if outcome != nil {
			return *outcome, nil
		}
		select {
		case <-c.done:
		case <-interrupt.Done():
		}
	}
}

// stop stops the child and everything it spawned, then reaps it.
//
// It returns the child's own status when it had already exited, so a failure
// racing the Ctrl-C is not reported as a stop we chose, and nil when it was
// still running. The group still goes down in the first case, because the
// leader exiting does not empty it. Later calls return what the first found.
func (c *ownedChild) stop() (*os.ProcessState, error) {
	c.stopOnce.Do(func() {
		c.exited, c.stopErr = c.exitedState()
		if c.stopErr != nil {
			c.registration.release()
			return
		}
		c.stopErr = stopTree(c)
		c.registration.release()
		if c.stopErr != nil {
			return
		}
		<-c.done
		c.stopErr = c.waitErr
	})
	return c.exited, c.stopErr
}

// waitForExit waits up to timeout for the child to exit, and returns its
// status if it did in that window.
func (c *ownedChild) waitForExit(timeout time.Duration) (*os.ProcessState, error) {
	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-c.done:
		return c.state, c.waitErr
	case <-timer.C:
		return nil, nil
	}
}

// stderrTail is a child's stderr, passed through to ours as it arrives, with
// its last part kept for the error if the child fails.
type stderrTail struct {
	done chan struct{}
	tail []byte
}

// spawnOwnedChildTeeingStderr is spawnOwnedChild with the child's stderr
// copied to terminal as it arrives and its last keep bytes kept. It replaces
// cmd.Stderr. Rust takes the pipe from the spawned child (StderrTail::tee);
// os/exec needs it before the start, so the two steps are one here.
func spawnOwnedChildTeeingStderr(cmd *exec.Cmd, terminal io.Writer, keep int) (*ownedChild, *stderrTail, error) {
	reader, writer, err := os.Pipe()
	if err != nil {
		return nil, nil, err
	}
	cmd.Stderr = writer
	child, err := spawnOwnedChild(cmd)
	// The child has its own copy of the write end. Ours has to close for the
	// read to end when the child's group is down.
	closeErr := writer.Close()
	if err != nil {
		_ = reader.Close()
		return nil, nil, err
	}
	if closeErr != nil {
		_ = reader.Close()
		_, stopErr := child.stop()
		return nil, nil, errors.Join(closeErr, stopErr)
	}
	return child, teeStderr(reader, terminal, keep), nil
}

// teeStderr copies pipe to terminal until it closes, keeping its last keep
// bytes.
func teeStderr(pipe io.ReadCloser, terminal io.Writer, keep int) *stderrTail {
	tail := &stderrTail{done: make(chan struct{})}
	go func() {
		defer close(tail.done)
		defer func() { _ = pipe.Close() }()
		chunk := make([]byte, 8<<10)
		for {
			read, err := pipe.Read(chunk)
			if read > 0 {
				_, _ = terminal.Write(chunk[:read])
				tail.tail = append(tail.tail, chunk[:read]...)
				if extra := len(tail.tail) - keep; extra > 0 {
					tail.tail = tail.tail[:copy(tail.tail, tail.tail[extra:])]
				}
			}
			if err != nil || read == 0 {
				return
			}
		}
	}()
	return tail
}

// finish returns the kept bytes. Call it once the child's group is down, so
// the pipe has closed.
func (t *stderrTail) finish() []byte {
	<-t.done
	return t.tail
}
