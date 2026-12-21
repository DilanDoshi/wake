package ui

// A live resume's line in main chat says what is known (decisions.md,
// 2026-12-21): "resuming" while the "continue" is on its way, "resumed" only once
// the agent's own output arrives, and the daemon's word - with its real next try -
// when the new login was not ready. A line read back off disk is told after the
// fact, as before (roomresumefold_test.go).

import (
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
	if got, want := onlyRow(t, r), "↻ resuming sydney after the usage limit… ×2"; got != want {
		t.Errorf("the next try drew %q, want %q", got, want)
	}
	r = r.noteResume("s1", notReady(foldSydney, time.Minute))
	if got, want := onlyRow(t, r), "↻ sydney: the new login isn't ready yet - trying again in 1m ×2"; got != want {
		t.Errorf("drew %q, want %q", got, want)
	}

	r = r.Append(liveResume(foldSydney, false), foldSydney)
	r = r.noteResume("s1", foldProse(foldSydney, "back at it"))
	if got, want := onlyRow(t, r), resumedLine+" ×3"; got != want {
		t.Errorf("after three tries and an answer drew %q, want %q", got, want)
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
