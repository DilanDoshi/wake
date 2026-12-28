package ui

// ↑ and ⌃] in a group chat - main chat or a team's - over what that window sent
// to working agents. Main chat holds the keys as "" and a team chat as team:<name>,
// neither an agent's id, so the take-back that asks claude for a conversation's
// queue never ran there: ↑ walked the prompt history instead and handed the last
// line back as a draft while claude still ran the original. recall.go.

import (
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// queueRoom is main chat with sydney (s1) and alex (s2) working and the manager
// idle, so a room send to either queues at claude.
func queueRoom(t *testing.T) App {
	t.Helper()
	return newRoomApp(t).withSize(200, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{
		Running: true,
		Sessions: []rpc.SessionStatus{
			{ID: "s1", Name: "sydney", State: rpc.StateWorking},
			{ID: "s2", Name: "alex", State: rpc.StateWorking},
			{ID: "s6", Name: core.ManagerName, State: rpc.StateIdle},
		},
	}})
}

// roomSends types draft into the focused chat, presses ↵ and returns the id each
// session's copy was stamped with.
func roomSends(t *testing.T, a App, draft string) (App, map[string]string) {
	t.Helper()
	a, cmd := hit(t, a.withDraft(draft), tea.KeyEnter)
	ids := map[string]string{}
	for _, f := range sentFrames(t, a, cmd) {
		if f.Kind == rpc.FrameSend {
			ids[f.SessionID] = f.MessageID
		}
	}
	return a, ids
}

// recallAsked is ↑ in the focused chat and the message ids it asks claude for.
func recallAsked(t *testing.T, a App) (App, []string) {
	t.Helper()
	a, cmd := hit(t, a, tea.KeyUp)
	if cmd == nil {
		return a, nil
	}
	return a, recallsOf(batchFrames(t, a, cmd))
}

func cancelled(a App, ids map[string]string, sessions ...string) App {
	for _, s := range sessions {
		a = a.applyFrame(lifecycleFrame(s, ids[s], "cancelled"))
	}
	return a
}

// ↑ in main chat asks claude for the line the room sent a working agent; once
// claude gives it back it is in the box as typed, mention and all, no longer
// pinned at the agent, and the room says it never reached alex.
func TestUpInMainChatTakesBackWhatTheRoomSentToAWorkingAgent(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@alex ship it")
	a, asked := recallAsked(t, a)
	if !slices.Equal(asked, []string{ids["s2"]}) {
		t.Fatalf("↑ in main chat recalled %v, want alex's copy %v", asked, ids["s2"])
	}
	a = cancelled(a, ids, "s2")
	if got := a.composer().Value(); got != "@alex ship it" {
		t.Errorf("the box holds %q, want the line as it was typed", got)
	}
	if len(a.queued["s2"]) != 0 || len(a.recalls) != 0 {
		t.Errorf("queued %v, recalls %v: a taken-back line is still pinned or a recall is still out", a.queued["s2"], a.recalls)
	}
	if !roomSays(a, "took back a message to alex") {
		t.Error("the room was not told the line never reached alex")
	}
}

// A broadcast waits at every working target. ↑ asks each, and nothing returns
// until all have answered; then the line comes back once, not once per agent.
func TestUpInMainChatReturnsABroadcastOnceNotOncePerAgent(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@all stop")
	if len(ids) != 2 {
		t.Fatalf("@all reached %v, want both working agents", ids)
	}
	a, asked := recallAsked(t, a)
	if len(asked) != 2 {
		t.Fatalf("↑ recalled %v, want both copies", asked)
	}
	a = cancelled(a, ids, "s1")
	if got := a.composer().Value(); got != "" {
		t.Errorf("the box holds %q before every agent has answered", got)
	}
	a = cancelled(a, ids, "s2")
	if got := a.composer().Value(); got != "@all stop" {
		t.Errorf("the box holds %q, want the broadcast once", got)
	}
}

