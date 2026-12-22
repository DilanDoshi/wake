package main

// The agent behind the usage-limit screen tests: every turn hits the limit while
// Claude's config file names a spent account, and is heard on any other - the way
// signing in to another account lifts a limit. scriptUsageLimits spends one
// account; scriptUsageLimitsHold spends every account but freeAccount, so each
// flip resumes the agent and the limit stops it again.

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// scriptUsageLimits is fakeAgentEcho behind a usage limit.
const scriptUsageLimits = "usagelimits"

// limitedAccount is the account whose limit is spent.
const limitedAccount = "acct-limited"

// scriptUsageLimitsHold is fakeAgentEcho behind a limit every account but
// freeAccount has spent.
const (
	scriptUsageLimitsHold = "usagelimitshold"
	freeAccount           = "acct-free"
)

// scriptLoginLag is fakeAgentEcho behind a limit on limitedAccount, and on any
// other account a process whose first "continue" meets the old login: it fails
// "Not logged in" (loginLagFailure's wait after the write, as a request takes
// longer than the screen reads) and takes the next, a wait of its own.
const scriptLoginLag = "loginlag"

// loginLagWait is how long the agent takes over each answer to a "continue", so
// the screen shows what the room tells in between.
const loginLagWait = 1500 * time.Millisecond

func fakeAgentLoginLag(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)
	path := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), ".claude.json")
	failed := false
	for line := range agentStdin() {
		text, ok := userTextOf(line)
		if !ok {
			continue
		}
		raw, _ := os.ReadFile(path)
		account, _ := core.DecodeAccount(raw)
		switch {
		case account.ID == limitedAccount:
			fmt.Printf(`{"type":"assistant","is_api_error_message":true,"error":"rate_limit","session_id":%q,"message":{"model":"<synthetic>","role":"assistant","content":[{"type":"text","text":"You've hit your session limit"}]}}`+"\n", sid)
		case text == "continue" && !failed:
			failed = true
			time.Sleep(loginLagWait)
			fmt.Printf(`{"type":"assistant","is_api_error_message":true,"error":"authentication_failed","session_id":%q,"message":{"model":"<synthetic>","role":"assistant","content":[{"type":"text","text":"Not logged in · Please run /login"}]}}`+"\n", sid)
		default:
			time.Sleep(loginLagWait)
			sayText(sid, heardPrefix+text)
		}
		sayResult(sid)
	}
	return 0
}

func fakeAgentUsageLimits(sid string) int {
	return fakeAgentBehindLimit(sid, func(account string) bool { return account == limitedAccount })
}

func fakeAgentUsageLimitsHold(sid string) int {
	return fakeAgentBehindLimit(sid, func(account string) bool { return account != freeAccount })
}

// fakeHandledEnv names a file the limit agents add a line to for every turn they take
// up, which is how a test knows a resume has landed on it.
const fakeHandledEnv = "WAKE_E2E_FAKE_HANDLED"

func fakeAgentBehindLimit(sid string, spent func(account string) bool) int {
	sayText(sid, "ready")
	sayResult(sid)
	path := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), ".claude.json")
	for line := range agentStdin() {
		text, ok := userTextOf(line)
		if !ok {
			continue
		}
		raw, _ := os.ReadFile(path)
		account, _ := core.DecodeAccount(raw)
		if handled := os.Getenv(fakeHandledEnv); handled != "" {
			if f, err := os.OpenFile(handled, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
				_, _ = f.WriteString("x\n")
				_ = f.Close()
			}
		}
		if spent(account.ID) {
			fmt.Printf(`{"type":"assistant","is_api_error_message":true,"error":"rate_limit","session_id":%q,"message":{"model":"<synthetic>","role":"assistant","content":[{"type":"text","text":"You've hit your session limit"}]}}`+"\n", sid)
		} else {
			sayText(sid, heardPrefix+text)
		}
		sayResult(sid)
	}
	return 0
}

// signInAs replaces Claude's config file the way claude writes it.
func signInAs(t *testing.T, dir, account string) {
	t.Helper()
	tmp := filepath.Join(dir, ".claude.json.tmp")
	body := fmt.Sprintf(`{"oauthAccount":{"accountUuid":%q,"organizationUuid":"org-1"}}`, account)
	if err := os.WriteFile(tmp, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, filepath.Join(dir, ".claude.json")); err != nil {
		t.Fatal(err)
	}
}
