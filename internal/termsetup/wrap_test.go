package termsetup

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestWrapBreaksAtSpacesAndHangsUnderTheText(t *testing.T) {
	words := strings.TrimSpace(strings.Repeat("word ", 20))
	got := Wrap("  tag  ", words, MinWrapWidth)
	ten := strings.TrimSpace(strings.Repeat("word ", 10))
	want := []string{"  tag  " + ten, "       " + ten}
	if !slices.Equal(got, want) {
		t.Errorf("Wrap = %q, want %q", got, want)
	}
}

// Floored at MinWrapWidth: a width under it is read as it, so a line a person
// copies is never cut by a narrow window.
func TestWrapReadsANarrowWidthAsTheFloor(t *testing.T) {
	text := strings.Repeat("word ", 30)
	narrow, floor := Wrap("", text, 10), Wrap("", text, MinWrapWidth)
	if !slices.Equal(narrow, floor) {
		t.Errorf("a width of 10 wrapped as %q, want the floor's %q", narrow, floor)
	}
	for _, line := range floor {
		if w := ansi.StringWidth(line); w > MinWrapWidth {
			t.Errorf("a line is %d cells at the floor %d: %q", w, MinWrapWidth, line)
		}
	}
}

// No width is no wrap: the lines as authored, for output nobody reads on a screen.
func TestWrapWithNoWidthLeavesTheTextOnOneLine(t *testing.T) {
	text := strings.TrimSpace(strings.Repeat("word ", 60))
	if got := Wrap("  x ", text, 0); len(got) != 1 || got[0] != "  x "+text {
		t.Errorf("Wrap with no width = %q", got)
	}
}

// A word wider than its room is kept whole on a line of its own, never cut: a path
// or a flag split in two is worse than a line that runs over.
func TestWrapKeepsAWordWiderThanTheRoomWhole(t *testing.T) {
	long := strings.Repeat("x", MinWrapWidth+20)
	got := Wrap("  ", "see "+long+" now", MinWrapWidth)
	if !slices.Contains(got, "  "+long) && !slices.Contains(got, "  "+long+" now") {
		t.Errorf("the long word was cut: %q", got)
	}
}

// Nothing is lost or reordered, whatever the width: the words that come out are
// the words that went in.
func TestWrapKeepsEveryWordInOrder(t *testing.T) {
	text := "Add these two lines to kitty.conf, then reload it: `mouse-shift-capture = never` and (vim, tmux, htop) not only in Wake."
	for _, w := range []int{MinWrapWidth, 70, 80, 100, 200} {
		out := strings.Join(Wrap("      ", text, w), " ")
		if !slices.Equal(strings.Fields(out), strings.Fields(text)) {
			t.Errorf("at %d the words changed: %q", w, out)
		}
	}
}

// A command in backticks is one word: split across two rows by a hard newline, it
// is not the command a person copies.
func TestWrapNeverSplitsABacktickSpan(t *testing.T) {
	const cmd = "`wake setup-terminal --check-clicks`"
	for w := MinWrapWidth; w <= 140; w++ {
		for pad := 0; pad < 40; pad++ {
			text := strings.Repeat("x", pad) + " see " + cmd + " for what arrives and why"
			if !slices.ContainsFunc(Wrap("  ", text, w), func(line string) bool { return strings.Contains(line, cmd) }) {
				t.Fatalf("at %d, behind %d cells, the command was split: %q", w, pad, Wrap("  ", text, w))
			}
		}
	}
}

// A span with no closing backtick would swallow the rest of its sentence as one
// word and run it off the window, so every sentence this package wraps closes its.
func TestEveryTextTheVerbWrapsClosesItsBackticks(t *testing.T) {
	var texts []string
	for _, e := range every {
		info := InfoFor(e)
		texts = append(texts, info.ReloadHint, e.String())
		texts = append(texts, info.ManualSteps...)
		texts = append(texts, info.ConflictSteps...)
		for _, k := range ClickKinds {
			c := info.Click(k)
			texts = append(texts, c.Note, k.Enables(), k.Instead())
			texts = append(texts, c.Steps...)
		}
	}
	for _, m := range []Multiplexer{Tmux, Screen, Cmux} {
		texts = append(texts, MultiplexerWarning(m), MultiplexerClickNote(m))
	}
	texts = append(texts, ghosttyClickWarnings([]byte("mouse-reporting = false\nmouse-shift-capture = never"))...)
	for _, text := range texts {
		if strings.Count(text, "`")%2 != 0 {
			t.Errorf("a backtick is left open in %q", text)
		}
	}
}
