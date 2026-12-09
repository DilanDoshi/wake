package daemon

// A session's team tag: set under the agent's own lock, carried on the
// snapshot, and written into the park book so it survives ⌃Q. The state verdict
// is renameableStates', shared with rename, label and colour, so a parked or
// ended session is refused for the park book's reason.

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func teamAgent(t *testing.T) *agent {
	t.Helper()
	return newAgent(idAlpha, "sydney", "dev-1", "/repo/api", "",
		core.NewSession(core.Config{SessionID: idAlpha}), func() {})
}

func TestTeamSetsTheTagOnTheSnapshot(t *testing.T) {
	a := teamAgent(t)
	if err := a.setTeam("backend"); err != nil {
		t.Fatalf("setTeam(backend): %v", err)
	}
	if got := a.snapshot().Team; got != "backend" {
		t.Errorf("snapshot().Team = %q, want %q", got, "backend")
	}
}

func TestTeamFoldsCaseAndClears(t *testing.T) {
	a := teamAgent(t)
	if err := a.setTeam("Backend"); err != nil {
		t.Fatalf("setTeam(Backend): %v", err)
	}
	if got := a.snapshot().Team; got != "backend" {
		t.Fatalf("case was not folded: snapshot().Team = %q, want %q", got, "backend")
	}
	if err := a.setTeam(rpc.TeamNone); err != nil {
		t.Fatalf("setTeam(none): %v", err)
	}
	if got := a.snapshot().Team; got != "" {
		t.Errorf("none did not clear: snapshot().Team = %q, want empty", got)
	}
}

func TestARefusedTeamLeavesTheTagUnchanged(t *testing.T) {
	a := teamAgent(t)
	if err := a.setTeam("backend"); err != nil {
		t.Fatalf("setTeam(backend): %v", err)
	}
	if err := a.setTeam("back end"); err == nil {
		t.Fatal("setTeam accepted a two-word team name")
	}
	if got := a.snapshot().Team; got != "backend" {
		t.Errorf("a refused team changed the tag: snapshot().Team = %q, want %q", got, "backend")
	}
}

// The park book is written by the park itself, so a team set on a running
// session is refused once it is parked - the same ruling that refuses a rename.
func TestTeamIsRefusedForAParkedOrEndedSession(t *testing.T) {
	t.Run("parked", func(t *testing.T) {
		a := teamAgent(t)
		a.parked = true
		if err := a.setTeam("infra"); err == nil {
			t.Error("setTeam was allowed on a parked session")
		}
	})
	t.Run("ended", func(t *testing.T) {
		a := teamAgent(t)
		a.ended = true
		if err := a.setTeam("infra"); err == nil {
			t.Error("setTeam was allowed on an ended session")
		}
	})
}

// The team rides into the park book beside the name, label and colour, so ⌃Q
// then wake then /resume brings a session back grouped where it was.
func TestAParkedRecordCarriesTheTeam(t *testing.T) {
	a := teamAgent(t)
	if err := a.setTeam("frontend"); err != nil {
		t.Fatalf("setTeam(frontend): %v", err)
	}
	if got := recordFor(a).Team; got != "frontend" {
		t.Errorf("recordFor(a).Team = %q, want %q: the team did not reach the park book", got, "frontend")
	}
}

func TestAParkedStatusReportsItsTeam(t *testing.T) {
	got := parkedStatus(parkedRecord{ID: idAlpha, Team: "infra"}).Team
	if got != "infra" {
		t.Errorf("parkedStatus(...).Team = %q, want %q", got, "infra")
	}
}

// A team is addressed as @team, so it may not wear a word the router already
// spends: @all broadcasts and @manager reaches the service, and a team of either
// name would be a section nothing could address. reservedNames is the router's
// own set, checked here so a team cannot claim one.
func TestATeamCannotBeAReservedRoutingWord(t *testing.T) {
	for _, word := range []string{core.BroadcastName, core.ManagerName} {
		a := teamAgent(t)
		if err := a.setTeam(word); err == nil {
			t.Errorf("setTeam(%q) was allowed; a team may not wear a reserved routing word", word)
		}
		if got := a.snapshot().Team; got != "" {
			t.Errorf("a refused reserved team was stored: snapshot().Team = %q", got)
		}
	}
}

