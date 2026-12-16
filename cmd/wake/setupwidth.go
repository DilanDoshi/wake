// The width `wake setup-terminal` fits its prose to, and the printers that use it.

package main

import (
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/charmbracelet/x/term"

	"github.com/DilanDoshi/wake/internal/termsetup"
)

// outputWidth is the width this verb wraps its prose to: the terminal's
// columns, and 0 - no wrapping - for a pipe or a file, whose reader sets its own.
// A variable only so a test can name a width.
var outputWidth = func() int {
	w, _, err := term.GetSize(os.Stdout.Fd())
	if err != nil {
		return 0
	}
	return w
}

// sayLines prints each line, one to a row.
func sayLines(out io.Writer, lines []string) error {
	for _, line := range lines {
		if err := say(out, "%s", line); err != nil {
			return err
		}
	}
	return nil
}

// sayWrapped prints text wrapped to the terminal, hung under head.
func sayWrapped(out io.Writer, head, text string) error {
	return sayLines(out, termsetup.Wrap(head, text, outputWidth()))
}

// While a sentence is wrapped, a string argument's spaces stand as unbreakable and
// its backticks as unquoted, so a path with either in it is one word and opens no
// span.
const (
	unbreakable = "\u00a0"
	unquoted    = "\ue000"
)

// sayProse is say for a sentence: wrapped to the terminal at its spaces, with each
// string argument (a path, above all) kept whole.
func sayProse(out io.Writer, format string, args ...any) error {
	held := slices.Clone(args)
	for i, a := range held {
		if s, ok := a.(string); ok {
			held[i] = strings.NewReplacer(" ", unbreakable, "`", unquoted).Replace(s)
		}
	}
	lines := termsetup.Wrap("", fmt.Sprintf(format, held...), outputWidth())
	for i, line := range lines {
		lines[i] = strings.NewReplacer(unbreakable, " ", unquoted, "`").Replace(line)
	}
	return sayLines(out, lines)
}

// saySteps prints a terminal's steps, prose wrapped and each config line whole.
func saySteps(out io.Writer, steps []string) error {
	return sayLines(out, termsetup.Fit(steps, outputWidth()))
}
