// The main chat is called main chat wherever an operator or a model reads it
// (owner's 2026-12-15 rulings, decisions.md). "room" lives on in identifiers,
// comments and the wire (`room_history`, `from_room`), never in a string a
// person or a model is shown.
//
// Like argv_test.go it reads string literals out of the AST of the walk
// airlock_test.go declares, so a comment that explains the old word is not a
// hit and a literal in any package is. There is no escape for the English word:
// a string that means space is reworded ("no space for a third column").

package core

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// oldChatName is what the main chat used to be called. `\broom\b` leaves the
// wire names alone (`room_history`: "m" and "_" are both word characters), and
// "the group chat" is the old name for the main one only: a team's own chat is
// still a group chat (`group chat · backend`).
var oldChatName = regexp.MustCompile(`(?i)\broom\b|\bthe\s+group\s+chat\b`)

func TestNoStringNamesMainChatTheRoom(t *testing.T) {
	named := 0
	for _, rel := range nonTestGoFiles(t) {
		for _, lit := range stringsIn(t, filepath.Join(repoRoot, rel)) {
			if strings.Contains(lit.text, "main chat") {
				named++
			}
			if oldChatName.MatchString(lit.text) {
				t.Errorf("%s:%d says %q: the main chat is `main chat` to an operator and to a model, never "+
					"\"the room\" or \"the group chat\"", rel, lit.line, lit.text)
			}
		}
	}
	// The floor: a scan that read no literal naming main chat read nothing.
	if named == 0 {
		t.Fatal("no string literal in the tree says `main chat`: the scan is broken, or the name moved")
	}
}

// The detector has to see each old form and none of the right ones, or the
// guard above passes by being blind.
func TestTheOldNameDetectorSeesTheOldFormsAndOnlyThose(t *testing.T) {
	for _, tc := range []struct {
		text string
		old  bool
	}{
		{"from the room", true},
		{"Room", true},
		{"`wake` reopens the room.", true},
		{"so there is no room to get back to", true},
		{"You do not read the group chat.", true},
		{"that team's group\nchat", false},
		{"in the group\nchat", true},
		{"room_history", false},
		{"from_room", false},
		{"main chat", false},
		{"group chat · backend", false},
		{"open that team's group chat in a new column", false},
		{"a classroom", false},
	} {
		if got := oldChatName.MatchString(tc.text); got != tc.old {
			t.Errorf("%q: detector says old=%v, want %v", tc.text, got, tc.old)
		}
	}
}