// The report's team list is first-appearance order, kept as new teams append and
// filtered to the teams a live session wears - an emptied team stops shipping but
// keeps its rank for when a member returns. This is why the order is the daemon's
// and not a client's: only here is it stable across every client and reattach.
func TestOrderTeamsIsCreationOrderFilteredToLiveTeams(t *testing.T) {
	s := &server{}
	got := s.orderTeams([]rpc.SessionStatus{
		{ID: "s1", Team: "backend"},
		{ID: "s2", Team: "frontend"},
		{ID: "s3"},
	})
	if !slices.Equal(got, []string{"backend", "frontend"}) {
		t.Errorf("teams = %v, want [backend frontend] in first-appearance order", got)
	}
	got = s.orderTeams([]rpc.SessionStatus{
		{ID: "s2", Team: "frontend"},
		{ID: "s4", Team: "infra"},
		{ID: "s1", Team: "backend"},
	})
	if !slices.Equal(got, []string{"backend", "frontend", "infra"}) {
		t.Errorf("teams = %v, want the creation order kept as infra appends", got)
	}
	got = s.orderTeams([]rpc.SessionStatus{{ID: "s2", Team: "frontend"}})
	if !slices.Equal(got, []string{"frontend"}) {
		t.Errorf("teams = %v, want only the team a live session still wears", got)
	}
	got = s.orderTeams([]rpc.SessionStatus{
		{ID: "s1", Team: "backend"},
		{ID: "s2", Team: "frontend"},
	})
	if !slices.Equal(got, []string{"backend", "frontend"}) {
		t.Errorf("teams = %v, want backend's original rank restored, not re-appended last", got)
	}
}

// The order follows the /team assignment (noteTeam), not the UUID sort a report is
// built in: two teams created between two status pushes must keep assignment
// order, not session-id order - the concurrency both reviewers flagged.
func TestTeamOrderFollowsAssignmentNotReportSort(t *testing.T) {
	s := &server{}
	s.noteTeam("frontend")
	s.noteTeam("backend")
	// A report whose sessions sort backend-first must still ship frontend first.
	got := s.orderTeams([]rpc.SessionStatus{
		{ID: "a-backend", Team: "backend"},
		{ID: "z-frontend", Team: "frontend"},
	})
	if !slices.Equal(got, []string{"frontend", "backend"}) {
		t.Errorf("teams = %v, want assignment order [frontend backend], not the report's sort", got)
	}
}

// A team may not wear the manager's drawn name: the room's @ menu offers
// @manager-<fleet> as the manager, and core.Resolve tries teams first, so a team
// of that name would take every message meant for the manager.
func TestATeamCannotWearTheManagersPrefix(t *testing.T) {
	a := teamAgent(t)
	for _, team := range []string{"manager-harbor", "Manager-X"} {
		if err := a.setTeam(team); err == nil {
			t.Errorf("setTeam(%q) was accepted; @%s would route to the team, not the manager", team, team)
		}
	}
	if err := a.setTeam("managers"); err != nil {
		t.Errorf("setTeam(managers) was refused, and no manager is drawn so: %v", err)
	}
}

// A team is joined, not replaced: /team backend then /team frontend leaves an
// agent on both, in the order it joined, and joining one it is on changes nothing.
func TestSetTeamAddsATeamAndKeepsTheOthers(t *testing.T) {
	a := teamAgent(t)
	for _, team := range []string{"backend", "Frontend", "backend", "infra"} {
		if err := a.setTeam(team); err != nil {
			t.Fatalf("setTeam(%q): %v", team, err)
		}
	}
	st := a.snapshot()
	if want := []string{"backend", "frontend", "infra"}; !slices.Equal(st.Teams, want) {
		t.Errorf("snapshot().Teams = %v, want %v: joined in order, a repeat joined once", st.Teams, want)
	}
	if st.Team != "backend" {
		t.Errorf("snapshot().Team = %q, want the first team for a client that reads one", st.Team)
	}
}

// A refused join changes nothing, the others included.
func TestARefusedJoinKeepsEveryTeamTheAgentWasOn(t *testing.T) {
	a := teamAgent(t)
	_ = a.setTeam("backend")
	_ = a.setTeam("frontend")
	for _, bad := range []string{"back end", core.BroadcastName, "manager-x", rpc.TeamLeave} {
		if err := a.setTeam(bad); err == nil {
			t.Errorf("setTeam(%q) was accepted", bad)
		}
	}
	if got := a.snapshot().Teams; !slices.Equal(got, []string{"backend", "frontend"}) {
		t.Errorf("a refused team changed the list: %v", got)
	}
}

