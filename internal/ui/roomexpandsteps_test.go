package ui

// ⌃E in main chat and the team chats takes three presses (owner's 2027-01-01
// ruling): the first opens what agents said to the operator, the second opens
// the messages agents sent each other too, the third folds everything back and
// drops what a click opened. A click still opens one line.

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	stepReplyTail = "REPLY_TAIL"
	stepPeerTail  = "peer-05" // the last row of peerMessage(peerFoldRows+3), folded away at three
)

// roomWithAReplyAndAPeer holds one long reply and one folded peer message, both
// drawn as pointers.
func roomWithAReplyAndAPeer(t *testing.T) Room {
	t.Helper()
	r := NewRoom().SetSize(80, 200)
	r = r.Append(core.Event{Kind: core.KindAssistantText, Text: longRoomReply(stepReplyTail)}, Agent{Name: "sydney"})
	r = r.Append(peerMessage(peerFoldRows+3), Agent{Name: "planner"})
	if out := roomShown(r, 80, 200); strings.Contains(out, stepReplyTail) || strings.Contains(out, stepPeerTail) {
		t.Fatalf("the room does not begin with both folded:\n%s", out)
	}
	return r
}

// roomRowOf is the transcript line the room drew needle on.
func roomRowOf(t *testing.T, r Room, needle string) int {
	t.Helper()
	for line := r.tr.lines.first(); line < r.tr.lines.len(); line++ {
		if strings.Contains(ansi.Strip(r.tr.lines.at(line)), needle) {
			return line
		}
	}
	t.Fatalf("the room drew no row holding %q", needle)
	return 0
}

func TestTheFirstCtrlEOpensAReplyAndLeavesAPeerMessageFolded(t *testing.T) {
	r := roomWithAReplyAndAPeer(t).toggleExpandAll()

	out := roomShown(r, 80, 200)
	if !strings.Contains(out, stepReplyTail) {
		t.Errorf("the first ⌃E did not open the agent's reply:\n%s", out)
	}
	if strings.Contains(out, stepPeerTail) {
		t.Errorf("the first ⌃E opened a peer message; that is the second press's:\n%s", out)
	}
}

func TestTheSecondCtrlEOpensThePeerMessageToo(t *testing.T) {
	r := roomWithAReplyAndAPeer(t).toggleExpandAll().toggleExpandAll()

	out := roomShown(r, 80, 200)
	if !strings.Contains(out, stepReplyTail) || !strings.Contains(out, stepPeerTail) {
		t.Errorf("the second ⌃E did not leave the reply and the peer message both open:\n%s", out)
	}
}

func TestTheThirdCtrlEFoldsEverythingAndDropsWhatAClickOpened(t *testing.T) {
	r := roomWithAReplyAndAPeer(t).toggleExpandAll()
	r, hit := r.toggleLine(roomRowOf(t, r, "peer-00")) // a click opens the peer message alone
	if !hit || !strings.Contains(roomShown(r, 80, 200), stepPeerTail) {
		t.Fatalf("a click did not open the peer message")
	}

	r = r.toggleExpandAll().toggleExpandAll()

	out := roomShown(r, 80, 200)
	if strings.Contains(out, stepReplyTail) || strings.Contains(out, stepPeerTail) {
		t.Errorf("the third ⌃E left something open (a click's open included):\n%s", out)
	}
}

// What arrives while a step is standing draws as that step draws: a reply lands
// open from the first press on, a peer message only from the second.
func TestAMessageArrivingUnderAStepDrawsAsTheStepDoes(t *testing.T) {
	reply := core.Event{Kind: core.KindAssistantText, Text: longRoomReply("LATE_REPLY")}
	late := peerMessage(peerFoldRows + 3)
	late.Text = strings.ReplaceAll(late.Text, "peer-05", "LATE_PEER")

	first := roomWithAReplyAndAPeer(t).toggleExpandAll()
	first = first.Append(reply, Agent{Name: "iris"}).Append(late, Agent{Name: "planner"})
	if out := roomShown(first, 80, 200); !strings.Contains(out, "LATE_REPLY") || strings.Contains(out, "LATE_PEER") {
		t.Errorf("after one press a late reply must land open and a late peer message folded:\n%s", out)
	}

	second := first.toggleExpandAll().Append(reply, Agent{Name: "iris"}).Append(late, Agent{Name: "planner"})
	if out := roomShown(second, 80, 200); strings.Count(out, "LATE_PEER") != 2 {
		t.Errorf("after two presses both late peer messages must be open, the one that arrived before and the one after:\n%s", out)
	}
}
