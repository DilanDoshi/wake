package ui

// A line main chat or a team's chat sends to a working agent is not in the chat
// until claude reads it (owner's 2026-12-27 pick, the mockups' option A): until
// then it waits in a pin above that chat's box, one row per send, and it enters
// the chat where claude took it up - as a Claude Code conversation moves a queued
// message into the transcript. Before, it was drawn at once like a delivered line,
// looked the same after the agent read it, and was seeded into a conversation
// opened later next to the same line in its pin (BUG-90). queue.go, roomqueue.go.

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// chatPin is the chat in pane as drawn with its pin: what a person sees.
func chatPin(a App, pane string) string { return ansi.Strip(a.roomFor(pane).View(200, 40)) }

// pinRowsOf is the pin rows of a chat's drawn view, markers and hint included.
func pinRowsOf(a App, pane string) []string { return pinRowsIn(a, pane, 40) }

func pinRowsIn(a App, pane string, h int) []string {
	var out []string
	for _, l := range strings.Split(ansi.Strip(a.roomFor(pane).View(200, h)), "\n") {
		l = strings.TrimRight(l, " ")
		if strings.Contains(l, queuedGlyph) || strings.Contains(l, queuedHint) {
			out = append(out, l)
		}
	}
	return out
}

func readBy(a App, s string, ids map[string]string) App {
	return a.applyFrame(lifecycleFrame(s, ids[s], "started"))
}

// A line sent to a working agent is in the pin and not in the chat: claude has
// not read it.
func TestAMainChatLineToAWorkingAgentWaitsInAPinNotInTheChat(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex ship it")
	if roomSays(a, "ship it") {
		t.Errorf("the line is in main chat before claude read it:\n%s", ansi.Strip(a.room.View(200, 40)))
	}
	want := []string{queuedGlyph + " @alex ship it", queuedHintRow}
	if got := pinRowsOf(a, ""); !slices.Equal(got, want) {
		t.Errorf("the pin is %q, want %q", got, want)
	}
}

// claude's `started` moves it: the line enters the chat and leaves the pin.
func TestTheLineEntersMainChatWhenClaudeStartsIt(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@alex ship it")
	a = readBy(a, "s2", ids)
	if !roomSays(a, "@alex ship it") {
		t.Errorf("the line did not enter main chat when claude started it:\n%s", ansi.Strip(a.room.View(200, 40)))
	}
	if got := pinRowsOf(a, ""); len(got) != 0 {
		t.Errorf("the pin still draws %q after claude read the line", got)
	}
}

// The lost-`started` backstops move it too: the message's own `completed`, and
// the turn end naming it.
func TestTheBackstopsMoveALineIntoTheChatToo(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@alex first")
	a = a.applyFrame(lifecycleFrame("s2", ids["s2"], "completed"))
	if !roomSays(a, "@alex first") || len(pinRowsOf(a, "")) != 0 {
		t.Errorf("`completed` did not move the line:\n%s", chatPin(a, ""))
	}

	a, ids = roomSends(t, queueRoom(t), "@alex second")
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s2", Event: &core.Event{Kind: core.KindTurnEnd, SessionID: "s2", Answered: []string{ids["s2"]}}})
	if !roomSays(a, "@alex second") || len(pinRowsOf(a, "")) != 0 {
		t.Errorf("the turn end naming the line did not move it:\n%s", chatPin(a, ""))
	}
}

// A line taken back never reached claude, so it never enters the chat: the box
// holds it and the chat says it did not arrive. The pin empties.
func TestATakenBackLineNeverEntersTheChat(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@alex ship it")
	a, _ = recallAsked(t, a)
	a = cancelled(a, ids, "s2")
	// The box holds it as typed; the chat itself must not.
	if n := strings.Count(ansi.Strip(a.room.View(200, 40)), "@alex ship it"); n != 1 {
		t.Errorf("the line is on screen %d times, want once (the box):\n%s", n, ansi.Strip(a.room.View(200, 40)))
	}
	if !roomSays(a, "took back a message to alex") {
		t.Error("the chat was not told the line never reached alex")
	}
	if got := pinRowsOf(a, ""); len(got) != 0 {
		t.Errorf("the pin draws %q after the take-back", got)
	}
	if len(a.held) != 0 {
		t.Errorf("a freed line is still held: %+v", a.held)
	}
}

