package ui

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// The join reads rows off the frame, so it must leave alone anything that is not
// one link wrapped by a box. Each case is a pane's span of rows.

// walledRows draws text rows inside a box of the given content width, the way the
// sign-in page's does: a wall, a pad, the row padded out, a pad and a wall.
func walledRows(width int, rows ...string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = "│ " + r + strings.Repeat(" ", max(width-ansi.StringWidth(r), 0)) + " │"
	}
	return out
}

// bareRows is the same rows with no box: a pane that draws its text to its edge.
func bareRows(width int, rows ...string) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r + strings.Repeat(" ", max(width-ansi.StringWidth(r), 0))
	}
	return out
}

// copied is what a drag over every row of the span would copy.
func copied(rows []string, width int) string {
	span := rect{0, width, 0, len(rows)}
	out, joins := rejoinLinks(rows, span)
	m := marked{from: point{0, 0}, to: point{len(rows) - 1, width}, lo: span.c0, hi: span.c1}
	return selectedText(out, 0, m, joins)
}

// asDrawn is the same drag with every row break kept: the rule before the join.
func asDrawn(rows []string, width int) string {
	m := marked{from: point{0, 0}, to: point{len(rows) - 1, width}, lo: 0, hi: width}
	return selectedText(rows, 0, m, nil)
}

const urlWord = "https://auth.example.test/authorize?response_type=code&client_id=cid-1&state=abc123XYZ"

func TestAWrappedLinkJoinsIntoOneLine(t *testing.T) {
	const w = 30
	// The link opens on its own row, as the sign-in page draws it.
	rows := walledRows(w, "Use this link (c to copy):", urlWord[:w], urlWord[w:2*w], urlWord[2*w:], "", "esc to cancel")
	got := copied(rows, w+4)
	wantText := strings.Join([]string{strings.TrimRight(rows[0], " "), urlWord, strings.TrimRight(rows[4], " "), strings.TrimRight(rows[5], " ")}, "\n")
	if got != wantText {
		t.Errorf("the copy is not the link on one line between its neighbours:\n got %q\nwant %q", got, wantText)
	}
}

func TestAWrappedLinkJoinsWithNoBoxAround(t *testing.T) {
	const w = 30
	rows := bareRows(w, urlWord[:w], urlWord[w:2*w], urlWord[2*w:])
	if got := copied(rows, w); got != urlWord {
		t.Errorf("a link wrapped at a pane's edge:\n got %q\nwant %q", got, urlWord)
	}
}

// A drag that starts inside the link's first row joins what it covers.
func TestADragThatStartsMidLinkJoinsFromThere(t *testing.T) {
	const w = 30
	rows := walledRows(w, urlWord[:w], urlWord[w:2*w], urlWord[2*w:])
	span := rect{0, w + 4, 0, len(rows)}
	out, joins := rejoinLinks(rows, span)
	m := marked{from: point{0, 2 + 10}, to: point{2, w + 4}, lo: span.c0, hi: span.c1}
	if got, want := selectedText(out, 0, m, joins), urlWord[10:]; got != want {
		t.Errorf("a drag from the tenth character of the link:\n got %q\nwant %q", got, want)
	}
}

