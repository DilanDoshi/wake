package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func diskRow(n int, title string) resumeRow {
	return resumeRow{ID: fmt.Sprintf("%08d-0000-4000-8000-000000000000", n), Title: title, Dir: "/work", Age: "1d", Resumable: true}
}

func parkedTickRow(n int, name string) resumeRow {
	return resumeRow{ID: fmt.Sprintf("%08d-0000-4000-8000-00000000000p", n), Name: name, Dir: "/work", Parked: true, Resumable: true}
}

// pickerOver is a room with the resume picker open on rows, nothing ticked.
func pickerOver(t *testing.T, rows ...resumeRow) App {
	t.Helper()
	a := newRoomApp(t).withSize(160, 50)
	a.resumePicker = ResumePicker{Rows: rows, Selected: map[string]bool{}}
	return a
}

func pressPicker(t *testing.T, a App, keys ...tea.KeyMsg) (App, tea.Cmd) {
	t.Helper()
	var cmd tea.Cmd
	for _, k := range keys {
		var handled bool
		a, cmd, handled = a.resumePickerKey(k)
		if !handled {
			t.Fatalf("the picker did not handle %v", k)
		}
	}
	return a, cmd
}

var (
	keyTab = tea.KeyMsg{Type: tea.KeyTab}
	keyAll = tea.KeyMsg{Type: tea.KeyCtrlA}
)

func tickedIDs(a App) []string {
	var ids []string
	for _, r := range a.resumePicker.ticked() {
		ids = append(ids, r.ID)
	}
	return ids
}

// ⇥ ticks wherever the picker opened: it was the main chat's alone.
func TestTabTicksInEveryPicker(t *testing.T) {
	a, _ := pressPicker(t, pickerOver(t, diskRow(1, "one"), diskRow(2, "two")), keyTab)
	if got := tickedIDs(a); len(got) != 1 || got[0] != diskRow(1, "").ID {
		t.Errorf("⇥ ticked %v, want the cursored row", got)
	}
}

// A row with no directory has nowhere to resume in, so it is not ticked, and
// the operator is told why rather than shown nothing.
func TestTabWillNotTickARowWithNoDirectory(t *testing.T) {
	notice.Reset()
	a := pickerOver(t, resumeRow{ID: "n1", Title: "lost", Resumable: false})
	a, _ = pressPicker(t, a, keyTab)
	if len(a.resumePicker.ticked()) != 0 {
		t.Fatal("a row with no directory was ticked")
	}
	n, ok := notice.Latest()
	if !ok || !strings.Contains(n.Text, "no directory") || !strings.Contains(n.Text, "lost") {
		t.Errorf("notice = %q, want one naming the row and saying it has no directory", n.Text)
	}
}

// A row still being read may be ticked: ↵ holds until its transcript says
// whether it can resume.
func TestTabTicksARowStillBeingRead(t *testing.T) {
	a, _ := pressPicker(t, pickerOver(t, resumeRow{ID: "r1", Reading: true}), keyTab)
	if len(a.resumePicker.ticked()) != 1 {
		t.Error("a row still being read could not be ticked")
	}
}

func TestCtrlATicksEveryTickableRowTheFilterShows(t *testing.T) {
	a := pickerOver(t, diskRow(1, "alpha one"), diskRow(2, "beta"), diskRow(3, "alpha two"),
		resumeRow{ID: "nodir", Title: "alpha lost", Resumable: false})
	a.resumePicker.Query = "alpha"
	a, _ = pressPicker(t, a, keyAll)
	want := []string{diskRow(1, "").ID, diskRow(3, "").ID}
	if got := tickedIDs(a); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("⌃A ticked %v, want %v: the filter's matches, minus the row with no directory", got, want)
	}
}

