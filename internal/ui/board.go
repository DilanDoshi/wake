package ui

// The board: the fleet as one row per agent, its running subagents indented
// under it - the right sidebar's own list, on a surface with room for it.
//
// Spec §8 names it in one line - "one row per agent with current task and
// progress" - and the owner's 2026-08-12 ruling (phase-4 scope §2c) is what
// bounds it: an OVERVIEW, not panes. No transcripts, ever; a tiled grid of
// thirty conversations is unreadable by arithmetic, and chasing it is the
// multiplexer the non-negotiables refuse. What a row carries instead is what
// the operator triages by - state, activity, the agent's own last words - and
// the verbs are the triage verbs: jump to one, park one, leave.
//
// # The subagent rows, and full sidebar parity
//
// The rows view lists an agent's running dispatches under it, the same
// Fleet.RunningTasks the roster draws through subagentRow. The cursor walks onto
// one (Board.SelectedTask, the roster's own field for its own reason: Selected
// goes on naming the agent, so ⌃C parks the parent and a subagent is not a
// session), and opening it swaps the parent's DM onto that dispatch's transcript
// through viewingPicked - the sidebar's "toggle into them", reached by one path
// (viewBoardDispatch) whether by key or click. The window and the click math are
// height-aware because a block is now an agent row plus its subagent rows. Tiles
// keep the count they already stated; SelectedTask is a rows-only cursor.
//
// # A command rather than a key
//
// The spec wrote ⌃B, and ⌃B has since been spent on stacking a pane below
// (keys.go: the ⌃⇧-arrow story). /manager's argument covers the rest: the
// legend is a bijection with App.key's switch, so a chord costs the entry an
// 80-column pane loses first, and the board is opened occasionally rather than
// per minute. The board advertises its own keys on itself, the card's rule.
//
// # A modal, and the picker's lifecycle rather than the card's
//
// Wake opens it, Wake closes it, the daemon never hears of it. It is drawn
// instead of the panes rather than over them - a frame is rows, not layers,
// and a board sharing the frame with four panes is the grid it exists to not
// be. Every key it does not claim closes it and then does its own job, the
// selection rule's shape: nothing decorative may swallow a keystroke, and the
// key that matters most - ⎋ at a runaway agent - is one pane-focus away.
//
// # A second render path narrows the ruling, rather than breaking it
//
// The owner's 2026-08-27 ruling on deferred.md's tiled-board idea: what §2c
// actually refuses is panes you operate inside - transcripts you scroll and
// stdin you type - not the visual shape of a cell. So "an overview, not
// panes" narrows to an overview, not panes you *operate*, and Board grows a
// second render path rather than a second modal: a Tiled bool on this same
// model, boardView branching to a tile renderer (tileView, boardtile.go),
// toggled by ⇥ while the board is up. Four guardrails hold the narrower line
// - cross any of them and this is the multiplexer the non-negotiables
// already refuse:
//
//  1. View-only. No keystroke reaches an agent's stdin from a tile; keys
//     drive the board itself (move, jump in, park, close).
//  2. Bounded transcript window, no scrollback. Revised 2026-09-01 from the
//     original "bounded live tail, a tail -f snippet, never a conversation": a
//     tile now shows the tail of the real conversation at DM fidelity - prose,
//     tool calls, results - bounded to its own cell body and with nothing you
//     can scroll back through. Still no history you can page and no input; the
//     window follows the newest line live. The renders live in App.boardDMs
//     (boardtranscript.go), reusing the DM's render-once-cache machinery so no
//     glamour runs per frame, gated on Tiled so a closed or row-mode board holds
//     none of it.
//  3. Fixed grid, no per-tile resize, no pane tree. Equal cells sized to fill
//     the frame, no divider to drag, no split, no nesting. Three across at most
//     and never shorter than minTileHeight: a fleet past the frame scrolls the
//     grid (boardscroll.go) rather than shrinking the tiles, while a tile's own
//     transcript stays unscrollable (guardrail 2).
//  4. Act from it, never in it. ↵ and click leave the wall for the agent's
//     real DM rather than working inside the tile.
//
// Full argument: docs/superpowers/specs/2026-08-27-tiled-board-design.md and
// its revision docs/superpowers/specs/2026-09-01-board-tile-transcripts-design.md
// §§1-2.

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// boardTitle heads the overview; the count beside it is the whole fleet,
	// so a window showing fewer rows is not silently the fleet.
	boardTitle = "BOARD"

	// boardKeyLineRows and boardKeyLineTiles are the board's own legend, one
	// per geometry - the card's rule, that an affordance existing only while a
	// surface is up belongs on the surface, plus "the legend names only keys
	// that work" one surface over: rows have no working ←→ (boardKey's ←/→
	// cases fall through to close the board there), so the row line must not
	// claim it, where tiles' is real (tileNavSection). Neither brackets anything, so
	// the card-key bijection guard reads no rune from either - which makes the
	// rest a judgment call, held to the same rule: never name a key that is
	// not bound. Leaving, opening and parking lead; ⌃Y is folded into ↵'s
	// entry rather than repeated, since openBoardRow now binds them to the
	// same placement (open beside the room's own focus, a new column).
	boardKeyLineRows  = "esc close  ↵/⌃Y column  ⌃D open here  ⌃B below  ⌃C park  ↑↓ move  ⇥ rows/tiles  PgUp/PgDn scroll"
	boardKeyLineTiles = "esc close  ↵/⌃Y column  ⌃D open here  ⌃B below  ⌃C park  ↑↓←→ move  ⇥ rows/tiles  PgUp/PgDn scroll"

	// boardChromeRows is what sits above the first row - the title - and the
	// mouse's row arithmetic reads it too: the draw and the mouse measure one
	// number, so a selection cannot land on the wrong row.
	boardChromeRows = 1

	// teamHeaderRows is the lines a team header band draws before its section:
	// a blank separator above the `──── team ────` divider, so each team reads
	// as its own chunk. Both board views (rows and tiles) count a header by this
	// one number - teamHeaderBand's height - so the draw, the scroll and the
	// click stay in agreement.
	teamHeaderRows = 2

	// lastLineCap bounds what a fleet of thirty holds of each agent's prose:
	// a row's worth to draw, not a paragraph to store.
	lastLineCap = 120
)

