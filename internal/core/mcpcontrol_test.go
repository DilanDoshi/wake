package core

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
)

// mcpInputs is every control_request line Wake would write, as recorded against
// 2.1.281 in a sterile HOME: testdata/input/mcp-control.stdin.jsonl.
func mcpInputs(t *testing.T) []map[string]any {
	t.Helper()
	f, err := os.Open("../../testdata/input/mcp-control.stdin.jsonl")
	if err != nil {
		t.Fatalf("open fixture: %v", err)
	}
	defer func() { _ = f.Close() }()
	var out []map[string]any
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var m map[string]any
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			t.Fatalf("fixture line is not JSON: %v", err)
		}
		out = append(out, m)
	}
	return out
}

// Each MCP request Wake encodes is byte-identical to the one recorded going in,
// so what the CLI answered in mcp-control.jsonl is what Wake's bytes get.
func TestEncodeMCPMatchesTheRecordedRequests(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/input/mcp-control.stdin.jsonl")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	seen := map[string]bool{}
	for i, m := range mcpInputs(t) {
		id, _ := m["request_id"].(string)
		req, _ := m["request"].(map[string]any)
		name, _ := req["serverName"].(string)
		var got []byte
		switch sub := req["subtype"]; sub {
		case "mcp_status":
			got, err = EncodeMCPStatus(id)
		case "mcp_reconnect":
			got, err = EncodeMCPReconnect(id, name)
		case "mcp_toggle":
			got, err = EncodeMCPToggle(id, name, req["enabled"] == true)
		default:
			t.Fatalf("line %d: unexpected subtype %v", i, sub)
		}
		if err != nil {
			t.Fatalf("line %d: encode: %v", i, err)
		}
		seen[req["subtype"].(string)] = true
		if string(bytes.TrimSuffix(got, []byte("\n"))) != lines[i] {
			t.Errorf("line %d does not match the recording\n got: %s\nwant: %s", i, got, lines[i])
		}
	}
	for _, sub := range []string{"mcp_status", "mcp_reconnect", "mcp_toggle"} {
		if !seen[sub] {
			t.Errorf("the fixture no longer exercises %s", sub)
		}
	}
}

func TestEncodeMCPRefusesABlankIDOrServer(t *testing.T) {
	cases := map[string]func() ([]byte, error){
		"status without id":    func() ([]byte, error) { return EncodeMCPStatus("") },
		"reconnect without id": func() ([]byte, error) { return EncodeMCPReconnect("", "x") },
		"reconnect no server":  func() ([]byte, error) { return EncodeMCPReconnect("id", "") },
		"toggle without id":    func() ([]byte, error) { return EncodeMCPToggle("", "x", true) },
		"toggle no server":     func() ([]byte, error) { return EncodeMCPToggle("id", "", false) },
	}
	for name, encode := range cases {
		if _, err := encode(); !errors.Is(err, ErrNotWritten) {
			t.Errorf("%s: err = %v, want ErrNotWritten", name, err)
		}
	}
}

// mcpReply is the decoded control_response answering request id in
// mcp-control.jsonl.
func mcpReply(t *testing.T, id string) Event {
	t.Helper()
	line, n := lineContaining(t, "testdata/stream/mcp-control.jsonl", `"request_id":"`+id+`"`)
	return onlyEvent(t, line, n)
}

