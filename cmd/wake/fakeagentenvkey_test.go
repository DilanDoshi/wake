package main

// The agent behind a fleet whose shell exported a key the API rejects. It says
// what the recorded claude says (testdata/stream/api-error-env-key.jsonl): the
// handshake's reply names the key as the login's source, and every turn opens
// with an init naming it again and fails as the recording does - one synthetic
// "Invalid API key" frame, then a result carrying the 401.

import "fmt"

// scriptEnvKey is that agent.
const scriptEnvKey = "env-key"

func fakeAgentEnvKey(sid string) int {
	for line := range agentStdin() {
		if id, ok := initializeRequested(line); ok {
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"account":{"tokenSource":"none","apiKeySource":"ANTHROPIC_API_KEY","apiProvider":"firstParty"}}}}`+"\n", id)
			continue
		}
		if _, ok := userTextOf(line); !ok {
			continue
		}
		fmt.Printf(`{"type":"system","subtype":"init","session_id":%q,"model":"claude-haiku-5-5","cwd":"/tmp/harbor","apiKeySource":"ANTHROPIC_API_KEY"}`+"\n", sid)
		fmt.Printf(`{"type":"assistant","is_api_error_message":true,"error":"authentication_failed","session_id":%q,"message":{"model":"<synthetic>","role":"assistant","content":[{"type":"text","text":"Invalid API key · Fix external API key"}]}}`+"\n", sid)
		fmt.Printf(`{"type":"result","subtype":"success","is_error":true,"api_error_status":401,"session_id":%q,"result":"Invalid API key · Fix external API key","total_cost_usd":0}`+"\n", sid)
	}
	return 0
}