// Lines come back in the order they were sent, however claude answers and
// whichever agent holds them.
func TestUpInMainChatReturnsLinesOldestFirst(t *testing.T) {
	a, first := roomSends(t, queueRoom(t), "@alex first")
	a, second := roomSends(t, a, "@sydney second")
	a, asked := recallAsked(t, a)
	if len(asked) != 2 {
		t.Fatalf("↑ recalled %v, want both lines", asked)
	}
	a = cancelled(cancelled(a, second, "s1"), first, "s2")
	if got := a.composer().Value(); got != "@alex first\n@sydney second" {
		t.Errorf("the box holds %q, want the lines in the order sent", got)
	}
}

// A copy claude read before the take-back reached it stays sent and the notice
// names who read it; the copy it gave back still returns.
func TestAMainChatTakeBackClaudeWasTooLateForNamesWhoReadIt(t *testing.T) {
	notice.Reset()
	a, ids := roomSends(t, queueRoom(t), "@all stop")
	a, _ = recallAsked(t, a)
	a = a.applyFrame(lifecycleFrame("s1", ids["s1"], "started"))
	a = cancelled(a, ids, "s2")
	if n, ok := notice.Latest(); !ok || !strings.Contains(n.String(), "sydney") {
		t.Errorf("latest notice %q, want it to say sydney had already read the line", n.String())
	}
	if got := a.composer().Value(); got != "@all stop" {
		t.Errorf("the box holds %q, want the line claude gave back", got)
	}
	if len(a.recalls) != 0 || len(a.queued["s1"]) != 0 {
		t.Errorf("recalls %v, queued %v: the take-back did not finish", a.recalls, a.queued["s1"])
	}
}

// One notice names every agent that read the line first, and says so even when
// nothing came back to the box.
func TestAMainChatTakeBackSaysOnceWhichAgentsReadFirst(t *testing.T) {
	notice.Reset()
	a, ids := roomSends(t, queueRoom(t), "@all stop")
	a, _ = recallAsked(t, a)
	a = a.applyFrame(lifecycleFrame("s1", ids["s1"], "started")).applyFrame(lifecycleFrame("s2", ids["s2"], "started"))
	n, ok := notice.Latest()
	if !ok || !strings.Contains(n.String(), "sydney") || !strings.Contains(n.String(), "alex") {
		t.Errorf("latest notice %q, want one naming sydney and alex", n.String())
	}
	if got := a.composer().Value(); got != "" || len(a.recalls) != 0 {
		t.Errorf("the box holds %q, recalls %v: nothing came back and nothing should wait", got, a.recalls)
	}
}

// A refusal of the cancel is an answer too: claude gave nothing back, and a recall
// left waiting would hold ↑ in every group chat.
func TestAnErrorReceiptAnswersAMainChatTakeBack(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@alex first")
	a, cmd := hit(t, a, tea.KeyUp)
	frames := sentFrames(t, a, cmd)
	if len(frames) != 1 || frames[0].Kind != rpc.FrameRecall {
		t.Fatalf("↑ wrote %+v, want one recall", frames)
	}
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s2", Event: &core.Event{
		Kind: core.KindControlReceipt, SessionID: "s2", RequestID: frames[0].RequestID,
		Control: &core.ControlResult{Error: "no such message"},
	}})
	if len(a.recalls) != 0 || len(a.queued["s2"]) != 0 {
		t.Errorf("recalls %v, queued %v: the refused cancel left the take-back waiting", a.recalls, a.queued["s2"])
	}
	if _, asked := recallAsked(t, a); len(asked) != 0 {
		t.Errorf("↑ recalled %v after the refusal, want the prompt history", asked)
	}
	_ = ids
}

