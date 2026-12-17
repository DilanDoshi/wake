//go:build unix

package main

import (
	"os"
	"regexp"
	"testing"
)

// trueColourForeground is a 24-bit foreground as the binary writes it.
var trueColourForeground = regexp.MustCompile(`38;2;\d+;\d+;\d+m`)

// A screen test draws in true colour whatever the host exports. wake picks its
// colour depth from COLORTERM, which a Mac terminal sets and a container or a CI
// runner does not, and a test that reads the bytes it writes (the roster's two
// lit levels) finds none at 256 colours.
func TestTheScreenHarnessDrawsTrueColourWhateverTheHostExports(t *testing.T) {
	t.Setenv("COLORTERM", "")
	if err := os.Unsetenv("COLORTERM"); err != nil {
		t.Fatalf("unset COLORTERM: %v", err)
	}
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWake(t, 100, 30)
	s.await("main chat")

	s.raw.mu.Lock()
	written := string(s.raw.b)
	s.raw.mu.Unlock()
	if !trueColourForeground.MatchString(written) {
		t.Fatalf("a wake started with no COLORTERM wrote no true-colour foreground:\n%s", s.dump())
	}
}
