package ui

// The second column of a session's `/` menu, in Claude Code's look (the owner's
// 2026-12-26 picks, mock-up /tmp/wake-mockups/slash-desc.html): an entry is its
// name at the left and, from a third of the way across, what it does, wrapped onto a
// second row and cut with an ellipsis after two. A blank row stands between entries
// and the cursored one is drawn in the accent, with Wake's `›` mark.
//
// **At most six entries with words at once** (menuEntries), ↑↓ walking the rest
// through a window that moves the least that shows the cursor, counted in rows now
// that an entry is one to three. A name with no words is a row, as in a flat menu,
// so a session that gave none keeps a window of names the rows bound. **A pane that cannot hold three of them in full draws one row each**
// instead (compact): the words cut to one row, no blank row, as many entries as the
// pane has rows - never fewer than three entries in a pane that draws a menu at all.
// The form is a function of the pane's rows, fixed by fullRowsMin, so it does not
// flicker as the window scrolls.
//
// **Laid out on a change, never per frame.** The wrapped rows of every offer that has
// words are made when the offers, the draft or the pane's geometry change
// (completion.windowed), and a draw only reads them; View lays out again only for a
// width it was not laid for, which a pane drawn at its own width never meets.

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

const (
	// menuEntries is the most entries with words a described menu draws at once.
	menuEntries = 6

	// noteRowsMax is the rows of words one entry takes, in the full form.
	noteRowsMax = 2

	// fullRowsMin is the rows the full form needs: three entries of noteRowsMax rows
	// and the two blank rows between them. Under it the menu is compact; the
	// compact form always shows at least three entries once a pane has rows for them.
	fullRowsMin = 3*noteRowsMax + 2

	// fullRowsMax is the rows six full entries and the blank rows between them take.
	fullRowsMax = menuEntries*noteRowsMax + menuEntries - 1

	// minNoteCol is the narrowest the name column goes, and minNoteRoom the narrowest
	// the words' column may be before a pane draws names alone.
	minNoteCol  = 18
	minNoteRoom = 14
)

// descMenu is what makes a completion a two-column menu: the words by offer, whose
// session they are about, and the layout made from them.
type descMenu struct {
	on    bool
	texts map[string]string // the words of each offer that has any
	agent string            // the session they are about, "" for none

	// asked is that this opening's FrameCommandNotes is out (carried while the same
	// opening goes on); compact is the form the pane's rows chose.
	asked   bool
	compact bool

	// laid is what lines was made for, and lines each offer's wrapped words (absent
	// for an offer with none); fit is how many entries the window draws, and tall
	// the rows the tallest window the offers make takes.
	laid  laidFor
	lines map[string][]string
	fit   int
	tall  int
}

type laidFor struct {
	width   int
	compact bool
}

// noteCol is where the words begin: a third of the pane, never under minNoteCol.
func noteCol(width int) int { return max(width/3, minNoteCol) }

// sized lays the menu out for a pane of this width and avail rows (the pane's, less
// the key line), choosing the form, and sizes the window to what the form may draw.
func (c completion) sized(avail, width int) completion {
	c.desc.compact = avail < fullRowsMin
	c = c.laidOut(width)
	budget := fullRowsMax
	if c.desc.compact {
		budget = completionRows
	}
	rows := clamp(avail, 1, budget)
	c.desc.tall = c.tallest(rows)
	return c.windowedTo(rows)
}

// tallest is the rows the tallest window these offers make takes in rows rows. The
// menu is drawn that tall wherever its window stands (describedView pads the rest),
// so walking from entries with long words to ones with short ones never moves the
// transcript above it.
func (c completion) tallest(rows int) int {
	tall := 0
	for top := range c.offers {
		tall = max(tall, c.windowRows(top, c.fits(top, rows)))
	}
	return tall
}

// windowRows is the rows n entries from top take: theirs, and the blank rows between.
func (c completion) windowRows(top, n int) int {
	used := 0
	for i := top; i < top+n; i++ {
		used += c.height(i)
		if c.gapAbove(i, top) {
			used++
		}
	}
	return used
}

// laidOut wraps the words of every offer that has any for this width and form, once:
// the same width and form again is the same lines.
func (c completion) laidOut(width int) completion {
	key := laidFor{width: width, compact: c.desc.compact}
	if c.desc.laid == key && c.desc.lines != nil {
		return c
	}
	c.desc.laid = key
	c.desc.lines = make(map[string][]string, len(c.desc.texts))
	room := width - noteCol(width)
	if room < minNoteRoom {
		return c
	}
	for offer, text := range c.desc.texts {
		c.desc.lines[offer] = wrappedWords(text, room, c.desc.compact)
	}
	return c
}

