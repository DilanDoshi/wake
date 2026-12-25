package core

// What the model and effort menus offer, held to the recording of a real claude
// answering each one (testdata/stream/model-switch-2-1-358.jsonl, local commands
// only: num_turns 0, $0).

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

const modelSwitchFixture = "../../testdata/stream/model-switch-2-1-358.jsonl"

// recordedReplies is the text of every assistant frame in the recording, in order.
func recordedReplies(t *testing.T) []string {
	t.Helper()
	var out []string
	for _, line := range fixtureLines(t, modelSwitchFixture) {
		var f struct {
			Type    string `json:"type"`
			Message struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
		}
		if err := json.Unmarshal([]byte(line), &f); err != nil {
			t.Fatalf("decode a recorded frame: %v", err)
		}
		if f.Type != "assistant" {
			continue
		}
		for _, b := range f.Message.Content {
			out = append(out, b.Text)
		}
	}
	return out
}

// The seven words are claude's own usage line's, in its order: the menu draws
// them as that line names them.
func TestEffortCommandsAreTheRecordedUsageLinesWordsInItsOrder(t *testing.T) {
	const prefix = "Usage: /effort <"
	for _, reply := range recordedReplies(t) {
		list, found := strings.CutPrefix(reply, prefix)
		if !found {
			continue
		}
		list, _, _ = strings.Cut(list, " [")
		if got := strings.Split(list, "|"); !slices.Equal(got, EffortCommands) {
			t.Errorf("the recorded /effort usage line names\n  %v\nand this build offers\n  %v", got, EffortCommands)
		}
		return
	}
	t.Fatal("no /effort usage line in the recording; the reply's shape changed")
}

// A model the menu names by version is one a recorded /model <id> switched to,
// so no id in the table is invented (the display names are held in ui).
func TestEveryModelChoiceIsDistinctAndEveryMenuAliasIsClaudes(t *testing.T) {
	if len(ModelChoices) == 0 {
		t.Fatal("the menu offers no model by version")
	}
	seen := map[string]bool{}
	for _, id := range ModelChoices {
		if id == "" || seen[id] {
			t.Errorf("model choice %q is empty or listed twice", id)
		}
		seen[id] = true
	}
	for _, alias := range ModelMenuAliases {
		if !slices.Contains(ModelAliases, alias) {
			t.Errorf("menu alias %q is not one claude's own /model reply lists", alias)
		}
	}
}