func TestCtrlATakesBackWhatItTickedWhenAllShownAreTicked(t *testing.T) {
	a := pickerOver(t, diskRow(1, "alpha one"), diskRow(2, "beta"), diskRow(3, "alpha two"))
	a, _ = pressPicker(t, a, keyDown, keyTab) // beta, ticked on its own
	a.resumePicker.Query = "alpha"
	a, _ = pressPicker(t, a, keyAll, keyAll)
	if got := tickedIDs(a); len(got) != 1 || got[0] != diskRow(2, "").ID {
		t.Errorf("ticked %v after ⌃A twice, want only beta: the second press unticks what the filter shows and nothing hidden", got)
	}
}

func TestCtrlATicksTheRestWhenSomeShownAreTicked(t *testing.T) {
	a := pickerOver(t, diskRow(1, "one"), diskRow(2, "two"), diskRow(3, "three"))
	a, _ = pressPicker(t, a, keyTab, keyAll)
	if got := tickedIDs(a); len(got) != 3 {
		t.Errorf("ticked %v, want all three: one already ticked is not all of them", got)
	}
}

func TestCtrlAWithNothingTickableChangesNothing(t *testing.T) {
	a := pickerOver(t, resumeRow{ID: "nodir", Resumable: false})
	a, _ = pressPicker(t, a, keyAll)
	if len(a.resumePicker.ticked()) != 0 {
		t.Error("⌃A ticked a row with no directory")
	}
}

// The count is every tick, the ones a filter hides included: ↵ resumes them.
func TestTheHeaderCountsEveryTick(t *testing.T) {
	a := pickerOver(t, diskRow(1, "alpha"), diskRow(2, "beta"))
	if h := a.resumePicker.header(a.resumePicker.filtered()); strings.Contains(h, "ticked") {
		t.Errorf("header %q names ticks with none made", h)
	}
	a, _ = pressPicker(t, a, keyAll)
	a.resumePicker.Query = "alpha"
	if h := a.resumePicker.header(a.resumePicker.filtered()); !strings.Contains(h, "2 ticked") {
		t.Errorf("header %q, want it to say 2 ticked though the filter shows one", h)
	}
}

func TestTheKeyLineNamesTheTickKeys(t *testing.T) {
	if k := (ResumePicker{}).keyHint(); !strings.Contains(k, "⇥ tick · ⌃A all · ↵ resume") {
		t.Errorf("key line %q does not carry `⇥ tick · ⌃A all · ↵ resume`", k)
	}
}

func TestEnterResumesTheTickedRowsInDisplayOrder(t *testing.T) {
	rows := []resumeRow{diskRow(1, "one"), parkedTickRow(2, "iris"), diskRow(3, "three"), diskRow(4, "four")}
	a := pickerOver(t, rows...)
	a, _ = pressPicker(t, a, keyTab, keyDown, keyTab, keyDown, keyDown, keyTab) // one, iris, four
	a, cmd := pressPicker(t, a, keyEnter)
	frames := sentFrames(t, a, cmd)
	var got []string
	for _, f := range frames {
		got = append(got, f.Kind+" "+f.SessionID)
	}
	want := []string{rpc.FrameResume + " " + rows[0].ID, rpc.FrameWake + " " + rows[1].ID, rpc.FrameResume + " " + rows[3].ID}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("sent %v, want %v: the ticked rows, newest first, in one write", got, want)
	}
	if a.resumePicker.Open() {
		t.Error("the picker stayed open after everything ticked was sent")
	}
}

func TestEnterWithNoTicksResumesTheCursorRowAsBefore(t *testing.T) {
	a := pickerOver(t, diskRow(1, "one"), diskRow(2, "two"))
	a, cmd := pressPicker(t, a, keyDown, keyEnter)
	if got := kindIDs(sentFrames(t, a, cmd), rpc.FrameResume); len(got) != 1 || got[0] != diskRow(2, "").ID {
		t.Errorf("sent %v, want the cursored row alone", got)
	}
}

