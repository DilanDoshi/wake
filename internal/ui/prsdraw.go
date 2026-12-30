package ui

// How /prs draws: a row per PR in one line when the pane is wide enough for the columns, and in a short record
// when it is not. Everything a person or GitHub wrote (a title, gh's own words, an agent's name) goes through collapseWhitespaceOneLine, the fence BUG-50 set.

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	prsTitle = "Pull requests"

	// prsTitleMin is the least a title column is given in the wide layout; a pane that cannot give it draws records.
	prsTitleMin  = 24
	prsNameMax   = 14 // an agent's name is cut past this in the list
	prsAgentHead = "agent"

	prsCursor = "❯ "
)

// prsMarkerW is the marker column in cells: ❯ is three bytes and one cell, so len() is not the width.
var prsMarkerW = ansi.StringWidth(prsCursor)

// The cells' words. Their widths are the columns' (below), so a longer word is a wider column, not a cut one.
const (
	prsNoChecks      = "– no checks"
	prsReviewOK      = "✔ approved"
	prsReviewChanges = "✘ changes requested"
	prsReviewNeeded  = "◌ review required"
	prsReviewNone    = "–"
	prsMergeable     = "mergeable"
	prsBlocked       = "blocked"
	prsConflicts     = "conflicts"
	prsDraft         = "draft"
	prsMerged        = "merged"
	prsClosed        = "closed"
	prsMergeUnknown  = "–"
)

var (
	prsCICol     = prsWidest(prsNoChecks, "✔ 000/000")
	prsReviewCol = prsWidest(prsReviewOK, prsReviewChanges, prsReviewNeeded, prsReviewNone)
	prsMergeCol  = prsWidest(prsMergeable, prsBlocked, prsConflicts, prsDraft, prsMerged, prsClosed, prsMergeUnknown)
)

func prsWidest(words ...string) int {
	n := 0
	for _, w := range words {
		n = max(n, ansi.StringWidth(w))
	}
	return n
}

// What the menu says when gh cannot be asked at all.
const (
	prsMissingWords = "gh is not on the PATH this fleet's daemon started with, so Wake cannot ask GitHub about these pull requests."
	prsMissingHint  = "Install it from https://cli.github.com and sign in with gh auth login; a fleet started before that needs ⌃Q and a new wake to find it. r asks again."
	prsAuthWords    = "gh is not signed in, so GitHub will not answer."
	prsAuthHint     = "Run gh auth login in a terminal, then press r."
	prsStaleWords   = "Showing what GitHub last said."
	prsNoneWords    = "no agent has printed a pull request address yet"
)

// prsView is the box if it belongs to pane id, sized to the rows left under what is stacked over it.
func (a App) prsView(id string, width, height int, over string) string {
	v := a.prsUI
	if _, carded := a.cardOf(id); !v.Up || v.Pane != id || carded {
		return ""
	}
	room := a.menuRoom(id, width, height)
	if over != "" {
		room -= lipgloss.Height(over)
	}
	w := max(width, minBlockWidth)
	if room < 3 {
		return HintStyle.Render(ansi.Truncate(prsTitle, w, ellipsis))
	}
	lines, spans := a.prsLines(max(w-cardFrameWidth, 1))
	top := prsTop(lines, spans, prCursorIndex(a.prRows(), v.Cursor), v.Top, room-2)
	body := lipgloss.NewStyle().PaddingLeft(1).Render(strings.Join(windowRows(lines, top, room-2), "\n"))
	return titledBox(body, w, BoxStyle.Padding(0), a.prsHeading(), prsKeys, AccentStyle, HintStyle)
}

func (a App) prsHeading() string {
	if ag, ok := a.fleet.Agent(a.prsUI.Agent); ok && a.prsUI.Agent != "" {
		return prsTitle + " · " + collapseWhitespaceOneLine(ag.Name)
	}
	return prsTitle
}

