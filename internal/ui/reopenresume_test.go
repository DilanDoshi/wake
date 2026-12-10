package ui

// The daemon's "continue" to an agent a ⌃Q left mid-turn, sent once the fleet is
// reopened (internal/daemon/reopen.go), says why it came as the other two resumes
// do, and never costs the room the agent's restored past.

import (
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const reopenedFlags = rpc.MessageResumed | rpc.MessageReopened

func reopenFrame(sessionID string) rpc.Frame {
	ev := resumeEvent(sessionID, time.Time{})
	ev.MessageID = rpc.NewMessageSend(reopenedFlags).ID()
	return rpc.Frame{Kind: rpc.FrameEvent, SessionID: sessionID, Event: &ev}
}

func TestAReopenResumeSaysTheFleetWasReopened(t *testing.T) {
	view := shown(twoAgents(t).apply(reopenFrame("s1")))
	if !strings.Contains(view, autoReopenedLabel) || strings.Contains(view, autoResumedLabel) || strings.Contains(view, autoReconnectedLabel) {
		t.Errorf("the conversation should draw the reopen line alone:\n%s", view)
	}
	view = shown(roomWithHistoryAsked(t).apply(reopenFrame("s1")))
	if !strings.Contains(view, "sydney"+autoReopenedTail) || strings.Contains(view, autoResumedTail) || strings.Contains(view, autoReconnectedTail) {
		t.Errorf("the room should draw sydney's reopen line alone:\n%s", view)
	}
}

// Restored from disk, in the room, it still says why it came and not the words.
func TestARestoredReopenResumeSaysTheFleetWasReopened(t *testing.T) {
	ev := resumeEvent("s1", clock().Add(-time.Hour))
	ev.MessageID = rpc.NewMessageSend(reopenedFlags).ID()
	view := shown(roomWithHistoryAsked(t).apply(oneReply("s1", ev)))
	if !strings.Contains(view, "sydney"+autoReopenedTail) || strings.Contains(view, "continue") {
		t.Errorf("the restored room should draw sydney's reopen line, not the words:\n%s", view)
	}
}

// Two resumes of different causes are two things that happened: the fold counts
// repeats of one cause, never a reopen into a usage limit's.
func TestAReopenResumeIsNotFoldedIntoAnotherCauses(t *testing.T) {
	foldedByCause := func(first, second byte) []string {
		r := foldRoom()
		for _, flags := range []byte{first, second} {
			ev := foldResume(foldSydney, false)
			ev.MessageID = rpc.NewMessageSend(flags).ID()
			r = r.Append(ev, foldSydney)
		}
		return rowsWith(r, "resumed after")
	}
	if got := foldedByCause(reopenedFlags, rpc.MessageResumed); len(got) != 2 {
		t.Errorf("a reopen and a usage limit's resume drew %d lines, want 2: %q", len(got), got)
	}
	if got := foldedByCause(reopenedFlags, rpc.MessageResumed|rpc.MessageReconnected); len(got) != 2 {
		t.Errorf("a reopen and a reconnect's resume drew %d lines, want 2: %q", len(got), got)
	}
	if got := foldedByCause(reopenedFlags, reopenedFlags); len(got) != 1 || !strings.Contains(got[0], "×2") {
		t.Errorf("two reopen resumes drew %q, want one line counting ×2", got)
	}
}

// The line is drawn after the agent's restored past, which is why the daemon
// holds it until the window has that history: a line drawn first makes the room
// drop the whole of the past as already on screen (roomHistoryArrived).
func TestARestoredPastSurvivesAReopenResumeDrawnAfterIt(t *testing.T) {
	long := clock().Add(-time.Hour)
	// A broadcast both agents heard, and sydney's answer to it: the public turn
	// the room restores prose inside.
	sydney := oneReply("s1",
		core.Event{Kind: core.KindUserText, SessionID: "s1", Text: "@all report", At: long},
		core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: "ran the migration", At: long.Add(time.Second)},
	)
	john := oneReply("s2", core.Event{Kind: core.KindUserText, SessionID: "s2", Text: "@all report", At: long.Add(50 * time.Millisecond)})

	after := shown(roomWithHistoryAsked(t).apply(sydney).apply(john).apply(reopenFrame("s1")))
	if !strings.Contains(after, "ran the migration") || !strings.Contains(after, "sydney"+autoReopenedTail) {
		t.Errorf("history then the reopen line should draw both:\n%s", after)
	}

	before := shown(roomWithHistoryAsked(t).apply(reopenFrame("s1")).apply(sydney).apply(john))
	if strings.Contains(before, "ran the migration") {
		t.Errorf("the room kept a past it had already spoken over: the daemon's hold is for nothing\n%s", before)
	}
}

// The two tables are indexed by the cause, so a cause added to one and not the
// other would draw an empty line: each cause a uuid can name has both words, and
// no two share them.
func TestEveryResumeCauseHasItsTailAndItsLabel(t *testing.T) {
	tails, labels := map[string]bool{}, map[string]bool{}
	for _, flags := range []byte{rpc.MessageResumed, rpc.MessageResumed | rpc.MessageReconnected, reopenedFlags} {
		cause := resumeCauseOf(rpc.NewMessageSend(flags).ID())
		if int(cause) >= len(resumeTails) || int(cause) >= len(resumeLabels) {
			t.Fatalf("flags %b name cause %d, which a table has no entry for", flags, cause)
		}
		tail, label := resumeTails[cause], resumeLabels[cause]
		if tail == "" || label == "" || tails[tail] || labels[label] {
			t.Errorf("flags %b draw tail %q and label %q: empty, or one another cause has", flags, tail, label)
		}
		tails[tail], labels[label] = true, true
	}
}
