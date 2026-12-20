//go:build unix

package main

import (
	"os"
	"regexp"
	"testing"
)

// screenColourEnv is what the harness gives a spawned wake so it draws true colour
// wherever the suite runs. wake reads its depth from the environment: COLORTERM says
// true colour, which a Mac terminal exports and a container does not, and a non-empty
// CI, a NO_COLOR or CLICOLOR=0 switch colour off. An empty value is unset to all of them.
var screenColourEnv = []string{"COLORTERM=truecolor", "CI=", "NO_COLOR=", "CLICOLOR="}

// trueColourForeground is a 24-bit foreground as the binary writes it.
var trueColourForeground = regexp.MustCompile(`38;2;\d+;\d+;\d+m`)

// A screen test draws in true colour whatever the host exports: a test that reads
// the bytes wake writes (the roster's two lit levels) finds none at 256 colours or
// with colour off.
func TestTheScreenHarnessDrawsTrueColourWhateverTheHostExports(t *testing.T) {
	t.Setenv("COLORTERM", "")
	if err := os.Unsetenv("COLORTERM"); err != nil {
		t.Fatalf("unset COLORTERM: %v", err)
	}
	t.Setenv("CI", "true")
	t.Setenv("NO_COLOR", "1")
	t.Setenv("CLICOLOR", "0")
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWake(t, 100, 30)
	s.await("main chat")

	s.raw.mu.Lock()
	written := string(s.raw.b)
	s.raw.mu.Unlock()
	if !trueColourForeground.MatchString(written) {
		t.Fatalf("a wake started with no COLORTERM, CI, NO_COLOR and CLICOLOR=0 wrote no true-colour foreground:\n%s", s.dump())
	}
}
