package ui

// Main chat and a reopened conversation, read back or re-keyed: whose words a
// restored turn is, whose thread a restored line is in, and what a send that
// failed says. Each test was red on origin/main 46ccac4e.

import (
	"slices"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// A reopened conversation draws the manager's message as the manager's, not under
// the operator's own `› you`, and ↑ does not bring it back as a prompt.
func TestAReopenedConversationDrawsTheManagersMessageAsTheManagers(t *testing.T) {
	a := roomOverManager(t)
	typed := userTurn("s1", "my own words to kit", clock().Add(-2*time.Hour))
	sent := record(userTurn("s1", managerNotice, clock().Add(-time.Hour)), managerMark())
	a = reopenedWith(t, a, "s1", "kit", false, typed, sent)
	d := *a.dms["s1"]

	assertShows(t, d, 100, 30, crossSessionLead+"manager")
	assertShows(t, d, 100, 30, managerNotice)
	if got := strings.Count(visible(d, 100, 30), userLabel); got != 1 {
		t.Errorf("the conversation draws %d turns of the operator's own, want the one typed:\n%s", got, visible(d, 100, 30))
	}
	if got := d.prompts(); len(got) != 1 || got[0] != typed.Text {
		t.Errorf("↑ walks %q, want only what was typed", got)
	}
}

// A woken agent a /clear had moved onto a new conversation is filed under the new
// id; what main chat held under the old one is still its own thread's.
func TestWhatWasSaidBeforeAWakeStaysInTheAgentsNarrowedThread(t *testing.T) {
	fresh(t)
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateIdle, PID: 100, Conversation: "c1"},
		rpc.SessionStatus{ID: "s2", Name: "sydney", State: rpc.StateIdle, PID: 101},
	)).withSize(200, 40)
	a = a.observe("s1", core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: "said before the wake"})
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: seedOf(
		rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242},
		rpc.SessionStatus{ID: "s2", Name: "sydney", State: rpc.StateIdle, PID: 101},
	)})

	if !strings.Contains(shown(a), "said before the wake") {
		t.Fatalf("main chat does not hold the line at all:\n%s", shown(a))
	}
	if out := narrowedTo(a, "c1", "alex"); !strings.Contains(out, "said before the wake") {
		t.Errorf("a lone @alex hides what alex said before the wake:\n%s", out)
	}
	if out := narrowedTo(a, joinIDs([]string{"c1", "s2"}), "ops"); !strings.Contains(out, "said before the wake") {
		t.Errorf("@ops, a team alex is on, hides what alex said before the wake:\n%s", out)
	}
}

// A fork keeps naming its parent through the parent's own wake onto a new
// conversation: the daemon reports the parent where the wake filed it, so the
// fork's ParentID follows the row in the same report (daemon/forkparent.go).
func TestAForkStillNamesItsParentAfterTheParentsWakeReKeyedIt(t *testing.T) {
	fresh(t)
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateParked, Conversation: "c1"},
		rpc.SessionStatus{ID: "f1", Name: "kit", State: rpc.StateIdle, PID: 102, ParentID: "s1"},
	)).withSize(200, 40)
	a = a.openDMWith("f1", "kit")
	if got := a.dms["f1"].ParentName; got != "alex" {
		t.Fatalf("the fork's header names %q before the wake, want alex", got)
	}

	woken := seedOf(
		rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242},
		rpc.SessionStatus{ID: "f1", Name: "kit", State: rpc.StateIdle, PID: 102, ParentID: "c1"},
	)
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: woken}) // one report: a window that only hears the push
	if got := a.dms["f1"].ParentName; got != "alex" {
		t.Errorf("the fork's header names %q after its parent's wake re-keyed it, want alex", got)
	}
	if got := a.parentName("f1"); got != "alex" {
		t.Errorf("parentName is %q after the re-key, want alex", got)
	}
}

