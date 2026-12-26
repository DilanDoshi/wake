package daemon

// The `/` menu's second column, asked for: a window sends FrameCommandNotes the
// first time a `/` menu opens for a session and is answered alone with the menu
// line of each command claude gave words for. The words come off the initialize
// handshake (core.SessionFacts.CommandNotes), which only this daemon sees; they
// ride no report, since a report goes to every window and holds every agent's list.

import (
	"slices"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// askCommandNotes answers a window's FrameCommandNotes: at once for a session the
// daemon does not hold (nothing to wait for), else from the agent.
func (s *server) askCommandNotes(c *client, f rpc.Frame) {
	if a, ok := s.agent(f.SessionID); ok {
		a.askCommandNotes(c)
		return
	}
	c.enqueue(rpc.Frame{Kind: rpc.FrameCommandNotesReply, SessionID: f.SessionID})
}

// askCommandNotes answers c with this agent's notes once its handshake has, which
// is at once when it already has. A window asking a moment after the spawn waits
// here rather than taking an empty list for the answer.
func (a *agent) askCommandNotes(c *client) {
	a.mu.Lock()
	if !a.handshook {
		if !slices.Contains(a.noteAskers, c) {
			a.noteAskers = append(a.noteAskers, c)
		}
		a.mu.Unlock()
		return
	}
	notes := a.commandNotes
	a.mu.Unlock()
	c.enqueue(a.commandNotesReply(notes))
}

// handshakeDone keeps what the handshake's reply gave - nothing, for a refused one -
// and answers every window that asked before it came. The notes are this process's:
// a wake makes a new agent and a new handshake.
func (a *agent) handshakeDone(notes []core.CommandNote) {
	a.mu.Lock()
	a.commandNotes, a.handshook = notes, true
	askers := a.noteAskers
	a.noteAskers = nil
	a.mu.Unlock()
	for _, c := range askers {
		c.enqueue(a.commandNotesReply(notes))
	}
}

func (a *agent) commandNotesReply(notes []core.CommandNote) rpc.Frame {
	return rpc.Frame{Kind: rpc.FrameCommandNotesReply, SessionID: a.id, CommandNotes: notes}
}
