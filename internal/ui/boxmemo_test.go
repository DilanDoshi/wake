package ui

// A composer's box is drawn again only when something its drawing reads has changed
// (boxmemo.go), the same way rowmemo_test.go holds a roster item to it: what the pane gets
// (box) is compared with the plain drawing (paintBox) after the table has had a chance to
// answer from an older state.

import (
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const memoBoxWidth = 40

type boxInputs struct {
	c      Composer
	width  int
	colour func() // sets the colour profile: lipgloss.SetColorProfile takes a termenv.Profile, which these tests need not name
	dark   bool   // the terminal's background
}

// memoBox is a focused one-row draft with its caret in the middle of it.
func memoBox() boxInputs {
	c := NewComposer()
	c.ta.SetValue("hello")
	c.ta.SetCursor(2)
	c.ta.Focus()
	c.ta.Cursor.Blink = false // the caret is lit
	return boxInputs{c: c, width: memoBoxWidth, colour: trueColour, dark: true}
}

func (in boxInputs) set(t *testing.T) {
	t.Helper()
	prev, prevDark := lipgloss.ColorProfile(), lipgloss.HasDarkBackground()
	t.Cleanup(func() { lipgloss.SetColorProfile(prev); lipgloss.SetHasDarkBackground(prevDark) })
	in.colour()
	lipgloss.SetHasDarkBackground(in.dark)
}

func (in boxInputs) drawn(t *testing.T) string { t.Helper(); in.set(t); return in.c.paintBox(in.width) }
func (in boxInputs) kept(t *testing.T) string  { t.Helper(); in.set(t); return in.c.box(in.width) }

func TestABoxIsDrawnOnceWhileNothingItReadsChanges(t *testing.T) {
	t.Cleanup(emptyMemos())
	in := memoBox()
	in.c.title = "@once"
	hits0, misses0 := boxMemo.stats()
	first, second := in.kept(t), in.kept(t)
	hits, misses := boxMemo.stats()
	if misses-misses0 != 1 || hits-hits0 != 1 {
		t.Fatalf("two draws made %d misses and %d hits, want 1 and 1", misses-misses0, hits-hits0)
	}
	if first != second || first != in.drawn(t) {
		t.Fatalf("the kept box differs from the plain drawing:\nkept  %q\nplain %q", second, in.drawn(t))
	}
}

// A caret that blinks has two faces, and a blinking pane flips between them every half
// second: both are kept, so neither is drawn again.
func TestABlinkingBoxIsKeptInBothOfItsPhases(t *testing.T) {
	t.Cleanup(emptyMemos())
	lit, dark := memoBox(), memoBox()
	lit.c.title, dark.c.title = "@blink", "@blink"
	dark.c.ta.Cursor.Blink = true
	lit.kept(t)
	dark.kept(t)
	hits0, misses0 := boxMemo.stats()
	lit.kept(t)
	dark.kept(t)
	hits, misses := boxMemo.stats()
	if misses != misses0 || hits-hits0 != 2 {
		t.Fatalf("redrawing both phases made %d misses and %d hits, want 0 and 2", misses-misses0, hits-hits0)
	}
}

func TestABoxIsDrawnAgainWhenAnythingItReadsChanges(t *testing.T) {
	cases := []struct {
		name   string
		both   func(*boxInputs) // moved on the base and the changed alike, so the change shows
		change func(*boxInputs)
	}{
		{"the draft's length", nil, func(in *boxInputs) { in.c.ta.SetValue("hello there") }},
		{"the draft's words, the caret where it was", nil, func(in *boxInputs) { in.c.ta.SetValue("jelly"); in.c.ta.SetCursor(2) }},
		{"the caret's column", nil, func(in *boxInputs) { in.c.ta.SetCursor(5) }},
		{"the caret's blink", nil, func(in *boxInputs) { in.c.ta.Cursor.Blink = true }},
		{"the focus", func(in *boxInputs) { in.c.ta.Cursor.Blink = true }, func(in *boxInputs) { in.c.ta.Blur() }},
		{"the pane's name", nil, func(in *boxInputs) { in.c.title = "@kit" }},
		{"the agent's colour", nil, func(in *boxInputs) { in.c.color = "red" }},
		{"the pane not holding the keys", nil, func(in *boxInputs) { in.c.blurred = true }},
		{"the window not holding the keys", nil, func(in *boxInputs) { in.c.windowBlurred = true }},
		{"the pane's width", nil, func(in *boxInputs) { in.width = 52 }},
		{"the text area's height", nil, func(in *boxInputs) { in.c.ta.SetHeight(3) }},
		{"the placeholder", func(in *boxInputs) { in.c.ta.SetValue("") }, func(in *boxInputs) { in.c.ta.Placeholder = "say something" }},
		{"the prompt", nil, func(in *boxInputs) { in.c.ta.Prompt = "$ " }},
		{"the colour profile", nil, func(in *boxInputs) { in.colour = asciiColour }},
		{"the terminal's background", nil, func(in *boxInputs) { in.dark = false }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base, changed := memoBox(), memoBox()
			if c.both != nil {
				c.both(&base)
				c.both(&changed)
			}
			c.change(&changed)
			if base.drawn(t) == changed.drawn(t) {
				t.Fatalf("the change is not visible in the box, so this case proves nothing: %q", base.drawn(t))
			}
			base.kept(t)
			if got, want := changed.kept(t), changed.drawn(t); got != want {
				t.Fatalf("after the base was kept, the changed box drew\n%q\nwant\n%q", got, want)
			}
		})
	}
}