// prsLaid is the view's lines and where each row's are, in its pane, and how many it draws.
func (a App) prsLaid() (lines []string, spans [][2]int, room int) {
	id := a.prsUI.Pane
	width, height, ok := a.paneSize(id)
	if !ok {
		return nil, nil, 1
	}
	lines, spans = a.prsLines(max(max(width, minBlockWidth)-cardFrameWidth, 1))
	return lines, spans, max(a.menuRoom(id, width, height)-2, 1)
}

// prsScrolled moves the first line drawn the least that shows the cursor's row whole.
func (a App) prsScrolled() App {
	lines, spans, room := a.prsLaid()
	a.prsUI.Top = prsTop(lines, spans, prCursorIndex(a.prRows(), a.prsUI.Cursor), a.prsUI.Top, room)
	return a
}

// prsTop is the first line to draw: the one held, moved the least that shows row at in full, and never past what
// leaves the window empty. The first row shows the head of the list with it.
func prsTop(lines []string, spans [][2]int, at, held, room int) int {
	top := held
	if at >= 0 && at < len(spans) {
		start, end := spans[at][0], spans[at][1]
		if at == 0 {
			start = 0
		}
		top = max(top, end-room) // the whole row in view, or
		top = min(top, start)    // its head when it is taller than the window
	}
	return min(max(top, 0), max(len(lines)-room, 0))
}

// prsLines is every line of the view at width w, and the span of lines each row takes.
func (a App) prsLines(w int) (lines []string, spans [][2]int) {
	rows := a.prRows()
	if len(rows) == 0 {
		return []string{HintStyle.Render(ansi.Truncate(a.prsNoneWords(), w, ellipsis))}, nil
	}
	lines = a.prsBanner(w, rows)
	nameW, refW := ansi.StringWidth(prsAgentHead), 0 // never narrower than its own heading
	single := a.prsUI.Agent != ""
	for _, r := range rows {
		nameW = max(nameW, min(ansi.StringWidth(collapseWhitespaceOneLine(r.agent.Name)), prsNameMax))
		refW = max(refW, ansi.StringWidth(prsRef(r.pr)))
	}
	columns := prsColumns{w: w, nameW: nameW, refW: refW, single: single}
	wide := columns.titleW() >= prsTitleMin
	if wide {
		lines = append(lines, columns.header())
	}
	cursor := rows[prCursorIndex(rows, a.prsUI.Cursor)].key()
	for _, r := range rows {
		start := len(lines)
		if wide {
			lines = append(lines, columns.line(r, r.key() == cursor))
		} else {
			lines = append(lines, columns.record(r, r.key() == cursor)...)
		}
		spans = append(spans, [2]int{start, len(lines)})
	}
	lines = append(lines, "", HintStyle.Render(prsFooter(rows)))
	for i := range lines {
		lines[i] = ansi.Truncate(lines[i], w, ellipsis)
	}
	return lines, spans
}

func (a App) prsNoneWords() string {
	if ag, ok := a.fleet.Agent(a.prsUI.Agent); ok && a.prsUI.Agent != "" {
		return collapseWhitespaceOneLine(ag.Name) + " has printed no pull request address yet"
	}
	return prsNoneWords
}

// prsBanner says, wrapped to the width, why GitHub cannot be asked, when that is so.
func (a App) prsBanner(w int, rows []prRow) []string {
	var words, hint string
	switch a.prsUI.Problem {
	case rpc.PRProblemMissing:
		words, hint = prsMissingWords, prsMissingHint
	case rpc.PRProblemAuth:
		words, hint = prsAuthWords, prsAuthHint
	default:
		return nil
	}
	var out []string
	for _, l := range strings.Split(ansi.Wrap(words, w, ""), "\n") {
		out = append(out, warnStyle.Render(l))
	}
	for _, l := range strings.Split(ansi.Wrap(hint, w, ""), "\n") {
		out = append(out, HintStyle.Render(l))
	}
	if anyStale(rows) {
		out = append(out, HintStyle.Render(prsStaleWords))
	}
	return append(out, "")
}

// anyStale is whether a row drawn shows an answer the daemon replayed from its book, gh not being askable.
func anyStale(rows []prRow) bool {
	return slices.ContainsFunc(rows, func(r prRow) bool { return r.state == rowAnswered && r.ans.Stale })
}

