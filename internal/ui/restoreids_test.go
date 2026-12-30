package ui

// Main chat and a reopened conversation, read back or re-keyed: whose words a
// restored turn is, whose thread a restored line is in, and what a send that
// failed says. Each test was red on origin/main 46ccac4e.

import (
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
// conversation: the daemon still reports the id the fork was cut from.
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
		rpc.SessionStatus{ID: "f1", Name: "kit", State: rpc.StateIdle, PID: 102, ParentID: "s1"},
	)
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: woken})
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: woken})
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
// parent through both moves.
func TestAForkNamesItsParentThroughTwoReKeys(t *testing.T) {
	fresh(t)
	fork := rpc.SessionStatus{ID: "f1", Name: "kit", State: rpc.StateIdle, PID: 102, ParentID: "s1"}
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateParked, Conversation: "c1"}, fork,
	)).withSize(200, 40)
	push := func(sessions ...rpc.SessionStatus) {
		a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: seedOf(append(sessions, fork)...)})
	}
	push(rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242}) // the first wake
	push(rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242, Conversation: "c2"})
	push(rpc.SessionStatus{ID: "c2", Name: "alex", State: rpc.StateIdle, PID: 4343}) // cleared again, woken again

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
