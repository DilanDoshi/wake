package ui

import (
	"strings"
	"testing"
)

// The words an operator and a model read where a chat is named, pinned as
// words rather than through the constants that hold them (owner's 2026-12-15
// rulings): a revert to the old name must go red here, and the neutral ones
// must stay neutral, because a team's chat reaches the same code.
func TestTheWordsAChatIsNamedInAreTheOnesTheOwnerChose(t *testing.T) {
	for _, tc := range []struct{ what, got, want string }{
		// Neutral: also heads a team chat's send and every restored turn, which
		// remembers no pane.
		{"the DM head of a routed turn", roomTurnLabel, "› you · from chat"},
		// /clear runs in main chat and in a team's chat.
		{"the tag on a command only a chat takes", helpRoomOnly, "main chat or a team chat only"},
		// A card is drawn in the agent's own conversation, never in a chat.
		{"what an agent is told when its ask is denied", cardDenyReason, "the operator denied this"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s reads %q, want %q", tc.what, tc.got, tc.want)
		}
	}
	for what, sentence := range map[string]string{"NoAddressee": NoAddressee, "managerParked": managerParked} {
		if !strings.Contains(sentence, "this chat ") || strings.Contains(sentence, "main chat") {
			t.Errorf("%s is %q: it fires in a team's chat too, so it names the chat it was typed in as `this chat`", what, sentence)
		}
	}
}
