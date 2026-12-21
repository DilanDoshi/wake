package daemon

// FrameReopen: a daemon starts empty as ever, and a room-opening verb asks it to
// bring back the fleet the last ⌃Q or signal parked - each agent as it was left
// (owner's 2026-12-09 ruling, reversing "a daemon restores nothing").

import (
	"fmt"
	"maps"
	"slices"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// leftFleet runs a daemon on socket through build, then quits it with ⌃Q: the
// park book it leaves is what a reopen reads.
func leftFleet(t *testing.T, socket string, build func(c *testClient)) {
	t.Helper()
	fakeClaudeOnPath(t, reopenScript)
	d := startDaemonOn(t, socket)
	c := attach(t, socket)
	build(c)
	c.send(rpc.Frame{Kind: rpc.FrameParkAll})
	d.waitForExit(t)
}

// reopened starts the next daemon on socket and a client that asks it to reopen
// the fleet, as a room-opening verb does before it asks for anything else.
func reopened(t *testing.T, socket string) *testClient {
	t.Helper()
	startDaemonOn(t, socket)
	c := attach(t, socket)
	c.send(rpc.Frame{Kind: rpc.FrameReopen})
	return c
}

// liveRow is the session a report lists among the ones this daemon holds, as
// opposed to the book's, which sessionRow also reads.
func liveRow(st rpc.Status, id string) (rpc.SessionStatus, bool) {
	for _, s := range st.Sessions {
		if s.ID == id {
			return s, true
		}
	}
	return rpc.SessionStatus{}, false
}

// plantBook leaves a park book for the next daemon on socket to read.
func plantBook(t *testing.T, socket string, recs ...parkedRecord) {
	t.Helper()
	book := newParkBook(parkBookPath(socket))
	for _, rec := range recs {
		if err := book.add(rec); err != nil {
			t.Fatalf("plant the park book: %v", err)
		}
	}
}

// until waits for a condition a daemon's own goroutine makes true.
func until(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// stays checks, for as long as quietFor, that the fakes were sent nothing but
// want: a bounded wait for something that must not happen, since the release it
// would follow runs on a daemon goroutine and nothing else marks the moment.
func stays(t *testing.T, log string, want ...string) {
	t.Helper()
	for deadline := time.Now().Add(quietFor); time.Now().Before(deadline); time.Sleep(10 * time.Millisecond) {
		if got := turnsLogged(log); !slices.Equal(got, want) {
			t.Fatalf("the agents were sent %v, want only %v", got, want)
		}
	}
}

const quietFor = 300 * time.Millisecond

// resumedLines is the daemon's own "continue" announcements a client has seen.
func resumedLines(c *testClient, id string) []rpc.Frame {
	var out []rpc.Frame
	for _, f := range c.seen {
		if f.Kind == rpc.FrameEvent && f.SessionID == id && f.Event != nil &&
			f.Event.Kind == core.KindUserText && f.Event.Notice == core.NoticeAutoResumed {
			out = append(out, f)
		}
	}
	return out
}

func TestReopenBringsBackAnAgentThatWasIdleAndSendsItNothing(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	leftFleet(t, socket, func(c *testClient) { idleAgent(t, c, idAlpha, "alex") })
	log := reopenLog(t)

	c := reopened(t, socket)
	row := c.pollState(idAlpha, rpc.StateIdle)
	c.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: idAlpha}) // what the room asks of every agent
	c.await("the room history", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameRoomHistoryReply && f.SessionID == idAlpha
	})

	if row.Name != "alex" {
		t.Errorf("the agent came back as %q, want alex", row.Name)
	}
	st := c.status()
	if got := stateOf(st, idAlpha); got != rpc.StateIdle {
		t.Errorf("the agent is %q a moment later, want idle: nothing was to be sent to it", got)
	}
	stays(t, log)
	if lines := resumedLines(c, idAlpha); len(lines) != 0 {
		t.Errorf("the room was told an idle agent was resumed: %+v", lines)
	}
}

