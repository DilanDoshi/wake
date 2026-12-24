package main

// An agent for the sidebar's rows about a stopped agent (sidebarasksscreen_unix_test.go):
// each turn does what the words it was sent name, in the order a real claude emits it -
// the tool call first, then the ask - because an ask with no call before it draws no row.

import (
	"fmt"
	"strings"
)

// scriptSidebarAsks is told what to do per turn: sidebarBlock waits on a permission to run
// a command, sidebarQuestion on a question, sidebarPR opens a pull request and finishes, sidebarPlain
// finishes with nothing to show.
const scriptSidebarAsks = "sidebarasks"

const (
	sidebarBlock    = "do-block"
	sidebarQuestion = "do-question"
	sidebarPR       = "do-pr"
	sidebarPlain    = "do-plain"

	// The words a test finds the rows by.
	sidebarCommand   = "make ci"
	sidebarAsked     = "Bind the dev server to port 8080 or 9090?"
	sidebarPRURL     = "https://github.com/acme/harbor/pull/320"
	sidebarPRNumbers = "320"
)

func fakeAgentSidebarAsks(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)

	for line := range agentStdin() {
		text, ok := userTextOf(line)
		if !ok {
			continue
		}
		switch {
		case strings.Contains(text, sidebarBlock):
			saySidebarToolUse(sid, "toolu_ci", "Bash", fmt.Sprintf(`{"command":%q}`, sidebarCommand))
			fmt.Printf(`{"type":"control_request","request_id":"ask-ci","request":{"subtype":"can_use_tool","tool_name":"Bash","input":{"command":%q},"tool_use_id":"toolu_ci"}}`+"\n", sidebarCommand)
		case strings.Contains(text, sidebarQuestion):
			input := fmt.Sprintf(`{"questions":[{"question":%q,"header":"Port","multiSelect":false,"options":[{"label":"8080","description":"the default"},{"label":"9090","description":"clear of the proxy"}]}]}`, sidebarAsked)
			saySidebarToolUse(sid, "toolu_q", "AskUserQuestion", input)
			fmt.Printf(`{"type":"control_request","request_id":"ask-q","request":{"subtype":"can_use_tool","tool_name":"AskUserQuestion","requires_user_interaction":true,"tool_use_id":"toolu_q","input":%s}}`+"\n", input)
		case strings.Contains(text, sidebarPR):
			saySidebarToolUse(sid, "toolu_pr", "Bash", `{"command":"gh pr create --fill"}`)
			fmt.Printf(`{"type":"user","session_id":%q,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_pr","content":%q}]}}`+"\n", sid, sidebarPRURL)
			sayText(sid, "opened the pull request")
			sayResult(sid)
		case strings.Contains(text, sidebarPlain):
			sayText(sid, "nothing to report")
			sayResult(sid)
		}
	}
	return 0
}

// saySidebarToolUse is the assistant frame that opens a tool call.
func saySidebarToolUse(sid, id, name, input string) {
	fmt.Printf(`{"type":"assistant","session_id":%q,"message":{"role":"assistant","content":[{"type":"tool_use","id":%q,"name":%q,"input":%s}]}}`+"\n", sid, id, name, input)
}
