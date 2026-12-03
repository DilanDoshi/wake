package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// The team-quit confirm drawn as a question card: its frame, a question naming the
// team and who it stops, a description under each option, the card's key line.
// What it does when a key is pressed is teamverbs_test.go's; this is how it looks.

// otto is parked on backend, so the confirm says he stays parked.
func ottoParked() rpc.SessionStatus {
	return rpc.SessionStatus{ID: "s6", Name: "otto", Team: "backend", State: rpc.StateParked}
}

// quitConfirmApp is /quit @backend typed in the room: sydney and thea live, and
// whoever else the caller adds.
func quitConfirmApp(t *testing.T, extra ...rpc.SessionStatus) App {
	t.Helper()
	next, _, _ := backendRoom(t, extra...).slash(quitVerb + " @backend")
	if !next.picker.Open() {
		t.Fatal("/quit @backend opened no confirm")
	}
	return next
}

func confirmRows(p Picker, width int) []string {
	return strings.Split(stripANSI(p.View(width)), "\n")
}

// confirmOver opens the confirm over n live members of one team, none parked.
func confirmOver(t *testing.T, n int) Picker {
	t.Helper()
	members := make([]core.Addressee, 0, n)
	for i := range n {
		members = append(members, core.Addressee{ID: fmt.Sprintf("m%02d", i), Name: fmt.Sprintf("agent%02d", i), Team: "backend"})
	}
	next, _ := backendRoom(t).confirmTeamQuit("backend", members)
	return next.picker
}

// The frame is the card's: a ⚠ headline in the top edge and the key line in the
// bottom, derived from cardFrame itself so a hand-drawn box beside it goes red.
func TestTheTeamQuitConfirmIsDrawnInTheCardsFrame(t *testing.T) {
	p := quitConfirmApp(t).picker
	headline := cardLead + fmt.Sprintf(quitConfirmTitle, agentPrefix, "backend")
	for _, width := range []int{40, 66, 94} {
		want := strings.Split(cardFrame(width, headline,
			func(int) string { return "x" }, func(int) string { return quitConfirmKeys }), "\n")
		got := strings.Split(p.View(width), "\n")
		if got[0] != want[0] || got[len(got)-1] != want[len(want)-1] {
			t.Errorf("at %d the confirm's edges are\n%s\n%s\nwant the card's\n%s\n%s",
				width, got[0], got[len(got)-1], want[0], want[len(want)-1])
		}
		for i, row := range strings.Split(stripANSI(p.View(width)), "\n") {
			if lipgloss.Width(row) > width {
				t.Errorf("at %d row %d is %d wide: %q", width, i, lipgloss.Width(row), row)
			}
		}
	}
}

// The question names the team and each member the quit stops - all of them, on
// every width, because the operator cannot choose without the list.
func TestTheQuitConfirmNamesTheTeamAndEveryMemberItStops(t *testing.T) {
	p := confirmOver(t, 40)
	for _, width := range []int{40, 52, 66, 94} {
		out := stripANSI(p.View(width))
		if strings.Contains(out, ellipsis) {
			t.Errorf("at %d something is cut:\n%s", width, out)
		}
		for _, name := range p.Names {
			if !strings.Contains(out, agentPrefix+name) {
				t.Errorf("at %d the confirm does not name %s:\n%s", width, name, out)
			}
		}
		if !strings.Contains(out, agentPrefix+"backend") {
			t.Errorf("at %d the confirm does not name the team:\n%s", width, out)
		}
	}
}

// Each option has its own description, always drawn: the row under an option is
// what choosing it does.
func TestEachQuitOptionHasItsDescriptionUnderIt(t *testing.T) {
	for _, tc := range []struct {
		members int
		ends    string
	}{{1, quitEndsOne}, {3, quitEndsMany}} {
		rows := append(confirmRows(confirmOver(t, tc.members), 94), "", "") // a missing row reads as empty, not as a panic
		for i, row := range rows {
			switch {
			case strings.Contains(row, quitNeverMind):
				if !strings.Contains(rows[i+1], quitNeverMindDetail) {
					t.Errorf("%d members: under %q is %q, want its description", tc.members, quitNeverMind, rows[i+1])
				}
			case strings.Contains(row, fmt.Sprintf(quitTeamOption, plural(tc.members, "agent"))):
				if !strings.Contains(rows[i+1], tc.ends) {
					t.Errorf("%d members: under the quit option is %q, want %q", tc.members, rows[i+1], tc.ends)
				}
			}
		}
	}
}

// A quit ends the live process and leaves the conversation, which /resume can
// reopen (quit.go). So nothing the card draws says it cannot be resumed, and
// "for good" is said once, of the process, on the option that ends it.
func TestTheQuitConfirmClaimsNothingAQuitDoesNotDo(t *testing.T) {
	for _, members := range []int{1, 3} {
		for _, parked := range [][]string{nil, {"otto"}, {"otto", "pia"}} {
			p := confirmOver(t, members)
			p.Parked = parked
			for _, width := range []int{40, 66, 94} {
				out := strings.Join(strings.Fields(stripANSI(p.View(width))), " ")
				if strings.Contains(out, "cannot be resumed") {
					t.Errorf("%d members, %d parked, width %d: the card says a quit cannot be resumed:\n%s", members, len(parked), width, out)
				}
				if n := strings.Count(out, "for good"); n != 1 {
					t.Errorf("%d members, %d parked, width %d: \"for good\" is drawn %d times, want once on the quit option:\n%s",
						members, len(parked), width, n, out)
				}
				if !strings.Contains(out, resumeVerb) {
					t.Errorf("%d members, width %d: the card never says %s can reopen a conversation:\n%s", members, width, resumeVerb, out)
				}
			}
		}
	}
}

