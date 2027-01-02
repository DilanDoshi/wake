package main

// The agent behind the fold screen test: every turn it says one long ticket list,
// each ticket its own row in main chat, on an assistant frame that carries the
// usage claude writes when a message starts (testdata/stream/partial-turn.jsonl:
// 2 where the message's own total is 788), so a fold that read it would say so.

import (
	"fmt"
	"strings"
)

// scriptLongReply is fakeAgentEcho that answers a turn with a long list.
const scriptLongReply = "longreply"

// longReplyTickets is how many rows the list renders to: past the cap of 24 at
// any width the screen test opens.
const longReplyTickets = 45

// longReplyStubTokens is the usage the frame carries, as claude writes it.
const longReplyStubTokens = 8

// longReplyTicket is the nth row of the list.
func longReplyTicket(n int) string { return fmt.Sprintf("ticket-%02d", n) }

// longReplyText is the list the agent says: a sentence, then longReplyTickets rows.
func longReplyText() string {
	var list []string
	for n := 1; n <= longReplyTickets; n++ {
		list = append(list, "- "+longReplyTicket(n))
	}
	return "Here is the latest ticket list.\n\n" + strings.Join(list, "\n")
}

func fakeAgentLongReply(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)
	text := longReplyText()
	for line := range agentStdin() {
		if _, ok := userTextOf(line); !ok {
			continue
		}
		fmt.Printf(`{"type":"assistant","session_id":%q,"message":{"role":"assistant","usage":{"input_tokens":3,"output_tokens":%d},"content":[{"type":"text","text":%q}]}}`+"\n",
			sid, longReplyStubTokens, text)
		sayResult(sid)
	}
	return 0
}
