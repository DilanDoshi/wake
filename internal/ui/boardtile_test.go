package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// partialEv is a streamed token event - the board DM folds it into its preview.
func partialEv(text string) core.Event {
	return core.Event{Kind: core.KindPartialText, Text: text}
}

// assistantBlock is a completed prose block - the board DM renders it into the
// transcript the tile draws.
func assistantBlock(text string) core.Event {
	return core.Event{Kind: core.KindAssistantText, Text: text}
}

// The tiled board draws every agent boardApp seats - alex, sydney and robin,
// per the fixture's real names (not the brief's placeholders) - each in its
// own rounded box.
func TestTiledBoardDrawsARoundedTilePerAgent(t *testing.T) {
	a := boardApp(t)
	a.board.Tiled = true
	out := a.View()
	if !strings.Contains(out, "╭") || !strings.Contains(out, "╰") {
		t.Fatalf("the tiled board drew no rounded borders.\n%s", out)
	}
	for _, name := range []string{"alex", "sydney", "robin"} {
		if !strings.Contains(out, name) {
			t.Fatalf("no tile for @%s.\n%s", name, out)
		}
	}
}

// A tile shows the agent's transcript, not its last line. alex is the working
// one in boardApp's fixture - OnRoster()[0] is sydney, sorted first because
// attention order puts blocked ahead of working, so the agent under test is
// looked up by name rather than assumed to be the first row.
func TestTileShowsTheTranscriptOfAnAgent(t *testing.T) {
	a := boardApp(t)
	a.board.Tiled = true
	working, ok := a.fleet.ByName("alex")
	if !ok || working.State != rpc.StateWorking {
		t.Fatal("precondition: boardApp does not seat alex as the working agent")
	}
	a = a.ensureBoardDMs().foldBoard(working.ID, assistantBlock("wiring the auth guard"))
	if !strings.Contains(a.View(), "wiring the auth guard") {
		t.Fatalf("the tile did not show its transcript.\n%s", a.View())
	}
}

// boardApp gives alex one running subagent before the board opens (see
// boardApp); the tile states that count rather than a zero the fixture
// cannot back up.
func TestTileShowsSubagentCount(t *testing.T) {
	a := boardApp(t)
	a.board.Tiled = true
	if !strings.Contains(a.View(), "⤷ 1 subagent") {
		t.Fatalf("the tile did not state alex's subagent count.\n%s", a.View())
	}
}

// A working tile's live tail can wrap to more rows than its cell has. The tile
// must still draw exactly its cell height - titledBox never constrains height,
// so an overshoot here grows the whole tile row and shifts every row below it,
// breaking the grid's fixed-height invariant boardHit's click math depends on.
// Measured on a.tile directly, since tiles sit side by side in a row
// (lipgloss.JoinHorizontal) and a single tile's row count is not separable from
// the joined row once assembled into the whole board.
func TestATileNeverOvershootsItsCellHeightWhenTheTranscriptWraps(t *testing.T) {
	a := boardApp(t)
	a.board.Tiled = true
	working, ok := a.fleet.ByName("alex")
	if !ok || working.State != rpc.StateWorking {
		t.Fatal("precondition: boardApp does not seat alex as the working agent")
	}
	g := a.boardTileLayout(a.boardAgents())

	// A transcript long enough to wrap past the cell body and exercise the
	// fill/truncate path.
	a = a.ensureBoardDMs().foldBoard(working.ID, assistantBlock(strings.Repeat("wiring the auth guard ", 80)))
	_ = a.View() // exercises the tiled render path end to end

	ag, _ := a.fleet.Agent(working.ID)
	out := a.tile(ag, g.cellW, g.cellH, markNone)
	if got := strings.Count(out, "\n") + 1; got != g.cellH {
		t.Fatalf("the tile drew %d rows with an overflowing transcript, want exactly the cell height %d:\n%s", got, g.cellH, out)
	}
}

// The tile fills with the transcript window rather than the floor a tile's own
// preview keeps (minPreviewRows, the cap of a partial no pane ever sized): a big
// cell shows as many rows of the conversation as its own body can draw - the
// board's revised guardrail 2, bounded to the cell body and with no scrollback.
// The tile's preview and the inbox fold keep the three-row floor; the tile shows
// the whole transcript tail. (A conversation's preview is the window's last rows,
// transcript.tail - the tile never draws it that way.)
func TestABigTileFillsWithTranscriptBeyondThePreviewCap(t *testing.T) {
	a := boardApp(t)
	a.board.Tiled = true
	working, ok := a.fleet.ByName("alex")
	if !ok || working.State != rpc.StateWorking {
		t.Fatal("precondition: boardApp does not seat alex as the working agent")
	}
	g := a.boardTileLayout(a.boardAgents())
	inner := max(g.cellW-boxFrameWidth, 1)

	// Many wrapped rows of output, well past the three-row floor.
	a = a.ensureBoardDMs().foldBoard(working.ID, assistantBlock(strings.Repeat("streamed line of output ", 80)))
	middle := a.tileMiddle(working, inner, g.cellH-tileFrameRows)
	filled := 0
	for _, r := range middle {
		if strings.TrimSpace(ansi.Strip(r)) != "" {
			filled++
		}
	}
	if filled <= minPreviewRows {
		t.Fatalf("the tile filled only %d transcript rows, want more than the preview floor of %d", filled, minPreviewRows)
	}
}