// A send to a free agent and a busy one is read by the free one at once: the line
// enters the chat once, now, and the busy one's copy has no pin row to repeat it.
func TestALineToSomeBusyAndSomeFreeAgentsIsDrawnOnce(t *testing.T) {
	a := queueRoom(t).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{
		Running: true,
		Sessions: []rpc.SessionStatus{
			{ID: "s1", Name: "sydney", State: rpc.StateIdle},
			{ID: "s2", Name: "alex", State: rpc.StateWorking},
			{ID: "s6", Name: core.ManagerName, State: rpc.StateIdle},
		},
	}})
	a, _ = roomSends(t, a, "@all hold on")
	if n := strings.Count(ansi.Strip(a.room.View(200, 40)), "@all hold on"); n != 1 {
		t.Errorf("the line is in main chat %d times, want once", n)
	}
	if got := pinRowsOf(a, ""); len(got) != 0 {
		t.Errorf("the pin repeats a line that is in the chat: %q", got)
	}
}

// A line to several agents is one pin row naming who holds it, and enters the
// chat when the first of them reads it.
func TestABroadcastIsOnePinRowNamingItsHoldersAndEntersAtTheFirstRead(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@all stop")
	want := []string{queuedGlyph + " @all stop · alex, sydney", queuedHintRow}
	if got := pinRowsOf(a, ""); !slices.Equal(got, want) {
		t.Fatalf("the pin is %q, want %q", got, want)
	}
	a = readBy(a, "s1", ids)
	if n := strings.Count(ansi.Strip(a.room.View(200, 40)), "@all stop"); n != 1 {
		t.Errorf("after the first read the line is in the chat %d times, want once", n)
	}
	if got := pinRowsOf(a, ""); len(got) != 0 {
		t.Errorf("after the first read the pin still draws %q", got)
	}
	a = readBy(a, "s2", ids)
	if n := strings.Count(ansi.Strip(a.room.View(200, 40)), "@all stop"); n != 1 {
		t.Errorf("after the second read the line is in the chat %d times, want once", n)
	}
}

// Rows come in the order sent, one per send, across agents.
func TestThePinHoldsOneRowPerSendInTheOrderSent(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex first")
	a, _ = roomSends(t, a, "@sydney second")
	a, _ = roomSends(t, a, "@alex third")
	want := []string{queuedGlyph + " @alex first", queuedGlyph + " @sydney second", queuedGlyph + " @alex third", queuedHintRow}
	if got := pinRowsOf(a, ""); !slices.Equal(got, want) {
		t.Errorf("the pin is %q, want %q", got, want)
	}
}

// Every one of them is listed, the newest always: the pin folds its oldest, as a
// conversation's does.
func TestTheChatPinFoldsItsOldestAndKeepsTheNewest(t *testing.T) {
	a := queueRoom(t)
	for i := 1; i <= maxQueuedPinRows+2; i++ {
		a, _ = roomSends(t, a, "@alex m"+string(rune('0'+i)))
	}
	got := pinRowsOf(a, "")
	if len(got) != maxQueuedPinRows+1 {
		t.Fatalf("the pin drew %d rows, want the cap %d and the hint:\n%q", len(got), maxQueuedPinRows, got)
	}
	if !strings.Contains(got[0], "+3 earlier queued") {
		t.Errorf("first row %q, want the fold of the three oldest", got[0])
	}
	if last := got[len(got)-2]; !strings.HasSuffix(last, "@alex m"+string(rune('0'+maxQueuedPinRows+2))) {
		t.Errorf("the newest row is %q, want the last line sent", last)
	}
}

// An agent that ended or parked will read nothing: its line enters the chat
// rather than wait in a pin forever.
func TestAnAgentThatEndsOrParksReleasesItsHeldLine(t *testing.T) {
	for _, state := range []string{rpc.StateEnded, rpc.StateParked} {
		a, _ := roomSends(t, queueRoom(t), "@alex ship it")
		a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{
			Running: true,
			Sessions: []rpc.SessionStatus{
				{ID: "s1", Name: "sydney", State: rpc.StateWorking},
				{ID: "s2", Name: "alex", State: state},
				{ID: "s6", Name: core.ManagerName, State: rpc.StateIdle},
			},
		}})
		a, _ = a.settle() // the batch's own step, which drops the queue of an agent that is gone
		if !roomSays(a, "@alex ship it") || len(pinRowsOf(a, "")) != 0 {
			t.Errorf("%s: the line is not in the chat, or the pin still holds it:\n%s", state, chatPin(a, ""))
		}
	}
}

