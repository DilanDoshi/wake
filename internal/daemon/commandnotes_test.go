package daemon

import (
	"slices"
	"sync"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// The `/` menu's second column is asked for once, by the window that opens the
// menu, and answered to that window alone: the notes ride no report, since a
// report goes to every window and holds every agent's list.

var handshakeNotes = []core.CommandNote{{Name: "compact", Text: "Summarize so far"}, {Name: "deploy", Text: "Ship it"}}

func notesClient() *client { return &client{out: make(chan rpc.Frame, clientQueue)} }

func freshNotesAgent() *agent {
	a := newAgent(idAlpha, "sydney", "dev-5748", spawnedIn, "",
		core.NewSession(core.Config{SessionID: idAlpha}), func() {})
	a.initID = "init-1"
	return a
}

func handshakeReplyWith(notes []core.CommandNote) core.Event {
	return core.Event{Kind: core.KindControlReceipt, RequestID: "init-1",
		Session: &core.SessionFacts{SlashCommands: []string{"compact", "deploy"}, CommandNotes: notes}}
}

func gotNotes(t *testing.T, c *client) rpc.Frame {
	t.Helper()
	select {
	case f := <-c.out:
		return f
	default:
		t.Fatal("no frame was queued for the window")
		return rpc.Frame{}
	}
}

func TestAnAskAfterTheHandshakeIsAnsweredAtOnce(t *testing.T) {
	a := freshNotesAgent()
	a.handshakeAnswered(handshakeReplyWith(handshakeNotes))

	c := notesClient()
	a.askCommandNotes(c)
	f := gotNotes(t, c)
	if f.Kind != rpc.FrameCommandNotesReply || f.SessionID != idAlpha {
		t.Fatalf("the answer is %s for %q, want %s for %s", f.Kind, f.SessionID, rpc.FrameCommandNotesReply, idAlpha)
	}
	if !slices.Equal(f.CommandNotes, handshakeNotes) {
		t.Errorf("notes = %v, want %v", f.CommandNotes, handshakeNotes)
	}
}

// A window that asks a moment after the agent started is answered when the
// handshake is, never with an empty list it would take for the whole answer.
func TestAnAskBeforeTheHandshakeWaitsForIt(t *testing.T) {
	a := freshNotesAgent()
	c, other := notesClient(), notesClient()
	a.askCommandNotes(c)
	a.askCommandNotes(c) // the same window twice is one answer
	if len(c.out) != 0 {
		t.Fatalf("answered before the handshake had: %v", <-c.out)
	}
	a.handshakeAnswered(handshakeReplyWith(handshakeNotes))

	if f := gotNotes(t, c); !slices.Equal(f.CommandNotes, handshakeNotes) {
		t.Errorf("notes = %v, want %v", f.CommandNotes, handshakeNotes)
	}
	if len(c.out) != 0 {
		t.Errorf("a window asking twice was answered %d times", len(c.out)+1)
	}
	if len(other.out) != 0 {
		t.Error("a window that never asked was answered")
	}
}

// A refused handshake loaded nothing, and says so to whoever waited: an empty
// answer, so the window stops waiting and the menu keeps Wake's own lines.
func TestARefusedHandshakeAnswersAWaitingWindowEmpty(t *testing.T) {
	a := freshNotesAgent()
	c := notesClient()
	a.askCommandNotes(c)
	a.handshakeAnswered(core.Event{Kind: core.KindControlReceipt, RequestID: "init-1",
		Control: &core.ControlResult{Error: "not now"}})

	f := gotNotes(t, c)
	if f.Kind != rpc.FrameCommandNotesReply || len(f.CommandNotes) != 0 {
		t.Errorf("answer = %s with %v, want an empty reply", f.Kind, f.CommandNotes)
	}
}

// A session the daemon does not hold answers empty at once: the window asked
// about an agent that ended, and waiting would be forever.
func TestAnAskAboutNoSessionIsAnsweredEmpty(t *testing.T) {
	s := &server{}
	c := notesClient()
	s.askCommandNotes(c, rpc.Frame{Kind: rpc.FrameCommandNotes, SessionID: "nobody"})
	f := gotNotes(t, c)
	if f.Kind != rpc.FrameCommandNotesReply || f.SessionID != "nobody" || len(f.CommandNotes) != 0 {
		t.Errorf("answer = %+v, want an empty reply for nobody", f)
	}
}

// Over the real socket: a window that asks is answered with the words the agent's handshake
// carried, a command it gave none for is absent, and a window that never asked is not told.
func TestAWindowAsksForACommandsWordsOverTheSocket(t *testing.T) {
	fakeClaudeOnPath(t, "handshake")
	d := startDaemon(t)
	asker, bystander := attach(t, d.socket), attach(t, d.socket)
	asker.spawn(idAlpha, "sydney")
	asker.pushedCommands(idAlpha, handshakeCommands)

	asker.send(rpc.Frame{Kind: rpc.FrameCommandNotes, SessionID: idAlpha})
	f := asker.await("the answer to its ask", func(f rpc.Frame) bool { return f.Kind == rpc.FrameCommandNotesReply })
	want := []core.CommandNote{{Name: handshakeCommands[0], Text: "words of " + handshakeCommands[0]}}
	if f.SessionID != idAlpha || !slices.Equal(f.CommandNotes, want) {
		t.Errorf("answer = %q %v, want %q %v", f.SessionID, f.CommandNotes, idAlpha, want)
	}
	bystander.send(rpc.Frame{Kind: rpc.FrameStatus})
	bystander.await("the status it asked for", func(f rpc.Frame) bool { return f.Kind == rpc.FrameStatusReply })
	for _, seen := range bystander.seen {
		if seen.Kind == rpc.FrameCommandNotesReply {
			t.Errorf("a window that never asked was answered: %+v", seen)
		}
	}
}

// A session whose handshake was refused answers its window empty, once the refusal is read.
func TestAWindowAskingAboutARefusedHandshakeIsAnsweredEmpty(t *testing.T) {
	fakeClaudeOnPath(t, "handshakerefused")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	c.awaitEvent(idAlpha, "refused")

	c.send(rpc.Frame{Kind: rpc.FrameCommandNotes, SessionID: idAlpha})
	f := c.await("the answer to its ask", func(f rpc.Frame) bool { return f.Kind == rpc.FrameCommandNotesReply })
	if len(f.CommandNotes) != 0 {
		t.Errorf("a refused handshake answered with words: %v", f.CommandNotes)
	}
}

// Askers arriving while the handshake lands are each answered exactly once, whichever
// side of it they fall: the check of handshook and the append to noteAskers are one lock.
func TestAskersRacingTheHandshakeAreEachAnsweredOnce(t *testing.T) {
	for range 50 {
		a := freshNotesAgent()
		clients := make([]*client, 8)
		var wg sync.WaitGroup
		for i := range clients {
			clients[i] = notesClient()
			wg.Add(1)
			go func() { defer wg.Done(); a.askCommandNotes(clients[i]) }()
		}
		a.handshakeAnswered(handshakeReplyWith(handshakeNotes))
		wg.Wait()
		for i, c := range clients {
			if got := len(c.out); got != 1 {
				t.Fatalf("client %d was answered %d times, want once", i, got)
			}
		}
	}
}
