package ui

// A mention with nothing after it is held in a team chat as it is in the room
// (mention.go's roomRoute.blank, asked in sendRoom after the chat's team prefix
// has left a mention alone): no frame, no line in any room, no notice, the
// list of who was messaged untouched.

import (
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// chatMentionOnlyDrafts are drafts that are one leading mention: a member, the
// chat's own team, another team, @all, the manager, an untagged agent, a name
// nobody holds and a quoted one.
var chatMentionOnlyDrafts = []string{
	"@sydney", "@sydney ", "@thea \t",
	"@backend", "@frontend", "@all", "@manager", "@iris", "@maay", `@"release notes"`,
}

// holdsTheChatDraft fails unless pressing key on draft in the backend chat left
// everything as it was.
func holdsTheChatDraft(t *testing.T, mode MentionMode, draft string, key tea.KeyMsg) {
	t.Helper()
	a := backendChat(t)
	a.mention = mode
	a.messaged = []string{"s3"}
	a = a.withDraft(draft)
	typed := a.composer().Value() // the composer expands a tab as it is typed
	recorderOf(t, a).taken(t)
	roomLines, chatLines := a.room.said.len(), a.roomAt(a.focus).said.len()
	notices := noticesNow()
	a = loopKey(a, key)
	if frames := recorderOf(t, a).taken(t); len(frames) != 0 {
		t.Errorf("%s %q in the chat wrote %d frames: %+v", mode, draft, len(frames), frames)
	}
	if got := a.composer().Value(); got != typed || typed == "" {
		t.Errorf("%s %q in the chat left the draft as %q, want %q kept", mode, draft, got, typed)
	}
	if got := a.room.said.len(); got != roomLines {
		t.Errorf("%s %q in the chat put %d lines in the left room", mode, draft, got-roomLines)
	}
	if got := a.roomAt(a.focus).said.len(); got != chatLines {
		t.Errorf("%s %q in the chat put %d lines in the chat", mode, draft, got-chatLines)
	}
	if got := noticesNow(); got != notices {
		t.Errorf("%s %q in the chat said something: %d notices before, %d after", mode, draft, notices, got)
	}
	if newestMessaged(a) != "s3" {
		t.Errorf("%s %q in the chat moved the memory to %q", mode, draft, newestMessaged(a))
	}
}

func TestAMentionWithNoWordsInATeamChatIsHeldAsTyped(t *testing.T) {
	for _, mode := range []MentionMode{MentionDirect, MentionOpen} {
		for _, draft := range chatMentionOnlyDrafts {
			holdsTheChatDraft(t, mode, draft, tea.KeyMsg{Type: tea.KeyEnter})
		}
	}
}

func TestSendNowHoldsAMentionWithNoWordsInATeamChat(t *testing.T) {
	for _, mode := range []MentionMode{MentionDirect, MentionOpen} {
		for _, draft := range chatMentionOnlyDrafts {
			holdsTheChatDraft(t, mode, draft, tea.KeyMsg{Type: tea.KeyCtrlCloseBracket})
		}
	}
}

// The held draft is finished where it stands: the words typed after the mention
// send it, to the agent alone, as they do in the chat without the guard.
func TestAHeldMentionInATeamChatSendsOnceItHasWords(t *testing.T) {
	for _, tc := range []struct {
		draft string
		want  []string
	}{
		{"@sydney hi", []string{"s1"}},
		{"@backend hi", []string{"s1", "s2"}},
		{"@manager hi", []string{"s5"}},
	} {
		_, ids, _ := sentIDs(t, backendChat(t), tc.draft)
		if !slices.Equal(ids, tc.want) {
			t.Errorf("%q in the backend chat wrote to %v, want %v", tc.draft, ids, tc.want)
		}
	}
}