// A reattach cannot say what claude read while this window was gone: the line
// enters the chat as sent, as the written queue is forgotten.
func TestAReattachReleasesHeldLines(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex ship it")
	a = a.forgetInflight()
	if !roomSays(a, "@alex ship it") || len(pinRowsOf(a, "")) != 0 {
		t.Errorf("a reattach left the line held:\n%s", chatPin(a, ""))
	}
}

// ⌃] hurries what main chat sent: the line is being sent now, so it enters the
// chat then, not after claude reads the new message.
func TestAHurriedLineEntersTheChat(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@alex first")
	a, cmd := hit(t, a, tea.KeyCtrlCloseBracket)
	batchFrames(t, a, cmd)
	m, c := a.Update(streamMsg{gen: a.gen, batch: batch{frames: []rpc.Frame{lifecycleFrame("s2", ids["s2"], "cancelled")}}})
	a = m.(App)
	batchFrames(t, a, c)
	if !roomSays(a, "@alex first") {
		t.Errorf("the hurried line is not in main chat:\n%s", chatPin(a, ""))
	}
	if got := pinRowsOf(a, ""); len(got) != 0 {
		t.Errorf("the pin still draws %q for a line sent now", got)
	}
}

// ⌃] with a draft sends the draft now: its own line is in the chat at once.
func TestASendNowLineIsInTheChatAtOnce(t *testing.T) {
	a, _ := hit(t, queueRoom(t).withDraft("@alex now"), tea.KeyCtrlCloseBracket)
	if !roomSays(a, "@alex now") {
		t.Errorf("a send-now line is not in main chat:\n%s", chatPin(a, ""))
	}
}

// A /rename to a busy agent is held, not written: it is not at claude to be read,
// so its line is drawn at once and there is no pin row for it.
func TestARenameHeldForABusyAgentIsDrawnAtOnce(t *testing.T) {
	a, _ := hit(t, queueRoom(t).withDraft("@alex /rename bob"), tea.KeyEnter) // nothing is written: it is held
	if !roomSays(a, "@alex /rename bob") {
		t.Errorf("a held /rename is not in main chat:\n%s", chatPin(a, ""))
	}
	if got := pinRowsOf(a, ""); len(got) != 0 {
		t.Errorf("a held /rename drew the pin rows %q", got)
	}
}

// A conversation opened after main chat queued a line to that agent is not seeded
// with the line: claude has not read it, and the pin shows it (BUG-90).
func TestAConversationOpenedLaterIsNotSeededWithAnUnreadLine(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex ship it")
	for _, ev := range a.room.turnsFor("s2") {
		if strings.Contains(ev.Text, "ship it") {
			t.Fatalf("the seed holds the unread line %+v", ev)
		}
	}
	a = a.WithOpenDM("s2", "alex")
	d := a.dmFor("s2")
	if n := strings.Count(stripANSI(d.View(100, 40)), "ship it"); n != 1 {
		t.Errorf("alex's conversation draws the line %d times, want once (its pin row):\n%s", n, stripANSI(d.View(100, 40)))
	}
}

// A line read after the conversation opened is in the transcript once.
func TestALineReadAfterTheConversationOpenedIsInItsTranscriptOnce(t *testing.T) {
	a := queueRoom(t).WithOpenDM("s2", "alex")
	a, ids := roomSends(t, a.refocus(""), "@alex ship it")
	a = readBy(a, "s2", ids)
	if n := strings.Count(stripANSI(a.dmFor("s2").View(100, 40)), "ship it"); n != 1 {
		t.Errorf("alex's conversation draws the line %d times, want once", n)
	}
}

