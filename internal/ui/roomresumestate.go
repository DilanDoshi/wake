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
	"strings"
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

// resumeNote is a head line's telling: whose resume it is, its state, and for
// resumeWaiting the wait. Kept only while it is being told: a settled line is
// drawn as any other and has none.
type resumeNote struct {
	agent string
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

// resumedWord is the verb every resume tail opens with; what follows it is the cause.
const resumedWord = " resumed"

// resumeWords is a resume's line as told, without its count.
func resumeWords(ev core.Event, a Agent, n resumeNote) string {
	cause := resumeCauseOf(ev.MessageID)
	switch n.state {
	case resumeTrying:
		return resumingLead + a.Name + strings.TrimPrefix(resumeTails[cause], resumedWord) + resumingTail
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
		return resumeNote{agent: ev.SessionID, state: resumeTrying}, true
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
		r = r.toldAt(step.head, resumeStopped, 0, resumeTrying)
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

// noteResume is what an agent's event does to how its resume lines are told: the
// daemon's word that the login was not ready retells the newest, its own model
// output settles every one. By agent and not by the fold's run, which any line in
// its thread ends: the operator's own `continue` is the usual one, and the answer to
// it is still the resume's. A subagent's output is not the agent's, and a local
// command's reply ran none.
func (r Room) noteResume(id string, ev core.Event) Room {
	if ev.Subagent != nil {
		return r
	}
	switch heads := r.toldHeads(id); {
	case len(heads) > 0 && ev.Notice == core.NoticeLoginNotReady && ev.Retry != nil:
		return r.toldLine(heads[len(heads)-1], resumeWaiting, ev.Retry.Delay)
	case ev.ModelOutput():
		return r.settleResume(id)
	}
	return r
}

// settleResume settles every line of the agent's still being told: the agent has
// run, whatever came of the turn.
func (r Room) settleResume(id string) Room {
	for _, head := range r.toldHeads(id) {
		r = r.toldLine(head, resumeSettled, 0)
	}
	return r
}

// toldHeads is the ids of the agent's lines still being told, oldest first.
func (r Room) toldHeads(agent string) []uint64 {
	var ids []uint64
	for id, note := range r.notes {
		if note.agent == agent {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// toldLine retells the line with that id, if the room still holds it.
func (r Room) toldLine(id uint64, state resumeState, wait time.Duration) Room {
	for i := r.said.len() - 1; i >= r.said.first(); i-- { // a head is near the end
		if r.said.at(i).id == id {
			return r.toldAt(i, state, wait)
		}
	}
	return r
}

// toldAt retells the line at said index idx as state and redraws its row in place,
// when it is being told and in one of the states from (any, when none is named). A
// settled line gives up its note and is drawn as any other.
func (r Room) toldAt(idx int, state resumeState, wait time.Duration, from ...resumeState) Room {
	head := r.said.at(idx)
	cur, told := r.notes[head.id]
	next := resumeNote{agent: cur.agent, state: state, wait: wait}
	if !told || cur == next || len(from) > 0 && !slices.Contains(from, cur.state) {
		return r
	}
	r.notes = withoutNote(withNote(r.notes, head.id, next), head.id, state == resumeSettled)
	if head.rows == 0 { // a focus hides it; it is told as it is shown
		return r
	}
	r.tr = r.tr.rewritten(r.lastRowOf(idx), r.blockWidth(), r.drawn(head, false).text)
	return r
}

// withoutNote is notes less id when drop, nil once empty.
func withoutNote(notes map[uint64]resumeNote, id uint64, drop bool) map[uint64]resumeNote {
	if !drop {
		return notes
	}
	delete(notes, id) // withNote just copied it
	if len(notes) == 0 {
		return nil
	}
	return notes
}

// hasToldLine reports whether any chat holds a resume line of the agent's still
// being told, a walk of a few notes: the model-output hook runs on every event.
func (a App) hasToldLine(id string) bool {
	if len(a.room.toldHeads(id)) > 0 {
		return true
	}
	for _, chat := range a.teamChats {
		if len(chat.toldHeads(id)) > 0 {
			return true
		}
	}
	return false
}

// observeResume tells every chat's lines of the agent's what its event means for
// them (noteResume), and a turn of its own that ended without the API failing it
// settles them too: it ran, said or not. The lines are the room's alone: a
// conversation draws each resume as the record it is.
func (a App) observeResume(id string, ev core.Event) App {
	agent, _ := a.fleet.Agent(id)
	ranWell := ev.Kind == core.KindTurnEnd && ev.Subagent == nil && !agent.failed
	if ev.Notice != core.NoticeLoginNotReady && !ev.ModelOutput() && !ranWell || !a.hasToldLine(id) {
		return a
	}
	return a.eachRoomKept(func(r Room) Room {
		if ranWell {
			return r.settleResume(id)
		}
		return r.noteResume(id, ev)
	})
}
