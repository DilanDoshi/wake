package core

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"testing"
)

// The sign-in requests, reconstructed from what claude 2.1.358 answered on
// 2026-12-26 (testdata/stream/mcp-authenticate-2-1-358.jsonl): every one is
// byte-identical to the line recorded going in.
func TestEncodeMCPSignInMatchesTheRecordedRequests(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/input/mcp-authenticate.stdin.jsonl")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	seen := map[string]bool{}
	for i, line := range lines {
		var m struct {
			RequestID string `json:"request_id"`
			Request   struct {
				Subtype     string `json:"subtype"`
				ServerName  string `json:"serverName"`
				CallbackURL string `json:"callbackUrl"`
			} `json:"request"`
		}
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("line %d is not JSON: %v", i, err)
		}
		var got []byte
		switch m.Request.Subtype {
		case "mcp_authenticate":
			got, err = EncodeMCPAuthenticate(m.RequestID, m.Request.ServerName)
		case "mcp_oauth_callback_url":
			got, err = EncodeMCPCallbackURL(m.RequestID, m.Request.ServerName, m.Request.CallbackURL)
		case "mcp_clear_auth":
			got, err = EncodeMCPClearAuth(m.RequestID, m.Request.ServerName)
		default:
			t.Fatalf("line %d: unexpected subtype %q", i, m.Request.Subtype)
		}
		if err != nil {
			t.Fatalf("line %d: encode: %v", i, err)
		}
		seen[m.Request.Subtype] = true
		if string(bytes.TrimSuffix(got, []byte("\n"))) != line {
			t.Errorf("line %d does not match the recording\n got: %s\nwant: %s", i, got, line)
		}
	}
	for _, sub := range []string{"mcp_authenticate", "mcp_oauth_callback_url", "mcp_clear_auth"} {
		if !seen[sub] {
			t.Errorf("the fixture no longer exercises %s", sub)
		}
	}
}

func TestEncodeMCPSignInRefusesABlankIDServerOrAddress(t *testing.T) {
	cases := map[string]func() ([]byte, error){
		"authenticate without id":     func() ([]byte, error) { return EncodeMCPAuthenticate("", "x") },
		"authenticate without server": func() ([]byte, error) { return EncodeMCPAuthenticate("id", "") },
		"callback without id":         func() ([]byte, error) { return EncodeMCPCallbackURL("", "x", "http://localhost/cb") },
		"callback without server":     func() ([]byte, error) { return EncodeMCPCallbackURL("id", "", "http://localhost/cb") },
		"callback without address":    func() ([]byte, error) { return EncodeMCPCallbackURL("id", "x", "") },
		"clear without id":            func() ([]byte, error) { return EncodeMCPClearAuth("", "x") },
		"clear without server":        func() ([]byte, error) { return EncodeMCPClearAuth("id", "") },
	}
	for name, encode := range cases {
		if _, err := encode(); !errors.Is(err, ErrNotWritten) {
			t.Errorf("%s: err = %v, want ErrNotWritten", name, err)
		}
	}
}

// signInReply is the recorded control_response answering request id.
func signInReply(t *testing.T, id string) Event {
	t.Helper()
	line, n := lineContaining(t, "testdata/stream/mcp-authenticate-2-1-358.jsonl", `"request_id":"`+id+`"`)
	return onlyEvent(t, line, n)
}

// The answer to mcp_authenticate is known by its authUrl, as a status reply is
// by its servers, and the address survives the airlock whole.
func TestAnAuthenticateReplyCarriesTheAddressToSignInAt(t *testing.T) {
	ev := signInReply(t, "auth-01")
	if ev.Kind != KindMCPReply || ev.MCP == nil {
		t.Fatalf("kind = %q, MCP = %+v; want an MCP reply", ev.Kind, ev.MCP)
	}
	if ev.MCP.Ask != MCPAskSignIn || ev.MCP.Error != "" {
		t.Errorf("MCP = %+v, want a sign-in with no error", ev.MCP)
	}
	var recorded struct {
		Response struct {
			Response struct {
				AuthURL string `json:"authUrl"`
			} `json:"response"`
		} `json:"response"`
	}
	line, _ := lineContaining(t, "testdata/stream/mcp-authenticate-2-1-358.jsonl", `"request_id":"auth-01"`)
	if err := json.Unmarshal([]byte(line), &recorded); err != nil || recorded.Response.Response.AuthURL == "" {
		t.Fatalf("the fixture's own address could not be read: %v", err)
	}
	if ev.MCP.AuthURL != recorded.Response.Response.AuthURL {
		t.Errorf("AuthURL = %q\nwant       %q", ev.MCP.AuthURL, recorded.Response.Response.AuthURL)
	}
}