// Nothing but a wrapped link is changed: prose, a rule pair, a table and a link
// that is not at the wall copy exactly as they are drawn.
func TestWhatIsNotAWrappedLinkCopiesAsDrawn(t *testing.T) {
	const w = 30
	cases := map[string][]string{
		"prose": walledRows(w,
			"If the redirect page shows a", "connection error, paste the URL", "from your browser's address", "bar:"),
		"prose with a word at the wall": walledRows(w,
			"abcdefghi abcdefghi abcdefghi", "next", "words"),
		"a rule pair": walledRows(w, strings.Repeat("─", w), strings.Repeat("─", w), "after"),
		"a table": walledRows(w,
			"┌────────┬─────────────────┐", "│ name   │ https://a.test/ │", "├────────┼─────────────────┤", "│ alex   │ idle            │"),
		"a link ending before the wall, then text":      walledRows(w, "https://short.example.test/x", "Done", "more"),
		"a link ending before the wall, then a word":    walledRows(w, "see https://short.example.test", "Done"),
		"a link at the wall, then a blank, then text":   walledRows(w, urlWord[:w], "", "after"),
		"a link at the wall, then prose":                walledRows(w, urlWord[:w], "then some words"),
		"a link at the wall, then a column further in":  walledRows(w, urlWord[:w], "  indented"),
		"a lone word at the wall":                       walledRows(w, "abcdefghijklmnopqrstuvwxyzabcd", "tail"),
		"a link one cell short of the pad, then a word": walledRows(w, urlWord[:w-1], "Done"),
		"a link then words that fill the row":           walledRows(w, "https://x.test/aaa bbbbbbbbbbb", "Done"),
	}
	for name, rows := range cases {
		t.Run(name, func(t *testing.T) {
			if got, want := copied(rows, w+4), asDrawn(rows, w+4); got != want {
				t.Errorf("the copy changed:\n got %q\nwant %q", got, want)
			}
		})
	}
}

func TestOnlyTheRowsOfALinkLoseTheirWalls(t *testing.T) {
	const w = 30
	rows := walledRows(w, "before", urlWord[:w], urlWord[w:2*w], urlWord[2*w:], "after")
	got := strings.Split(copied(rows, w+4), "\n")
	want := []string{strings.TrimRight(rows[0], " "), urlWord, strings.TrimRight(rows[4], " ")}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("rows around a link:\n got %q\nwant %q", got, want)
	}
}

// A raw scheme:// inside the link that lands at the start of a row does not start a second link:
// the run goes on through it.
func TestALinkWithASchemeInsideItJoinsWhole(t *testing.T) {
	const w = 30
	rows := walledRows(w, "https://a.test/authorize?ru=ab", "http://x.test/callback?s=abcde", "xyz")
	want := "https://a.test/authorize?ru=abhttp://x.test/callback?s=abcdexyz"
	if got := copied(rows, w+4); got != want {
		t.Errorf("a link with a scheme at a row's start:\n got %q\nwant %q", got, want)
	}
}

// Only the rows of the span are read: a link above it is not joined into it, one past the frame's
// last row is not indexed, and a span's end past the rows is the rows'.
func TestOnlyTheRowsInTheSpanAreRejoined(t *testing.T) {
	const w = 30
	rows := walledRows(w, urlWord[:w], urlWord[w:2*w], urlWord[2*w:])
	sep := func(span rect) []string {
		_, joins := rejoinLinks(rows, span)
		var out []string
		for _, j := range joins {
			out = append(out, fmt.Sprintf("%q", j.Sep))
		}
		return out
	}
	if got, want := sep(rect{0, w + 4, 0, 99}), `["\n" "" ""]`; fmt.Sprint(got) != want {
		t.Errorf("a span past the last row: %v, want %s", got, want)
	}
	if got, want := sep(rect{0, w + 4, 0, 2}), `["\n" "" "\n"]`; fmt.Sprint(got) != want {
		t.Errorf("a span that ends inside the link: %v, want %s", got, want)
	}
	if got, want := sep(rect{0, w + 4, 1, 3}), `["\n" "\n" "\n"]`; fmt.Sprint(got) != want {
		t.Errorf("a span that begins after the link's first row: %v, want %s", got, want)
	}
}

// In a pane with no box a link at the edge is followed by a blank row, which is its own row and
// keeps the break: the blank is not a piece of the link.
func TestABareLinkFollowedByABlankRowCopiesAsDrawn(t *testing.T) {
	const w = 30
	rows := bareRows(w, urlWord[:w], "", "after")
	if got, want := copied(rows, w), asDrawn(rows, w); got != want {
		t.Errorf("the copy changed:\n got %q\nwant %q", got, want)
	}
}
