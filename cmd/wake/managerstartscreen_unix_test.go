//go:build unix

package main

// The manager starting an agent somewhere new, through the real binary: a
// scripted manager runs the MCP server its own --mcp-config names, calls
// spawn_agent, and prints the call and the answer as claude does, so what main
// chat draws is the line the real server, daemon and UI produce together.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const scriptManages = "manages"

// startWord is what the operator types to make the scripted manager spawn: the
// rest of the line is the directory.
const startWord = "start"

func fakeAgentManages(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)
	for line := range agentStdin() {
		text, ok := userTextOf(line)
		if !ok {
			continue
		}
		if dir, asked := strings.CutPrefix(strings.TrimPrefix(text, "@manager "), startWord+" "); asked {
			managesSpawn(sid, dir)
		} else {
			sayText(sid, heardPrefix+text)
		}
		sayResult(sid)
	}
	return 0
}

// managesSpawn calls spawn_agent and prints the tool call and its result.
func managesSpawn(sid, dir string) {
	answer, failed, err := callWakeSpawn(agentArg(os.Args, "--mcp-config"), dir)
	if err != nil {
		sayText(sid, "fake manager: "+err.Error())
		return
	}
	fmt.Printf(`{"type":"assistant","session_id":%q,"message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_spawn","name":"mcp__wake__spawn_agent","input":{"directory":%q}}]}}`+"\n", sid, dir)
	fmt.Printf(`{"type":"user","session_id":%q,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_spawn","is_error":%t,"content":[{"type":"text","text":%q}]}]}}`+"\n", sid, failed, answer)
	sayText(sid, "done asking")
}

// callWakeSpawn runs the server mcp.json names and asks it for one spawn.
func callWakeSpawn(config, dir string) (string, bool, error) {
	raw, err := os.ReadFile(config)
	if err != nil {
		return "", false, err
	}
	var cfg struct {
		Servers map[string]struct {
			Command string            `json:"command"`
			Args    []string          `json:"args"`
			Env     map[string]string `json:"env"`
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &cfg); err != nil {
		return "", false, err
	}
	srv := cfg.Servers["wake"]
	cmd := exec.Command(srv.Command, srv.Args...)
	cmd.Env = os.Environ()
	for k, v := range srv.Env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	call, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": "tools/call",
		"params": map[string]any{"name": "spawn_agent", "arguments": map[string]any{"directory": dir}}})
	if err != nil {
		return "", false, err
	}
	cmd.Stdin = strings.NewReader(string(call) + "\n")
	out, err := cmd.Output()
	if err != nil {
		return "", false, fmt.Errorf("wake mcp: %w", err)
	}
	return readSpawnReply(strings.NewReader(string(out)))
}

func readSpawnReply(r io.Reader) (string, bool, error) {
	var reply struct {
		Result struct {
			Content []struct {
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	line, err := bufio.NewReader(r).ReadBytes('\n')
	if err != nil {
		return "", false, err
	}
	if err := json.Unmarshal(line, &reply); err != nil || len(reply.Result.Content) == 0 {
		return "", false, fmt.Errorf("unreadable reply %q", line)
	}
	return reply.Result.Content[0].Text, reply.Result.IsError, nil
}

// A directory the fleet has no agent in: the line is in main chat, the new agent
// is in the roster, and one in the manager's own directory draws none.
func TestTheManagersStartInANewDirectoryShowsInMainChat(t *testing.T) {
	withScriptedAgent(t, scriptManages)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	home, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", home)
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	workspace := filepath.Join(home, "opened")
	proj := filepath.Join(home, "proj", "api")
	other := filepath.Join(home, "proj", "untrusted")
	for _, d := range []string{workspace, proj, other} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	trust, err := json.Marshal(map[string]any{"projects": map[string]any{proj: map[string]any{"hasTrustDialogAccepted": true}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), trust, 0o600); err != nil {
		t.Fatal(err)
	}

	// A directory of its own, so the resolved HOME above stays the one wake runs with.
	s := startWakeIn(t, workspace, 150, 40)
	s.await("ready")

	s.send(startWord + " " + proj + "\r")
	s.await("manager started @")
	s.await("in ~/proj/api (a new directory for this fleet)")
	s.await("done asking")

	s.send(startWord + " " + other + "\r")
	s.awaitCount("done asking", 2)
	if got := strings.Count(s.text(), "manager started @"); got != 1 {
		t.Errorf("after an untrusted directory main chat holds %d start lines, want the one:\n%s", got, s.text())
	}
}
