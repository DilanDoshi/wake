package ui

// ⌃E in a conversation takes three presses (owner's 2027-01-01 ruling, the same
// order as main chat with the replies left out, which a conversation never folds):
// the first opens the messages agents sent each other, the second opens tool output
// too, the third folds everything and drops what a click opened.

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	dmToolTail = "out-29" // the last row of a 30-row result, folded away at ten
	dmPeerTail = "peer-05"
)

// dmWithAPeerAndToolOutput holds one folded peer message and one run of a single call
// whose 30-row result folds with it: a rollup line, and under it nothing.
func dmWithAPeerAndToolOutput(t *testing.T) DM {
	t.Helper()
	d := NewDM("s1", "sydney").SetSize(80, 60).
		Append(peerMessage(peerFoldRows + 3)).
		Append(bashCall("t1")).
		Append(result("t1", strings.Join(repeatLines("out", 30), "\n"), false))
	assertHides(t, d, 80, 60, dmPeerTail)
	assertHides(t, d, 80, 60, dmToolTail)
	assertShows(t, d, 80, 60, "1 tool use")
	return d
}

func TestTheFirstCtrlEInAConversationOpensPeerMessagesAndLeavesToolOutputFolded(t *testing.T) {
	d := dmWithAPeerAndToolOutput(t).toggleExpanded()

	assertShows(t, d, 80, 60, dmPeerTail)
	assertShows(t, d, 80, 60, "1 tool use") // the run is still its one line
	assertHides(t, d, 80, 60, dmToolTail)
}

func TestTheSecondCtrlEInAConversationOpensToolOutputToo(t *testing.T) {
	d := dmWithAPeerAndToolOutput(t).toggleExpanded().toggleExpanded()

	assertShows(t, d, 80, 60, dmPeerTail)
	assertShows(t, d, 80, 60, dmToolTail)
	assertHides(t, d, 80, 60, "1 tool use") // the run is open: each call draws
}

func TestTheThirdCtrlEInAConversationFoldsEverythingAndDropsWhatAClickOpened(t *testing.T) {
	d := dmWithAPeerAndToolOutput(t)
	clicked, hit := d.openRun(runLine(t, d, "t1"))
	if !hit {
		t.Fatal("a click did not open the run")
	}
	assertShows(t, clicked, 80, 60, "⏺ Listing files")

	d = clicked.toggleExpanded().toggleExpanded().toggleExpanded()

	assertHides(t, d, 80, 60, dmPeerTail)
	assertHides(t, d, 80, 60, dmToolTail)
	assertHides(t, d, 80, 60, "⏺ Listing files")
	assertShows(t, d, 80, 60, "1 tool use")
}

// A pointer names the press that opens its fold, in the order this pane walks:
// the peer message the first ⌃E, tool output the second.
func TestAConversationsPointersNameThePressThatOpensThem(t *testing.T) {
	d := dmWithAPeerAndToolOutput(t)
	out := visible(d, 80, 60)
	if !strings.Contains(out, expandKey+" or click to expand") || strings.Contains(out, secondKey+" or click to expand") {
		t.Errorf("the peer message's pointer does not say the plain %s:\n%s", expandKey, out)
	}
	if !strings.Contains(out, "("+secondKey+" to expand)") {
		t.Errorf("the rollup's pointer does not say the second press:\n%s", out)
	}

	// A run a click opened leaves its result folded, and that pointer says the second press too.
	clicked, _ := d.openRun(runLine(t, d, "t1"))
	if out := visible(clicked, 80, 60); !strings.Contains(out, "lines ("+secondKey+" to expand)") {
		t.Errorf("a folded tool result's pointer does not say the second press:\n%s", out)
	}
}

// toolOutputEvents is a tool call and its 30-row result, forwarded by a subagent when
// dispatch is set.
func toolOutputEvents(id, dispatch string) []core.Event {
	use, res := bashCall(id), result(id, strings.Join(repeatLines("out", 30), "\n"), false)
	if dispatch != "" {
		sub := &core.Subagent{Dispatch: dispatch, Type: "general-purpose", Task: "Count lines"}
		use.Subagent, res.Subagent = sub, sub
	}
	return []core.Event{use, res}
}

// ownSend is this conversation's own SendMessage of six short rows: a peer message the agent wrote.
func ownSend() core.Event {
	return core.Event{Kind: core.KindToolUse, Tool: &core.ToolCall{ID: "send1", Name: "SendMessage",
		Send: &core.PeerSend{To: "planner", Text: strings.Join(repeatLines("sent", peerFoldRows+3), "\n")}}}
}