// What claude sent to say it is not signing in is a receipt like any other
// refusal, decoded generically until the session that asked relabels it.
func TestASignInRefusalAndAnAcceptedPasteDecodeAsOrdinaryReceipts(t *testing.T) {
	for _, id := range []string{"auth-02", "auth-03", "auth-04", "auth-05", "auth-06"} {
		ev := signInReply(t, id)
		if ev.Kind != KindControlReceipt || ev.MCP != nil {
			t.Errorf("%s: kind %q MCP %+v, want an ordinary receipt", id, ev.Kind, ev.MCP)
		}
	}
	if ev := signInReply(t, "auth-02"); ev.Control == nil || ev.Control.Error != "Server not found: nosuch" {
		t.Errorf("auth-02 Control = %+v", ev.Control)
	}
}

// The address is the MCP server's own metadata, so it is untrusted text that Wake
// draws and hands to an opener: only a web address with a host, and nothing a
// terminal or a command line could read as more, comes through.
func TestAnAddressWakeWillNotOpenNeverLeavesTheAirlock(t *testing.T) {
	cases := map[string]string{
		"a script":          "javascript:alert(1)",
		"a file":            "file:///etc/passwd",
		"a flag":            "-a /Applications/Calculator.app",
		"no scheme":         "127.0.0.1:18931/authorize",
		"no host":           "http:///authorize?x=1",
		"an escape":         "http://127.0.0.1/a\u001b[31mb",
		"a newline":         "http://127.0.0.1/a\nb",
		"a space":           "http://127.0.0.1/a b",
		"a tab":             "http://127.0.0.1/a\tb",
		"a bell":            "http://127.0.0.1/a\u0007b",
		"a DEL":             "http://127.0.0.1/a\x7fb",
		"empty":             "",
		"a C1 control":      "http://127.0.0.1/a\u009bb",
		"a bidi override":   "http://127.0.0.1/a\u202eb",
		"an uppercase flag": "-X http://127.0.0.1/",
		"a capital scheme":  "HTTP://127.0.0.1/authorize",
		"a mixed scheme":    "Https://127.0.0.1/authorize",
		"far too long":      "http://127.0.0.1/" + strings.Repeat("a", 9000),
	}
	for name, addr := range cases {
		body, _ := json.Marshal(map[string]any{"authUrl": addr})
		line := `{"type":"control_response","response":{"subtype":"success","request_id":"r","response":` + string(body) + `}}`
		ev := onlyEvent(t, line, 0)
		if name == "empty" {
			// No address at all is not a sign-in reply: it is a bare receipt.
			if ev.Kind != KindControlReceipt {
				t.Errorf("%s: kind %q, want an ordinary receipt", name, ev.Kind)
			}
			continue
		}
		if ev.Kind != KindMCPReply || ev.MCP == nil || ev.MCP.AuthURL != "" || ev.MCP.Error != MCPUnopenableAddress {
			t.Errorf("%s: %q came through: kind %q MCP %+v", name, addr, ev.Kind, ev.MCP)
		}
	}
	for _, ok := range []string{"http://127.0.0.1:18931/authorize?a=1&b=2", "https://auth.example.com/o/authorize?x=%20y"} {
		body, _ := json.Marshal(map[string]any{"authUrl": ok})
		line := `{"type":"control_response","response":{"subtype":"success","request_id":"r","response":` + string(body) + `}}`
		if ev := onlyEvent(t, line, 0); ev.MCP == nil || ev.MCP.AuthURL != ok {
			t.Errorf("%q was refused: %+v", ok, ev.MCP)
		}
	}
}

func TestTheSessionWritesEachSignInRequest(t *testing.T) {
	s, buf := mcpSession(t)
	if err := s.MCPAuthenticate("q1", "linear"); err != nil {
		t.Fatal(err)
	}
	if _, req := sentRequest(t, buf); req["subtype"] != "mcp_authenticate" || req["serverName"] != "linear" {
		t.Errorf("authenticate wrote %v", req)
	}
	if err := s.MCPCallbackURL("q2", "linear", "http://localhost:1/cb?code=x"); err != nil {
		t.Fatal(err)
	}
	if _, req := sentRequest(t, buf); req["subtype"] != "mcp_oauth_callback_url" || req["callbackUrl"] != "http://localhost:1/cb?code=x" {
		t.Errorf("callback wrote %v", req)
	}
	if err := s.MCPClearAuth("q3", "linear"); err != nil {
		t.Fatal(err)
	}
	if _, req := sentRequest(t, buf); req["subtype"] != "mcp_clear_auth" || req["serverName"] != "linear" {
		t.Errorf("clear wrote %v", req)
	}
}

