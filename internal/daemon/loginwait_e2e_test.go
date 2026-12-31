package daemon

// The resume a login makes waits until the new login reads (the owner's
// 2026-12-21 report, BUG-83): Claude's config file names the new
// account before the credentials a running claude reads can be taken, so a
// "continue" sent at that write fails "Not logged in" and main chat has said
// "resumed". The daemon asks claude whether the login reads, in the agents'
// environment, before it writes the one "continue".

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// loginReadable is whether the fake's new login can be read: no file named, as in
// every test that is not about the wait, and it always can; a file named, and
// only once the file exists.
func loginReadable() bool {
	path := os.Getenv(fakeLoginFileEnv)
	if path == "" {
		return true
	}
	_, err := os.Stat(path)
	return err == nil
}

// fakeAuthStatus is `claude auth status --json`: with no login file named it says
// nothing at all, which the daemon reads as no answer; with one, signed in or
// out by whether the file exists, and one line more on a file beside it for every
// time it was asked, which is how a test counts the looks.
func fakeAuthStatus() int {
	path := os.Getenv(fakeLoginFileEnv)
	if path == "" {
		return 0
	}
	if os.Getenv(core.EnvAPIKey) != "" {
		noteFakeLine(".keyset") // the look ran with a credential from the environment
	}
	// Read before the look is counted: a login file made on seeing look n must not
	// change what look n said.
	signedIn := loginReadable()
	noteFakeLine(".asked") // last, so a test that waits for it sees the rest
	out, _ := json.Marshal(map[string]any{"loggedIn": signedIn, "authMethod": map[bool]string{true: "claude.ai", false: "none"}[signedIn]})
	fmt.Println(string(out))
	if !signedIn {
		return 1
	}
	return 0
}

// noteFakeLine adds a line to a file beside the login file, if one is named: how
// a test counts what reached the fake, since a turn to ask it would end the stop.
func noteFakeLine(suffix string) {
	path := os.Getenv(fakeLoginFileEnv)
	if path == "" {
		return
	}
	if f, err := os.OpenFile(path+suffix, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		_, _ = f.WriteString("x\n")
		_ = f.Close()
	}
}

// compressLoginWaits runs the looks at a test's pace, still growing.
func compressLoginWaits(t *testing.T) {
	t.Helper()
	was := loginWaits
	loginWaits = []time.Duration{20 * time.Millisecond, 40 * time.Millisecond, 80 * time.Millisecond, 160 * time.Millisecond}
	t.Cleanup(func() { loginWaits = was })
}

// counted is how many lines the fake noted in the file beside the login file.
func counted(loginFile, suffix string) int {
	raw, err := os.ReadFile(loginFile + suffix)
	if err != nil {
		return 0
	}
	return strings.Count(string(raw), "\n")
}

// looks is how many times the fake was asked whether the login reads.
func looks(loginFile string) int { return counted(loginFile, ".asked") }