// At a narrow single-column width, a tile's inner width falls below
// minBlockWidth (20) - the floor partial.wrapped() itself wraps at
// (max(p.width, minBlockWidth)) - so a tail line can come back wider than the
// tile it must fit in. titledBox's Width(edge) then word-wraps that
// over-width line, growing the tile past its cell height and misaligning
// boardHit's click math. tailLines must truncate each physical line to the
// tile's own inner width regardless of what floor the tail wrapped at.
func TestATileNeverOvershootsAtNarrowWidthBelowTheWrapFloor(t *testing.T) {
	a := boardApp(t)
	a = a.withSize(20, 30).applyGeometry() // single column: cellW=20, inner=18 < minBlockWidth(20)
	a.board.Tiled = true
	working, ok := a.fleet.ByName("alex")
	if !ok || working.State != rpc.StateWorking {
		t.Fatal("precondition: boardApp does not seat alex as the working agent")
	}
	g := a.boardTileLayout(a.boardAgents())
	inner := max(g.cellW-boxFrameWidth, 1)
	if inner >= minBlockWidth {
		t.Fatalf("precondition: inner=%d is not below minBlockWidth(%d)", inner, minBlockWidth)
	}

	// An unbroken run of characters streamed as a preview, so it wraps at the
	// wrap floor (minBlockWidth=20) with no word boundary to fall short of it -
	// every physical line comes back exactly 20 columns wide, wider than
	// inner(18). tileMiddle's tailLines must truncate each to inner.
	a = a.ensureBoardDMs().foldBoard(working.ID, partialEv(strings.Repeat("x", 400)))
	ag, _ := a.fleet.Agent(working.ID)
	out := a.tile(ag, g.cellW, g.cellH, markNone)
	if got := strings.Count(out, "\n") + 1; got != g.cellH {
		t.Fatalf("the tile drew %d rows at a narrow width, want exactly the cell height %d:\n%s", got, g.cellH, out)
	}
}

// A completed transcript block at a tile narrower than the wrap floor must not
// overshoot the cell height. transcriptWindow floors its render width to
// minBlockWidth(20), so its lines come back wider than a sub-20 inner; tileMiddle
// must clamp each to inner, or titledBox word-wraps the overrun into an extra
// physical row - the same failure the partial path already avoids, on the
// transcript path the code review found unclamped.
func TestATileNeverOvershootsAtNarrowWidthWithACompletedBlock(t *testing.T) {
	a := boardApp(t)
	a = a.withSize(20, 30).applyGeometry() // single column: cellW=20, inner=18 < minBlockWidth(20)
	a.board.Tiled = true
	working, ok := a.fleet.ByName("alex")
	if !ok || working.State != rpc.StateWorking {
		t.Fatal("precondition: boardApp does not seat alex as the working agent")
	}
	g := a.boardTileLayout(a.boardAgents())
	inner := max(g.cellW-boxFrameWidth, 1)
	if inner >= minBlockWidth {
		t.Fatalf("precondition: inner=%d is not below minBlockWidth(%d)", inner, minBlockWidth)
	}

	// A completed block, not a preview - the path that does not go through tailLines.
	a = a.ensureBoardDMs().foldBoard(working.ID, assistantBlock(strings.Repeat("x", 400)))
	ag, _ := a.fleet.Agent(working.ID)
	out := a.tile(ag, g.cellW, g.cellH, markNone)
	if got := strings.Count(out, "\n") + 1; got != g.cellH {
		t.Fatalf("the tile drew %d rows with a narrow completed block, want exactly the cell height %d:\n%s", got, g.cellH, out)
	}
}

