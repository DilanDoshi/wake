package ui

// ⌃Q writes FrameParkAll and a FrameStatus behind it. A daemon with nothing to stop
// reads the verb, answers it and hangs up in microseconds, so the second write can
// find the connection closed: the verb was taken, and the window must wait for the
// answer it was sent, not settle on a write error about the frame behind it (BUG-107).

import (
	"net"
	"syscall"
	"testing"
)

// afterOneWrite is a connection that takes the first frame and fails the rest.
type afterOneWrite struct {
	net.Conn
	writes int
}

func (c *afterOneWrite) Write(p []byte) (int, error) {
	if c.writes++; c.writes > 1 {
		return 0, syscall.EPIPE
	}
	return c.Conn.Write(p)
}

func TestACtrlQWhoseVerbWasWrittenIsNotFailedByTheStatusBehindIt(t *testing.T) {
	fresh(t)
	holdParkAck(t)
	conn := &afterOneWrite{Conn: newRecorder(t)}
	a := NewRoomApp(conn, Stream{}, nil).withSize(160, 30).withAgents("alex", "sydney")

	_, cmd, _ := confirmQuit(t, a)

	for _, msg := range loopMessages(cmd) {
		if settled, ok := msg.(parkAllMsg); ok {
			t.Fatalf("⌃Q settled with %v although the daemon had the verb: the exit line would say it could not confirm", settled.err)
		}
	}
	if conn.writes != 2 {
		t.Errorf("⌃Q made %d writes, want the verb and the status behind it", conn.writes)
	}
}