// A message one agent sent another, read back off the receiver's transcript, is
// in the sender's thread as well as the receiver's: the sender is a session the
// fleet holds, so the line carries its id.
func TestARestoredPeerMessageIsInItsSendersThreadToo(t *testing.T) {
	a := roomWithHistoryAsked(t)
	const words = "john reports the build is green"
	a = a.apply(oneReply("s1", core.Event{Kind: core.KindCrossSession, SessionID: "s1", FromName: "john", Text: words, At: clock().Add(-time.Hour)}))

	for name, who := range map[string][2]string{"the receiver's": {"s1", "sydney"}, "the sender's": {"s2", "john"}} {
		if out := narrowedTo(a, who[0], who[1]); !strings.Contains(out, words) {
			t.Errorf("a lone @%s hides the message from %s thread:\n%s", who[1], name, out)
		}
	}
}

// A send the room drew from the call says so when the receipt says it failed, as
// a conversation's own does; a delivered one adds nothing, as there.
func TestAFailedSendIsSaidInMainChatAndADeliveredOneAddsNothing(t *testing.T) {
	const receipt = "“relay ping” → wf peer (another Claude session on this machine; in that session's inbox, not yet read by its Claude)"
	failures := map[string]core.Event{
		"marked":               sentResult(true, "no session is called wf peer"),
		"unmarked":             sentResult(false, "permission denied: SendMessage is not allowed"),
		"marked, as a receipt": sentResult(true, receipt),
		"another recipient's":  sentResult(false, strings.Replace(receipt, "→ wf peer", "→ planner", 1)),
	}
	for name, result := range failures {
		a := newRoomApp(t).withSize(120, 40).withAgents(core.ManagerName, "jade")
		a = a.observe("s1", sendCall("s1", "wf peer", "are you there?"))
		a = a.observe("s1", result)
		// The line wraps, so a long result is told by its first words, as the DM's test does.
		if out := stripANSI(a.View()); !strings.Contains(out, strings.SplitN(result.Text, " (", 2)[0]) {
			t.Errorf("%s failure: main chat does not say why the send failed:\n%s", name, out)
		}
	}

	a := newRoomApp(t).withSize(120, 40).withAgents(core.ManagerName, "jade")
	a = a.observe("s1", sendCall("s1", "wf peer", "are you there?"))
	a = a.observe("s1", sentResult(false, receipt))
	if out := stripANSI(a.View()); strings.Contains(out, "inbox") {
		t.Errorf("a delivered send draws its receipt:\n%s", out)
	}
}

// An open conversation draws the manager's message as it arrives, as the same peer
// line a reopen reads back: its replayed frame is no turn of the operator's.
func TestAnOpenConversationDrawsTheManagersMessageAsItArrives(t *testing.T) {
	a := roomOverManager(t)
	a = reopenedWith(t, a, "s1", "kit", false, userTurn("s1", "my own words to kit", clock().Add(-time.Hour)))
	a = a.observe("s1", core.Event{Kind: core.KindUserText, SessionID: "s1", Echoed: true, MessageID: managerMark(), Text: managerNotice})
	d := *a.dms["s1"]

	assertShows(t, d, 100, 30, crossSessionLead+"manager")
	assertShows(t, d, 100, 30, managerNotice)
	if got := strings.Count(visible(d, 100, 30), userLabel); got != 1 {
		t.Errorf("the conversation draws %d turns of the operator's own, want the one typed:\n%s", got, visible(d, 100, 30))
	}
}

// The wake lands while main chat is narrowed to the agent: the thread follows it
// onto its conversation and still holds what was said under the old id, before and
// after.
func TestANarrowedThreadKeepsWhatWasSaidAcrossTheAgentsReKey(t *testing.T) {
	fresh(t)
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateIdle, PID: 100, Conversation: "c1"},
		rpc.SessionStatus{ID: "s2", Name: "sydney", State: rpc.StateIdle, PID: 101},
	)).withSize(200, 40)
	a = a.observe("s1", core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: "said while narrowed"})
	a = a.withDraft("@alex ")
	if a.room.focus != "s1" {
		t.Fatalf("precondition: @alex did not narrow main chat to s1 (focus %q)", a.room.focus)
	}
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: seedOf(
		rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242},
		rpc.SessionStatus{ID: "s2", Name: "sydney", State: rpc.StateIdle, PID: 101},
	)})
	a = a.observe("c1", core.Event{Kind: core.KindAssistantText, SessionID: "c1", Text: "said after the wake"})

	if a.room.focus != "c1" {
		t.Errorf("the narrowed thread is %q after the re-key, want c1", a.room.focus)
	}
	if out := shown(a); !strings.Contains(out, "said while narrowed") || !strings.Contains(out, "said after the wake") {
		t.Errorf("the narrowed thread does not hold both what was said before and after the wake:\n%s", out)
	}
}

