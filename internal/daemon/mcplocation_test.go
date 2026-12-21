package daemon

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

// Claude's status names a server's scope and not the file it is read from, so
// the daemon works that out, as Claude's own /mcp page does: the config file
// for a user server, the same file and the project for a local one, the
// nearest .mcp.json for a project's, and nothing for what it cannot place.
func TestAMCPServersConfigLocationIsWorkedOutFromItsScope(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	root := t.TempDir()
	deep := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".mcp.json"), []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(cfg, ".claude.json")
	for _, c := range []struct {
		scope, dir, want string
	}{
		{core.MCPScopeUser, deep, file},
		{core.MCPScopeLocal, deep, file + " [project: " + deep + "]"},
		{core.MCPScopeProject, deep, filepath.Join(root, ".mcp.json")},
		{core.MCPScopeProject, t.TempDir(), ""}, // no .mcp.json up the tree: nothing invented
		{core.MCPScopeDynamic, deep, "Dynamically configured"},
		{core.MCPScopeClaudeAI, deep, ""},
		{core.MCPScopePlugin, deep, ""},
		{"somethingnew", deep, ""},
	} {
		if got := mcpLocation(c.scope, c.dir); got != c.want {
			t.Errorf("mcpLocation(%q, %q) = %q, want %q", c.scope, c.dir, got, c.want)
		}
	}
}

// A status reply is the event every client's frame shares, so the location is
// put on a copy: the original reply is never edited.
func TestLocatingAStatusReplyLeavesTheOriginalAlone(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	a := &agent{dir: "/work/app"}
	servers := []core.MCPServerStatus{{Name: "u", Scope: core.MCPScopeUser}, {Name: "d", Scope: core.MCPScopeDynamic}}
	ev := core.Event{Kind: core.KindMCPReply, MCP: &core.MCPResult{Ask: core.MCPAskServers, Servers: servers}}

	got := a.located(ev)
	if got.MCP.Servers[0].Location != filepath.Join(cfg, ".claude.json") || got.MCP.Servers[1].Location != "Dynamically configured" {
		t.Errorf("located = %+v", got.MCP.Servers)
	}
	if servers[0].Location != "" || ev.MCP.Servers[0].Location != "" {
		t.Error("the shared reply was edited in place")
	}
	if other := (core.Event{Kind: core.KindMCPReply, MCP: &core.MCPResult{Ask: core.MCPAskReconnect}}); a.located(other).MCP != other.MCP {
		t.Error("a reply with no servers was copied")
	}
}