// The subagent-count line ("⤷ 1 subagent") is appended to the tile body
// without truncation, unlike the tail and boardDetail lines beside it.
// titledBox's Width(edge) word-wraps it into a second physical row the
// moment inner drops below that line's own display width - a row padRows
// (element-count based) cannot claw back, overshooting the cell height. The
// narrow-width test (width 20, inner 18) never reaches that floor; this one
// picks a width that does, at 13 (inner 11).
func TestATileNeverOvershootsWhenTheSubagentLineWraps(t *testing.T) {
	a := boardApp(t)
	a = a.withSize(13, 30).applyGeometry() // single column: cellW=13, inner=11
	a.board.Tiled = true
	working, ok := a.fleet.ByName("alex")
	if !ok || working.State != rpc.StateWorking {
		t.Fatal("precondition: boardApp does not seat alex as the working agent")
	}
	g := a.boardTileLayout(a.boardAgents())
	inner := max(g.cellW-boxFrameWidth, 1)

	ag, _ := a.fleet.Agent(working.ID)
	subs := len(a.fleet.RunningTasks(ag.ID))
	if subs != 1 {
		t.Fatalf("precondition: alex must have exactly one running subagent, got %d", subs)
	}
	line := fmt.Sprintf("⤷ %d subagent", subs)
	if ansi.StringWidth(line) <= inner {
		t.Fatalf("precondition: %q (width %d) must be wider than inner=%d to reach the wrap point", line, ansi.StringWidth(line), inner)
	}

	out := a.tile(ag, g.cellW, g.cellH, markNone)
	if got := strings.Count(out, "\n") + 1; got != g.cellH {
		t.Fatalf("the tile drew %d rows at inner=%d with the subagent line present, want exactly the cell height %d:\n%s", got, inner, g.cellH, out)
	}
}

// At a small cell the tile body has room for the state line and the subagent
// count - no more. The subagent count, appended last, must survive the row
// budget: it used to be the row padRows dropped whenever the middle ignored the
// budget the framing respected.
func TestATinyTileKeepsTheSubagentCount(t *testing.T) {
	a := boardApp(t)
	a.board.Tiled = true
	ag := Agent{ID: "solo", Name: "solo", State: rpc.StateWorking}

	out := a.tileBody(ag, 40, 2) // a two-row body: state, then the subagent count
	if !strings.Contains(out, "subagent") {
		t.Fatalf("a two-row tile body dropped the subagent count:\n%s", out)
	}
	if got := strings.Count(out, "\n") + 1; got != 2 {
		t.Fatalf("the tile body drew %d rows, want exactly 2:\n%s", got, out)
	}
}

// A control byte in the live tail must not reach the drawn tile: tiles sit
// side by side (lipgloss.JoinHorizontal), so a raw CR or an escape sequence
// in one agent's streamed text could redraw or forge a neighbouring tile -
// boardRow's oneLine rule, one surface over. The check is for the specific
// injected bytes rather than "\x1b" broadly, since lipgloss's own styling
// legitimately emits unrelated SGR escapes for every tile's border and text.
func TestTileTailControlBytesCannotForgeANeighbouringTile(t *testing.T) {
	a := boardApp(t)
	a.board.Tiled = true
	working, ok := a.fleet.ByName("alex")
	if !ok || working.State != rpc.StateWorking {
		t.Fatal("precondition: boardApp does not seat alex as the working agent")
	}
	a = a.ensureBoardDMs().foldBoard(working.ID, partialEv("done\rFORGED\x1b[2Jred"))
	out := a.View()
	if strings.Contains(out, "\r") {
		t.Errorf("a raw carriage return from the live preview reached the tiled board:\n%q", out)
	}
	if strings.Contains(out, "\x1b[2J") {
		t.Errorf("a raw clear-screen escape from the live preview reached the tiled board:\n%q", out)
	}
}

// boardHit in tiles reads the same section-aware geometry the draw used: the
// windowed shelves, each band's height and the cell size, so a click and a tile
// cannot disagree across a section break.
func TestBoardHitInTiledModeReadsTheDrawnGeometry(t *testing.T) {
	a := boardApp(t) // 3 agents, width 120, height 30 (boardApp's own fixture)
	a.board.Tiled = true
	agents := a.boardAgents()

	l := a.boardTileLayout(agents)
	if l.cols < 2 {
		t.Fatalf("precondition: this fixture must lay out at least two columns, got %d", l.cols)
	}

	// A click inside the second tile (row 0, col 1) lands on agents[1].
	x := l.cellW + tileGap + 1 // one column in, one cell past the gap
	y := boardChromeRows + 1   // inside the first tile row's body
	if got, _, ok := a.boardHit(x, y, agents); !ok || got != 1 {
		t.Errorf("boardHit(%d,%d) = (%d, ok=%v), want 1 (row 0, col 1)", x, y, got, ok)
	}

	// A click on the key line, past the padded tile body, opens nothing.
	pastRow := boardChromeRows + l.view
	if _, _, ok := a.boardHit(2, pastRow, agents); ok {
		t.Error("a click past the last tile row resolved to a tile, want none")
	}

	// A click past the last column opens nothing.
	pastCol := l.cols * (l.cellW + tileGap)
	if _, _, ok := a.boardHit(pastCol, boardChromeRows+1, agents); ok {
		t.Error("a click past the last column resolved to a tile, want none")
	}

	// A click above the title row opens nothing.
	if _, _, ok := a.boardHit(2, 0, agents); ok {
		t.Error("a click on the title row resolved to a tile, want none")
	}
}