// Lines restored from a transcript are re-derived from the room's raw copy whenever
// another session's history lands, so the move is made there too: a reply after the
// wake must not file the agent's restored lines under the old id again.
func TestARestoredLineStaysUnderTheNewIdWhenAnotherRepliesAfterTheWake(t *testing.T) {
	fresh(t)
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateParked, Conversation: "c1"},
		rpc.SessionStatus{ID: "s2", Name: "sydney", State: rpc.StateIdle, PID: 101},
	)).withSize(200, 40)
	m, cmd := a.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	roomAsks(t, m.(App), cmd)
	a = m.(App)

	const words = "sydney told alex the plan"
	a = a.apply(oneReply("s1", core.Event{Kind: core.KindCrossSession, SessionID: "s1", FromName: "sydney", Text: words, At: clock().Add(-2 * time.Hour)}))
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: seedOf(
		rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242},
		rpc.SessionStatus{ID: "s2", Name: "sydney", State: rpc.StateIdle, PID: 101},
	)})
	a = a.apply(oneReply("s2", core.Event{Kind: core.KindCrossSession, SessionID: "s2", FromName: "alex", Text: "alex answered", At: clock().Add(-time.Hour)}))

	if out := narrowedTo(a, "c1", "alex"); !strings.Contains(out, words) {
		t.Errorf("a reply after the wake filed alex's restored line under the old id again:\n%s", out)
	}
}

// A team's chat is re-keyed with main chat: what a member said before its wake is
// still in the team's chat after it.
func TestATeamChatKeepsWhatAMemberSaidBeforeItsWakeReKeyedIt(t *testing.T) {
	a := backendChat(t)
	cleared := channelSessions()
	cleared[0].Conversation = "c1" // sydney was /cleared: her wake comes back under c1
	a = a.applyStatus(channelReport(cleared...))
	woken := append([]rpc.SessionStatus{{ID: "c1", Name: "sydney", Team: "backend", State: rpc.StateIdle, PID: 4242}}, channelSessions()[1:]...)
	a = a.applyStatus(channelReport(woken...))

	if chat := chatText(t, a, teamChatID("backend")); !strings.Contains(chat, "sydney migrations green") {
		t.Errorf("the backend chat lost what sydney said before her wake:\n%s", chat)
	}
	if main := shown(a); !strings.Contains(main, "sydney migrations green") {
		t.Errorf("main chat lost what sydney said before her wake:\n%s", main)
	}
}

// An agent cleared again after a wake: a fork of the first conversation names the
// parent through both moves, as the daemon reports its ParentID at each step.
func TestAForkNamesItsParentThroughTwoReKeys(t *testing.T) {
	fresh(t)
	forkOf := func(parent string) rpc.SessionStatus {
		return rpc.SessionStatus{ID: "f1", Name: "kit", State: rpc.StateIdle, PID: 102, ParentID: parent}
	}
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateParked, Conversation: "c1"}, forkOf("s1"),
	)).withSize(200, 40)
	push := func(parent string, sessions ...rpc.SessionStatus) {
		a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: seedOf(append(sessions, forkOf(parent))...)})
	}
	push("c1", rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242}) // the first wake
	push("c1", rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242, Conversation: "c2"})
	push("c2", rpc.SessionStatus{ID: "c2", Name: "alex", State: rpc.StateIdle, PID: 4343}) // cleared again, woken again

	if got := a.parentName("f1"); got != "alex" {
		t.Errorf("the fork names %q as its parent after two re-keys, want alex", got)
	}
	if a.movedTo["s1"] != "c2" {
		t.Errorf("movedTo = %v, want the oldest id pointing at the newest", a.movedTo)
	}
}

