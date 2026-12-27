package ui

// What the query box is measured by. Its height is counted from the text area's own height
// and the rows around it, never by drawing it (drawnRows), and a draft's rows are measured
// over as little of the draft as the answer needs (draftRows).

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

// A pane budgets its chrome from the rows the box draws, and a box that drew a row more or
// fewer than it was budgeted scrolls the alt screen (DM.chrome). drawnRows is held to what
// View draws over every state that adds or takes a row: the draft's height, the bound, the
// target line, the armed cue, a bar of one or two rows, a title, and the width it is asked
// at being the one it was resized to from another.
func TestDrawnRowsIsTheHeightViewDraws(t *testing.T) {
	drafts := []string{
		"", "a", " ", "\n", strings.Repeat("word ", 40), strings.Repeat("x", 200), "日本語のテキスト " + strings.Repeat("日本", 30),
		tallDraft(3), tallDraft(30), draftShape("code", 3000), strings.Repeat("a", 36) + " tail",
	}
	for _, draft := range drafts {
		for _, laidAt := range []int{minComposerWidth, 120} {
			for _, asked := range []int{3, 120} {
				for _, bound := range []int{1, maxComposerRows} {
					for _, extra := range []struct {
						target, bar, title string
						arms               legendArms
					}{
						{}, {target: "→ @alex"}, {bar: "~/repo  main"}, {bar: "~/repo\nsecond row"},
						{title: "@alex", arms: legendArms{detach: true}},
						{target: "→ @alex", bar: "bar", title: "@alex", arms: legendArms{detach: true}},
					} {
						// laid out at one width and then resized to the one it is drawn at, as a pane does
						c := NewComposer().SetWidth(laidAt).WithDraft(draft).WithMaxRows(bound).SetWidth(asked).WithMaxRows(bound)
						c.target, c.title, c.arms = extra.target, extra.title, extra.arms
						c = c.WithBar(extra.bar)
						if got, want := c.drawnRows(asked), lipgloss.Height(c.View(asked)); got != want {
							t.Fatalf("drawnRows(%d) = %d, View draws %d rows (draft %q, laid at %d, bound %d, %+v)",
								asked, got, want, draftClip(draft), laidAt, bound, extra)
						}
					}
				}
			}
		}
	}
}

func draftClip(s string) string {
	if r := []rune(s); len(r) > 24 {
		return string(r[:24]) + "…"
	}
	return s
}

// fullDraftRows is draftRows as it was before it learned to stop early: the whole draft laid
// out through a text area of its own and its rows counted. It is the reference the shortcut
// is held to, and what a draft the shortcut cannot decide is still measured by.
func fullDraftRows(c Composer, bound int) int {
	value := c.ta.Value()
	if value == "" {
		return 1
	}
	lines := strings.Split(value, "\n")
	for i, ln := range lines {
		if ln == "" {
			lines[i] = blankLineProbe
		}
	}
	probe := textarea.New()
	probe.Prompt = c.ta.Prompt
	probe.ShowLineNumbers = false
	probe.SetWidth(c.taWidth)
	probe.SetHeight(bound)
	probe.SetValue(strings.Join(lines, "\n"))
	bare := strings.TrimRight(c.ta.Prompt, " ")
	last := 0
	for i, row := range strings.Split(ansi.Strip(probe.View()), "\n") {
		if strings.TrimRight(row, " ") != bare {
			last = i + 1
		}
	}
	return max(last, 1)
}

// randomDraft is a draft of words, runs of spaces, tabs, wide characters, blank lines and
// lines of nothing but whitespace, the shapes a wrap can disagree with a count of lines over.
func randomDraft(r *rand.Rand, lines, width int) string {
	words := []string{"a", "bc", "def", "retry", "日本", "😀", "x" + strings.Repeat("y", width-1), strings.Repeat("z", width), "\t", " ", "  ",
		// runes that take no cell, or share one: a head of them lays out to a row however long it is
		"e\u0301", "\u200b", "\u200b\u200b\u200b", "👨\u200d👩\u200d👧", "สวัสดี", "مَرْحَبًا", "\ufe0f", headEnd}
	out := make([]string, lines)
	for i := range out {
		var b strings.Builder
		for range r.Intn(3 * width) {
			b.WriteString(words[r.Intn(len(words))])
			if r.Intn(2) == 0 {
				b.WriteByte(' ')
			}
		}
		out[i] = b.String()
	}
	return strings.Join(out, "\n")
}

// A draft is measured over its start alone, and the answer is the one the whole draft gives:
// over random drafts, widths and bounds, including lines of spaces, which the measure does not
// count as a row, rows of them a wide word leaves, and drafts far longer than the start kept.
func TestDraftRowsIsTheFullMeasureWhateverItStopsEarlyOn(t *testing.T) {
	r := rand.New(rand.NewSource(7))
	for trial := range 90 {
		width := []int{minComposerWidth, 12, 20, 40}[trial%4]
		bound := 1 + trial%maxComposerRows
		draft := randomDraft(r, 1+r.Intn(8)*(1+trial%4*5), width-textAreaFrameWidth)
		c := NewComposer().SetWidth(width).WithDraft(draft)
		if got, want := c.draftRows(bound), fullDraftRows(c, bound); got != want {
			t.Fatalf("draftRows(%d) = %d, the full measure says %d (width %d, draft %q)", bound, got, want, width, draft)
		}
	}
}