// `/team leave <name>` takes one team off and keeps the rest.
func TestLeaveTeamRemovesOnlyThatTeam(t *testing.T) {
	a := teamAgent(t)
	for _, team := range []string{"backend", "frontend", "infra"} {
		_ = a.setTeam(team)
	}
	if err := a.leaveTeam("Frontend"); err != nil {
		t.Fatalf("leaveTeam(Frontend): %v", err)
	}
	st := a.snapshot()
	if want := []string{"backend", "infra"}; !slices.Equal(st.Teams, want) || st.Team != "backend" {
		t.Errorf("after leaving frontend: Teams=%v Team=%q, want %v and backend", st.Teams, st.Team, want)
	}
	if err := a.leaveTeam("backend"); err != nil {
		t.Fatal(err)
	}
	if st := a.snapshot(); st.Team != "infra" || !slices.Equal(st.Teams, []string{"infra"}) {
		t.Errorf("leaving the first team left Team=%q Teams=%v, want infra to be the first now", st.Team, st.Teams)
	}
	if err := a.leaveTeam("infra"); err != nil {
		t.Fatal(err)
	}
	if st := a.snapshot(); st.Team != "" || len(st.Teams) != 0 {
		t.Errorf("leaving the last team left Team=%q Teams=%v, want none", st.Team, st.Teams)
	}
}

// Leaving a team the agent is not on is a refusal that says so, and names what
// it is on, so a typo is read rather than swallowed.
func TestLeavingATeamTheAgentIsNotOnIsRefusedAndChangesNothing(t *testing.T) {
	a := teamAgent(t)
	_ = a.setTeam("backend")
	err := a.leaveTeam("frontend")
	if err == nil {
		t.Fatal("leaveTeam(frontend) was accepted by an agent that is not on it")
	}
	for _, want := range []string{"frontend", "backend"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal %q does not name %q", err, want)
		}
	}
	for _, bad := range []string{"", rpc.TeamNone, rpc.TeamLeave, "two words"} {
		if err := a.leaveTeam(bad); err == nil {
			t.Errorf("leaveTeam(%q) was accepted; it names no team", bad)
		}
	}
	if got := a.snapshot().Teams; !slices.Equal(got, []string{"backend"}) {
		t.Errorf("a refused leave changed the list: %v", got)
	}
}

// `/team none` takes an agent off every team it is on.
func TestNoneClearsEveryTeam(t *testing.T) {
	a := teamAgent(t)
	_ = a.setTeam("backend")
	_ = a.setTeam("frontend")
	if err := a.setTeam(rpc.TeamNone); err != nil {
		t.Fatalf("setTeam(none): %v", err)
	}
	if st := a.snapshot(); st.Team != "" || len(st.Teams) != 0 {
		t.Errorf("none left Team=%q Teams=%v", st.Team, st.Teams)
	}
}

// A parked or ended session cannot leave a team either: its record is the one
// writer, as for a join.
func TestLeavingIsRefusedForAParkedOrEndedSession(t *testing.T) {
	for _, state := range []string{"parked", "ended"} {
		a := teamAgent(t)
		_ = a.setTeam("backend")
		a.parked, a.ended = state == "parked", state == "ended"
		if err := a.leaveTeam("backend"); err == nil {
			t.Errorf("leaveTeam was allowed on a %s session", state)
		}
	}
}

// Every team of every session is in the report's order, and an agent's several
// teams take their rank by when each was first named, not by the agent's order.
func TestOrderTeamsCountsEveryTeamOfASession(t *testing.T) {
	s := &server{}
	got := s.orderTeams([]rpc.SessionStatus{
		{ID: "s1", Teams: []string{"backend", "infra"}},
		{ID: "s2", Teams: []string{"frontend"}},
		{ID: "s3", Team: "docs"},
	})
	if want := []string{"backend", "infra", "frontend", "docs"}; !slices.Equal(got, want) {
		t.Errorf("teams = %v, want %v", got, want)
	}
	got = s.orderTeams([]rpc.SessionStatus{{ID: "s2", Teams: []string{"frontend", "infra"}}})
	if want := []string{"infra", "frontend"}; !slices.Equal(got, want) {
		t.Errorf("teams = %v, want %v: only the teams a live session still wears, in the rank they were given", got, want)
	}
}

// Each team a join created is in the creation order, so the roster draws them
// in the order the operator made them.
func TestAJoinRecordsTheTeamsCreationOrder(t *testing.T) {
	s := &server{}
	s.noteTeam("frontend")
	s.noteTeam("backend")
	got := s.orderTeams([]rpc.SessionStatus{{ID: "a", Teams: []string{"backend", "frontend"}}})
	if want := []string{"frontend", "backend"}; !slices.Equal(got, want) {
		t.Errorf("teams = %v, want %v", got, want)
	}
}