// A plain line is routed by the chat it is typed in, so it must come back to that
// chat's box: in another's it would reach someone else. ↑ takes back what was
// typed in the chat pressed and leaves the other chats' lines queued.
func TestUpTakesBackOnlyWhatWasTypedInTheChatPressed(t *testing.T) {
	sessions := channelSessions()
	sessions[0].State, sessions[1].State = rpc.StateWorking, rpc.StateWorking
	a := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(sessions...))
	a = a.openInNewPane(teamChatID("backend"), "backend")
	a, _ = roomSends(t, a, "ship it") // typed in the team chat
	a = a.refocus("")
	if _, asked := recallAsked(t, a); len(asked) != 0 {
		t.Errorf("↑ in main chat recalled %v, a line typed in the backend chat", asked)
	}
	if got := a.composer().Value(); strings.Contains(got, "ship it") && a.focus == "" && a.roomAt("").Composer().Value() != got {
		t.Errorf("main chat's box holds %q", got)
	}
	a, asked := recallAsked(t, a.refocus(teamChatID("backend")))
	if len(asked) != 2 {
		t.Errorf("↑ in the backend chat recalled %v, want both copies", asked)
	}
}

// One agent can hold a line from main chat and one from a team's chat. ↑ in main
// chat asks for its own only: the other would come back in the wrong box.
func TestUpTakesBackOnlyTheChatPressedFromAnAgentHoldingBoth(t *testing.T) {
	sessions := channelSessions()
	sessions[0].State = rpc.StateWorking
	a := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(sessions...))
	a, fromMain := roomSends(t, a, "@sydney from main chat")
	a = a.openInNewPane(teamChatID("backend"), "backend")
	a, _ = roomSends(t, a, "@sydney from the backend chat")
	a, asked := recallAsked(t, a.refocus(""))
	if !slices.Equal(asked, []string{fromMain["s1"]}) {
		t.Fatalf("↑ in main chat recalled %v, want only main chat's line %v", asked, fromMain["s1"])
	}
	if q := a.queued["s1"]; len(q) != 2 || q[0].recallID == "" || q[1].recallID != "" {
		t.Errorf("queued = %+v, want main chat's line asked back and the backend chat's left", q)
	}
}

// And a line typed in main chat is not taken back from a team's chat, nor hurried by it.
func TestUpInATeamChatLeavesMainChatsLinesQueued(t *testing.T) {
	sessions := channelSessions()
	sessions[0].State = rpc.StateWorking
	a := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(sessions...))
	a, _ = roomSends(t, a, "@sydney from main chat")
	a = a.openInNewPane(teamChatID("backend"), "backend")
	if _, asked := recallAsked(t, a); len(asked) != 0 {
		t.Errorf("↑ in the backend chat recalled %v, a line typed in main chat", asked)
	}
	if _, cmd := hit(t, a, tea.KeyCtrlCloseBracket); cmd != nil {
		t.Error("⌃] in the backend chat with an empty box wrote something about main chat's line")
	}
}

// What comes back is the words as typed, and the target line that says where ↵ would
// send them is read again with them.
func TestATakenBackLineReadsItsTargetAgain(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@alex ship it")
	a, _ = recallAsked(t, a)
	a = cancelled(a, ids, "s2")
	if got := a.roomAt("").Composer().Target(); got != "→ @alex · direct" {
		t.Errorf("the target line reads %q after the take-back, want → @alex · direct", got)
	}
}

// A line hurried from a team chat is still that chat's, so ↑ there can take it back
// if claude has not read it yet.
func TestAHurriedLineStaysTheChatItWasTypedIn(t *testing.T) {
	sessions := channelSessions()
	sessions[0].State = rpc.StateWorking
	a := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(sessions...))
	a = a.openInNewPane(teamChatID("backend"), "backend")
	a, ids := roomSends(t, a, "@sydney first")
	a, cmd := hit(t, a, tea.KeyCtrlCloseBracket)
	if got := recallsOf(batchFrames(t, a, cmd)); !slices.Equal(got, []string{ids["s1"]}) {
		t.Fatalf("⌃] recalled %v, want sydney's copy", got)
	}
	m, c := a.Update(streamMsg{gen: a.gen, batch: batch{frames: []rpc.Frame{lifecycleFrame("s1", ids["s1"], "cancelled")}}})
	a = m.(App)
	batchFrames(t, a, c)
	if q := a.queued["s1"]; len(q) != 1 || !q[0].fromRoom || q[0].pane != teamChatID("backend") {
		t.Errorf("queued = %+v, want the line sent now still the backend chat's", q)
	}
}