// A team chat's pin is its own: a plain line typed there waits in that chat's pin,
// naming the members that hold it, and enters every chat when one of them reads it.
func TestATeamChatsPlainLineWaitsInItsPinNamingTheHolders(t *testing.T) {
	sessions := channelSessions()
	sessions[0].State = rpc.StateWorking
	sessions[1].State = rpc.StateWorking
	a := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(sessions...))
	a = a.openInNewPane(teamChatID("backend"), "backend")
	a, ids := roomSends(t, a, "stand down")

	chat := teamChatID("backend")
	want := []string{queuedGlyph + " stand down · sydney, thea", queuedHintRow}
	if got := pinRowsOf(a, chat); !slices.Equal(got, want) {
		t.Fatalf("the team chat's pin is %q, want %q", got, want)
	}
	if got := pinRowsOf(a, ""); len(got) != 0 {
		t.Errorf("main chat's pin draws %q for a line typed in the team chat", got)
	}
	if ansi.Strip(a.roomAt(chat).View(200, 40)) != "" && strings.Contains(ansi.Strip(a.roomAt(chat).View(200, 40)), "stand down") {
		t.Error("the line is in the team chat before claude read it")
	}
	a = readBy(a, "s1", ids)
	if !strings.Contains(ansi.Strip(a.roomAt(chat).View(200, 40)), "stand down") {
		t.Error("the line did not enter the team chat when sydney read it")
	}
	if !roomSays(a, "@backend stand down") {
		t.Error("the line did not enter main chat, headed with the team, when sydney read it")
	}
	if got := pinRowsOf(a, chat); len(got) != 0 {
		t.Errorf("the team chat's pin still draws %q", got)
	}
}

// The pin costs the chat's pane its rows exactly: rows counted for the chrome are
// the rows drawn, and the pane stays inside its height.
func TestTheChatPinsRowsAreCountedForTheChrome(t *testing.T) {
	for _, h := range []int{14, 20, 40} {
		a := queueRoom(t).withSize(200, h)
		for i := 1; i <= maxQueuedPinRows+2; i++ {
			a, _ = roomSends(t, a, "@alex m"+string(rune('0'+i)))
			r := a.roomFor("").laidOut(200, h)
			if got := len(pinRowsIn(a, "", h)); got != r.queuedRows() {
				t.Errorf("h=%d n=%d: queuedRows %d, the pin drew %d", h, i, r.queuedRows(), got)
			}
			if rows := strings.Count(r.View(200, h), "\n") + 1; rows > h {
				t.Errorf("h=%d n=%d: the chat drew %d rows", h, i, rows)
			}
		}
	}
}

// A conversation's ↑ takes back its own agent's copy of a broadcast; the other
// agent still holds hers, so the line stays held and enters the chat when she
// reads it - never lost (the code review's finding).
func TestAConversationsTakeBackLeavesAnotherHoldersLineHeld(t *testing.T) {
	a := queueRoom(t).WithOpenDM("s2", "alex")
	a, ids := roomSends(t, a.refocus(""), "@all stop")
	a = a.refocus("s2")
	a, cmd := hit(t, a, tea.KeyUp)
	sentFrames(t, a, cmd)
	a = cancelled(a, ids, "s2")
	if roomSays(a, "@all stop") {
		t.Fatalf("the line is in main chat before sydney read it:\n%s", chatPin(a, ""))
	}
	if got := pinRowsOf(a, ""); len(got) == 0 {
		t.Fatalf("the hold went with alex's copy while sydney still holds hers:\n%s", chatPin(a, ""))
	}
	a = readBy(a, "s1", ids)
	if n := strings.Count(ansi.Strip(a.room.View(200, 40)), "@all stop"); n != 1 {
		t.Errorf("after sydney read it the line is in main chat %d times, want once", n)
	}
}

// ⌃] with a draft sends the draft now and hurries the lines the agent still held:
// they enter the chat first, in the order sent, as claude is given them.
func TestAHurriedDraftIsDrawnAfterTheHeldLinesItRecalls(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex first")
	a, _ = hit(t, a.withDraft("@alex second"), tea.KeyCtrlCloseBracket)
	view := ansi.Strip(a.room.View(200, 40))
	i, j := strings.Index(view, "@alex first"), strings.Index(view, "@alex second")
	if i < 0 || j < 0 || i > j {
		t.Errorf("main chat reads second before first (or lacks one), as claude is given first then second:\n%s", view)
	}
}

