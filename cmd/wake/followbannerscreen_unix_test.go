//go:build unix

package main

// The "new messages below" banner in a narrow window, on the real binary: a reader
// who has scrolled back from the newest line is told how to return, in words that
// fit the pane (internal/ui/followbanner.go's followBannerForms), never a sentence
// cut off mid-way. The unit test sweeps every width; this is the one a person sees.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// bannerRow is the row of the screen that starts the follow banner, or "".
func bannerRow(s *screen) string {
	for _, row := range s.lines() {
		if i := strings.Index(row, "↓ "); i >= 0 {
			return strings.TrimSpace(row[i:])
		}
	}
	return ""
}

func TestTheFollowBannerSaysHowToGetBackInANarrowWindow(t *testing.T) {
	const cols = 40 // a pane narrower than the 48-cell sentence
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, cols, 24)
	s.await("ready")
	for i := range 16 {
		s.send(fmt.Sprintf("line %02d\r", i))
		s.await(heardPrefix + fmt.Sprintf("line %02d", i))
	}
	pageUp(s, 1)
	s.settle()

	got := bannerRow(s)
	t.Logf("SCREENSHOT scrolled back in a %d-column window:\n%s", cols, s.dump())
	if got == "" {
		t.Fatalf("a reader a page back sees no banner at %d columns.\n%s", cols, s.dump())
	}
	if !strings.HasSuffix(got, "click here") || ansi.StringWidth(got) > cols {
		t.Errorf("the banner at %d columns reads %q: want a form that fits and still says how to get back", cols, got)
	}
}
