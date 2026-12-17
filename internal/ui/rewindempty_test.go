package ui

// A rewind to the conversation's first prompt leaves nothing before it, so the
// re-read the receipt asks for comes back with no events. The pane the receipt
// emptied must draw that: it used to keep drawing the turns just removed, because
// the redraw rode on a reply with something in it (qa-020, 2.1.347: four windows,
// while a fresh attach drew the banner alone).

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const removedReply = "the turn the rewind removed"

func drawnConversation(t *testing.T) App {
	t.Helper()
	fresh(t)
	a := dmApp(nil, Stream{}, "s1", "alex").withAgents("alex").withSize(160, 30)
	a = a.observe("s1", core.Event{Kind: core.KindUserText, Text: "an earlier prompt"})
	a = a.observe("s1", core.Event{Kind: core.KindAssistantText, Text: removedReply})
	if !strings.Contains(alexPane(a), removedReply) {
		t.Fatal("setup: the pane does not draw the turn the test removes")
	}
	return a
}

// paneOf is what alex's conversation draws - not main chat, which keeps the line
// of a turn a rewind removed until it is reopened, for a rewind to any prompt.
//
// Drawn at the size the pane already has, as the App draws it: View lays a pane out
// again only for a size it was not given, so a stale transcript shows only there.
func alexPane(a App) string {
	d := a.dmFor("s1")
	return stripANSI(d.View(d.width, d.height))
}

func TestARewindToTheFirstPromptEmptiesThePaneWhateverTheReadSays(t *testing.T) {
	for name, reply := range map[string][]core.Event{
		"before any reply":      nil,
		"an empty history read": {},
	} {
		t.Run(name, func(t *testing.T) {
			a := drawnConversation(t)
			a = a.observe("s1", core.Event{Kind: core.KindRewindReceipt, Rewind: &core.RewindResult{Rewound: true, PrefillText: "an earlier prompt"}})
			if reply != nil {
				a = a.historyArrived(rpc.Frame{Kind: rpc.FrameHistoryReply, SessionID: "s1", Events: reply})
			}
			if drawn := alexPane(a); strings.Contains(drawn, removedReply) {
				t.Errorf("the pane still draws the turn the rewind removed:\n%s", drawn)
			}
		})
	}
}

// The pinned task list belongs to the turns that wrote it.
func TestARewindToTheFirstPromptClearsThePinnedChecklist(t *testing.T) {
	a := drawnConversation(t)
	a = a.observe("s1", taskCreate("write the thing", "writing the thing"))
	if len(a.dms["s1"].checklist.order) == 0 {
		t.Fatal("setup: the conversation holds no checklist to clear")
	}
	a = a.observe("s1", core.Event{Kind: core.KindRewindReceipt, Rewind: &core.RewindResult{Rewound: true}})
	a = a.historyArrived(rpc.Frame{Kind: rpc.FrameHistoryReply, SessionID: "s1"})
	if n := len(a.dms["s1"].checklist.order); n != 0 {
		t.Errorf("the pinned checklist still holds %d items after the rewind removed the turns that wrote them", n)
	}
}

// A conversation opened after its turns happened is drawn from the room's seed until
// the disk read folds; a rewind's read is as authoritative, and the seed goes.
func TestARewindToTheFirstPromptDropsTheRoomSeed(t *testing.T) {
	fresh(t)
	a := dmApp(nil, Stream{}, "s1", "alex").withAgents("alex").withSize(160, 30)
	seeded := a.dms["s1"].withRoomSeed([]core.Event{{Kind: core.KindAssistantText, SessionID: "s1", Text: removedReply}})
	a = a.withDM("s1", seeded)
	if !strings.Contains(alexPane(a), removedReply) {
		t.Fatal("setup: the seed is not drawn")
	}
	a = a.observe("s1", core.Event{Kind: core.KindRewindReceipt, Rewind: &core.RewindResult{Rewound: true}})
	a = a.historyArrived(rpc.Frame{Kind: rpc.FrameHistoryReply, SessionID: "s1"})
	if strings.Contains(alexPane(a), removedReply) {
		t.Error("the pane still draws the room's seed of a turn the rewind removed")
	}
}
