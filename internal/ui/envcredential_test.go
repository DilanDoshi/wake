package ui

// A key or token in the environment that started the fleet outranks the claude.ai
// login in every agent, so when the API rejects it /reauth restarts a process
// that inherits the same environment and fails again. These tests hold the three
// things that follow: the failed turn says whose fault it is, the fleet says
// once that it runs on an environment credential at all, and /status names the
// login each agent has. The recordings are testdata/stream/api-error-env-key.jsonl
// and api-error-env-token.jsonl (claude 2.1.352, a bad credential, no spend).

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	envKey   = "ANTHROPIC_API_KEY"
	envToken = "ANTHROPIC_AUTH_TOKEN"
)

// reportCredentials folds a report of a fleet called fleet in which each named
// session is working and says its login came from the given credential.
func reportCredentials(a App, fleet string, creds map[string]string) App {
	st := rpc.Status{Running: true, Fleet: fleet}
	for _, id := range []string{"s1", "s2"} {
		if cred, ok := creds[id]; ok {
			st.Sessions = append(st.Sessions, rpc.SessionStatus{ID: id, Name: map[string]string{"s1": "alex", "s2": "bea"}[id],
				State: rpc.StateWorking, Credential: cred})
		}
	}
	return a.applyStatus(&st)
}

// replayRecording feeds s1 what the daemon fans out of a recording: everything
// but the handshake's reply, which is the daemon's alone.
func replayRecording(t *testing.T, a App, name string) App {
	t.Helper()
	for _, line := range fixtureLines(t, name) {
		evs, err := core.DecodeLine([]byte(line))
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		for _, ev := range evs {
			if ev.Kind == core.KindControlReceipt {
				continue
			}
			ev.SessionID = "s1"
			a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &ev})
		}
	}
	return a
}

// The failing turn's own init names the key, so the very first failure is told
// for what it is: no /reauth, no mark for it, and the pin names the fix.
func TestARecordedEnvKeyFailureNamesTheKeyAndNeverSendsAnyoneToReauth(t *testing.T) {
	a := reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": ""})
	a, _ = replayRecording(t, a, "api-error-env-key.jsonl").settle()

	said := latestNotice(t)
	for _, want := range []string{"@alex", envKey + " is rejected", "⌃Q⌃Q", "wake --fleet sing-dev"} {
		if !strings.Contains(said, want) {
			t.Errorf("the notice lacks %q: %q", want, said)
		}
	}
	if strings.Contains(said, reauthVerb) {
		t.Errorf("the notice sends the operator to %s, which restarts onto the same environment: %q", reauthVerb, said)
	}
	if _, marked := a.authFailed["s1"]; marked {
		t.Error("the failure marked s1 for /reauth: a restart cannot change what the daemon's environment holds")
	}
	if got := a.pinnedNotice(); got == "" || !strings.Contains(said, got) {
		t.Errorf("the pin says %q, the notice %q: a standing condition is pinned as it was first said", got, said)
	}
}

// Parking helps nothing here: a woken process inherits the same environment and
// fails the same way, and then waits for /login alone, which cannot fix it.
func TestAnEnvKeyFailureIsNeverCountedOrParked(t *testing.T) {
	for _, cred := range []string{envKey, envToken} {
		a := reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": cred})
		for range authRetryParkAttempt + 2 {
			a, _ = a.apply(apiErrorFrame("s1", "Invalid API key · Fix external API key")).settle()
		}
		if _, parking := a.parking["s1"]; parking {
			t.Errorf("%s: s1 was auto-parked after repeated rejections", cred)
		}
		if n := a.authFailRetries["s1"]; n != 0 {
			t.Errorf("%s: %d rejections counted towards an auto-park", cred, n)
		}
	}
}

// Only init names the key, so a token fleet is told by the handshake's reply, which the
// daemon reports: the failure after it names the token.
func TestAnAuthTokenFailureNamesTheToken(t *testing.T) {
	a := reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": envToken})
	_, _ = a.apply(apiErrorFrame("s1", "Failed to authenticate. API Error: 401 Invalid bearer token")).settle()
	if said := latestNotice(t); !strings.Contains(said, envToken) || strings.Contains(said, envKey) {
		t.Errorf("the notice for a rejected token names the wrong variable: %q", said)
	}
}