// The park book row carries every team and, for a daemon from before several
// teams, the first one; a row from such a daemon, with only the one, still reads.
func TestAParkedRecordCarriesEveryTeamAndTheFirstForAnOlderReader(t *testing.T) {
	a := teamAgent(t)
	_ = a.setTeam("frontend")
	_ = a.setTeam("infra")
	rec := recordFor(a)
	if !slices.Equal(rec.Teams, []string{"frontend", "infra"}) || rec.Team != "frontend" {
		t.Errorf("recordFor: Teams=%v Team=%q", rec.Teams, rec.Team)
	}
	if got := rec.teamList(); !slices.Equal(got, []string{"frontend", "infra"}) {
		t.Errorf("teamList = %v", got)
	}
	// What a daemon from before several teams wrote.
	if got := (parkedRecord{ID: idAlpha, Team: "api"}).teamList(); !slices.Equal(got, []string{"api"}) {
		t.Errorf("an old record's teamList = %v, want [api]", got)
	}
	// The list wins when both are there, and each name is fenced as a restored tag always was.
	mixed := parkedRecord{Team: "old", Teams: []string{"Web", "bad name", "web", "api"}}
	if got := mixed.teamList(); !slices.Equal(got, []string{"web", "api"}) {
		t.Errorf("teamList of a hand-edited record = %v, want [web api]", got)
	}
}

func TestAParkedStatusReportsEveryTeam(t *testing.T) {
	st := parkedStatus(parkedRecord{ID: idAlpha, Teams: []string{"infra", "web"}, Team: "infra"})
	if !slices.Equal(st.TeamList(), []string{"infra", "web"}) || st.Team != "infra" {
		t.Errorf("parkedStatus: Teams=%v Team=%q", st.Teams, st.Team)
	}
	old := parkedStatus(parkedRecord{ID: idAlpha, Team: "api"})
	if !slices.Equal(old.TeamList(), []string{"api"}) {
		t.Errorf("an old record reports %v, want [api]", old.TeamList())
	}
}

// parkedRecord is compared whole to tell a record from the one a reservation was
// made on, and a record that differs only in its teams is another record: a wake
// that read the old list would bring an agent back off a team the operator put it on.
func TestRecordsThatDifferOnlyInTheirTeamsAreNotTheSame(t *testing.T) {
	base := parkedRecord{ID: idAlpha, Name: "alex", Dir: "/repo", Teams: []string{"a", "b"}, Team: "a"}
	if !base.same(parkedRecord{ID: idAlpha, Name: "alex", Dir: "/repo", Teams: []string{"a", "b"}, Team: "a"}) {
		t.Error("equal records, teams included, are not the same")
	}
	for _, other := range []parkedRecord{
		{ID: idAlpha, Name: "alex", Dir: "/repo", Teams: []string{"a"}, Team: "a"},
		{ID: idAlpha, Name: "alex", Dir: "/repo", Teams: []string{"b", "a"}, Team: "a"},
		{ID: idAlpha, Name: "alex", Dir: "/repo", Teams: []string{"a", "b"}},
		{ID: idAlpha, Name: "sam", Dir: "/repo", Teams: []string{"a", "b"}, Team: "a"},
	} {
		if base.same(other) {
			t.Errorf("%+v is taken for %+v", other, base)
		}
	}
	// The park-ready file's test of "nothing a wake reads changed" sees teams as well.
	if sameWakeInputs(base, parkedRecord{ID: idAlpha, Name: "alex", Dir: "/repo", Teams: []string{"a"}, Team: "a"}) {
		t.Error("sameWakeInputs ignores a team the record dropped: the park-ready file would keep the old list")
	}
}

// The book's own reservation checks use the same comparison, so a record whose
// teams changed is not the one a reservation, a commit or a durability check meant.
func TestTheParkBookTellsRecordsApartByTheirTeams(t *testing.T) {
	book := newParkBook(filepath.Join(t.TempDir(), "parked.json"))
	rec := parkedRecord{ID: idAlpha, Name: "alex", Dir: "/repo", Teams: []string{"a", "b"}, Team: "a", Parked: time.Now()}
	if err := book.add(rec); err != nil {
		t.Fatal(err)
	}
	stale := rec
	stale.Teams = []string{"a"}
	if ok, err := book.reserveExact(stale); ok || err != nil {
		t.Errorf("reserveExact on a record with another team list = %v, %v; want it refused", ok, err)
	}
	if book.isDurable(stale) {
		t.Error("isDurable calls a record with another team list durable")
	}
	if ok, err := book.reserveExact(rec); !ok || err != nil {
		t.Errorf("reserveExact on the held record = %v, %v; want it taken", ok, err)
	}
}