// boardTakesNoArgument is managerTakesNoArgument's rule one command over: a
// verb firing under a word it did not read does something nobody typed.
var boardTakesNoArgument = boardVerb + " opens the fleet overview. It takes no argument"

// Board is the overview's whole state: whether it is up, and which row the
// cursor holds. The cursor is an agent id rather than an index for the
// roster's own reason - the list re-ranks between frames, and an index would
// hand the cursor to whichever agent moved into the slot.
type Board struct {
	Up       bool
	Selected string
	// Box is the team box the cursor's row or tile stands in, as Roster.Box says:
	// an agent on several teams is drawn once under each.
	Box string
	// SelectedTask is the running dispatch the cursor is on under Selected, and
	// "" for the agent's own row - the roster's own SelectedTask, for its own
	// reason. Selected goes on naming the agent while the cursor is on one of its
	// subagents, so ⌃C parks the parent and ↵ opens it; a subagent is not a
	// session. Rows only: tiles state a count, so stepBoard's tile branch and the
	// ⇥ toggle both clear it.
	SelectedTask string
	// Tiled draws the fleet as a grid of live tiles rather than one row per
	// agent. The row view is the default; ⇥ toggles (Task 3).
	Tiled bool
	// Scroll is the first line of the list the window draws, in either view; the
	// draw keeps it inside the list and the selection inside the window
	// (boardscroll.go). Reset by ⇥, since the two views are different lists.
	Scroll int
}

// openBoard is /board: it opens the overview over the whole frame.
func (a App) openBoard(arg string) (App, tea.Cmd) {
	a = a.clearDraft()
	if arg != "" {
		notice.Report("%s", boardTakesNoArgument)
		return a, nil
	}
	a.board = Board{Up: true}
	return a, nil
}

func (a App) closeBoard() App {
	a.board = Board{}
	a.boardDMs = nil
	a.boardHistoryAsked = nil
	return a
}