// A broadcast hurried by ⌃] is written again under a fresh uuid per agent. Taken
// back before claude starts those, it still comes back once.
func TestAHurriedBroadcastTakenBackReturnsOnce(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@all stop")
	a, cmd := hit(t, a, tea.KeyCtrlCloseBracket)
	if got := recallsOf(batchFrames(t, a, cmd)); len(got) != 2 {
		t.Fatalf("⌃] recalled %v, want both copies", got)
	}
	now := map[string]string{}
	for _, s := range []string{"s1", "s2"} {
		m, c := a.Update(streamMsg{gen: a.gen, batch: batch{frames: []rpc.Frame{lifecycleFrame(s, ids[s], "cancelled")}}})
		a = m.(App)
		for _, f := range batchFrames(t, a, c) {
			if f.Kind == rpc.FrameSend {
				now[f.SessionID] = f.MessageID
			}
		}
	}
	if len(now) != 2 {
		t.Fatalf("the hurry wrote %v, want one send-now per agent", now)
	}
	a, asked := recallAsked(t, a)
	if len(asked) != 2 {
		t.Fatalf("↑ recalled %v, want both hurried copies", asked)
	}
	a = cancelled(a, now, "s1", "s2")
	if got := a.composer().Value(); got != "@all stop" {
		t.Errorf("the box holds %q, want the broadcast once", got)
	}
}

// What ⌃] sends again is still the room's send: each copy keeps the send its
// original carried, so a restore draws one broadcast and not a turn nobody vouches
// for ("sender unknown"), however far apart the agents answered.
func TestAHurriedBroadcastIsResentUnderItsOwnSend(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@all stop")
	a, cmd := hit(t, a, tea.KeyCtrlCloseBracket)
	if got := recallsOf(batchFrames(t, a, cmd)); len(got) != 2 {
		t.Fatalf("⌃] recalled %v, want both copies", got)
	}
	sent := map[string]string{}
	for _, s := range []string{"s1", "s2"} {
		m, c := a.Update(streamMsg{gen: a.gen, batch: batch{frames: []rpc.Frame{lifecycleFrame(s, ids[s], "cancelled")}}})
		a = m.(App)
		for _, f := range batchFrames(t, a, c) {
			if f.Kind == rpc.FrameSend {
				sent[f.SessionID] = f.MessageID
			}
		}
	}
	for _, s := range []string{"s1", "s2"} {
		was, _, wasRoom := roomSendOf(ids[s])
		now, _, nowRoom := roomSendOf(sent[s])
		if !wasRoom || !nowRoom || was != now {
			t.Errorf("%s: the resend %q is not the original's send %q", s, sent[s], ids[s])
		}
	}
}

// Two room messages joined are two sends and one new message: no send is its own.
func TestAHurriedPairOfRoomMessagesIsResentUnmarked(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex first")
	a, _ = roomSends(t, a, "@alex second")
	a, cmd := hit(t, a, tea.KeyCtrlCloseBracket)
	asked := recallsOf(batchFrames(t, a, cmd))
	if len(asked) != 2 {
		t.Fatalf("⌃] recalled %v, want both messages", asked)
	}
	var sent []rpc.Frame
	for _, id := range asked {
		m, c := a.Update(streamMsg{gen: a.gen, batch: batch{frames: []rpc.Frame{lifecycleFrame("s2", id, "cancelled")}}})
		a = m.(App)
		for _, f := range batchFrames(t, a, c) {
			if f.Kind == rpc.FrameSend {
				sent = append(sent, f)
			}
		}
	}
	if len(sent) != 1 || sent[0].Text != "first\nsecond" {
		t.Fatalf("⌃] wrote %+v, want one message carrying both", sent)
	}
	if _, _, room := roomSendOf(sent[0].MessageID); room {
		t.Errorf("the resend %q carries one of the two sends' marks", sent[0].MessageID)
	}
}