// A stale tick on a row that turned out to have no directory is not sent to be
// refused; it stays in the picker, named, with the rest going on.
func TestATickedRowThatReadBackWithNoDirectoryStaysAndSaysSo(t *testing.T) {
	notice.Reset()
	bad := resumeRow{ID: "bad1", Title: "lost one", Resumable: false}
	a := pickerOver(t, diskRow(1, "one"), bad)
	a.resumePicker.Selected = map[string]bool{diskRow(1, "").ID: true, "bad1": true}
	a, cmd := pressPicker(t, a, keyEnter)
	if got := kindIDs(sentFrames(t, a, cmd), rpc.FrameResume); len(got) != 1 || got[0] != diskRow(1, "").ID {
		t.Fatalf("sent %v, want the row that can resume", got)
	}
	if !a.resumePicker.Open() || len(a.resumePicker.Rows) != 1 || a.resumePicker.Rows[0].ID != "bad1" {
		t.Fatalf("picker rows %+v, want it open on the row left out", a.resumePicker.Rows)
	}
	if note := a.resumePicker.Note; !strings.HasPrefix(note, "1 left out") || !strings.Contains(note, "no directory") || !strings.Contains(note, "lost one") {
		t.Errorf("note %q, want the count first, the reason and the name", note)
	}
	if a.resumePicker.Selected["bad1"] || a.resumePicker.Selected[diskRow(1, "").ID] {
		t.Errorf("ticks %v, want none: the sent one is gone and a row with no directory is never ticked for a next ↵", a.resumePicker.Selected)
	}
}

func TestEveryRowLeftOutSendsNothing(t *testing.T) {
	a := pickerOver(t, resumeRow{ID: "bad1", Title: "lost", Resumable: false})
	a.resumePicker.Selected = map[string]bool{"bad1": true}
	a, cmd := pressPicker(t, a, keyEnter)
	if cmd != nil {
		t.Error("a write was made with every ticked row left out")
	}
	if !a.resumePicker.Open() || !strings.HasPrefix(a.resumePicker.Note, "1 left out") {
		t.Errorf("picker open=%v note %q, want it open and saying who was left out", a.resumePicker.Open(), a.resumePicker.Note)
	}
}

func TestFitCap(t *testing.T) {
	d1, d2, d3 := diskRow(1, "d1"), diskRow(2, "d2"), diskRow(3, "d3")
	w1, w2 := parkedTickRow(4, "w1"), parkedTickRow(5, "w2")
	ids := func(rows []resumeRow) string {
		var out []string
		for _, r := range rows {
			out = append(out, r.Title+r.Name)
		}
		return strings.Join(out, ",")
	}
	for _, tc := range []struct {
		name       string
		rows       []resumeRow
		free       int
		send, left string
	}{
		{"all fit", []resumeRow{d1, d2}, 2, "d1,d2", ""},
		{"disk rows past the free slots are left, newest kept", []resumeRow{d1, d2, d3}, 2, "d1,d2", "d3"},
		{"a wake uses a slot but is never left out", []resumeRow{d1, w1, d2}, 2, "d1,w1", "d2"},
		{"wakes beyond the cap still go, and take every slot", []resumeRow{d1, w1, w2, d2}, 1, "w1,w2", "d1,d2"},
		{"no slots", []resumeRow{d1}, 0, "", "d1"},
	} {
		send, left := fitCap(tc.rows, tc.free)
		if ids(send) != tc.send || ids(left) != tc.left {
			t.Errorf("%s: send %q left %q, want send %q left %q", tc.name, ids(send), ids(left), tc.send, tc.left)
		}
	}
}

