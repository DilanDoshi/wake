package ui

// The board draws an agent on several teams under every team it is on, in rows and
// in tiles, and marks every copy of the selected one the way the roster does: the
// cursor's own in the accent, the other copies a level dimmer.

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// multiTeamBoard is the board over multiTeamStatus, cursor on alex in backend.
func multiTeamBoard(t *testing.T, tiled bool) App {
	t.Helper()
	fresh(t)
	// Tall enough to hold both team shelves of tiles, each with its 20-row floor.
	a := NewRoomApp(&recorder{}, Stream{}, nil).withSize(160, 80)
	st := multiTeamStatus()
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	m, _ := typeAndSubmit(a, boardVerb)
	a = m.(App)
	a.board.Tiled = tiled
	a.board.Selected, a.board.Box = "s1", "backend"
	return a
}

func TestTheBoardRowsDrawAnAgentUnderEveryTeamItIsOn(t *testing.T) {
	a := multiTeamBoard(t, false)
	out := stripANSI(a.boardView(a.boardAgents(), 120))
	if n := strings.Count(out, " alex "); n != 2 {
		t.Errorf("alex is drawn %d times, want once under each of its two teams:\n%s", n, out)
	}
	if b, f, last := strings.Index(out, "backend"), strings.Index(out, "frontend"), strings.LastIndex(out, " alex "); b < 0 || f < b || last < f {
		t.Errorf("alex's second row is not under frontend's header:\n%s", out)
	}
}

// Two levels in the rows: the cursor's own row in the accent, the other copy the
// accent faint, everybody else in the ordinary text colour.
func TestEveryBoardRowOfTheSelectedAgentIsLitAndTheCursorsOwnIsBrighter(t *testing.T) {
	forceTrueColour(t)
	lit := escOf(t, lipgloss.NewStyle().Foreground(Accent))
	dim := escOf(t, lipgloss.NewStyle().Foreground(Accent).Faint(true))
	plain := escOf(t, lipgloss.NewStyle().Foreground(Text))

	for _, cursorIn := range []string{"backend", "frontend"} {
		a := multiTeamBoard(t, false)
		a.board.Box = cursorIn
		rows := map[string][]string{}
		for _, line := range strings.Split(a.boardView(a.boardAgents(), 120), "\n") {
			for _, name := range []string{"alex", "bob", "cora"} {
				if strings.Contains(stripANSI(line), " "+name+" ") {
					rows[name] = append(rows[name], line)
				}
			}
		}
		if len(rows["alex"]) != 2 {
			t.Fatalf("cursor in %s: %d rows for alex, want 2", cursorIn, len(rows["alex"]))
		}
		cursor, other := rows["alex"][0], rows["alex"][1] // backend's box is drawn first
		if cursorIn == "frontend" {
			cursor, other = other, cursor
		}
		if !strings.HasPrefix(cursor, lit) {
			t.Errorf("cursor in %s: the cursor's own row opens with %q, want the accent", cursorIn, cursor[:min(len(cursor), 24)])
		}
		if !strings.HasPrefix(other, dim) {
			t.Errorf("cursor in %s: the other copy opens with %q, want the accent faint", cursorIn, other[:min(len(other), 24)])
		}
		for _, name := range []string{"bob", "cora"} {
			if !strings.HasPrefix(rows[name][0], plain) {
				t.Errorf("cursor in %s: %s's row opens with %q, want the plain text colour", cursorIn, name, rows[name][0][:min(len(rows[name][0]), 24)])
			}
		}
	}
}

// The row view's cursor walks every drawn row, so alex is two stops.
func TestTheBoardRowsWalkEveryDrawnRowOfAnAgentOnSeveralTeams(t *testing.T) {
	a := multiTeamBoard(t, false)
	agents := a.boardAgents()
	var want []string
	for _, ag := range agents {
		want = append(want, ag.ID+"@"+ag.Box())
	}
	var visited []string
	for range agents {
		visited = append(visited, a.board.Selected+"@"+a.board.Box)
		a, _, _ = a.boardKey(tea.KeyMsg{Type: tea.KeyDown})
	}
	if !slices.Equal(visited, rotatedTo(want, "s1@backend")) {
		t.Errorf("↓ visited %v, want every drawn row once: %v", visited, want)
	}
}