// The old behaviour stays for every login that is not an environment
// credential, and for one nobody has said yet: marked, counted, /reauth named.
func TestAFailureOnAnyOtherLoginStillOffersReauth(t *testing.T) {
	for _, cred := range []string{"", core.CredentialNone, "apiKeyHelper"} {
		a := reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": cred})
		a, _ = a.apply(apiErrorFrame("s1", "Not logged in · Please run /login")).settle()
		if !strings.Contains(latestNotice(t), reauthVerb) {
			t.Errorf("credential %q: the notice no longer names %s: %q", cred, reauthVerb, latestNotice(t))
		}
		if _, marked := a.authFailed["s1"]; !marked {
			t.Errorf("credential %q: s1 was not marked for /reauth", cred)
		}
	}
}

// A socket set by hand names no fleet, so the way back is a bare `wake` there.
func TestAHandSetSocketFleetIsToldToReopenWithoutAFleetName(t *testing.T) {
	a := reportCredentials(twoAgents(t), "", map[string]string{"s1": envKey})
	_, _ = a.apply(apiErrorFrame("s1", "Invalid API key · Fix external API key")).settle()
	if said := latestNotice(t); strings.Contains(said, "--fleet") || !strings.Contains(said, "then wake") {
		t.Errorf("a fleet with no name is told %q", said)
	}
}

// The pin goes when the agent proves the login works, as any other pin does.
func TestAnEnvKeyPinLiftsWhenATurnGoesThrough(t *testing.T) {
	a := reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": envKey})
	a, _ = a.apply(apiErrorFrame("s1", "Invalid API key · Fix external API key")).settle()
	if a.pinnedNotice() == "" {
		t.Fatal("nothing was pinned")
	}
	a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: "ok"}})
	if got := a.pinnedNotice(); got != "" {
		t.Errorf("a turn the API accepted left %q pinned", got)
	}
}

// A park or a wake is no step towards a changed environment, so the pin reads as
// it was said whatever the agent's state - never as "/resume to bring it back",
// which would send the operator to wake a process that fails the same way.
func TestAnEnvKeyPinIsDrawnAsSaidWhateverTheAgentsState(t *testing.T) {
	a := reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": envKey})
	a, _ = a.apply(apiErrorFrame("s1", "Invalid API key · Fix external API key")).settle()
	want := a.pinnedNotice()
	if want == "" {
		t.Fatal("nothing was pinned")
	}
	parked := rpc.Status{Running: true, Fleet: "sing-dev", Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "alex", State: rpc.StateParked, Credential: envKey}}}
	a = a.applyStatus(&parked)
	if got := a.pinnedNotice(); got != want || strings.Contains(got, resumeVerb) {
		t.Errorf("a parked agent's pin reads %q, want it as said: %q", got, want)
	}
}

// frameAt80 is the width the frame has in an 80-column window: the margins are
// taken off it (window.go), so a test sized to 80 would be two columns generous.
const frameAt80 = 80 - 2*SideMargin

// at80 is twoAgents sized to that frame from the start. It has to be the first
// size: a later one only pends behind the resize settle, leaving the row cut at
// twoAgents' 200 columns, where no wording could fail.
func at80(t *testing.T) App {
	t.Helper()
	fresh(t)
	a := dmApp(newRecorder(t), Stream{}, "s1", "alex").withAgents("alex", "bea").withSize(frameAt80, 24)
	if got := a.noticeWidth(); got != frameAt80 {
		t.Fatalf("the notice row is %d columns, want the frame's %d: the test would cut nothing", got, frameAt80)
	}
	return a
}

// The row is one line cut to the window: the cause and the first step must be
// on it at 80 columns, since the pin stands until the operator acts on it.
func TestTheEnvKeyHintShowsItsCauseAndFirstStepIn80Columns(t *testing.T) {
	a := reportCredentials(at80(t), "sing-dev", map[string]string{"s1": envKey})
	a, _ = a.apply(apiErrorFrame("s1", "Invalid API key · Fix external API key")).settle()
	row := stripANSI(a.noticeRow(a.pinnedNotice()))
	for _, want := range []string{envKey, "⌃Q⌃Q"} {
		if !strings.Contains(row, want) {
			t.Errorf("at 80 columns the row lacks %q: %q", want, row)
		}
	}
}

