package ui

// An agent on several teams (owner's 2026-12-08 ask) is a row in every team box it
// is on: the same row, in the same state, counted once under `all`. Selecting it
// lights every copy of its row, the copy under the cursor in today's lit style and
// the others a level dimmer; the walk stops on each row and a click on any copy
// opens the same agent.

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// onTeams is a session on the given teams, through SetTeams as the daemon writes it.
func onTeams(id, name, state string, teams ...string) rpc.SessionStatus {
	s := rpc.SessionStatus{ID: id, Name: name, State: state}
	s.SetTeams(teams)
	return s
}

// multiTeamStatus is alex on backend and frontend, bob on backend alone, cora on
// frontend alone.
func multiTeamStatus() rpc.Status {
	return rpc.Status{
		Running: true,
		Teams:   []string{"backend", "frontend"},
		Sessions: []rpc.SessionStatus{
			onTeams("s1", "alex", rpc.StateIdle, "backend", "frontend"),
			onTeams("s2", "bob", rpc.StateIdle, "backend"),
			onTeams("s3", "cora", rpc.StateIdle, "frontend"),
		},
	}
}

func multiTeamAgents(t testing.TB, st rpc.Status) []Agent {
	t.Helper()
	f := (Fleet{}).WithStatus(&st)
	return f.sectioned(f.OnRoster())
}

// multiTeamApp is the room with the sidebar drawn over multiTeamStatus.
func multiTeamApp(t testing.TB, st rpc.Status) App {
	t.Helper()
	fresh(t)
	a := NewRoomApp(&recorder{}, Stream{}, nil).withSize(200, 40)
	a.layout.ShowRoster = true
	return a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st}).resizePanes()
}

// rowOfCopy is the screen row of id's roster row in one team's box.
func rowOfCopy(t testing.TB, a App, id, box string) int {
	t.Helper()
	for y := range a.paneHeight() {
		if spot, ok := a.clickedRow(y); ok && spot.agent.ID == id && spot.dispatch == "" && spot.header == "" && spot.agent.Box() == box {
			return y
		}
	}
	t.Fatalf("no roster row is %s's in %q", id, box)
	return 0
}

var alexRow = regexp.MustCompile(`^│ \S+ alex\b`)

func TestAnAgentOnTwoTeamsIsDrawnInEveryBoxItIsOn(t *testing.T) {
	col := sideColumn(multiTeamApp(t, multiTeamStatus()))

	var at []int
	for i, row := range col {
		if alexRow.MatchString(row) {
			at = append(at, i)
		}
	}
	if len(at) != 2 {
		t.Fatalf("alex is drawn %d times, want once in each of the two boxes:\n%s", len(at), strings.Join(col, "\n"))
	}
	if col[at[0]] != col[at[1]] {
		t.Errorf("the two copies differ: %q and %q - the same agent, the same state", col[at[0]], col[at[1]])
	}
	if h := rowContaining(col, "backend"); h < 0 || h > at[0] || rowContaining(col[at[0]:], "frontend") < 0 {
		t.Errorf("the first copy is not in backend's box and the second in frontend's:\n%s", strings.Join(col, "\n"))
	}
	if !strings.Contains(strings.Join(col, "\n"), "all · 3") {
		t.Errorf("all does not count three agents, alex once:\n%s", strings.Join(col, "\n"))
	}
	if strings.Contains(strings.Join(col, "\n"), unteamedLabel) {
		t.Errorf("the no-team box is drawn though every agent is on a team:\n%s", strings.Join(col, "\n"))
	}
}

// escOf is the escape sequence a style opens with at the forced profile, derived
// from a style built here and not read out of the code under test.
func escOf(t testing.TB, s lipgloss.Style) string {
	t.Helper()
	esc, _, ok := strings.Cut(s.Render("x"), "x")
	if !ok || esc == "" {
		t.Fatalf("lipgloss emitted no escape for the style at this profile")
	}
	return esc
}