// An open run of folded resumes follows its agent onto the new id, so the next
// resume for it folds into the run instead of starting another.
func TestAnOpenResumeRunFollowsItsAgentOntoTheNewId(t *testing.T) {
	r := NewRoom()
	r.runs = resumeRuns{"s1": {head: 3}, "s2": {head: 5}}
	got := r.rekeyed("s1", "c1").runs
	if _, stale := got["s1"]; stale || got["c1"].head != 3 || got["s2"].head != 5 {
		t.Errorf("runs after the re-key = %v, want s1's under c1 and s2's untouched", got)
	}
	if _, kept := r.runs["s1"]; !kept {
		t.Error("the re-key wrote through the room it was given")
	}
}

// A result for a send main chat never drew says nothing: only a call it drew can
// be refused under its line. A delivered send to a session outside the fleet draws
// its words once and nothing after.
func TestOnlyASendMainChatDrewIsSaidToHaveFailed(t *testing.T) {
	a := newRoomApp(t).withSize(120, 40).withAgents(core.ManagerName, "jade", "sydney")
	a = a.observe("s1", sendCall("s1", "jade", "hello jade")) // a fleet agent's own stream draws it
	a = a.observe("s1", sentResult(true, "no session is called jade"))
	if out := stripANSI(a.View()); strings.Contains(out, "not delivered") {
		t.Errorf("main chat reports a failure for a send it never drew:\n%s", out)
	}
	if len(a.drawnSends) != 0 {
		t.Errorf("%d drawn sends remembered for a call that was never drawn", len(a.drawnSends))
	}
}

// The calls waiting on a result are bounded, and one that settles leaves no entry.
func TestDrawnSendsAreBoundedAndSettleOnTheirResult(t *testing.T) {
	a := newRoomApp(t).withSize(120, 40).withAgents(core.ManagerName, "jade")
	for i := range maxDrawnSends + 10 {
		call := sendCall("s1", "wf peer", "ping")
		call.Tool.ID = "t" + strings.Repeat("x", i%3) + string(rune('A'+i%26)) + string(rune('a'+i/26))
		a = a.observe("s1", call)
	}
	if got := len(a.drawnSends); got != maxDrawnSends {
		t.Errorf("%d unsettled sends remembered, want the newest %d", got, maxDrawnSends)
	}
	last := a.drawnSends[len(a.drawnSends)-1]
	result := sentResult(false, "“ping” → wf peer (in that session's inbox)")
	result.Tool.ID = last.call
	a = a.observe("s1", result)
	if got := len(a.drawnSends); got != maxDrawnSends-1 {
		t.Errorf("%d remembered after one settled, want %d", got, maxDrawnSends-1)
	}
}

// What a refusal says is a tool's text: nothing in it reaches the terminal as a
// sequence or starts a row of its own, and a long one wraps whole.
func TestAFailedSendsReasonIsPlainAndWrapped(t *testing.T) {
	a := newRoomApp(t).withSize(120, 40).withAgents(core.ManagerName, "jade")
	a = a.observe("s1", sendCall("s1", "wf peer", "are you there?"))
	a = a.observe("s1", sentResult(true, "\x1b[2Jno session\nis called wf peer "+strings.Repeat("and nobody answers ", 12)+"END"))
	out := stripANSI(a.View())
	if !strings.Contains(out, "END") || strings.Contains(a.View(), "\x1b[2J") {
		t.Errorf("the reason was cut or carried an escape:\n%s", out)
	}
	if !strings.Contains(out, "no session is called wf peer") {
		t.Errorf("the reason's rows were not made one line of words:\n%s", out)
	}
}

