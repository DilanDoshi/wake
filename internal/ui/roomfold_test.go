package ui

// /groupchat-fold: whether main chat and the team chats fold a long reply, a
// peer's message and what a bang printed, or draw them whole. The fold itself is
// held by chat_blocks_test.go and roomexpand_test.go; these hold the switch -
// what it changes, what it must not leave behind, and who it reaches.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

const (
	foldTail     = "THE_TAIL"
	foldPeerTail = "peer-row-9"
	foldBangTail = "bang-row-5"
	foldWords    = "click to expand"
)

// The three long things a room folds, as events.
func foldReply() core.Event {
	return core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: longRoomReply(foldTail)}
}

func foldPeer() core.Event {
	var rows []string
	for i := 0; i < 10; i++ {
		rows = append(rows, "peer-row-"+string(rune('0'+i)))
	}
	return core.Event{Kind: core.KindCrossSession, SessionID: "s1", FromName: "planner", Text: strings.Join(rows, "\n")}
}

func foldBang() core.Event {
	var rows []string
	for i := 0; i < 6; i++ {
		rows = append(rows, "bang-row-"+string(rune('0'+i)))
	}
	return core.Event{Kind: core.KindUserText, Shell: true, Text: "@sydney !printf rows\n" + strings.Join(rows, "\n")}
}

var switchSydney = Agent{ID: "s1", Name: "sydney"}

// withFolds appends the three to a room.
func withFolds(r Room) Room {
	r = r.Append(foldReply(), switchSydney)
	r = r.Append(foldPeer(), switchSydney)
	return r.Append(foldBang(), Agent{})
}

