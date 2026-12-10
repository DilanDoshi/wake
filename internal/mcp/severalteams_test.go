package mcp

// An agent can be on several teams (owner's 2026-12-08 ask), and the manager's
// tools say so: set_team adds a team and keeps the others, `leave: true` takes
// the agent off one, "none" off every one; list_agents and agent_status name
// every team; send_to_team reaches a team's members however many other teams
// they are on, each agent once.

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const idFront = "1e5c1b8a-0000-4000-8000-000000000009"

func twoTeamFleet() fakeFleet {
	alex := rpc.SessionStatus{ID: idPeter, Name: "peter", State: rpc.StateWorking}
	alex.SetTeams([]string{"backend", "frontend"})
	mira := rpc.SessionStatus{ID: idMira, Name: "mira", State: rpc.StateIdle}
	mira.SetTeams([]string{"backend"})
	delta := rpc.SessionStatus{ID: idFront, Name: "delta", State: rpc.StateIdle}
	delta.SetTeams([]string{"frontend", "docs"})
	return actingFleet(alex, mira, delta)
}

// `leave: true` is its own write, never a set_team that happens to clear one team:
// the daemon fences it as a leave and an agent not on the team is refused there.
func TestSetTeamWithLeaveTakesTheAgentOffOneTeam(t *testing.T) {
	f := twoTeamFleet()
	out := call(t, f, "set_team", map[string]any{agentIDArg: idPeter, teamArg: "backend", leaveArg: true})

	if len(f.acts.left) != 1 || f.acts.left[0] != (groupSet{id: idPeter, value: "backend"}) {
		t.Fatalf("the daemon was asked to leave %+v, want peter off backend", f.acts.left)
	}
	if len(f.acts.teamed) != 0 {
		t.Errorf("a leave also reached SetTeam: %+v", f.acts.teamed)
	}
	if !strings.Contains(out, "peter") || !strings.Contains(out, "backend") {
		t.Errorf("the confirmation does not name who left which team:\n%s", out)
	}
}

// Without `leave` a team is added, and the daemon is never asked to leave one.
func TestSetTeamWithoutLeaveAddsAndNeverLeaves(t *testing.T) {
	for _, leave := range []any{nil, false} {
		f := twoTeamFleet()
		args := map[string]any{agentIDArg: idPeter, teamArg: "docs"}
		if leave != nil {
			args[leaveArg] = leave
		}
		call(t, f, "set_team", args)
		if len(f.acts.teamed) != 1 || len(f.acts.left) != 0 {
			t.Errorf("leave=%v: teamed %+v left %+v, want one add and no leave", leave, f.acts.teamed, f.acts.left)
		}
	}
}

// A leave that is not a plain boolean is refused before the daemon is asked: a
// model that sent "false" as a string must not have it read as true, or as absent.
func TestSetTeamRefusesALeaveThatIsNotABoolean(t *testing.T) {
	for _, bad := range []any{"true", "false", 1, []any{true}} {
		f := twoTeamFleet()
		_, err := callErr(t, f, "set_team", map[string]any{agentIDArg: idPeter, teamArg: "backend", leaveArg: bad})
		if err == nil || !strings.Contains(err.Error(), leaveArg) {
			t.Errorf("leave=%#v was accepted or refused without naming the argument: %v", bad, err)
		}
		if len(f.acts.teamed) != 0 || len(f.acts.left) != 0 {
			t.Errorf("leave=%#v reached the daemon: %+v %+v", bad, f.acts.teamed, f.acts.left)
		}
	}
}

// A leave carries the tag raw like an add: the daemon owns the fence.
func TestLeavePassesTheTagRawForTheDaemonToFence(t *testing.T) {
	for _, tag := range []string{"Backend", "  backend  "} {
		f := twoTeamFleet()
		call(t, f, "set_team", map[string]any{agentIDArg: idPeter, teamArg: tag, leaveArg: true})
		if len(f.acts.left) != 1 || f.acts.left[0].value != tag {
			t.Errorf("a leave edited %q to %+v", tag, f.acts.left)
		}
	}
}

