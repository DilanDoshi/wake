package mcp

import (
	"strings"
	"testing"
)

// The manager is told where the operator sees what it does in the words the
// operator reads: main chat (owner's 2026-12-15 ruling). Pinned by its words,
// not through a constant, so a revert to the old name goes red here.
func TestTheToolsThatSayWhereTheOperatorSeesThemNameMainChat(t *testing.T) {
	want := map[string]bool{"send_to_agent": false, "send_to_team": false, "set_color": false}
	for _, tool := range Tools() {
		if _, named := want[tool.Name]; !named {
			continue
		}
		want[tool.Name] = true
		if !strings.Contains(tool.Description, "main chat") {
			t.Errorf("%s says %q, want it to say the operator sees it in main chat", tool.Name, tool.Description)
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("tool %s is not in Tools(): the check is looking at the wrong list", name)
		}
	}
}