// boardKey reads one key against the board, reporting whether it took it.
//
// Read above everything else App.key owns: nothing under the board is drawn,
// so a card's keys or the roster's arrows acting from under it would be keys
// answering a surface nobody can see. A key it does not claim closes the
// board and is handed back to do its own job - which is why the not-handled
// return still carries the model.
func (a App) boardKey(m tea.KeyMsg) (App, tea.Cmd, bool) {
	if !a.board.Up {
		return a, nil, false
	}
	// The Alt variants are other keys wearing these types - ⌥↵ is the
	// composer's newline, and ⌥↑↓ behave as the bare arrows do (the prompt
	// history) - so they are unclaimed: the board closes and they do their own
	// job in App.key.
	if m.Alt {
		return a.closeBoard(), nil, false
	}
	switch m.Type {
	case tea.KeyTab:
		a.board.Tiled = !a.board.Tiled
		a.board.Scroll = 0
		if a.board.Tiled {
			// Tiles have no subagent cursor - they state a count - so a dispatch
			// selected in rows must not linger and make the next open toggle into
			// one nothing on the tile shows as selected.
			a.board.SelectedTask = ""
		} else {
			// Rows draw no transcripts; drop what the wall accumulated.
			a.boardDMs = nil
			a.boardHistoryAsked = nil
		}
		return a, nil, true
	case tea.KeyUp:
		return a.stepBoard(tileUp), nil, true
	case tea.KeyDown:
		return a.stepBoard(tileDown), nil, true
	case tea.KeyLeft:
		if !a.board.Tiled {
			break // rows have no horizontal axis; close and let ← do its job
		}
		return a.stepBoard(tileLeft), nil, true
	case tea.KeyRight:
		if !a.board.Tiled {
			break
		}
		return a.stepBoard(tileRight), nil, true
	case tea.KeyPgUp, tea.KeyPgDown, tea.KeyHome, tea.KeyEnd:
		return a.boardScrollKey(m.Type), nil, true
	case tea.KeyEsc:
		// Close and nothing else. The modal was opened by the operator, so ⎋
		// here is "put it away" - pickerKey's meaning - and must not reach an
		// agent as an interrupt nobody aimed.
		return a.closeBoard(), nil, true
	case tea.KeyEnter:
		// Beside the room, keeping it - the room's own ⌃Y placement, per the
		// spec's table. Unclaimed it would fall through to the roster's pick -
		// a different agent from the row the cursor is on, which is the
		// surprise every one of these cases closes.
		return a.openBoardRow(App.openRight)
	case tea.KeyCtrlD:
		// The room's own "open into the focused pane" - ↵'s old placement,
		// now its own key rather than a duplicate of it.
		return a.openBoardRow(App.openHere)
	case tea.KeyCtrlY:
		return a.openBoardRow(App.openRight)
	case tea.KeyCtrlB:
		return a.openBoardRow(App.openBelow)
	case tea.KeyCtrlC:
		// Park the cursored row and stay up: "park a few" is the ruling's own
		// verb, and closing per park would make it one park per open.
		return a.parkBoardRow()
	}
	return a.closeBoard(), nil, false
}

// stepBoard walks the cursor one step. In rows it walks the agent-and-subagent
// stops; in tiles it is the 2-D walk, cols derived from the frame width the
// tiles are laid out at.
func (a App) stepBoard(dir tileDir) App {
	agents := a.boardAgents()
	if len(agents) == 0 {
		return a
	}
	if a.board.Tiled {
		a.board.Selected, a.board.Box = tileNavSection(a.boardTileLayout(agents).rows, a.board.Selected, a.board.Box, dir)
		a.board.SelectedTask = "" // tiles have no subagent cursor
		return a.revealBoardSelection(agents)
	}
	// Rows walk the sidebar's own walkable - each agent, then the dispatches
	// running under it - so ↑↓ step onto a subagent the way they do there.
	// Clamped rather than wrapped, the board's own rule (TestTheBoardCursorDoesNotWrap).
	l := a.boardRowLayout(agents)
	at := l.cur
	switch dir {
	case tileUp:
		at = clamp(at-1, 0, len(l.stops)-1)
	case tileDown:
		at = clamp(at+1, 0, len(l.stops)-1)
	}
	return l.selectBand(a, at).revealBoardSelection(agents)
}

// boardMouse is the wheel scrolling the window and a click opening the tile or
// row it lands on - the roster's own meaning for the click, in whichever
// geometry is drawn. Everything else the mouse does belongs to surfaces the board
// is not drawing.
func (a App) boardMouse(m tea.MouseMsg) (App, tea.Cmd) {
	switch {
	case m.Button == tea.MouseButtonWheelUp:
		return a.scrollBoard(-wheelLines), nil
	case m.Button == tea.MouseButtonWheelDown:
		return a.scrollBoard(wheelLines), nil
	case m.Action == tea.MouseActionPress && m.Button == tea.MouseButtonLeft:
		agents := a.boardAgents()
		i, dispatch, ok := a.boardHit(m.X, m.Y, agents)
		if !ok {
			return a, nil
		}
		// The sidebar's cursor goes with the row clicked: an agent drawn under two
		// teams is two rows, and show keeps the box of the agent it opens.
		a.roster = Roster{Selected: agents[i].ID, Box: agents[i].Box()}
		a = a.closeBoard().openRight(agents[i].ID, agents[i].Name)
		if dispatch != "" {
			a = a.viewBoardDispatch(agents[i].ID, dispatch)
		}
		return a, nil
	}
	return a, nil
}

