package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/mcp"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// The manager can never start an agent able to reach bypass: spawn_agent has no
// argument for it, and one a model invents is read by nothing, so the frame it
// writes carries no opt-in however the call is spelled.
func TestSpawnAgentCarriesNoBypassOptInHoweverTheCallIsSpelled(t *testing.T) {
	for _, extra := range []map[string]any{
		{"allow_bypass": true},
		{"bypass_permissions": true},
		{"bypass": true},
		{"permission_mode": "bypassPermissions"},
		{"permissionMode": "bypassPermissions", "allow_dangerously_skip_permissions": true},
	} {
		d := startFakeDaemon(t, 0, oneAgentFleet(mcpPeter, "peter"))
		args := map[string]any{"directory": "/repos/api"}
		for k, v := range extra {
			args[k] = v
		}
		toolCall(t, d.socket, "spawn_agent", args)
		got := d.lastOfKind(rpc.FrameSpawn)
		if got.Kind != rpc.FrameSpawn {
			t.Fatalf("spawn_agent(%v) wrote no spawn frame", args)
		}
		if got.AllowBypass {
			t.Errorf("spawn_agent(%v) wrote a frame carrying the bypass opt-in", args)
		}
	}
}

// What a manager is shown - every tool's name, words and schema - says nothing of
// bypass, so there is no argument to be talked into.
func TestNoManagerToolMentionsBypass(t *testing.T) {
	tools := mcp.Tools()
	if len(tools) == 0 {
		t.Fatal("the manager has no tools, so this test read nothing")
	}
	for _, tool := range tools {
		raw, err := json.Marshal([]any{tool.Name, tool.Description, tool.Schema})
		if err != nil {
			t.Fatalf("marshal %v: %v", tool, err)
		}
		lower := strings.ToLower(string(raw))
		for _, word := range []string{"bypass", "dangerously", "skip-permissions"} {
			if strings.Contains(lower, word) {
				t.Errorf("a manager tool mentions %q: %s", word, raw)
			}
		}
	}
}
