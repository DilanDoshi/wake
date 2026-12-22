package ui

// A live resume's line in main chat says what is known (decisions.md,
// 2026-12-21): "resuming" while the "continue" is on its way, "resumed" only once
// the agent's own output arrives, and the daemon's word - with its real next try -
// when the new login was not ready. A line read back off disk is told after the
// fact, as before (roomresumefold_test.go).

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	resumingLine = "↻ resuming sydney after the usage limit…"
	resumedLine  = "↻ sydney resumed after the usage limit"
)

// liveResume is the "continue" the daemon has just written.
func liveResume(a Agent, reconnect bool) core.Event {
	ev := foldResume(a, reconnect)
	ev.Resuming = true
	return ev
}

// notReady is the daemon's word that a login's resume failed and when it tries
// again; no wait is none left.
func notReady(a Agent, wait time.Duration) core.Event {
	return core.Event{Kind: core.KindSystem, SessionID: a.ID, Notice: core.NoticeLoginNotReady,
		Retry: &core.APIRetry{Attempt: 1, Max: 3, Delay: wait}}
}

// onlyRow is the one row the room draws about resumes, failing the test when
// there are zero or several.
func onlyRow(t *testing.T, r Room) string {
	t.Helper()
	var got []string
	for _, row := range foldedRows(r) {
		if strings.HasPrefix(row, "↻") {
			got = append(got, row)
		}
	}
	if len(got) != 1 {
		t.Fatalf("want one resume row, drew %q:\n%s", got, strings.Join(foldedRows(r), "\n"))
	}
	return got[0]
}

func TestALiveResumeIsToldAsUnderWayUntilTheAgentSpeaks(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	if got := onlyRow(t, r); got != resumingLine {
		t.Errorf("a resume just written drew %q, want %q", got, resumingLine)
	}
	r = r.noteResume("s1", foldProse(foldSydney, "back at it"))
	if got := onlyRow(t, r); got != resumedLine {
		t.Errorf("once the agent spoke it drew %q, want %q", got, resumedLine)
	}
}

// The other causes are told the same way, in their own words.
func TestAConnectionAndAReopenAreToldAsUnderWayToo(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, true), foldSydney)
	if got, want := onlyRow(t, r), "↻ resuming sydney after the connection came back…"; got != want {
		t.Errorf("drew %q, want %q", got, want)
	}
}

func TestOnlyTheAgentsOwnModelOutputSaysTheResumeTook(t *testing.T) {
	for _, tc := range []struct {
		name string
		id   string
		ev   core.Event
	}{
		{"another agent's words", "s2", foldProse(foldJohn, "carrying on")},
		{"a subagent's words", "s1", core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: "x", Subagent: &core.Subagent{}}},
		{"a local command's reply", "s1", core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: "Set model", LocalCommand: true}},
		{"the turn's end", "s1", core.Event{Kind: core.KindTurnEnd, SessionID: "s1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := foldRoom().Append(liveResume(foldSydney, false), foldSydney).noteResume(tc.id, tc.ev)
			if got := onlyRow(t, r); got != resumingLine {
				t.Errorf("%s changed the line to %q", tc.name, got)
			}
		})
	}
}

func TestALoginNotReadyIsToldWithItsRealWaitAndTheNextTryTakesItBack(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	r = r.noteResume("s1", notReady(foldSydney, 15*time.Second))
	if got, want := onlyRow(t, r), "↻ sydney: the new login isn't ready yet - trying again in 15s"; got != want {
		t.Errorf("drew %q, want %q", got, want)
	}

	r = r.Append(liveResume(foldSydney, false), foldSydney) // the retry
	if got := onlyRow(t, r); got != resumingLine {
		t.Errorf("the next try drew %q, want %q: a try that failed is told by the line, not counted", got, resumingLine)
	}
	r = r.noteResume("s1", notReady(foldSydney, time.Minute))
	if got, want := onlyRow(t, r), "↻ sydney: the new login isn't ready yet - trying again in 1m"; got != want {
		t.Errorf("drew %q, want %q", got, want)
	}

	r = r.Append(liveResume(foldSydney, false), foldSydney)
	r = r.noteResume("s1", foldProse(foldSydney, "back at it"))
	if got := onlyRow(t, r); got != resumedLine {
		t.Errorf("after three tries and an answer drew %q, want %q: it resumed once", got, resumedLine)
	}
}