// A status reply is known by its payload, the way a rewind receipt is, and
// every state the recording caught survives the airlock.
func TestAnMCPStatusReplyCarriesEveryServer(t *testing.T) {
	ev := mcpReply(t, "mcp-02")
	if ev.Kind != KindMCPReply || ev.MCP == nil {
		t.Fatalf("kind = %q, MCP = %+v; want an MCP reply", ev.Kind, ev.MCP)
	}
	if ev.MCP.Ask != MCPAskServers {
		t.Errorf("Ask = %q, want %q", ev.MCP.Ask, MCPAskServers)
	}
	got := map[string]MCPServerStatus{}
	for _, s := range ev.MCP.Servers {
		got[s.Name] = s
	}
	echo := got["echo"]
	if echo.State != MCPConnected || echo.Scope != "user" ||
		echo.Headers || !strings.HasSuffix(echo.Target, "/echo_server.py") {
		t.Errorf("echo = %+v", echo)
	}
	if len(echo.Tools) != 2 || echo.Tools[0] != (MCPTool{Name: "echo", ReadOnly: true}) ||
		echo.Tools[1] != (MCPTool{Name: "shout"}) {
		t.Errorf("echo tools = %+v", echo.Tools)
	}
	if l := got["linear"]; l.State != MCPNeedsAuth || l.Target != "https://mcp.linear.app/mcp" {
		t.Errorf("linear = %+v", l)
	}
	if b := got["broken"]; b.State != MCPFailed || !strings.Contains(b.Error, "ENOENT") || b.Target != "/nonexistent/mcp-server" {
		t.Errorf("broken = %+v", b)
	}
	if first := mcpReply(t, "mcp-01"); first.MCP == nil || len(first.MCP.Servers) != 3 {
		t.Fatalf("the first reply lost its servers: %+v", first.MCP)
	}
	if disabled := mcpReply(t, "mcp-04"); disabled.MCP.Servers[0].State != MCPDisabled {
		t.Errorf("echo after the toggle = %+v, want disabled", disabled.MCP.Servers[0])
	}
}

// The command a stdio server is started with carries its arguments, so the
// detail view shows what actually runs.
func TestAStdioTargetJoinsItsArguments(t *testing.T) {
	line := `{"type":"control_response","response":{"subtype":"success","request_id":"r","response":{"mcpServers":[` +
		`{"name":"fc","status":"connected","config":{"type":"stdio","command":"npx","args":["-y","firecrawl-mcp"]}}]}}}`
	ev := onlyEvent(t, line, 0)
	if got := ev.MCP.Servers[0].Target; got != "npx -y firecrawl-mcp" {
		t.Errorf("Target = %q", got)
	}
}

// A session with no servers still answers, and the answer is an empty list
// rather than an ordinary receipt.
func TestAnEmptyStatusReplyIsStillAnMCPReply(t *testing.T) {
	line := `{"type":"control_response","response":{"subtype":"success","request_id":"r","response":{"mcpServers":[]}}}`
	ev := onlyEvent(t, line, 0)
	if ev.Kind != KindMCPReply || ev.MCP == nil || len(ev.MCP.Servers) != 0 {
		t.Errorf("got kind %q MCP %+v", ev.Kind, ev.MCP)
	}
}

// Toggle and reconnect answer with the bare shape a permission-mode receipt
// uses, so the airlock alone cannot tell them apart - the session can, by the
// request id it minted. Decoded without that knowledge they stay generic.
func TestABareMCPReceiptDecodesAsAGenericReceipt(t *testing.T) {
	for _, id := range []string{"mcp-03", "mcp-07"} {
		if ev := mcpReply(t, id); ev.Kind != KindControlReceipt {
			t.Errorf("%s: kind = %q, want %q", id, ev.Kind, KindControlReceipt)
		}
	}
}

func mcpSession(t *testing.T) (*Session, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	s := NewSession(Config{SessionID: "s1"})
	s.stdin = nopWriteCloser{buf: &buf}
	return s, &buf
}

