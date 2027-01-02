package mcp

// spawn_agent's cloud arguments: an agent on Claude's cloud is asked for only by
// saying so, and the words that go with it are refused beside a local one.

import (
	"strings"
	"testing"
)

func TestSpawnAgentCarriesACloudChoiceWithItsTaskEnvironmentAndTeam(t *testing.T) {
	acts := &actions{}
	f := fakeFleet{status: occupied("/repo/api"), acts: acts}

	got := call(t, f, "spawn_agent", map[string]any{
		dirArg: "/repo/api", cloudArg: true, taskArg: "fix the login redirect", environmentArg: "env_01", briefTeamArg: "ops",
	})

	if len(acts.spawned) != 1 {
		t.Fatalf("spawned %d, want 1", len(acts.spawned))
	}
	o := acts.spawned[0]
	if !o.Cloud || o.Task != "fix the login redirect" || o.Environment != "env_01" || o.Team != "ops" {
		t.Fatalf("the fleet was asked for %+v: a cloud choice that never reaches the wire is the feature doing nothing", o)
	}
	if !strings.Contains(got, "Asked Claude's cloud") || !strings.Contains(got, "list_agents shows it once it exists") {
		t.Errorf("the answer says nothing of a cloud start taking a moment: %q", got)
	}
}

func TestSpawnAgentRefusesCloudWordsBesideALocalAgent(t *testing.T) {
	for _, key := range []string{taskArg, environmentArg, briefTeamArg} {
		acts := &actions{}
		f := fakeFleet{status: occupied("/repo/api"), acts: acts}
		_, err := callErr(t, f, "spawn_agent", map[string]any{dirArg: "/repo/api", key: "x"})
		if err == nil || !strings.Contains(err.Error(), key+" goes with cloud: true") {
			t.Errorf("%s with no cloud: err = %v", key, err)
		}
		if len(acts.spawned) != 0 {
			t.Errorf("%s with no cloud started an agent anyway", key)
		}
	}
}

func TestSpawnAgentRefusesANonBooleanCloud(t *testing.T) {
	acts := &actions{}
	f := fakeFleet{status: occupied("/repo/api"), acts: acts}
	if _, err := callErr(t, f, "spawn_agent", map[string]any{dirArg: "/repo/api", cloudArg: "yes"}); err == nil || len(acts.spawned) != 0 {
		t.Fatalf("a cloud that is no boolean was read as one: err %v, spawned %v", err, acts.spawned)
	}
}

func TestSpawnAgentAdvertisesCloudAndItsLimits(t *testing.T) {
	var found bool
	for _, tool := range Tools() {
		if tool.Name != "spawn_agent" {
			continue
		}
		found = true
		props := tool.Schema["properties"].(map[string]any)
		for _, key := range []string{cloudArg, taskArg, environmentArg, briefTeamArg} {
			if _, ok := props[key]; !ok {
				t.Errorf("spawn_agent's schema has no %q", key)
			}
		}
		if !strings.Contains(tool.Description, "cannot be interrupted") && !strings.Contains(tool.Description, "not interrupted") {
			t.Errorf("the description does not say what a cloud agent cannot do: %q", tool.Description)
		}
	}
	if !found {
		t.Fatal("no spawn_agent tool")
	}
}
