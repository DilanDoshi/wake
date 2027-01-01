package daemon

// The daemon's resume "continue" waits out a turn claude started itself (a
// background shell's ending wakes it), as it waits out one Wake wrote: written into
// that turn it would be a second message read mid-answer. stateLocked read
// claude's own word already; the resume's readiness did not (BUG-109).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// limitSelfScript selects fakeLimitSelfTurn in runFakeClaude's switch.
	limitSelfScript = "limitself"
	// continuedInTurn is the file the fake makes if a "continue" reaches it while it
	// says it is running a turn of its own.
	continuedInTurn = "continued-in-turn"
)

// fakeLimitSelfTurn hits a usage limit on the first message it is written, then,
// on the test's word, begins a turn of its own that says running and nothing else,
// ends it on the next (its result first, its idle word on a third, as claude
// sends them), and answers every "continue" after that. A "continue" that reaches it mid-turn is
// not answered but noted.
func fakeLimitSelfTurn(sid string) int {
	lines := stdinLines()
	for line := range lines {
		if isUserLine(line) {
			break
		}
	}
	emitState(sid, "running")
	emitAPIError(sid, "rate_limit", os.Getenv(fakeLimitTextEnv))
	emitResult(sid)
	emitState(sid, "idle")

	waitForStateFile("start")
	emitState(sid, "running")
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for ended := false; !ended; {
		select {
		case line, open := <-lines:
			if !open {
				return 0
			}
			if strings.Contains(line, `"text":"continue"`) {
				touchStateFile(continuedInTurn)
			}
		case <-tick.C:
			_, err := os.Stat(filepath.Join(os.Getenv(fakeStateDirEnv), "end"))
			ended = err == nil
		}
	}
	emitResult(sid)
	waitForStateFile("idle") // the result and the idle word are two moments, the test's to place
	emitState(sid, "idle")

	for line := range lines {
		if strings.Contains(line, `"text":"continue"`) {
			emitState(sid, "running")
			emitText(sid, "resumed")
			emitResult(sid)
			emitState(sid, "idle")
		}
	}
	return 0
}

// claudeRunning is an agent a limit stopped that claude says began a turn of its own
// after the stop.
func claudeRunning(t *testing.T) *agent {
	t.Helper()
	hit := time.Now()
	a := stoppedAgent(t, hit)
	a.mu.Lock()
	a.claudeSaid, a.claudeBusyAt = core.SessionRunning, hit.Add(time.Second)
	a.mu.Unlock()
	return a
}

// The failed turn's own running word came before the stop, and nothing recorded says
// claude follows a limit's failure with idle: it must never hold the resume it caused.
func TestAFailedTurnsOwnRunningWordNeverHoldsItsResume(t *testing.T) {
	hit := time.Now()
	a := stoppedAgent(t, hit)
	a.mu.Lock()
	a.claudeSaid, a.claudeBusyAt = core.SessionRunning, hit.Add(-time.Second)
	a.mu.Unlock()
	s := newServer(tempSocket(t))
	if !s.register(a) {
		t.Fatal("register the stopped agent")
	}
	if stop := s.limited()[a]; !stop.ready {
		t.Error("a running word from before the stop holds its resume")
	}
	var ids []string
	a.sendResume(resumeCounter(stopAt(a), &ids))
	if len(ids) != 1 {
		t.Errorf("the resume was announced %d times, want 1", len(ids))
	}
}

func TestAResumeIsNotWrittenIntoATurnClaudeIsRunning(t *testing.T) {
	a := claudeRunning(t)
	var ids []string
	a.sendResume(resumeCounter(stopAt(a), &ids))
	if len(ids) != 0 {
		t.Errorf("a resume was announced %d times into a turn claude says it is running", len(ids))
	}
	if !a.usageStopped() {
		t.Error("the stop was spent by a resume that was never written: no later trigger would resume it")
	}
}

func TestAStoppedAgentIsNotReadyToResumeWhileClaudeRunsATurn(t *testing.T) {
	a := claudeRunning(t)
	s := newServer(tempSocket(t))
	if !s.register(a) {
		t.Fatal("register the stopped agent")
	}
	if stop := s.limited()[a]; stop.ready {
		t.Error("an agent claude says is running reads ready to resume: the goroutine would write into its turn")
	}
	a.mu.Lock()
	a.claudeSaid = core.SessionIdle
	a.mu.Unlock()
	if stop := s.limited()[a]; !stop.ready {
		t.Error("an agent claude says is idle reads not ready to resume")
	}
}

// End to end: the login that lifts the limit lands while claude runs a turn of its
// own, so the resume holds; claude's idle word is what lets it go out, since the
// turn's result, which also nudges the goroutine, comes before it. The hold is
// held deterministically by the unit pair above; here it is a bounded watch for an
// absence, and a machine slow enough to miss the login's resume only weakens it.
// What this proves alone is the idle word's nudge.
func TestAResumeWaitsForATurnClaudeStartedItselfAndGoesOutWhenItEnds(t *testing.T) {
	stateDir := t.TempDir()
	t.Setenv(fakeStateDirEnv, stateDir)
	configDir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", configDir)
	t.Setenv(fakeLimitTextEnv, noResetNamed)
	signIn(t, configDir, acctLimited, "1")
	fakeClaudeOnPath(t, limitSelfScript)
	d := startDaemon(t)
	c := attach(t, d.socket)
	stopOnLimit(t, c, idAlpha, "sydney")

	// The limit's turn also pushed working, and awaitState takes a held frame: left
	// in c.held it would end the wait below before the daemon read claude's running
	// word, and the login's resume (about 4 ms) beat that word (the fake's 5 ms poll).
	c.pollState(idAlpha, rpc.StateIdle) // the turn's result and its idle word are read
	c.held = nil
	touchStateFile("start")
	c.awaitState(idAlpha, rpc.StateWorking)
	signIn(t, configDir, "acct-b", "2")
	// A hold is an absence nothing marks, so it is watched for a bounded time, as
	// reopen_test.go's stays does: the login's resume has been tried and held.
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(stateDir, continuedInTurn)); err == nil {
		t.Fatal("a continue was written into a turn claude was running")
	}

	touchStateFile("end") // the turn's result: it nudges the goroutine, but claude has not said idle
	time.Sleep(300 * time.Millisecond)
	if _, err := os.Stat(filepath.Join(stateDir, continuedInTurn)); err == nil {
		t.Fatal("a continue was written after the turn's result but before claude said idle")
	}
	touchStateFile("idle")
	c.awaitResumed(idAlpha)
	c.awaitEvent(idAlpha, "resumed")
}
