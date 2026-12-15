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
// team and who it stops, the cursored option's description in one slot under the
// list, the card's key line.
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
		members = append(members, core.Addressee{ID: fmt.Sprintf("m%02d", i), Name: fmt.Sprintf("agent%02d", i), Teams: []string{"backend"}})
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

// quitDetailOf is the description the confirm draws with the cursor on an option,
// written from the constants and not read back from the card, so a swapped pair
// goes red.
func quitDetailOf(members, cursor int) string {
	switch {
	case cursor == 0:
		return quitNeverMindDetail
	case members == 1:
		return quitEndsOne
	}
	return quitEndsMany
}

// flatText is a view's words on one line, the box's walls left out, so a wrapped
// description still reads whole.
func flatText(view string) string {
	return strings.Join(strings.Fields(strings.ReplaceAll(stripANSI(view), "│", " ")), " ")
}

// Only the cursored option's description is drawn, in one slot under the list
// (owner's 2026-12-03 pick of variant B): "Ends 3 agents" beside the cursor on
// never mind said a quit was coming that the cursor had not chosen.
func TestOnlyTheCursoredQuitOptionsDescriptionIsDrawn(t *testing.T) {
	drawn := 0
	for _, members := range []int{1, 3} {
		for _, parked := range [][]string{nil, {"otto"}} {
			for cursor := range 2 {
				p := confirmOver(t, members)
				p.Parked, p.Cursor = parked, cursor
				for _, width := range []int{40, 66, 94} {
					out := flatText(p.View(width))
					if !strings.Contains(out, quitDetailOf(members, cursor)) {
						t.Errorf("%d members, cursor %d, width %d: the cursored option's description is not drawn:\n%s", members, cursor, width, out)
					}
					if other := quitDetailOf(members, 1-cursor); strings.Contains(out, other) {
						t.Errorf("%d members, cursor %d, width %d: the other option's description %q is drawn:\n%s", members, cursor, width, other, out)
					}
					drawn++
				}
			}
		}
	}
	if drawn != 24 {
		t.Errorf("checked %d views, want 24 (a loop that ran short checked nothing)", drawn)
	}
}

// ↓ and ↑ swap the slot's words: the keys the operator presses, not a Picker built by hand.
func TestTheKeysSwapTheQuitConfirmsDescription(t *testing.T) {
	a := quitConfirmApp(t) // sydney and thea
	read := func(a App, cursor int) {
		t.Helper()
		out := flatText(a.picker.View(94))
		if !strings.Contains(out, quitDetailOf(2, cursor)) || strings.Contains(out, quitDetailOf(2, 1-cursor)) {
			t.Errorf("cursor %d: the slot reads wrong:\n%s", cursor, out)
		}
	}
	read(a, 0)
	down, _ := keyed(a, tea.KeyMsg{Type: tea.KeyDown})
	read(down, 1)
	up, _ := keyed(down, tea.KeyMsg{Type: tea.KeyUp})
	read(up, 0)
}

// The drawn card is as tall with the cursor on one option as on the other, in every
// form, at every width and whether or not anyone is parked: the slot is fixed, so a
// ↓ changes its words and moves nothing. Measured on the card as drawn, after
// cardFrame has trimmed the body's trailing blank rows, which is where an unpadded
// or blank-padded slot goes short. Fixed means the tallest of the two descriptions
// wrapped, so the sweep must reach widths where they wrap to different heights.
func TestTheQuitConfirmDoesNotChangeHeightWithTheCursor(t *testing.T) {
	unequal := 0
	for _, members := range []int{1, 3, 45} {
		for _, parked := range [][]string{nil, {"otto", "pia"}} {
			p := confirmOver(t, members)
			p.Parked = parked
			for w := minBlockWidth; w <= 124; w++ {
				if inner := w - cardFrameWidth; lipgloss.Height(detailBlock(quitDetailOf(members, 0), inner)) != lipgloss.Height(detailBlock(quitDetailOf(members, 1), inner)) {
					unequal++
				}
				for tier := quitWhole; tier <= quitCount; tier++ {
					p.Cursor = 0
					first := lipgloss.Height(p.quitCard(w, tier))
					p.Cursor = 1
					if second := lipgloss.Height(p.quitCard(w, tier)); first != second {
						t.Errorf("%d members, %d parked, width %d, tier %d: %d rows with the cursor on never mind and %d on the quit row",
							members, len(parked), w, tier, first, second)
					}
				}
			}
		}
	}
	if unequal == 0 {
		t.Error("the sweep never reaches a width where the two descriptions wrap to different heights, so it cannot see an unpadded slot")
	}
}