// The cursor opens on never mind and ↓ moves the card's `›` to the quit row.
func TestTheQuitConfirmsCursorMarkerFollowsTheKeys(t *testing.T) {
	a := quitConfirmApp(t)
	marked := func(p Picker) string {
		for _, row := range confirmRows(p, 94) {
			if at := strings.Index(row, cardCursor); at >= 0 {
				return strings.TrimSpace(row[at+len(cardCursor):])
			}
		}
		t.Fatalf("no row carries the cursor %q:\n%s", cardCursor, strings.Join(confirmRows(p, 94), "\n"))
		return ""
	}
	if got := marked(a.picker); got != quitNeverMind {
		t.Errorf("the cursor opens on %q, want %q", got, quitNeverMind)
	}
	next, _ := keyed(a, tea.KeyMsg{Type: tea.KeyDown})
	if got := marked(next.picker); got != fmt.Sprintf(quitTeamOption, plural(2, "agent")) {
		t.Errorf("after ↓ the cursor is on %q, want the quit row", got)
	}
}

// The parked members are named by the card, singular and plural, and the line is
// held from the open: a member parked afterwards is not added to it.
func TestTheQuitConfirmNamesWhoStaysParkedAndHoldsIt(t *testing.T) {
	notice.Reset()
	a := quitConfirmApp(t, ottoParked())
	if got := a.picker.Parked; len(got) != 1 || got[0] != "otto" {
		t.Fatalf("the confirm holds %v as parked, want otto", got)
	}
	a = a.withRoster(rpc.SessionStatus{ID: "s7", Name: "pia", Team: "backend", State: rpc.StateParked})
	if out := stripANSI(a.picker.View(94)); strings.Contains(out, "@pia") {
		t.Errorf("a member parked after the open is on the card:\n%s", out)
	}

	p := confirmOver(t, 2)
	p.Parked = []string{"otto", "pia"}
	if out := stripANSI(p.View(94)); !strings.Contains(out, "@otto @pia stay parked") || !strings.Contains(out, "ends them too") {
		t.Errorf("two parked members read wrong:\n%s", out)
	}
	p.Parked = []string{"otto"}
	if out := stripANSI(p.View(94)); !strings.Contains(out, "@otto stays parked") || !strings.Contains(out, "ends it too") {
		t.Errorf("one parked member reads wrong:\n%s", out)
	}
}

// A short pane keeps the quit row and the key line: the descriptions and the
// parked line go first, then the card is the question and its two options. It
// is never taller than the room it was given once that holds the short form.
func TestAShortPaneKeepsTheQuitRowAndTheKeyLine(t *testing.T) {
	p := confirmOver(t, 3)
	p.Parked = []string{"otto"}
	quitRow := fmt.Sprintf(quitTeamOption, plural(3, "agent"))

	whole := lipgloss.Height(p.View(94))
	p.room = 1
	short := lipgloss.Height(p.View(94))
	if short >= whole {
		t.Fatalf("the short form is %d rows and the whole %d: nothing is dropped", short, whole)
	}
	for room := 1; room <= whole+3; room++ {
		p.room = room
		out := stripANSI(p.View(94))
		if !strings.Contains(out, quitRow) || !strings.Contains(out, quitConfirmKeys) {
			t.Errorf("room %d lost the quit row or the key line:\n%s", room, out)
		}
		if room >= short && lipgloss.Height(out) > room {
			t.Errorf("room %d draws %d rows", room, lipgloss.Height(out))
		}
		if wholeDrawn := strings.Contains(out, quitNeverMindDetail); wholeDrawn != (room >= whole) {
			t.Errorf("room %d: descriptions drawn %v, want %v (the whole card is %d rows)", room, wholeDrawn, room >= whole, whole)
		}
	}
}

// The pane gives the confirm its room: across heights, the quit row and the key
// line are on the screen whenever the short form fits, and the frame is never
// taller than the window.
func TestAPaneGivesTheQuitConfirmItsRoom(t *testing.T) {
	a := quitConfirmApp(t, ottoParked())
	p := a.picker
	p.room = 1
	short := lipgloss.Height(p.View(80))
	sawShort := false
	for h := 14; h <= 44; h++ {
		pane := a.withSize(200, h)
		if lipgloss.Height(pane.View()) > h {
			t.Errorf("height %d: the frame is %d rows", h, lipgloss.Height(pane.View()))
		}
		if room := pane.menuRoom("", 100, h); room >= short {
			out := shown(pane)
			if !strings.Contains(out, quitConfirmKeys) || !strings.Contains(out, "quit 2 agents for good") {
				t.Errorf("height %d (room %d): the quit row or the key line is gone:\n%s", h, room, out)
			}
			if !strings.Contains(out, quitNeverMindDetail) {
				sawShort = true
			}
		}
	}
	if !sawShort {
		t.Error("no height drew the short form, so the room is not what the pane hands the confirm")
	}
}
