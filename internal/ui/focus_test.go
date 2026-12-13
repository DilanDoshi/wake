package ui

// Which pane has the keys, and how you move them there without a mouse.
//
// The gap this closes was recorded against this task by name: App.press moved
// the focus on a click and ⌃W closed the DM to get back to the room, and that
// was all - so with a conversation open the room's composer could not be
// reached from the keyboard, which made @all unreachable for as long as one was
// open. In a keyboard-first app that is a hole, not a rough edge.

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// shift presses ⇧← or ⇧→, the keys that move between panes.
func shift(a App, k tea.KeyType) App { a, _ = pressKey(a, tea.KeyMsg{Type: k}); return a }

// openThree is three conversations opened one after another in the focused pane,
// so the last holds it and the other two keep a transcript and no pane. The width
// is a parameter because panes behave differently either side of the takeover.
func openThree(t *testing.T, width int) App {
	t.Helper()
	a := newRoomApp(t).withSize(width, 40).withAgents("sydney", "john", "maya")
	return a.openDMWith("s1", "sydney").openDMWith("s2", "john").openDMWith("s3", "maya")
}

// ⇧←→ move the keys between the room and the conversation beside it. Asserted on
// where a keystroke lands rather than on the focus field, because a case that
// sets the field and routes nothing is the same lie as a legend entry for a key
// that does nothing.
func TestShiftArrowsMoveTheKeysBetweenTheRoomAndTheConversationBesideIt(t *testing.T) {
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.openDMWith("s1", "sydney")

	a = shift(a, tea.KeyShiftLeft).withDraft("to the room")
	if got := a.room.Composer().Value(); got != "to the room" {
		t.Errorf("after ⇧← the room's draft is %q: the keys did not reach the room, so @all is still mouse-only", got)
	}
	if got := a.dms["s1"].Composer().Value(); got != "" {
		t.Errorf("the same keystrokes also went into the conversation: %q", got)
	}

	a = a.clearDraft()
	a = shift(a, tea.KeyShiftRight).withDraft("to sydney")
	if got := a.dms["s1"].Composer().Value(); got != "to sydney" {
		t.Errorf("after ⇧→ the conversation's draft is %q, want it back", got)
	}
}

// The harm the gap actually caused, end to end: a broadcast typed and sent
// without touching a mouse, with a conversation open the whole time.
func TestWithAConversationOpenAtAllIsStillReachableFromTheKeyboard(t *testing.T) {
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney", "john")
	a = a.openDMWith("s1", "sydney")

	a = shift(a, tea.KeyShiftLeft).withDraft("@all status please")
	a, cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})

	frames := sentFrames(t, a, cmd)
	if len(frames) != 2 {
		t.Fatalf("the broadcast reached %d agents, want 2: with a DM open there is no keyboard-only way to address the fleet", len(frames))
	}
	for _, f := range frames {
		if f.Kind != rpc.FrameSend || f.Text != "status please" {
			t.Errorf("frame %+v, want a send carrying the message with the mention stripped", f)
		}
	}
}

// ⌃W closes the focused pane and keeps its transcript, at both sides of the
// takeover width, so reopening it comes back as it was.
//
// Mutation check: making closeDM drop the conversation from dms fails the held
// assertion.
func TestClosingAConversationClosesItsPaneAndKeepsItsTranscript(t *testing.T) {
	for _, width := range []int{200, 110} {
		a := columnsOfThree(t, width)

		a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlW}) // closes maya, which has the keys
		if got := a.grid.Panes(); !slices.Equal(got, []string{"", "s1", "s2"}) {
			t.Errorf("at %d columns, after ⌃W the grid is %v, want the room and the two still open", width, got)
		}
		if _, held := a.dms["s3"]; !held {
			t.Errorf("at %d columns ⌃W dropped the conversation itself: closing is about the screen, not about the transcript", width)
		}

		a = a.openRight("s3", "maya")
		if !a.grid.Has("s3") || a.focus != "s3" {
			t.Errorf("at %d columns reopening left the keys on %q with the grid %v", width, a.focus, a.grid.Panes())
		}
	}
}

