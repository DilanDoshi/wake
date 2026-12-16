// The user manual and the README call the main chat "main chat" (owner's
// 2026-12-15 rulings, decisions.md), as the strings an operator reads do
// (mainchatword_test.go). Any "room" is refused but three English phrases:
// "make room for this", "a card with room" and "until there is room". A new
// sentence that needs another is reworded.
//
// Only these two: live-testing.md and CLAUDE.md name `Room`, `roomAt` and the
// test files, where "the room" is the type's name.

package core

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var (
	// englishRoom is the word meaning space, which stays.
	englishRoom = regexp.MustCompile(`(?i)\bmake\s+room\b|\bwith\s+room\b|\bthere\s+is\s+room\b`)
	anyRoom     = regexp.MustCompile(`(?i)\brooms?\b`)
	notNewline  = regexp.MustCompile(`[^\n]`)
)

// surfaceRooms is every "room" in text that is not one of the English phrases,
// as [start, end] offsets. The phrases are blanked rather than cut out, so the
// offsets still say which line a hit is on.
func surfaceRooms(text string) [][]int {
	masked := englishRoom.ReplaceAllStringFunc(text, func(m string) string { return notNewline.ReplaceAllString(m, " ") })
	return anyRoom.FindAllStringIndex(masked, -1)
}

func TestTheManualAndReadmeNameMainChatNotTheRoom(t *testing.T) {
	files := []string{"README.md"}
	manual, err := filepath.Glob(filepath.Join(repoRoot, "docs", "user_manual", "*.md"))
	if err != nil || len(manual) < 7 {
		t.Fatalf("the manual's chapters: %v, %v: the glob is broken", manual, err)
	}
	for _, path := range manual {
		files = append(files, mustRel(t, path))
	}

	named := 0
	for _, rel := range files {
		text := string(readSource(t, filepath.Join(repoRoot, rel)))
		named += strings.Count(text, "main chat")
		for _, at := range surfaceRooms(text) {
			line := 1 + strings.Count(text[:at[0]], "\n")
			t.Errorf("%s:%d says %q: the main chat is `main chat` in the docs an operator reads",
				rel, line, strings.Fields(text[max(0, at[0]-20):min(len(text), at[1]+12)]))
		}
	}
	if named == 0 {
		t.Fatal("no doc says `main chat`: the scan is broken, or the name moved")
	}
}

func TestTheDocsDetectorSeesEveryRoomButTheEnglishPhrases(t *testing.T) {
	for _, tc := range []struct {
		text string
		hit  bool
	}{
		{"opens the room with the manager", true},
		{"The room draws it", true},
		{"puts them in a room.", true},
		{"seats one in every room", true},
		{"in the\nroom and a conversation", true},
		{"the room's history", true},
		{"widens a narrowed room back", true},
		{"an empty room once", true},
		{"a reopened room draws it", true},
		{"### Channels: one team's room", true},
		{"separate rooms, each", true},
		{"[chapter 2](02-the-room.md)", true},
		{"to make room for this", false},
		{"and a card with room says so", false},
		{"until there is\n  room; park an agent", false},
		{"a main chat with only the manager", false},
		{"the 02-main-chat.md chapter", false},
	} {
		if got := len(surfaceRooms(tc.text)) > 0; got != tc.hit {
			t.Errorf("%q: detector says hit=%v, want %v", tc.text, got, tc.hit)
		}
	}
}

func mustRel(t *testing.T, path string) string {
	t.Helper()
	rel, err := filepath.Rel(repoRoot, path)
	if err != nil {
		t.Fatalf("relate %s to %s: %v", path, repoRoot, err)
	}
	return filepath.ToSlash(rel)
}
