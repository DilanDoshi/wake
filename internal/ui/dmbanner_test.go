package ui

// The detached window's banner is an instruction: at every width a conversation
// pane can have, it says where to go and how, whole - never a cut prefix.

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// bannerAt is the row the detached banner draws at a width.
func bannerAt(t *testing.T, width int) string {
	t.Helper()
	tr := transcript{width: width, height: 3}
	rows := strings.Split(withFollowBanner("one\ntwo\nthree", tr, width, true), "\n")
	return strings.TrimRight(stripANSI(rows[len(rows)-1]), " ")
}

func TestTheDetachedBannerKeepsItsInstructionAtEveryPaneWidth(t *testing.T) {
	for width := minPaneWidth; width <= 140; width++ {
		got := bannerAt(t, width)
		if w := ansi.StringWidth(got); w > width {
			t.Fatalf("at %d the banner is %d cells wide: %q", width, w, got)
		}
		if !strings.Contains(got, "click") || !strings.HasSuffix(got, "newest") {
			t.Fatalf("at %d the banner lost its instruction: %q", width, got)
		}
	}
}

func TestTheDetachedBannerSaysAsMuchAsItsPaneHolds(t *testing.T) {
	longest := dmNewerNotLoaded[0]
	if got := bannerAt(t, ansi.StringWidth(longest)); got != longest {
		t.Errorf("at its own width the full sentence is not drawn: %q", got)
	}
	if got := bannerAt(t, ansi.StringWidth(longest)-1); got == longest || !strings.HasPrefix(got, "…") {
		t.Errorf("one cell narrower drew %q, want a shorter form", got)
	}
	for i := 1; i < len(dmNewerNotLoaded); i++ {
		if ansi.StringWidth(dmNewerNotLoaded[i]) >= ansi.StringWidth(dmNewerNotLoaded[i-1]) {
			t.Errorf("form %d is not shorter than form %d", i, i-1)
		}
	}
	if narrowest := dmNewerNotLoaded[len(dmNewerNotLoaded)-1]; ansi.StringWidth(narrowest) > minPaneWidth {
		t.Errorf("the shortest form %q does not fit the narrowest pane of %d", narrowest, minPaneWidth)
	}
}