// The recipient is the model's own word, so no sequence in it reaches the terminal
// and no newline in it starts a row: the send line and the failure under it say the
// name as plain words.
func TestASendsRecipientIsPlainWordsOnBothLines(t *testing.T) {
	a := newRoomApp(t).withSize(120, 40).withAgents(core.ManagerName, "jade")
	a = a.observe("s1", sendCall("s1", "wf\x1b]0;pwned\x07 peer\nsecond row", "are you there?"))
	a = a.observe("s1", sentResult(true, "no such session"))
	if view := a.View(); strings.Contains(view, "pwned") {
		t.Errorf("the recipient's escape reached the frame:\n%q", view)
	}
	if out := stripANSI(a.View()); !strings.Contains(out, "wf peer second row") {
		t.Errorf("the recipient was not made one run of words:\n%s", out)
	}
}

// A subagent's own tool result is no result of its parent's drawn send, even under
// the same tool id: it settles nothing and says nothing.
func TestASubagentsResultDoesNotSettleItsParentsSend(t *testing.T) {
	a := newRoomApp(t).withSize(120, 40).withAgents(core.ManagerName, "jade")
	a = a.observe("s1", sendCall("s1", "wf peer", "are you there?"))
	result := sentResult(true, "a subagent's own refusal")
	result.Subagent = &core.Subagent{Dispatch: "d1"}
	a = a.observe("s1", result)
	if out := stripANSI(a.View()); strings.Contains(out, "not delivered") {
		t.Errorf("a subagent's result was told as its parent's send failing:\n%s", out)
	}
	if len(a.drawnSends) != 1 {
		t.Errorf("%d drawn sends held after a subagent's result, want the one still waiting", len(a.drawnSends))
	}
}

// Every id a line carries follows the move: its session, its sender, its recipient and
// the thread key it was addressed to, whether the key names one agent or several.
func TestARekeyMovesEveryIdALineCarries(t *testing.T) {
	r := NewRoom()
	lines := []roomLine{
		{ev: core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: "own"}, by: Agent{ID: "s1"}},
		{ev: core.Event{Kind: core.KindUserText, SessionID: "s9", Text: "to one"}, to: "s1"},
		{ev: core.Event{Kind: core.KindUserText, SessionID: "s9", Text: "to two"}, to: joinIDs([]string{"s1", "s2"})},
		{ev: core.Event{Kind: core.KindCrossSession, SessionID: "s2", Text: "peer"}, by: Agent{ID: "s2"}, recipient: Agent{ID: "s1"}},
		{ev: core.Event{Kind: core.KindUserText, SessionID: "s3", Text: "untouched"}, to: "s2", by: Agent{ID: "s3"}},
	}
	r.said = r.said.append(lines...)
	r.raw = slices.Clone(lines)

	got := r.rekeyed("s1", "c1")
	for name, held := range map[string][]roomLine{"said": got.said.slice(0, got.said.len()), "raw": got.raw} {
		if held[0].ev.SessionID != "c1" || held[0].by.ID != "c1" {
			t.Errorf("%s: a line's own session and sender are %q and %q, want c1", name, held[0].ev.SessionID, held[0].by.ID)
		}
		if held[1].to != "c1" {
			t.Errorf("%s: a line addressed to one agent is addressed to %q, want c1", name, held[1].to)
		}
		if held[2].to != joinIDs([]string{"c1", "s2"}) {
			t.Errorf("%s: a line addressed to two is addressed to %q, want %q", name, held[2].to, joinIDs([]string{"c1", "s2"}))
		}
		if held[3].recipient.ID != "c1" || held[3].by.ID != "s2" {
			t.Errorf("%s: a peer line's recipient and sender are %q and %q, want c1 and s2", name, held[3].recipient.ID, held[3].by.ID)
		}
		if held[4].ev.SessionID != "s3" || held[4].to != "s2" || held[4].by.ID != "s3" {
			t.Errorf("%s: a line of nobody's moving agent changed: %+v", name, held[4])
		}
	}
	if r.raw[0].ev.SessionID != "s1" || r.said.at(0).ev.SessionID != "s1" {
		t.Error("the re-key wrote through the room it was given")
	}
}