// What it was doing is the operator's to pick up: a working agent gets one
// "continue", stamped as Wake's and held until the window that reopened the
// fleet has its history, since a line drawn before it costs that window the
// whole of the agent's past (roomHistoryArrived).
func TestReopenResumesAnAgentThatWasWorkingOnceAfterItsHistoryIsRead(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	leftFleet(t, socket, func(c *testClient) { busyAgent(t, c, idAlpha, "alex") })
	log := reopenLog(t)

	c := reopened(t, socket)
	c.pollState(idAlpha, rpc.StateIdle)
	c.status()
	if turns := turnsLogged(log); len(turns) != 0 {
		t.Fatalf("a working agent was sent %v before its history was read", turns)
	}

	c.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: idAlpha})
	c.await("the room history", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameRoomHistoryReply && f.SessionID == idAlpha
	})
	c.await("the resume line", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameEvent && f.SessionID == idAlpha && f.Event != nil && f.Event.Notice == core.NoticeAutoResumed
	})
	c.awaitEvent(idAlpha, "continuing")

	if turns := turnsLogged(log); !slices.Equal(turns, []string{loggedReopening}) {
		t.Errorf("the agent was sent %v, want one continue carrying the reopen mark", turns)
	}
	lines := resumedLines(c, idAlpha)
	if len(lines) != 1 {
		t.Fatalf("the room was told of %d resumes, want 1", len(lines))
	}
	if _, flags, ok := rpc.MessageOf(lines[0].Event.MessageID); !ok || flags&rpc.MessageReopened == 0 {
		t.Errorf("the resume line is stamped %q, want the reopen mark: the room words it by it", lines[0].Event.MessageID)
	}
	reply, line := -1, -1
	for i, f := range c.seen {
		switch {
		case f.Kind == rpc.FrameRoomHistoryReply && f.SessionID == idAlpha && reply < 0:
			reply = i
		case f.Kind == rpc.FrameEvent && f.Event != nil && f.Event.Notice == core.NoticeAutoResumed && line < 0:
			line = i
		}
	}
	if reply < 0 || line < 0 || reply > line {
		t.Errorf("the history reply came at %d and the resume line at %d: the line must follow", reply, line)
	}
}

// A window that goes before it asked for any history must not strand the
// agent: it is resumed when the connection that asked for the reopening is gone.
func TestReopenResumesAWorkingAgentWhoseWindowClosedBeforeAskingForHistory(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	leftFleet(t, socket, func(c *testClient) { busyAgent(t, c, idAlpha, "alex") })
	log := reopenLog(t)

	c := reopened(t, socket)
	c.pollState(idAlpha, rpc.StateIdle)
	c.close()

	until(t, "the agent to be resumed", func() bool { return len(turnsLogged(log)) == 1 })
	if turns := turnsLogged(log); !slices.Equal(turns, []string{loggedReopening}) {
		t.Errorf("the agent was sent %v, want one continue carrying the reopen mark", turns)
	}
}

// ⌃C parked it before the quit, so it is still parked: a row with no process,
// drawn ▪ in its team boxes, that /resume and a click bring back as ever.
func TestReopenLeavesAnAgentParkedByHandParked(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	plantTranscript(t, idBeta)
	leftFleet(t, socket, func(c *testClient) {
		idleAgent(t, c, idAlpha, "alex")
		c.send(rpc.Frame{Kind: rpc.FrameTeam, SessionID: idAlpha, Text: "api"})
		c.send(rpc.Frame{Kind: rpc.FrameTeam, SessionID: idAlpha, Text: "web"})
		c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idAlpha})
		c.awaitState(idAlpha, rpc.StateParked)
		idleAgent(t, c, idBeta, "bo")
	})
	log := reopenLog(t)

	c := reopened(t, socket)
	c.pollState(idBeta, rpc.StateIdle)
	st := c.status()

	row, ok := liveRow(st, idAlpha)
	if !ok || row.State != rpc.StateParked {
		t.Fatalf("the hand-parked agent is %+v among the sessions, want a parked row", row)
	}
	if row.Name != "alex" || !slices.Equal(row.TeamList(), []string{"api", "web"}) {
		t.Errorf("the parked row is %q on %v, want alex on api and web", row.Name, row.TeamList())
	}
	for _, p := range st.Parked {
		if p.ID == idAlpha {
			t.Errorf("the agent is reported twice, as a session and from the book: %+v", p)
		}
	}
	if turns := turnsLogged(log); len(turns) != 0 {
		t.Errorf("a reopen sent %v with nothing to bring back but an idle agent", turns)
	}

	if mark := bookedLeft(t, socket)[idAlpha]; mark != "" {
		t.Errorf("the book still marks the agent %q: a second reopen after a crash would take it for the last quit's", mark)
	}

	c.send(rpc.Frame{Kind: rpc.FrameWake, SessionID: idAlpha})
	woken := c.pollState(idAlpha, rpc.StateIdle)
	if !slices.Equal(woken.TeamList(), []string{"api", "web"}) {
		t.Errorf("the woken agent is on %v, want api and web back", woken.TeamList())
	}
}

