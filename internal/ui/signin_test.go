package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// A machine whose claude is not signed in gets the room all the same, with a
// warning pinned under the timed notices: the manager would answer every message
// "Not logged in", and nothing else says so before somebody types. The pin is
// lifted on proof of a sign-in and never by a clock.

const (
	// signInWords is the wording Dilan is shown. A test holds it, so an edit is a
	// decision and not a drift.
	signInWords = "Claude Code is not signed in. Run claude auth login in a terminal, or /login"

	// signedInJSON is `claude auth status --json` for a machine that is signed in.
	signedInJSON = `{"loggedIn":true,"authMethod":"claude.ai"}`
)

// idleWatch is a config watch that never fires, and whether it was stopped.
func idleWatch() (SignInWatch, <-chan struct{}) {
	stopped := make(chan struct{})
	return func() (<-chan struct{}, func()) { return nil, func() { close(stopped) } }, stopped
}

// fakeClaude puts a `claude` first on PATH that answers every run with out, and
// returns the arguments of each run so far.
func fakeClaude(t *testing.T, out string) func() []string {
	t.Helper()
	dir := t.TempDir()
	log := filepath.Join(dir, "runs")
	script := "#!/bin/sh\necho \"$*\" >> '" + log + "'\ncat <<'WAKE_FAKE_END'\n" + out + "\nWAKE_FAKE_END\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return func() []string {
		raw, _ := os.ReadFile(log)
		return strings.FieldsFunc(string(raw), func(r rune) bool { return r == '\n' })
	}
}

// signedOutRoom is a room whose startup check has just said signed out.
func signedOutRoom(t *testing.T) App {
	t.Helper()
	watch, _ := idleWatch()
	a := twoAgents(t).WithSignInWatch(watch)
	m, _ := a.Update(signInCheckedMsg{Text: loggedOutJSON})
	return m.(App)
}

func TestASignedOutCheckPinsTheWarningAndNothingTimesIt(t *testing.T) {
	a := twoAgents(t)
	ticks := recordNoticeTicks(t)
	watch, _ := idleWatch()
	m, _ := a.WithSignInWatch(watch).Update(signInCheckedMsg{Text: loggedOutJSON})
	got := m.(App)

	if row := stripANSI(got.noticeLine()); !strings.Contains(row, signInWords) {
		t.Fatalf("a signed-out check pinned %q, want a row naming %q", row, signInWords)
	}
	// It is not a notice, so it has no linger: an expiry of anything else, and any
	// number of further messages, leave it standing.
	for range 3 {
		m, _ = got.Update(nudge{})
		got = m.(App)
	}
	m, _ = got.Update(noticeExpiredMsg{seq: 1})
	if row := stripANSI(m.(App).noticeLine()); !strings.Contains(row, signInWords) {
		t.Errorf("the pin did not outlast a notice's expiry: %q", row)
	}
	if len(*ticks) != 0 {
		t.Errorf("the pin armed %d timers; nothing here may run on a clock", len(*ticks))
	}
}

func TestAnyOtherAnswerPinsNothing(t *testing.T) {
	for name, text := range map[string]string{
		"signed in":              signedInJSON,
		"signed in by key":       `{"loggedIn":true,"authMethod":"api_key"}`,
		"claude is not found":    "sh: claude: command not found",
		"nothing":                "",
		"a claude too old":       "error: unknown command 'auth'",
		"another object":         `{"type":"system","subtype":"init"}`,
		"a loggedIn that is not": `{"loggedIn":"no"}`,
	} {
		watch, _ := idleWatch()
		m, cmd := twoAgents(t).WithSignInWatch(watch).Update(signInCheckedMsg{Text: text})
		if row := m.(App).noticeLine(); row != "" {
			t.Errorf("%s: pinned %q, want no row", name, stripANSI(row))
		}
		if cmd != nil {
			t.Errorf("%s: started a config watch for a machine that is not signed out", name)
		}
	}
}

// The pin is under the timed notices: while one stands it is the row, and the
// pin is what the row falls back to.
func TestATimedNoticeShowsOverThePinAndThePinReturns(t *testing.T) {
	a := signedOutRoom(t)
	notice.Report("attached to @alex")
	if row := stripANSI(a.noticeLine()); !strings.Contains(row, "attached to @alex") || strings.Contains(row, signInWords) {
		t.Fatalf("a fresher notice did not take the row: %q", row)
	}
	n, _ := notice.Latest()
	notice.ClearIf(n.Seq)
	if row := stripANSI(a.noticeLine()); !strings.Contains(row, signInWords) {
		t.Errorf("the pin did not come back once the notice cleared: %q", row)
	}
}