// A conversation's own SendMessage is a message between agents: it opens on the first press with
// the ones it received, and folds on the third.
func TestAConversationsOwnSendOpensOnTheFirstCtrlEAndFoldsOnTheThird(t *testing.T) {
	d := NewDM("s1", "sydney").SetSize(80, 60).Append(ownSend())
	assertHides(t, d, 80, 60, "sent-05")

	d = d.toggleExpanded()
	assertShows(t, d, 80, 60, "sent-05")

	d = d.toggleExpanded()
	assertShows(t, d, 80, 60, "sent-05")

	assertHides(t, d.toggleExpanded(), 80, 60, "sent-05")
}

// What arrives after a press draws as that step draws, on the live path as on a re-render: a run
// arriving once tool output is open is drawn whole, one arriving before it is a rollup.
func TestToolEventsArrivingAfterAPressDrawAsTheStepDoes(t *testing.T) {
	arrive := func(d DM) DM {
		for _, ev := range toolOutputEvents("t1", "") {
			d = d.Append(ev)
		}
		return d
	}

	peers := arrive(NewDM("s1", "sydney").SetSize(80, 60).toggleExpanded())
	assertShows(t, peers, 80, 60, "1 tool use")
	assertHides(t, peers, 80, 60, dmToolTail)

	tools := arrive(withToolOutputOpened(NewDM("s1", "sydney").SetSize(80, 60)))
	assertShows(t, tools, 80, 60, dmToolTail)
	assertHides(t, tools, 80, 60, "1 tool use")
}

// A click's opens outlive the first two presses and go with the one that folds: a result opened by
// a click (DM.opened) and the run around it (DM.runOpen) both.
func TestOnlyThePressThatFoldsDropsWhatAClickOpened(t *testing.T) {
	d := withRunOpen(NewDM("s1", "sydney").SetSize(80, 60), "t1")
	for _, ev := range toolOutputEvents("t1", "") {
		d = d.Append(ev)
	}
	assertHides(t, d, 80, 60, dmToolTail)
	at, _ := d.tr.headLine("t1")
	d, hit := d.openTool(at)
	if !hit {
		t.Fatal("a click on the call opened nothing")
	}
	assertShows(t, d, 80, 60, dmToolTail)

	d = d.toggleExpanded()
	assertShows(t, d, 80, 60, dmToolTail) // the first press folds nothing, so the click's open stands

	d = d.toggleExpanded().toggleExpanded()
	assertHides(t, d, 80, 60, dmToolTail)
	assertShows(t, d, 80, 60, "1 tool use")
	if len(d.opened) != 0 || len(d.runOpen) != 0 {
		t.Errorf("the press that folds left %d opened results and %d opened runs", len(d.opened), len(d.runOpen))
	}
}

// A subagent's view is a pane of its own kind: it folds nothing but tool output, so its first
// ⌃E opens that, and its pointer names the plain ⌃E.
func TestInASubagentsViewTheFirstCtrlEOpensToolOutput(t *testing.T) {
	d := NewDM("s1", "sydney").SetSize(80, 60)
	for _, ev := range toolOutputEvents("t1", subDispatch) {
		d = d.Append(ev)
	}
	d = d.Viewing(subDispatch)
	assertShows(t, d, 80, 60, "+26 lines (⌃E to expand)") // a subagent's calls are not rolled up, its results fold
	assertHides(t, d, 80, 60, dmToolTail)

	opened := d.toggleExpanded()
	assertShows(t, opened, 80, 60, dmToolTail)

	assertHides(t, opened.toggleExpanded(), 80, 60, dmToolTail)
}

// The step is the pane's, shared by a conversation and the view of a subagent in it: a view
// opened at the step the conversation took (peer messages, which it does not walk) goes on to
// its own next, tool output, rather than folding with nothing drawn.
func TestASubagentsViewOpenedAtThePeersStepGoesOnToToolOutput(t *testing.T) {
	d := NewDM("s1", "sydney").SetSize(80, 60)
	for _, ev := range toolOutputEvents("t1", subDispatch) {
		d = d.Append(ev)
	}
	d = d.toggleExpanded().Viewing(subDispatch)
	if d.step != stepPeers {
		t.Fatalf("setup: the conversation's first press took step %d, want peers", d.step)
	}
	assertHides(t, d, 80, 60, dmToolTail)

	assertShows(t, d.toggleExpanded(), 80, 60, dmToolTail)
}
