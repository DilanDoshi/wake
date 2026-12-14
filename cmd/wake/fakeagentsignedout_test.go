package main

// The agent behind a machine that is not signed in: it says nothing of its own
// - a real claude opens no turn until it is written to - and fails every message
// as the recorded one does (testdata/stream/api-error-auth.jsonl): a synthetic
// "Not logged in" and a result carrying no cost.

import "fmt"

// scriptSignedOut is that agent.
const scriptSignedOut = "signed-out"

func fakeAgentSignedOut(sid string) int {
	for line := range agentStdin() {
		if _, ok := userTextOf(line); !ok {
			continue
		}
		fmt.Printf(`{"type":"assistant","is_api_error_message":true,"error":"authentication_failed","session_id":%q,"message":{"model":"<synthetic>","role":"assistant","content":[{"type":"text","text":"Not logged in · Please run /login"}]}}`+"\n", sid)
		sayResult(sid)
	}
	return 0
}