// While claude is still being asked for the line - by a hurry or a conversation's
// take-back - ↑ in a chat waits. The line is at claude, so the prompt history must
// not draw it as if it had come back.
func TestUpInMainChatWaitsWhileAnotherRecallHoldsTheLine(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex first")
	a, cmd := hit(t, a, tea.KeyCtrlCloseBracket)
	batchFrames(t, a, cmd)
	if a, asked := recallAsked(t, a); len(asked) != 0 || a.composer().Value() != "" {
		t.Errorf("↑ recalled %v and drew %q while the hurry's recall was out", asked, a.composer().Value())
	}

	a = queueRoom(t).WithOpenDM("s2", "alex")
	a, _ = sendTo(t, a, "from the conversation")
	a, cmd = hit(t, a, tea.KeyUp)
	sentFrames(t, a, cmd)
	a, _ = roomSends(t, a.refocus(""), "@alex from main chat")
	a, asked := recallAsked(t, a)
	if len(asked) != 0 || a.composer().Value() != "" {
		t.Errorf("↑ recalled %v and drew %q while the conversation's take-back held alex", asked, a.composer().Value())
	}
	if r := a.recalls["s2"]; r.chat {
		t.Error("the conversation's take-back was overwritten by a chat's")
	}
}

// A conversation's take-back and a chat's can be out together, for different
// agents: each returns to its own box, and neither waits on the other.
func TestAConversationsTakeBackAndAChatsReturnToTheirOwnBoxes(t *testing.T) {
	a := queueRoom(t).WithOpenDM("s2", "alex")
	a, sent := sendTo(t, a, "from alex's conversation")
	a, cmd := hit(t, a, tea.KeyUp)
	if got := recallsOf(sentFrames(t, a, cmd)); !slices.Equal(got, []string{sent.MessageID}) {
		t.Fatalf("↑ in the conversation recalled %v", got)
	}
	a, ids := roomSends(t, a.refocus(""), "@sydney from main chat")
	a, asked := recallAsked(t, a)
	if !slices.Equal(asked, []string{ids["s1"]}) {
		t.Fatalf("↑ in main chat recalled %v, want only sydney's copy", asked)
	}
	a = cancelled(a, ids, "s1").applyFrame(lifecycleFrame("s2", sent.MessageID, "cancelled"))
	if got := a.roomAt("").Composer().Value(); got != "@sydney from main chat" {
		t.Errorf("main chat's box holds %q", got)
	}
	if got := a.dms["s2"].Composer().Value(); got != "from alex's conversation" {
		t.Errorf("alex's conversation box holds %q", got)
	}
}

// A conversation's take-back says nothing about being late: its pin moving into the
// transcript is the answer.
func TestAConversationsTakeBackTooLateRaisesNoNotice(t *testing.T) {
	notice.Reset()
	a, ids := queuedTwo(t)
	a, _ = hit(t, a, tea.KeyUp)
	_ = a.applyFrame(lifecycleFrame("s1", ids[0], "started"))
	if n, ok := notice.Latest(); ok && strings.Contains(n.String(), "too late") {
		t.Errorf("a conversation's take-back raised %q", n.String())
	}
}