// A resume line still being told is the agent's, so it follows the agent: the
// agent's own output on the new id can settle it.
func TestAResumeLineBeingToldFollowsItsAgentOntoTheNewId(t *testing.T) {
	r := NewRoom()
	r.notes = map[uint64]resumeNote{1: {agent: "s1", state: resumeTrying}, 2: {agent: "s2", state: resumeTrying}}
	got := r.rekeyed("s1", "c1").notes
	if got[1].agent != "c1" || got[2].agent != "s2" {
		t.Errorf("notes after the re-key = %v, want the first on c1 and the second still s2's", got)
	}
	if r.notes[1].agent != "s1" {
		t.Error("the re-key wrote through the room it was given")
	}
}

// A ⌃A that widened the chat survives the agent's re-key: the draft still names the
// same agent, so the retarget that follows keeps the override.
func TestAWidenedChatStaysWidenedAcrossTheAgentsReKey(t *testing.T) {
	r := NewRoom().SetSize(120, 40).WithFocus("s1", "alex").ToggleNarrow()
	if r.narrowed {
		t.Fatal("precondition: ⌃A did not widen the chat")
	}
	r = r.rekeyed("s1", "c1").WithFocus("c1", "alex")
	if r.narrowed {
		t.Error("the chat narrowed again when the agent was re-keyed, though the operator had widened it")
	}
}

// The restore reply for the session a wake re-keyed can land after the wake: its
// lines are filed under the new id and named as the agent, not as a bare old id.
func TestALateReplyForTheReKeyedSessionIsFiledUnderTheNewId(t *testing.T) {
	fresh(t)
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateParked, Conversation: "c1"},
		rpc.SessionStatus{ID: "s2", Name: "sydney", State: rpc.StateIdle, PID: 101},
	)).withSize(200, 40)
	m, cmd := a.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	roomAsks(t, m.(App), cmd)
	a = m.(App)
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: seedOf(
		rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242},
		rpc.SessionStatus{ID: "s2", Name: "sydney", State: rpc.StateIdle, PID: 101},
	)})

	const words = "sydney told alex the plan"
	a = a.apply(oneReply("s1", core.Event{Kind: core.KindCrossSession, SessionID: "s1", FromName: "sydney", Text: words, At: clock().Add(-2 * time.Hour)}))

	if out := narrowedTo(a, "c1", "alex"); !strings.Contains(out, words) {
		t.Errorf("a late reply for the re-keyed session is missing from alex's thread:\n%s", out)
	}
	for _, l := range roomLines(a.room) {
		if l.ev.Text == words && (l.ev.SessionID != "c1" || l.recipient.Name != "alex") {
			t.Errorf("the line is filed under %q for %q, want c1 and alex", l.ev.SessionID, l.recipient.Name)
		}
	}
}

// A board tile draws a manager's message as the peer line the open pane does, never
// as the operator's own turn.
func TestABoardTileDrawsTheManagersMessageAsTheManagers(t *testing.T) {
	a := tiledBoardApp().ensureBoardDMs()
	a = a.observe("s1", core.Event{Kind: core.KindUserText, SessionID: "s1", Echoed: true, MessageID: managerMark(), Text: managerNotice})
	_, body := a.boardDMs["s1"].transcriptWindow(60, 12)
	out := stripANSI(body)
	if strings.Contains(out, userLabel) || !strings.Contains(out, crossSessionLead+"manager") {
		t.Errorf("the tile does not draw the message as the manager's:\n%s", out)
	}
}