// A takeover width and repeated ⇧←→: below 120 columns the room is never drawn
// beside a conversation, so moving to it slides the window rather than closing
// anything. Two laps must leave every pane where it was.
//
// Mutation check: making movePane refuse a column the window is not drawing
// fails this at "⇧←→ visited".
func TestShiftArrowsAtATakeoverWidthCloseNothing(t *testing.T) {
	a := columnsOfThree(t, 110)
	if a.regions().Room() != 0 {
		t.Fatal("the room is drawn beside a conversation at 110 columns, so this test is not in the takeover case")
	}
	want := slices.Clone(a.grid.Panes())

	var visited []string
	for range 2 {
		for range 3 {
			a = shift(a, tea.KeyShiftLeft)
			visited = append(visited, a.focus)
		}
		for range 3 {
			a = shift(a, tea.KeyShiftRight)
			visited = append(visited, a.focus)
		}
	}
	if got := a.grid.Panes(); !slices.Equal(got, want) {
		t.Errorf("the panes after two laps are %v, want the %v it started with - moving the focus is spending panes to do it", got, want)
	}
	if want := []string{"s2", "s1", "", "s1", "s2", "s3", "s2", "s1", "", "s1", "s2", "s3"}; !slices.Equal(visited, want) {
		t.Errorf("⇧←→ visited %v over two laps, want %v", visited, want)
	}
}

// Switching must cost nothing. Each conversation keeps its own transcript, and
// DM.SetSize re-wraps only on a width change - switching is not one - so a
// switch that re-rendered would be paying the 248ms-at-3,000-events re-wrap for
// a geometry nothing changed about.
//
// Mutation check: sizing the incoming pane unconditionally rather than through
// SetSize's width guard fails this at "switching between two conversations cost
// N re-wraps".
func TestSwitchingBetweenConversationsReWrapsNeitherAndKeepsBothScrollbacks(t *testing.T) {
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney", "john")
	a = a.openDMWith("s1", "sydney")
	for i := range 60 {
		a = said(a, "s1", "sydney line "+string(rune('a'+i%26)))
	}
	a = a.openRight("s2", "john")
	for i := range 60 {
		a = said(a, "s2", "john line "+string(rune('a'+i%26)))
	}

	// Read back in john, which is the state a switch must not disturb.
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyPgUp})
	johnBefore := strings.Join(dmLines(t, a, "s2"), "\n")
	sydneyBefore := strings.Join(dmLines(t, a, "s1"), "\n")

	_, dm := countPaneRenders(t, func() {
		a = shift(a, tea.KeyShiftLeft)  // to sydney
		a = shift(a, tea.KeyShiftLeft)  // to the room
		a = shift(a, tea.KeyShiftRight) // to sydney
		a = shift(a, tea.KeyShiftRight) // to john
	})
	if dm != 0 {
		t.Errorf("switching between two conversations cost %d re-wraps. Each keeps its own transcript and only a width change re-wraps one, so a switch is meant to cost a map lookup", dm)
	}
	if got := strings.Join(dmLines(t, a, "s2"), "\n"); got != johnBefore {
		t.Errorf("john's conversation came back different from how it was left - the scrollback did not survive the switch:\n%s", got)
	}
	if got := strings.Join(dmLines(t, a, "s1"), "\n"); got != sydneyBefore {
		t.Errorf("sydney's conversation changed while nobody was in it:\n%s", got)
	}
}

