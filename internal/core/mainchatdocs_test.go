// The user manual and the README call the main chat "main chat" (owner's
// 2026-12-15 rulings, decisions.md), as the strings an operator reads do
// (mainchatword_test.go). "make room for this" and "a card with room" are the
// English word and stay; what is refused is "the room" and its kin.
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

// roomAsASurface is a determiner before "room" (a newline may sit between them
// in wrapped prose) or "room's". "make room", "with room" and "is room" are
// not the surface and do not match.
var roomAsASurface = regexp.MustCompile(`(?i)\b(?:the|a|an|its|their|this|that|every|each|your|one)\s+room\b|\broom's\b`)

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
		for _, at := range roomAsASurface.FindAllStringIndex(text, -1) {
			line := 1 + strings.Count(text[:at[0]], "\n")
			t.Errorf("%s:%d says %q: the main chat is `main chat` in the docs an operator reads",
				rel, line, strings.Join(strings.Fields(text[at[0]:at[1]]), " "))
		}
	}
	if named == 0 {
		t.Fatal("no doc says `main chat`: the scan is broken, or the name moved")
	}
}

func TestTheDocsDetectorSeesTheSurfaceFormsAndNotTheEnglishWord(t *testing.T) {
	for _, tc := range []struct {
		text    string
		surface bool
	}{
		{"opens the room with the manager", true},
		{"The room draws it", true},
		{"puts them in a room.", true},
		{"seats one in every room", true},
		{"in the\nroom and a conversation", true},
		{"the room's history", true},
		{"to make room for this", false},
		{"and a card with room says so", false},
		{"until there is\n  room; park an agent", false},
		{"a main chat with only the manager", false},
		{"the 02-main-chat.md chapter", false},
	} {
		if got := roomAsASurface.MatchString(tc.text); got != tc.surface {
			t.Errorf("%q: detector says surface=%v, want %v", tc.text, got, tc.surface)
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