// foldedRoom is a room holding one long reply, one long peer message and one long
// bang's output, all folded as a room folds them by default.
func foldedRoom(t *testing.T) Room {
	t.Helper()
	r := withFolds(NewRoom().SetSize(80, 300))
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
	opened := foldedRoom(t).cycleExpand()
	if !strings.Contains(roomShown(opened, 80, 300), foldTail) {
		t.Fatal("setup: ⌃E did not open the reply")
	}
	if off := opened.WithFolding(false); off.step != stepFolded || len(off.expanded) != 0 {
		t.Error("turning folding off left what ⌃E opened set")
	}
	if on := opened.WithFolding(true); on.step != stepFolded || len(on.expanded) != 0 {
		t.Error("turning folding on, while it was on, left what ⌃E opened set")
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

// With nothing folded a click has nothing to open - on a reply, a peer's message or
// a bang's output alike - and must not leave an open behind for the day folding
// comes back; ⌃E has nothing to open either and must not move the reader.
func TestAClickOnAWholeMessageWhileFoldingIsOffOpensNothing(t *testing.T) {
	r := foldedRoom(t)
	off := r.WithFolding(false)
	// Each room's own lines: a line carries the rows it was drawn in, and they differ
	// between the folded room and the whole one.
	onLines, offLines := r.said.slice(r.said.first(), r.said.len()), off.said.slice(off.said.first(), off.said.len())
	onSpans, offSpans := r.roomSpans(onLines), off.roomSpans(offLines)
	clicked := 0
	for _, l := range onLines {
		if !roomCollapsible(l.ev, r.blockWidth()) {
			continue
		}
		clicked++
		if _, ok := r.toggleLine(onSpans[l.id].first); !ok {
			t.Fatalf("setup: a click on a %v does not open it while folding is on", l.ev.Kind)
		}
		next, ok := off.toggleLine(offSpans[l.id].first)
		if ok || len(next.expanded) != 0 {
			t.Errorf("a click on a whole %v opened something (ok=%v, opens=%d)", l.ev.Kind, ok, len(next.expanded))
		}
	}
	if clicked != 3 {
		t.Fatalf("setup: %d clickable lines, want the reply, the peer message and the bang", clicked)
	}
}

func TestCtrlEWhileFoldingIsOffChangesNothingAndMovesNobody(t *testing.T) {
	off := foldedRoom(t).WithFolding(false).ScrollUp(4)
	got := off.cycleExpand()
	if got.step != stepFolded || got.tr.scroll != off.tr.scroll {
		t.Errorf("⌃E with nothing folded took step %d and moved the reader from %d to %d", got.step, off.tr.scroll, got.tr.scroll)
	}
}

// A message arriving, or a room redrawn, while folding is off is drawn whole too:
// the appended line is drawn on its own path, not the rebuild's.
func TestAMessageArrivingWhileFoldingIsOffDrawsWhole(t *testing.T) {
	r := withFolds(NewRoom().SetSize(80, 300).WithFolding(false))
	shown := roomShown(r, 80, 300)
	for _, tail := range []string{foldTail, foldPeerTail, foldBangTail} {
		if !strings.Contains(shown, tail) {
			t.Errorf("a message that arrived with folding off is folded: %q is hidden:\n%s", tail, shown)
		}
	}
	if strings.Contains(shown, foldWords) {
		t.Errorf("a pointer is drawn with folding off:\n%s", shown)
	}
	if again := roomShown(r.SetSize(90, 300), 90, 300); !strings.Contains(again, foldTail) || strings.Contains(again, foldWords) {
		t.Errorf("a resize folded a message while folding is off:\n%s", again)
	}
}

// The mark on a peer's head is for a fold the reader opened (2026-12-16); with
// nothing folded nothing is opened, so no peer line wears it.
func TestNoPeerLineWearsTheRelayMarkWhileFoldingIsOff(t *testing.T) {
	peer := foldPeer()
	peer.RelaysOthers = true
	on := NewRoom().SetSize(80, 300).Append(peer, switchSydney)
	if shown := roomShown(on, 80, 300); strings.Contains(shown, relayMark) {
		t.Fatalf("setup: a folded peer line wears the mark:\n%s", shown)
	}
	if shown := roomShown(on.cycleExpand().cycleExpand(), 80, 300); !strings.Contains(shown, relayMark) {
		t.Fatalf("setup: an opened peer line does not wear the mark:\n%s", shown)
	}
	off := NewRoom().SetSize(80, 300).WithFolding(false).Append(peer, switchSydney)
	if shown := roomShown(off, 80, 300); strings.Contains(shown, relayMark) || !strings.Contains(shown, foldPeerTail) {
		t.Errorf("with folding off the peer line wears the mark or is not whole:\n%s", shown)
	}
}

// The DM hint is whole or absent: it stays at exactly the width that holds it and
// goes one column under.
func TestTheDMHintGoesAtExactlyTheWidthThatCannotHoldIt(t *testing.T) {
	const hidden = 24
	fits := lipgloss.Width(foldPointer(hidden, expandKey, "", 1000) + replyFoldTail)
	if got := foldPointer(hidden, expandKey, replyFoldTail, fits); !strings.HasSuffix(got, openDMHint) {
		t.Errorf("the hint was dropped at width %d, which holds the whole pointer: %q", fits, got)
	}
	if got := foldPointer(hidden, expandKey, replyFoldTail, fits-1); strings.Contains(got, openDMHint) {
		t.Errorf("the hint was kept at width %d, one under the whole pointer: %q", fits-1, got)
	}
}

// The agent's cap is the one gate ⌃E and a click read: a reply the height of the
// cap has no fold to open, one row more has.
func TestAReplyIsCollapsibleExactlyPastTheRowCap(t *testing.T) {
	const w = 60
	at := core.Event{Kind: core.KindAssistantText, Text: codeBlockRenderingTo(t, roomInlineRows, w)}
	past := core.Event{Kind: core.KindAssistantText, Text: codeBlockRenderingTo(t, roomInlineRows+1, w)}
	if roomCollapsible(at, w) || !roomCollapsible(past, w) {
		t.Errorf("collapsible at the cap = %v, one past = %v; want false, true", roomCollapsible(at, w), roomCollapsible(past, w))
	}
}

func TestGroupchatFoldCommandSetsFolding(t *testing.T) {
	enter := tea.KeyMsg{Type: tea.KeyEnter}
	set := SlashPrefix + groupchatFoldCommand
	for _, c := range []struct {
		name    string
		first   string // typed first, to start from a state; "" for the default
		draft   string
		wantOff bool
		notice  string
	}{
		{"off from on", "", set + " off", true, roomFoldOff},
		{"off again", set + " off", set + " off", true, roomFoldOff},
		{"on from off", set + " off", set + " on", false, roomFoldOn},
		{"on again", "", set + " on", false, roomFoldOn},
	} {
		t.Run(c.name, func(t *testing.T) {
			a := newRoomApp(t).withSize(200, 40)
			if c.first != "" {
				a, _ = pressKey(a.withDraft(c.first), enter)
				a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
			}
			notice.Reset()
			got, _ := pressKey(a.withDraft(c.draft), enter)
			if got.room.foldOff != c.wantOff || notice.Count(c.notice) != 1 {
				t.Errorf("%q: foldOff=%v, notice reported %d times; want foldOff=%v and one report", c.draft, got.room.foldOff, notice.Count(c.notice), c.wantOff)
			}
		})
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
	if h.args != "[on|off]" || h.what != "whether long replies, peer messages and command output fold in main chat and team chats; bare flips it" {
		t.Errorf("/groupchat-fold's help reads %q %q", h.args, h.what)
	}
}
