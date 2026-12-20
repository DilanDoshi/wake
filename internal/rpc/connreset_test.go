package rpc

import (
	"bytes"
	"errors"
	"io"
	"net"
	"os"
	"syscall"
	"testing"
	"time"
)

// failingAfter reads r, then fails with err instead of ending.
func failingAfter(r io.Reader, err error) io.Reader {
	return io.MultiReader(r, readerFunc(func([]byte) (int, error) { return 0, err }))
}

type readerFunc func([]byte) (int, error)

func (f readerFunc) Read(p []byte) (int, error) { return f(p) }

// onTheWire wraps a read failure as the net package does, which is the shape a
// socket read returns it in.
func onTheWire(err error) error { return &net.OpError{Op: "read", Net: "unix", Err: err} }

// endOf waits for a reader to finish and returns what it ended with: nil when
// errs closed with nothing on it.
func endOf(t *testing.T, frames <-chan Frame, errs <-chan error) error {
	t.Helper()
	select {
	case f, open := <-frames:
		if open {
			t.Fatalf("want no frame, got %+v", f)
		}
	case <-time.After(recvTimeout):
		t.Fatal("the reader never ended")
	}
	return <-errs
}

// A reset is a peer that vanished, as an EOF is. Linux answers a connection its
// peer closed over unread bytes, and a queued one whose listener closed, with
// ECONNRESET where macOS answers EOF, so the two must end a reader alike.
func TestReadFramesReadsAWrappedECONNRESETAsAVanishedPeer(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteFrame(&buf, Frame{Kind: FrameHello}); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}

	frames, errs := ReadFrames(failingAfter(&buf, onTheWire(os.NewSyscallError("read", syscall.ECONNRESET))))
	if f := recv(t, frames); f.Kind != FrameHello {
		t.Fatalf("Kind = %q, want %q", f.Kind, FrameHello)
	}
	if err := endOf(t, frames, errs); err != nil {
		t.Fatalf("a reset ended the reader with %v, want a clean end", err)
	}
}

// The reset is the one read error that is not an error. Each other one is still
// reported, wrapped as a socket read wraps it so that no arm keyed on the wrapper
// passes: stop's wait is bounded by a deadline, and a reader closed from under
// itself is a use of a closed connection.
func TestReadFramesStillReportsAReadThatFailedForAnyOtherReason(t *testing.T) {
	errno := func(e syscall.Errno) error { return onTheWire(os.NewSyscallError("read", e)) }
	plain := errors.New("the medium failed")
	for _, c := range []struct {
		name    string
		err, is error
	}{
		{"a deadline", onTheWire(os.ErrDeadlineExceeded), os.ErrDeadlineExceeded},
		{"a closed conn", onTheWire(net.ErrClosed), net.ErrClosed},
		{"a timed-out connection", errno(syscall.ETIMEDOUT), syscall.ETIMEDOUT},
		{"an aborted connection", errno(syscall.ECONNABORTED), syscall.ECONNABORTED},
		{"a broken pipe", errno(syscall.EPIPE), syscall.EPIPE},
		{"a failure no errno names", plain, plain},
	} {
		t.Run(c.name, func(t *testing.T) {
			frames, errs := ReadFrames(failingAfter(&bytes.Buffer{}, c.err))
			if err := endOf(t, frames, errs); !errors.Is(err, c.is) {
				t.Fatalf("the reader ended with %v, want it to carry %v", err, c.is)
			}
		})
	}
}

// A read past its deadline is the bound `wake stop` puts on its wait, and it is
// no vanished peer: the real error of a real connection, not a stand-in.
func TestReadFramesReportsARealReadDeadline(t *testing.T) {
	sock := tempSocket(t)
	listen(t, sock)
	client := dialUnix(t, sock)
	if err := client.SetReadDeadline(time.Now().Add(-time.Second)); err != nil {
		t.Fatalf("SetReadDeadline: %v", err)
	}

	frames, errs := ReadFrames(client)
	if err := endOf(t, frames, errs); !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("a read past its deadline ended the reader with %v, want a deadline error", err)
	}
}

func dialUnix(t *testing.T, sock string) net.Conn {
	t.Helper()
	c, err := net.Dial("unix", sock)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

// awaitVanished reads conn, runs then (which takes the peer away), and asserts the
// reader ends with nothing on errs.
func awaitVanished(t *testing.T, conn net.Conn, then func()) {
	t.Helper()
	frames, errs := ReadFrames(conn)
	then()
	if err := endOf(t, frames, errs); err != nil {
		t.Fatalf("a vanished peer ended the reader with %v, want a clean end", err)
	}
}

// The ways a peer's read ends in ECONNRESET on Linux and in EOF on macOS, over a
// real unix socket since the medium decides which: an unaccepted connection
// (the first), and a close over bytes the other side never read, from either end
// (the other two). macOS reads EOF in all three, so a green run there proves
// nothing about them; they go red without the fix on Linux only, and the wrapped
// error above is what fails everywhere. A unix write is queued on the peer's
// socket by the time it returns, so none of them needs a sleep.
func TestReadFramesReadsAKernelResetAsAVanishedPeer(t *testing.T) {
	t.Run("a queued connection whose listener closes", func(t *testing.T) {
		sock := tempSocket(t)
		ln := listen(t, sock)
		awaitVanished(t, dialUnix(t, sock), func() { _ = ln.Close() })
	})

	t.Run("a connection closed over what its peer wrote and it never read", func(t *testing.T) {
		sock := tempSocket(t)
		ln := listen(t, sock)
		client := dialUnix(t, sock)
		server, err := ln.Accept()
		if err != nil {
			t.Fatalf("Accept: %v", err)
		}
		if err := WriteFrame(client, Frame{Kind: FrameStatus}); err != nil {
			t.Fatalf("write: %v", err)
		}
		awaitVanished(t, client, func() { _ = server.Close() })
	})

	t.Run("a peer that closes holding frames it never read", func(t *testing.T) {
		sock := tempSocket(t)
		ln := listen(t, sock)
		client := dialUnix(t, sock)
		server, err := ln.Accept()
		if err != nil {
			t.Fatalf("Accept: %v", err)
		}
		t.Cleanup(func() { _ = server.Close() })
		if err := WriteFrame(server, Frame{Kind: FrameHello}); err != nil {
			t.Fatalf("write: %v", err)
		}
		awaitVanished(t, server, func() { _ = client.Close() })
	})
}
