package daemon

// Carrying one session's events to every attached client - split from spawn.go
// when the effort-probe wiring pushed that file past the hard max. The subject
// is its own: spawn.go starts a process, this forwards what the process says.

import (
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// fanOut carries one session's events to every attached client, so a
// reattaching TUI joins the same stream.
//
// The frame is addressed by the id Wake spawned under, not by the id on the
// event. Those differ after a /clear, which mints a new session id mid-process
// - and a client keyed on the frame would watch its session vanish and a
// stranger appear. The event keeps whatever core stamped it with, so nothing
// is lost: re-keying the roster is the registry's job (Phase 3) and this is
// the id every client already holds.
func (s *server) fanOut(a *agent) {
	defer s.retire(a)
	for ev := range a.sess.Events() {
		now := time.Now() // as the event arrived: a stop's time, or an answer's
		// Claude's own name, off every /rename reply - the operator's or a
		// probe's - before a probe's is swallowed below.
		a.noteRenamed(ev)
		// A probe's reply is consumed here, before observe and before the
		// broadcast, so it never touches this agent's state and never reaches a
		// client. What it was asked for is carried out by absorbed.
		if s.absorbed(a, ev) {
			continue
		}
		if a.handshakeAnswered(ev) {
			// It may have taught the agent its commands, which a client learns only
			// from a report - no event is replayed - and a state change is not
			// coming for an agent that has not been asked anything.
			s.pushStatus()
			continue
		}
		// A /clear's successor is learned here and no status push follows it, so
		// the park-ready file is told now rather than at the next state change.
		if a.observe(ev) {
			s.noteReady(a)
		}
		// Claude's own word on what the session is doing is read into the state and
		// drawn nowhere, so it reaches no client: only the report it may change does.
		if ev.Kind == core.KindSessionState {
			if a.changed() {
				s.pushStatus()
			}
			// A stopped agent's resume waits out a turn claude runs itself, and its
			// result arrives before this word: nothing else says the turn is over.
			if ev.ClaudeState() == core.SessionIdle && a.usageStopped() {
				s.limitHit()
			}
			continue
		}
		s.noteWorldEvent(a, ev)
		s.spend.note(a.id, ev)
		// Before the broadcast, so the resume is armed by the time a client
		// draws the limit; a turn end on a stopped agent may free it to resume.
		if a.noteLimit(ev, now) || (ev.Kind == core.KindTurnEnd && a.usageStopped()) {
			s.limitHit()
		}
		if ev.ModelOutput() {
			s.apiAnswered(now) // any agent's, a subagent's too: the API answers
		}
		a.holdRewindReceipt(ev) // before any window can re-read what it rewound
		// One Event, one pointer, shared by every client's copy of the
		// frame. Nothing mutates an Event after the airlock decodes it, and
		// at 30 sessions a copy per client per event is the difference
		// between fan-out being free and being the bottleneck. A workflow's
		// start is the one copied, to keep its script here (forClients), and a
		// send by address another, to name who it reached (addressed).
		out := s.addressed(forClients(a.located(ev)))
		f := rpc.Frame{Kind: rpc.FrameEvent, SessionID: a.id, Event: &out}
		switch c, asked := a.mcpAsker(ev); {
		case asked && c == nil:
			a.connectorsReported(ev) // the daemon's own ask; see handshake
		case asked:
			c.enqueue(f) // an MCP answer or a preview is its asker's alone; see askMCP
		default:
			s.broadcast(f)
		}
		if notReady, ok := a.loginNotReady(ev, now); ok { // after the failure it answers
			s.broadcast(rpc.Frame{Kind: rpc.FrameEvent, SessionID: a.id, Event: &notReady})
		}
		a.continueRewind(ev)

		// The account's session window, off any agent's API response: one push
		// when what the report says moves, so a fleet at 47% pushes once.
		if s.usage.note(ev, now) {
			s.pushStatus()
		}

		// An ask, an answer and a turn end each change what the roster draws
		// and what ⇧⇥ can find. Left to watchLiveness, that took up to one
		// 30-second tick, so an agent blocked on a permission request read as
		// idle and "next blocked" said nothing was waiting on anybody.
		//
		// After the event, never before it: the report names the ask by id and
		// the event is what carries what it is asking.
		//
		// changed() records the state it announces, so the watchdog does not
		// repeat this, and it broadcasts on a transition rather than per event.
		if a.changed() {
			s.pushStatus()
		}

		// The session's init is the header of the operator's first turn (init
		// is a turn header - session.go), so this is where the startup effort
		// probe is requested rather than sent: wantProbe defers it behind that
		// turn. Fires once; the /effort re-probe is requested from apply.
		if a.firstInit(ev) {
			a.wantProbe()
		}

		// Where a deferred probe fires: after observe has cleared owed for
		// this turn, never from inside it, which holds a.mu.
		if ev.Kind == core.KindTurnEnd {
			a.probeIfWanted()
			s.prTurnEnded(a) // the sidebar's word for its pull request, asked of GitHub: an event, not a timer
		}
	}
}