// A pane too short for the whole card draws the same form wherever the cursor is:
// the form is chosen by height, so a card that grew a row on ↓ would drop its slot
// at the moment the operator moved onto the quit row.
func TestTheQuitConfirmDrawsTheSameFormWhereverTheCursorIs(t *testing.T) {
	checked := 0
	for _, members := range []int{1, 3, 45} {
		for _, parked := range [][]string{nil, {"otto"}} {
			p := confirmOver(t, members)
			p.Parked = parked
			for _, w := range []int{40, 66, 94} {
				whole, _, _ := quitHeights(p, w)
				for room := 1; room <= whole+2; room++ {
					p.room = room
					p.Cursor = 0
					first := lipgloss.Height(p.View(w))
					p.Cursor = 1
					if second := lipgloss.Height(p.View(w)); first != second {
						t.Errorf("%d members, %d parked, width %d, room %d: %d rows at the first option, %d at the quit row",
							members, len(parked), w, room, first, second)
					}
					checked++
				}
			}
		}
	}
	if checked == 0 {
		t.Error("checked nothing")
	}
}

// A quit ends the live process and leaves the conversation, which /resume can
// reopen (quit.go). So nothing the card draws says it cannot be resumed, and
// "for good" is said once, of the process, on the option that ends it.
func TestTheQuitConfirmClaimsNothingAQuitDoesNotDo(t *testing.T) {
	said := 0
	for _, members := range []int{1, 3} {
		for _, parked := range [][]string{nil, {"otto"}, {"otto", "pia"}} {
			for cursor := range 2 {
				p := confirmOver(t, members)
				p.Parked, p.Cursor = parked, cursor
				for _, width := range []int{40, 66, 94} {
					out := flatText(p.View(width))
					if strings.Contains(out, "cannot be resumed") {
						t.Errorf("%d members, %d parked, cursor %d, width %d: the card says a quit cannot be resumed:\n%s", members, len(parked), cursor, width, out)
					}
					if n := strings.Count(out, "for good"); n != 1 {
						t.Errorf("%d members, %d parked, cursor %d, width %d: \"for good\" is drawn %d times, want once on the quit option:\n%s",
							members, len(parked), cursor, width, n, out)
					}
					// The parked line names resume too, so only an empty one proves the quit's own words say it.
					if cursor == 1 && len(parked) == 0 {
						said++
						if !strings.Contains(out, resumeVerb) {
							t.Errorf("%d members, width %d: the quit's description never says %s can reopen a conversation:\n%s", members, width, resumeVerb, out)
						}
					}
				}
			}
		}
	}
	if said != 6 {
		t.Errorf("checked the quit's own words %d times, want 6", said)
	}
}