// A draft of several rows, or one wrapped onto several, scrolls inside the text area by an
// offset the text area does not give out, so what is drawn is not a function of what is
// read: such a box is drawn every time.
func TestABoxOfSeveralRowsIsNeverKept(t *testing.T) {
	t.Cleanup(emptyMemos())
	for name, draft := range map[string]string{
		"two lines":      "one\ntwo",
		"a wrapped line": "a draft long enough that the text area wraps it onto a second row of this narrow box",
	} {
		t.Run(name, func(t *testing.T) {
			in := memoBox()
			in.c = in.c.SetWidth(memoBoxWidth)
			in.c.ta.SetValue(draft)
			in.set(t)
			held := boxMemo.held()
			if got, want := in.c.box(in.width), in.c.paintBox(in.width); got != want {
				t.Fatalf("the box differs from the plain drawing:\n%q\n%q", got, want)
			}
			if got := boxMemo.held(); got != held {
				t.Fatalf("the table holds %d entries after a box it must not keep, was %d", got, held)
			}
		})
	}
}

func TestAStaleBoxIsCaughtWhenTheSuiteChecksEveryHit(t *testing.T) {
	t.Cleanup(emptyMemos())
	if !verifyMemo {
		t.Fatal("the suite does not run with verifyMemo, so no test checks the table")
	}
	in := memoBox()
	in.c.title = "@stale"
	in.set(t)
	in.c.box(in.width)
	key, kept := boxKeyOf(in.c, in.width)
	if !kept {
		t.Fatal("a one-row draft is not kept")
	}
	boxMemo.put(key, "a box nobody drew")
	defer func() {
		if recover() == nil {
			t.Fatal("a stale box was handed out without a word")
		}
	}()
	in.c.box(in.width)
}

// A window's worth of panes - one per agent at the most, each with its caret lit and dark - is
// answered from the table once every box has been drawn, whatever order the frames take them in.
func TestAWindowsBoxesAreAnsweredFromTheTable(t *testing.T) {
	t.Cleanup(emptyMemos())
	var panes []boxInputs
	for i := range rpc.MaxAgentsCeiling {
		for _, blink := range []bool{false, true} {
			in := memoBox()
			in.c.title = fmt.Sprintf("@pane%02d", i)
			in.c.ta.Cursor.Blink = blink
			panes = append(panes, in)
		}
	}
	for _, in := range panes {
		in.kept(t)
	}
	hits0, misses0 := boxMemo.stats()
	for _, in := range panes {
		in.kept(t)
	}
	hits, misses := boxMemo.stats()
	if misses != misses0 || int(hits-hits0) != len(panes) {
		t.Fatalf("a second frame of %d boxes made %d misses and %d hits, want 0 and %d", len(panes), misses-misses0, hits-hits0, len(panes))
	}
}