// sentRequest is the one control_request line s wrote.
func sentRequest(t *testing.T, buf *bytes.Buffer) (id string, req map[string]any) {
	t.Helper()
	var m struct {
		RequestID string         `json:"request_id"`
		Request   map[string]any `json:"request"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(buf.Bytes()), &m); err != nil {
		t.Fatalf("not one JSON line: %q (%v)", buf.String(), err)
	}
	buf.Reset()
	return m.RequestID, m.Request
}

func TestTheSessionWritesEachMCPRequest(t *testing.T) {
	s, buf := mcpSession(t)
	if err := s.MCPServers("q1"); err != nil {
		t.Fatal(err)
	}
	if _, req := sentRequest(t, buf); req["subtype"] != "mcp_status" {
		t.Errorf("servers wrote %v", req)
	}
	if err := s.MCPReconnect("q2", "linear"); err != nil {
		t.Fatal(err)
	}
	if _, req := sentRequest(t, buf); req["subtype"] != "mcp_reconnect" || req["serverName"] != "linear" {
		t.Errorf("reconnect wrote %v", req)
	}
	if err := s.MCPSetEnabled("q3", "echo", false); err != nil {
		t.Fatal(err)
	}
	if _, req := sentRequest(t, buf); req["subtype"] != "mcp_toggle" || req["enabled"] != false {
		t.Errorf("disable wrote %v", req)
	}
}

// A reply to a request this session sent as MCP is labelled MCP, with what
// was asked and of which server - which is what keeps an MCP refusal from
// reading as a permission-mode refusal in every window.
func TestAReceiptForAnMCPRequestIsLabelledByTheAsk(t *testing.T) {
	s, buf := mcpSession(t)
	if err := s.MCPReconnect("q2", "linear"); err != nil {
		t.Fatal(err)
	}
	id, _ := sentRequest(t, buf)
	refusal := `{"type":"control_response","response":{"subtype":"error","request_id":"` + id + `","error":"Server status: needs-auth"}}`
	ev := s.attribute(onlyEvent(t, refusal, 0))
	if ev.Kind != KindMCPReply || ev.MCP == nil {
		t.Fatalf("kind %q MCP %+v", ev.Kind, ev.MCP)
	}
	if ev.MCP.Ask != MCPAskReconnect || ev.MCP.Server != "linear" || ev.MCP.Error != "Server status: needs-auth" {
		t.Errorf("MCP = %+v", ev.MCP)
	}
	if ev.Control != nil {
		t.Errorf("an MCP reply still carries a generic receipt: %+v", ev.Control)
	}
	if again := s.attribute(onlyEvent(t, refusal, 0)); again.Kind != KindControlReceipt {
		t.Errorf("a second receipt for the same id was labelled %q; an ask is answered once", again.Kind)
	}
}

func TestADisableAndAnEnableAreToldApart(t *testing.T) {
	s, buf := mcpSession(t)
	for _, enabled := range []bool{false, true} {
		if err := s.MCPSetEnabled("q4", "echo", enabled); err != nil {
			t.Fatal(err)
		}
		id, _ := sentRequest(t, buf)
		ok := `{"type":"control_response","response":{"subtype":"success","request_id":"` + id + `"}}`
		want := MCPAskDisable
		if enabled {
			want = MCPAskEnable
		}
		if ev := s.attribute(onlyEvent(t, ok, 0)); ev.MCP == nil || ev.MCP.Ask != want || ev.MCP.Error != "" {
			t.Errorf("enabled=%v: MCP = %+v, want ask %q", enabled, ev.MCP, want)
		}
	}
}

// A receipt this session did not mint for MCP is left exactly as decoded.
func TestAnUnrelatedReceiptIsLeftAlone(t *testing.T) {
	s, _ := mcpSession(t)
	mode := `{"type":"control_response","response":{"subtype":"error","request_id":"someone-else","error":"nope"}}`
	if ev := s.attribute(onlyEvent(t, mode, 0)); ev.Kind != KindControlReceipt || ev.MCP != nil {
		t.Errorf("kind %q MCP %+v", ev.Kind, ev.MCP)
	}
}

// A request that never reached the process is not remembered, so nothing is
// left waiting for an answer that cannot come.
func TestAnUnwrittenAskIsNotRemembered(t *testing.T) {
	s := NewSession(Config{SessionID: "s1"})
	if err := s.MCPReconnect("q5", "linear"); err == nil {
		t.Fatal("a session that never started accepted a write")
	}
	if n := s.pendingAsks(); n != 0 {
		t.Errorf("%d asks remembered after a failed write", n)
	}
}

// The handshake Wake opens a session with is byte-identical to the one recorded
// going in, and it is what makes a headless session load claude.ai connectors.
func TestEncodeInitializeMatchesTheRecordedRequest(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/input/initialize.stdin.jsonl")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	want := strings.TrimSpace(string(raw))
	var m struct {
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal([]byte(want), &m); err != nil || m.RequestID == "" {
		t.Fatalf("fixture has no request id: %v", err)
	}
	got, err := EncodeInitialize(m.RequestID)
	if err != nil {
		t.Fatal(err)
	}
	if string(bytes.TrimSuffix(got, []byte("\n"))) != want {
		t.Errorf("does not match the recording\n got: %s\nwant: %s", got, want)
	}
	if _, err := EncodeInitialize(""); !errors.Is(err, ErrNotWritten) {
		t.Errorf("an id-less handshake was encoded: %v", err)
	}
}

// Its reply is an environment dump with no mcpServers, so it is an ordinary
// receipt - never mistaken for a status reply.
func TestTheHandshakesReplyIsAnOrdinaryReceipt(t *testing.T) {
	ev := onlyEvent0(t, fixtureLineContaining(t, "initialize.jsonl", `"type":"control_response"`))
	if ev.Kind != KindControlReceipt || ev.MCP != nil || ev.RequestID == "" {
		t.Errorf("kind %q MCP %+v id %q", ev.Kind, ev.MCP, ev.RequestID)
	}
}

// The same reply names the session's slash commands before any turn has run,
// which is what lets a fresh agent's completion menu offer its skills. The
// expected list is read off the fixture independently, never counted by hand.
func TestTheHandshakesReplyCarriesTheSessionsCommands(t *testing.T) {
	line := fixtureLineContaining(t, "initialize.jsonl", `"type":"control_response"`)
	var recorded struct {
		Response struct {
			Response struct {
				Commands []struct {
					Name string `json:"name"`
				} `json:"commands"`
			} `json:"response"`
		} `json:"response"`
	}
	if err := json.Unmarshal([]byte(line), &recorded); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, c := range recorded.Response.Response.Commands {
		want = append(want, c.Name)
	}
	if len(want) == 0 {
		t.Fatal("the recorded reply names no commands, so this test would assert nothing")
	}

	ev := onlyEvent0(t, line)
	if ev.Kind != KindControlReceipt || ev.Control == nil || ev.RequestID == "" {
		t.Errorf("the commands cost the receipt its shape: kind %q control %+v id %q", ev.Kind, ev.Control, ev.RequestID)
	}
	if ev.Session == nil || !slices.Equal(ev.Session.SlashCommands, want) {
		t.Fatalf("the reply's commands decoded to %+v, want SlashCommands %v", ev.Session, want)
	}
	if ev.Session.Model != "" || ev.Session.Dir != "" || ev.Session.MCPServers != nil {
		t.Errorf("the reply claimed more than its commands: %+v", ev.Session)
	}
}

// A refusal, a receipt that names no commands, one naming an empty list and one
// in a shape this build cannot read say nothing about them, so none carries facts:
// a consumer must not read an empty list as "this session has no commands".
func TestAReceiptWithoutCommandsCarriesNoFacts(t *testing.T) {
	for name, line := range map[string]string{
		"refused": `{"type":"control_response","response":{"subtype":"error","request_id":"h1","error":"not now"}}`,
		"mode":    `{"type":"control_response","response":{"subtype":"success","request_id":"h2","response":{"mode":"plan"}}}`,
		"empty":   `{"type":"control_response","response":{"subtype":"success","request_id":"h3","response":{"commands":[]}}}`,
		// A shape this build cannot read costs the facts, never the receipt.
		"unreadable": `{"type":"control_response","response":{"subtype":"success","request_id":"h4","response":{"commands":["a","b"]}}}`,
	} {
		if ev := onlyEvent0(t, line); ev.Kind != KindControlReceipt || ev.Session != nil {
			t.Errorf("%s: kind %q session %+v, want a receipt with no facts", name, ev.Kind, ev.Session)
		}
	}
}

// A connector row decodes like any server, scoped claudeai and reached through
// claude.ai's proxy; signed in on claude.ai, a reconnect is what connects it.
func TestAClaudeAIConnectorDecodesAndConnectsOnReconnect(t *testing.T) {
	servers := func(id string) map[string]MCPServerStatus {
		t.Helper()
		ev := onlyEvent0(t, fixtureLineContaining(t, "mcp-connectors.jsonl", `"request_id":"`+id+`"`))
		if ev.Kind != KindMCPReply || ev.MCP == nil {
			t.Fatalf("%s: kind %q", id, ev.Kind)
		}
		out := map[string]MCPServerStatus{}
		for _, s := range ev.MCP.Servers {
			out[s.Name] = s
		}
		return out
	}
	before, after := servers("conn-02"), servers("conn-05")
	drive := before["claude.ai Google Drive"]
	if drive.Scope != MCPScopeClaudeAI || drive.State != MCPNeedsAuth {
		t.Errorf("before the reconnect drive = %+v", drive)
	}
	if after["claude.ai Google Drive"].State != MCPConnected || len(after["claude.ai Google Drive"].Tools) == 0 {
		t.Errorf("after the reconnect drive = %+v", after["claude.ai Google Drive"])
	}
	refused := onlyEvent0(t, fixtureLineContaining(t, "mcp-connectors.jsonl", `"request_id":"conn-04"`))
	if refused.Control == nil || refused.Control.Error != "Server status: needs-auth" {
		t.Errorf("a connector never signed in on claude.ai refused with %+v", refused.Control)
	}
}

func TestIsClaudeAIConnectorReadsClaudesName(t *testing.T) {
	for name, want := range map[string]bool{
		"claude.ai Gmail": true, "claude.ai Slack": true,
		"slack": false, "claude.ai": false, "my claude.ai thing": false,
	} {
		if got := IsClaudeAIConnector(name); got != want {
			t.Errorf("IsClaudeAIConnector(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestTheSessionOpensWithTheHandshake(t *testing.T) {
	s, buf := mcpSession(t)
	if err := s.Initialize("h1"); err != nil {
		t.Fatal(err)
	}
	if id, req := sentRequest(t, buf); id != "h1" || req["subtype"] != "initialize" {
		t.Errorf("wrote %s %v", id, req)
	}
}

// fixtureLineContaining is the one line of a stream fixture carrying marker.
func fixtureLineContaining(t *testing.T, name, marker string) string {
	t.Helper()
	line, _ := findFixtureLine(t, name, marker)
	return line
}

// 2.1.354's status carries, per server, how it is reached (config.url makes it
// remote) and which scope it came from; every state the /mcp page draws is in
// the recording (testdata/stream/mcp-status-2-1-354.jsonl).
func TestTheStatusOf2_1_354DecodesWhatTheDetailPageDraws(t *testing.T) {
	ev := onlyEvent0(t, fixtureLineContaining(t, "mcp-status-2-1-354.jsonl", `"request_id":"mcp-01"`))
	if ev.Kind != KindMCPReply || ev.MCP == nil {
		t.Fatalf("kind %q, MCP %+v", ev.Kind, ev.MCP)
	}
	got := map[string]MCPServerStatus{}
	for _, s := range ev.MCP.Servers {
		got[s.Name] = s
	}
	for name, want := range map[string]struct {
		state, scope string
		tools        int
	}{
		"user-full":      {MCPConnected, MCPScopeUser, 13},
		"user-http":      {MCPConnected, MCPScopeUser, 4},
		"user-oauth":     {MCPNeedsAuth, MCPScopeUser, 0},
		"user-slow":      {MCPPending, MCPScopeUser, 0},
		"proj-shared":    {MCPConnected, MCPScopeProject, 2},
		"local-off":      {MCPDisabled, MCPScopeLocal, 0},
		"local-broken":   {MCPFailed, MCPScopeLocal, 0},
		"local-notools":  {MCPConnected, MCPScopeLocal, 0},
		"dyn-flag":       {MCPConnected, MCPScopeDynamic, 2},
		"user-http-1125": {MCPConnected, MCPScopeUser, 4},
	} {
		s, ok := got[name]
		if !ok {
			t.Errorf("%s is missing from %d servers", name, len(got))
			continue
		}
		if s.State != want.state || s.Scope != want.scope || len(s.Tools) != want.tools {
			t.Errorf("%s = state %q scope %q tools %d; want %+v", name, s.State, s.Scope, len(s.Tools), want)
		}
	}
	if s := got["user-http"]; s.Target != "http://127.0.0.1:18931/mcp" {
		t.Errorf("a remote server's Target = %q, want its URL", s.Target)
	}
	if s := got["user-full"]; !strings.HasPrefix(s.Target, "python3 /tmp/probe/stdio_srv.py full ") {
		t.Errorf("a stdio server's Target = %q, want its command line", s.Target)
	}
}

// A server's static headers are its sign-in, and a header's value is a credential: the
// status keeps only that there are some. Every remote kind the 2.1.354 status carries
// is in the second recorded reply (testdata/stream/mcp-status-2-1-354.jsonl, mcp-02).
func TestAServersHeadersAreCountedAndNeverKept(t *testing.T) {
	ev := onlyEvent0(t, fixtureLineContaining(t, "mcp-status-2-1-354.jsonl", `"request_id":"mcp-02"`))
	got := map[string]MCPServerStatus{}
	for _, s := range ev.MCP.Servers {
		got[s.Name] = s
	}
	for name, headers := range map[string]bool{"hdr-http": true, "usr-oauth": false, "sse-srv": false, "proj-http": false, "dyn-http": false, "loc-oauth": false} {
		s, ok := got[name]
		if !ok || s.Headers != headers {
			t.Errorf("%s: found %v, Headers %v; want %v", name, ok, s.Headers, headers)
		}
	}
	for _, name := range []string{"usr-oauth", "proj-http", "loc-http", "dyn-oauth", "hdr-http"} {
		if want := "http://127.0.0.1:"; !strings.HasPrefix(got[name].Target, want) {
			t.Errorf("%s: Target %q is not the URL", name, got[name].Target)
		}
	}
	if got["sse-srv"].State != MCPFailed || got["usr-oauth"].State != MCPNeedsAuth || got["dyn-oauth"].Scope != MCPScopeDynamic {
		t.Errorf("states or scopes lost: %+v %+v %+v", got["sse-srv"], got["usr-oauth"], got["dyn-oauth"])
	}
	line := `{"type":"control_response","response":{"subtype":"success","request_id":"r","response":{"mcpServers":[` +
		`{"name":"h","status":"connected","config":{"type":"http","url":"https://x.example/mcp","headers":{"Authorization":"Bearer SECRET-VALUE"}}}]}}}`
	for _, headers := range []string{`{}`, `null`, `[]`, `"x"`, `7`, `true`} {
		odd := `{"type":"control_response","response":{"subtype":"success","request_id":"r","response":{"mcpServers":[` +
			`{"name":"a","status":"connected","config":{"type":"http","url":"https://x.example/mcp","headers":` + headers + `}},` +
			`{"name":"b","status":"failed","error":"e","config":{"type":"stdio","command":"c"}}]}}}`
		ev := onlyEvent(t, odd, 0)
		if ev.Kind != KindMCPReply || len(ev.MCP.Servers) != 2 || ev.MCP.Servers[0].Headers || ev.MCP.Servers[1].Error != "e" {
			t.Errorf("headers %s: the status was lost or invented headers: %+v", headers, ev.MCP)
		}
	}
	one := onlyEvent(t, line, 0).MCP.Servers[0]
	raw, err := json.Marshal(one)
	if err != nil {
		t.Fatal(err)
	}
	if !one.Headers || strings.Contains(string(raw), "SECRET-VALUE") || strings.Contains(string(raw), "Authorization") {
		t.Errorf("headers: %v, and the status as it travels is %s", one.Headers, raw)
	}
}
