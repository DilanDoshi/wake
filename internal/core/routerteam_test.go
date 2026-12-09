package core

import (
	"slices"
	"testing"
)

// A team fans a message out to its live members - a scoped broadcast, not a
// mention of one agent and not @all. It is the operator's own grouping (the tag
// on Addressee), resolved here so the room can address it before it fires N turns.

func TestATeamFansOutToItsLiveMembers(t *testing.T) {
	live := []Addressee{
		{ID: "id-thea", Name: "thea", Teams: []string{"backend"}},
		{ID: "id-john", Name: "john", Teams: []string{"backend"}},
		{ID: "id-delta", Name: "delta", Teams: []string{"frontend"}},
	}
	got := Resolve("@backend ship the staging build", live, manager)
	if !slices.Equal(got.Targets, []string{"id-thea", "id-john"}) {
		t.Errorf("targets = %v, want backend's two members and only those", got.Targets)
	}
	if got.Team != "backend" || got.Resolved != "backend" {
		t.Errorf("team=%q resolved=%q, want the team named so the room can draw `→ @backend`", got.Team, got.Resolved)
	}
	if got.Text != "ship the staging build" {
		t.Errorf("text = %q, want the @team stripped like @all", got.Text)
	}
	// A team is not @all: Broadcast means the whole fleet, and the composer target
	// line reads it as such. A team carries its own marker instead.
	if got.Broadcast {
		t.Error("a team route is marked Broadcast; Broadcast means @all and the composer would read it as the whole fleet")
	}
}

// `@Backend` reaches team `backend`: a team is stored lower-case (NormalizeTeam),
// so the mention is folded at the address side too. Without the fold the message
// silently fell through to the manager - a reviewer-found HIGH.
func TestATeamMentionIsCaseInsensitive(t *testing.T) {
	live := []Addressee{
		{ID: "id-thea", Name: "thea", Teams: []string{"backend"}},
		{ID: "id-john", Name: "john", Teams: []string{"backend"}},
	}
	got := Resolve("@Backend ship it", live, manager)
	if !slices.Equal(got.Targets, []string{"id-thea", "id-john"}) {
		t.Errorf("targets = %v, want backend's members: @Backend must reach team backend", got.Targets)
	}
	if got.Team != "backend" || got.Resolved != "backend" {
		t.Errorf("team=%q resolved=%q, want the canonical lower-case name so the room draws @backend", got.Team, got.Resolved)
	}
}

// An agent name wins a collision with a team name - the header's own rule, and
// why the daemon refuses a /team that equals a live name. Belt and braces here:
// the agent-name loop runs before the team step, so even a slipped-through
// collision resolves to the agent.
func TestAnAgentNameWinsOverATeamOfTheSameName(t *testing.T) {
	live := []Addressee{
		{ID: "id-backend", Name: "backend", Teams: []string{"infra"}},
		{ID: "id-other", Name: "other", Teams: []string{"backend"}},
	}
	got := Resolve("@backend hi", live, manager)
	if !slices.Equal(got.Targets, []string{"id-backend"}) || got.Resolved != "backend" || got.Team != "" {
		t.Errorf("targets=%v resolved=%q team=%q, want the live agent named backend, not the team", got.Targets, got.Resolved, got.Team)
	}
}

// A team nobody is in is not a route: it passes through to the service with the
// text intact, exactly like an ended agent's name. A team exists only while a
// live member carries it.
func TestATeamWithNoLiveMembersDoesNotRoute(t *testing.T) {
	live := []Addressee{{ID: "id-thea", Name: "thea", Teams: []string{"backend"}}}
	got := Resolve("@frontend hello", live, manager)
	if !slices.Equal(got.Targets, []string{"id-manager"}) || got.Text != "@frontend hello" || got.Team != "" {
		t.Errorf("a team with no members routed: targets=%v text=%q team=%q", got.Targets, got.Text, got.Team)
	}
}

// Team is set only on a team route, so a caller can tell a scoped broadcast from
// a single mention and from @all. The mirror of TestOnlyABroadcastIsMarkedAsOne.
func TestOnlyATeamRouteCarriesATeam(t *testing.T) {
	live := []Addressee{
		{ID: "id-sydney", Name: "sydney", Teams: []string{"backend"}},
		{ID: "id-alex", Name: "alex"},
	}
	for _, in := range []string{
		"@sydney hello", "@alex hello", "@ghost hello", "@ hello",
		"look at @note.txt", "who is stuck?", "@" + BroadcastName + " hello",
		"@" + ManagerName + " hello",
	} {
		if got := Resolve(in, live, manager); got.Team != "" {
			t.Errorf("Resolve(%q) carried team %q; only a team fan-out may", in, got.Team)
		}
	}
	if got := Resolve("@backend hello", live, manager); got.Team != "backend" {
		t.Error("a team route carries no team: this test would pass against a field nothing sets")
	}
}

// An agent on several teams is reached by each of them, and by a message to two
// of its teams it is still one agent: a team route lists every live member once,
// in the order the fleet is given, whatever number of teams a member is on.
func TestAnAgentOnSeveralTeamsIsReachedByEachOfThemOnce(t *testing.T) {
	live := []Addressee{
		{ID: "id-thea", Name: "thea", Teams: []string{"backend", "frontend"}},
		{ID: "id-john", Name: "john", Teams: []string{"backend"}},
		{ID: "id-delta", Name: "delta", Teams: []string{"frontend", "infra", "backend"}},
		{ID: "id-alex", Name: "alex"},
	}
	for _, tc := range []struct {
		mention string
		want    []string
	}{
		{"@backend go", []string{"id-thea", "id-john", "id-delta"}},
		{"@frontend go", []string{"id-thea", "id-delta"}},
		{"@infra go", []string{"id-delta"}},
	} {
		got := Resolve(tc.mention, live, manager)
		if !slices.Equal(got.Targets, tc.want) {
			t.Errorf("Resolve(%q) targets = %v, want %v", tc.mention, got.Targets, tc.want)
		}
		if got.Team == "" || got.Broadcast {
			t.Errorf("Resolve(%q) team=%q broadcast=%v, want a team route", tc.mention, got.Team, got.Broadcast)
		}
	}
	// @all is the fleet, and an agent on three teams is one of its targets.
	all := Resolve("@all go", live, manager)
	if len(all.Targets) != 4 {
		t.Errorf("@all targets = %v, want each of the four agents once", all.Targets)
	}
}