// viewBoardDispatch swaps the just-opened conversation onto a subagent's
// transcript - the sidebar's "toggle into them" through viewingPicked, reached
// by setting the cursor it reads. Both the placement keys and a click use it, so
// the board opens a dispatch exactly one way - screensel.go's own pattern.
func (a App) viewBoardDispatch(id, dispatch string) App {
	a.roster = Roster{Selected: id, Box: a.boxOf(id, a.roster.Box), SelectedTask: dispatch}
	return a.viewingPicked(id)
}

// boardHit is the agent a click lands on, the running dispatch under it if the
// click was on one of its subagent rows, and whether the click hit a row at
// all. It reads the same window and block heights the draw used, so a click and
// a row cannot disagree - the row view's boardChromeRows rule, made subagent-aware.
func (a App) boardHit(x, y int, agents []Agent) (int, string, bool) {
	if a.board.Tiled {
		// The windowed shelves the draw used, so a click and a tile agree across a
		// section break; the title row and a header band open nothing (tileHit).
		i := a.boardTileLayout(agents).tileHit(x, y, agents)
		return i, "", i >= 0
	}
	// Row view: bounded to the drawn window before the walk - Roster.At's rule.
	// Without the upper bound a click on the key line, the strip or the notice
	// row under it resolved to a row past the window and opened an agent that was
	// never on screen.
	l := a.boardRowLayout(agents)
	line := y - boardChromeRows
	if line < 0 || line >= l.view {
		return -1, "", false
	}
	i, dispatch := l.hit(l.off + line)
	return i, dispatch, i >= 0
}

// boardCursor is the cursored row's index in this draw's order: the selected
// agent's, or the top for a selection that is empty or gone - an agent that
// ended between frames must not strand the cursor off the list.
func (a App) boardCursor(agents []Agent) int {
	first := -1
	for i, ag := range agents {
		switch {
		case ag.ID != a.board.Selected:
		case ag.Box() == a.board.Box:
			return i
		case first < 0:
			first = i
		}
	}
	return max(first, 0)
}

// drawnBoardCursor is the tile the wall highlights and the action keys act on:
// the selection when it still names a live agent, else the first agent -
// boardCursor's "empty or gone -> top" recovery, so a fresh tiled open and row
// mode agree on a default highlight where a raw a.board.Selected == "" lit
// nothing. The zero Agent only when the fleet is empty.
func (a App) drawnBoardCursor(agents []Agent) Agent {
	if len(agents) == 0 {
		return Agent{}
	}
	return agents[a.boardCursor(agents)]
}

// openBoardRow is the jump the dashboard exists for, with the room's own
// placement keys: ↵ and ⌃Y a new column beside the room's own focus, ⌃D into
// the focused pane, ⌃B below it. The board closes on the way - the
// destination is a conversation, and a modal left up over it would take the
// keys the conversation needs. All four act on the *cursored* row: unclaimed,
// these keys fell through to the roster's pick, a different agent entirely.
func (a App) openBoardRow(open func(App, string, string) App) (App, tea.Cmd, bool) {
	agents := a.boardAgents()
	if len(agents) == 0 {
		return a.closeBoard(), nil, true
	}
	ag := agents[a.boardCursor(agents)]
	// Carry the selected dispatch only when its agent is still the cursor's own.
	// boardCursor falls back to the top row when Selected has left the roster
	// (its agent ended while the board stayed open), and pairing a stale
	// SelectedTask with that fallback agent would swap an unrelated agent's DM
	// onto a dispatch it never had. The mouse path resolves both together and
	// stepBoard re-pairs through walkable, so this is the one place they can
	// disagree.
	dispatch := ""
	if ag.ID == a.board.Selected {
		dispatch = a.board.SelectedTask
	}
	a.roster = Roster{Selected: ag.ID, Box: ag.Box()}
	a = open(a.closeBoard(), ag.ID, ag.Name)
	if dispatch != "" {
		// The cursor was on one of this agent's subagents: open the parent, then
		// swap it onto the dispatch's transcript.
		a = a.viewBoardDispatch(ag.ID, dispatch)
	}
	return a, nil, true
}