// Signed out is why an agent fails "Not logged in", so the pin that says what to
// do comes first, and the agent's own pin is what is left once it clears.
func TestTheSignInPinComesBeforeAnAgentsAPIFailurePin(t *testing.T) {
	a := reportStates(signedOutRoom(t), map[string]string{"s1": rpc.StateIdle})
	a = a.apply(apiErrorFrame("s1", "Not logged in · Please run /login"))
	if got := a.pinnedNotice(); got != signInWords {
		t.Fatalf("with both pinned the row says %q, want the sign-in words", got)
	}
	got := a.signInProved().pinnedNotice()
	if !strings.Contains(got, "Not logged in") || strings.Contains(got, signInWords) {
		t.Errorf("after the sign-in cleared the agent's own pin should remain: %q", got)
	}
}

// Fits the row at 80 columns, 78 of them the frame's, whole: a cut inside the
// command would read as a shorter command.
func TestTheSignInPinFitsAnEightyColumnWindowWhole(t *testing.T) {
	a := signedOutRoom(t).withSize(78, 24)
	row := stripANSI(a.noticeLine())
	if row != noticePrefix+signInWords {
		t.Errorf("at 80 columns the row reads %q, want the whole pin %q", row, noticePrefix+signInWords)
	}
}

// Each of the three proofs lifts it. The fourth thing - time - does not.
func TestAProofOfSignInLiftsThePin(t *testing.T) {
	for name, prove := range map[string]func(App) App{
		"/login says signed in": func(a App) App { return a.authResult(authResultMsg{ID: "", Text: signedInJSON}) },
		"an agent's turn the API accepted": func(a App) App {
			return a.apply(healthyTurn("s2"))
		},
		"a usage limit, which only a login the API knows is told": func(a App) App {
			return a.apply(usageLimitFrame("s1"))
		},
		"the config watch's own proof": func(a App) App {
			m, _ := a.Update(signInProvedMsg{})
			return m.(App)
		},
	} {
		a := reportStates(signedOutRoom(t), map[string]string{"s1": rpc.StateIdle, "s2": rpc.StateIdle})
		if a.pinnedNotice() == "" {
			t.Fatalf("%s: the room has no pin to lift", name)
		}
		// Not necessarily an empty row: a usage limit pins itself as it proves it.
		if got := prove(a).pinnedNotice(); strings.Contains(got, signInWords) {
			t.Errorf("%s: the pin stands: %q", name, got)
		}
	}
}

func TestSomethingThatProvesNothingLeavesThePin(t *testing.T) {
	a := reportStates(signedOutRoom(t), map[string]string{"s1": rpc.StateIdle, "s2": rpc.StateIdle})
	local := healthyTurn("s2")
	local.Event.LocalCommand = true // claude's own reply to /context: no inference, works signed out
	for name, got := range map[string]App{
		"/login says signed out":  a.authResult(authResultMsg{ID: "", Text: loggedOutJSON}),
		"/login could not read":   a.authResult(authResultMsg{ID: "", Text: "claude: command not found"}),
		"a local command's reply": a.apply(local),
		"another failed turn":     a.apply(apiErrorFrame("s2", "Not logged in")),
	} {
		if !strings.Contains(got.pinnedNotice(), signInWords) {
			t.Errorf("%s lifted the pin: %q", name, got.pinnedNotice())
		}
	}
}

// A room nobody wired a watch into - every test but cmd/wake's - runs no check.
func TestARoomWithNoSignInWatchChecksNothing(t *testing.T) {
	fakeClaude(t, loggedOutJSON)
	if cmd := twoAgents(t).checkSignIn(); cmd != nil {
		t.Error("a room with no watch set a check off")
	}
}

// The check is the question /login asks, through the same bounded shell, and
// its answer is what the room folds.
func TestTheCheckAsksClaudeForItsAuthStatus(t *testing.T) {
	runs := fakeClaude(t, loggedOutJSON)
	watch, _ := idleWatch()
	cmd := twoAgents(t).WithSignInWatch(watch).checkSignIn()
	if cmd == nil {
		t.Fatal("a room with a watch set no check off")
	}
	msg, ok := cmd().(signInCheckedMsg)
	if !ok || !strings.Contains(msg.Text, `"loggedIn"`) {
		t.Fatalf("the check answered %#v, want claude's status as text", cmd)
	}
	if got := strings.Join(runs(), " "); got != "auth status --json" {
		t.Errorf("the check ran claude with %q, want `auth status --json`", got)
	}
}

// sendChange is one config change into the waiter, which takes it only between
// handlings. Bounded, so a waiter that has gone away fails the test and does not
// hang it.
func sendChange(t *testing.T, changes chan<- struct{}) {
	t.Helper()
	select {
	case changes <- struct{}{}:
	case <-time.After(10 * time.Second):
		t.Fatal("the waiter took no change")
	}
}