// wrappedWords is text on at most noteRowsMax rows of room columns - one when
// compact - the last cut with an ellipsis where words were left out.
func wrappedWords(text string, room int, compact bool) []string {
	flat := collapseWhitespaceOneLine(text)
	if compact {
		return []string{ansi.Truncate(flat, room, ellipsis)}
	}
	rows := strings.Split(ansi.Wrap(flat, room, ""), "\n")
	if len(rows) <= noteRowsMax {
		return rows
	}
	return append(rows[:noteRowsMax-1], ansi.Truncate(strings.Join(rows[noteRowsMax-1:], " "), room, ellipsis))
}

// height is the rows entry i takes: its words' rows, or one for its name alone.
func (c completion) height(i int) int { return max(len(c.desc.lines[c.offers[i]]), 1) }

// gapAbove is whether a blank row stands above entry i in a window starting at top:
// between two entries, unless both are a name alone (nothing to set apart), and
// never in the compact form.
func (c completion) gapAbove(i, top int) bool {
	if c.desc.compact || i <= top {
		return false
	}
	return len(c.desc.lines[c.offers[i]]) > 0 || len(c.desc.lines[c.offers[i-1]]) > 0
}

// fits is how many entries rows rows hold from top: in the full form at most
// menuEntries of them with words (a name alone is a row, drawn like today's flat
// list, and bounded by the rows), in the compact form as many as there are rows,
// and always one.
func (c completion) fits(top, rows int) int {
	if c.desc.compact {
		return max(min(rows, len(c.offers)-top), 1)
	}
	used, n, worded := 0, 0, 0
	for i := top; i < len(c.offers); i++ {
		h := c.height(i)
		if c.gapAbove(i, top) {
			h++
		}
		hasWords := len(c.desc.lines[c.offers[i]]) > 0
		if n > 0 && (used+h > rows || hasWords && worded == menuEntries) {
			break
		}
		used += h
		n++
		if hasWords {
			worded++
		}
	}
	return n
}

// windowedDescribed is windowedTo for a two-column menu: the window starts where the
// least move shows the cursor, and goes back up while a shorter list would leave it
// short of what the rows hold.
func (c completion) windowedDescribed(rows int) completion {
	c.rows = rows
	c.top = min(c.top, max(len(c.offers)-1, 0))
	c.top = min(c.top, c.cursor)
	for c.top < c.cursor && c.cursor >= c.top+c.fits(c.top, rows) {
		c.top++
	}
	for c.top > 0 && c.top-1+c.fits(c.top-1, rows) >= len(c.offers) {
		c.top--
	}
	c.desc.fit = c.fits(c.top, rows)
	return c
}

// describedView draws the window's entries: a name, and its words in the column.
func (c completion) describedView(width int) string {
	if c.desc.laid.width != width {
		c = c.laidOut(width).windowedTo(c.rows)
	}
	col, lead := noteCol(width), lipgloss.Width(cardCursor)
	var rows []string
	for i := c.top; i < min(c.top+c.desc.fit, len(c.offers)); i++ {
		if c.gapAbove(i, c.top) {
			rows = append(rows, "")
		}
		rows = append(rows, c.entryRows(i, width, col, lead)...)
	}
	pad := make([]string, max(c.desc.tall-len(rows), 0))
	return strings.Join(append(append(pad, rows...), detailRow(c.keyLine(), width)), "\n")
}

// entryRows is entry i: its name at the lead, its words under the column. The
// cursored entry is all in the accent, as optionRow draws one row.
func (c completion) entryRows(i, width, col, lead int) []string {
	offer := c.offers[i]
	style, mark := HintStyle, cardUnchosen
	if i == c.cursor {
		style, mark = CompletionStyle, cardCursor
	}
	words := c.desc.lines[offer]
	if len(words) == 0 {
		return []string{style.MaxWidth(width).Render(mark + ansi.Truncate(offer, width-lead, ellipsis))}
	}
	name := ansi.Truncate(offer, col-lead-1, ellipsis)
	pad := strings.Repeat(" ", col-lead-ansi.StringWidth(name))
	rows := []string{style.MaxWidth(width).Render(mark + name + pad + words[0])}
	for _, more := range words[1:] {
		rows = append(rows, style.MaxWidth(width).Render(strings.Repeat(" ", col)+more))
	}
	return rows
}