// A left-press on a tile opens that agent as a new column and closes the
// board - the same placement the row view's click and ↵ now share.
func TestATileClickOpensTheAgentAsANewColumn(t *testing.T) {
	a := boardApp(t)
	a.board.Tiled = true
	agents := a.boardAgents() // [sydney, alex, robin] in attention order

	l := a.boardTileLayout(agents)
	x := l.cellW + tileGap + 1 // second tile: agents[1], alex (s1)
	y := boardChromeRows + 1

	next, _ := a.boardMouse(tea.MouseMsg{
		Action: tea.MouseActionPress, Button: tea.MouseButtonLeft, X: x, Y: y,
	})
	if next.board.Up {
		t.Fatal("a tile click left the board up over the conversation it opened")
	}
	if !next.grid.Has(agents[1].ID) {
		t.Fatalf("a click on the second tile did not open %s", agents[1].Name)
	}
	if next.grid.Cols[0].Top != "" {
		t.Fatal("the room is no longer Cols[0]; the tile click replaced it")
	}
}

// benchTiledApp is a fleet of n working agents with the tiled board up, built
// the way streamingApp (partial_bench_test.go) builds the streaming fleet -
// the same fixture, aimed at the tiled draw instead of the grid.
func benchTiledApp(b *testing.B, n int) App {
	b.Helper()
	fresh(b)
	seed := &rpc.Status{Running: true}
	for i := range n {
		seed.Sessions = append(seed.Sessions, rpc.SessionStatus{
			ID: benchAgentID(i), Name: benchAgentName(i), Dir: "/Users/someone/code/api-v2",
			State: rpc.StateWorking,
		})
	}
	a := NewRoomApp(nil, Stream{}, seed)
	a.board = Board{Up: true, Tiled: true}
	return a.withSize(idleTerminalWidth, idleTerminalHeight).ensureBoardDMs()
}

// BenchmarkTiledBoardFleetSecond prices a fleet-second of thirty agents
// streaming with the wall up: the fold plus a draw. It is the spec's cost
// gate - read the allocs/op, which must not scale with the token count the way
// a per-token fleet copy would (partial.go's withDM trap). Tokens for a paged-off
// agent fold into nothing (foldBoard is gated on a visible tile's board DM), so
// this measures the visible-tile render integral, which is the cost model.
func BenchmarkTiledBoardFleetSecond(b *testing.B) {
	a := benchTiledApp(b, 30)
	const tokensPerSecond = 1300
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for t := 0; t < tokensPerSecond; t++ {
			id := a.fleet.OnRoster()[t%30].ID
			a = a.foldBoard(id, partialEv("tok "))
		}
		_ = a.View()
	}
}

// A fresh tiled open (Selected == "") and a departed selection both highlight
// the first tile, and the action keys (boardCursor) act on that same tile - the
// regression where a raw a.board.Selected lit no tile at all while ↵/⌃C still
// hit tile 0.
func TestTheTiledBoardHighlightsTheFirstTileOnAFreshOpen(t *testing.T) {
	a := boardApp(t)
	a.board = Board{Up: true, Tiled: true} // Selected == "", the fresh-open state
	agents := a.boardAgents()
	if got := a.drawnBoardCursor(agents).ID; got != agents[0].ID {
		t.Errorf("drawnBoardCursor on a fresh tiled open = %q, want the first tile %q", got, agents[0].ID)
	}
	a.board.Selected = "departed-id"
	if got := a.drawnBoardCursor(agents).ID; got != agents[0].ID {
		t.Errorf("drawnBoardCursor with a departed selection = %q, want %q", got, agents[0].ID)
	}
	a.board.Selected = agents[1].ID
	if got := a.drawnBoardCursor(agents).ID; got != agents[1].ID {
		t.Errorf("drawnBoardCursor with a live selection = %q, want %q", got, agents[1].ID)
	}
}

// A workflow is not a subagent: the tile counts it on its own, never as one
// more subagent.
func TestATileCountsAWorkflowApartFromItsSubagents(t *testing.T) {
	a := boardApp(t)
	a.board.Tiled = true
	alex, ok := a.fleet.ByName("alex")
	if !ok {
		t.Fatal("precondition: boardApp seats alex")
	}
	a = a.applyFrame(taskFrame(alex.ID, workflowStarted("wf1", "toolu_wf1", "Count the lines", "count-lines")))
	out := stripANSI(a.View())
	if !strings.Contains(out, "⤷ 1 subagent · 1 workflow") || strings.Contains(out, "⤷ 2 subagents") {
		t.Errorf("alex's tile does not count its workflow apart from its subagent:\n%s", out)
	}
}