// Marks are used once: a second window opening on the same daemon, or the same
// window asking twice, starts nothing and says nothing.
func TestAReopenIsOnceOnly(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	leftFleet(t, socket, func(c *testClient) { busyAgent(t, c, idAlpha, "alex") })
	log := reopenLog(t)

	c := reopened(t, socket)
	c.pollState(idAlpha, rpc.StateIdle)
	c.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: idAlpha})
	c.awaitEvent(idAlpha, "continuing")

	second := attach(t, socket)
	second.send(rpc.Frame{Kind: rpc.FrameReopen})
	c.send(rpc.Frame{Kind: rpc.FrameReopen})
	second.status()
	c.status()

	if turns := turnsLogged(log); len(turns) != 1 {
		t.Errorf("the agent was sent %v across three reopens, want one continue", turns)
	}
	for _, f := range append(c.seen, second.seen...) {
		if f.Kind == rpc.FrameError {
			t.Errorf("a second reopen was refused with %q: it should find nothing to do", f.Text)
		}
	}
}

// Under a cap the working come back before the idle, and the ones that do not fit
// stay parked rows with the reason said once each. Five idle records and a working
// one, so a reopen that took the book in its own order would miss the working one.
func TestReopenUnderACapWakesTheWorkingFirstAndLeavesTheRestParked(t *testing.T) {
	socket := tempSocket(t)
	idle := bookOf(t, socket, 5)
	plantTranscript(t, idBeta)
	plantBook(t, socket, parkedRecord{ID: idBeta, Name: "bo", Dir: t.TempDir(), Parked: time.Now().Add(time.Hour), Left: leftWorking})
	fakeClaudeOnPath(t, reopenScript)
	startDaemonOn(t, socket)
	c := attach(t, socket)
	c.send(rpc.Frame{Kind: rpc.FrameSetMaxAgents, MaxAgents: 1})
	c.send(rpc.Frame{Kind: rpc.FrameReopen})
	st := c.status()

	if row, _ := liveRow(st, idBeta); row.State == rpc.StateParked || row.State == "" {
		t.Errorf("the working agent is %+v, want it brought back first", row)
	}
	refused := map[string]bool{}
	for _, f := range c.seen {
		if f.Kind == rpc.FrameError {
			if refused[f.SessionID] {
				t.Errorf("%s was refused twice", f.SessionID)
			}
			refused[f.SessionID] = true
		}
	}
	for _, id := range idle {
		if row, ok := liveRow(st, id); !ok || row.State != rpc.StateParked {
			t.Errorf("an idle agent is %+v, want a parked row: the cap left no room", row)
		}
		if !refused[id] {
			t.Errorf("nothing said %s did not fit", id)
		}
	}
	if len(refused) != len(idle) {
		t.Errorf("the reopen refused %d sessions, want the %d idle ones", len(refused), len(idle))
	}
}

// A hand-parked agent whose name another has taken since the quit still comes back
// as a row, under another name: holdParked's own fallback, the wake path's being
// unparkRecord's.
func TestReopenFilesAParkedRowUnderAnotherNameWhenItsOwnIsTaken(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	plantTranscript(t, idBeta)
	plantBook(t, socket,
		parkedRecord{ID: idAlpha, Name: "alex", Dir: t.TempDir(), Parked: time.Now(), Left: leftIdle},
		parkedRecord{ID: idBeta, Name: "alex", Dir: t.TempDir(), Parked: time.Now(), Left: leftParked})
	fakeClaudeOnPath(t, reopenScript)
	startDaemonOn(t, socket)
	c := attach(t, socket)
	c.send(rpc.Frame{Kind: rpc.FrameReopen})
	woken := c.pollState(idAlpha, rpc.StateIdle)
	st := c.status()

	row, ok := liveRow(st, idBeta)
	if !ok || row.State != rpc.StateParked {
		t.Fatalf("the hand-parked agent is %+v, want a parked row", row)
	}
	if row.Name == "" || row.Name == woken.Name {
		t.Errorf("the parked row is called %q beside a live %q: a name is one agent's", row.Name, woken.Name)
	}
}

