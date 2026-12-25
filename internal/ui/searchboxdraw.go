package ui

// What the search box draws: its filter line, a rule, and eight hits - the agent in its
// hue, how long ago, and a window of the message with the words that matched marked.
// The box is one height from the moment it opens, whatever it holds.

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// searchRows is the hits drawn at once; searchChrome the box's other rows: its two
	// edges, the filter line and the rule under it.
	searchRows   = 8
	searchChrome = 4

	// searchNameCol and searchAgeCol are the columns a hit's agent and age are padded to.
	searchNameCol = 18
	searchAgeCol  = 8

	searchBoxHint      = "type words to find in any agent's conversation"
	searchHintRow      = "two letters or more; every word must be in the message"
	searchReading      = "reading the conversations…"
	searchRefusedWords = "this fleet's daemon cannot search: ⌃Q⌃Q, then reopen the fleet"
	searchBoxNoMatch   = "no message holds %q - ⌫ to widen"
	searchTitle        = "search conversations"
	searchYouMark      = "› "
	searchOtherMark    = "  "

	// searchLead is the cells of a long message shown before its first match.
	searchLead = 14
)

// searchView is the box if it belongs to this pane, told the rows the pane has left under
// what is stacked over it: the pane clips a menu from the bottom, and a box drawn taller
// would hide the row ↵ opens.
func (a App) searchView(id string, width, height int, over string) string {
	if !a.searchBox.Open() || a.searchBox.Pane != id || a.focus != id {
		return ""
	}
	room := a.menuRoom(id, width, height)
	if over != "" {
		room -= lipgloss.Height(over)
	}
	return a.searchBoxView(width, room)
}

func (a App) searchBoxView(width, room int) string {
	b := a.searchBox
	w := max(width, minBlockWidth)
	inner := max(w-cardFrameWidth, 1)
	size := min(room-searchChrome, searchRows)
	if size < 1 {
		return a.searchCompact(w, room)
	}
	cur := b.hitIndex()
	var listed []string
	if len(b.Hits) == 0 {
		listed = append(listed, detailRow(b.emptyWords(), inner))
	}
	from, to := windowAround(cur, len(b.Hits), size)
	for i := from; i < to; i++ {
		listed = append(listed, a.searchRow(b.Hits[i], i == cur, inner))
	}
	rows := append([]string{queryFilter(b.Query, b.Back, searchBoxHint, inner), HintStyle.Render(strings.Repeat("─", max(inner-1, 1)))}, filledTo(listed, size)...)
	foot := joinedWords(" · ", countWords(from, len(b.Hits)-to), searchKeys)
	body := lipgloss.NewStyle().PaddingLeft(1).Render(strings.Join(rows, "\n"))
	return titledBox(body, w, BoxStyle.Padding(0), b.head(), foot, AccentStyle, HintStyle)
}

// emptyWords is what the list says while it has no hit to draw.
func (b SearchBox) emptyWords() string {
	switch {
	case !searchable(b.Query):
		return searchHintRow
	case b.Refused:
		return searchRefusedWords
	case b.Done:
		return fmt.Sprintf(searchBoxNoMatch, b.Query)
	}
	return searchReading
}

// head is the box's title: what it is, how many hits it holds and how far the read has got.
func (b SearchBox) head() string {
	parts := []string{searchTitle}
	if len(b.Hits) > 0 {
		parts = append(parts, fmt.Sprintf("%d hits", len(b.Hits)))
	}
	switch {
	case b.Incomplete:
		parts = append(parts, "may be short")
	case b.Asked != "" && !b.Done && b.Of > 0:
		parts = append(parts, fmt.Sprintf("reading %d/%d", b.Read, b.Of))
	case b.Capped:
		parts = append(parts, "newest of each agent")
	}
	return strings.Join(parts, " · ")
}

// searchCompact is the box in a pane with too few rows for it: the query over the cursored
// hit, or the hit alone, so ↵ never opens a row the pane did not draw.
func (a App) searchCompact(width, room int) string {
	b := a.searchBox
	row := detailRow(b.emptyWords(), width)
	if len(b.Hits) > 0 {
		row = a.searchRow(b.Hits[b.hitIndex()], true, width)
	}
	if room <= 1 {
		return row
	}
	status := fmt.Sprintf("⌕ %s · %d hits", b.Query, len(b.Hits))
	return HintStyle.Render(ansi.Truncate(status, width, ellipsis)) + "\n" + row
}

// searchRow is one hit: the cursor, the agent in its hue, how long ago, and the message.
func (a App) searchRow(h rpc.SearchHit, cursored bool, width int) string {
	lead := cardUnchosen
	if cursored {
		lead = cardCursor
	}
	name, style := searchGoneName, HintStyle
	if ag, ok := a.fleet.Agent(h.SessionID); ok {
		name, style = ag.Name, identityRowStyle(ag, cursored)
	}
	name = ansi.Truncate(oneLine(name), searchNameCol, ellipsis)
	name = style.Render(name + strings.Repeat(" ", max(searchNameCol-ansi.StringWidth(name), 0)))
	age := ago(h.At)
	age = HintStyle.Render(age + strings.Repeat(" ", max(searchAgeCol-ansi.StringWidth(age), 0)))
	mark := searchOtherMark
	if h.Kind == core.KindUserText {
		mark = searchYouMark
	}
	room := max(width-ansi.StringWidth(lead)-searchNameCol-searchAgeCol-ansi.StringWidth(mark)-2, 0)
	return ansi.Truncate(lead+name+" "+age+HintStyle.Render(mark)+markedSnippet(h.Snippet, h.Spans, room), width, ellipsis)
}

// markedSnippet is a message cut to room cells around its first match, the matched runes
// in the accent. spans are rune ranges of snippet.
func markedSnippet(snippet string, spans [][2]int, room int) string {
	runes := []rune(snippet)
	from, to := fitWindow(runes, spans, room)
	var b strings.Builder
	if from > 0 {
		b.WriteString(HintStyle.Render(string(ellipsis)))
	}
	for i := from; i < to; {
		j, marked := i, inSpan(spans, i)
		for j < to && inSpan(spans, j) == marked {
			j++
		}
		piece := string(runes[i:j])
		if marked {
			piece = AccentStyle.Bold(true).Render(piece)
		}
		b.WriteString(piece)
		i = j
	}
	if to < len(runes) {
		b.WriteString(HintStyle.Render(string(ellipsis)))
	}
	return b.String()
}

func inSpan(spans [][2]int, i int) bool {
	for _, sp := range spans {
		if i >= sp[0] && i < sp[1] {
			return true
		}
	}
	return false
}

// fitWindow is the runes [from, to) of a message that fit room cells, an ellipsis at each cut
// end counted, with the first match in them and searchLead cells of what comes before it.
func fitWindow(runes []rune, spans [][2]int, room int) (from, to int) {
	if runeCells(runes) <= room {
		return 0, len(runes)
	}
	if len(spans) > 0 {
		for from = spans[0][0]; from > 0 && runeCells(runes[from-1:spans[0][0]]) <= searchLead; from-- {
		}
	}
	budget := room
	if from > 0 {
		budget--
	}
	to = from
	for to < len(runes) && runeCells(runes[from:to+1]) <= budget {
		to++
	}
	if to < len(runes) { // the last cell is the ellipsis's
		for to > from && runeCells(runes[from:to]) > budget-1 {
			to--
		}
	}
	return from, to
}

func runeCells(runes []rune) int { return ansi.StringWidth(string(runes)) }
