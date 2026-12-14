package ui

// A room draft with nothing after its mention says nothing, so it is not sent
// (mention.go's roomRoute.blank, asked in sendRoom). Held as typed: no frame, no
// echo, no notice, the memory of who was last messaged untouched.

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// mentionOnlyDrafts are drafts whose only content is one leading mention: a
// fleet agent, a team, @all, the manager by either name, an outside session
// bare or quoted, and a parked agent (nothing routes to it, so it is a name too).
var mentionOnlyDrafts = []string{
	"@alex", "@alex ", "@alex   ", "@alex \t", "@alex \n",
	"@bob", "@backend", "@solo", "@all", "@manager", "@" + lastMgr, "@" + lastMgr + " ",
	`@"release notes"`, `@"release notes" `, "@wake-orch", "@wake-orch ", "@dave", "@maay",
}

// holdsTheDraft fails unless pressing key on draft left everything as it was.
func holdsTheDraft(t *testing.T, mode MentionMode, draft string, key tea.KeyMsg) {
	t.Helper()
	a := sendRoomApp(t)
	a.mention = mode
	a = a.withDraft(draft)
	typed := a.composer().Value() // the composer expands a tab as it is typed
	lines, notices := a.room.said.len(), noticesNow()
	a = loopKey(a, key)
	if frames := recorderOf(t, a).taken(t); len(frames) != 0 {
		t.Errorf("%s %q wrote %d frames: %+v", mode, draft, len(frames), frames)
	}
	if got := a.composer().Value(); got != typed || typed == "" {
		t.Errorf("%s %q left the draft as %q, want %q kept", mode, draft, got, typed)
	}
	if got := a.room.said.len(); got != lines {
		t.Errorf("%s %q put %d lines in the room", mode, draft, got-lines)
	}
	if got := noticesNow(); got != notices {
		t.Errorf("%s %q said something: %d notices before, %d after", mode, draft, notices, got)
	}
	if a.lastMessaged != someoneElse {
		t.Errorf("%s %q moved the memory to %q", mode, draft, a.lastMessaged)
	}
}

// noticesNow is 1 while a notice is up and 0 otherwise.
func noticesNow() int {
	if _, ok := notice.Latest(); ok {
		return 1
	}
	return 0
}

func TestAMentionWithNoWordsIsHeldAsTyped(t *testing.T) {
	for _, mode := range []MentionMode{MentionDirect, MentionOpen} {
		for _, draft := range mentionOnlyDrafts {
			holdsTheDraft(t, mode, draft, tea.KeyMsg{Type: tea.KeyEnter})
		}
	}
}

func TestSendNowHoldsAMentionWithNoWords(t *testing.T) {
	for _, mode := range []MentionMode{MentionDirect, MentionOpen} {
		for _, draft := range mentionOnlyDrafts {
			holdsTheDraft(t, mode, draft, tea.KeyMsg{Type: tea.KeyCtrlCloseBracket})
		}
	}
}

// What has words, an image or a path still goes where it went.
func TestWhatHasSomethingToSayStillSends(t *testing.T) {
	for _, tc := range []struct{ draft, to string }{
		{"@alex hi", "s1"},
		{"@alex /compact", "s1"},
		{"@alex @bob", "s1"}, // the words are a mention, which is something to say
		{"@dave hi", "m1"},   // parked: the manager relays it
		{`@"release notes" hi`, "m1"},
		{`@"release notes" please read "the doc"`, "m1"}, // a second quote is words, not the name's end
		{"@wake-orch hi", "m1"},
		{"@src/main.go", "m1"}, // a path, not a name
		{"@./notes", "m1"},
		{"@~/notes", "m1"},
		{"who is free", "m1"},
	} {
		for _, mode := range []MentionMode{MentionDirect, MentionOpen} {
			a := sendRoomApp(t)
			a.mention = mode
			a = loopEnter(a.withDraft(tc.draft))
			frames := recorderOf(t, a).taken(t)
			if len(frames) == 0 || a.composer().Value() != "" {
				t.Errorf("%s %q sent %d frames and left the draft %q", mode, tc.draft, len(frames), a.composer().Value())
				continue
			}
			if mode == MentionDirect && (len(frames) != 1 || frames[0].SessionID != tc.to) {
				t.Errorf("%q went to %+v, want %s alone", tc.draft, frames, tc.to)
			}
		}
	}
}

