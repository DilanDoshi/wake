package daemon

// An agent whose tools print pull-request addresses (prask_unix_test.go): on every turn it runs a command whose
// result names the pull requests in the file WAKE_FAKE_PR_URLS names, one a line - read each turn, so a test can
// change what the next turn prints - and ends the turn.

import (
	"fmt"
	"os"
)

const fakePRURLsEnv = "WAKE_FAKE_PR_URLS"

func fakePRs(sid string) int {
	cwd, _ := os.Getwd() // where the daemon started it: init names it, and the session's own repository is read from there
	for range stdinLines() {
		fmt.Printf(`{"type":"system","subtype":"init","session_id":%q,"model":"claude-opus-5","cwd":%q,"permissionMode":"default"}`+"\n", sid, cwd)
		fmt.Printf(`{"type":"assistant","session_id":%q,"message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_prs","name":"Bash","input":{"command":"gh pr list"}}]}}`+"\n", sid)
		urls, _ := os.ReadFile(os.Getenv(fakePRURLsEnv))
		fmt.Printf(`{"type":"user","session_id":%q,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_prs","content":%q}]}}`+"\n", sid, string(urls))
		emitText(sid, "listed")
		emitResult(sid)
	}
	return 0
}
