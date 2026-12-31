package daemon

// ⌃Q's answer. The window writes FrameParkAll and a FrameStatus behind it and takes
// the first status reply as the daemon's word that the verb was read. With nothing
// live to stop, shutdown reaches closeClients in microseconds, and the reply lost
// that race on about one ⌃Q in twenty: the exit line then said "Could not confirm"
// over a fleet that had parked fine (BUG-107; deferred.md measured 15 of 25 once).

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// Thirty ⌃Qs over a fleet with nothing live, each answered before its connection
// ends by the reply to the verb itself. The window's own FrameStatus behind it is
// not sent: with nothing to stop, the daemon can close the connection between the
// two writes, and a send that fails is a test failure the daemon did not cause.
func TestEveryCtrlQOverAnEmptyFleetIsAnsweredBeforeTheConnectionEnds(t *testing.T) {
	const runs = 30
	lost := 0
	for i := 0; i < runs; i++ {
		d := startDaemon(t)
		c := attach(t, d.socket)
		c.send(rpc.Frame{Kind: rpc.FrameParkAll})
		c.awaitClose()
		answered := false
		for _, f := range append(append([]rpc.Frame{}, c.held...), c.seen...) {
			answered = answered || f.Kind == rpc.FrameStatusReply
		}
		if !answered {
			lost++
		}
		d.waitForExit(t)
	}
	if lost > 0 {
		t.Errorf("%d of %d ⌃Qs over a fleet with nothing live ended the connection before any status reply", lost, runs)
	}
}

// What is queued for a client when the daemon hangs up on it still goes out: the
// writer takes the queue, under the write deadline, and only then closes. The
// writer is started after the hang-up begins, so a queue it has not touched yet is
// the one case this asks about.
func TestAClientHungUpOnAtShutdownIsSentWhatWasQueuedForIt(t *testing.T) {
	daemonEnd, windowEnd := net.Pipe()
	c := newClient(daemonEnd)
	for _, text := range []string{"first", "second"} {
		c.enqueue(errorFrame("", text))
	}
	c.closeAfterDrain()
	written := make(chan struct{})
	go func() {
		c.write()
		close(written)
	}()

	frames, errs := rpc.ReadFrames(windowEnd)
	var got []string
	for f := range frames {
		got = append(got, f.Text)
	}
	<-errs
	<-written
	_ = windowEnd.Close()
	if len(got) != 2 || got[0] != "first" || got[1] != "second" {
		t.Errorf("the window was sent %q before the hang-up, want the two frames queued for it", got)
	}
}

// A client that takes nothing is hung up on after closeDrainWait, not waited for.
func TestAClientThatTakesNothingIsStillHungUpOn(t *testing.T) {
	daemonEnd, windowEnd := net.Pipe()
	defer func() { _ = windowEnd.Close() }()
	c := newClient(daemonEnd)
	c.enqueue(errorFrame("", "nobody reads this"))
	c.closeAfterDrain()
	go c.write() // its first write blocks: nothing reads windowEnd

	select {
	case <-c.closing:
	case <-time.After(closeDrainWait + 2*time.Second): // well inside the write deadline that would end it later
		t.Fatalf("a client that took nothing was not hung up on within %v", closeDrainWait)
	}
}

// ⌃Q's frame answers the asker where the verb is read, and before the verb is
// recorded: shutdown closes the clients microseconds after it is.
func TestCtrlQAnswersItsAskerBeforeTheVerbIsRecorded(t *testing.T) {
	s := newServer(tempSocket(t))
	c := newClient(nil)
	s.dispatch(context.Background(), c, rpc.Frame{Kind: rpc.FrameParkAll})
	select {
	case f := <-c.out:
		if f.Kind != rpc.FrameStatusReply {
			t.Errorf("⌃Q's asker was sent a %s frame, want the status reply", f.Kind)
		}
	default:
		t.Error("⌃Q's asker was sent nothing where the verb was read")
	}
	if got := s.quitReason(); got != quitPark {
		t.Errorf("⌃Q recorded %v, want the park verb", got)
	}

	body := stmtText(t, functionBody(t, "report.go", "parkAll"))
	reply, verb := strings.Index(body, "s.replyStatus("), strings.Index(body, "s.beginQuit(")
	if reply < 0 || verb < 0 || reply > verb {
		t.Errorf("parkAll answers at %d and records the verb at %d: the reply must come first, or a quit that "+
			"closes the client at once takes the reply with it:\n%s", reply, verb, body)
	}
}
