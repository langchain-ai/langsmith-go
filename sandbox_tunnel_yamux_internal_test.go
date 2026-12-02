package langsmith

import (
	"encoding/binary"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// fakeYamuxPeer is the daemon side of a tunnel connection. A silent peer
// never returns from Read, like a WebSocket cut without a close; once
// blockWrites is set, its writes also hang until the transport is aborted.
// Otherwise it ACKs every PING.
type fakeYamuxPeer struct {
	silent      bool
	blockWrites atomic.Bool
	frames      chan []byte
	done        chan struct{}
	once        sync.Once
	buf         []byte
}

func newFakeYamuxPeer(silent bool) *fakeYamuxPeer {
	return &fakeYamuxPeer{silent: silent, frames: make(chan []byte, 16), done: make(chan struct{})}
}

func (p *fakeYamuxPeer) Read(b []byte) (int, error) {
	if len(p.buf) == 0 {
		select {
		case p.buf = <-p.frames:
		case <-p.done:
			return 0, io.EOF
		}
	}
	n := copy(b, p.buf)
	p.buf = p.buf[n:]
	return n, nil
}

func (p *fakeYamuxPeer) Write(b []byte) (int, error) {
	if p.blockWrites.Load() {
		<-p.done
		return 0, io.ErrClosedPipe
	}
	if !p.silent && len(b) >= yamuxHeaderSize && b[1] == yamuxTypePing && binary.BigEndian.Uint16(b[2:4])&yamuxFlagSYN != 0 {
		ack := make([]byte, yamuxHeaderSize)
		copy(ack, b[:yamuxHeaderSize])
		binary.BigEndian.PutUint16(ack[2:4], yamuxFlagACK)
		p.frames <- ack
	}
	return len(b), nil
}

func (p *fakeYamuxPeer) Close() error {
	p.abort()
	return nil
}

func (p *fakeYamuxPeer) abort() { p.once.Do(func() { close(p.done) }) }

func TestYamuxKeepAliveClosesSilentSession(t *testing.T) {
	peer := newFakeYamuxPeer(true)
	session := newYamuxSessionWithKeepAlive(peer, 50*time.Millisecond, 50*time.Millisecond)
	stream, err := session.openStream()
	if err != nil {
		t.Fatal(err)
	}
	// An upload stuck on the dead socket must not stop the watchdog.
	peer.blockWrites.Store(true)
	writeDone := make(chan struct{})
	go func() {
		_, _ = stream.Write([]byte("stuck upload"))
		close(writeDone)
	}()
	start := time.Now()
	deadline := time.Now().Add(2 * time.Second)
	for !session.isClosed() && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if !session.isClosed() {
		t.Fatal("session still open after keepalive timeout")
	}
	if elapsed := time.Since(start); elapsed > 250*time.Millisecond {
		t.Fatalf("session closed after %v, want about interval+timeout (100ms)", elapsed)
	}
	select {
	case <-writeDone:
	case <-time.After(time.Second):
		t.Fatal("blocked writer not released by abort")
	}
	if _, err := stream.Read(make([]byte, 1)); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("stream Read error = %v, want reset", err)
	}
}

func TestYamuxKeepAliveKeepsAckingSessionOpen(t *testing.T) {
	session := newYamuxSessionWithKeepAlive(newFakeYamuxPeer(false), 50*time.Millisecond, 50*time.Millisecond)
	defer session.close()
	time.Sleep(400 * time.Millisecond)
	if session.isClosed() {
		t.Fatal("session closed although every PING was ACKed")
	}
}
