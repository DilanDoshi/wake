package daemon

// Where an MCP server's config lives. mcp_status names a server's scope and not
// its file, and Claude's own /mcp page draws the file, so the daemon works it out
// from the scope and where the agent started, and puts it on the reply a window
// receives.

import (
	"path/filepath"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	mcpProjectFile = ".mcp.json"

	// mcpDynamicWhere is Claude's own words for a server given on its command line.
	mcpDynamicWhere = "Dynamically configured"
)

// mcpLocation is the place scope's servers are configured for a session started
// in dir, or "" for one it cannot place (a connector lives on claude.ai and a
// plugin's server in the plugin). A project's is dir's own .mcp.json, which is
// what Claude's page names even for a server it read from a parent's file.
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
		if dir != "" {
			return filepath.Join(dir, mcpProjectFile)
		}
	case core.MCPScopeDynamic:
		return mcpDynamicWhere
	}
	return ""
}

// physicalDir is dir with its symlinks resolved, as Claude names a project: a
// session started in a linked directory is its real one's.
func physicalDir(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return dir
}

// located is ev with each server of a status reply carrying its location, worked
// out once per scope. The event is the one every client's frame shares, so a reply
// is copied before it is edited, and every other event comes back as it was. A
// location is made of the agent's directory, so it is contained like any other
// string from outside.
func (a *agent) located(ev core.Event) core.Event {
	if ev.Kind != core.KindMCPReply || ev.MCP == nil || len(ev.MCP.Servers) == 0 {
		return ev
	}
	dir := physicalDir(a.dir)
	where := map[string]string{}
	servers := make([]core.MCPServerStatus, len(ev.MCP.Servers))
	for i, s := range ev.MCP.Servers {
		loc, known := where[s.Scope]
		if !known {
			loc = core.Contained(mcpLocation(s.Scope, dir))
			where[s.Scope] = loc
		}
		s.Location = loc
		servers[i] = s
	}
	reply := *ev.MCP
	reply.Servers = servers
	ev.MCP = &reply
	return ev
}
