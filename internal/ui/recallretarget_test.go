package ui

// A recalled prompt is a changed draft: ↑ and ↓ put words in the box, so the
// target line and the lone-@ narrowing must follow them as they follow a typed
// key (BUG-96). The `@` menu does not: it is not re-asked on a recall.

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// sentRoomApp is main chat with one line already sent to sydney, so ↑ has a
// prompt to bring back, and an empty box.
func sentRoomApp(t *testing.T, line string) App {
	t.Helper()
	a := newRoomApp(t).withSize(200, 40).withAgents("sydney", "thea")
	a = a.withDraft(line)
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if got := a.composer().Value(); got != "" {
		t.Fatalf("the draft is still %q after ↵", got)
	}
	return a
}

func TestAnUpRecallOfALoneMentionNarrowsAndTargetsAsTypingItDoes(t *testing.T) {
	const line = "@sydney hello"
	typed := newRoomApp(t).withSize(200, 40).withAgents("sydney", "thea").withDraft(line)
	want := typed.roomAt("")

	a := sentRoomApp(t, line)
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyUp})
	if got := a.composer().Value(); got != line {
		t.Fatalf("↑ put %q in the draft, want %q", got, line)
	}
	got := a.roomAt("")
	if got.Composer().Target() != want.Composer().Target() {
		t.Errorf("after ↑ the target line reads %q, typing the same words reads %q",
			got.Composer().Target(), want.Composer().Target())
	}
	if got.focus != want.focus || got.focusName != want.focusName {
		t.Errorf("after ↑ the room is narrowed to %q (%q), typing the same words narrows to %q (%q)",
			got.focus, got.focusName, want.focus, want.focusName)
	}
	if got.focus == "" {
		t.Errorf("the lone @sydney recalled by ↑ did not narrow main chat at all")
	}
}

// ↓ walking forward to a newer prompt changes the draft too.
func TestADownWalkToANewerMentionRetargetsIt(t *testing.T) {
	a := sentRoomApp(t, "@sydney one")
	a = a.withDraft("@thea two")
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyUp})
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyUp})
	if got := a.composer().Value(); got != "@sydney one" {
		t.Fatalf("two ↑ put %q in the draft", got)
	}
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyDown})
	if got := a.composer().Value(); got != "@thea two" {
		t.Fatalf("↓ put %q in the draft, want the newer prompt", got)
	}
	typed := newRoomApp(t).withSize(200, 40).withAgents("sydney", "thea").withDraft("@thea two")
	got, want := a.roomAt(""), typed.roomAt("")
	if got.Composer().Target() != want.Composer().Target() || got.focusName != want.focusName {
		t.Errorf("after ↓ the target reads %q narrowed to %q, typing the same words reads %q and %q",
			got.Composer().Target(), got.focusName, want.Composer().Target(), want.focusName)
	}
}

// A recall does not re-ask the `@` menu, and says why in a test: a prompt that
// ends in an open token would open one, and ↑ would then walk its offers
// instead of going back through what was typed.
func TestARecallEndingInAnOpenMentionKeepsWalkingTheHistory(t *testing.T) {
	const ends = "@sydney ask @thea"
	typed := newRoomApp(t).withSize(200, 40).withAgents("sydney", "thea").withDraft(ends)
	if !typed.completionUp() {
		t.Fatalf("typing %q opens no menu, so this test would prove nothing", ends)
	}
	a := sentRoomApp(t, "@thea first") // not sydney: a second line to a busy agent is held in a pin, not the history
	a = a.withDraft(ends)
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyUp})
	if got := a.composer().Value(); got != ends {
		t.Fatalf("↑ put %q in the draft, want %q", got, ends)
	}
	if a.completionUp() {
		t.Errorf("a recalled draft opened the `@` menu (offers %v): the next ↑ would walk it", a.completion.offers)
	}
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyUp})
	if got := a.composer().Value(); got != "@thea first" {
		t.Errorf("a second ↑ put %q in the draft, want the prompt before it", got)
	}
}

// A team's chat is retargeted by the same call: its plain line is its team's, a
// recalled mention is somebody's.
func TestAnUpRecallInATeamChatTargetsAsTypingItDoes(t *testing.T) {
	const line = "@sydney hello"
	a := backendChat(t).withDraft(line)
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if got := a.composer().Value(); got != "" {
		t.Fatalf("the chat's draft is still %q after ↵", got)
	}
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyUp})
	if got := a.composer().Value(); got != line {
		t.Fatalf("↑ in the chat put %q in the draft, want %q", got, line)
	}
	typed := backendChat(t).withDraft(line)
	got, want := a.roomAt(a.focus), typed.roomAt(typed.focus)
	if got.Composer().Target() != want.Composer().Target() || got.focusName != want.focusName {
		t.Errorf("after ↑ the chat's target reads %q narrowed to %q, typing the same words reads %q and %q",
			got.Composer().Target(), got.focusName, want.Composer().Target(), want.focusName)
	}
}
