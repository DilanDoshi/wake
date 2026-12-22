package daemon

// The login look's decisions, one at a time: what ends a wait, what sets the next
// one, what a look is held to (logincheck.go). The e2e tests in loginwait_e2e_test.go
// show the whole; these hold each condition, since an e2e that resumes at the end
// cannot tell a wait that ended too early from one that ran its course.

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

// The schedule is the one the docs state, and a look cannot outlast it: tests run
// their own, so this is the one place the production values are asserted.
func TestTheLoginWaitsAreTwoToSixteenSecondsAndALookIsBounded(t *testing.T) {
	want := []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}
	var all time.Duration
	for i, d := range loginWaits {
		if i >= len(want) || d != want[i] {
			t.Fatalf("loginWaits are %v, want %v", loginWaits, want)
		}
		all += d
	}
	if len(loginWaits) != len(want) || all > 30*time.Second {
		t.Errorf("loginWaits are %v (%v in all), want %v within 30s", loginWaits, all, want)
	}
	if authDeadline > 5*time.Second {
		t.Errorf("one look may take %v, want at most 5s", authDeadline)
	}
}

// A wait is set and ended only for the stop it belongs to: a newer stop that
// replaced it keeps its own.
func TestAWaitIsSetAndEndedOnlyForItsOwnStop(t *testing.T) {
	a := stoppedAgent(t, time.Now())
	at := stopAt(a)
	other, look := at.Add(time.Second), time.Now().Add(time.Hour)

	a.waitForLogin(other, look)
	if !a.limit.look.IsZero() || a.limit.looks != 0 {
		t.Fatalf("a wait set for another stop landed on this one: %+v", a.limit)
	}
	a.waitForLogin(at, look)
	if !a.limit.look.Equal(look) || a.limit.looks != 1 {
		t.Fatalf("a wait set for this stop read %v, %d looks", a.limit.look, a.limit.looks)
	}
	a.endLoginWait(other)
	if a.limit.look.IsZero() {
		t.Fatal("the end of another stop's wait ended this one's")
	}
	a.endLoginWait(at)
	if !a.limit.look.IsZero() || a.limit.looks != 0 {
		t.Errorf("the end of this stop's wait left %v, %d looks", a.limit.look, a.limit.looks)
	}
}

// Each look sets the next after the next wait, counted from the clock the daemon
// reads: the first after 2 s, the second after 4.
func TestEachLookSetsTheNextAfterTheNextWait(t *testing.T) {
	t.Setenv(fakeLoginFileEnv, filepath.Join(t.TempDir(), "never")) // not signed in
	fixed := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	was := limitClock
	limitClock = func() time.Time { return fixed }
	t.Cleanup(func() { limitClock = was })
	a := stoppedAgent(t, fixed)
	s := fleetOf(t, a)

	for i, wait := range loginWaits {
		s.resumeWhenLoginReads(s.limited())
		if want := fixed.Add(wait); !a.limit.look.Equal(want) || a.limit.looks != i+1 {
			t.Fatalf("look %d set the next at %v (%d looks), want %v", i+1, a.limit.look, a.limit.looks, want)
		}
	}
}

// resumeLooks holds a look to its time, to the stop being ready, and to the login
// still being another account's than the stop's.
func TestALookIsHeldToItsTimeToReadinessAndToTheAccountItWaitedOn(t *testing.T) {
	waiting := func(t *testing.T) (*server, *agent, string) {
		a := stoppedAgent(t, time.Now())
		dir := os.Getenv("CLAUDE_CONFIG_DIR")
		signIn(t, dir, "acct-b", "2")
		a.limit.looks, a.limit.look = 1, time.Now().Add(-time.Second)
		return fleetOf(t, a), a, dir
	}
	cases := []struct {
		name    string
		prepare func(*testing.T, *agent, string)
		resumed bool // otherwise ended or held
		ended   bool
	}{
		{"it is due and the login is another's", func(*testing.T, *agent, string) {}, true, false},
		{"it is not yet due", func(_ *testing.T, a *agent, _ string) { a.limit.look = time.Now().Add(time.Hour) }, false, false},
		{"the agent is busy", func(_ *testing.T, a *agent, _ string) { a.owed = true }, false, false},
		{"the limited account is signed in again", func(t *testing.T, _ *agent, dir string) { signIn(t, dir, "acct-a", "3") }, false, true},
		{"no account is signed in", func(t *testing.T, _ *agent, dir string) {
			if err := os.Remove(filepath.Join(dir, ".claude.json")); err != nil {
				t.Fatal(err)
			}
		}, false, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s, a, dir := waiting(t)
			tc.prepare(t, a, dir)
			held := a.limit.look
			s.resumeLooks(time.Now())
			switch n := queuedResumes(a); {
			case tc.resumed && n != 1:
				t.Errorf("the look queued %d resumes, want 1", n)
			case !tc.resumed && n != 0:
				t.Errorf("the look queued %d resumes, want none", n)
			}
			switch {
			case tc.ended && (!a.limit.look.IsZero() || a.limit.looks != 0):
				t.Errorf("the wait was left as %v, %d looks, want it ended", a.limit.look, a.limit.looks)
			case !tc.ended && !tc.resumed && !a.limit.look.Equal(held):
				t.Errorf("the wait moved from %v to %v, want it held", held, a.limit.look)
			}
		})
	}
}

// A newer login supersedes the retry the last one's failure armed: the retry would
// write a "continue" the new login's look is holding back, and being in the past it
// would also keep the resume goroutine's timer firing.
func TestALoginsLookSupersedesThePendingRetry(t *testing.T) {
	la := losAngeles(t)
	after := time.Date(2026, 11, 6, 14, 44, 0, 0, la)
	a := resumed(t, byLogin)
	failedAt(a, noLogin, after)
	if a.limit.retry.IsZero() || a.limit.tries != 1 {
		t.Fatalf("the failed resume armed %+v, want a retry", a.limit)
	}

	t.Setenv(fakeLoginFileEnv, filepath.Join(t.TempDir(), "never")) // the next login is not signed in yet
	signIn(t, os.Getenv("CLAUDE_CONFIG_DIR"), "acct-c", "3")
	s := fleetOf(t, a)
	s.resumeOnLogin()
	if !a.limit.retry.IsZero() || a.limit.tries != 0 || a.limit.look.IsZero() {
		t.Fatalf("the look left %+v, want the retry gone and the look set", a.limit)
	}
	s.resumeDue(after.Add(time.Hour))
	if n := queuedResumes(a); n != 0 {
		t.Errorf("a retry wrote %d continues while the new login's look was pending", n)
	}
}
