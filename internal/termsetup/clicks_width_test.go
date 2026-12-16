package termsetup

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// widths are the terminal sizes the output is held to: the floor, the usual 80,
// and wider ones, which must wrap less and never more.
var widths = []int{MinWrapWidth, 80, 100, 130, 200}

// failedEverywhere is a finished check in which nothing arrived: the report that
// prints the most (a note, the docs' forecast, the steps and the keys, for each click).
func failedEverywhere() Probe { return finished(Probe{}) }

// reports are the states a check ends in or is left in, so that every line the
// report can print - a tick, a hint, a note, a step, "not checked" - is held to the width.
func reports() map[string]Probe {
	return map[string]Probe{
		"nothing arrived":          failedEverywhere(),
		"not checked":              Probe{},
		"all arrived":              drag(Probe{}.Press(plain).Release().Press(shiftP).Release().Press(ctrlP).Release()),
		"shift came as plain":      finished(Probe{}.Press(plain).Release().Press(plain).Release()),
		"ctrl came as right-click": finished(Probe{}.Press(plain).Release().Press(shiftP).Release().Press(rightP)),
		"a drag without movement":  finished(Probe{}.Press(plain).Release().Press(shiftP).Release().Press(ctrlP).Release().Press(plain).Release()),
	}
}

func tooWide(lines []string, width int) []string {
	var out []string
	for _, line := range lines {
		if ansi.StringWidth(line) > width {
			out = append(out, fmt.Sprintf("%d cells: %s", ansi.StringWidth(line), line))
		}
	}
	return out
}

// The v0.1.20 click table printed lines of up to 185 cells, and a window of 80 to
// 130 columns wrapped them in the middle of a word. Every line of the section and
// of the report fits the width it is given, for every terminal Wake knows.
func TestNoLineOfTheClickSectionOrReportPassesTheWidth(t *testing.T) {
	for _, e := range every {
		for _, w := range widths {
			if over := tooWide(ClickSection(e, w), w); len(over) > 0 {
				t.Errorf("%v section at %d: %d lines over:\n%s", e, w, len(over), strings.Join(over, "\n"))
			}
			for name, p := range reports() {
				if over := tooWide(ClickReport(e, p, w), w); len(over) > 0 {
					t.Errorf("%v report (%s) at %d: %d lines over:\n%s", e, name, w, len(over), strings.Join(over, "\n"))
				}
			}
		}
	}
}

// No width is no wrap, so every other test of what the section says reads whole lines.
func TestTheClickSectionWithNoWidthIsTheUnwrappedOne(t *testing.T) {
	if len(tooWide(ClickSection(Ghostty, 0), 130)) == 0 {
		t.Fatal("Ghostty's unwrapped section has no long line, so the width tests above prove nothing")
	}
}

// Wrapping moves line breaks and nothing else: the same words, in the same order.
func TestWrappingTheClickOutputKeepsItsWords(t *testing.T) {
	for _, e := range every {
		plain := strings.Fields(strings.Join(ClickSection(e, 0), " "))
		for _, w := range widths {
			if got := strings.Fields(strings.Join(ClickSection(e, w), " ")); !slices.Equal(got, plain) {
				t.Errorf("%v section at %d lost or reordered words", e, w)
			}
			for name, p := range reports() {
				want := strings.Fields(strings.Join(ClickReport(e, p, 0), " "))
				if got := strings.Fields(strings.Join(ClickReport(e, p, w), " ")); !slices.Equal(got, want) {
					t.Errorf("%v report (%s) at %d lost or reordered words", e, name, w)
				}
			}
		}
	}
}

// A line meant to be pasted into a config is printed whole at every width, in the
// section and in the report, however narrow the window: split, it is not the line.
func TestASnippetIsNeverWrapped(t *testing.T) {
	var snippets []string
	for _, e := range every {
		for _, k := range physical {
			for _, s := range InfoFor(e).Clicks[k].Steps {
				if isSnippet(s) {
					snippets = append(snippets, s)
				}
			}
		}
	}
	if len(snippets) == 0 {
		t.Fatal("no click step is marked as a snippet, so this proves nothing")
	}
	for _, e := range every {
		for _, k := range physical {
			for _, s := range InfoFor(e).Clicks[k].Steps {
				if !isSnippet(s) {
					continue
				}
				for _, w := range widths {
					for name, lines := range map[string][]string{
						"section": ClickSection(e, w),
						"report":  ClickReport(e, failedEverywhere(), w),
					} {
						if !slices.Contains(lines, detailIndent+s) {
							t.Errorf("%v %v: the %s at %d does not print %q on one line", e, k, name, w, s)
						}
					}
				}
			}
		}
	}
}