func TestTheLastFailureSaysNoTryIsLeft(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney).noteResume("s1", notReady(foldSydney, 0))
	got := onlyRow(t, r)
	if !strings.Contains(got, "stopped trying") || strings.Contains(got, "trying again in") {
		t.Errorf("with no try left it drew %q", got)
	}
}

// A failed turn with no word from the daemon - the new account's own limit, an
// unreachable API - is told as what it is, and the daemon's word stands over it.
func TestAFailedTurnIsToldAsStoppedAgainUnlessTheLoginWasNotReady(t *testing.T) {
	failed, by := foldMarker(foldSydney, true)
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney).Append(failed, by)
	if got, want := onlyRow(t, r), "↻ sydney resumed after the usage limit - and stopped again"; got != want {
		t.Errorf("a resume whose turn failed drew %q, want %q", got, want)
	}

	r = foldRoom().Append(liveResume(foldSydney, false), foldSydney).noteResume("s1", notReady(foldSydney, 15*time.Second)).Append(failed, by)
	if got := onlyRow(t, r); !strings.Contains(got, "trying again in 15s") {
		t.Errorf("the failed turn's marker overwrote the daemon's word: %q", got)
	}
}

// Anything that is not a live resume's own line is left as it was told: a
// restore's resumed line is read back, and nothing moves it.
func TestAResumeReadBackIsNeverToldAsUnderWay(t *testing.T) {
	r := foldRoom().Append(foldResume(foldSydney, false), foldSydney).noteResume("s1", notReady(foldSydney, time.Minute))
	if got := onlyRow(t, r); got != resumedLine {
		t.Errorf("a line read back drew %q, want %q", got, resumedLine)
	}
}

func TestWhatTheRoomToldOfAResumeGoesWithItsLine(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	if len(r.notes) != 1 {
		t.Fatalf("the room holds %d notes for one live resume, want 1", len(r.notes))
	}
	if cleared := r.cleared(time.Now()); len(cleared.notes) != 0 {
		t.Errorf("a cleared room still holds notes: %v", cleared.notes)
	}
}

// The room's rows stay one per resume however the line is told.
func TestEveryTellingIsOneRow(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	rows := len(foldedRows(r))
	for _, ev := range []core.Event{notReady(foldSydney, time.Minute), notReady(foldSydney, 0), foldProse(foldSydney, "x")} {
		if r = r.noteResume("s1", ev); len(foldedRows(r)) != rows {
			t.Fatalf("telling %v changed the room from %d rows to %d", ev.Notice, rows, len(foldedRows(r)))
		}
	}
}

// The App tells the room what an agent's events mean for its resume line, and a
// conversation is not asked: it draws each resume as the record it is, and says
// nothing at all of the daemon's word (the failed turn's own error is drawn).
func TestTheAppTellsTheRoomWhatAnAgentsEventsMeanForItsResumeLine(t *testing.T) {
	fresh(t)
	a := dmApp(nil, Stream{}, "s1", "sydney")
	a = a.applyStatus(&rpc.Status{Sessions: []rpc.SessionStatus{{ID: "s1", Name: "sydney", State: rpc.StateIdle}}})
	a.room = a.room.SetSize(120, 40)
	resume := liveResume(Agent{ID: "s1", Name: "sydney"}, false)
	a = a.observe("s1", resume)
	if got := onlyRow(t, a.room); got != resumingLine {
		t.Fatalf("a live resume drew %q, want %q", got, resumingLine)
	}
	dmEvents := a.dms["s1"].events.len()

	a = a.observe("s1", notReady(Agent{ID: "s1"}, time.Minute))
	if got, want := onlyRow(t, a.room), "↻ sydney: the new login isn't ready yet - trying again in 1m"; got != want {
		t.Errorf("the daemon's word drew %q, want %q", got, want)
	}
	if got := rowsWith(a.room, "isn't ready"); len(got) != 1 {
		t.Errorf("the word drew %d rows, want it folded into the line", len(got))
	}
	if n := rowsWith(a.room, "turn ended"); len(n) != 0 {
		t.Errorf("the word ended a run or drew a marker: %q", n)
	}

	a = a.observe("s1", foldProse(Agent{ID: "s1"}, "back at it"))
	if got := onlyRow(t, a.room); got != resumedLine {
		t.Errorf("the agent's output drew %q, want %q", got, resumedLine)
	}
	if got := a.dms["s1"].events.len(); got <= dmEvents {
		t.Errorf("the conversation lost events: %d, was %d", got, dmEvents)
	}
}