// prsRef names a PR with its repository's short name, always: a list of several agents' PRs has no "own".
func prsRef(pr rpc.PR) string {
	return fmt.Sprintf("%s#%d", collapseWhitespaceOneLine(path.Base(pr.Repo)), pr.Num)
}

// prsFooter counts the listing by the classes it is sorted into, what is not zero. A row that is not answered is
// counted for what it is: still being asked, gh unable to read it, or no status.
func prsFooter(rows []prRow) string {
	var counts [classFinal + 1]int
	var asking, unread, unasked int
	for _, r := range rows {
		switch r.state {
		case rowAsking:
			asking++
		case rowFailed:
			unread++
		case rowUnavailable, rowNotAsked:
			unasked++
		default:
			counts[r.class()]++
		}
	}
	var parts []string
	for _, c := range []struct {
		n    int
		what string
	}{
		{counts[classNeedsYou], "need you"}, {counts[classReady], "ready"}, {counts[classPending], "waiting"},
		{counts[classDraft], "draft"}, {counts[classFinal], "merged or closed"},
		{asking, "still asking"}, {unread, "could not be read"}, {unasked, "with no status"},
	} {
		if c.n > 0 {
			parts = append(parts, fmt.Sprintf("%d %s", c.n, c.what))
		}
	}
	return strings.Join(parts, " · ")
}

// prsColumns is the widths the list is laid out in.
type prsColumns struct {
	w, nameW, refW int
	single         bool // aimed at one agent: no name column
}

func (c prsColumns) nameCol() int {
	if c.single {
		return 0
	}
	return c.nameW + 2
}

// titleW is what the title column gets after the marker, the name, the ref and the three status cells and their gaps.
func (c prsColumns) titleW() int {
	return c.w - (prsMarkerW + c.nameCol() + c.refW + 2 + 2 + prsCICol + 2 + prsReviewCol + 2 + prsMergeCol)
}

func prsCell(s string, w int) string {
	s = ansi.Truncate(s, w, ellipsis)
	return s + strings.Repeat(" ", max(w-ansi.StringWidth(s), 0))
}

func (c prsColumns) header() string {
	name := ""
	if !c.single {
		name = prsCell(prsAgentHead, c.nameW) + "  "
	}
	return HintStyle.Render(strings.Repeat(" ", prsMarkerW) + name + prsCell("PR", c.refW) + "  " + prsCell("title", c.titleW()) +
		"  " + prsCell("CI", prsCICol) + "  " + prsCell("review", prsReviewCol) + "  " + prsCell("merge", prsMergeCol))
}

func (c prsColumns) agentCell(r prRow, width int) string {
	st := TextStyle
	if idStyle, ok := identityStyleFor(r.agent); ok {
		st = idStyle
	}
	return st.Render(prsCell(collapseWhitespaceOneLine(r.agent.Name), width))
}

func prsMarker(cursor bool) (marker string, ref lipgloss.Style) {
	if cursor {
		return AccentStyle.Render(prsCursor), AccentStyle.Bold(true)
	}
	return strings.Repeat(" ", prsMarkerW), TextStyle
}

// line is one row in the wide layout.
func (c prsColumns) line(r prRow, cursor bool) string {
	marker, refStyle := prsMarker(cursor)
	name := ""
	if !c.single {
		name = c.agentCell(r, c.nameW) + "  "
	}
	title, titleStyle := c.title(r)
	ci, ciStyle := ciCell(r)
	review, reviewStyle := reviewCell(r)
	merge, mergeStyle := mergeCell(r)
	return marker + name + refStyle.Render(prsCell(prsRef(r.pr), c.refW)) + "  " + titleStyle.Render(prsCell(title, c.titleW())) +
		"  " + ciStyle.Render(prsCell(ci, prsCICol)) + "  " + reviewStyle.Render(prsCell(review, prsReviewCol)) + "  " + mergeStyle.Render(prsCell(merge, prsMergeCol))
}

