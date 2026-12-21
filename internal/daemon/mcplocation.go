package daemon

// Where an MCP server's config lives. mcp_status names a server's scope and not
// its file, and Claude's own /mcp page draws the file, so the daemon works it out
// from the scope and where the agent started, and puts it on the reply a window
// receives.

import (
	"os"
	"path/filepath"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	mcpProjectFile = ".mcp.json"

	// mcpDynamicWhere is Claude's own words for a server given on its command line.
	mcpDynamicWhere = "Dynamically configured"
)

// mcpLocation is the place scope's servers are configured for a session started
// in dir, or "" for one it cannot place (a connector lives on claude.ai, a
// plugin's server in the plugin, and no .mcp.json up the tree names no file).
func mcpLocation(scope, dir string) string {
	switch scope {
	case core.MCPScopeUser, core.MCPScopeLocal:
		file, err := core.ConfigFile()
		if err != nil {
			return ""
		}
		if scope == core.MCPScopeLocal && dir != "" {
			file += " [project: " + dir + "]"
		}
		return file
	case core.MCPScopeProject:
		return nearestProjectFile(dir)
	case core.MCPScopeDynamic:
		return mcpDynamicWhere
	}
	return ""
}

// nearestProjectFile is the .mcp.json in dir or the closest directory above it,
// the way Claude finds a project's, and "" when there is none.
func nearestProjectFile(dir string) string {
	for dir != "" {
		path := filepath.Join(dir, mcpProjectFile)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			return path
		}
		up := filepath.Dir(dir)
		if up == dir {
			break
		}
		dir = up
	}
	return ""
}

// located is ev with each server of a status reply carrying its location. The
// event is the one every client's frame shares, so a reply is copied before it
// is edited, and every other event comes back as it was.
func (a *agent) located(ev core.Event) core.Event {
	if ev.Kind != core.KindMCPReply || ev.MCP == nil || len(ev.MCP.Servers) == 0 {
		return ev
	}
	servers := make([]core.MCPServerStatus, len(ev.MCP.Servers))
	for i, s := range ev.MCP.Servers {
		s.Location = mcpLocation(s.Scope, a.dir)
		servers[i] = s
	}
	reply := *ev.MCP
	reply.Servers = servers
	ev.MCP = &reply
	return ev
}
