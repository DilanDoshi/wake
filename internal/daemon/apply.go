// One agent's stdin path: the queue a client's frames wait on, the goroutine
// that drains it, and what applying each frame means. Split from agent.go at
// the subject seam - what the daemon *knows* about a session stays there, and
// what it *writes* to one is here - with agent.go against the 800-line hard
// max.

package daemon

import (
	"errors"
	"fmt"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// agentQueue is how many stdin-bound frames may be waiting for one agent.
// Deep enough for a human typing ahead and answering permission prompts,
// shallow enough that an agent which stopped reading its stdin says so
// instead of hoarding.
const agentQueue = 64

// pending is one stdin-bound frame and the client that asked for it, so a
// failure is reported to whoever can do something about it.
//
// probe marks a daemon-originated probe (probe.go) and says which: a bare
// local command with no client behind it. It is sent like any other line but
// reports to nobody, counts as no turn, and opens the suppression window that
// keeps its reply off every client.
type pending struct {
	from  *client
	frame rpc.Frame
	probe probeKind

	// resume marks the daemon's own "continue" to an agent a usage limit
	// stopped (usagelimit.go).
	resume *resumeAsk
}

// submit hands a stdin-bound frame to the agent that owns it. A stop is not
// queued behind what the agent was sent: it is a /quit, which interrupts, stops
// and ends by force what ignores both, on goroutines of its own (quitAgent).
func (s *server) submit(c *client, f rpc.Frame) {
	s.withAgent(c, f, func(a *agent) error {
		if f.Kind == rpc.FrameStop {
			return s.quitAgent(a)
		}
		return a.submit(c, f)
	})
}

// submit queues one stdin-bound frame for this agent.
//
// A full queue is an error rather than a wait: the queue filling means this
// agent has stopped reading its stdin, and blocking here would park the
// client's read goroutine on exactly the agent it can no longer control.
func (a *agent) submit(from *client, f rpc.Frame) error {
	select {
	case <-a.gone:
		return fmt.Errorf("session %s has ended", a.id)
	default:
	}
	select {
	case a.in <- pending{from: from, frame: f}:
		return nil
	default:
		return fmt.Errorf("session %s is not reading its input: %d messages already queued", a.id, agentQueue)
	}
}

// serveInput performs this agent's stdin writes, one at a time and in the
// order they were queued.
//
// One at a time because two frames interleaved on stdin is a line claude
// cannot parse, and an unparseable line kills the process. In order because
// two messages to one agent that swap places are two turns in the wrong
// order.
func (a *agent) serveInput() {
	for {
		select {
		case <-a.gone:
			return
		case p := <-a.in:
			a.apply(p)
		}
	}
}

// apply writes one frame to the agent and reports a failure to the client
// that asked for it.
func (a *agent) apply(p pending) {
	var err error
	switch p.frame.Kind {
	case rpc.FrameSend:
		if p.probe != notProbe {
			a.sendProbe(p)
			return
		}
		if p.resume != nil {
			a.sendResume(*p.resume)
			return
		}
		if p.frame.Shell != nil {
			err = a.sendShell(*p.frame.Shell, p.frame.MessageID)
			break
		}
		// Both marked before the write: its reply can reach fanOut before this
		// returns. A failed write leaves claude's name unknown, fail-safe, and
		// takes back only the turn it marked.
		a.noteRenameSent(p.frame.Text)
		owed := a.noteSent()
		a.markUnstarted(p.frame.MessageID)
		if err = a.sess.Send(p.frame.Text, p.frame.Images, p.frame.MessageID, p.frame.Now); err != nil {
			a.unsent(owed)
			a.markTaken(p.frame.MessageID)
		} else if a.noteEffort(p.frame.Text) || a.noteModel(p.frame.Text) {
			// An /effort or a /model just changed what the session runs as; the
			// same bare-/model probe confirms both the level and the model back.
			// noteSent marked this turn owed, so wantProbe defers it to the
			// turn's own end rather than sending it into the turn that changed it.
			a.wantProbe()
		}
	case rpc.FrameAllow:
		err = a.allow(p)
	case rpc.FrameAnswer:
		if err = a.sess.AnswerQuestion(p.frame.RequestID, p.frame.UpdatedInput, p.frame.Answers); err == nil {
			a.noteAnswered(p.frame.RequestID)
		}
	case rpc.FrameDeny:
		if err = a.sess.DenyTool(p.frame.RequestID, p.frame.Reason); err == nil {
			a.noteAnswered(p.frame.RequestID)
		}
	case rpc.FrameRecall:
		err = a.sess.Recall(p.frame.RequestID, p.frame.MessageID)
	case rpc.FrameInterrupt:
		// The minted request_id is discarded, deliberately. Nothing here has a
		// question outstanding to match the receipt against - the receipt goes
		// to every attached client on the event stream, carrying that id, and
		// a client that wants to correlate one has it. Holding it here would
		// be state with no reader, and the liveness policy needs none of it:
		// an aborted turn still ends with a turn end, which is what clears
		// what this agent owes. It also ends a usage-limit stop: whatever the
		// limit cut off is not to be continued for an operator saying stop.
		a.dropLimit()
		_, err = a.sess.Interrupt()
	case rpc.FrameMode:
		// Refused while an ask is outstanding. internal/ui makes the same
		// check so it can give the operator a sentence, but it reads a fleet
		// report - the ask can be raised here after that report went out and
		// before the keystroke arrives. This agent is holding the ask, so it
		// needs to ask nobody; what stays open is only the process's own
		// asynchrony, an ask already in flight on stdout when this frame
		// reaches stdin, which no check on this side of the pipe can close.
		//
		// The verdict itself is ui.modeWouldRaceAnAsk's: what happens to an
		// outstanding permission request when the mode changes under it is
		// unrecorded (permission-mode-findings.md §9 item 3), and the operator
		// is mid-decision on a card.
		if a.blockedOnAsk() {
			a.refuse(p, errors.New("this session is stopped on a permission request; answer or withdraw it before changing its permissions"))
			return
		}
		// Bypass is reachable only for an agent the operator opted in, and claude
		// would refuse it anyway in words about a flag Wake never offers.
		if p.frame.Mode == core.PermissionModeBypass && !a.currentBypass() {
			a.refuse(p, errors.New("this agent was not started allowing bypass permissions: start it with --bypass-permissions"))
			return
		}
		// The minted request_id is discarded for FrameInterrupt's reason: the
		// receipt reaches every attached client on the event stream carrying
		// that id, and a client that wants to correlate one has it. Holding it
		// here would be state with no reader.
		//
		// Nothing is recorded about the mode either, and that is the point of
		// the design rather than an omission. The mode is a property of the
		// running process, not of the session: it does not survive a park
		// (permission-mode-findings.md §8), and every turn's init reports the
		// real one. A remembered mode here would be a second answer that could
		// go stale, on the one question this feature exists to stop lying about.
		_, err = a.sess.SetMode(p.frame.Mode)
	case rpc.FrameRewind:
		// Refused while an ask is outstanding, on FrameMode's own guard and
		// for the same reason: this agent is holding the ask, so it needs to
		// ask nobody, and the operator is mid-decision on a card a rewind
		// would pull the rug out from under.
		if a.blockedOnAsk() {
			a.refuse(p, errors.New("this session is stopped on a permission request; answer or withdraw it before rewinding"))
			return
		}
		// The minted request_id is discarded for FrameMode's reason: the
		// receipt reaches every attached client on the event stream carrying
		// that id, and a client that wants to correlate one has it.
		err = a.rewind(p.frame.RewindTarget, p.frame.RewindLastSeen)
	case rpc.FrameRewindPreview:
		err = a.rewindFiles(p) // a preview writes nothing to disk, so an ask does not bar it
	case rpc.FrameRewindFiles, rpc.FrameRewindBoth:
		if refusal := a.restoreRefusal(); refusal != nil {
			a.refuse(p, refusal)
			return
		}
		err = a.rewindFiles(p)
	case rpc.FrameStopRun:
		// Addressed by task id, and runningWorkflow is the one gate: an unknown
		// id, a dispatch of a different kind (a subagent, a shell) and an
		// already-ended workflow all fail it alike, so none of them reaches
		// stdin - only a task this agent still holds as a running workflow gets
		// a stop_task.
		var id string
		if p.frame.Workflow != nil {
			id = p.frame.Workflow.Task
		}
		if id == "" {
			a.refuse(p, errors.New("a workflow stop needs a task id"))
			return
		}
		if !a.runningWorkflow(id) {
			a.refuse(p, fmt.Errorf("no running workflow %s", id))
			return
		}
		_, err = a.sess.StopTask(id)
	case rpc.FrameMCPList, rpc.FrameMCPReconnect, rpc.FrameMCPEnable, rpc.FrameMCPDisable,
		rpc.FrameMCPSignIn, rpc.FrameMCPCallback, rpc.FrameMCPSignOut:
		err = a.askMCP(p)
		if p.from == nil { // the daemon's own ask has nobody to tell; see handshake
			if err != nil {
				logf("wake: session %s: %v", a.id, err)
			}
			return
		}
		if errors.Is(err, core.ErrNotWritten) {
			a.refuse(p, err)
			return
		}
	case rpc.FramePark:
		if a.isQuitting() {
			a.refuse(p, fmt.Errorf("session %s is being quit, so it cannot be parked", a.id))
			return
		}
		// The label before the stop, never after: retire runs the moment the
		// events channel closes, which can be before this function returns.
		a.beginPark()
		err = a.stopWorld()
	default:
		a.refuse(p, fmt.Errorf("frame kind %q is not something an agent can be sent", p.frame.Kind))
		return
	}
	if err != nil {
		if !errors.Is(err, core.ErrNotWritten) {
			// A failed write to a session nobody stopped is proof enough to
			// *report* it and deliberately not enough to reclaim it: EPIPE says
			// stdin has no reader, which is not the same as the process being
			// gone, and reclaiming kills a process group. The watchdog asks the
			// OS and is the only caller that may (docs/notes/bugs.md BUG-17).
			// Nothing is lost by waiting: an agent that really is gone stays
			// eligible for probeQuietAgents even after this report.
			//
			// noteUnreachable's own guard is the single answer to "was this
			// session stopped", which is why stop and park carry no exemption
			// here: agent.stop sets stopped before the call that can fail.
			//
			// ErrNotWritten is the case that is not that. core refuses some
			// frames before a byte reaches stdin - an answer with a choice
			// missing is the routine one, since it is assembled from what an
			// operator did - and reading a refusal as a failed write would
			// report a healthy blocked agent as silent, on the one path where
			// the operator is already looking at it.
			a.noteUnreachable(err)
		}
		logf("wake: session %s: %v", a.id, err)
		p.from.enqueue(errorFrame(a.id, err.Error()))
	}
}

// refuse reports a frame this agent will not apply. Nothing was written to the
// process, so it is never evidence the process is gone: marking the agent
// unreachable over the daemon's own sentence turns a healthy session silent -
// with an unnecessary OS probe schedule - while an operator is looking at it.
func (a *agent) refuse(p pending, err error) {
	logf("wake: session %s: %v", a.id, err)
	p.from.enqueue(errorFrame(a.id, err.Error()))
}

// answerLost is what a client is told when an allow settled an ask that had
// questions on it.
//
// It says what happened rather than what went wrong, because nothing did go
// wrong from any other angle: the frame was well formed, the tool ran, and the
// turn ends subtype "success" with permission_denials empty. The model was
// simply told nobody answered. Before this the whole event was invisible -
// there is no field anywhere on Claude's wire that reports it, and the operator
// would watch their agent carry on as though they had not replied.
//
// It is Wake's own English on purpose: the CLI's sentence for this is Claude's
// wire vocabulary and does not belong outside the airlock.
const answerLost = "a question was approved without an answer, so the agent was told nobody answered it"

// allow answers a permission ask with yes, and reports the one case where yes
// is not the whole answer.
//
// The allow still goes out. Refusing it would leave the agent stopped dead on
// an ask with nothing but deny and interrupt left to offer, which is a worse
// failure than the one being reported and lands on an operator who did nothing
// wrong. So the frame is delivered, exactly as before, and the loss is said out
// loud instead of being the silence it was.
func (a *agent) allow(p pending) error {
	lost := a.awaitsChoice(p.frame.RequestID)
	if err := a.sess.AllowTool(p.frame.RequestID, p.frame.UpdatedInput); err != nil {
		return err
	}
	a.noteAnswered(p.frame.RequestID)
	if lost {
		logf("wake: session %s: %s", a.id, answerLost)
		p.from.enqueue(errorFrame(a.id, answerLost))
	}
	return nil
}

// sendShell writes a `!cmd` the operator ran as a turn, owed like any send. It
// carries no typed text, so the rename, effort and model notes have none to read.
func (a *agent) sendShell(run rpc.ShellRun, messageID string) error {
	owed := a.noteSent()
	err := a.sess.SendShell(run.Command, run.Output, messageID)
	if err != nil {
		a.unsent(owed)
	}
	return err
}