// capApp is a room whose daemon reports a cap and which holds `live` running
// sessions, the way a status push says so.
func capApp(t *testing.T, limit, live int, rows ...resumeRow) App {
	t.Helper()
	st := rpc.Status{Running: true, MaxAgents: limit}
	for i := range live {
		st.Sessions = append(st.Sessions, rpc.SessionStatus{ID: fmt.Sprintf("live%d", i), Name: fmt.Sprintf("agent%d", i), State: rpc.StateIdle})
	}
	// A parked and an ended session hold no process, so neither costs a slot.
	st.Sessions = append(st.Sessions,
		rpc.SessionStatus{ID: "parked1", Name: "asleep", State: rpc.StateParked},
		rpc.SessionStatus{ID: "ended1", Name: "gone", State: rpc.StateEnded})
	a := newRoomApp(t).withSize(160, 50).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	a.resumePicker = ResumePicker{Rows: rows, Selected: map[string]bool{}}
	return a
}

func TestAPastCapTickSendsWhatFitsAndKeepsTheRestOnShow(t *testing.T) {
	notice.Reset()
	rows := []resumeRow{diskRow(1, "one"), diskRow(2, "two"), diskRow(3, "three"), diskRow(4, "four")}
	a := capApp(t, 4, 2, rows...) // two slots free
	a, _ = pressPicker(t, a, keyAll)
	a, cmd := pressPicker(t, a, keyEnter)
	if got := kindIDs(sentFrames(t, a, cmd), rpc.FrameResume); len(got) != 2 || got[0] != rows[0].ID || got[1] != rows[1].ID {
		t.Fatalf("sent %v, want the two newest", got)
	}
	if !a.resumePicker.Open() || len(a.resumePicker.Rows) != 2 {
		t.Fatalf("picker rows %+v, want it open on the two left out", a.resumePicker.Rows)
	}
	note := a.resumePicker.Note
	for _, want := range []string{"2 left out", "fleet cap 4", "three", "four"} {
		if !strings.Contains(note, want) {
			t.Errorf("note %q is missing %q", note, want)
		}
	}
	if !strings.HasPrefix(note, "2 left out") {
		t.Errorf("note %q, want the count first so a cut line still reads", note)
	}
	if v := stripANSI(a.resumePicker.View(120, 40)); !strings.Contains(v, "2 left out") {
		t.Errorf("the picker does not draw who was left out:\n%s", v)
	}
	// What stays is what ↵ would resume next: a second ↵ with room sends them.
	if got := tickedIDs(a); len(got) != 2 {
		t.Errorf("ticked %v after the send, want the two left out still ticked", got)
	}
	if !strings.Contains(note, "park one to free a slot") {
		t.Errorf("note %q gives no way to make room", note)
	}
	for _, id := range []string{rows[0].ID, rows[1].ID} {
		if _, asked := a.waking[id]; !asked {
			t.Errorf("a sent row %s is not waited on", id)
		}
	}
	for _, id := range []string{rows[2].ID, rows[3].ID} {
		if _, asked := a.waking[id]; asked {
			t.Errorf("a row left out, %s, is waited on as if it were sent", id)
		}
	}
}

func TestAWakeIsNotTrimmedByTheCap(t *testing.T) {
	rows := []resumeRow{parkedTickRow(1, "iris"), parkedTickRow(2, "juno"), diskRow(3, "three")}
	a := capApp(t, 3, 3, rows...) // full
	a, _ = pressPicker(t, a, keyAll)
	a, cmd := pressPicker(t, a, keyEnter)
	frames := sentFrames(t, a, cmd)
	if got := kindIDs(frames, rpc.FrameWake); len(got) != 2 {
		t.Errorf("woke %v, want both parked rows: a wake is exempt from the cap", got)
	}
	if got := kindIDs(frames, rpc.FrameResume); len(got) != 0 {
		t.Errorf("resumed %v into a full fleet", got)
	}
}

// A daemon that does not report its cap is not guessed at: every tick is sent
// and its own refusals stand.
func TestAnUnreportedCapTrimsNothing(t *testing.T) {
	rows := []resumeRow{diskRow(1, "one"), diskRow(2, "two"), diskRow(3, "three")}
	a := capApp(t, 0, 40, rows...)
	a, _ = pressPicker(t, a, keyAll)
	a, cmd := pressPicker(t, a, keyEnter)
	if got := kindIDs(sentFrames(t, a, cmd), rpc.FrameResume); len(got) != 3 {
		t.Errorf("sent %v, want all three", got)
	}
	if a.resumePicker.Open() {
		t.Error("the picker stayed open though nothing was left out")
	}
}