// A name taken since the park is no reason to lose the agent.
func TestReopenGivesAnAgentAnotherNameWhenItsOwnIsTaken(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	plantTranscript(t, idBeta)
	plantBook(t, socket,
		parkedRecord{ID: idAlpha, Name: "alex", Dir: t.TempDir(), Parked: time.Now(), Left: leftIdle},
		parkedRecord{ID: idBeta, Name: "alex", Dir: t.TempDir(), Parked: time.Now().Add(time.Second), Left: leftIdle})
	fakeClaudeOnPath(t, reopenScript)
	startDaemonOn(t, socket)
	c := attach(t, socket)
	c.send(rpc.Frame{Kind: rpc.FrameReopen})
	first := c.pollState(idAlpha, rpc.StateIdle)
	second := c.pollState(idBeta, rpc.StateIdle)

	if first.Name == second.Name {
		t.Errorf("both came back as %q: a name is one agent's", first.Name)
	}
}

// What is in the book with no mark - a stop's leftover is nothing, a crash's
// hand-over is - is not brought back: ⌃Q means "I quit", a crash does not.
func TestReopenLeavesAnUnmarkedRecordInTheBook(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	plantBook(t, socket, parkedRecord{ID: idAlpha, Name: "alex", Dir: t.TempDir(), Parked: time.Now()})
	log := reopenLog(t)
	fakeClaudeOnPath(t, reopenScript)
	startDaemonOn(t, socket)
	c := attach(t, socket)
	c.send(rpc.Frame{Kind: rpc.FrameReopen})
	st := c.status()

	if _, ok := liveRow(st, idAlpha); ok {
		t.Error("an unmarked record was brought back as a session")
	}
	if got := sessionRow(st, idAlpha); got.Name != "alex" || got.State != rpc.StateParked {
		t.Errorf("the record is offered as %+v, want it still in /resume's list", got)
	}
	if turns := turnsLogged(log); len(turns) != 0 {
		t.Errorf("an unmarked record was sent %v", turns)
	}
}

// The order a reopen takes the book in: the manager, then the working, then the
// idle, the oldest park first within each.
func TestReopenTakesTheManagerThenTheWorkingThenTheIdle(t *testing.T) {
	now := time.Now()
	recs := []parkedRecord{
		{ID: "i-new", Left: leftIdle, Parked: now},
		{ID: "w-new", Left: leftWorking, Parked: now},
		{ID: "stay", Left: leftParked, Parked: now.Add(-time.Hour)},
		{ID: "i-old", Left: leftIdle, Parked: now.Add(-time.Hour)},
		{ID: "mgr", Name: core.ManagerName, Left: leftIdle, Parked: now},
		{ID: "w-old", Left: leftWorking, Parked: now.Add(-time.Hour)},
		{ID: "none", Parked: now.Add(-time.Hour)},
	}

	var got []string
	for _, rec := range reopenOrder(recs) {
		got = append(got, rec.ID)
	}

	want := []string{"mgr", "w-old", "w-new", "i-old", "i-new", "stay"}
	if !slices.Equal(got, want) {
		t.Errorf("a reopen takes %v, want %v: an unmarked record is no part of it", got, want)
	}
}

// Every launch answers its caller with a status report, and a reopen launches
// the fleet: the window that asked gets none of them, only the one it asks for
// after, so its first report lists every agent and replies stay one to one.
func TestAReopenAnswersNothingItWasNotAskedAndItsReportListsTheFleet(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	plantTranscript(t, idBeta)
	leftFleet(t, socket, func(c *testClient) {
		idleAgent(t, c, idAlpha, "alex")
		idleAgent(t, c, idBeta, "bo")
	})

	c := reopened(t, socket)
	st := c.status()

	replies := 0
	for _, f := range c.seen {
		if f.Kind == rpc.FrameStatusReply {
			replies++
		}
	}
	if replies != 1 {
		t.Errorf("the window was sent %d status replies for one question", replies)
	}
	for _, id := range []string{idAlpha, idBeta} {
		if _, ok := liveRow(st, id); !ok {
			t.Errorf("the first report after a reopen does not list %s: the room would open without it", id)
		}
	}
}

