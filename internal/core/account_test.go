package core

import (
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The account a login names is read off Claude's config file by its ids alone:
// a profile rewrite with the same ids is the same account.
func TestDecodeAccountReadsTheSignedInIds(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		want Account
		ok   bool
	}{
		{"signed in", `{"numStartups":3,"oauthAccount":{"accountUuid":"a1","organizationUuid":"o1","emailAddress":"x"}}`, Account{ID: "a1", Org: "o1"}, true},
		{"no organisation", `{"oauthAccount":{"accountUuid":"a1"}}`, Account{ID: "a1"}, true},
		{"signed out", `{"numStartups":3}`, Account{}, false},
		{"no account id", `{"oauthAccount":{"organizationUuid":"o1"}}`, Account{}, false},
		{"half written", `{"oauthAccount":{"accountUuid":"a1"`, Account{}, false},
		{"not an object", `[1,2]`, Account{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := DecodeAccount([]byte(tc.raw))
			if got != tc.want || ok != tc.ok {
				t.Errorf("DecodeAccount(%s) = %+v, %v; want %+v, %v", tc.raw, got, ok, tc.want, tc.ok)
			}
		})
	}
}

// Claude's config file is .claude.json in CLAUDE_CONFIG_DIR when that is set,
// and in the home directory otherwise.
func TestConfigFileFollowsClaudesConfigDir(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	if got, err := ConfigFile(); err != nil || got != filepath.Join(dir, ".claude.json") {
		t.Errorf("ConfigFile() = %q, %v under CLAUDE_CONFIG_DIR=%s", got, err, dir)
	}
	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HOME", home)
	if got, err := ConfigFile(); err != nil || got != filepath.Join(home, ".claude.json") {
		t.Errorf("ConfigFile() = %q, %v with no CLAUDE_CONFIG_DIR, want it in %s", got, err, home)
	}
}