// ⌃] in a chat hurries an agent for a line typed in that chat. An agent holding only
// what was typed in its conversation is left alone.
func TestCtrlCloseBracketInMainChatLeavesAConversationsQueueAlone(t *testing.T) {
	a, _ := sendTo(t, queueRoom(t).WithOpenDM("s1", "sydney"), "from the conversation")
	if _, cmd := hit(t, a.refocus(""), tea.KeyCtrlCloseBracket); cmd != nil {
		t.Error("⌃] in main chat wrote something about a line typed in sydney's conversation")
	}
}

// An agent that parks before it answers, in a team's chat: what the rest gave back
// returns to that chat's box, not to main chat's.
func TestATeamChatTakeBackSurvivesAnAgentParking(t *testing.T) {
	sessions := channelSessions()
	sessions[0].State, sessions[1].State = rpc.StateWorking, rpc.StateWorking
	a := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(sessions...))
	a = a.openInNewPane(teamChatID("backend"), "backend")
	a, ids := roomSends(t, a, "ship it")
	a, asked := recallAsked(t, a)
	if len(asked) != 2 {
		t.Fatalf("↑ recalled %v, want both copies", asked)
	}
	a = cancelled(a, ids, "s2")
	sessions[0].State = rpc.StateParked
	a, _ = a.applyStatus(channelReport(sessions...)).flushQueued()
	if got := a.roomAt(teamChatID("backend")).Composer().Value(); got != "ship it" || len(a.recalls) != 0 {
		t.Errorf("the team chat's box holds %q, recalls %v, want the line returned there", got, a.recalls)
	}
}

// What came back with an image returns with the image attached, its chip set apart
// from the words.
func TestAMainChatTakeBackReturnsAnImageWithItsWords(t *testing.T) {
	a := queueRoom(t)
	a = a.withComposer(a.composer().Attach(core.ImageBlock{MediaType: "image/png", Data: "iVBORw0KGgo="}))
	a, ids := roomSends(t, a, "@alex look")
	a, _ = recallAsked(t, a)
	a = cancelled(a, ids, "s2")
	got := a.composer()
	if !strings.HasPrefix(got.Value(), "@alex look [Image #") || len(got.Images()) != 1 {
		t.Errorf("the box holds %q with %d images, want the words, a space and the chip, one image attached", got.Value(), len(got.Images()))
	}
}

// Who is asked, and which records the room keeps, follow the agents' order, not the
// order a map happens to give.
func TestAMainChatTakeBackAsksAndRecordsInAgentOrder(t *testing.T) {
	for i := 0; i < 12; i++ {
		a, ids := roomSends(t, queueRoom(t), "@all stop")
		a, asked := recallAsked(t, a)
		if want := []string{ids["s1"], ids["s2"]}; !slices.Equal(asked, want) {
			t.Fatalf("↑ asked %v, want %v", asked, want)
		}
		a = cancelled(cancelled(a, ids, "s2"), ids, "s1")
		view := stripANSI(a.room.View(200, 40))
		if s, x := strings.Index(view, "took back a message to sydney"), strings.Index(view, "took back a message to alex"); s < 0 || x < s {
			t.Fatalf("the room records alex before sydney, or not both:\n%s", view)
		}
	}
}

// A chat closed before claude answers puts every line that came back in the
// notice, not the first alone.
func TestAClosedChatsTakeBackNamesEveryLineThatCameBack(t *testing.T) {
	notice.Reset()
	sessions := channelSessions()
	sessions[0].State, sessions[1].State = rpc.StateWorking, rpc.StateWorking
	a := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(sessions...))
	a = a.openInNewPane(teamChatID("backend"), "backend")
	a, first := roomSends(t, a, "first line")
	a, second := roomSends(t, a, "second line")
	a, _ = recallAsked(t, a)
	a = a.closeChat(teamChatID("backend"))
	_ = cancelled(cancelled(a, first, "s1", "s2"), second, "s1", "s2")
	n, ok := notice.Latest()
	if !ok || !strings.Contains(n.String(), "first line") || !strings.Contains(n.String(), "second line") {
		t.Errorf("latest notice %q, want both lines that came back", n.String())
	}
}

