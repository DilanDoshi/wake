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