// awaitLooks waits until the daemon has asked at least n times.
func awaitLooks(t *testing.T, loginFile string, n int) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for looks(loginFile) < n {
		if time.Now().After(deadline) {
			t.Fatalf("the daemon asked %d times whether the login reads, want %d", looks(loginFile), n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// A login whose credentials cannot be read yet is no reason to write the
// "continue": the daemon looks again, and writes it once, when they can.
func TestALoginsResumeWaitsUntilTheNewLoginReads(t *testing.T) {
	compressLoginWaits(t)
	// The second wait is the time the test has, after seeing look 2, to make the login
	// before look 3 reads it.
	loginWaits = []time.Duration{300 * time.Millisecond, 1500 * time.Millisecond, 1500 * time.Millisecond, 1500 * time.Millisecond}
	loginFile := filepath.Join(t.TempDir(), "login")
	t.Setenv(fakeLoginFileEnv, loginFile)
	c, dir := limitedFleet(t, noResetNamed)
	id := testSessionID("f1f1")
	stopOnLimit(t, c, id, "sydney")

	signIn(t, dir, "acct-b", "2") // the config names the new account; its credentials are not there
	awaitLooks(t, loginFile, 2)
	if n := counted(loginFile, ".continues"); n != 0 {
		t.Fatalf("%d continues reached the agent before its login read, want 0", n)
	}

	if err := os.WriteFile(loginFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	c.awaitResumed(id)
	if got := looks(loginFile); got != 3 { // the two before the login read, and the one that saw it
		t.Errorf("the daemon resumed after %d looks, want the first one that read the login (3)", got)
	}
	c.awaitEvent(id, "working as acct-b")
	time.Sleep(2 * loginWaits[0]) // a second continue, if one were coming, comes by now
	continuesSent(c, id, "continues=1 marked=1")
}

// A config write is not a reason to look: every running claude writes that file
// all day. Only the timer looks, and one look serves every agent a wait holds.
func TestAConfigWriteDuringAWaitDoesNotLookAndOneLookServesEveryAgent(t *testing.T) {
	compressLoginWaits(t)
	loginWaits = []time.Duration{400 * time.Millisecond, 400 * time.Millisecond, 400 * time.Millisecond, 400 * time.Millisecond}
	loginFile := filepath.Join(t.TempDir(), "login")
	t.Setenv(fakeLoginFileEnv, loginFile)
	c, dir := limitedFleet(t, noResetNamed)
	ids := []string{testSessionID("f6f6"), testSessionID("f7f7"), testSessionID("f8f8")}
	for i, name := range []string{"sydney", "maya", "kit"} {
		stopOnLimit(t, c, ids[i], name)
	}

	signIn(t, dir, "acct-b", "2")
	awaitLooks(t, loginFile, 1)
	for i := range 6 {
		signIn(t, dir, "acct-b", strconv.Itoa(10+i)) // the file moves, the account does not
	}
	time.Sleep(150 * time.Millisecond)
	if got := looks(loginFile); got != 1 {
		t.Fatalf("%d looks for three agents and six config writes, want the one", got)
	}

	if err := os.WriteFile(loginFile, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		c.awaitResumed(id)
	}
	if got := looks(loginFile); got != 2 {
		t.Errorf("%d looks in all, want 2: the first, and the one that read the login for all three", got)
	}
}

// A login that never reads is looked at len(loginWaits) times, and resumed once the
// last wait is out: the daemon never holds an agent past it, and BUG-64's retries
// take over from there.
func TestALoginThatNeverReadsIsResumedAfterTheLastLook(t *testing.T) {
	compressLoginWaits(t)
	compressRetries(t)
	loginFile := filepath.Join(t.TempDir(), "login")
	t.Setenv(fakeLoginFileEnv, loginFile)
	c, dir := limitedFleet(t, noResetNamed)
	id := testSessionID("f2f2")
	stopOnLimit(t, c, id, "sydney")

	signIn(t, dir, "acct-b", "2")
	c.awaitResumed(id)
	if got, want := looks(loginFile), len(loginWaits); got != want {
		t.Errorf("the daemon looked %d times before it resumed, want %d", got, want)
	}
	c.awaitEvent(id, notLoggedIn)
}

// The look runs as the agents do: wake --no-api-key keeps ANTHROPIC_API_KEY from
// them, so it keeps it from the look too, and without the switch the look has it.
func TestTheLookRunsInTheAgentsEnvironment(t *testing.T) {
	for _, tc := range []struct {
		name  string
		noKey bool
		want  int
	}{{"with the key", false, 1}, {"with --no-api-key", true, 0}} {
		t.Run(tc.name, func(t *testing.T) {
			compressLoginWaits(t)
			loginFile := filepath.Join(t.TempDir(), "login")
			t.Setenv(fakeLoginFileEnv, loginFile)
			t.Setenv(core.EnvAPIKey, "sk-ant-not-a-key")
			c, dir := limitedFleet(t, noResetNamed)
			if tc.noKey {
				c.send(rpc.Frame{Kind: rpc.FrameNoAPIKey})
			}
			id := testSessionID("f3f3")
			stopOnLimit(t, c, id, "sydney")

			signIn(t, dir, "acct-b", "2")
			awaitLooks(t, loginFile, 1)
			if got := counted(loginFile, ".keyset"); got < tc.want || tc.want == 0 && got != 0 {
				t.Errorf("%d looks held the key, want %d", got, tc.want)
			}
		})
	}
}

// A wait whose login is no longer the one signed in - the operator went back to
// the limited account - ends: the stop is left to its reset or the next login, and
// the daemon neither looks again nor resumes. The waits are long beside the config
// write, so the return is read at the second look and not after the last.
func TestAWaitEndsWhenTheLimitedAccountIsSignedInAgain(t *testing.T) {
	compressLoginWaits(t)
	loginWaits = []time.Duration{300 * time.Millisecond, 300 * time.Millisecond, 300 * time.Millisecond, 300 * time.Millisecond}
	loginFile := filepath.Join(t.TempDir(), "login")
	t.Setenv(fakeLoginFileEnv, loginFile)
	c, dir := limitedFleet(t, noResetNamed)
	id := testSessionID("f4f4")
	stopOnLimit(t, c, id, "sydney")

	signIn(t, dir, "acct-b", "2")
	awaitLooks(t, loginFile, 1)
	signIn(t, dir, acctLimited, "3")
	time.Sleep(3 * loginWaits[0]) // past the second look, and the third
	if got := looks(loginFile); got != 1 {
		t.Errorf("the daemon looked %d times, want the one before the account went back", got)
	}
	if n := counted(loginFile, ".continues"); n != 0 {
		t.Errorf("%d continues reached an agent whose limited account is signed in", n)
	}
}

// The daemon ending in the middle of a look is not an answer: nothing is resumed
// for agents that are about to be parked.
func TestALookTheDaemonEndsResumesNothing(t *testing.T) {
	a := stoppedAgent(t, time.Now())
	s := fleetOf(t, a)
	held := s.limited()
	close(s.done)
	s.resumeWhenLoginReads(held)
	select {
	case <-a.in:
		t.Error("a resume was queued after the daemon ended")
	default:
	}
}

// A stop that has waited out every wait goes without another look, whatever one
// would say: it is a process nobody would learn anything from.
func TestAStopThatWaitedOutEveryWaitIsResumedWithoutALook(t *testing.T) {
	loginFile := filepath.Join(t.TempDir(), "login")
	t.Setenv(fakeLoginFileEnv, loginFile)
	a := stoppedAgent(t, time.Now())
	a.limit.looks = len(loginWaits)
	s := fleetOf(t, a)
	s.resumeWhenLoginReads(s.limited())
	if got := looks(loginFile); got != 0 {
		t.Errorf("a stop with no wait left was looked at %d times", got)
	}
	if n := queuedResumes(a); n != 1 {
		t.Errorf("the stop got %d resumes, want 1", n)
	}
}