// The two lit levels at the sidebar's real width: the copy under the cursor wears
// the accent as ever, every other copy the accent faint, and an agent nobody
// selected wears neither. Both boxes take a turn as the cursor's.
func TestEveryCopyOfTheSelectedAgentIsLitAndTheCursorsOwnIsBrighter(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0) // termenv.TrueColor, so the two levels render apart
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
	lit := escOf(t, lipgloss.NewStyle().Foreground(Accent))
	dim := escOf(t, lipgloss.NewStyle().Foreground(Accent).Faint(true))
	plain := escOf(t, lipgloss.NewStyle().Foreground(Text))
	if lit == dim {
		t.Fatalf("the two levels are one escape: %q", lit)
	}
	agents := multiTeamAgents(t, multiTeamStatus())

	for _, cursorIn := range []string{"backend", "frontend"} {
		out := Roster{Selected: "s1", Box: cursorIn}.View(agents, noSubsOf, boxedWidth, 14)
		lines := strings.Split(out, "\n")
		for _, line := range lines {
			if w := ansi.StringWidth(line); w != boxedWidth {
				t.Errorf("cursor in %s: a row is %d cells, want %d: %q", cursorIn, w, boxedWidth, stripANSI(line))
			}
		}
		var copies []string
		for _, line := range lines {
			if alexRow.MatchString(stripANSI(line)) {
				copies = append(copies, line)
			}
		}
		if len(copies) != 2 {
			t.Fatalf("cursor in %s: %d copies of alex drawn, want 2", cursorIn, len(copies))
		}
		// backend's box is drawn first, frontend's second.
		cursor, other := copies[0], copies[1]
		if cursorIn == "frontend" {
			cursor, other = other, cursor
		}
		if !strings.Contains(cursor, lit+"○ alex") || strings.Contains(cursor, dim) {
			t.Errorf("cursor in %s: the cursor's own copy is %q, want the accent alone", cursorIn, cursor)
		}
		if !strings.Contains(other, dim+"○ alex") {
			t.Errorf("cursor in %s: the other copy is %q, want the accent faint", cursorIn, other)
		}
		for _, name := range []string{"bob", "cora"} {
			if !strings.Contains(out, plain+"○ "+name) || strings.Contains(out, lit+"○ "+name) || strings.Contains(out, dim+"○ "+name) {
				t.Errorf("cursor in %s: %s, whom nobody selected, is lit", cursorIn, name)
			}
		}
	}
}

// Selecting an agent on one team lights it in that box alone, and leaves another
// agent's copies dark.
func TestSelectingAnAgentOnOneTeamLightsOnlyItsOwnRow(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0)
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
	lit := escOf(t, lipgloss.NewStyle().Foreground(Accent))
	dim := escOf(t, lipgloss.NewStyle().Foreground(Accent).Faint(true))
	agents := multiTeamAgents(t, multiTeamStatus())

	out := Roster{Selected: "s2", Box: "backend"}.View(agents, noSubsOf, boxedWidth, 14)
	if !strings.Contains(out, lit+"○ bob") {
		t.Errorf("bob, the selection, is not lit:\n%q", out)
	}
	if strings.Contains(out, lit+"○ alex") || strings.Contains(out, dim+"○ alex") {
		t.Errorf("alex is lit though bob is the selection:\n%q", out)
	}
	if strings.Contains(out, dim) {
		t.Errorf("a dim copy is drawn though bob has none:\n%q", out)
	}
}

// ⇧↑↓ stops on every row an agent is drawn in, each its own stop with its box.
func TestTheWalkStopsOnEachRowOfAnAgentOnSeveralTeams(t *testing.T) {
	stops := channelStops(multiTeamAgents(t, multiTeamStatus()), noSubsOf)
	var got []string
	for _, s := range stops {
		if s.Header != "" {
			got = append(got, "#"+s.Header)
		} else {
			got = append(got, s.Selected+"@"+s.Box)
		}
	}
	for _, want := range []string{"s1@backend", "s1@frontend"} {
		if n := countOf(got, want); n != 1 {
			t.Errorf("the walk has %d stops for %s, want 1: %v", n, want, got)
		}
	}
	if countOf(got, "s2@backend") != 1 || countOf(got, "s3@frontend") != 1 || len(got) != 7 {
		t.Errorf("the walk is %v, want all, two headers and four rows", got)
	}
	if i, j := slices.Index(got, "s1@backend"), slices.Index(got, "#frontend"); i < 0 || j < i {
		t.Errorf("alex's backend stop does not come before frontend's header: %v", got)
	}
}

func countOf(list []string, want string) int {
	n := 0
	for _, s := range list {
		if s == want {
			n++
		}
	}
	return n
}