// A send is told from older ones with the same words by the copies it made, not by
// guessing: when it queued nothing (it reached only free agents) there is nothing to
// hold, however many older copies of the same words wait.
func TestASendThatQueuedNothingIsNotMistakenForAnOlderLineWithTheSameWords(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@all stop")
	since := a.queueSeq
	if _, _, ok := a.waitingSend("", since, 2); ok {
		t.Error("a send that queued no copy was matched to an older line with the same words")
	}
}

// A gap means frames, perhaps a `started`, were lost: the held lines enter the chat
// rather than wait for a lifecycle that will not come.
func TestAGapReleasesHeldLines(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex ship it")
	a = a.notedGap(3)
	if !roomSays(a, "@alex ship it") || len(pinRowsOf(a, "")) != 0 {
		t.Errorf("a gap left the line held:\n%s", chatPin(a, ""))
	}
}

// A chat narrowed to one agent draws that agent's thread and no other, and its pin
// is no exception: a line held for someone else is not shown beside it.
func TestANarrowedChatsPinShowsOnlyItsOwnThreadsLines(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex for alex")
	a, _ = roomSends(t, a, "@sydney for sydney")
	narrowed := chatPin(a.withDraft("@alex "), "")
	if !strings.Contains(narrowed, "for alex") {
		t.Errorf("the chat narrowed to @alex lost alex's own pinned line:\n%s", narrowed)
	}
	if strings.Contains(narrowed, "for sydney") {
		t.Errorf("the chat narrowed to @alex pins a line that is sydney's thread:\n%s", narrowed)
	}
}

// A pane too short to spare rows gives its pin none, so the pin never makes a pane
// taller than the same pane without it: a frame one row too tall scrolls the alt
// screen away on every draw. Asserts queuedPinMinPane for the conversation and for
// a chat, at every depth.
func TestNoPaneDrawsTallerBecauseOfItsPin(t *testing.T) {
	rows := func(s string) int { return strings.Count(s, "\n") + 1 }
	for h := 5; h <= 40; h++ {
		baseDM, baseChat := rows(queueN(t, 0, 100, h).dmFor("s1").View(100, h)), rows(queueRoom(t).withSize(200, h).roomFor("").View(200, h))
		chat := queueRoom(t).withSize(200, h)
		for n := 1; n <= maxQueuedPinRows+2; n++ {
			if got, limit := rows(queueN(t, n, 100, h).dmFor("s1").View(100, h)), max(h, baseDM); got > limit {
				t.Errorf("conversation h=%d n=%d: %d rows, want at most %d", h, n, got, limit)
			}
			chat, _ = roomSends(t, chat, "@alex m"+string(rune('0'+n)))
			if got, limit := rows(chat.roomFor("").View(200, h)), max(h, baseChat); got > limit {
				t.Errorf("chat h=%d n=%d: %d rows, want at most %d", h, n, got, limit)
			}
		}
	}
}

// A team chat that closes with a line still held lets it go to the chats that
// remain: nothing would show it pending, and ↑ in main chat does not take it back.
func TestAClosedTeamChatsHeldLineEntersTheChatsThatRemain(t *testing.T) {
	sessions := channelSessions()
	sessions[0].State = rpc.StateWorking
	sessions[1].State = rpc.StateWorking
	a := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(sessions...))
	a = a.openInNewPane(teamChatID("backend"), "backend")
	a, _ = roomSends(t, a, "stand down")
	a = a.closeChat(teamChatID("backend"))
	if !roomSays(a, "@backend stand down") {
		t.Errorf("the closed chat's line is in no chat:\n%s", chatPin(a, ""))
	}
	if len(a.held) != 0 {
		t.Errorf("a closed chat's line is still held: %+v", a.held)
	}
}

// Lines released together enter the chat in the order they were sent, whichever
// order the agents' queues are walked in.
func TestHeldLinesAreReleasedInTheOrderSent(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex first")
	a, _ = roomSends(t, a, "@sydney second")
	for range 40 { // a map's order is random, so one try proves little
		view := ansi.Strip(a.forgetInflight().room.View(200, 40))
		if i, j := strings.Index(view, "@alex first"), strings.Index(view, "@sydney second"); i < 0 || j < 0 || i > j {
			t.Fatalf("the lines entered main chat out of order:\n%s", view)
		}
	}
}

