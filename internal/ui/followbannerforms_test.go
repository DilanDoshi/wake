package ui

// The follow banner is an instruction: at every width a conversation pane can
// have, it says where to go and how, whole - never a prefix cut off mid-sentence.

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// followBannerAt is the banner row a scrolled-back reader sees in a pane width wide.
func followBannerAt(t *testing.T, width int) string {
	t.Helper()
	d := longConversation(t, 30).SetSize(width, 12)
	d.tr = d.tr.scrolledUp(1)
	for _, row := range strings.Split(stripANSI(d.View(width, 12)), "\n") {
		if row = strings.TrimRight(row, " "); strings.HasPrefix(row, "↓") {
			return row
		}
	}
	t.Fatalf("at %d a reader one line off the bottom sees no banner:\n%s", width, visible(d, width, 12))
	return ""
}

func TestTheFollowBannerKeepsItsInstructionAtEveryPaneWidth(t *testing.T) {
	for width := minPaneWidth; width <= 140; width++ {
		got := followBannerAt(t, width)
		if w := ansi.StringWidth(got); w > width {
			t.Fatalf("at %d the banner is %d cells wide: %q", width, w, got)
		}
		if !strings.HasSuffix(got, "click here") {
			t.Fatalf("at %d the banner lost its instruction: %q", width, got)
		}
	}
}

func TestTheFollowBannerSaysAsMuchAsItsPaneHolds(t *testing.T) {
	longest := ansi.StringWidth(followBannerText)
	if got := followBannerAt(t, longest); got != followBannerText {
		t.Errorf("at its own width the full sentence is not drawn: %q", got)
	}
	if got := followBannerAt(t, longest-1); got == followBannerText || ansi.StringWidth(got) >= longest {
		t.Errorf("one cell narrower drew %q, want a shorter form", got)
	}
	for i := 1; i < len(followBannerForms); i++ {
		if ansi.StringWidth(followBannerForms[i]) >= ansi.StringWidth(followBannerForms[i-1]) {
			t.Errorf("form %d is not shorter than form %d", i, i-1)
		}
	}
	if narrowest := followBannerForms[len(followBannerForms)-1]; ansi.StringWidth(narrowest) > minPaneWidth {
		t.Errorf("the shortest form %q does not fit the narrowest pane of %d", narrowest, minPaneWidth)
	}
}
