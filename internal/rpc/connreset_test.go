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

// resetRead is what a socket read returns once the kernel has reset the
// connection, wrapped as the net package wraps it.
func resetRead() error {
	return &net.OpError{Op: "read", Net: "unix", Err: os.NewSyscallError("read", syscall.ECONNRESET)}
}

// A reset is a peer that vanished, as an EOF is. Linux answers a connection its
// peer closed over unread bytes, and a queued one whose listener closed, with
// ECONNRESET where macOS answers EOF, so the two must end a reader alike.
func TestReadFramesReadsAResetAsAVanishedPeer(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteFrame(&buf, Frame{Kind: FrameHello}); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}

	frames, errs := ReadFrames(failingAfter(&buf, resetRead()))
	if f := recv(t, frames); f.Kind != FrameHello {
		t.Fatalf("Kind = %q, want %q", f.Kind, FrameHello)
	}
	if f, open := <-frames; open {
		t.Fatalf("want frames closed after the reset, got %+v", f)
	}
	if err, open := <-errs; open {
		t.Fatalf("want errs closed with no error after a reset, got %v", err)
	}
}

// The reset is the one read error that is not an error. A read that failed any
// other way is still reported: stop's wait is bounded by a deadline error, and a
// reader closed from under itself is a use of a closed connection.
func TestReadFramesStillReportsAReadThatFailedForAnyOtherReason(t *testing.T) {
	for name, cause := range map[string]error{
		"a deadline":       os.ErrDeadlineExceeded,
		"a closed conn":    net.ErrClosed,
		"a broken pipe":    syscall.EPIPE,
		"an unlisted fail": errors.New("the medium failed"),
	} {
		t.Run(name, func(t *testing.T) {
			frames, errs := ReadFrames(failingAfter(&bytes.Buffer{}, cause))
			if f, open := <-frames; open {
				t.Fatalf("want no frame, got %+v", f)
			}
			if err := <-errs; !errors.Is(err, cause) {
				t.Fatalf("errs = %v, want it to carry %v", err, cause)
			}
		})
	}
}

// The three ways a peer's read ends in ECONNRESET on Linux and in EOF on macOS,
// each over a real unix socket since the medium decides which. None may reach a
// reader as a failure. Neither side needs a sleep: a unix write is queued on the
// peer's socket by the time it returns.
func TestReadFramesReadsAKernelResetAsAVanishedPeer(t *testing.T) {
	vanished := func(t *testing.T, conn net.Conn, then func()) {
		t.Helper()
		frames, errs := ReadFrames(conn)
		then()
		select {
		case f, open := <-frames:
			if open {
				t.Fatalf("want no frame, got %+v", f)
			}
		case <-time.After(recvTimeout):
			t.Fatal("the reader never ended")
		}
		if err := <-errs; err != nil {
			t.Fatalf("a vanished peer ended the reader with %v, want a clean end", err)
		}
	}
	dial := func(t *testing.T, sock string) net.Conn {
		t.Helper()
		c, err := net.Dial("unix", sock)
		if err != nil {
			t.Fatalf("dial: %v", err)
		}
		t.Cleanup(func() { _ = c.Close() })
		return c
	}

	t.Run("a queued connection whose listener closes", func(t *testing.T) {
		sock := tempSocket(t)
		ln := listen(t, sock)
		client := dial(t, sock)
		vanished(t, client, func() { _ = ln.Close() })
	})

	t.Run("a connection closed over what its peer wrote and it never read", func(t *testing.T) {
		sock := tempSocket(t)
		ln := listen(t, sock)
		client := dial(t, sock)
		server, err := ln.Accept()
		if err != nil {
			t.Fatalf("Accept: %v", err)
		}
		if err := WriteFrame(client, Frame{Kind: FrameStatus}); err != nil {
			t.Fatalf("write: %v", err)
		}
		vanished(t, client, func() { _ = server.Close() })
	})

	t.Run("a peer that closes holding frames it never read", func(t *testing.T) {
		sock := tempSocket(t)
		ln := listen(t, sock)
		client := dial(t, sock)
		server, err := ln.Accept()
		if err != nil {
			t.Fatalf("Accept: %v", err)
		}
		t.Cleanup(func() { _ = server.Close() })
		if err := WriteFrame(server, Frame{Kind: FrameHello}); err != nil {
			t.Fatalf("write: %v", err)
		}
		vanished(t, server, func() { _ = client.Close() })
	})
}