// Reopening a conversation that lost its pane - what ⌃D, ⌃F and a click do now
// that ⇥ no longer walks to it - costs no re-wrap in the pane it comes back to
// (the width is the same) and brings its scrollback back as it was left.
//
// Mutation check: re-wrapping in DM.SetSize whatever the width fails this at
// "reopening a conversation cost N re-wraps".
func TestReopeningAConversationInItsOldPaneReWrapsNothingAndKeepsBothScrollbacks(t *testing.T) {
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney", "john")
	a = a.openDMWith("s1", "sydney")
	for i := range 60 {
		a = said(a, "s1", "sydney line "+string(rune('a'+i%26)))
	}
	a = a.openDMWith("s2", "john") // john takes sydney's pane; sydney keeps her transcript and no pane
	for i := range 60 {
		a = said(a, "s2", "john line "+string(rune('a'+i%26)))
	}
	if a.grid.Has("s1") {
		t.Fatal("s1 still has a pane, so this test starts from the wrong place")
	}

	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyPgUp}) // read back in john
	johnBefore := strings.Join(dmLines(t, a, "s2"), "\n")
	sydneyBefore := strings.Join(dmLines(t, a, "s1"), "\n")

	_, dm := countPaneRenders(t, func() {
		a = a.openDMWith("s1", "sydney")
		a = a.openDMWith("s2", "john")
	})
	if dm != 0 {
		t.Errorf("reopening a conversation cost %d re-wraps: each keeps its own transcript and only a width change re-wraps one", dm)
	}
	if got := strings.Join(dmLines(t, a, "s2"), "\n"); got != johnBefore {
		t.Errorf("john's conversation came back different from how it was left:\n%s", got)
	}
	if got := strings.Join(dmLines(t, a, "s1"), "\n"); got != sydneyBefore {
		t.Errorf("sydney's conversation changed while it had no pane:\n%s", got)
	}
}

// Below the takeover width the room is not drawn at all, so focusing it would
// put every keystroke into a composer nobody can see - which is two drafts
// diverging from what the operator can see, the failure App.composer exists to
// prevent.
//
// The correction that used to live in resizePanes is gone, and this is the
// stronger property that replaced it: below the takeover exactly one column is
// drawn, and it is whichever one holds the keys. The room no longer has to be
// swapped for the conversation, because the drawn window follows the focus in
// both directions - see Layout.window.
//
// Mutation check: pinning window() to 0 fails this at "the keys are on the
// conversation and the column drawn is the room's".
func TestTheDrawnColumnAtANarrowWidthIsTheOneWithTheKeys(t *testing.T) {
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.openDMWith("s1", "sydney")

	a, _ = a.resized(110, 40)
	a = settle(a)
	if got := a.regions().Drawn(); got != 1 {
		t.Fatalf("%d columns are drawn at 110, want 1: this test is not in the takeover case", got)
	}
	if a.regions().Room() != 0 {
		t.Fatal("the keys are on the conversation and the column drawn is the room's")
	}

	// And back the other way: ⇧← to the room draws the room instead, rather than
	// leaving the keys in a pane nobody can see.
	a = shift(a, tea.KeyShiftLeft)
	if a.focus != "" {
		t.Fatalf("⇧← left the keys on %q, want the room", a.focus)
	}
	if a.regions().Room() == 0 {
		t.Fatal("the keys are in the room and the room is not the column drawn")
	}

	a = a.withDraft("where does this go")
	if got := a.room.Composer().Value(); got != "where does this go" {
		t.Errorf("a keystroke did not reach the room's composer, which is the pane on screen: %q", got)
	}
	if got := a.dms["s1"].Composer().Value(); got != "" {
		t.Errorf("the keystroke also reached the conversation, which is off screen: %q", got)
	}
	// And the accent followed. The drawn window is a second write path into what
	// is visible, so "which pane takes a keystroke" and "which box is marked"
	// have to agree on it too - two properties each held on their own, whose
	// intersection is where this task has now been bitten twice.
	forceColour(t)
	if !accented(a.room.Composer(), accentEscape(t)) {
		t.Error("the room is the pane on screen and holds the keys, and the accent is somewhere else")
	}
}

// And ⇧← from a conversation that has the whole pane brings the room back, which
// is the same rule read the other way: a pane you focus is one you can see.
func TestShiftLeftToTheRoomAtATakeoverWidthPutsTheRoomBack(t *testing.T) {
	a := newRoomApp(t).withSize(110, 40).withAgents("sydney")
	a = a.openDMWith("s1", "sydney")
	if a.regions().Room() != 0 {
		t.Fatalf("the room is drawn at 110 columns with a DM open, so this test is not in the takeover case")
	}

	a = shift(a, tea.KeyShiftLeft)
	if a.regions().Room() == 0 {
		t.Error("⇧← moved the keys to a room that is still not on screen")
	}
	a = a.withDraft("@all hello")
	if got := a.room.Composer().Value(); got != "@all hello" {
		t.Errorf("the room's draft is %q after ⇧← at a takeover width", got)
	}
}

