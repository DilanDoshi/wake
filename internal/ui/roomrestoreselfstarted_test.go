package ui

// A turn claude starts itself after a broadcast closes the broadcast's turn (BUG-118): what the
// agent says in it is not public, so a restored main chat must not hold it as the broadcast's answer.
// The fixtures are hand-built from the shape of claude 2.1.358's records, with made-up content.

import (
	"slices"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestATurnClaudeStartsItselfEndsTheBroadcastTurnInARestoredMainChat(t *testing.T) {
	for _, tc := range []struct{ name, path, answer string }{
		{"a task notification", "broadcast-then-task-notification", "answering the task notification"},
		{"a scheduled wakeup", "broadcast-then-scheduled-wakeup", "answering the scheduled wakeup"},
		{"a peer's message", "broadcast-then-peer-message", "answering the peer message"},
		{"a subagent's hand-back", "broadcast-then-subagent-handback", "answering the hand-back"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := restoredFromTranscript(t, "../../testdata/transcript/"+tc.path+".jsonl")
			for _, want := range []string{"carry on", "answering the broadcast"} {
				if !slices.Contains(got, want) {
					t.Fatalf("the restored main chat holds %q, missing %q: the broadcast itself did not come back, so this asserts nothing", got, want)
				}
			}
			if slices.Contains(got, tc.answer) {
				t.Errorf("the restored main chat holds %q: %s started a turn of claude's own, and its answer came back as the broadcast's", got, tc.name)
			}
		})
	}
}

func restoredPeerMessage(at time.Time, absorbed bool, id string) core.Event {
	return core.Event{Kind: core.KindCrossSession, SessionID: "s1", FromName: "juno", Text: "ping", At: at, Absorbed: absorbed, MessageID: id}
}

// A peer's message that claude took up mid-turn joined the turn it found: it ends nothing. The
// manager's own message opens a public turn, as before.
func TestAPeersMessageEndsTheBroadcastTurnOnlyWhenItStartedOne(t *testing.T) {
	managers := rpc.NewMessageSend(rpc.MessageManager).ID()
	r := restored(
		[]core.Event{
			opener("s1", base),
			heard("s1", "answer one", base.Add(time.Second)),
			restoredPeerMessage(base.Add(2*time.Second), true, "mid-turn"),
			heard("s1", "answer two, same turn", base.Add(3*time.Second)),
			restoredPeerMessage(base.Add(4*time.Second), false, "found-idle"),
			heard("s1", "answer three, the peer's turn", base.Add(5*time.Second)),
			restoredPeerMessage(base.Add(6*time.Second), false, managers),
			heard("s1", "answer four, the manager's turn", base.Add(7*time.Second)),
		},
		[]core.Event{opener("s2", base.Add(40*time.Millisecond))},
	)
	got := texts(r)
	for text, want := range map[string]bool{
		"answer one": true, "answer two, same turn": true, "answer three, the peer's turn": false, "answer four, the manager's turn": true,
	} {
		if slices.Contains(got, text) != want {
			t.Errorf("the restored main chat holds %q: %q should be there=%v", got, text, want)
		}
	}
}

// A reopened conversation draws the records as it did before the marker, and ↑ recalls only the typed turn.
func TestAStartedTurnClaudeBeganDrawsNothingInAReopenedConversation(t *testing.T) {
	for _, path := range []string{"broadcast-then-task-notification", "broadcast-then-scheduled-wakeup", "broadcast-then-peer-message", "broadcast-then-subagent-handback"} {
		path = "../../testdata/transcript/" + path + ".jsonl"
		events := transcriptEvents(t, path, "s1")
		bare := slices.DeleteFunc(slices.Clone(events), core.Event.MessageStarted)
		draw := func(evs []core.Event) string {
			d, _ := NewDM("s1", "alex").SetSize(80, 40).restoredFrom(evs, false, nil)
			return visible(d, 80, 40)
		}
		if a, b := draw(events), draw(bare); a != b {
			t.Errorf("%s: the marker changed the conversation's drawing:\n%s\n--- without it:\n%s", path, a, b)
		}
		if got := promptsIn(events); len(got) != 1 || got[0] != "carry on" {
			t.Errorf("%s: the prompt history is %q, want only the turn the operator typed", path, got)
		}
	}
}

// A peer's message written straight after the broadcast, before the agent has said anything, is read
// with it: claude answers both once, so that answer is still the broadcast's (19 of 31,650 peer records
// on one machine have a typed prompt for a parent).
func TestAPeersMessageReadWithTheBroadcastBeforeItsAnswerLeavesThatTurnOpen(t *testing.T) {
	r := restored(
		[]core.Event{
			opener("s1", base),
			restoredPeerMessage(base.Add(time.Second), false, "read-with-it"),
			heard("s1", "one answer to both", base.Add(2*time.Second)),
		},
		[]core.Event{opener("s2", base.Add(40*time.Millisecond))},
	)
	if got := texts(r); !slices.Contains(got, "one answer to both") {
		t.Errorf("the restored main chat holds %q: a peer's message read with the broadcast ended its turn before the agent had answered it", got)
	}
}

// A turn opening starts the agent's silence over: a peer's message that follows it before any answer was
// read with it, however much the agent said in the turn before.
func TestEveryTurnThatOpensStartsTheAgentsSilenceOver(t *testing.T) {
	at := func(s float64) time.Time { return base.Add(time.Duration(s * float64(time.Second))) }
	for name, tc := range map[string]struct{ opens, theirs []core.Event }{
		"a second broadcast": {
			[]core.Event{typed("s1", "@all and again", at(2))},
			[]core.Event{typed("s2", "@all and again", at(2.04))},
		},
		"a bang main chat aimed": {[]core.Event{recordOf("s1", "true", "", at(2), true)}, nil},
		"the daemon's resume": {
			[]core.Event{{Kind: core.KindUserText, Notice: core.NoticeAutoResumed, SessionID: "s1", Text: "continue", At: at(2), MessageID: rpc.NewMessageSend(rpc.MessageResumed).ID()}}, nil},
		"the manager's message": {[]core.Event{restoredPeerMessage(at(2), false, rpc.NewMessageSend(rpc.MessageManager).ID())}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			first := append([]core.Event{opener("s1", base), heard("s1", "answer one", at(1))}, tc.opens...)
			first = append(first, restoredPeerMessage(at(3), false, "read-with-it"), heard("s1", "answer two", at(4)))
			r := restored(first, append([]core.Event{opener("s2", at(0.04))}, tc.theirs...))
			if got := texts(r); !slices.Contains(got, "answer two") {
				t.Errorf("the restored main chat holds %q: a peer's message read with %s, before the agent answered it, ended that turn", got, name)
			}
		})
	}
}
