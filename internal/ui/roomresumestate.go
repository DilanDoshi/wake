package ui

// How a live resume's line in main chat is told (decisions.md, 2026-12-21).
//
// The daemon announces a resume the moment it writes the "continue", and nothing
// then says the agent took it: a login's resume can reach a process that cannot take
// the new login yet and fail "Not logged in" in 50 ms, and the line had already said
// "resumed". So a line the daemon has just written (core.Event.Resuming) says
// "resuming" and is redrawn in place - its one row, as the count redraws it - when
// what happened is known: "resumed" on the agent's own model output, the daemon's word
// and its real next try when the new login was not ready, "stopped again" when the
// resumed turn failed some other way. A line read back off disk was never told as
// under way, so it draws as it always did.

import (
	"fmt"
	"maps"
	"slices"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// resumeState is how one resume's head line is told.
type resumeState uint8

const (
	resumeSettled resumeState = iota // the agent spoke: resumed
	resumeTrying                     // written, no answer yet
	resumeWaiting                    // the login was not ready; resumeNote.wait to the next try, none if zero
	resumeStopped                    // the resumed turn failed some other way
)

// resumeNote is a head line's telling: its state, and for resumeWaiting the wait.
type resumeNote struct {
	state resumeState
	wait  time.Duration
}

const (
	resumingLead      = "↻ resuming "
	resumingTail      = "…"
	loginNotReadyTell = ": the new login isn't ready yet - trying again in %s"
	loginGaveUpTell   = ": the new login isn't ready - stopped trying until the next login or the reset"
	stoppedAgainTell  = " - and stopped again"
)

var resumeAfters = [...]string{resumedByLimit: autoResumedAfter, resumedByReconnect: autoReconnectedAfter, resumedByReopen: autoReopenedAfter}

// resumeWords is a resume's line as told, without its count.
func resumeWords(ev core.Event, a Agent, n resumeNote) string {
	cause := resumeCauseOf(ev.MessageID)
	switch n.state {
	case resumeTrying:
		return resumingLead + a.Name + resumeAfters[cause] + resumingTail
	case resumeWaiting:
		if n.wait <= 0 {
			return autoResumedLead + a.Name + loginGaveUpTell
		}
		return autoResumedLead + a.Name + fmt.Sprintf(loginNotReadyTell, waitText(n.wait))
	case resumeStopped:
		return autoResumedText(ev, a) + stoppedAgainTell
	default:
		return autoResumedText(ev, a)
	}
}

// waitText is a pause as short as it can be said: 15s, 1m, 5m, and the long form
// for one that is neither.
func waitText(d time.Duration) string {
	if d >= time.Minute && d%time.Minute == 0 {
		return fmt.Sprintf("%dm", int(d/time.Minute))
	}
	return elapsedText(d)
}

// headNote is how a line about to be appended is told: as under way when it is a
// live resume that opens a run, and never otherwise.
func headNote(ev core.Event, st resumeStep) (resumeNote, bool) {
	if st.action == resumeHeads && ev.Resuming {
		return resumeNote{state: resumeTrying}, true
	}
	return resumeNote{}, false
}

// toldAfter is the room after line was appended: its head told as it was drawn,
// and the head of the run a failed turn's marker ended told as stopped.
func (r Room) toldAfter(line roomLine, note resumeNote, told bool, step resumeStep) Room {
	if told {
		r.notes = withNote(r.notes, line.id, note)
	}
	if step.stops {
		r = r.told(step.head, resumeNote{state: resumeStopped}, resumeTrying)
	}
	return r
}

// withNote is notes holding note for id, copied on write.
func withNote(notes map[uint64]resumeNote, id uint64, note resumeNote) map[uint64]resumeNote {
	next := maps.Clone(notes)
	if next == nil {
		next = map[uint64]resumeNote{}
	}
	next[id] = note
	return next
}

// noteResume is what an agent's event does to how its open resume line is told:
// the daemon's word that the login was not ready, or its own model output. A
// subagent's output is not the agent's, and a local command's reply ran none.
func (r Room) noteResume(id string, ev core.Event) Room {
	run, open := r.runs[id]
	if !open || run.head < r.said.first() || ev.Subagent != nil {
		return r
	}
	switch {
	case ev.Notice == core.NoticeLoginNotReady && ev.Retry != nil:
		return r.told(run.head, resumeNote{state: resumeWaiting, wait: ev.Retry.Delay}, resumeTrying, resumeWaiting, resumeStopped)
	case ev.ModelOutput():
		return r.told(run.head, resumeNote{state: resumeSettled}, resumeTrying, resumeWaiting, resumeStopped)
	}
	return r
}

// told retells the head at said index idx as next and redraws its row in place,
// when it is being told and in one of the states from.
func (r Room) told(idx int, next resumeNote, from ...resumeState) Room {
	head := r.said.at(idx)
	cur, told := r.notes[head.id]
	if !told || cur == next || !slices.Contains(from, cur.state) {
		return r
	}
	r.notes = withNote(r.notes, head.id, next)
	if head.rows == 0 { // a focus hides it; it is told as it is shown
		return r
	}
	r.tr = r.tr.rewritten(r.lastRowOf(idx), r.blockWidth(), r.drawn(head, false).text)
	return r
}

// hasResumeRun reports whether any chat holds an open resume line for the agent,
// map lookups only: the model-output hook runs on every event.
func (a App) hasResumeRun(id string) bool {
	if _, open := a.room.runs[id]; open {
		return true
	}
	for _, chat := range a.teamChats {
		if _, open := chat.runs[id]; open {
			return true
		}
	}
	return false
}

// observeResume tells every chat's open resume line what the agent's event means
// for it (noteResume). The line is the room's alone: a conversation draws each
// resume as the record it is.
func (a App) observeResume(id string, ev core.Event) App {
	if ev.Notice != core.NoticeLoginNotReady && !ev.ModelOutput() || !a.hasResumeRun(id) {
		return a
	}
	return a.eachRoomKept(func(r Room) Room { return r.noteResume(id, ev) })
}