// What closes a run - the operator's own `continue`, a broadcast, a peer's message,
// a turn that ended well - does not freeze the line: the agent's answer settles it
// and the daemon's word retells it, whichever line the run's end left it above.
func TestALineStillSettlesAfterItsRunClosed(t *testing.T) {
	toSydney := roomLine{ev: core.Event{Kind: core.KindUserText, Text: "continue"}, to: "s1"}
	for name, run := range map[string]func(Room) Room{
		"the operator's own continue": func(r Room) Room { return r.appendLine(toSydney) },
		"a broadcast": func(r Room) Room {
			return r.appendLine(roomLine{ev: core.Event{Kind: core.KindUserText, Text: "everyone stop"}})
		},
		"a turn that ended well": func(r Room) Room {
			ev, by := foldMarker(foldSydney, false)
			return r.Append(ev, by)
		},
	} {
		t.Run(name, func(t *testing.T) {
			told := foldRoom().Append(liveResume(foldSydney, false), foldSydney).noteResume("s1", notReady(foldSydney, 15*time.Second))
			r := run(told).noteResume("s1", foldProse(foldSydney, "back at it"))
			if got := rowsWith(r, "↻"); len(got) != 1 || got[0] != resumedLine {
				t.Errorf("after %s and an answer the line reads %q, want %q:\n%s", name, got, resumedLine, strings.Join(foldedRows(r), "\n"))
			}
		})
	}
}

func TestTheDaemonsWordReachesALineWhoseRunClosed(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	r = r.appendLine(roomLine{ev: core.Event{Kind: core.KindUserText, Text: "status?"}, to: "s1"}).noteResume("s1", notReady(foldSydney, time.Minute))
	if got := rowsWith(r, "isn't ready yet"); len(got) != 1 || !strings.Contains(got[0], "trying again in 1m") {
		t.Errorf("the word did not reach a line whose run closed: %q\n%s", got, strings.Join(foldedRows(r), "\n"))
	}
}

// A resume after the run closed is a line of its own, and the agent's answer
// settles every line of its that was still being told.
func TestAnAnswerSettlesEveryLineOfTheAgentsStillBeingTold(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	r = r.appendLine(roomLine{ev: core.Event{Kind: core.KindUserText, Text: "status?"}, to: "s1"})
	r = r.Append(liveResume(foldSydney, false), foldSydney)
	if got := rowsWith(r, "↻"); len(got) != 2 {
		t.Fatalf("two runs should be two lines, drew %q", got)
	}
	r = r.noteResume("s1", foldProse(foldSydney, "back at it"))
	for _, row := range rowsWith(r, "↻") {
		if row != resumedLine {
			t.Errorf("a line is still told as %q after the agent answered", row)
		}
	}
	if len(r.notes) != 0 {
		t.Errorf("a settled line keeps a note: %v", r.notes)
	}
}