// A reply to a sign-in request this session sent is labelled with what was asked
// and of which server, the address riding along: that is what keeps a refusal
// from reading as a permission-mode refusal in every window.
func TestAReceiptForASignInRequestIsLabelledByTheAsk(t *testing.T) {
	line, n := lineContaining(t, "testdata/stream/mcp-authenticate-2-1-358.jsonl", `"request_id":"auth-01"`)
	cases := []struct {
		name  string
		send  func(*Session, string) error
		reply string
		ask   string
		err   string
		url   bool
	}{
		{"authenticate", func(s *Session, id string) error { return s.MCPAuthenticate(id, "scratch") }, line, MCPAskSignIn, "", true},
		{"a refused authenticate", func(s *Session, id string) error { return s.MCPAuthenticate(id, "nosuch") },
			`{"type":"control_response","response":{"subtype":"error","request_id":"ID","error":"Server not found: nosuch"}}`, MCPAskSignIn, "Server not found: nosuch", false},
		{"an accepted paste", func(s *Session, id string) error {
			return s.MCPCallbackURL(id, "scratch", "http://localhost:1/cb?code=x")
		},
			`{"type":"control_response","response":{"subtype":"success","request_id":"ID"}}`, MCPAskCallback, "", false},
		{"a refused paste", func(s *Session, id string) error {
			return s.MCPCallbackURL(id, "scratch", "http://localhost:1/cb?code=x")
		},
			`{"type":"control_response","response":{"subtype":"error","request_id":"ID","error":"Callback URL not accepted"}}`, MCPAskCallback, "Callback URL not accepted", false},
		{"clear", func(s *Session, id string) error { return s.MCPClearAuth(id, "scratch") },
			`{"type":"control_response","response":{"subtype":"success","request_id":"ID","response":{}}}`, MCPAskSignOut, "", false},
	}
	for _, c := range cases {
		s, buf := mcpSession(t)
		if err := c.send(s, "ID"); err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		id, _ := sentRequest(t, buf)
		reply := c.reply
		if reply == line {
			reply = strings.Replace(reply, `"request_id":"auth-01"`, `"request_id":"`+id+`"`, 1)
		} else {
			reply = strings.Replace(reply, "ID", id, 1)
		}
		ev := s.attribute(onlyEvent(t, reply, n))
		if ev.Kind != KindMCPReply || ev.MCP == nil || ev.MCP.Ask != c.ask || ev.MCP.Error != c.err || ev.MCP.Server == "" {
			t.Errorf("%s: kind %q MCP %+v, want ask %q error %q", c.name, ev.Kind, ev.MCP, c.ask, c.err)
			continue
		}
		if (ev.MCP.AuthURL != "") != c.url {
			t.Errorf("%s: AuthURL = %q, want one: %v", c.name, ev.MCP.AuthURL, c.url)
		}
		if ev.Control != nil {
			t.Errorf("%s: an MCP reply still carries a generic receipt: %+v", c.name, ev.Control)
		}
	}
}

// A sign-in that claude answers with success and no address has nowhere to send the operator, so it is a
// refusal and never a page with an empty link (an unprobed shape, which the code must not trust to be absent).
func TestASignInAnsweredWithNoAddressIsARefusal(t *testing.T) {
	for name, reply := range map[string]string{
		"no body":       `{"type":"control_response","response":{"subtype":"success","request_id":"ID"}}`,
		"an empty body": `{"type":"control_response","response":{"subtype":"success","request_id":"ID","response":{}}}`,
		"an empty one":  `{"type":"control_response","response":{"subtype":"success","request_id":"ID","response":{"authUrl":""}}}`,
	} {
		s, buf := mcpSession(t)
		if err := s.MCPAuthenticate("ID", "scratch"); err != nil {
			t.Fatal(err)
		}
		id, _ := sentRequest(t, buf)
		ev := s.attribute(onlyEvent(t, strings.Replace(reply, "ID", id, 1), 0))
		if ev.MCP == nil || ev.MCP.Ask != MCPAskSignIn || ev.MCP.AuthURL != "" || ev.MCP.Error != MCPNoAddress {
			t.Errorf("%s: MCP = %+v, want a refusal saying there was no address", name, ev.MCP)
		}
	}
}
