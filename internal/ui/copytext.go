package ui

// What a transcript copy gives back. A pane keeps only its drawn rows, so a copy
// has to undo the wraps that drew them: markdown's through render.Rejoins, the
// operator's own turn by matching its rows back to what was typed. Every other
// row - a tool's output, a diff, a label - copies as drawn.

import (
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/render"

	"github.com/charmbracelet/x/ansi"
)

// rejoin is how a block's rows go back together on the clipboard.
type rejoin int

const (
	rowsAsDrawn   rejoin = iota // every row break is kept
	markdownRows                // render.Markdown drew them
	typedRows                   // shadedOwn or localReplyBlock drew a known text
	typedLeadRows               // typedRows, the rows past the text a fold cut kept as drawn
)

// textRows is one block in transcript.texts: where it ends, how it rejoins, and
// the text its rows were drawn from.
type textRows struct {
	end int
	how rejoin
	src string
}

// copiedAs is how the DM draws an event, as far as a copy cares, and from what.
// A subagent's block sits inside a gutter no rule here reads past, so it copies
// as drawn.
func copiedAs(ev core.Event) (rejoin, string) {
	switch {
	case ev.Subagent != nil:
		return rowsAsDrawn, ""
	case render.DrawnAsLines(ev):
		return typedRows, ev.Text
	case ev.Kind == core.KindAssistantText, ev.Kind == core.KindUserText && ev.Echoed:
		return markdownRows, ev.Text
	case ev.Kind == core.KindUserText:
		return typedRows, ev.Text
	}
	return rowsAsDrawn, ""
}

// hardBreak is how a row follows the one above it when nothing proves a wrap.
var hardBreak = render.Rejoin{Sep: "\n"}

// copySpan is one block a copy crosses and the rows it drew. Taken on the
// Update loop, since texts is written in place as blocks land, so the rejoin -
// a render per markdown block - can run in the copy's own command.
type copySpan struct {
	from int
	rows []string
	textRows
}

// copySpans is every block among lines - what selectionLines returned, lines[0]
// at absolute index first - whose rows rejoin.
func (t transcript) copySpans(lines []string, first int) []copySpan {
	var out []copySpan
	for from, span := range t.texts {
		if span.end <= first || from >= first+len(lines) {
			continue
		}
		rows := t.lines.slice(from, span.end)
		if clipped(rows, t.width) {
			continue // the rows hold text the pane never drew
		}
		out = append(out, copySpan{from: from, rows: rows, textRows: span})
	}
	return out
}

// rejoinsOf is how each of n lines from absolute index first follows the row
// above it.
func rejoinsOf(spans []copySpan, first, n int) []render.Rejoin {
	out := make([]render.Rejoin, n)
	for i := range out {
		out[i] = hardBreak
	}
	for _, span := range spans {
		var js []render.Rejoin
		switch span.how {
		case markdownRows:
			js = render.Rejoins(span.rows, span.src)
		case typedRows:
			js = typedRejoins(span.rows, span.src)
		case typedLeadRows:
			js, _ = typedLeadRejoins(span.rows, span.src)
		}
		for k, j := range js {
			if i := span.from + k - first; i >= 0 && i < n {
				out[i] = j
			}
		}
	}
	return out
}

// clipped reports a row wider than the pane, which draws it cut: a block
// rendered at minBlockWidth in a narrower pane.
func clipped(rows []string, width int) bool {
	for _, r := range rows {
		if ansi.StringWidth(r) > width {
			return true
		}
	}
	return false
}

// ownTabWidth is how many spaces shadedOwn draws a typed tab as - lipgloss's own
// default, set by name so typedRejoins can read the text the same way.
const ownTabWidth = 4

// typedRejoins matches the rows shadedOwn or localReplyBlock drew back to the
// text they came from: each row follows exactly the whitespace its wrap
// consumed, a typed newline included, and a typed tab reads as the spaces drawn
// for it. Rows before the first that opens the text (the DM's "you" label) are
// kept as drawn. nil when the rows do not match - the copy then keeps every row
// break, which is never worse than what was drawn.
func typedRejoins(rows []string, typed string) []render.Rejoin {
	out, whole := typedLeadRejoins(rows, typed)
	if !whole {
		return nil
	}
	return out
}

// typedLeadRejoins is typedRejoins as far as the rows match: the rows before the
// first that does not (a fold's pointer) are rejoined, and whole says there was
// none.
func typedLeadRejoins(rows []string, typed string) (out []render.Rejoin, whole bool) {
	src := strings.TrimSpace(strings.ReplaceAll(typed, "\t", strings.Repeat(" ", ownTabWidth)))
	out = make([]render.Rejoin, len(rows))
	pos := -1 // where in src the rows have reached; -1 before the body
	for i, row := range rows {
		plain := strings.TrimRight(ansi.Strip(row), " ")
		lead := min(bodyIndent, len(plain)-len(strings.TrimLeft(plain, " ")))
		text := plain[lead:]
		if pos < 0 {
			out[i] = hardBreak
			if lead == bodyIndent && text != "" && strings.HasPrefix(src, text) {
				out[i].Lead, pos = lead, len(text)
			}
			continue
		}
		sep, ok := consumed(src[pos:], text)
		if !ok {
			return out[:i], false
		}
		out[i] = render.Rejoin{Sep: sep, Lead: lead}
		pos += len(sep) + len(text)
	}
	return out, true
}

// consumed is the whitespace at the head of rest that a wrap took before a row
// reading text: a blank row takes one typed newline, any other row the longest
// whitespace run it can while its own leading spaces still match.
func consumed(rest, text string) (string, bool) {
	ws := rest[:len(rest)-len(strings.TrimLeft(rest, " \t\n"))]
	if text == "" {
		n := strings.IndexByte(ws, '\n')
		return ws[:n+1], n >= 0
	}
	for k := len(ws); k >= 0; k-- {
		if strings.HasPrefix(rest[k:], text) {
			return ws[:k], true
		}
	}
	return "", false
}