// A held mention says nothing, even where the room would have refused the same
// draft with a reason: the guard is asked before the no-targets notices.
func TestAHeldMentionRaisesNoNoticeWhereTheRoomWouldHaveRefusedIt(t *testing.T) {
	parked := &rpc.Status{Running: true, ManagerClaude: lastMgr, Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "alex", State: rpc.StateIdle},
		{ID: "m1", Name: core.ManagerName, State: rpc.StateParked},
	}}
	for _, tc := range []struct {
		why, draft, refusal string
		room                func(*testing.T) App
	}{
		{"nobody live", "@all", noneListening, func(t *testing.T) App { return newRoomApp(t).withSize(200, 40).withAgents() }},
		{"no manager", "@maay", NoAddressee, func(t *testing.T) App { return newRoomApp(t).withSize(200, 40).withAgents("alex") }},
		{"the manager parked", "@manager", managerParked, func(t *testing.T) App {
			return newRoomApp(t).withSize(200, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: parked})
		}},
	} {
		a := tc.room(t)
		// Without the guard each draft raises its notice, so a count of 0 is the guard's.
		a = loopEnter(a.withDraft(tc.draft))
		if n := notice.Count(tc.refusal); n != 0 {
			t.Errorf("%s: %q raised %q", tc.why, tc.draft, tc.refusal)
		}
		if frames := recorderOf(t, a).taken(t); len(frames) != 0 || a.composer().Value() != tc.draft {
			t.Errorf("%s: %q wrote %d frames and left the draft %q", tc.why, tc.draft, len(frames), a.composer().Value())
		}
	}
}

// An image with a mention and no words is still something to deliver.
func TestAMentionWithAnImageStillSends(t *testing.T) {
	for _, mode := range []MentionMode{MentionDirect, MentionOpen} {
		a := dropImage(t, sendRoomApp(t), writePNG(t, "shot.png"))
		a.mention = mode
		a = loopEnter(a.withDraft(a.composer().Value() + " @alex"))
		frames := recorderOf(t, a).taken(t)
		if len(frames) == 0 || len(frames[0].Images) != 1 {
			t.Errorf("%s: an image sent to @alex wrote %+v", mode, frames)
		}
	}
}

// A conversation is one agent's: a lone @name there is text for it.
func TestALoneMentionInAConversationIsText(t *testing.T) {
	fresh(t)
	a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withSize(80, 24).
		withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateIdle})
	a = loopEnter(a.withDraft("@bob"))
	frames := recorderOf(t, a).taken(t)
	if len(frames) != 1 || frames[0].SessionID != "s1" || frames[0].Text != "@bob" {
		t.Errorf("a lone @bob in alex's conversation wrote %+v, want it sent to s1 as text", frames)
	}
}

// ↵ that completes a typed prefix is a completion; the ↵ after it, on a mention
// and nothing else, sends nothing.
func TestACompletedMentionIsStillHeldOnTheNextEnter(t *testing.T) {
	a := sendRoomApp(t).withDraft("@al")
	a = loopKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if got := a.composer().Value(); got != "@alex " {
		t.Fatalf("↵ over @al left the draft as %q, want it completed to %q", got, "@alex ")
	}
	if frames := recorderOf(t, a).taken(t); len(frames) != 0 {
		t.Fatalf("the completing ↵ wrote %+v", frames)
	}
	a = loopKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if frames := recorderOf(t, a).taken(t); len(frames) != 0 || a.composer().Value() != "@alex " {
		t.Errorf("the next ↵ wrote %+v and left the draft %q", frames, a.composer().Value())
	}
}

// loneMention is one `@token` and nothing else, as the menu's name rule reads a
// token: a word, or a quoted name that may hold spaces; a path is no name.
func TestLoneMention(t *testing.T) {
	for text, want := range map[string]bool{
		"@wake-orch":          true,
		"@maay":               true,
		"@README.md":          true,
		`@"release notes"`:    true,
		`@"a"`:                true,
		`@"unclosed`:          true,
		`@"release notes" hi`: false,
		`@"a" "b"`:            false,
		`@"unclosed name`:     false,
		`@"a"b`:               false,
		"@src/main.go":        false,
		"@./x":                false,
		"@~/x":                false,
		"@a b":                false,
		"@":                   false,
		"hi":                  false,
		"":                    false,
	} {
		if got := loneMention(text); got != want {
			t.Errorf("loneMention(%q) = %v, want %v", text, got, want)
		}
	}
}

// Open mode keeps the mention in r.Text, so blank reads the direct reading: what
// the draft says after its mention, whatever the name is spelled like.
func TestBlankReadsTheDirectReadingOfAnOpenRoute(t *testing.T) {
	open := roomRoute{
		Route:     core.Route{Targets: []string{"s1", "s2"}, Text: "@a/b", Resolved: "a/b"},
		direct:    core.Route{Targets: []string{"s1"}, Resolved: "a/b"},
		mentioned: true, mode: MentionOpen,
	}
	if !open.blank("@a/b", 0) {
		t.Error("an open mention with nothing after it is not blank")
	}
	if open.blank("@a/b", 1) {
		t.Error("an image is something to say")
	}
	open.direct.Text = "hi"
	if open.blank("@a/b hi", 0) {
		t.Error("words after the mention are something to say")
	}
}