// openHere is ⌃D's placement - ↵'s old one - named so the open keys share one
// shape.
func (a App) openHere(sessionID, name string) App { return a.openDMWith(sessionID, name) }

// parkBoardRow is ⌃C on the cursored row, through parkTarget so a blocked
// agent is refused with park.go's own sentence rather than a second one.
func (a App) parkBoardRow() (App, tea.Cmd, bool) {
	agents := a.boardAgents()
	if len(agents) == 0 {
		return a, nil, true
	}
	ag := agents[a.boardCursor(agents)]
	// Already parked: nothing to park and nothing lost, park()'s own silent
	// case. Reaching parkTarget instead wrote a FramePark at a process that is
	// gone and registered a wait the next report falsely settled as
	// "parked". Ended rows cannot appear here - OnRoster excludes them.
	if a.parkedAgent(ag.ID) {
		return a, nil, true
	}
	next, cmd, _ := a.parkTarget(ag.ID, ag.Name)
	return next, cmd, true
}

// boardRowsVisible is how many rows fit under the title and above the key
// line, measured off the same paneHeight the panes are given.
func (a App) boardRowsVisible() int {
	return max(a.paneHeight()-boardChromeRows-1, 1)
}

// boardAgents is the fleet in section-draw order: the board's own OnRoster
// sectioned, so its rows, headers, scroll and hit all agree on where a team
// header falls - Fleet.sectioned, the roster's own rule one surface over.
func (a App) boardAgents() []Agent {
	return a.fleet.sectioned(a.fleet.OnRoster())
}

// teamHeaderAt is the team header drawn before agents[i], or "" - a team's first
// agent gets one, derived from the ordered (sectioned) slice the board walks, the
// roster's sectionRows rule inlined for the board's index-based walk.
func teamHeaderAt(agents []Agent, i int) string {
	if agents[i].Box() != "" && (i == 0 || agents[i-1].Box() != agents[i].Box()) {
		return agents[i].Box()
	}
	return ""
}

// teamHeaderBand is the lines a team header draws before its section: a blank
// separator above the `──── team ────` divider, so each team reads as its own
// chunk. teamHeaderRows tall, the one height both board views count a header by.
func teamHeaderBand(team string, width int) []string {
	return []string{"", teamHeaderLine(team, width, HintStyle, HintStyle)}
}

// sectionHeader is the header band the window draws before a section, or blank
// lines in its place when the window ends before any of the section's members:
// a divider over nothing reads as an empty team.
func sectionHeader(team string, width int, orphan bool) []string {
	if orphan {
		return make([]string, teamHeaderRows)
	}
	return teamHeaderBand(team, width)
}

// boardView is the whole frame's worth of overview: title, one block per agent
// in attention order (its row and its running subagents) as far as the window
// shows, the key line.
func (a App) boardView(agents []Agent, width int) string {
	if a.board.Tiled {
		return a.tileView(agents, width)
	}
	l := a.boardRowLayout(agents)
	nameW, stateW := boardColumns(agents)
	cursor := a.boardCursor(agents)
	cursorID := a.drawnBoardCursor(agents).ID
	var lines []string
	from, to := l.shown()
	for i := from; i < to; i++ {
		ag, b := agents[i], l.blocks[i]
		if b.hdr > 0 {
			lines = append(lines, sectionHeader(ag.Box(), width, b.top+b.hdr >= l.off+l.view)...)
		}
		mark := markNone
		if a.board.SelectedTask == "" {
			switch {
			case i == cursor:
				mark = markCursor
			case ag.ID == cursorID:
				mark = markCopy // the same agent in another team's box
			}
		}
		lines = append(lines, boardRow(ag, a.fleet.done(ag.ID), nameW, stateW, width, mark))
		for _, t := range b.subs {
			cursored := a.board.SelectedTask != "" && i == cursor && ag.ID == a.board.Selected && t.Dispatch == a.board.SelectedTask
			lines = append(lines, boardSubRow(t, width, cursored))
		}
	}
	// The blocks drawn whole, then cut to the window: one the scroll has half off
	// the top or the bottom shows the part that is on.
	if from < to {
		lines = lines[min(l.off-l.blocks[from].top, len(lines)):]
	}
	lines = lines[:min(len(lines), l.view)]
	// Padded to the height it was given, so the key line and everything under
	// the frame sit where every other view puts them.
	for len(lines) < l.view {
		lines = append(lines, "")
	}
	return boardTitleLine(agents, l.visibleAgents(), width) + "\n" + strings.Join(lines, "\n") + "\n" + mutedLine(boardKeyLineRows, width)
}