// A hit does not look at the text area, and the text area's own picture of its draft (a shared
// viewport it fills when it is viewed) is what a later, taller box is drawn from. Two composers
// take the same keys, one drawn through the table with no check beside it and one drawn plain
// at every step; their boxes are the same at every step, the one-row ones the table answered
// and the taller ones it did not.
func TestABoxIsTheSameWhenTheTextAreaWasNotViewedBetweenHits(t *testing.T) {
	t.Cleanup(emptyMemos())
	was := verifyMemo
	verifyMemo = false // the check views the text area on every hit, which is what is being left out
	t.Cleanup(func() { verifyMemo = was })
	forceColour(t)
	const width = 30
	kept, plain := NewComposer().SetWidth(width), NewComposer().SetWidth(width)
	kept.ta.Focus()
	plain.ta.Focus()
	keys := []tea.KeyMsg{}
	for _, r := range "hello there, this draft grows until it wraps onto a second row of the box" {
		keys = append(keys, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
	}
	keys = append(keys, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'!'}, Alt: true}) // an Alt chord the box ignores
	for range 40 {
		keys = append(keys, tea.KeyMsg{Type: tea.KeyBackspace})
	}
	keys = append(keys, tea.KeyMsg{Type: tea.KeyCtrlJ}, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}, tea.KeyMsg{Type: tea.KeyBackspace}, tea.KeyMsg{Type: tea.KeyBackspace})
	for i, k := range keys {
		kept, _ = kept.Update(k)
		plain, _ = plain.Update(k)
		for range 2 { // drawn twice, so the second is the table's answer where the box is kept
			if got, want := kept.SetWidth(width).box(width), plain.SetWidth(width).paintBox(width); got != want {
				t.Fatalf("key %d (%q): the box drawn through the table is\n%s\nthe plain one\n%s", i, k.String(), got, want)
			}
		}
	}
}

// What a composer and its text area hold is each decided: keyed in boxKey, fixed when the
// composer is made and never written again, or not drawn. A field added to either is none of
// them until somebody looks.
func TestEveryFieldAComposerAndItsTextAreaHoldsIsAccountedForByTheBoxKey(t *testing.T) {
	names := func(v any, exportedOnly bool) []string {
		var out []string
		rt := reflect.TypeOf(v)
		for i := range rt.NumField() {
			if f := rt.Field(i); !exportedOnly || f.IsExported() {
				out = append(out, f.Name)
			}
		}
		slices.Sort(out)
		return out
	}
	// Keyed: width and height (textarea), title, color, blurred, windowBlurred, and the text area's
	// Prompt, Placeholder, Cursor (blink and mode) and its draft, caret and focus.
	// Fixed at NewComposer and never written: Err, ShowLineNumbers, EndOfBufferCharacter, KeyMap,
	// FocusedStyle, BlurredStyle, CharLimit, MaxHeight, MaxWidth.
	wantTA := []string{"BlurredStyle", "CharLimit", "Cursor", "EndOfBufferCharacter", "Err", "FocusedStyle", "KeyMap",
		"MaxHeight", "MaxWidth", "Placeholder", "Prompt", "ShowLineNumbers"}
	if got := names(textarea.Model{}, true); !slices.Equal(got, wantTA) {
		t.Errorf("the text area's exported fields are %v, want %v: key what a new one draws, or say it is fixed", got, wantTA)
	}
	// settled is where reposition left the view: it says whether a reposition runs, never what the box draws.
	wantComposer := []string{"arms", "attachments", "bar", "blurred", "color", "hist", "maxRows", "measures", "mode", "nextImageID", "scroll", "settled", "ta", "taWidth", "target", "title", "windowBlurred"}
	if got := names(Composer{}, false); !slices.Equal(got, wantComposer) {
		t.Errorf("a Composer's fields are %v, want %v: key what a new one draws in the box, or say it is not drawn there", got, wantComposer)
	}
}
