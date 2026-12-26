package ui

// What a typed key costs over a long draft, held as allocations rather than time: a time is
// a different number on every machine and under every load, and the allocations of laying
// out and drawing a draft are the same on all of them. They grow with the text the box is
// asked to lay out, so a draft laid out once more per key shows up as the budget being broken.

import (
	"testing"

	"github.com/charmbracelet/lipgloss"
)

// typedKeyAllocBudget is what one typed key and the frame after it may allocate over a draft of
// typedKeyBudgetChars characters, a sentence to a line, in main chat and in a conversation.
// Derived from BenchmarkTypeIntoBigDraft at 10,000 characters (go test ./internal/ui -run XXX
// -bench 'TypeIntoBigDraft/(room|dm)/lines/10000/end' -benchmem), which measured 5.8k
// allocations in main chat and 7.4k in a conversation, with about a third as headroom: that
// is the one draw of the draft and the frame around it. It was 15.3k and 20.1k while a key
// still settled the view over the caret in full, and 46k and 43k before the box stopped laying
// the draft out several times a key.
const typedKeyBudgetChars = 10000

var typedKeyAllocBudget = map[string]float64{"main chat": 7600, "conversation": 9800}

// asciiProfile is termenv.Ascii: no escapes, so a shell that forces colour (CLICOLOR_FORCE) draws
// the same rows, and costs the same, as the test run that set the budget.
const asciiProfile = 3

func TestATypedKeyDoesNotLayOutALongDraftOverAndOver(t *testing.T) {
	was := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(asciiProfile)
	t.Cleanup(func() { lipgloss.SetColorProfile(was) })
	for _, pane := range []string{"main chat", "conversation"} {
		a := bigDraftApp(t, pane == "conversation", draftShape("lines", typedKeyBudgetChars), false)
		got := testing.AllocsPerRun(10, func() {
			m, _ := a.Update(typedX)
			a = m.(App)
			_ = a.View()
		})
		t.Logf("%s: %.0f allocations a key", pane, got)
		if budget := typedKeyAllocBudget[pane]; got > budget {
			t.Errorf("%s: a key typed into %d characters and the frame after it allocate %.0f times, want at most %.0f: "+
				"the draft is being laid out again for something that is not the one draw",
				pane, typedKeyBudgetChars, got, budget)
		}
	}
}