// The floor is what lets a snippet go unwrapped and still fit: the longest one
// printed is no wider than it.
func TestTheWrapFloorHoldsTheLongestSnippet(t *testing.T) {
	longest := 0
	for _, e := range every {
		for _, k := range physical {
			for _, s := range InfoFor(e).Clicks[k].Steps {
				if isSnippet(s) {
					longest = max(longest, ansi.StringWidth(detailIndent+s))
				}
			}
		}
	}
	if longest > MinWrapWidth {
		t.Errorf("a snippet prints %d cells wide, past MinWrapWidth %d: raise the floor, or it overflows a narrow window", longest, MinWrapWidth)
	}
}

// Whatever its length: a snippet wider than any window is still one line, since
// a line cut in two is not the line to paste.
func TestASnippetWiderThanTheWindowIsStillOneLine(t *testing.T) {
	long := snippet("mouse_map " + strings.Repeat("shift+left press grabbed ", 8))
	for _, w := range widths {
		if got := detailLines(long, w); !slices.Equal(got, []string{detailIndent + long}) {
			t.Errorf("at %d the snippet came out as %q", w, got)
		}
	}
}

// A note that wraps hangs under its own column, where a window has room for one,
// and sits under its label where it has not.
func TestAWrappedNoteHangsUnderItsColumnOrItsLabel(t *testing.T) {
	column := strings.Repeat(" ", len(fmt.Sprintf("  %-19s %-16s ", ClickPlain, "arrives")))
	hung := 0
	for _, line := range ClickSection(Ghostty, 100) {
		if strings.HasPrefix(line, column) && !strings.HasPrefix(line, column+" ") {
			hung++
		}
	}
	if hung < 3 {
		t.Errorf("only %d continuation lines hang at column %d at 100 columns: the notes are not under their column", hung, len(column))
	}

	lines := ClickSection(Ghostty, MinWrapWidth)
	for i, line := range lines {
		if strings.HasPrefix(line, "  click ") {
			if strings.TrimSpace(line) != "click               arrives" || !strings.HasPrefix(lines[i+1], detailIndent+"a program") {
				t.Errorf("at %d columns the note is not set under its label:\n%s\n%s", MinWrapWidth, line, lines[i+1])
			}
			return
		}
	}
	t.Error("no click row in the narrow section")
}

// Only the lines to paste are marked as snippets, and every one of them is: a prose
// step that happens to start with two spaces would print unwrapped, and a config
// line that lost them would be cut, with every other test green.
func TestOnlyTheConfigLinesAreMarkedAsSnippets(t *testing.T) {
	got := map[string]int{}
	count := func(name string, steps []string) {
		for _, s := range steps {
			if isSnippet(s) {
				got[name]++
			}
		}
	}
	for _, e := range every {
		info := InfoFor(e)
		count(e.String(), info.ManualSteps)
		count(e.String()+" (conflict)", info.ConflictSteps)
		for _, k := range physical {
			count(e.String()+" (clicks)", info.Clicks[k].Steps)
		}
	}
	want := map[string]int{"VS Code": 3, "WezTerm": 4, "Alacritty (conflict)": 3, "Kitty (clicks)": 2, "WezTerm (clicks)": 1}
	if !maps.Equal(got, want) {
		t.Errorf("the config lines marked as snippets are %v, want %v", got, want)
	}
}

// The key half's steps are held to the same width, and to the same rule: a config
// line is printed whole at any width, and every other line, the reload hint
// included, wraps.
func TestFitWrapsEveryStepButTheConfigLines(t *testing.T) {
	for _, e := range every {
		info := InfoFor(e)
		for name, steps := range map[string][]string{e.String(): info.ManualSteps, e.String() + " (conflict)": info.ConflictSteps} {
			for _, w := range widths {
				out := Fit(append(slices.Clone(steps), info.ReloadHint), w)
				for i, line := range out {
					if ansi.StringWidth(line) > w && !isSnippet(line) {
						t.Errorf("%s at %d: line %d is %d cells and is not a config line: %q", name, w, i, ansi.StringWidth(line), line)
					}
				}
				for _, s := range steps {
					if isSnippet(s) && !slices.Contains(out, s) {
						t.Errorf("%s at %d: the config line %q is not printed whole", name, w, s)
					}
				}
			}
		}
	}
}
