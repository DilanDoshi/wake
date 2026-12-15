package core

import (
	"slices"
	"testing"
)

// `none` is the agents with no team, addressed as a team is: `@none words` fans
// out to every live agent wearing no team, each once. The manager is the service,
// never in live, so it is left out as @all leaves it out.

func untaggedFleet() []Addressee {
	return []Addressee{
		{ID: "id-thea", Name: "thea", Teams: []string{"backend"}},
		{ID: "id-kit", Name: "kit"},
		{ID: "id-juno", Name: "juno", Teams: []string{}},
		{ID: "id-delta", Name: "delta", Teams: []string{"frontend", "infra"}},
		{ID: "id-iris", Name: "iris"},
	}
}

func TestNoTeamFansOutToLiveAgentsWithNoTeamEachOnce(t *testing.T) {
	got := Resolve("@none ship the notes", untaggedFleet(), manager)
	if want := []string{"id-kit", "id-juno", "id-iris"}; !slices.Equal(got.Targets, want) {
		t.Errorf("targets = %v, want %v: the agents with no team, in the fleet's order, and no teamed agent", got.Targets, want)
	}
	if got.Team != NoTeamName || got.Resolved != NoTeamName {
		t.Errorf("team=%q resolved=%q, want %q so the room draws `→ @none`", got.Team, got.Resolved, NoTeamName)
	}
	if got.Text != "ship the notes" {
		t.Errorf("text = %q, want the mention stripped as a team's is", got.Text)
	}
	if got.Broadcast {
		t.Error("the no-team route is marked Broadcast; Broadcast means @all")
	}
}

func TestNoTeamNeverReachesTheService(t *testing.T) {
	got := Resolve("@none ship it", untaggedFleet(), manager)
	if slices.Contains(got.Targets, manager.ID) {
		t.Errorf("targets = %v hold the manager: it is the service, reached by @manager alone", got.Targets)
	}
	if direct := Resolve("@manager ship it", untaggedFleet(), manager); !slices.Equal(direct.Targets, []string{manager.ID}) {
		t.Errorf("@manager targets = %v, want the service still reached by its own name", direct.Targets)
	}
}

func TestANoTeamMentionIsCaseInsensitive(t *testing.T) {
	got := Resolve("@None ship it", untaggedFleet(), manager)
	if want := []string{"id-kit", "id-juno", "id-iris"}; !slices.Equal(got.Targets, want) || got.Team != NoTeamName {
		t.Errorf("targets=%v team=%q, want @None to reach the agents with no team like @none", got.Targets, got.Team)
	}
}

// With every live agent on a team there is nobody for `none` to reach: it is no
// route, and falls through as an unanswered name does, so the caller can refuse it.
func TestNoTeamWithNobodyLiveWithoutOneDoesNotRoute(t *testing.T) {
	live := []Addressee{{ID: "id-thea", Name: "thea", Teams: []string{"backend"}}}
	got := Resolve("@none hello", live, manager)
	if !slices.Equal(got.Targets, []string{manager.ID}) || got.Text != "@none hello" || got.Team != "" {
		t.Errorf("targets=%v text=%q team=%q, want the literal text passed to the service", got.Targets, got.Text, got.Team)
	}
}

// A real team of the same word cannot exist (rpc.NormalizeTeam refuses it), but the
// router does not rely on that: an agent's own name is still resolved first.
func TestAnAgentNameWinsOverTheNoTeamWord(t *testing.T) {
	live := []Addressee{{ID: "id-none", Name: NoTeamName}, {ID: "id-kit", Name: "kit"}}
	got := Resolve("@none hi", live, manager)
	if !slices.Equal(got.Targets, []string{"id-none"}) || got.Team != "" {
		t.Errorf("targets=%v team=%q, want the live agent named none", got.Targets, got.Team)
	}
}

func TestOnTeamIsMembershipAndNoTeamIsHavingNone(t *testing.T) {
	for _, tc := range []struct {
		name string
		addr Addressee
		team string
		want bool
	}{
		{"member", Addressee{Teams: []string{"backend", "infra"}}, "infra", true},
		{"not a member", Addressee{Teams: []string{"backend"}}, "infra", false},
		{"no teams is no team", Addressee{}, NoTeamName, true},
		{"an empty list is no team", Addressee{Teams: []string{}}, NoTeamName, true},
		{"a teamed agent is not no team", Addressee{Teams: []string{"backend"}}, NoTeamName, false},
		{"no teams is on no real team", Addressee{}, "backend", false},
		{"the empty word is no team's", Addressee{}, "", false},
	} {
		if got := tc.addr.OnTeam(tc.team); got != tc.want {
			t.Errorf("%s: OnTeam(%q) = %v, want %v", tc.name, tc.team, got, tc.want)
		}
	}
}
