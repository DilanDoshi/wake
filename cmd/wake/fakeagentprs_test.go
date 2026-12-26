package main

// An agent whose tools print pull-request addresses (prsscreen_unix_test.go): one in the repository it runs in
// and one in another, as a session that read another project's PR did in the owner's report.

import (
	"fmt"
	"strings"
)

// scriptPRs prints, for a turn that says sayPRs, a tool result naming two pull requests.
const scriptPRs = "prs"

const (
	sayPRs = "do-prs"

	// The repository the agent runs in, and the number a tool printed for it; another repository's, and its number.
	prOwnRepo   = "acme/widgets"
	prOwnNum    = 412
	prOtherRepo = "acme/wake-landing"
	prOtherNum  = 17
)

func fakeAgentPRs(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)

	for line := range agentStdin() {
		text, ok := userTextOf(line)
		if !ok || !strings.Contains(text, sayPRs) {
			continue
		}
		fmt.Printf(`{"type":"assistant","session_id":%q,"message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_prs","name":"Bash","input":{"command":"gh pr list"}}]}}`+"\n", sid)
		fmt.Printf(`{"type":"user","session_id":%q,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_prs","content":%q}]}}`+"\n",
			sid, fmt.Sprintf("https://github.com/%s/pull/%d\nhttps://github.com/%s/pull/%d", prOtherRepo, prOtherNum, prOwnRepo, prOwnNum))
		sayText(sid, "listed")
		sayResult(sid)
	}
	return 0
}