// What a conversation queued is that conversation's: ↑ in main chat does not
// take it back, and with nothing of the room's queued it is the prompt history.
func TestUpInMainChatLeavesWhatAConversationQueuedAlone(t *testing.T) {
	a, _ := sendTo(t, busyDM(t), "from the conversation")
	a = a.refocus("")
	a, asked := recallAsked(t, a)
	if len(asked) != 0 {
		t.Errorf("↑ in main chat recalled %v, a line typed in alex's conversation", asked)
	}
	if q := a.queued["s1"]; len(q) != 1 || q[0].recallID != "" {
		t.Errorf("queued = %+v, want the conversation's line left pinned", q)
	}
}

// An agent can hold a line typed in its conversation and one the room sent. ↑ in
// main chat asks for the room's only: the other is that conversation's, and
// would come back in the wrong box.
func TestUpInMainChatTakesBackOnlyWhatTheRoomSentOfAnAgentsQueue(t *testing.T) {
	a, _ := sendTo(t, queueRoom(t).WithOpenDM("s1", "sydney"), "from the conversation")
	a, ids := roomSends(t, a.refocus(""), "@sydney from the room")
	a, asked := recallAsked(t, a)
	if !slices.Equal(asked, []string{ids["s1"]}) {
		t.Fatalf("↑ recalled %v, want only the room's copy %v", asked, ids["s1"])
	}
	if q := a.queued["s1"]; len(q) != 2 || q[0].recallID != "" || q[1].recallID == "" {
		t.Errorf("queued = %+v, want the conversation's line left pinned and the room's asked back", q)
	}
}

func TestUpInMainChatWithNothingQueuedIsStillHistory(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{
		Running:  true,
		Sessions: []rpc.SessionStatus{{ID: "s2", Name: "alex", State: rpc.StateIdle}, {ID: "s6", Name: core.ManagerName, State: rpc.StateIdle}},
	}}), "@alex remembered")
	a, asked := recallAsked(t, a)
	if len(asked) != 0 {
		t.Fatalf("↑ recalled %v with nothing queued", asked)
	}
	if got := a.composer().Value(); got != "@alex remembered" {
		t.Errorf("↑ put %q in the box, want the last prompt", got)
	}
}

// A second ↑ while a take-back is out waits for claude, as in a conversation:
// it must not fall through to the history under it.
func TestASecondUpInMainChatWhileATakeBackIsOutDoesNothing(t *testing.T) {
	a, _ := roomSends(t, queueRoom(t), "@alex first")
	a, asked := recallAsked(t, a)
	if len(asked) != 1 {
		t.Fatalf("↑ recalled %v, want the one line", asked)
	}
	a, again := recallAsked(t, a)
	if len(again) != 0 || a.composer().Value() != "" {
		t.Errorf("a second ↑ recalled %v and drew %q, want it to wait for claude", again, a.composer().Value())
	}
}

// ⌃] with nothing typed hurries what the room sent: each agent's lines are taken
// back and written again as one message sent now.
func TestCtrlCloseBracketInMainChatHurriesWhatTheRoomSent(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@alex first")
	a, cmd := hit(t, a, tea.KeyCtrlCloseBracket)
	if cmd == nil {
		t.Fatal("⌃] with an empty box in main chat wrote nothing")
	}
	if got := recallsOf(batchFrames(t, a, cmd)); !slices.Equal(got, []string{ids["s2"]}) {
		t.Fatalf("⌃] recalled %v, want alex's copy %v", got, ids["s2"])
	}
	m, c := a.Update(streamMsg{gen: a.gen, batch: batch{frames: []rpc.Frame{lifecycleFrame("s2", ids["s2"], "cancelled")}}})
	a = m.(App)
	var now []rpc.Frame
	for _, f := range batchFrames(t, a, c) {
		if f.Kind == rpc.FrameSend {
			now = append(now, f)
		}
	}
	if len(now) != 1 || now[0].SessionID != "s2" || now[0].Text != "first" || !now[0].Now {
		t.Fatalf("after the take-back ⌃] wrote %+v, want the line sent now to alex", now)
	}
}

