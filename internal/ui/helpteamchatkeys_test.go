package ui

import (
	"strings"
	"testing"
)

// ⌃D, ⌃Y and ⌃B open a team's chat when the roster's cursor is on its header
// (openDM, openPicked), and ⌃W closes one (closeDM). The help says so: a line
// that speaks only of "the picked agent" and "the open conversation" is the
// reader's whole account of keys that do more.
func TestTheHelpSaysThatTheOpenKeysTakeATeamHeaderAndCloseTakesATeamChat(t *testing.T) {
	lines := map[string]string{}
	for _, r := range sectionNamed(t, keysSectionTitle).rows {
		lines[r.lead] = r.text
	}
	for _, key := range []string{"⌃D", "⌃Y", "⌃B"} {
		text, ok := lines[key]
		if !ok {
			t.Fatalf("no Keys row for %s", key)
		}
		for _, want := range []string{"team's header", "team's chat"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s's help line %q does not say %q: with the cursor on a team's header it opens that team's chat", key, text, want)
			}
		}
	}
	if text := lines["⌃W"]; !strings.Contains(text, "team chat") || !strings.Contains(text, "main chat") {
		t.Errorf("⌃W's help line %q must name a team chat as closable and main chat as staying", text)
	}
}