// The keys reach every one of those stops, in the order they are drawn, and come
// round to the first again.
func TestShiftDownVisitsBothCopiesOfAnAgentOnSeveralTeams(t *testing.T) {
	a := multiTeamApp(t, multiTeamStatus())
	stops := channelStops(a.fleet.sectioned(a.rosterAgents()), a.fleet.RunningTasks)
	a.roster = stops[0]
	var visited []Roster
	for range stops {
		a, _ = keyVia(a, tea.KeyShiftDown)
		visited = append(visited, a.roster)
	}
	want := append(slices.Clone(stops[1:]), stops[0])
	if !slices.EqualFunc(visited, want, func(x, y Roster) bool { return x.Selected == y.Selected && x.Box == y.Box && x.Header == y.Header }) {
		t.Errorf("⇧↓ visited %+v, want the walk %+v", visited, want)
	}
	for _, r := range visited {
		if r.Selected == "s1" && r.Box == "" {
			t.Errorf("a stop on alex names no box: %+v", r)
		}
	}
}

// A click on either copy of an agent opens the one agent: the second is a focus
// change, never a second pane of one conversation.
func TestAClickOnEitherCopyOpensTheSameAgentOnce(t *testing.T) {
	a := multiTeamApp(t, multiTeamStatus())

	a, _ = click(a, sidebarX(a), rowOfCopy(t, a, "s1", "backend"))
	if want := []string{"", "s1"}; !slices.Equal(tops(a), want) {
		t.Fatalf("columns %q after a click on alex's backend row, want %q", tops(a), want)
	}
	if a.roster.Selected != "s1" || a.roster.Box != "backend" {
		t.Errorf("the cursor is %+v, want alex in backend", a.roster)
	}

	a, _ = click(a, sidebarX(a), rowOfCopy(t, a, "s1", "frontend"))
	if want := []string{"", "s1"}; !slices.Equal(tops(a), want) {
		t.Errorf("columns %q after a click on alex's frontend row, want %q: one conversation in two panes is two composers writing to one agent", tops(a), want)
	}
	if a.focus != "s1" {
		t.Errorf("focus %q, want alex's pane", a.focus)
	}
	if a.roster.Selected != "s1" || a.roster.Box != "frontend" {
		t.Errorf("the cursor is %+v, want alex in frontend: the copy that was clicked", a.roster)
	}
}

// ⌃X stops once per blocked agent, however many boxes it is drawn in.
func TestNextBlockedStopsOnceForAnAgentOnSeveralTeams(t *testing.T) {
	st := multiTeamStatus()
	st.Sessions[0].State = rpc.StateBlocked
	st.Sessions[2].State = rpc.StateBlocked
	agents := multiTeamAgents(t, st)

	r := Roster{}.Next(agents)
	var order []string
	for range 4 {
		order = append(order, r.Selected)
		r = r.Next(agents)
	}
	if want := []string{"s1", "s3", "s1", "s3"}; !slices.Equal(order, want) {
		t.Errorf("⌃X visited %v, want %v: alex is one blocked agent, not two", order, want)
	}
}

// A parked agent keeps its teams, so it is drawn in each of its boxes too. (A ⌃C
// park stays a row of its live daemon's; the park book's own agents are drawn
// nowhere until woken - rpc.Status.Parked.)
func TestAParkedAgentOnSeveralTeamsIsDrawnInEveryBox(t *testing.T) {
	st := multiTeamStatus()
	st.Sessions[0] = onTeams("s1", "alex", rpc.StateParked, "backend", "frontend")

	col := sideColumn(multiTeamApp(t, st))
	n := 0
	for _, row := range col {
		if alexRow.MatchString(row) {
			n++
		}
	}
	if n != 2 {
		t.Errorf("a parked alex is drawn %d times, want once in each box:\n%s", n, strings.Join(col, "\n"))
	}
}

// A team whose members are all parked is still a header the operator can pick as a
// channel, and is not a live `@team` the room offers: nothing there would receive it.
func TestATeamOfOnlyParkedAgentsIsAChannelAndNotALiveAtTeam(t *testing.T) {
	st := rpc.Status{
		Running: true,
		Teams:   []string{"backend", "frontend"},
		Sessions: []rpc.SessionStatus{
			onTeams("s1", "alex", rpc.StateParked, "backend", "frontend"),
			onTeams("s3", "cora", rpc.StateIdle, "frontend"),
		},
	}
	a := multiTeamApp(t, st).withDraft("@")
	if !slices.Contains(a.completion.offers, agentPrefix+"frontend") {
		t.Errorf("the live team frontend is not offered: %v", a.completion.offers)
	}
	if slices.Contains(a.completion.offers, agentPrefix+"backend") {
		t.Errorf("backend, whose only member is parked, is offered as a live @team: %v", a.completion.offers)
	}

	a = multiTeamApp(t, st).selectChannel("backend")
	if a.room.channel != "backend" {
		t.Errorf("the room's channel is %q after picking backend's header, want backend: its parked member is drawn under it", a.room.channel)
	}
}