// With nothing of the room's queued, ⌃] and an empty box still write nothing.
func TestCtrlCloseBracketInMainChatWithNothingQueuedWritesNothing(t *testing.T) {
	if _, cmd := hit(t, queueRoom(t), tea.KeyCtrlCloseBracket); cmd != nil {
		t.Error("⌃] with an empty box and nothing queued wrote something")
	}
}

// An agent that parks before it answers does not strand the others: once the
// rest have answered, what they gave back returns and the recall is gone, so ↑ is
// free again.
func TestAMainChatTakeBackSurvivesAnAgentParking(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@all stop")
	a, asked := recallAsked(t, a)
	if len(asked) != 2 {
		t.Fatalf("↑ recalled %v, want both copies", asked)
	}
	a = cancelled(a, ids, "s2")
	if got := a.composer().Value(); got != "" {
		t.Fatalf("the box holds %q while sydney has not answered", got)
	}
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{
		Running: true,
		Sessions: []rpc.SessionStatus{
			{ID: "s1", Name: "sydney", State: rpc.StateParked},
			{ID: "s2", Name: "alex", State: rpc.StateWorking},
			{ID: "s6", Name: core.ManagerName, State: rpc.StateIdle},
		},
	}})
	a, _ = a.flushQueued()
	if got := a.composer().Value(); got != "@all stop" {
		t.Errorf("the box holds %q, want the line alex gave back", got)
	}
	if len(a.recalls) != 0 {
		t.Errorf("recalls %v, want none left once every agent has answered or gone", a.recalls)
	}
}

// A reattach forgets what claude may have read while the window was away, with
// any take-back of it: what had come back returns and nothing is left waiting.
func TestAMainChatTakeBackEndsWithAReattach(t *testing.T) {
	a, ids := roomSends(t, queueRoom(t), "@all stop")
	a, _ = recallAsked(t, a)
	a = cancelled(a, ids, "s2").forgetInflight()
	if got := a.composer().Value(); got != "@all stop" {
		t.Errorf("the box holds %q, want what alex had given back", got)
	}
	if len(a.recalls) != 0 || len(a.queued) != 0 {
		t.Errorf("recalls %v, queued %v, want nothing left", a.recalls, a.queued)
	}
	if _, asked := recallAsked(t, a); len(asked) != 0 {
		t.Errorf("↑ recalled %v after the reattach", asked)
	}
}

// ↑ in a team's chat takes back the line typed there, and it returns to that
// chat's own box.
func TestUpInATeamChatTakesBackWhatItSentAndReturnsItThere(t *testing.T) {
	sessions := channelSessions()
	sessions[0].State, sessions[1].State = rpc.StateWorking, rpc.StateWorking
	a := newRoomApp(t).withSize(200, 40).applyStatus(channelReport(sessions...))
	a = a.openInNewPane(teamChatID("backend"), "backend")
	a, ids := roomSends(t, a, "ship it")
	if len(ids) != 2 {
		t.Fatalf("the team's line reached %v, want both working members", ids)
	}
	a, asked := recallAsked(t, a)
	if len(asked) != 2 {
		t.Fatalf("↑ in the team chat recalled %v, want both copies", asked)
	}
	a = cancelled(a, ids, "s1", "s2")
	if got := a.composer().Value(); got != "ship it" || a.focus != teamChatID("backend") {
		t.Errorf("the team chat's box holds %q (focus %q), want the line it was typed in", got, a.focus)
	}
	if got := a.roomAt("").Composer().Value(); got != "" {
		t.Errorf("main chat's box holds %q, want it untouched", got)
	}
}