// The auth token is named by the handshake alone: its init says "none", so the
// recording replayed here must not let that init erase what the report said.
func TestARecordedAuthTokenFailureKeepsTheTokenThroughItsInitSayingNone(t *testing.T) {
	a := reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": envToken})
	a, _ = replayRecording(t, a, "api-error-env-token.jsonl").settle()

	if said := latestNotice(t); !strings.Contains(said, envToken+" is rejected") {
		t.Errorf("the notice for a rejected token after an init saying none: %q", said)
	}
	if _, marked := a.authFailed["s1"]; marked {
		t.Error("a rejected token was marked for /reauth because its init said none")
	}
}

// A report that has not heard says nothing, and does not blank what an init named.
func TestAReportThatHasNotHeardDoesNotBlankWhatAnInitNamed(t *testing.T) {
	a := reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": ""})
	init := core.Event{Kind: core.KindSystem, SessionID: "s1", Session: &core.SessionFacts{Model: "m", KeySource: envKey}}
	a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &init})
	a = reportCredentials(a, "sing-dev", map[string]string{"s1": ""})
	_, _ = a.apply(apiErrorFrame("s1", "Invalid API key · Fix external API key")).settle()
	if said := latestNotice(t); !strings.Contains(said, envKey+" is rejected") {
		t.Errorf("a report that named no credential blanked the init's: %q", said)
	}
}

// The pin stands until a turn goes through, so it follows a /wake-name: it names the
// fleet as it is now, not as it was when the failure came.
func TestAnEnvKeyPinNamesTheFleetAsItIsNow(t *testing.T) {
	a := reportCredentials(twoAgents(t), "old-name", map[string]string{"s1": envKey})
	a, _ = a.apply(apiErrorFrame("s1", "Invalid API key · Fix external API key")).settle()
	a = reportCredentials(a, "new-name", map[string]string{"s1": envKey})
	if got := a.pinnedNotice(); !strings.Contains(got, "wake --fleet new-name") || strings.Contains(got, "old-name") {
		t.Errorf("after a rename the pin reads %q, want it to name new-name", got)
	}
}

// A park and a wake do not lift the pin: the woken process inherits the same
// environment and fails the same way, so only a turn that goes through - or a
// restart from a shell without the variable - ends it. (The usage-limit and
// unreachable pins are different: a new process is no help there either, and
// they wait for their own proof.)
func TestAnEnvKeyPinSurvivesAParkAndAWake(t *testing.T) {
	a := reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": envKey})
	a, _ = a.apply(apiErrorFrame("s1", "Invalid API key · Fix external API key")).settle()
	want := a.pinnedNotice()

	status := func(state string) *rpc.Status {
		return &rpc.Status{Running: true, Fleet: "sing-dev", Sessions: []rpc.SessionStatus{
			{ID: "s1", Name: "alex", State: state, Credential: envKey}}}
	}
	a = a.applyStatus(status(rpc.StateParked))
	a = a.applyStatus(status(rpc.StateIdle)) // woken onto a new process
	if got := a.pinnedNotice(); got != want {
		t.Errorf("after a park and a wake the pin reads %q, want it as it stood: %q", got, want)
	}
}

// The first step must stay on the row behind a long manager name and the longest
// variable, at the narrowest window that draws the row whole (80 columns).
func TestTheEnvKeyHintKeepsItsFirstStepBehindALongFleetName(t *testing.T) {
	const fleet = "payments-platform-staging" // 25 columns, the longest that fits
	const long = "manager-" + fleet
	for _, cred := range []string{envKey, envToken} {
		st := rpc.Status{Running: true, Fleet: fleet, Sessions: []rpc.SessionStatus{
			{ID: "s1", Name: long, State: rpc.StateWorking, Credential: cred}}}
		a := at80(t).applyStatus(&st)
		a, _ = a.apply(apiErrorFrame("s1", "Invalid API key · Fix external API key")).settle()
		row := stripANSI(a.noticeRow(a.pinnedNotice()))
		if !strings.Contains(row, "⌃Q⌃Q") {
			t.Errorf("%s: at 80 columns the row is cut before its first step: %q", cred, row)
		}
	}
}