// A refusal that echoes a long message is cut, so it cannot fill the scrollback; and a
// recipient the words reduce to nothing leaves no arrow to nobody.
func TestAFailedSendsLineIsBoundedAndNeverPointsAtNobody(t *testing.T) {
	a := newRoomApp(t).withSize(120, 40).withAgents(core.ManagerName, "jade")
	a = a.observe("s1", sendCall("s1", "wf peer", "are you there?"))
	a = a.observe("s1", sentResult(true, strings.Repeat("an echoed message ", 6000)+"THE-END"))
	out := stripANSI(a.View())
	if strings.Contains(out, "THE-END") || strings.Count(out, "\n") > 60 {
		t.Errorf("a 100,000-byte reason was not cut:\n%s", out)
	}
	if !strings.Contains(out, "…") {
		t.Errorf("the cut reason does not say it was cut:\n%s", out)
	}

	b := newRoomApp(t).withSize(120, 40).withAgents(core.ManagerName, "jade")
	b = b.observe("s1", sendCall("s1", "\u200b", "are you there?"))
	b = b.observe("s1", sentResult(true, "refused"))
	if out := stripANSI(b.View()); !strings.Contains(out, "not delivered: refused") || strings.Contains(out, "→  not delivered") {
		t.Errorf("the failure for a blank recipient points an arrow at nobody:\n%s", out)
	}
}

// A result settles exactly its own call: the same tool id in another session is
// another call, and a call with no id is never remembered.
func TestAResultSettlesOnlyTheCallOfItsOwnSession(t *testing.T) {
	a := newRoomApp(t).withSize(120, 40).withAgents(core.ManagerName, "jade")
	a = a.observe("s1", sendCall("s1", "wf peer", "from the manager"))
	a = a.observe("s2", sendCall("s2", "wf peer", "from jade"))
	if len(a.drawnSends) != 2 {
		t.Fatalf("%d drawn sends remembered for two calls with one tool id", len(a.drawnSends))
	}
	result := sentResult(false, "“x” → wf peer (in that session's inbox)")
	result.SessionID = "s2"
	a = a.observe("s2", result)
	if len(a.drawnSends) != 1 || a.drawnSends[0].session != "s1" {
		t.Errorf("a result from s2 settled %+v, want s1's call left waiting", a.drawnSends)
	}

	noID := sendCall("s1", "wf peer", "no id")
	noID.Tool.ID = ""
	if got := newRoomApp(t).withAgents(core.ManagerName, "jade").observe("s1", noID); len(got.drawnSends) != 0 {
		t.Errorf("a call with no id was remembered: %+v", got.drawnSends)
	}
}

// A window attached after the wake - a second terminal, a detach and `wake` again - was
// never told the row moved, and the daemon's report is all it has: the fork's header
// names the parent under the conversation the wake filed it (BUG-119).
func TestAWindowAttachedAfterTheWakeNamesTheForksParent(t *testing.T) {
	fresh(t)
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242},
		rpc.SessionStatus{ID: "f1", Name: "kit", State: rpc.StateIdle, PID: 102, ParentID: "c1"},
	)).withSize(200, 40)
	a = a.openDMWith("f1", "kit")

	if got := a.parentName("f1"); got != "alex" {
		t.Errorf("a window attached after the wake names %q as the fork's parent, want alex", got)
	}
	if out := shown(a); !strings.Contains(out, "@kit  forked from @alex") {
		t.Errorf("the fork's header does not say who it was forked from:\n%s", out)
	}
}

// A wake reports its row before the process starts, so for a report or more the window still
// holds the parent's old parked row beside the new one, both named alex: the fork's header keeps
// the parent's name through them, and after the process is running.
func TestAForkKeepsItsHeaderWhileItsParentsWokenProcessIsStarting(t *testing.T) {
	fresh(t)
	forkOf := func(parent string) rpc.SessionStatus {
		return rpc.SessionStatus{ID: "f1", Name: "kit", State: rpc.StateIdle, PID: 102, ParentID: parent}
	}
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateParked, Conversation: "c1"}, forkOf("s1"),
	)).withSize(200, 40)
	a = a.openDMWith("f1", "kit")
	push := func(sessions ...rpc.SessionStatus) {
		a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: seedOf(sessions...)})
	}

	push(rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle}, forkOf("c1")) // the row, before its process exists
	if got := a.dms["f1"].ParentName; got != "alex" {
		t.Errorf("the fork's header names %q while its parent's process is starting, want alex", got)
	}
	push(rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242}, forkOf("c1"))
	if got := a.dms["f1"].ParentName; got != "alex" {
		t.Errorf("the fork's header names %q once its parent's process runs, want alex", got)
	}
}