// A usage limit's message names its reset as a wall-clock time in a zone; the
// reset is the next such time at or after the limit hit, to the minute.
func TestUsageLimitResetIsTheNextNamedTime(t *testing.T) {
	la, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Skipf("no zone database: %v", err)
	}
	hit := time.Date(2026, 10, 17, 14, 43, 25, 0, la)
	for _, tc := range []struct {
		name string
		text string
		hit  time.Time
		want time.Time
		ok   bool
	}{
		{"later today", "You've hit your session limit · resets 6:50pm (America/Los_Angeles)", hit,
			time.Date(2026, 10, 17, 18, 50, 0, 0, la), true},
		{"on the hour", "You've hit your session limit · resets 9pm (America/Los_Angeles)", hit,
			time.Date(2026, 10, 17, 21, 0, 0, 0, la), true},
		{"after midnight", "You've hit your session limit · resets 2:20am (America/Los_Angeles)", hit,
			time.Date(2026, 10, 18, 2, 20, 0, 0, la), true},
		{"noon and midnight", "You've hit your session limit · resets 12am (America/Los_Angeles)", hit,
			time.Date(2026, 10, 18, 0, 0, 0, 0, la), true},
		{"the hit's own minute", "You've hit your session limit · resets 2:43pm (America/Los_Angeles)", hit,
			time.Date(2026, 10, 17, 14, 43, 0, 0, la), true},
		{"another zone", "You've hit your session limit · resets 11pm (Europe/London)", hit,
			time.Date(2026, 10, 17, 23, 0, 0, 0, mustZone(t, "Europe/London")), true},
		{"the year turns", "You've hit your session limit · resets 1am (America/Los_Angeles)",
			time.Date(2026, 12, 31, 23, 30, 0, 0, la), time.Date(2027, 1, 1, 1, 0, 0, 0, la), true},
		{"a weekly limit's date", "You've hit your weekly limit · resets Oct 20 at 9am (America/Los_Angeles)", hit,
			time.Date(2026, 10, 20, 9, 0, 0, 0, la), true},
		{"a weekly date into next year", "You've hit your weekly limit · resets Jan 2 at 10:30pm (America/Los_Angeles)",
			time.Date(2026, 12, 30, 9, 0, 0, 0, la), time.Date(2027, 1, 2, 22, 30, 0, 0, la), true},
		{"not a month", "You've hit your weekly limit · resets Foo 20 at 9am (America/Los_Angeles)", hit, time.Time{}, false},
		{"an unknown zone", "You've hit your session limit · resets 6:50pm (Mars/Olympus)", hit, time.Time{}, false},
		{"no reset named", "You've hit your session limit", hit, time.Time{}, false},
		{"not a time", "You've hit your session limit · resets soon (America/Los_Angeles)", hit, time.Time{}, false},
		{"a minute past the hour's end", "You've hit your session limit · resets 6:75pm (America/Los_Angeles)", hit, time.Time{}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := UsageLimitReset(tc.text, tc.hit)
			if ok != tc.ok || !got.Equal(tc.want) {
				t.Errorf("UsageLimitReset(%q) = %v, %v; want %v, %v", tc.text, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func mustZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Skipf("no zone %s: %v", name, err)
	}
	return loc
}

// `claude auth status --json` is read for one fact, whether claude can sign a
// request, and for how: the method is a category, never the account. Output that
// does not say so is no answer at all - above all a JSON object with no loggedIn
// key, which a plain decode would read as signed out and pin a warning on a
// machine nobody asked about.
func TestDecodeAuthStatusReadsOnlyWhatClaudeSays(t *testing.T) {
	pretty := "{\n  \"loggedIn\": true,\n  \"authMethod\": \"claude.ai\"\n}"
	for _, tc := range []struct {
		name string
		out  string
		want AuthStatus
		ok   bool
	}{
		{"signed in", `{"loggedIn":true,"authMethod":"claude.ai","email":"x@example.com","orgId":"o1"}`, AuthStatus{LoggedIn: true, Method: "claude.ai"}, true},
		{"signed out", `{"loggedIn":false,"authMethod":null}`, AuthStatus{}, true},
		{"signed out by name", `{"loggedIn":false,"authMethod":"none"}`, AuthStatus{Method: "none"}, true},
		{"an object that says nothing of it", `{"type":"system","subtype":"init"}`, AuthStatus{}, false},
		{"an empty object", `{}`, AuthStatus{}, false},
		{"a loggedIn that is not a bool", `{"loggedIn":"yes"}`, AuthStatus{}, false},
		{"empty", "", AuthStatus{}, false},
		{"command not found", "sh: claude: command not found", AuthStatus{}, false},
		{"not json", "{oops not json}", AuthStatus{}, false},
		{"pretty printed", pretty, AuthStatus{LoggedIn: true, Method: "claude.ai"}, true},
		{"a notice with a brace before it", "warning: config {legacy} in use\n" + pretty, AuthStatus{LoggedIn: true, Method: "claude.ai"}, true},
		{"a notice with a brace after it", pretty + "\nnotice: update {available} soon", AuthStatus{LoggedIn: true, Method: "claude.ai"}, true},
		{"a notice either side", "warning {x}\n" + pretty + "\ndone {y}", AuthStatus{LoggedIn: true, Method: "claude.ai"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := DecodeAuthStatus(tc.out)
			if got != tc.want || ok != tc.ok {
				t.Errorf("DecodeAuthStatus(%q) = %+v, %v; want %+v, %v", tc.out, got, ok, tc.want, tc.ok)
			}
		})
	}
}

// json decodes \uXXXX back into the control character the bounded shell had
// already removed, so a method that carries one is contained after the decode.
func TestDecodeAuthStatusContainsTheMethod(t *testing.T) {
	got, ok := DecodeAuthStatus(`{"loggedIn":true,"authMethod":"claude.ai\u001b[2J"}`)
	if !ok {
		t.Fatal("a signed-in status did not decode")
	}
	if got.Method != Contained(got.Method) || strings.ContainsRune(got.Method, 0x1b) {
		t.Errorf("the method kept a control character: %q", got.Method)
	}
}
