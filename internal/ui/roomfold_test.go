package ui

// /groupchat-fold: whether main chat and the team chats fold a long reply, a
// peer's message and what a bang printed, or draw them whole. The fold itself is
// held by chat_blocks_test.go and roomexpand_test.go; these hold the switch -
// what it changes, what it must not leave behind, and who it reaches.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

const (
	foldTail     = "THE_TAIL"
	foldPeerTail = "peer-row-9"
	foldBangTail = "bang-row-5"
	foldWords    = "click to expand"
)

// foldedRoom is a room holding one long reply, one long peer message and one long
// bang's output, all folded as a room folds them by default.
func foldedRoom(t *testing.T) Room {
	t.Helper()
	sydney := Agent{ID: "s1", Name: "sydney"}
	var peer, bang []string
	for i := 0; i < 10; i++ {
		peer = append(peer, "peer-row-"+string(rune('0'+i)))
	}
	for i := 0; i < 6; i++ {
		bang = append(bang, "bang-row-"+string(rune('0'+i)))
	}
	r := NewRoom().SetSize(80, 300)
	r = r.Append(core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: longRoomReply(foldTail)}, sydney)
	r = r.Append(core.Event{Kind: core.KindCrossSession, SessionID: "s1", FromName: "planner", Text: strings.Join(peer, "\n")}, sydney)
	r = r.Append(core.Event{Kind: core.KindUserText, Shell: true, Text: "@sydney !printf rows\n" + strings.Join(bang, "\n")}, Agent{})
	if shown := roomShown(r, 80, 300); strings.Count(shown, foldWords) != 3 {
		t.Fatalf("setup: the room should hold three folds, not %d:\n%s", strings.Count(shown, foldWords), shown)
	}
	return r
}

func TestTurningFoldingOffDrawsEveryLongMessageWhole(t *testing.T) {
	off := foldedRoom(t).WithFolding(false)
	shown := roomShown(off, 80, 300)
	for _, tail := range []string{foldTail, foldPeerTail, foldBangTail} {
		if !strings.Contains(shown, tail) {
			t.Errorf("with folding off the room still hides %q:\n%s", tail, shown)
		}
	}
	if strings.Contains(shown, foldWords) {
		t.Errorf("with folding off a pointer is still drawn:\n%s", shown)
	}

	on := roomShown(off.WithFolding(true), 80, 300)
	if strings.Count(on, foldWords) != 3 || strings.Contains(on, foldTail) {
		t.Errorf("turning folding back on did not fold the three again:\n%s", on)
	}
}

// ⌃E and a click open what a fold hides. Folding back on is a clean slate: what
// was open stays shut, so "on" always draws the default.
func TestTurningFoldingOnDropsWhatWasOpened(t *testing.T) {
	opened := foldedRoom(t).toggleExpandAll()
	if !strings.Contains(roomShown(opened, 80, 300), foldTail) {
		t.Fatal("setup: ⌃E did not open the reply")
	}
	back := opened.WithFolding(false).WithFolding(true)
	if shown := roomShown(back, 80, 300); strings.Contains(shown, foldTail) || strings.Count(shown, foldWords) != 3 {
		t.Errorf("a ⌃E from before survived folding being turned off and on:\n%s", shown)
	}

	line, _ := expandableLine(t, foldedRoom(t))
	clicked, ok := foldedRoom(t).toggleLine(line)
	if !ok {
		t.Fatal("setup: the click did not open the reply")
	}
	back = clicked.WithFolding(false).WithFolding(true)
	if strings.Contains(roomShown(back, 80, 300), foldTail) {
		t.Error("a click's open from before survived folding being turned off and on")
	}
}

// With nothing folded a click has nothing to open, and must not leave an open
// behind for the day folding comes back.
func TestAClickOnAWholeMessageWhileFoldingIsOffOpensNothing(t *testing.T) {
	r := foldedRoom(t)
	line, _ := expandableLine(t, r)
	off := r.WithFolding(false)
	next, ok := off.toggleLine(line)
	if ok || len(next.expanded) != 0 {
		t.Errorf("a click with folding off opened something (ok=%v, opens=%d)", ok, len(next.expanded))
	}
}