// A rune is not always a cell: a combining mark, a joiner and a zero-width space take none, and a
// head of them lays out to a row or two however many runes it holds. These are the drafts a head
// counted in runes measured short, so the box was a row under its bound and what was being typed
// at the end of it drew below the box: each is held to the full measure, at the widths a pane has.
func TestDraftRowsHoldsForRunesThatTakeNoCell(t *testing.T) {
	prose := strings.Repeat("the retry path allocates the buffer before the context is checked ", 40)
	drafts := map[string]string{
		"combining accents": strings.Repeat("e\u0301", 9000),
		"joined emoji":      strings.Repeat("👨\u200d👩\u200d👧 ", 700),
		"zero-width spaces": strings.Repeat("\u200b", 1200) + prose,
		"Thai":              strings.Repeat("สวัสดีครับผมชื่อสมชาย ", 120),
		"Arabic with marks": strings.Repeat("مَرْحَبًا بِكَ فِي ", 120),
		"the head's end":    strings.Repeat(headEnd, 300) + prose,
	}
	for name, draft := range drafts {
		for _, width := range []int{20, 80} {
			for _, bound := range []int{1, 5, maxComposerRows} {
				c := NewComposer().SetWidth(width).WithDraft(draft)
				if got, want := c.draftRows(bound), fullDraftRows(c, bound); got != want {
					t.Errorf("%s: draftRows(%d) = %d at width %d, the full measure says %d", name, bound, got, width, want)
				}
			}
		}
	}
}

// The margin a head is given past the bound is what a draft of mostly no-cell runes needs: its
// rows are few and its last ones are not the whole draft's. Drafts of accents, joiners, zero-width
// spaces and spaces, at the widths a pane has, are held to the full measure - and the first of
// them is one a margin of nothing measured a row short of.
func TestDraftRowsHoldsForDraftsOfMostlyNoCells(t *testing.T) {
	c := NewComposer().SetWidth(10 + textAreaFrameWidth).WithDraft("e\u0301e\u0301e\u0301e\u0301e\u0301e\u0301e\u0301  \u200b\u200b \u200b\u200b\u200b\u200b\u200b\u200b\u200b\u200b xe\u0301e\u0301e\u0301e\u0301e\u0301e\u0301 e\u0301e\u0301e\u0301e\u0301e\u0301\u200b\u200b\u200b")
	if got, want := c.draftRows(6), fullDraftRows(c, 6); got != want {
		t.Errorf("draftRows(6) = %d, the full measure says %d", got, want)
	}

	// Found by drawing drafts of these at a margin of nothing: the head's last row is not the whole
	// draft's, and the answer came a row short at a bound of two.
	c = NewComposer().SetWidth(17).WithDraft("e\u0301\u200bbcd\U0001f468\u200d\U0001f469\u200ba\u200b   \u200b  \ufe0fx\u00e9\u00e9ax\u00e9\u00e9e\u0301\U0001f468\u200d\U0001f469\u200bx\u00e9\u00e9x\u00e9\u00e9")
	if got, want := c.draftRows(2), fullDraftRows(c, 2); got != want {
		t.Errorf("draftRows(2) = %d, the full measure says %d", got, want)
	}

	r := rand.New(rand.NewSource(5))
	words := []string{"e\u0301", "\u200b", " ", "  ", "a", "bcd", "\ufe0f", "👨\u200d👩"}
	for trial := range 500 {
		var b strings.Builder
		for range 4 + r.Intn(60) {
			b.WriteString(words[r.Intn(len(words))])
		}
		width, bound := 8+trial%33, 1+trial%maxComposerRows
		c := NewComposer().SetWidth(width).WithDraft(b.String())
		if got, want := c.draftRows(bound), fullDraftRows(c, bound); got != want {
			t.Fatalf("draftRows(%d) = %d at width %d, the full measure says %d (draft %q)", bound, got, width, want, b.String())
		}
	}
}

// Where the start kept is cut decides which row of it is the last, and the last is the one row
// the cut can change: so the cut is moved over every offset in a word, a run of spaces and a
// wide character, by padding the draft's front, at every bound.
func TestDraftRowsHoldsWhereverTheStartIsCut(t *testing.T) {
	r := rand.New(rand.NewSource(11))
	for _, width := range []int{minComposerWidth, 24} {
		for _, bound := range []int{1, 3, 6, maxComposerRows} {
			for pad := range 2 * (width + 1) {
				var b strings.Builder
				b.WriteString(strings.Repeat("a", pad%(width+1)))
				for b.Len() < 4*(bound+3)*(width+1) {
					b.WriteString([]string{"b", "cd", "efg", "日", "hijkl"}[r.Intn(5)])
					b.WriteString(strings.Repeat(" ", r.Intn(4)))
				}
				c := NewComposer().SetWidth(width).WithDraft(b.String())
				if got, want := c.draftRows(bound), fullDraftRows(c, bound); got != want {
					t.Fatalf("draftRows(%d) = %d, the full measure says %d (width %d, pad %d)", bound, got, want, width, pad)
				}
			}
		}
	}
}

// Measuring a draft must not lay all of it out: twelve lines of a hundred characters and
// twelve of a hundred thousand cost the measure the same.
func TestMeasuringLongLinesCostsWhatShortOnesDo(t *testing.T) {
	cost := func(lineLen int) float64 {
		c := NewComposer().SetWidth(80).WithDraft(strings.TrimSuffix(strings.Repeat(strings.Repeat("word ", lineLen/5)+"\n", 12), "\n"))
		return testing.AllocsPerRun(5, func() {
			if got := c.draftRows(maxComposerRows); got != maxComposerRows {
				t.Fatalf("a draft of 12 lines of %d characters measured %d rows, want the bound", lineLen, got)
			}
		})
	}
	if short, long := cost(100), cost(100000); long > short*2 {
		t.Errorf("measuring lines of 100,000 characters allocates %.0f against %.0f for lines of 100: the measure lays the draft out", long, short)
	}
}