// Another agent's words settle nothing of this one's, with or without runs.
func TestAnotherAgentsAnswerLeavesALineWhoseRunClosedAsItWas(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	r = r.appendLine(roomLine{ev: core.Event{Kind: core.KindUserText, Text: "status?"}, to: "s1"}).noteResume("s2", foldProse(foldJohn, "carrying on"))
	if got := onlyRow(t, r); got != resumingLine {
		t.Errorf("another agent's answer changed the line to %q", got)
	}
}

// The daemon's word is about the newest resume, so only the newest line is retold;
// an older one whose run closed keeps what it said until the agent answers.
func TestTheDaemonsWordRetellsTheNewestLineOnly(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	r = r.appendLine(roomLine{ev: core.Event{Kind: core.KindUserText, Text: "status?"}, to: "s1"})
	r = r.Append(liveResume(foldSydney, false), foldSydney).noteResume("s1", notReady(foldSydney, time.Minute))
	got := rowsWith(r, "↻")
	if len(got) != 2 || got[0] != resumingLine || !strings.Contains(got[1], "trying again in 1m") {
		t.Errorf("the word retold %q, want the older line as it was and the newer retold", got)
	}
}

// A resumed turn that ends without the API failing it - interrupted, or one that
// said nothing - has run, so the line reads resumed; a turn the API failed does not,
// and the daemon's word stands.
func TestATurnThatEndedWellSettlesTheLineAndAFailedOneDoesNot(t *testing.T) {
	fresh(t)
	sydney := Agent{ID: "s1", Name: "sydney"}
	newApp := func() App {
		a := dmApp(nil, Stream{}, "s1", "sydney")
		a = a.applyStatus(&rpc.Status{Sessions: []rpc.SessionStatus{{ID: "s1", Name: "sydney", State: rpc.StateIdle}}})
		a.room = a.room.SetSize(120, 40)
		return a.observe("s1", liveResume(sydney, false))
	}
	a := newApp().observe("s1", core.Event{Kind: core.KindTurnEnd, SessionID: "s1"})
	if got := onlyRow(t, a.room); got != resumedLine {
		t.Errorf("a turn that ended well left the line %q, want %q", got, resumedLine)
	}

	a = newApp().observe("s1", core.Event{Kind: core.KindAPIError, Notice: core.NoticeAPIError, SessionID: "s1", Text: notLoggedInText})
	a = a.observe("s1", notReady(sydney, 15*time.Second)).observe("s1", core.Event{Kind: core.KindTurnEnd, SessionID: "s1"})
	if got := onlyRow(t, a.room); !strings.Contains(got, "trying again in 15s") {
		t.Errorf("a failed turn's end changed the daemon's word to %q", got)
	}
}

const notLoggedInText = "Not logged in · Please run /login"

// A failed turn's marker the run already drew is swallowed, and still tells the
// head: the second resume that fails reads stopped again, not resuming.
func TestASwallowedFailedMarkerStillTellsTheHead(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	failed, by := foldMarker(foldSydney, true)
	r = r.Append(failed, by)
	r = r.Append(liveResume(foldSydney, false), foldSydney)
	if got := onlyRow(t, r); got != resumingLine {
		t.Fatalf("the second try drew %q, want %q", got, resumingLine)
	}
	r = r.Append(failed, by) // the run's marker is drawn: this one folds away
	if got, want := onlyRow(t, r), "↻ sydney resumed after the usage limit - and stopped again"; got != want {
		t.Errorf("the second failure drew %q, want %q", got, want)
	}
}

// Any first output of the agent's own says it took: prose, a tool call, thinking.
func TestEveryKindOfFirstOutputSettlesTheLine(t *testing.T) {
	for _, kind := range []core.EventKind{core.KindAssistantText, core.KindToolUse, core.KindThinking} {
		r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
		r = r.noteResume("s1", core.Event{Kind: kind, SessionID: "s1", Text: "x"})
		if got := onlyRow(t, r); got != resumedLine {
			t.Errorf("%v as the first output left the line %q", kind, got)
		}
	}
}