func TestGroupchatFoldCommandSetsFolding(t *testing.T) {
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	for _, c := range []struct {
		draft   string
		wantOff bool
		notice  string
	}{
		{SlashPrefix + groupchatFoldCommand + " off", true, roomFoldOff},
		{SlashPrefix + groupchatFoldCommand + " on", false, roomFoldOn},
	} {
		a := newRoomApp(t).withSize(200, 40)
		got, _ := pressKey(a.withDraft(c.draft), enter)
		if got.room.foldOff != c.wantOff || notice.Count(c.notice) != 1 {
			t.Errorf("%q: foldOff=%v, notice reported %d times; want foldOff=%v and one report", c.draft, got.room.foldOff, notice.Count(c.notice), c.wantOff)
		}
	}
}

// Bare flips, as the owner asked, and says the state it is now in.
func TestBareGroupchatFoldFlipsIt(t *testing.T) {
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	a := newRoomApp(t).withSize(200, 40)
	if a.room.foldOff {
		t.Fatal("folding must start on")
	}
	off, _ := pressKey(a.withDraft(SlashPrefix+groupchatFoldCommand), enter)
	if !off.room.foldOff || notice.Count(roomFoldOff) != 1 {
		t.Fatalf("a bare /groupchat-fold did not turn folding off (off=%v, reports=%d)", off.room.foldOff, notice.Count(roomFoldOff))
	}
	off, _ = pressKey(off, tea.KeyMsg{Type: tea.KeyEsc})
	on, _ := pressKey(off.withDraft(SlashPrefix+groupchatFoldCommand), enter)
	if on.room.foldOff || notice.Count(roomFoldOn) != 1 {
		t.Fatalf("a second bare /groupchat-fold did not turn it back on (off=%v, reports=%d)", on.room.foldOff, notice.Count(roomFoldOn))
	}
}

// A word that is neither on nor off is refused by name, as /groupchat-filter's is.
func TestGroupchatFoldRefusesAWordItDoesNotKnow(t *testing.T) {
	a := newRoomApp(t).withSize(200, 40)
	got, _ := pressKey(a.withDraft(SlashPrefix+groupchatFoldCommand+" maybe"), tea.KeyMsg{Type: tea.KeyEnter})
	if got.room.foldOff || notice.Count(roomFoldUsage) != 1 {
		t.Errorf("/groupchat-fold maybe changed folding or was not refused (off=%v, refusals=%d)", got.room.foldOff, notice.Count(roomFoldUsage))
	}
}

// The switch is the window's: every open team chat takes it, and one opened after
// is seeded from main chat, which carries it.
func TestGroupchatFoldReachesEveryChatInTheWindow(t *testing.T) {
	a := backendChat(t)
	id := teamChatID("backend")
	a = a.applyFrame(frameText("s1", longRoomReply(foldTail)))
	if chat := chatText(t, a, id); !strings.Contains(chat, foldWords) || strings.Contains(chat, foldTail) {
		t.Fatalf("setup: the team chat does not fold a long reply by default:\n%s", chat)
	}

	off, _ := a.groupchatFold("off")
	if chat := chatText(t, off, id); !strings.Contains(chat, foldTail) || strings.Contains(chat, foldWords) {
		t.Errorf("an open team chat still folds after /groupchat-fold off:\n%s", chat)
	}
	later := off.openInNewPane(teamChatID("frontend"), "frontend")
	if !later.roomAt(teamChatID("frontend")).foldOff {
		t.Error("a team chat opened after /groupchat-fold off folds again")
	}

	on, _ := off.groupchatFold("on")
	if chat := chatText(t, on, id); !strings.Contains(chat, foldWords) || strings.Contains(chat, foldTail) {
		t.Errorf("the team chat did not fold again after /groupchat-fold on:\n%s", chat)
	}
}

// The command is on /wake-help and the main chat words: a command without a line
// there fails the build, and the line names the chats it reaches.
func TestGroupchatFoldHasItsHelpLine(t *testing.T) {
	h, ok := commandHelp[groupchatFoldCommand]
	if !ok {
		t.Fatal("/groupchat-fold has no help line")
	}
	if h.args != "[on|off]" || h.what != "whether a long reply folds to a few rows in main chat and team chats; bare flips it" {
		t.Errorf("/groupchat-fold's help reads %q %q", h.args, h.what)
	}
}
