package ui

// The `/` menu's second column: what each command does, in Claude Code's look. These
// read the rows the pane draws and the frames a keystroke writes - the layout is
// pure geometry (two description rows cut with an ellipsis, a blank row between
// entries, at most six entries, one row each when the pane cannot hold three) and
// the words come from the daemon, asked once, or from Wake's own table.

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	shortWords = "Draft release notes from the merged pull requests"
	// longWords is longer than two rows of any pane these tests draw.
	longWords = "Deploy the API to staging: run the migrations, roll the pods one at a time and wait for each health check before moving on. Refuses a dirty working tree and never touches production. Say which service."
)

// noteFor is a command's words as the daemon hands them over.
func noteFor(name, text string) core.CommandNote { return core.CommandNote{Name: name, Text: text} }

// notesReply is the daemon's answer to a FrameCommandNotes, as it reaches the client.
func notesReply(id string, notes ...core.CommandNote) rpc.Frame {
	return rpc.Frame{Kind: rpc.FrameCommandNotesReply, SessionID: id, CommandNotes: notes}
}

// descApp is a conversation advertising commands, its words already known, `/` typed.
func descApp(t *testing.T, w, h int, advertised []string, notes ...core.CommandNote) App {
	t.Helper()
	fresh(t)
	a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withAgents("alex").withSize(w, h).applyGeometry().
		advertising("s1", advertised...)
	return a.applyFrame(notesReply("s1", notes...)).withDraft("/")
}

// menuRows is the menu as the pane draws it, plain, with the key line apart.
func menuRows(t *testing.T, a App) (rows []string, key string) {
	t.Helper()
	w, _, _ := a.paneSize(a.focus)
	view := ansi.Strip(a.completionView(w, a.focus))
	if view == "" {
		t.Fatal("no menu is drawn")
	}
	all := strings.Split(view, "\n")
	rows = all[:len(all)-1]
	for len(rows) > 0 && rows[0] == "" { // what pads the menu to its height is not an entry
		rows = rows[1:]
	}
	return rows, all[len(all)-1]
}

// nameOf is the command a menu row names, whatever lead it wears.
func nameOf(row string) string {
	f := strings.Fields(strings.TrimPrefix(strings.TrimPrefix(row, cardCursor), cardUnchosen))
	if len(f) == 0 {
		return ""
	}
	return f[0]
}

// entryNames are the commands whose entries the rows begin: a lead, then a slash.
func entryNames(rows []string) []string {
	var names []string
	for _, r := range rows {
		if strings.HasPrefix(r, cardCursor+"/") || strings.HasPrefix(r, cardUnchosen+"/") {
			names = append(names, nameOf(r))
		}
	}
	return names
}

// An entry is its name, then its words in a column a third of the pane across; the
// words wrap onto a second row under the column, and the next entry follows one blank
// row - between entries, not after the last.
func TestACommandEntryIsItsNameAndItsWordsInASecondColumn(t *testing.T) {
	a := descApp(t, 100, 50, []string{"release-notes", "deploy", "triage"},
		noteFor("release-notes", shortWords), noteFor("deploy", longWords), noteFor("triage", shortWords))
	rows, _ := menuRows(t, a)
	w, _, _ := a.paneSize(a.focus)

	if len(rows) < 6 || nameOf(rows[0]) != "/release-notes" {
		t.Fatalf("the menu opens on the first advertised command:\n%s", strings.Join(rows, "\n"))
	}
	col := max(w/3, minNoteCol)
	if got := ansi.StringWidth(rows[0][:strings.Index(rows[0], "Draft")]); got != col {
		t.Errorf("the words start at column %d, want a third of the %d-column pane, %d:\n%s", got, w, col, strings.Join(rows, "\n"))
	}
	at := func(name string) int {
		for i, r := range rows {
			if nameOf(r) == name {
				return i
			}
		}
		t.Fatalf("%s is not drawn:\n%s", name, strings.Join(rows, "\n"))
		return -1
	}
	deploy, triage := at("/deploy"), at("/triage")
	if rows[deploy-1] != "" {
		t.Errorf("no blank row stands above the second entry: %q", rows[deploy-1])
	}
	if !strings.HasPrefix(rows[deploy+1], strings.Repeat(" ", col)) || strings.TrimSpace(rows[deploy+1]) == "" {
		t.Errorf("the second row of a long description sits under the column: %q", rows[deploy+1])
	}
	if rows[triage-1] != "" || triage != deploy+3 {
		t.Errorf("a two-row entry and one blank row come before the next entry: deploy at %d, triage at %d", deploy, triage)
	}
	if last := rows[len(rows)-1]; last == "" {
		t.Error("a blank row follows the last entry")
	}
}

// The words are cut after two rows, the second ending in an ellipsis.
func TestWordsPastTwoRowsAreCutWithAnEllipsis(t *testing.T) {
	a := descApp(t, 80, 50, []string{"deploy"}, noteFor("deploy", longWords))
	rows, _ := menuRows(t, a)
	if len(rows) < 2 {
		t.Fatalf("rows = %v", rows)
	}
	second := strings.TrimRight(rows[1], " ")
	if !strings.HasSuffix(second, "…") {
		t.Errorf("a description of %d runes did not end its second row in an ellipsis: %q", utf8.RuneCountInString(longWords), second)
	}
	if strings.TrimSpace(rows[2]) != "" && nameOf(rows[2]) == "" {
		t.Errorf("a third row of words was drawn: %q", rows[2])
	}
}