// record is one row in the narrow layout: the PR, its agent and its merge word, then its CI and review when it has
// them, then its title.
func (c prsColumns) record(r prRow, cursor bool) []string {
	marker, refStyle := prsMarker(cursor)
	head := marker + refStyle.Render(prsRef(r.pr))
	if !c.single {
		head += "  " + c.agentCell(r, ansi.StringWidth(collapseWhitespaceOneLine(r.agent.Name)))
	}
	merge, mergeStyle := mergeCell(r)
	if merge != "" {
		head = spread(head, mergeStyle.Render(merge), c.w)
	}
	indent := strings.Repeat(" ", prsMarkerW)
	out := []string{head}
	var facts []string
	if ci, st := ciCell(r); ci != "" {
		facts = append(facts, st.Render(ci))
	}
	if review, st := reviewCell(r); review != "" && review != prsReviewNone {
		facts = append(facts, st.Render(review))
	}
	if len(facts) > 0 {
		out = append(out, indent+strings.Join(facts, HintStyle.Render(" · ")))
	}
	title, titleStyle := c.title(r)
	return append(out, indent+titleStyle.Render(ansi.Truncate(title, max(c.w-prsMarkerW, 1), ellipsis)))
}

// title is what a row says in its title column: GitHub's own words once answered, and where it stands before.
func (c prsColumns) title(r prRow) (string, lipgloss.Style) {
	switch r.state {
	case rowAnswered:
		if r.ans.Final() || r.ans.Stale { // a stale one is what GitHub said, not what it says
			return collapseWhitespaceOneLine(r.ans.Title), HintStyle
		}
		return collapseWhitespaceOneLine(r.ans.Title), TextStyle
	case rowFailed:
		return "could not read it: " + collapseWhitespaceOneLine(r.ans.Detail), HintStyle
	case rowUnavailable:
		return "status unavailable", HintStyle
	case rowNotAsked:
		return "not asked", HintStyle
	}
	return "◌ asking GitHub…", HintStyle
}

func prsAnswered(r prRow) (rpc.PRAnswer, bool) { return r.ans, r.state == rowAnswered }

func ciCell(r prRow) (string, lipgloss.Style) {
	a, ok := prsAnswered(r)
	switch {
	case !ok || a.Final():
		return "", HintStyle
	case a.Checks.Total == 0:
		return prsNoChecks, HintStyle
	case a.Checks.Failed > 0:
		return fmt.Sprintf("✘ %d/%d", a.Checks.Passed, a.Checks.Total), ErrorStyle
	case a.Checks.Pending > 0:
		return fmt.Sprintf("◌ %d/%d", a.Checks.Passed, a.Checks.Total), warnStyle
	}
	return fmt.Sprintf("✔ %d/%d", a.Checks.Passed, a.Checks.Total), ToolOkStyle
}

func reviewCell(r prRow) (string, lipgloss.Style) {
	a, ok := prsAnswered(r)
	if !ok || a.Final() {
		return "", HintStyle
	}
	switch a.Review {
	case rpc.PRReviewApproved:
		return prsReviewOK, ToolOkStyle
	case rpc.PRReviewChanges:
		return prsReviewChanges, ErrorStyle
	case rpc.PRReviewRequired:
		return prsReviewNeeded, warnStyle
	}
	return prsReviewNone, HintStyle
}

func mergeCell(r prRow) (string, lipgloss.Style) {
	a, ok := prsAnswered(r)
	switch {
	case !ok:
		return "", HintStyle
	case a.State == rpc.PRMerged:
		return prsMerged, lipgloss.NewStyle().Foreground(LastRead)
	case a.State == rpc.PRClosed:
		return prsClosed, HintStyle
	case a.Draft:
		return prsDraft, HintStyle
	case a.Merge == rpc.PRMergeConflicts:
		return prsConflicts, ErrorStyle
	case a.Merge == rpc.PRMergeClean:
		return prsMergeable, ToolOkStyle
	case a.Merge == rpc.PRMergeBlocked:
		return prsBlocked, warnStyle
	}
	return prsMergeUnknown, HintStyle
}