// The operator speaking to a working agent before its history is read has
// continued it as well as anything could: a "continue" after that would be a
// second answer to a turn already started.
func TestAReopenedAgentTheOperatorSpokeToIsNotAlsoContinued(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	leftFleet(t, socket, func(c *testClient) { busyAgent(t, c, idAlpha, "alex") })
	log := reopenLog(t)

	c := reopened(t, socket)
	c.pollState(idAlpha, rpc.StateIdle)
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "where were we"})
	c.awaitEvent(idAlpha, "echo")
	c.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: idAlpha})
	c.await("the room history", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameRoomHistoryReply && f.SessionID == idAlpha
	})
	stays(t, log, loggedTurn) // only what the operator typed
}

// The hold is for the window that reopened the fleet: another window's history
// ask is no leave for it, since that window's own reply may still be to come.
func TestAnotherWindowsHistoryDoesNotReleaseTheContinue(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	leftFleet(t, socket, func(c *testClient) { busyAgent(t, c, idAlpha, "alex") })
	log := reopenLog(t)

	c := reopened(t, socket)
	c.pollState(idAlpha, rpc.StateIdle)
	other := attach(t, socket)
	other.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: idAlpha})
	other.await("the other window's history", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameRoomHistoryReply && f.SessionID == idAlpha
	})

	stays(t, log) // not before the window that reopened the fleet has its own
	c.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: idAlpha})
	c.awaitEvent(idAlpha, "continuing")
}

// A session that never ran has no transcript, and claude refuses to resume one
// (a fake claude does not, which is why this says so): a reopen wakes nothing of
// the kind, a parked row included, and spends the mark - saying so, one line a
// session, since it was on the roster at ⌃Q. The record stays in the book as
// parkedStatuses leaves it, offered nowhere. A manager nobody wrote to is among
// them, and is not named: the verb's own ensureManager starts a new one.
func TestReopenBringsBackNothingThatNeverRan(t *testing.T) {
	socket := tempSocket(t)
	ran := testSessionID("d44d")
	plantTranscript(t, ran)
	never := []string{idAlpha, idBeta, idGamma}
	plantBook(t, socket,
		parkedRecord{ID: idAlpha, Name: "alex", Dir: t.TempDir(), Parked: time.Now(), Left: leftWorking},
		parkedRecord{ID: idBeta, Name: core.ManagerName, Dir: t.TempDir(), Parked: time.Now(), Left: leftIdle},
		parkedRecord{ID: idGamma, Name: "cy", Dir: t.TempDir(), Parked: time.Now(), Left: leftParked},
		parkedRecord{ID: ran, Name: "di", Dir: t.TempDir(), Parked: time.Now(), Left: leftIdle})
	fakeClaudeOnPath(t, reopenScript)
	log := reopenLog(t)

	c := reopened(t, socket)
	c.pollState(ran, rpc.StateIdle)
	st := c.status()
	c.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: ran})
	c.await("the room history", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameRoomHistoryReply && f.SessionID == ran
	})

	for _, id := range never {
		if row, ok := liveRow(st, id); ok {
			t.Errorf("session %s, which never ran, is among the sessions as %+v: claude exits 1 resuming it", id, row)
		}
	}
	// It says so, once each, of the two an operator could have known by name: not of
	// the manager (the verb starts a new one) and not of the session that ran.
	said := map[string]string{}
	for _, f := range c.seen {
		if f.Kind == rpc.FrameError {
			said[f.SessionID] = f.Text
		}
	}
	want := map[string]string{
		idAlpha: "alex never took a turn, so there was nothing to bring back",
		idGamma: "cy never took a turn, so there was nothing to bring back",
	}
	if !maps.Equal(said, want) {
		t.Errorf("the reopen said %v, want %v: a fleet that came back without an agent says which, and why", said, want)
	}
	stays(t, log)
	marks := bookedLeft(t, socket)
	for _, id := range never {
		if mark, kept := marks[id]; !kept || mark != "" {
			t.Errorf("the book holds %q (kept: %v) for %s, want the record kept with its mark spent", mark, kept, id)
		}
	}
}

// bookOf plants n idle records with transcripts and returns their ids.
func bookOf(t *testing.T, socket string, n int) []string {
	t.Helper()
	ids := make([]string, n)
	recs := make([]parkedRecord, n)
	for i := range recs {
		ids[i] = testSessionID(fmt.Sprintf("e%03d", i))
		plantTranscript(t, ids[i])
		recs[i] = parkedRecord{ID: ids[i], Name: fmt.Sprintf("agent-%d", i), Dir: t.TempDir(),
			Parked: time.Now().Add(time.Duration(i) * time.Second), Left: leftIdle}
	}
	plantBook(t, socket, recs...)
	return ids
}