// boardColumns is the two padded column widths, measured off the drawn fleet
// rather than stated: a number nothing asserts is wrong by default.
func boardColumns(agents []Agent) (name, state int) {
	for _, ag := range agents {
		name = max(name, ansi.StringWidth(ag.Name))
		state = max(state, ansi.StringWidth(labelOf(stateWordOf(ag))))
	}
	return name, state
}

// boardRow is one agent: cursor, liveness, name, state, and what it is doing
// in its own words - the tool it wants or runs, then its last line of prose.
// done marks the glyph only; the word stays the state, since done is not one.
// rowMark is how a board row stands to the selection: the cursor's own row, a copy
// of the selected agent in another team's box (an agent on several teams is a row
// in each), or neither.
type rowMark int

const (
	markNone rowMark = iota
	markCopy
	markCursor
)

func boardRow(ag Agent, done bool, nameW, stateW, width int, mark rowMark) string {
	lead := cardUnchosen
	if mark == markCursor {
		lead = cardCursor
	}
	head := fmt.Sprintf("%s%s %-*s  %-*s  ", lead, rowGlyph(ag, done), nameW, ag.Name, stateW, labelOf(stateWordOf(ag)))
	// The roster's own precedence (identityRowStyle): blocked warns, the cursor
	// bolds an identity hue or accents an uncoloured row, else the /color hue.
	// The row is one rendered line, so the whole of it takes the style.
	style := identityRowStyle(ag, mark == markCursor)
	if mark == markCopy {
		style = copyStyle(ag)
	}
	// oneLine over the assembled row, because half of it is agent-authored -
	// Doing is a task item's label, Tool an argument, LastLine prose - and
	// a control byte in any of them redraws or forges the row. mcp.oneLine's
	// lesson, on the surface where a forged row impersonates a fleet state.
	return style.MaxWidth(width).Render(ansi.Truncate(oneLine(head+boardDetail(ag)), width, ellipsis))
}

// boardDetail is the row's account of the work: what the agent is on now,
// then its last words. Both are the agent's own - Wake asserts nothing about
// progress it cannot see, the turn-end rule.
func boardDetail(ag Agent) string {
	parts := make([]string, 0, 3)
	if g := ag.Goal(); g.Active {
		parts = append(parts, goalGlyph+" "+g.Condition)
	}
	if d := loopLine(ag.Loop()); d != "" {
		parts = append(parts, d)
	}
	if ag.IsCloud() {
		parts = append(parts, cloudGlyph+" cloud")
	}
	switch {
	case ag.State == rpc.StateBlocked && showsTool(ag):
		parts = append(parts, fmt.Sprintf(cardWantsFmt, ag.Tool))
	case ag.Doing != "":
		parts = append(parts, ag.Doing)
	case ag.State == rpc.StateWorking && showsTool(ag):
		parts = append(parts, ag.Tool)
	}
	if ag.LastLine != "" {
		parts = append(parts, ag.LastLine)
	}
	return strings.Join(parts, cardDot)
}

// boardSubRow is one running dispatch under an agent - the right sidebar's own
// subagentRow, with the board's cursor lead in front so the ⎿ aligns under the
// agent's name and a selected dispatch reads as the cursor. Flattened through
// oneLine for boardRow's own reason: the type it names is a string a model
// wrote, and a control byte in it forges or redraws a row.
func boardSubRow(t Task, width int, cursored bool) string {
	lead := cardUnchosen
	style := HintStyle
	if cursored {
		lead = cardCursor
		style = AccentStyle
	}
	body := subagentRow(t, max(width-ansi.StringWidth(lead), 1))
	return style.MaxWidth(width).Render(oneLine(lead + body))
}

// lastProseLine is the last non-blank line of a block of prose, bounded to
// lastLineCap runes: a row's worth to draw, not a paragraph to store.
func lastProseLine(text string) string {
	lines := strings.Split(text, "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		// oneLine at the store as well as at the draw: the field outlives this
		// draw path, and a stored CR or ESC is a forgery waiting on whichever
		// surface reads it next.
		s := strings.TrimSpace(oneLine(lines[i]))
		if s == "" {
			continue
		}
		if r := []rune(s); len(r) > lastLineCap {
			return string(r[:lastLineCap])
		}
		return s
	}
	return ""
}
