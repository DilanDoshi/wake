package daemon

// A live assistant or user event now carries its record's uuid as MessageID
// (core.Event.MessageID). The daemon reads MessageID as a send's stamp from
// lifecycle events alone, and these hold that it still does: a record's uuid
// that happens to equal a stamp moves nothing.

import (
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

func TestALiveRecordNamingAnUnstartedStampLeavesItUnstarted(t *testing.T) {
	a := &agent{id: idAlpha}
	a.markUnstarted("stamp-1")

	for _, kind := range []core.EventKind{core.KindAssistantText, core.KindUserText, core.KindToolUse, core.KindToolResult} {
		a.observe(core.Event{Kind: kind, SessionID: idAlpha, MessageID: "stamp-1", Text: "hello"})
		if _, held := a.unstarted["stamp-1"]; !held {
			t.Fatalf("a live %s event under the stamp cleared it from unstarted: only the message's own lifecycle may", kind)
		}
	}

	// The control: the lifecycle event that does start it.
	a.observe(core.Event{Kind: core.KindMessageState, SessionID: idAlpha, MessageID: "stamp-1", Text: "started"})
	if _, held := a.unstarted["stamp-1"]; held {
		t.Error("the message's started lifecycle left it unstarted: the check above proves nothing")
	}
}

func TestALiveRecordUnderAWakeupsIDNeitherStartsNorEndsTheLoop(t *testing.T) {
	selfPaced := foldLoop(loopState{}, core.LoopOp{Kind: core.LoopSelfPaced, DelaySeconds: 60}, time.Now())
	started := foldWakeup(selfPaced, core.Event{Kind: core.KindMessageState, MessageID: "w1", Text: "started", LoopWakeup: true}, false)

	for _, kind := range []core.EventKind{core.KindAssistantText, core.KindUserText} {
		// Text "completed" is the lifecycle's word: a record saying it is prose.
		after := foldWakeup(started, core.Event{Kind: kind, MessageID: "w1", Text: "completed"}, false)
		if after != started {
			t.Errorf("a live %s event under the wakeup's id changed the loop: %+v, was %+v", kind, after, started)
		}
	}
	lone := foldWakeup(selfPaced, core.Event{Kind: core.KindAssistantText, MessageID: "w2", LoopWakeup: true, Text: "started"}, false)
	if lone != selfPaced {
		t.Errorf("a live record flagged as a wakeup started one: %+v", lone)
	}
}