// A command nobody gave words for is one row, its name: the menu does not wait for
// every word before it draws, and a session that gave none is drawn as it was.
func TestACommandWithNoWordsIsItsNameAlone(t *testing.T) {
	a := descApp(t, 100, 50, []string{"plain", "deploy"}, noteFor("deploy", shortWords))
	rows, _ := menuRows(t, a)
	if nameOf(rows[0]) != "/plain" || strings.Fields(rows[0])[len(strings.Fields(rows[0]))-1] != "/plain" {
		t.Errorf("the first row is %q, want /plain alone", rows[0])
	}
}

// For a word both claude and Wake answer, Wake's line is the menu's: Wake's handler
// answers it.
func TestWakesLineWinsForAWordBothAnswer(t *testing.T) {
	a := descApp(t, 100, 50, []string{"model"}, noteFor("model", "Claude's own sentence about model"))
	rows, _ := menuRows(t, a)
	joined := strings.Join(rows, "\n")
	if strings.Contains(joined, "Claude's own sentence") {
		t.Errorf("claude's words drew for a word Wake answers:\n%s", joined)
	}
	if !strings.Contains(joined, menuLine(modelCommand)) {
		t.Errorf("Wake's line %q is not drawn:\n%s", menuLine(modelCommand), joined)
	}
}

// Six entries at once, however tall the pane; ↑↓ walk the whole list through the
// window, which moves the least that shows the cursor, and the key line counts.
func TestAtMostSixEntriesAreDrawnAndTheArrowsScrollThem(t *testing.T) {
	names := commandNames(20)
	var notes []core.CommandNote
	for _, n := range names {
		notes = append(notes, noteFor(n, shortWords))
	}
	a := descApp(t, 100, 60, names, notes...)
	rows, key := menuRows(t, a)
	if got := entryNames(rows); len(got) != menuEntries || got[0] != "/cmd-000" {
		t.Fatalf("a tall pane draws %d entries starting %v, want %d from /cmd-000", len(got), got, menuEntries)
	}
	if !strings.Contains(key, "+") || strings.Contains(key, "above") {
		t.Errorf("at the top the key line counts only what lies below: %q", key)
	}

	a = walk(a, downKey, menuEntries) // the cursor leaves the sixth entry
	rows, key = menuRows(t, a)
	got := entryNames(rows)
	if len(got) != menuEntries || got[0] != "/cmd-001" || got[menuEntries-1] != "/cmd-006" {
		t.Errorf("one step past the window moves it one entry: %v", got)
	}
	if !strings.Contains(key, "+1 above") {
		t.Errorf("the key line does not count the entry that left: %q", key)
	}
	if cur := rowWith(rows, cardCursor); nameOf(cur) != "/cmd-006" {
		t.Errorf("the cursor is on %q, want /cmd-006", cur)
	}

	a = walk(a, upKey, menuEntries) // back to the first
	rows, key = menuRows(t, a)
	got = entryNames(rows)
	if got[0] != "/cmd-000" || strings.Contains(key, "above") {
		t.Errorf("walking back up returns to the top: %v, key line %q", got, key)
	}
}

// A pane that cannot hold three two-row entries draws one row each instead of
// fewer than three, and a pane that can keeps the full form. The line between is a
// number the tests derive, not guess: three entries and the two blank rows between.
func TestAShortPaneFallsBackToOneRowEntries(t *testing.T) {
	names := commandNames(20)
	var notes []core.CommandNote
	for _, n := range names {
		notes = append(notes, noteFor(n, longWords))
	}
	sawFull, sawCompact := false, false
	for h := 14; h <= 40; h++ {
		a := descApp(t, 100, h, names, notes...)
		rows, key := menuRows(t, a)
		got := entryNames(rows)
		blank := false
		for _, r := range rows {
			blank = blank || r == ""
		}
		if len(got) < 3 {
			t.Errorf("height %d draws %d entries, want at least three:\n%s", h, len(got), strings.Join(rows, "\n"))
		}
		if len(rows) > 0 && rowWith([]string{key}, "complete") == "" {
			t.Errorf("height %d lost the key line: %q", h, key)
		}
		if a.completion.desc.compact {
			sawCompact = true
			if blank || len(rows) != len(got) {
				t.Errorf("height %d is compact and still draws blank or second rows:\n%s", h, strings.Join(rows, "\n"))
			}
		} else {
			sawFull = true
			if !blank {
				t.Errorf("height %d is full form and draws no blank row between entries:\n%s", h, strings.Join(rows, "\n"))
			}
		}
	}
	if !sawFull || !sawCompact {
		t.Fatalf("the sweep saw full=%v compact=%v: it must cross the line between them", sawFull, sawCompact)
	}
}