// ↵ with no ticks is the cursor row exactly as it always was, the cap included:
// the daemon's own refusal, which says how to make room, is what answers it.
func TestACursorRowIsNeverTrimmed(t *testing.T) {
	a := capApp(t, 2, 2, diskRow(1, "one"))
	a, cmd := pressPicker(t, a, keyEnter)
	if got := kindIDs(sentFrames(t, a, cmd), rpc.FrameResume); len(got) != 1 {
		t.Errorf("sent %v, want the cursor row to go to the daemon", got)
	}
}

func TestTheCapComesFromTheReport(t *testing.T) {
	a := capApp(t, 7, 1)
	if a.daemon.maxAgents != 7 {
		t.Errorf("the window holds a cap of %d, want the report's 7", a.daemon.maxAgents)
	}
}

// The line says who the last ↵ left out; a tick that changes afterwards makes it
// about something else, so it comes down.
func TestATickChangeTakesTheLeftOutLineDown(t *testing.T) {
	a := capApp(t, 3, 2, diskRow(1, "one"), diskRow(2, "two")) // one slot free
	a, _ = pressPicker(t, a, keyAll)
	a, _ = pressPicker(t, a, keyEnter)
	if a.resumePicker.Note == "" {
		t.Fatal("no line was left standing to take down")
	}
	a, _ = pressPicker(t, a, keyTab)
	if a.resumePicker.Note != "" {
		t.Errorf("note %q still stands after a tick changed", a.resumePicker.Note)
	}
}

// ⌃A changes the ticks and nothing of the search: not its text, not its caret.
func TestCtrlALeavesTheSearchAlone(t *testing.T) {
	a := pickerOver(t, diskRow(1, "one"))
	a, _ = pressPicker(t, a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("on")}, tea.KeyMsg{Type: tea.KeyLeft}, keyAll)
	if a.resumePicker.Query != "on" || a.resumePicker.Back != 1 {
		t.Errorf("⌃A changed the search: %q back %d", a.resumePicker.Query, a.resumePicker.Back)
	}
}

// The same keys tick in a conversation's picker as in main chat's.
func TestCtrlATicksInAConversationsPicker(t *testing.T) {
	a := newRoomApp(t).WithOpenDM("s1", "alex").withSize(160, 50)
	a.resumePicker = ResumePicker{Rows: []resumeRow{diskRow(1, "one"), diskRow(2, "two")}, Selected: map[string]bool{}}
	a, _ = pressPicker(t, a, keyAll)
	if got := tickedIDs(a); len(got) != 2 {
		t.Errorf("⌃A ticked %v in a conversation's picker, want both", got)
	}
}

// A tick on a row that then read back with no directory is not a tick nobody
// can take back: ⇥ and ⌃A both clear it, and ↵ is the cursor row's again.
func TestAStaleTickOnANoDirectoryRowCanBeTakenBack(t *testing.T) {
	bad := resumeRow{ID: "bad1", Title: "lost", Resumable: false}
	stale := func() App {
		a := pickerOver(t, bad, diskRow(1, "one"))
		a.resumePicker.Selected = map[string]bool{"bad1": true}
		return a
	}
	if a, _ := pressPicker(t, stale(), keyTab); len(a.resumePicker.ticked()) != 0 {
		t.Errorf("⇥ left %v ticked on a row with no directory", tickedIDs(a))
	}
	everything := stale()
	everything.resumePicker.Selected[diskRow(1, "").ID] = true // all that can be ticked is
	if a, _ := pressPicker(t, everything, keyAll); len(a.resumePicker.ticked()) != 0 {
		t.Errorf("⌃A left %v ticked: it should take back what is ticked and shown", tickedIDs(a))
	}
	a, _ := pressPicker(t, stale(), keyTab, keyDown)
	_, cmd := pressPicker(t, a, keyEnter)
	if got := kindIDs(sentFrames(t, a, cmd), rpc.FrameResume); len(got) != 1 || got[0] != diskRow(1, "").ID {
		t.Errorf("sent %v, want the cursor row once nothing is ticked", got)
	}
}