// Two windows opening together - a terminal restoring its panes after a reboot -
// each take a snapshot of the book; without one reopen at a time the second is
// refused every record the first holds, and puts the mark-cleared copy back over
// a record the first is waking (holdParked), leaving a stale one beside the agent.
func TestTwoWindowsReopeningTogetherWakeEachAgentOnce(t *testing.T) {
	socket := tempSocket(t)
	ids := bookOf(t, socket, 12)
	fakeClaudeOnPath(t, reopenScript)
	startDaemonOn(t, socket)
	a, b := attach(t, socket), attach(t, socket)

	a.send(rpc.Frame{Kind: rpc.FrameReopen})
	b.send(rpc.Frame{Kind: rpc.FrameReopen})
	a.status()
	b.status()

	for _, id := range ids {
		a.pollState(id, rpc.StateIdle)
	}
	for _, c := range []*testClient{a, b} {
		for _, f := range c.seen {
			if f.Kind == rpc.FrameError {
				t.Errorf("a window was told %q: a reopen another window had begun is one it finds nothing of", f.Text)
			}
		}
	}
	if left := loadParkBook(parkBookPath(socket)); len(left) != 0 {
		t.Errorf("the book still holds %d records beside the agents they woke: %+v", len(left), left)
	}
}

// A manager that cannot have its name back stays in the book. Filed as a parked
// row under a pooled name, it would wake as an ordinary agent holding the
// manager's conversation and none of its scope (restoredName).
func TestAManagerRecordThatCannotHaveItsNameBackIsNotFiledUnderAnother(t *testing.T) {
	s := newServer(tempSocket(t))
	if _, err := s.names.claimManager(); err != nil {
		t.Fatalf("claim the manager's name: %v", err)
	}

	s.holdParked(parkedRecord{ID: idAlpha, Name: core.ManagerName, Dir: t.TempDir(), Parked: time.Now(), Left: leftIdle})

	if a, ok := s.agent(idAlpha); ok {
		t.Errorf("the manager's conversation is a parked row named %q", a.name)
	}
	rec, ok := s.parked.record(idAlpha)
	if !ok || rec.Left != "" {
		t.Errorf("the book holds %+v (kept: %v), want the record with its mark spent", rec, ok)
	}
}

// A ⌃Q landing while a reopen is still waking the fleet leaves what it had not
// reached as the last quit left it: the launches the quit refuses are no reason
// to spend their marks, or the next reopen brings back only the agents this one did.
func TestAQuitDuringAReopenKeepsTheMarksOfWhatItHadNotWoken(t *testing.T) {
	socket := tempSocket(t)
	ids := bookOf(t, socket, 24)
	fakeClaudeOnPath(t, reopenScript)
	d := startDaemonOn(t, socket)
	reopening, quitter := attach(t, socket), attach(t, socket)

	reopening.send(rpc.Frame{Kind: rpc.FrameReopen})
	until(t, "the first agent to be woken", func() bool {
		return len(quitter.status().Sessions) > 0
	})
	quitter.send(rpc.Frame{Kind: rpc.FrameParkAll})
	d.waitForExit(t)

	marks := bookedLeft(t, socket)
	for _, id := range ids {
		if mark, kept := marks[id]; !kept || mark == "" {
			t.Errorf("session %s is booked %q (kept: %v) after the quit: the mark a reopen had not reached was spent", id, mark, kept)
		}
	}
}

// An agent woken to continue and not yet given its history is idle by the state
// the roster draws, and a second ⌃Q then must not turn "working" into "idle": the
// continue it was owed is still owed.
func TestAnAgentWokenToContinueIsStillWorkingForTheNextQuit(t *testing.T) {
	socket := tempSocket(t)
	plantTranscript(t, idAlpha)
	leftFleet(t, socket, func(c *testClient) { busyAgent(t, c, idAlpha, "alex") })

	d := startDaemonOn(t, socket)
	c := attach(t, socket)
	c.send(rpc.Frame{Kind: rpc.FrameReopen})
	c.pollState(idAlpha, rpc.StateIdle) // woken, its continue held for a history nobody asks for
	c.send(rpc.Frame{Kind: rpc.FrameParkAll})
	d.waitForExit(t)

	if got := bookedLeft(t, socket)[idAlpha]; got != leftWorking {
		t.Errorf("the agent is booked %q, want %q: its continue was never sent", got, leftWorking)
	}
}