// A daemon that refuses a leave (the agent is not on that team) is not reported as done.
func TestALeaveTheDaemonRefusesIsNotReportedAsDone(t *testing.T) {
	const want = "is not on team"
	f := twoTeamFleet()
	f.actErr = errFleet("peter " + want + " docs")
	if _, err := callErr(t, f, "set_team", map[string]any{agentIDArg: idPeter, teamArg: "docs", leaveArg: true}); err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("a refused leave was reported as done: %v", err)
	}
}

// The manager cannot take itself off a team any more than put itself on one.
func TestTheManagerCannotLeaveATeam(t *testing.T) {
	f := actingFleet(rpc.SessionStatus{ID: idMira, Name: "manager", State: rpc.StateIdle})
	if _, err := callErr(t, f, "set_team", map[string]any{agentIDArg: idMira, teamArg: "x", leaveArg: true}); err == nil {
		t.Error("set_team with leave accepted the manager's own session")
	}
	if len(f.acts.left) != 0 {
		t.Errorf("the manager left a team: %+v", f.acts.left)
	}
}

// The description is what a model reads: it names add, leave and none outright,
// so it does not have to guess that a second set_team keeps the first team.
func TestSetTeamDescriptionSpellsOutAddLeaveAndNone(t *testing.T) {
	var tool Tool
	for _, c := range Tools() {
		if c.Name == "set_team" {
			tool = c
		}
	}
	text := tool.Description
	props, _ := tool.Schema["properties"].(map[string]any)
	for _, p := range []string{teamArg, leaveArg} {
		if d, ok := props[p].(map[string]any); ok {
			text += " " + d["description"].(string)
		} else {
			t.Errorf("set_team has no %q property", p)
		}
	}
	for _, want := range []string{"adds", "several", "leave", `"none"`, "keeps"} {
		if !strings.Contains(text, want) {
			t.Errorf("set_team's text never says %q:\n%s", want, text)
		}
	}
	if d, _ := props[leaveArg].(map[string]any); d["type"] != "boolean" {
		t.Errorf("set_team's leave is typed %v, want boolean: a model reads the schema, not the code", d["type"])
	}
	if req, _ := tool.Schema["required"].([]string); len(req) != 2 {
		t.Errorf("set_team requires %v; leave must stay optional", req)
	}
}

// list_agents names every team an agent is on, in its own order, in one bracket.
func TestListAgentsNamesEveryTeam(t *testing.T) {
	out := call(t, twoTeamFleet(), "list_agents", nil)
	for _, want := range []string{"peter (backend, frontend)", "mira (backend)", "delta (frontend, docs)"} {
		if !strings.Contains(out, want) {
			t.Errorf("list_agents lacks %q:\n%s", want, out)
		}
	}
}

func TestAgentStatusNamesEveryTeam(t *testing.T) {
	out := call(t, twoTeamFleet(), "agent_status", map[string]any{agentIDArg: idPeter})
	if !strings.Contains(out, "team: backend, frontend") {
		t.Errorf("agent_status lacks the team line:\n%s", out)
	}
}

// send_to_team reaches whoever has the team among its teams, in any position,
// and writes each agent once.
func TestSendToTeamReachesAnAgentOnSeveralTeamsOnce(t *testing.T) {
	for _, tc := range []struct {
		team string
		want []string
	}{
		{"backend", []string{idPeter, idMira}},
		{"frontend", []string{idPeter, idFront}},
		{"docs", []string{idFront}},
	} {
		f := twoTeamFleet()
		call(t, f, "send_to_team", map[string]any{teamArg: tc.team, messageArg: "hi"})
		got := map[string]int{}
		for _, s := range f.acts.sent {
			got[s.id]++
		}
		if len(got) != len(tc.want) {
			t.Errorf("team %s reached %v, want %v", tc.team, got, tc.want)
		}
		for _, id := range tc.want {
			if got[id] != 1 {
				t.Errorf("team %s wrote %d messages to %s, want exactly 1 (%v)", tc.team, got[id], id, got)
			}
		}
	}
}
