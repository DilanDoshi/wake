package ui

import (
	"strings"
	"testing"
)

// cloudQuitPicker is the confirm over targets with the cursor on the quit row, whose words are what it does.
func cloudQuitPicker(targets, cloud []string) Picker {
	return Picker{Word: quitCommand, Team: "backend", Targets: targets, Names: targets, Cloud: cloud, Cursor: 1,
		Options: []string{quitNeverMind, "quit"}}
}

// oneLineOf is a card's words joined, so a sentence the card wrapped is read whole.
func oneLineOf(card string) string {
	return strings.Join(strings.Fields(strings.NewReplacer("│", " ").Replace(stripANSI(card))), " ")
}

// A short pane drops the note under the card, so the question itself says the cloud members keep
// running; and no tier says /resume can reopen a member that has no conversation here.
func TestTheTeamQuitCardSaysCloudMembersKeepRunningAtEveryTier(t *testing.T) {
	mixed := cloudQuitPicker([]string{"sydney", "nora"}, []string{"nora"})
	for tier, name := range map[int]string{quitWhole: "whole", quitShort: "short", quitCount: "count"} {
		card := oneLineOf(mixed.quitCard(80, tier))
		if !strings.Contains(card, "keeps running") && !strings.Contains(card, "keep running") {
			t.Errorf("%s: the card never says the cloud member keeps running:\n%s", name, card)
		}
	}
	only := cloudQuitPicker([]string{"nora", "luca"}, []string{"nora", "luca"})
	for tier, name := range map[int]string{quitWhole: "whole", quitShort: "short", quitCount: "count"} {
		if card := oneLineOf(only.quitCard(80, tier)); strings.Contains(card, resumeVerb) {
			t.Errorf("%s: a team of cloud agents is told %s can reopen them:\n%s", name, resumeVerb, card)
		}
	}
	whole := oneLineOf(only.quitCard(80, quitWhole))
	if !strings.Contains(whole, "Drops their rows") {
		t.Errorf("an all-cloud team's quit option does not say it only drops rows:\n%s", whole)
	}
	if got := oneLineOf(cloudQuitPicker([]string{"alex", "sydney"}, nil).quitCard(80, quitWhole)); !strings.Contains(got, resumeVerb) || strings.Contains(got, "cloud") {
		t.Errorf("a team of local agents' card changed:\n%s", got)
	}
}