// The cursor stays on the row it was on when the rows above it go.
func TestTheCursorStaysOnItsRowWhenSentRowsLeave(t *testing.T) {
	var rows []resumeRow
	for i := 1; i <= 5; i++ {
		rows = append(rows, diskRow(i, fmt.Sprintf("row %d", i)))
	}
	a := capApp(t, 5, 3, rows...)                               // two slots free
	a, _ = pressPicker(t, a, keyAll, keyDown, keyDown, keyDown) // on row 4
	a, _ = pressPicker(t, a, keyEnter)                          // rows 1 and 2 go
	f := a.resumePicker.filtered()
	if a.resumePicker.Cursor >= len(f) || f[a.resumePicker.Cursor].ID != rows[3].ID {
		t.Errorf("cursor %d over %d rows, want it still on row 4", a.resumePicker.Cursor, len(f))
	}
}

// What the first ↵ has in flight still holds its slots: a second ↵ before a
// report shows them running cannot send the rest into a daemon that refuses it.
func TestASecondEnterCountsWhatTheFirstHasInFlight(t *testing.T) {
	rows := []resumeRow{diskRow(1, "one"), diskRow(2, "two"), diskRow(3, "three"), diskRow(4, "four")}
	a := capApp(t, 4, 2, rows...) // two slots free
	a, _ = pressPicker(t, a, keyAll)
	a, _ = pressPicker(t, a, keyEnter)
	a, cmd := pressPicker(t, a, keyEnter)
	if cmd != nil {
		t.Errorf("a second ↵ wrote %v with the two slots already asked for", sentFrames(t, a, cmd))
	}
	if !strings.HasPrefix(a.resumePicker.Note, "2 left out") {
		t.Errorf("note %q, want the two still left out", a.resumePicker.Note)
	}
}

// A refused resume is no longer waited on: its slot is free again.
func TestARefusedResumeIsNotWaitedOn(t *testing.T) {
	a := newRoomApp(t).awaitingWake("x1", "x2")
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameError, SessionID: "x1", Text: "refused"})
	if _, still := a.waking["x1"]; still {
		t.Error("a refused id is still waited on, and would hold a slot for ever")
	}
	if _, still := a.waking["x2"]; !still {
		t.Error("an unrelated id stopped being waited on")
	}
}

func TestTheLeftOutLineGivesEachReasonItsNames(t *testing.T) {
	line := leftOutLine(3, []resumeRow{diskRow(1, "one")}, []resumeRow{{ID: "bad1", Title: "lost"}})
	for _, want := range []string{"2 left out", "fleet cap 3: one", "no directory: lost", "park one to free a slot"} {
		if !strings.Contains(line, want) {
			t.Errorf("line %q is missing %q", line, want)
		}
	}
}

// A pane with few rows still says who was left out, and nothing is drawn taller
// than the rows it was given.
func TestTheLeftOutLineIsDrawnAtEveryPaneHeight(t *testing.T) {
	for _, more := range []int{0, 3} {
		p := ResumePicker{Rows: twoRows(), More: more, Selected: map[string]bool{}, Note: "1 left out · fleet cap 3: x"}
		for n := 2; n <= 14; n++ {
			v := stripANSI(p.View(100, n))
			if !strings.Contains(v, "left out") {
				t.Errorf("more %d, %d rows: the line is not drawn:\n%s", more, n, v)
			}
			if h := lipgloss.Height(v); h > n {
				t.Errorf("more %d, %d rows: drew %d rows:\n%s", more, n, h, v)
			}
		}
	}
}
