package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// approveEnv names the file whose existence is the operator approving a sign-in in the browser: the fake
// has no browser, so a test drops the file when it would have clicked, and the next mcp_status reads the
// server connected, as a real session's does once its redirect lands.
const approveEnv = "WAKE_E2E_APPROVE"

// fakeSignInAddress is what the fake answers mcp_authenticate with, in mcp-authenticate-2-1-358.jsonl's shape.
const fakeSignInAddress = "http://127.0.0.1:18931/authorize?response_type=code\\u0026client_id=fake\\u0026state=fakestate"

// scriptMCP answers the MCP control requests in the shapes
// testdata/stream/mcp-control.jsonl and mcp-status-2-1-354.jsonl recorded and
// mcp-authenticate-2-1-358.jsonl holds (reconstructed from a probe, not a recording): three user-scope servers - a local
// one, a remote one signed in, and a remote one that needs signing in until a
// reconnect succeeds, a pasted address is accepted or the approval file appears.
const scriptMCP = "mcp"

func fakeAgentMCP(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)
	signedIn := false
	approved := func() bool {
		path := os.Getenv(approveEnv)
		if path == "" {
			return false
		}
		_, err := os.Stat(path)
		return err == nil
	}
	for line := range agentStdin() {
		var f struct {
			RequestID string `json:"request_id"`
			Request   struct {
				Subtype     string `json:"subtype"`
				ServerName  string `json:"serverName"`
				CallbackURL string `json:"callbackUrl"`
			} `json:"request"`
		}
		if json.Unmarshal([]byte(line), &f) != nil {
			continue
		}
		switch f.Request.Subtype {
		case "mcp_status":
			if !signedIn && approved() {
				signedIn = true
			}
			higgs := `{"name":"higgsfield","status":"needs-auth","scope":"user","config":{"type":"http","url":"https://mcp.higgsfield.ai/mcp"}}`
			if signedIn {
				higgs = `{"name":"higgsfield","status":"connected","scope":"user","config":{"type":"http","url":"https://mcp.higgsfield.ai/mcp"},"tools":[{"name":"generate","annotations":{}}]}`
			}
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"mcpServers":[`+
				`{"name":"firecrawl","status":"connected","scope":"user","config":{"type":"stdio","command":"npx","args":["-y","firecrawl-mcp"]},"tools":[{"name":"firecrawl_scrape","annotations":{}}]},`+
				`{"name":"linear","status":"connected","scope":"user","config":{"type":"http","url":"https://mcp.linear.app/mcp"},"tools":[{"name":"list_issues","annotations":{"readOnly":true}},{"name":"save_issue","annotations":{}}]},%s]}}}`+"\n", f.RequestID, higgs)
		case "mcp_reconnect":
			signedIn = true
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q}}`+"\n", f.RequestID)
		case "mcp_toggle":
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q}}`+"\n", f.RequestID)
		case "mcp_authenticate":
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"authUrl":"%s","requiresUserAction":true,"callbackExpected":true,"redirectScheme":"localhost","state":"fakestate","callbackPort":51539}}}`+"\n", f.RequestID, fakeSignInAddress)
		case "mcp_oauth_callback_url":
			if strings.Contains(f.Request.CallbackURL, "code=good") {
				fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q}}`+"\n", f.RequestID)
			} else {
				fmt.Printf(`{"type":"control_response","response":{"subtype":"error","request_id":%q,"error":"Callback URL not accepted: it belongs to a different sign-in attempt (OAuth state mismatch) or carries no authorization code."}}`+"\n", f.RequestID)
			}
		case "mcp_clear_auth":
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{}}}`+"\n", f.RequestID)
		}
	}
	return 0
}