// rotatedTo is list started at its element want, as a walk that began there reads.
func rotatedTo(list []string, want string) []string {
	i := slices.Index(list, want)
	return append(slices.Clone(list[i:]), list[:i]...)
}

// Tiles: one tile per team shelf, the cursor's border the accent, the other
// copy's the dimmer accent (a border cannot be faint), the rest the grey.
func TestEveryTileOfTheSelectedAgentIsMarkedAndTheCursorsOwnIsBrighter(t *testing.T) {
	forceTrueColour(t)
	lit := escOf(t, lipgloss.NewStyle().Foreground(Accent)) + "╭"
	copyEdge := escOf(t, lipgloss.NewStyle().Foreground(AccentCopy)) + "╭"
	grey := escOf(t, lipgloss.NewStyle().Foreground(Border)) + "╭"
	if lit == copyEdge || copyEdge == grey {
		t.Fatalf("the three borders are not three escapes: %q %q %q", lit, copyEdge, grey)
	}

	for _, cursorIn := range []string{"backend", "frontend"} {
		a := multiTeamBoard(t, true)
		a.board.Box = cursorIn
		out := a.tileView(a.boardAgents(), 150)
		if n := strings.Count(stripANSI(out), "alex"); n != 2 {
			t.Fatalf("cursor in %s: alex is drawn in %d tiles, want one per team shelf", cursorIn, n)
		}
		for name, want := range map[string]int{lit: 1, copyEdge: 1, grey: 2} {
			if got := strings.Count(out, name); got != want {
				t.Errorf("cursor in %s: %d tiles open with %q, want %d", cursorIn, got, name, want)
			}
		}
	}
}

// The tile walk, like the sidebar's, visits both of alex's tiles.
func TestTheTileCursorVisitsBothTilesOfAnAgentOnSeveralTeams(t *testing.T) {
	a := multiTeamBoard(t, true)
	seen := map[string]bool{}
	for _, key := range []tea.KeyType{tea.KeyRight, tea.KeyDown, tea.KeyLeft, tea.KeyDown, tea.KeyRight, tea.KeyUp} {
		seen[a.board.Selected+"@"+a.board.Box] = true
		a, _, _ = a.boardKey(tea.KeyMsg{Type: key})
	}
	for _, want := range []string{"s1@backend", "s1@frontend"} {
		if !seen[want] {
			t.Errorf("the tile cursor never stood on %s: %v", want, seen)
		}
	}
}

// The cursor on a dispatch is one row: alex's other box draws the same dispatch
// under it, and that one is not selected too.
func TestOnlyTheCursorsOwnCopyOfASubagentRowIsCursoredOnTheBoard(t *testing.T) {
	forceTrueColour(t)
	accent := escOf(t, AccentStyle)
	for _, box := range []string{"backend", "frontend"} {
		a := multiTeamBoard(t, false)
		sub := started("t1", "d1", "counting lines", "general-purpose", core.TaskAgent)
		a = a.applyFrame(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &sub})
		a.board.Selected, a.board.Box, a.board.SelectedTask = "s1", box, "d1"
		out := a.boardView(a.boardAgents(), 120)
		if got := strings.Count(stripANSI(out), "general-purpose"); got != 2 {
			t.Fatalf("the board draws %d dispatch rows, want one under each of alex's boxes:\n%s", got, stripANSI(out))
		}
		if n := litAs(out, accent, "general-purpose"); n != 1 {
			t.Errorf("cursor on the dispatch in %s: %d dispatch rows are cursored, want 1\n%s", box, n, stripANSI(out))
		}
	}
}