// A line the focus hides is retold without a row drawn - the row at its place is a
// neighbour's - and shows as it was told when the focus lets it go.
func TestAHiddenLineIsRetoldWithoutTouchingTheRowsShown(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	r = r.Append(foldProse(foldJohn, "john before"), foldJohn).WithFocus("s2", "john")
	before := strings.Join(foldedRows(r), "\n")
	r = r.noteResume("s1", notReady(foldSydney, time.Minute))
	if after := strings.Join(foldedRows(r), "\n"); after != before {
		t.Fatalf("retelling a hidden line moved what is shown:\n%s\n---\n%s", before, after)
	}
	r = r.WithFocus("", "")
	if got := rowsWith(r, "↻"); len(got) != 1 || !strings.Contains(got[0], "trying again in 1m") {
		t.Errorf("unfocused, the line reads %q, want it retold", got)
	}
}

// The notes follow their lines through a restore merge and a reclaim.
func TestTheNotesOfLiveLinesSurviveAMergeAndGoWithAReclaim(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	r = r.Before(restoredBroadcast("earlier", time.Now().Add(-time.Hour)))
	if got := onlyRow(t, r); got != resumingLine || len(r.notes) != 1 {
		t.Errorf("after a restore merge the line reads %q with %d notes, want it told and kept", got, len(r.notes))
	}
	for i := 0; r.said.first() == 0; i++ {
		r = r.Append(foldProse(foldJohn, fmt.Sprintf("john %d", i)), foldJohn)
	}
	if len(r.notes) != 0 {
		t.Errorf("the head left with its chunk but its note stayed: %v", r.notes)
	}
}

// What a chat holds is asked of every chat, not the main chat alone.
func TestAToldLineInATeamChatIsFound(t *testing.T) {
	chat := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	a := dmApp(nil, Stream{}, "s1", "sydney")
	a.teamChats = map[string]Room{teamChatID("backend"): chat}
	if !a.hasToldLine("s1") {
		t.Error("a line told only in a team chat was not found")
	}
	if a.hasToldLine("s2") {
		t.Error("another agent's line was found")
	}
}

// The count is how many times the agent was resumed: a try that failed (the login
// not ready, a turn that failed some other way) or is still unanswered is told by
// the line and not counted, and one the agent answered is, when it is resumed again.
func TestOnlyAnAnsweredResumeIsCountedWhenTheAgentIsResumedAgain(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney).noteResume("s1", notReady(foldSydney, 15*time.Second))
	r = r.Append(liveResume(foldSydney, false), foldSydney) // the retry
	r = r.Append(liveResume(foldSydney, false), foldSydney) // a second trigger while that is unanswered
	if got := onlyRow(t, r); got != resumingLine {
		t.Errorf("tries that failed or were pending drew %q, want %q", got, resumingLine)
	}
	r = r.noteResume("s1", foldProse(foldSydney, "back at it"))
	if got := onlyRow(t, r); got != resumedLine {
		t.Fatalf("after the answer the line reads %q, want %q", got, resumedLine)
	}

	r = r.Append(liveResume(foldSydney, false), foldSydney) // limited again, and resumed again
	if got, want := onlyRow(t, r), "↻ resuming sydney after the usage limit… ×2"; got != want {
		t.Errorf("the resume after an answered one drew %q, want %q", got, want)
	}
	r = r.noteResume("s1", foldProse(foldSydney, "and again"))
	if got, want := onlyRow(t, r), resumedLine+" ×2"; got != want {
		t.Errorf("resumed twice drew %q, want %q", got, want)
	}
}

// A line read back off disk, or sent by an older daemon, has no state to tell and
// counts every resume, as the fold always did.
func TestAResumeNotToldAsLiveCountsEveryOne(t *testing.T) {
	r := foldRoom().Append(liveResume(foldSydney, false), foldSydney)
	r = r.Append(foldResume(foldSydney, false), foldSydney)
	if got, want := onlyRow(t, r), "↻ resuming sydney after the usage limit… ×2"; got != want {
		t.Errorf("a resume with no state drew %q, want %q", got, want)
	}
}