// The first agent of a window to run on an environment credential says so, in
// words about the shell, and no later agent or report repeats it.
func TestTheFirstEnvCredentialInAWindowIsSaidOnceAsANotice(t *testing.T) {
	a := reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": envKey})
	want := "Agents in this fleet use " + envKey + " from the shell that started it, not your claude.ai login."
	said, ok := notice.Latest()
	if !ok || !strings.Contains(said.Text, want) || !strings.Contains(said.Text, rpc.NoAPIKeyFlag) {
		t.Fatalf("no notice says %q and names %s: %+v", want, rpc.NoAPIKeyFlag, said)
	}
	if got := a.pinnedNotice(); got != "" {
		t.Errorf("the notice was pinned (%q): it is news once, not a standing failure", got)
	}

	a = reportCredentials(a, "sing-dev", map[string]string{"s1": envKey, "s2": envKey})
	_ = reportCredentials(a, "sing-dev", map[string]string{"s1": envKey, "s2": envKey})
	if again, _ := notice.Latest(); again.Seq != said.Seq {
		t.Errorf("a later report said it again: %q", again.Text)
	}
}

// The init of an agent's turn names the key too, and may be all a window has.
func TestAnInitNamingAnEnvKeyIsSaidOnceAsWell(t *testing.T) {
	a := reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": ""})
	if _, ok := notice.Latest(); ok {
		t.Fatal("a report that names no credential said something")
	}
	init := core.Event{Kind: core.KindSystem, SessionID: "s1", Session: &core.SessionFacts{Model: "m", KeySource: envKey}}
	a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &init})
	said, ok := notice.Latest()
	if !ok || !strings.Contains(said.Text, envKey) {
		t.Fatalf("an init naming %s said nothing: %+v", envKey, said)
	}
	_ = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &init})
	if again, _ := notice.Latest(); again.Seq != said.Seq {
		t.Errorf("a second init said it again: %q", again.Text)
	}
}

// A claude.ai login, a key helper and an agent that has not said are nothing to warn about.
func TestNoNoticeIsSaidForALoginThatIsNotAnEnvCredential(t *testing.T) {
	for _, cred := range []string{"", core.CredentialNone, "apiKeyHelper"} {
		_ = reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": cred})
		if n, ok := notice.Latest(); ok {
			t.Errorf("credential %q said %q", cred, n.Text)
		}
	}
}

// Per window: another window of the same fleet has not been told.
func TestAnotherWindowIsToldAgain(t *testing.T) {
	_ = reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": envKey})
	first, _ := notice.Latest()
	_ = reportCredentials(twoAgents(t), "sing-dev", map[string]string{"s1": envKey})
	if second, _ := notice.Latest(); second.Text != first.Text {
		t.Errorf("a second window said %q, want the same words as the first's %q", second.Text, first.Text)
	}
}

func TestStatusNamesEachAgentsLogin(t *testing.T) {
	for _, c := range []struct{ cred, want string }{
		{core.CredentialNone, "claude.ai login"},
		{envKey, "API key (environment)"},
		{envToken, "auth token (environment)"},
		{"apiKeyHelper", "another source"},
	} {
		st := statusReport()
		st.Sessions[0].Credential = c.cred
		a, _ := statusIn(t, statusID, "alex", st)
		out := shown(a)
		if !strings.Contains(out, "Login") || !strings.Contains(out, c.want) {
			t.Errorf("credential %q: /status does not show a Login of %q:\n%s", c.cred, c.want, out)
		}
	}
}

// A row for what has not been said would be a guess.
func TestStatusHasNoLoginRowBeforeAgentHasSaid(t *testing.T) {
	a, _ := statusIn(t, statusID, "alex", statusReport())
	if out := shown(a); strings.Contains(out, "Login") {
		t.Errorf("/status drew a Login row with no credential reported:\n%s", out)
	}
}

// With nobody signed in, "claude.ai login" would be false.
func TestStatusSaysNotSignedInWhenTheWindowsPinDoes(t *testing.T) {
	st := statusReport()
	st.Sessions[0].Credential = core.CredentialNone
	a, _ := statusIn(t, statusID, "alex", st)
	agent, _ := a.fleet.Agent(statusID)
	a.signIn.out = true
	rows := a.statusRows(agent, StatusView{})
	var login string
	for _, r := range rows {
		if r[0] == "Login" {
			login = r[1]
		}
	}
	if login != "not signed in" {
		t.Errorf("Login = %q while the sign-in pin stands, want %q", login, "not signed in")
	}
}
