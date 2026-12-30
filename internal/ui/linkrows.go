package ui

// A link wider than the box it is drawn in is cut into rows at the box's width, mid-token (the /mcp
// sign-in page's: signInLines), so a copy joins them back. A run of rows is one link when its first
// row is a lone scheme:// token that fills the box, each later row is one space-free token at the same
// column, and each but the last fills the box. Anything else copies as drawn; a link that ends exactly
// at the wall and is followed by such a row cannot be told from a wrapped one (decisions.md, 2026-12-30).

import (
	"regexp"
	"slices"
	"strings"

	"github.com/DilanDoshi/wake/internal/render"

	"github.com/charmbracelet/x/ansi"
)

// scheme opens a link: letters, then "://".
var scheme = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9+.-]*://`)

// boxEdge is what a box draws around its rows: the wall and the pad.
const boxEdge = "│ "

// linkRow is one frame row between a box's walls: its text, the columns the
// text covers and the column of the wall on its right - the span's own edge
// where the row has none.
type linkRow struct {
	body       string
	start, end int
	wall       int
}

// linkRowOf reads row inside the columns of span.
func linkRowOf(row string, span rect) linkRow {
	plain := strings.TrimRight(ansi.Strip(ansi.Cut(row, span.c0, span.c1)), " ")
	wall := span.c1
	if rest, ok := strings.CutSuffix(plain, "│"); ok {
		plain, wall = rest, span.c0+ansi.StringWidth(rest)
	}
	body := strings.Trim(plain, boxEdge)
	start := span.c0 + ansi.StringWidth(plain) - ansi.StringWidth(strings.TrimLeft(plain, boxEdge))
	return linkRow{body: body, start: start, end: start + ansi.StringWidth(body), wall: wall}
}

// fills reports a row that runs to the wall, with the one cell of pad a box
// leaves: the row a wrap broke, rather than one that ended on its own.
func (r linkRow) fills() bool { return r.body != "" && r.wall-r.end <= 1 }

// opensLink reports a row that is a link, alone, running to the wall: a word
// wrap puts a link too long for its row on a row of its own, so that is where a
// link that has to be cut in the middle begins.
func (r linkRow) opensLink() bool {
	return r.fills() && !strings.Contains(r.body, " ") && scheme.MatchString(r.body)
}

// continues reports a row that carries on the link head opened.
func (r linkRow) continues(head linkRow) bool {
	return r.body != "" && !strings.Contains(r.body, " ") && r.start == head.start
}

// rejoinLinks is rows with the wrapped links in span laid out for a copy, and
// how each row follows the one above it: a link's rows are bare of walls and pad
// and follow each other with nothing between, every other row is as drawn.
func rejoinLinks(rows []string, span rect) ([]string, []render.Rejoin) {
	out, joins := slices.Clone(rows), make([]render.Rejoin, len(rows))
	for i := range joins {
		joins[i] = hardBreak
	}
	end := min(span.r1, len(rows))
	for i := span.r0; i < end; i++ {
		head := linkRowOf(rows[i], span)
		if !head.opensLink() {
			continue
		}
		run, shapes := []int{i}, []linkRow{head}
		for k := i + 1; k < end && shapes[len(shapes)-1].fills(); k++ {
			next := linkRowOf(rows[k], span)
			if !next.continues(head) {
				break
			}
			run, shapes = append(run, k), append(shapes, next)
		}
		if len(run) == 1 {
			continue
		}
		for n, k := range run {
			out[k] = strings.Repeat(" ", shapes[n].start) + shapes[n].body
			joins[k] = render.Rejoin{Sep: "", Lead: shapes[n].start}
		}
		joins[i].Sep = hardBreak.Sep
		i = run[len(run)-1]
	}
	return out, joins
}
