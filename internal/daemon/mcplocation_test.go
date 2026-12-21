package daemon

import (
	"os"
	"path/filepath"
	"strings"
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
	dir := filepath.Join(t.TempDir(), "a", "b")
	file := filepath.Join(cfg, ".claude.json")
	for _, c := range []struct {
		scope, dir, want string
	}{
		{core.MCPScopeUser, dir, file},
		{core.MCPScopeLocal, dir, file + " [project: " + dir + "]"},
		{core.MCPScopeProject, dir, filepath.Join(dir, ".mcp.json")}, // Claude's own label, parent's file or not
		{core.MCPScopeProject, "", ""},
		{core.MCPScopeDynamic, dir, "Dynamically configured"},
		{core.MCPScopeClaudeAI, dir, ""},
		{core.MCPScopePlugin, dir, ""},
		{"somethingnew", dir, ""},
	} {
		if got := mcpLocation(c.scope, c.dir); got != c.want {
			t.Errorf("mcpLocation(%q, %q) = %q, want %q", c.scope, c.dir, got, c.want)
		}
	}
}

// Claude names a project by its real directory, and a directory name is a
// string from outside: a session started through a link says where it really is,
// and a name with control characters reaches no window raw.
func TestALocationIsThePhysicalDirectoryAndIsContained(t *testing.T) {
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)
	real := t.TempDir()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	want, err := filepath.EvalSymlinks(real)
	if err != nil {
		t.Fatal(err)
	}
	ev := core.Event{Kind: core.KindMCPReply, MCP: &core.MCPResult{Ask: core.MCPAskServers,
		Servers: []core.MCPServerStatus{{Name: "p", Scope: core.MCPScopeProject}, {Name: "l", Scope: core.MCPScopeLocal}}}}
	got := (&agent{dir: link}).located(ev).MCP.Servers
	if got[0].Location != filepath.Join(want, ".mcp.json") || !strings.Contains(got[1].Location, "[project: "+want+"]") {
		t.Errorf("locations through a link = %q, %q; want the real directory %q", got[0].Location, got[1].Location, want)
	}
	odd := (&agent{dir: "/work/\x1b]0;pwn\x07app"}).located(ev).MCP.Servers
	for _, s := range odd {
		if strings.ContainsAny(s.Location, "\x1b\x07") {
			t.Errorf("a control character reached %q", s.Location)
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