// A send-now takes back messages, not commands: a command claude still holds keeps
// its line in the pin.
func TestASendNowLeavesAHeldCommandsLineInThePin(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex /compact")
	a, _ = hit(t, a.withDraft("@alex hello"), tea.KeyCtrlCloseBracket)
	if got := pinRowsOf(a, ""); !slices.Contains(got, queuedGlyph+" @alex /compact") {
		t.Errorf("the pin is %q after a send-now: the queued /compact lost its row", got)
	}
}

// A line drawn at once - a held /rename, a send-now - is not seeded into a
// conversation opened while its pin row shows it: it would be drawn twice.
func TestAConversationIsNotSeededWithALineItsPinShows(t *testing.T) {
	a, _ := hit(t, queueRoom(t).withDraft("@alex /rename bob"), tea.KeyEnter) // held, not written
	a, _ = hit(t, a.withDraft("@alex now"), tea.KeyCtrlCloseBracket)          // pinned until claude starts it
	for _, ev := range a.roomSeedFor("s2") {
		if strings.Contains(ev.Text, "rename bob") || strings.Contains(ev.Text, "now") {
			t.Errorf("the seed holds %q, which alex's pin shows", ev.Text)
		}
	}
	if len(a.queued["s2"]) != 2 {
		t.Fatalf("precondition: alex's queue is %+v, want the rename and the send-now", a.queued["s2"])
	}
}

// A message cancelled with no take-back asking is gone without an answer: its line
// enters the chat as sent.
func TestAMessageCancelledUnaskedDrawsItsLine(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@alex ship it")
	a = a.applyFrame(lifecycleFrame("s2", ids["s2"], "cancelled"))
	if !roomSays(a, "@alex ship it") || len(pinRowsOf(a, "")) != 0 {
		t.Errorf("a cancel nobody asked for left the line held:\n%s", chatPin(a, ""))
	}
}

// A chat in a channel pins the line typed in it to someone outside the channel, as
// it draws it: an operator's own line always shows in the channel it was typed in.
func TestAChannelsPinShowsALineTypedInItToSomeoneOutsideIt(t *testing.T) {
	sessions := channelSessions()
	sessions[3].State = rpc.StateWorking // iris, on no team
	a := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(sessions...)).selectChannel("backend")
	a, _ = roomSends(t, a, "@iris hello")
	if got := pinRowsOf(a, ""); !slices.Contains(got, queuedGlyph+" @iris hello") {
		t.Errorf("the backend channel's pin is %q, want the line typed in it", got)
	}
}

// A menu pick is written to the daemon untracked - no stamped message, nothing queued,
// no lifecycle - so there is no queued state for a hold to key on: a pick to a working
// agent is drawn in main chat at once, once, through echoInRooms as before, with no pin
// row. (Routing a pick through the queue is a separate change.)
func TestAMenuPickToAWorkingAgentIsDrawnOnceAtOnceWithNoPinRow(t *testing.T) {
	a := modelMenuApp(t, 140, 44)
	a = modelMenuWith(a,
		rpc.SessionStatus{ID: "s1", Name: "maya", State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s2", Name: "quinn", State: rpc.StateWorking, Model: "claude-sonnet-5-6", ConfirmedModel: "Sonnet 5.6 (default)"},
		rpc.SessionStatus{ID: "s3", Name: "rhea", State: rpc.StateIdle})
	m, _ := typeAndSubmit(a, "@quinn "+SlashPrefix+modelCommand)
	got := m.(App)
	if !got.picker.Open() {
		t.Fatal("the menu did not open")
	}
	got, _ = pressKey(got, kmsg(tea.KeyUp))
	after, cmd := pressKey(got, kmsg(tea.KeyEnter))
	if f := sentFrame(t, after, cmd); f.SessionID != "s2" || !strings.HasPrefix(f.Text, "/model ") {
		t.Fatalf("↵ wrote %q to %q, want a /model to quinn", f.Text, f.SessionID)
	}
	view := strings.Join(modelMenuRows(after), "\n")
	if n := strings.Count(view, "@quinn /model claude-"); n != 1 {
		t.Errorf("the pick is in main chat %d times, want once:\n%s", n, view)
	}
	if got := pinRowsOf(after, ""); len(got) != 0 {
		t.Errorf("a pick drew the pin rows %q", got)
	}
}