// litAs is how many rows draw text after an esc style opens.
func litAs(view, esc, text string) (n int) {
	for _, line := range strings.Split(view, "\n") {
		if i := strings.Index(line, esc); i >= 0 && strings.Contains(stripANSI(line[i:]), text) {
			n++
		}
	}
	return n
}

// A report that moves the selected agent between teams leaves the cursor's box
// naming a box it is no longer in. Its row is still the cursor's, so it is drawn
// the brightest, not as a copy of itself: `/team x` on the agent you have selected.
func TestTheCursorRowIsBrightWhenAReportMovesItsAgentToAnotherBox(t *testing.T) {
	forceTrueColour(t)
	lit := escOf(t, lipgloss.NewStyle().Foreground(Accent))
	dim := escOf(t, lipgloss.NewStyle().Foreground(Accent).Faint(true))

	for _, tc := range []struct {
		name   string
		cursor Roster
		status rpc.Status
	}{
		{"an agent with no team gets one", Roster{Selected: "s1", Box: ""}, rpc.Status{Running: true, Teams: []string{"backend"},
			Sessions: []rpc.SessionStatus{onTeams("s1", "alex", rpc.StateIdle, "backend"), onTeams("s2", "bob", rpc.StateIdle)}}},
		{"an agent leaves the team the cursor is in", Roster{Selected: "s1", Box: "backend"}, rpc.Status{Running: true, Teams: []string{"backend", "frontend"},
			Sessions: []rpc.SessionStatus{onTeams("s1", "alex", rpc.StateIdle, "frontend"), onTeams("s2", "bob", rpc.StateIdle, "backend")}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			agents := multiTeamAgents(t, tc.status)
			out := tc.cursor.View(agents, noSubsOf, boxedWidth, 14)
			if n := litAs(out, lit, "\u25cb alex"); n != 1 {
				t.Errorf("alex's one row is not the accent, bright: %d rows\n%s", n, stripANSI(out))
			}
			if n := litAs(out, dim, "\u25cb alex"); n != 0 {
				t.Errorf("alex's one row is drawn as a copy of itself, faint\n%s", stripANSI(out))
			}
		})
	}
}

// The cursor on a subagent row is one row: the same dispatch under the agent's
// other box is not selected too.
func TestOnlyTheCursorsOwnCopyOfASubagentRowIsSelected(t *testing.T) {
	forceTrueColour(t)
	accent := escOf(t, AccentStyle)
	subs := func(id string) []Task {
		if id != "s1" {
			return nil
		}
		return []Task{{ID: "t1", Dispatch: "d1", Kind: core.TaskAgent, Name: "worker", Status: core.TaskRunning}}
	}
	agents := multiTeamAgents(t, multiTeamStatus())
	for _, box := range []string{"backend", "frontend"} {
		out := Roster{Selected: "s1", Box: box, SelectedTask: "d1"}.View(agents, subs, boxedWidth, 20)
		if n := litAs(out, accent, "worker"); n != 1 {
			t.Errorf("cursor on the dispatch in %s: %d dispatch rows are selected, want 1\n%s", box, n, stripANSI(out))
		}
	}
}

// Box is asked per row, per hit-test and per draw, so it reads the agent's team
// list in place rather than splitting it into a new slice each time.
func TestAnAgentsBoxIsReadWithoutAllocating(t *testing.T) {
	agents := multiTeamAgents(t, multiTeamStatus())
	var boxes []string
	if n := testing.AllocsPerRun(100, func() {
		boxes = boxes[:0]
		for _, a := range agents {
			boxes = append(boxes, a.Box())
		}
	}); n != 0 {
		t.Errorf("Box allocated %v times over %d agents, want none", n, len(agents))
	}
	if want := []string{"backend", "backend", "frontend", "frontend"}; !slices.Equal(boxes, want) {
		t.Errorf("boxes = %q, want %q", boxes, want)
	}
}