// ⇧⇥ is where spec §6's next-agent jump went when ⇥ took pane focus. ⌃⇧A is not
// bindable in bubbletea v1.3.10 at all and ⇧⇥ is - see docs/notes/decisions.md
// and keyprobe_test.go, which drives the bytes.
func TestShiftTabJumpsToTheAgentThatNeedsYouAndOpensIt(t *testing.T) {
	a := newRoomApp(t).withSize(200, 40).applyFrame(blockedFleet())

	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlX})
	if a.roster.Selected != "s3" {
		t.Errorf("⇧⇥ selected %q, want the blocked agent", a.roster.Selected)
	}
	if a.focus != "s3" {
		t.Errorf("⇧⇥ selected an agent and did not open it: open=%q", a.focus)
	}
	if !strings.Contains(shown(a), agentPrefix+"marco") {
		t.Errorf("the pane it opened does not name marco:\n%s", shown(a))
	}
}

// --- which box you are typing into --------------------------------------

// accentEscape is the SGR sequence lipgloss emits for the accent at the forced
// profile. Derived rather than hard-coded, for the reason appearance_test.go
// derives its background: the assertion is about whether the style is applied,
// not about how lipgloss spells it.
func accentEscape(t *testing.T) string {
	t.Helper()
	rendered := lipgloss.NewStyle().Foreground(Accent).Render("x")
	esc, _, ok := strings.Cut(rendered, "x")
	if !ok || esc == "" {
		t.Fatalf("lipgloss emitted no escape for the accent at this profile: %q", rendered)
	}
	return esc
}

// accented reports whether a composer's top border carries the accent. The
// border is the first thing drawn, so checking the whole box would also pass on
// the target line underneath.
func accented(c Composer, esc string) bool {
	return strings.Contains(strings.SplitN(c.View(40), "\n", 2)[0], esc)
}

// With two composers on screen, one of them accented is worth nothing: the
// accent is what answers "where do I type" without looking, and two of them
// answers it wrongly half the time. This is the first task in which there are
// two, which is why it is the task that has to decide.
//
// Mutation check: rendering every composer through ComposerStyle regardless
// fails this at "both composers are outlined in the accent".
func TestOnlyTheComposerWithTheKeysIsAccented(t *testing.T) {
	forceColour(t)
	esc := accentEscape(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	a = a.openDMWith("s1", "sydney")

	if !accented(a.dms["s1"].Composer(), esc) {
		t.Error("the conversation just opened is where the keys are and its composer is not marked")
	}
	if accented(a.room.Composer(), esc) {
		t.Error("both composers are outlined in the accent, so neither says where a keystroke will land")
	}

	a = shift(a, tea.KeyShiftLeft)
	if !accented(a.room.Composer(), esc) {
		t.Error("⇧← moved the keys to the room and the room's composer is not marked")
	}
	if accented(a.dms["s1"].Composer(), esc) {
		t.Error("the conversation kept the accent after the keys left it")
	}

	// And through the mouse, which is the other write path into the focus. Both
	// go through withFocus, so this is asserting that they still do rather than
	// a second behaviour - the intersection of "a click moves the focus" and
	// "the focused box is marked" is otherwise reached by nothing.
	a = a.press(midOf(a.regions(), 1), 0) // into the DM column, which takes the keys
	if a.focus == "" {
		t.Fatalf("a click in the DM column did not land in the DM (regions %+v), so the accent below proves nothing", a.regions())
	}
	if !accented(a.dms["s1"].Composer(), esc) || accented(a.room.Composer(), esc) {
		t.Error("a click moved the keys and the accent stayed where it was")
	}
}

// A room with nothing beside it is the only composer there is, so it keeps the
// accent - otherwise every single-pane window would draw an unmarked box and
// the one thing the accent is for would be missing from the common case.
func TestTheRoomAloneKeepsTheAccent(t *testing.T) {
	forceColour(t)
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney")
	if !accented(a.room.Composer(), accentEscape(t)) {
		t.Error("a room with no conversation beside it draws an unmarked composer")
	}
}
