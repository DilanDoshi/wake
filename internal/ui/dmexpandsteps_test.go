package ui

// ⌃E in a conversation takes three presses (owner's 2027-01-01 ruling, the same
// order as main chat with the replies left out, which a conversation never folds):
// the first opens the messages agents sent each other, the second opens tool output
// too, the third folds everything and drops what a click opened.

import (
	"strings"
	"testing"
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
	if out := visible(clicked, 80, 60); !strings.Contains(out, "+20 lines ("+secondKey+" to expand)") {
		t.Errorf("a folded tool result's pointer does not say the second press:\n%s", out)
	}
}