// The first opening of a `/` menu for a session asks the daemon for its words once;
// narrowing the draft asks nothing more, and a session whose words are known is
// never asked again.
func TestTheMenuAsksForASessionsWordsOncePerOpening(t *testing.T) {
	fresh(t)
	a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withAgents("alex").withSize(100, 50).applyGeometry().
		advertising("s1", "deploy")

	a, asks := typedAskingNotes(t, a, runes("/")...)
	if len(asks) != 1 || asks[0].SessionID != "s1" {
		t.Fatalf("the first `/` wrote %+v, want one FrameCommandNotes for s1", asks)
	}
	if a, asks = typedAskingNotes(t, a, runes("de")...); len(asks) != 0 {
		t.Errorf("narrowing the draft asked again: %+v", asks)
	}
	a = a.applyFrame(notesReply("s1", noteFor("deploy", shortWords)))
	a, _ = typedAskingNotes(t, a, backspace, backspace, backspace)
	if _, asks = typedAskingNotes(t, a, runes("/")...); len(asks) != 0 {
		t.Errorf("a session whose words are known was asked again: %+v", asks)
	}
}

// A reply that was lost leaves nothing waiting: the next opening asks again.
func TestAnOpeningAfterAMenuClosedAsksAgainWhenNothingCame(t *testing.T) {
	fresh(t)
	a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withAgents("alex").withSize(100, 50).applyGeometry().
		advertising("s1", "deploy")
	a, _ = typedAskingNotes(t, a, runes("/")...)
	a, _ = typedAskingNotes(t, a, backspace)
	if _, asks := typedAskingNotes(t, a, runes("/")...); len(asks) != 1 {
		t.Errorf("a second opening with no reply wrote %d asks, want one", len(asks))
	}
}

// The ask is for a `/` menu of a session: not `@`, not a `/team` argument, and not a
// room's bare `/` with no agent for it to be about.
func TestNoOtherMenuAsksForWords(t *testing.T) {
	fresh(t)
	a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withAgents("alex", "jane").withSize(100, 50).applyGeometry().
		advertising("s1", "deploy")
	for _, draft := range []string{"@j", "/team ", "/resume "} {
		b, asks := typedAskingNotes(t, a, runes(draft)...)
		if len(asks) != 0 {
			t.Errorf("%q asked for a session's words: %+v", draft, asks)
		}
		_ = b
	}
	room := newRoomApp(t).withSize(100, 50).applyGeometry()
	if _, asks := typedAskingNotes(t, room, runes("/")...); len(asks) != 0 {
		t.Errorf("a room's bare / with no agent for it to be about asked: %+v", asks)
	}
}

// A room's `@who /` is about that agent, so it is that agent's words the menu asks for.
func TestARoomsAimedMenuAsksForTheAimedAgentsWords(t *testing.T) {
	room := newRoomApp(t).withAgents("alex", "jane").withSize(100, 50).applyGeometry().
		advertising("s2", "deploy")
	_, asks := typedAskingNotes(t, room, runes("@jane /")...)
	if len(asks) != 1 || asks[0].SessionID != "s2" {
		t.Errorf("@jane / wrote %+v, want one FrameCommandNotes for jane's session s2", asks)
	}
}

// Every menu but a session's `/` is exactly what it was: flat names, no blank rows.
func TestTheOtherMenusKeepTheirFlatNames(t *testing.T) {
	fresh(t)
	a := dmApp(nil, Stream{}, "s1", "alex").withAgents("alex", "jane", "jo").withSize(100, 50).applyGeometry().
		advertising("s1", "deploy").withDraft("@j")
	for _, r := range strings.Split(ansi.Strip(a.completionView(60, a.focus)), "\n") {
		if r == "" {
			t.Errorf("the `@` menu draws a blank row between its names")
		}
	}
	b := newRoomApp(t).withAgents("alex", "jane").withSize(120, 50).applyGeometry().withDraft("/team ")
	if view := ansi.Strip(b.completionView(60, b.focus)); strings.Contains(view, "\n\n") {
		t.Errorf("the `/team` argument menu draws blank rows:\n%s", view)
	}
}

// typedAskingNotes presses keys, runs each one's command the way the loop would, and
// returns the FrameCommandNotes they wrote.
func typedAskingNotes(t *testing.T, a App, keys ...tea.KeyMsg) (App, []rpc.Frame) {
	t.Helper()
	for _, k := range keys {
		var cmd tea.Cmd
		a, cmd = pressKey(a, k)
		a = a.looped(t, cmd)
	}
	var asks []rpc.Frame
	for _, f := range recorderOf(t, a).taken(t) {
		if f.Kind == rpc.FrameCommandNotes {
			asks = append(asks, f)
		}
	}
	return a, asks
}

// shownName is an offer as its row draws it: a name wider than the column the words
// begin in is cut there with an ellipsis, and the whole word is what an accept inserts.
func shownName(a App, offer string) string {
	if !a.completion.desc.on || len(a.completion.desc.lines[offer]) == 0 {
		return offer
	}
	w, _, _ := a.paneSize(a.focus)
	return ansi.Truncate(offer, noteCol(w)-utf8.RuneCountInString(cardCursor)-1, ellipsis)
}