// The title counts agents, as `all · N` does: alex on two teams is one of the three,
// in rows and in tiles.
func TestTheBoardTitleCountsAnAgentOnSeveralTeamsOnce(t *testing.T) {
	for _, tiled := range []bool{false, true} {
		a := multiTeamBoard(t, tiled)
		out := stripANSI(a.boardView(a.boardAgents(), 120))
		if !strings.Contains(out, boardTitle+" — 3 agents") {
			t.Errorf("tiled=%v: the title does not say 3 agents:\n%s", tiled, strings.Split(out, "\n")[0])
		}
	}
}

// A window that starts on alex's second row says where it starts, in rows: the
// first row of that name is the wrong place, and "of 4 rows" says why the figures
// can pass the count of agents.
func TestTheBoardTitleLocatesAWindowByRowWhenAgentsAreDrawnTwice(t *testing.T) {
	agents := multiTeamAgents(t, multiTeamStatus()) // backend: alex bob; frontend: alex cora
	got := stripANSI(boardTitleLine(agents, agents[2:], 120))
	if !strings.Contains(got, "3 agents") || !strings.Contains(got, "showing 3–4 of 4 rows") {
		t.Errorf("the title reads %q, want 3 agents, showing 3–4 of 4 rows", got)
	}
	// Without a repeat the title is what it was: rows are agents.
	one := multiTeamAgents(t, rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		onTeams("s1", "alex", rpc.StateIdle), onTeams("s2", "bob", rpc.StateIdle), onTeams("s3", "cora", rpc.StateIdle)}})
	if got := stripANSI(boardTitleLine(one, one[1:], 120)); !strings.Contains(got, "3 agents · showing 2–3") || strings.Contains(got, "rows") {
		t.Errorf("a fleet with no repeats reads %q, want 3 agents · showing 2–3", got)
	}
}

// Opening a row of an agent drawn under two teams leaves the sidebar's cursor on
// that row's box, not on the agent's first: a click on the board and ↵ on the
// cursored row both.
func TestOpeningTheSecondCopyFromTheBoardPutsTheSidebarCursorOnIt(t *testing.T) {
	t.Run("a click", func(t *testing.T) {
		a := multiTeamBoard(t, false)
		agents := a.boardAgents()
		for y := range 60 {
			i, dispatch, ok := a.boardHit(5, y, agents)
			if !ok || dispatch != "" || agents[i].ID != "s1" || agents[i].Box() != "frontend" {
				continue
			}
			next, _ := a.boardMouse(tea.MouseMsg{X: 5, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
			if next.roster.Selected != "s1" || next.roster.Box != "frontend" {
				t.Errorf("a click on alex's frontend row left the sidebar cursor on %q in %q", next.roster.Selected, next.roster.Box)
			}
			return
		}
		t.Fatal("no board row is alex's in frontend")
	})
	t.Run("a click on a tile", func(t *testing.T) {
		a := multiTeamBoard(t, true)
		agents := a.boardAgents()
		for y := range 100 {
			for x := 0; x < 100; x += 4 {
				if i, _, ok := a.boardHit(x, y, agents); !ok || agents[i].ID != "s1" || agents[i].Box() != "frontend" {
					continue
				}
				next, _ := a.boardMouse(tea.MouseMsg{X: x, Y: y, Action: tea.MouseActionPress, Button: tea.MouseButtonLeft})
				if next.roster.Selected != "s1" || next.roster.Box != "frontend" {
					t.Errorf("a click on alex's frontend tile left the sidebar cursor on %q in %q", next.roster.Selected, next.roster.Box)
				}
				return
			}
		}
		t.Fatal("no tile is alex's in frontend")
	})
	t.Run("enter", func(t *testing.T) {
		a := multiTeamBoard(t, false)
		a.board.Selected, a.board.Box = "s1", "frontend"
		next, _, _ := a.boardKey(tea.KeyMsg{Type: tea.KeyEnter})
		if next.roster.Selected != "s1" || next.roster.Box != "frontend" {
			t.Errorf("↵ on alex's frontend row left the sidebar cursor on %q in %q", next.roster.Selected, next.roster.Box)
		}
	})
}