// The cursor opens on never mind and ↓ moves the card's `›` to the quit row.
func TestTheQuitConfirmsCursorMarkerFollowsTheKeys(t *testing.T) {
	a := quitConfirmApp(t)
	marked := func(p Picker) string {
		for _, row := range confirmRows(p, 94) {
			if at := strings.Index(row, cardCursor); at >= 0 {
				return strings.Trim(row[at+len(cardCursor):], " │") // the label, between the cursor and the wall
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

// A short pane keeps the quit row and the key line: the description slot and the
// parked line go first, then the card is the question and its two options. It is
// never taller than the room it was given once that holds the short form.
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
	for cursor := range 2 {
		p.Cursor = cursor
		for room := 1; room <= whole+3; room++ {
			p.room = room
			out := stripANSI(p.View(94))
			if !strings.Contains(out, quitRow) || !strings.Contains(out, quitConfirmKeys) {
				t.Errorf("cursor %d, room %d lost the quit row or the key line:\n%s", cursor, room, out)
			}
			if room >= short && lipgloss.Height(out) > room {
				t.Errorf("cursor %d, room %d draws %d rows", cursor, room, lipgloss.Height(out))
			}
			if wholeDrawn := strings.Contains(out, quitDetailOf(3, cursor)); wholeDrawn != (room >= whole) {
				t.Errorf("cursor %d, room %d: the slot is drawn %v, want %v (the whole card is %d rows)", cursor, room, wholeDrawn, room >= whole, whole)
			}
		}
	}
}

// The ask and the quit row agree with the count: one member is "the live member"
// and "quit 1 agent", never "members" or "1 agents".
func TestTheQuitConfirmReadsInTheSingularForOneMember(t *testing.T) {
	one := strings.Join(strings.Fields(stripANSI(confirmOver(t, 1).View(94))), " ")
	for _, want := range []string{"the live member of @backend?", "quit 1 agent for good"} {
		if !strings.Contains(one, want) {
			t.Errorf("one member: the card does not say %q:\n%s", want, one)
		}
	}
	for _, not := range []string{"members", "1 agents"} {
		if strings.Contains(one, not) {
			t.Errorf("one member: the card says %q:\n%s", not, one)
		}
	}
	three := strings.Join(strings.Fields(stripANSI(confirmOver(t, 3).View(94))), " ")
	if !strings.Contains(three, "the live members of @backend?") {
		t.Errorf("three members: the card does not say \"the live members\":\n%s", three)
	}
}

// The team is named in the headline and again in the question: each is read on
// its own (the headline is cut first on a narrow card, the question never).
func TestTheQuitConfirmNamesTheTeamInTheHeadlineAndTheQuestion(t *testing.T) {
	rows := confirmRows(confirmOver(t, 2), 94)
	if !strings.Contains(rows[0], agentPrefix+"backend") {
		t.Errorf("the headline %q does not name the team", rows[0])
	}
	if body := strings.Join(rows[1:len(rows)-1], "\n"); !strings.Contains(body, agentPrefix+"backend") {
		t.Errorf("the question does not name the team:\n%s", body)
	}
}

// The key line is the card's: the move pair, then esc, said in words. Written
// out, so a reworded line is a decision and not a rename.
func TestTheQuitConfirmsKeyLineSaysWhatTheKeysDo(t *testing.T) {
	rows := confirmRows(confirmOver(t, 2), 94)
	last := rows[len(rows)-1]
	for _, want := range []string{"↑↓ move", "↵ choose", "esc cancel"} {
		if !strings.Contains(last, want) {
			t.Errorf("the key line %q does not say %q", last, want)
		}
	}
}

// A key line too long for the edge drops esc whole, as the card's does, and is
// never cut mid-word: it is the last row, so it is what a narrow pane cuts first.
func TestTheQuitConfirmsKeyLineIsNeverCutMidWord(t *testing.T) {
	p := confirmOver(t, 2)
	first := 0
	for w := 30; w <= 120; w++ {
		rows := confirmRows(p, w)
		last := rows[len(rows)-1]
		if strings.Contains(last, ellipsis) {
			t.Errorf("at %d the key line is cut: %q", w, last)
		}
		if !strings.Contains(last, cardMoveKeys) {
			t.Errorf("at %d the key line lost the keys that answer: %q", w, last)
		}
		has := strings.Contains(last, escGlyph+" cancel")
		switch {
		case has && first == 0:
			first = w
		case !has && first != 0:
			t.Errorf("at %d esc is gone, though it was drawn at %d: a wider card must never show less", w, first)
		}
	}
	if first == 0 || first == 30 {
		t.Errorf("esc cancel first appears at width %d: this sweep reaches no narrow form of the line", first)
	}
}

// A card is never narrower than a card can be, whatever width it is asked for.
func TestTheQuitConfirmIsNeverNarrowerThanACardCanBe(t *testing.T) {
	p := confirmOver(t, 2)
	for w := 1; w < minBlockWidth; w++ {
		for i, row := range confirmRows(p, w) {
			if got := lipgloss.Width(row); got != minBlockWidth {
				t.Errorf("asked for %d columns, row %d is %d wide, want the floor %d: %q", w, i, got, minBlockWidth, row)
			}
		}
	}
}

// Who stays parked is wrapped, never cut: it is the half of the card that says
// what the quit does not reach.
func TestTheParkedLineIsWrappedNotCut(t *testing.T) {
	p := confirmOver(t, 2)
	p.Parked = []string{"otto", "pia", "quincy", "ravi", "sol", "tove"}
	for _, w := range []int{40, 52, 94} {
		out := stripANSI(p.View(w))
		if strings.Contains(out, ellipsis) {
			t.Errorf("at %d something is cut:\n%s", w, out)
		}
		flat := strings.Join(strings.Fields(out), " ")
		for _, name := range p.Parked {
			if !strings.Contains(flat, agentPrefix+name) {
				t.Errorf("at %d the parked line lost %s:\n%s", w, name, out)
			}
		}
	}
}

// --- a pane too short for the whole card ------------------------------------

// quitHeights is a card's height in each tier at one width.
func quitHeights(p Picker, w int) (whole, short, count int) {
	return lipgloss.Height(p.quitCard(w, quitWhole)), lipgloss.Height(p.quitCard(w, quitShort)), lipgloss.Height(p.quitCard(w, quitCount))
}

// A team too long to name in the room a pane has falls back to its count, so the
// quit row and the key line stay on screen: the tiers are ordered, each is drawn
// exactly when it fits, and nothing taller than the room is drawn once the count
// fits.
func TestALongTeamFallsBackToItsCountBeforeTheQuitRowIsCut(t *testing.T) {
	p := confirmOver(t, 45)
	quitRow := fmt.Sprintf(quitTeamOption, plural(45, "agent"))
	for _, w := range []int{40, 94} {
		whole, short, count := quitHeights(p, w)
		if count >= short || short >= whole {
			t.Fatalf("at %d the tiers are %d, %d and %d rows: this team does not reach all three", w, whole, short, count)
		}
		for room := 1; room <= whole+2; room++ {
			p.room = room
			out := stripANSI(p.View(w))
			if room >= count {
				if h := lipgloss.Height(out); h > room {
					t.Errorf("at %d room %d draws %d rows", w, room, h)
				}
				if !strings.Contains(out, quitRow) || !strings.Contains(out, cardMoveKeys) {
					t.Errorf("at %d room %d lost the quit row or the key line:\n%s", w, room, out)
				}
			}
			if got, want := strings.Contains(out, agentPrefix+p.Names[0]), room >= short; got != want {
				t.Errorf("at %d room %d: names drawn %v, want %v (the tiers are %d, %d, %d rows)", w, room, got, want, whole, short, count)
			}
			if got, want := strings.Contains(out, quitNeverMindDetail), room >= whole; got != want {
				t.Errorf("at %d room %d: descriptions drawn %v, want %v", w, room, got, want)
			}
			if got, want := strings.Contains(out, plural(45, "live agent")), room < short; got != want {
				t.Errorf("at %d room %d: count drawn %v, want %v", w, room, got, want)
			}
		}
	}
}

// quitHost is the same confirm over a team of n, typed in the room and typed in
// one member's conversation: each pane gives it its room by its own rule.
type quitHost struct {
	name string
	app  App
	pane func(a App, width, height int) string
}

func quitHosts(t *testing.T, n int) []quitHost {
	t.Helper()
	extra := make([]rpc.SessionStatus, 0, n)
	for i := 2; i < n; i++ {
		extra = append(extra, rpc.SessionStatus{ID: fmt.Sprintf("b%02d", i), Name: fmt.Sprintf("bot%02d", i), Team: "backend", State: rpc.StateIdle})
	}
	extra = append(extra, ottoParked())
	room := backendRoom(t, extra...)
	dm := pick(room, "s1").openDMWith("s1", "sydney").applyGeometry()
	hosts := []quitHost{
		{"the room", room, func(a App, w, h int) string { return a.roomPane("", w, h) }},
		{"a conversation", dm, func(a App, w, h int) string { return a.dmPane("s1", w, h) }},
	}
	for i, host := range hosts {
		next, _, _ := host.app.slash(quitVerb + " @backend")
		if !next.picker.Open() {
			t.Fatalf("%s: /quit @backend opened no confirm", host.name)
		}
		hosts[i].app = next
	}
	return hosts
}

// The pane hands the confirm exactly the rows it has: across pane heights, in the
// room and in a conversation, for a small team and a team of 45, the pane is
// never taller than the same pane with no confirm, each tier is drawn exactly when
// the room holds it, and the quit row and the key line are on screen whenever the
// count fits.
func TestAPaneGivesTheQuitConfirmItsRoom(t *testing.T) {
	for _, n := range []int{2, 45} {
		for _, host := range quitHosts(t, n) {
			sweepTheConfirm(t, fmt.Sprintf("%s, %d members", host.name, n), host)
		}
	}
}

func sweepTheConfirm(t *testing.T, name string, host quitHost) {
	t.Helper()
	for cursor := range 2 {
		host.app.picker.Cursor = cursor
		sweepTheConfirmAt(t, fmt.Sprintf("%s, cursor %d", name, cursor), host)
	}
}

func sweepTheConfirmAt(t *testing.T, name string, host quitHost) {
	t.Helper()
	const width = 100
	a := host.app
	bare := a
	bare.picker = Picker{}
	whole, short, count := quitHeights(a.picker, width)
	quitRow := fmt.Sprintf(quitTeamOption, plural(len(a.picker.Targets), "agent"))
	sawWhole, sawShort, sawCount := false, false, false
	for h := 10; h <= 60; h++ {
		pane := host.pane(a, width, h)
		out := stripANSI(pane)
		if got, want := lipgloss.Height(pane), lipgloss.Height(host.pane(bare, width, h)); got != want {
			t.Errorf("%s, pane height %d: %d rows with the confirm and %d without", name, h, got, want)
		}
		room := a.menuRoom(a.focus, width, h)
		if room < count {
			continue
		}
		if !strings.Contains(out, quitRow) || !strings.Contains(out, cardMoveKeys) {
			t.Errorf("%s, pane height %d (room %d, count tier %d rows): the quit row or the key line is gone:\n%s", name, h, room, count, out)
		}
		hasDetail, hasNames := strings.Contains(out, quitDetailOf(len(a.picker.Targets), a.picker.Cursor)), strings.Contains(out, agentPrefix+a.picker.Names[0])
		if hasDetail != (room >= whole) || hasNames != (room >= short) {
			t.Errorf("%s, pane height %d: room %d, slot %v, names %v, want the tiers of %d, %d and %d rows",
				name, h, room, hasDetail, hasNames, whole, short, count)
		}
		sawWhole, sawShort, sawCount = sawWhole || hasDetail, sawShort || (hasNames && !hasDetail), sawCount || !hasNames
	}
	if !sawWhole || (len(a.picker.Targets) > 2 && (!sawShort || !sawCount)) {
		t.Errorf("%s: the sweep drew whole=%v short=%v count=%v, so it is not exercising the tiers", name, sawWhole, sawShort, sawCount)
	}
}
