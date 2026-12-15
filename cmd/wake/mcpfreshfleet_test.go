package main

// A fresh fleet is a manager alone, and it has to be able to start the first
// agent. The bound on spawn_agent is the directories the fleet's sessions were
// started in, the manager's own included; these hold that a manager-only report
// names one and accepts it, end to end through the socket.

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/daemon"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const freshFleetManager = "1e5c1b8a-0000-4000-8000-00000000f001"

func managerOnlyFleet(dir string) rpc.Status {
	return rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: freshFleetManager, Name: core.ManagerName, Dir: dir, State: rpc.StateIdle},
	}}
}

func spawnFrames(frames []rpc.Frame) []rpc.Frame {
	var out []rpc.Frame
	for _, f := range frames {
		if f.Kind == rpc.FrameSpawn {
			out = append(out, f)
		}
	}
	return out
}

// The tools through the real entrypoint, against a report with only the manager
// in it: list_agents names its directory, spawn_agent there puts one ordinary
// spawn on the wire, and any other directory puts none.
func TestAManagerAloneInAFleetCanStartAnAgentWhereItWasOpened(t *testing.T) {
	d := startFakeDaemon(t, 0, managerOnlyFleet("/tmp/harbor"))

	list, isErr := toolCall(t, d.socket, "list_agents", nil)
	if isErr || !strings.Contains(list, "/tmp/harbor") {
		t.Fatalf("list_agents on a manager-only fleet answered %q: nothing tells the manager a directory it may pass to spawn_agent", list)
	}

	out, isErr := toolCall(t, d.socket, "spawn_agent", map[string]any{"directory": "/tmp/harbor"})
	if isErr {
		t.Fatalf("spawn_agent in the manager's own directory failed: %s", out)
	}
	spawns := spawnFrames(d.frames())
	if len(spawns) != 1 || spawns[0].Dir != "/tmp/harbor" {
		t.Fatalf("the daemon received %+v, want exactly one spawn in /tmp/harbor", spawns)
	}
	if _, err := uuid.Parse(spawns[0].SessionID); err != nil || spawns[0].SessionID == freshFleetManager {
		t.Errorf("the spawn carries id %q, want a fresh UUID", spawns[0].SessionID)
	}
	if spawns[0].Role == rpc.RoleManager {
		t.Error("the manager's spawn_agent asked for a second manager")
	}

	if out, isErr := toolCall(t, d.socket, "spawn_agent", map[string]any{"directory": "/tmp/elsewhere"}); !isErr || !strings.Contains(out, "/tmp/harbor") {
		t.Errorf("spawn_agent in a directory no session is in answered %q (error %v), want a refusal that lists /tmp/harbor", out, isErr)
	}
	if n := len(spawnFrames(d.frames())); n != 1 {
		t.Errorf("the daemon received %d spawns, want still 1: a refused directory starts nothing", n)
	}
}

// The same, against the real daemon and a real manager spawn made the way a
// bare `wake` makes it: the report the daemon builds carries the directory the
// manager was started in, and the tools read it off the socket and start a
// second session there.
func TestARealFleetsManagerStartsItsFirstAgentInTheFolderItWasOpenedIn(t *testing.T) {
	withScriptedAgent(t, "")
	opened := t.TempDir()
	t.Chdir(opened)
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("Getwd: %v", err)
	}
	d := startRealDaemon(t)
	if err := startManager(d.socket, spawnOpts{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("the manager was refused: %v", err)
	}

	st, err := daemon.Status(d.socket)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if len(st.Sessions) != 1 || st.Sessions[0].Name != core.ManagerName || st.Sessions[0].Dir != cwd {
		t.Fatalf("a fresh fleet reports %+v, want only the manager, started in %q", st.Sessions, cwd)
	}

	list, _ := toolCall(t, d.socket, "list_agents", nil)
	if !strings.Contains(list, cwd) {
		t.Fatalf("list_agents answered %q, want it to name %q", list, cwd)
	}
	out, isErr := toolCall(t, d.socket, "spawn_agent", map[string]any{"directory": cwd})
	if isErr {
		t.Fatalf("the manager could not start an agent in the folder it was opened in: %s", out)
	}
	if st, err = daemon.Status(d.socket); err != nil || len(st.Sessions) != 2 {
		t.Errorf("after the spawn the fleet reports %+v (err %v), want the manager and one agent", st.Sessions, err)
	}
}

// The manager was started in a symlinked folder (the daemon records that
// spelling) and asks for it by the real path, as claude tells a model its cwd:
// the agent starts, in the fleet's spelling.
func TestARealFleetsManagerCanNameItsSymlinkedStartDirectoryByItsRealPath(t *testing.T) {
	withScriptedAgent(t, "")
	real, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	t.Chdir(link)
	if got, err := os.Getwd(); err != nil || got != link {
		t.Skipf("the working directory reads %q (%v), not the symlink %q: nothing to spell two ways here", got, err, link)
	}
	d := startRealDaemon(t)
	if err := startManager(d.socket, spawnOpts{}, &bytes.Buffer{}); err != nil {
		t.Fatalf("the manager was refused: %v", err)
	}

	out, isErr := toolCall(t, d.socket, "spawn_agent", map[string]any{"directory": real})
	if isErr {
		t.Fatalf("the real path of the manager's start directory was refused: %s", out)
	}

	st, err := daemon.Status(d.socket)
	if err != nil || len(st.Sessions) != 2 {
		t.Fatalf("the fleet reports %+v (err %v), want the manager and one agent", st.Sessions, err)
	}
	for _, s := range st.Sessions {
		if s.Dir != link {
			t.Errorf("%s runs in %q, want the fleet's spelling %q", s.Name, s.Dir, link)
		}
	}
}
