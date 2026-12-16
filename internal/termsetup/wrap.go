package termsetup

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
)

// MinWrapWidth is the narrowest a window is read as, so that the click half's
// config lines (snippet; the longest is 55 cells, held by
// TestTheWrapFloorHoldsTheLongestSnippet) fit it. A narrower window soft-wraps
// what is wider, as before.
const MinWrapWidth = 60

// A step that starts with snippetIndent is a line to copy into a config, printed
// whole whatever the width; every other step is prose, and wraps.
const snippetIndent = "  "

func snippet(line string) string { return snippetIndent + line }
func isSnippet(step string) bool { return strings.HasPrefix(step, snippetIndent) }

// fit is step led by head: prose wrapped to width, a snippet left whole.
func fit(head, step string, width int) []string {
	if isSnippet(step) {
		return []string{head + step}
	}
	return Wrap(head, step, width)
}

// Fit is steps as a window of width shows them: prose wrapped, snippets whole.
func Fit(steps []string, width int) []string {
	var out []string
	for _, s := range steps {
		out = append(out, fit("", s, width)...)
	}
	return out
}

// words splits text at spaces, a `backtick span` counting as one word: a command
// cut in two by a line break is not the one to run. An unclosed span would run to
// the end, so the texts wrapped here close theirs (TestEveryTextTheVerbWrapsClosesItsBackticks).
func words(text string) []string {
	var out []string
	inSpan := false
	for _, w := range strings.FieldsFunc(text, func(r rune) bool { return r == ' ' || r == '\n' || r == '\t' }) {
		if inSpan {
			out[len(out)-1] += " " + w
		} else {
			out = append(out, w)
		}
		if strings.Count(w, "`")%2 == 1 {
			inSpan = !inSpan
		}
	}
	return out
}

// Wrap breaks text at spaces into lines of at most width cells, the first led by
// head and each later one indented to the width of head, so the text hangs under
// itself. A word wider than its room is kept whole, even if that runs its line
// over: a path or a flag cut in two is worse. A width of 0 or less leaves one
// line, for output nobody reads on a screen (a pipe, a file, a terminal that
// reports no size); any other is read as at least MinWrapWidth.
func Wrap(head, text string, width int) []string {
	words := words(text)
	if width <= 0 {
		return []string{strings.TrimRight(head+strings.Join(words, " "), " ")}
	}
	width = max(width, MinWrapWidth)
	hang := strings.Repeat(" ", ansi.StringWidth(head))
	lines, line, onLine := []string{}, head, 0
	for _, w := range words {
		switch {
		case onLine == 0:
			line += w
		case ansi.StringWidth(line)+1+ansi.StringWidth(w) <= width:
			line += " " + w
		default:
			lines, line, onLine = append(lines, line), hang+w, 0
		}
		onLine++
	}
	return append(lines, strings.TrimRight(line, " "))
}