// awaitConfig runs the waiter a signed-out check returns, and gives back what it
// answers.
func awaitConfig(t *testing.T, cmd tea.Cmd) <-chan tea.Msg {
	t.Helper()
	if cmd == nil {
		t.Fatal("a signed-out check started no watch")
	}
	got := make(chan tea.Msg, 1)
	go func() { got <- cmd() }()
	return got
}

func awaitMsg(t *testing.T, what string, ch <-chan tea.Msg) tea.Msg {
	t.Helper()
	select {
	case m := <-ch:
		return m
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: nothing came back", what)
		return nil
	}
}

// A change to Claude's config file is a login only when it names an account, so
// claude's own rewrites of the file - every process does - cost a file read and
// never a claude run, and the check that says so cannot loop on its own writes.
func TestTheWatchLiftsThePinOnceTheConfigNamesAnAccountAndClaudeConfirmsIt(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	runs := fakeClaude(t, signedInJSON)
	config := filepath.Join(dir, ".claude.json")

	// Unbuffered: a send is taken only when the waiter has finished the last one.
	changes := make(chan struct{})
	stopped := make(chan struct{})
	watch := func() (<-chan struct{}, func()) { return changes, func() { close(stopped) } }

	_, cmd := twoAgents(t).WithSignInWatch(watch).Update(signInCheckedMsg{Text: loggedOutJSON})
	got := awaitConfig(t, cmd)

	// A rewrite that names no account is read and does not ask claude: the second
	// send is only taken once the first has been handled.
	if err := os.WriteFile(config, []byte(`{"numStartups":3}`), 0o600); err != nil {
		t.Fatal(err)
	}
	sendChange(t, changes)
	sendChange(t, changes)
	if n := len(runs()); n != 0 {
		t.Fatalf("a rewrite naming no account ran claude %d times", n)
	}

	// A login names one. Nudge until the waiter answers: it may already have read
	// the new file while handling the last change.
	if err := os.WriteFile(config, []byte(`{"oauthAccount":{"accountUuid":"a1"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	var msg tea.Msg
	for msg == nil {
		select {
		case changes <- struct{}{}:
		case msg = <-got:
		case <-time.After(10 * time.Second):
			t.Fatal("a config naming an account, with claude signed in, never answered")
		}
	}
	if _, ok := msg.(signInProvedMsg); !ok {
		t.Fatalf("the waiter answered %#v, want the proof", msg)
	}
	if n := len(runs()); n == 0 {
		t.Error("the proof was taken without asking claude")
	}
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Error("the watch was not stopped once it had its proof")
	}
}

// An account the config names that claude still calls signed out is no proof.
func TestAConfigNamingAnAccountThatClaudeCallsSignedOutIsNoProof(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	runs := fakeClaude(t, loggedOutJSON)
	if err := os.WriteFile(filepath.Join(dir, ".claude.json"), []byte(`{"oauthAccount":{"accountUuid":"a1"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	changes := make(chan struct{}) // unbuffered: the second send is taken after the first is handled
	stopped := make(chan struct{})
	watch := func() (<-chan struct{}, func()) { return changes, func() { close(stopped) } }

	m, cmd := twoAgents(t).WithSignInWatch(watch).Update(signInCheckedMsg{Text: loggedOutJSON})
	got := awaitConfig(t, cmd)
	sendChange(t, changes)
	sendChange(t, changes)
	if n := len(runs()); n == 0 {
		t.Fatal("claude was never asked")
	}
	select {
	case msg := <-got:
		t.Fatalf("a signed-out claude was taken as proof: %#v", msg)
	default:
	}
	// The pin lifts some other way, and the waiter ends and lets the watch go.
	m.(App).signInProved()
	if msg := awaitMsg(t, "the waiter after another proof", got); msg != nil {
		t.Errorf("the waiter answered %#v after the pin was lifted elsewhere", msg)
	}
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Error("the watch was not stopped when the pin was lifted elsewhere")
	}
}

// Whoever proves it first ends the watch: a turn that goes through, say, while
// the waiter is parked on a channel nothing will write to.
func TestAnotherProofEndsTheWatchWithoutAChange(t *testing.T) {
	changes := make(chan struct{})
	stopped := make(chan struct{})
	watch := func() (<-chan struct{}, func()) { return changes, func() { close(stopped) } }
	a := reportStates(twoAgents(t).WithSignInWatch(watch), map[string]string{"s1": rpc.StateIdle, "s2": rpc.StateIdle})
	m, cmd := a.Update(signInCheckedMsg{Text: loggedOutJSON})
	got := awaitConfig(t, cmd)

	m.(App).apply(healthyTurn("s2"))
	if msg := awaitMsg(t, "the waiter", got); msg != nil {
		t.Errorf("the waiter answered %#v, want to end silently", msg)
	}
	select {
	case <-stopped:
	case <-time.After(10 * time.Second):
		t.Error("the watch outlived the pin")
	}
}
