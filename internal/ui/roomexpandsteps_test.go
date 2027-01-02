package ui

// ⌃E in main chat and the team chats takes three presses (owner's 2027-01-01
// ruling): the first opens what agents said to the operator, the second opens
// the messages agents sent each other too, the third folds everything back and
// drops what a click opened. A click still opens one line.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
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
	r := roomWithAReplyAndAPeer(t).cycleExpand()

	out := roomShown(r, 80, 200)
	if !strings.Contains(out, stepReplyTail) {
		t.Errorf("the first ⌃E did not open the agent's reply:\n%s", out)
	}
	if strings.Contains(out, stepPeerTail) {
		t.Errorf("the first ⌃E opened a peer message; that is the second press's:\n%s", out)
	}
}

func TestTheSecondCtrlEOpensThePeerMessageToo(t *testing.T) {
	r := roomWithAReplyAndAPeer(t).cycleExpand().cycleExpand()

	out := roomShown(r, 80, 200)
	if !strings.Contains(out, stepReplyTail) || !strings.Contains(out, stepPeerTail) {
		t.Errorf("the second ⌃E did not leave the reply and the peer message both open:\n%s", out)
	}
}

func TestTheThirdCtrlEFoldsEverythingAndDropsWhatAClickOpened(t *testing.T) {
	r := roomWithAReplyAndAPeer(t).cycleExpand()
	r, hit := r.toggleLine(roomRowOf(t, r, "peer-00")) // a click opens the peer message alone
	if !hit || !strings.Contains(roomShown(r, 80, 200), stepPeerTail) {
		t.Fatalf("a click did not open the peer message")
	}

	r = r.cycleExpand().cycleExpand()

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

	first := roomWithAReplyAndAPeer(t).cycleExpand()
	first = first.Append(reply, Agent{Name: "iris"}).Append(late, Agent{Name: "planner"})
	if out := roomShown(first, 80, 200); !strings.Contains(out, "LATE_REPLY") || strings.Contains(out, "LATE_PEER") {
		t.Errorf("after one press a late reply must land open and a late peer message folded:\n%s", out)
	}

	second := first.cycleExpand().Append(reply, Agent{Name: "iris"}).Append(late, Agent{Name: "planner"})
	if out := roomShown(second, 80, 200); strings.Count(out, "LATE_PEER") != 2 {
		t.Errorf("after two presses both late peer messages must be open, the one that arrived before and the one after:\n%s", out)
	}
}

// A pointer names the press that opens its fold: the second ⌃E for a message agents sent each
// other, whatever step the room is at, and plain ⌃E for what the first press opens - an
// agent's reply, a `!cmd`'s output - and for a conversation's peer message, its first press.
func TestEachFoldsPointerNamesThePressThatOpensIt(t *testing.T) {
	bang := core.Event{Kind: core.KindUserText, Shell: true, Text: "@alex !cmd\n" + strings.Join(repeatLines("out", peerFoldRows+3), "\n")}
	cases := []struct {
		name, drawn, want string
	}{
		{"a reply", roomBlock(core.Event{Kind: core.KindAssistantText, Text: longRoomReply("t")}, Agent{Name: "sydney"}, Agent{}, roomWidth, false).text, expandKey + " or click to expand"},
		{"a peer message", roomBlock(peerMessage(peerFoldRows+3), Agent{Name: "planner"}, Agent{Name: "sydney"}, roomWidth, false).text, secondKey + " or click to expand"},
		{"a bang's output", roomBlock(bang, Agent{}, Agent{}, roomWidth, false).text, expandKey + " or click to expand"},
		{"a conversation's peer message", crossSessionBlock(peerMessage(peerFoldRows+3), roomWidth, false), expandKey + " or click to expand"},
		{"a conversation's own send", sentBlock("sydney", &core.PeerSend{To: "planner", Text: peerMessage(peerFoldRows + 3).Text}, roomWidth, false), expandKey + " or click to expand"},
	}
	for _, c := range cases {
		out := ansi.Strip(c.drawn)
		if !strings.Contains(out, c.want) {
			t.Errorf("%s: the pointer does not say %q:\n%s", c.name, c.want, out)
		}
		if c.want == expandKey+" or click to expand" && strings.Contains(out, secondKey) {
			t.Errorf("%s: the pointer names a second press:\n%s", c.name, out)
		}
	}
}

// ⌃E reaches the chat holding the keys and cycles that one alone, in three presses: a team
// chat is a Room of its own, and main chat's step is not the pane's.
func TestCtrlEInEachChatCyclesThatChatAloneInThreePresses(t *testing.T) {
	key := teamChatID("api")
	a := newRoomApp(t).withSize(200, 40).withAgents("john")
	a = a.withChat(key, a.seededChat("api", "key"))

	for _, c := range []struct{ name, focus string }{{"main chat", ""}, {"a team chat", key}} {
		t.Run(c.name, func(t *testing.T) {
			b := a.withFocus(c.focus)
			other := func(b App) expandStep {
				if c.focus == "" {
					return b.roomAt(key).step
				}
				return b.room.step
			}
			for i, want := range []expandStep{stepReplies, stepPeers, stepFolded} {
				b, _ = pressKey(b, tea.KeyMsg{Type: tea.KeyCtrlE})
				if got := b.roomAt(c.focus).step; got != want {
					t.Errorf("press %d took the chat to step %d, want %d", i+1, got, want)
				}
				if got := other(b); got != stepFolded {
					t.Errorf("press %d moved the other chat to step %d", i+1, got)
				}
			}
		})
	}
}

// A team chat is seeded from main chat as it stands, but never with main chat's open folds:
// it starts at the default look.
func TestATeamChatSeededFromASteppedMainChatStartsFolded(t *testing.T) {
	a := newRoomApp(t).withAgents("john")
	a.room = a.room.cycleExpand().cycleExpand()
	if a.room.step != stepPeers {
		t.Fatalf("setup: main chat is at step %d, want %d", a.room.step, stepPeers)
	}
	if got := a.seededChat("api", "key").step; got != stepFolded {
		t.Errorf("a team chat seeded from main chat at step %d starts at step %d, want folded", a.room.step, got)
	}
}

// What a click opened stays open through the first and second presses; only the press that
// folds the room drops it.
func TestAClickedPeerMessageStaysOpenThroughTheFirstTwoPresses(t *testing.T) {
	r := roomWithAReplyAndAPeer(t)
	r, hit := r.toggleLine(roomRowOf(t, r, "peer-00"))
	if !hit {
		t.Fatal("a click did not open the peer message")
	}
	for i := range 2 {
		r = r.cycleExpand()
		if out := roomShown(r, 80, 200); !strings.Contains(out, stepPeerTail) {
			t.Fatalf("press %d folded what a click opened:\n%s", i+1, out)
		}
	}
	if out := roomShown(r.cycleExpand(), 80, 200); strings.Contains(out, stepPeerTail) {
		t.Errorf("the third press left what a click opened:\n%s", out)
	}
}
