//go:build unix

package daemon

// An agent on several teams, through the daemon's whole life: the frames that
// join and leave, a park and a wake in this daemon, a ⌃Q and a wake from the book
// in the next one (what `/resume all`, `/resume <name>` and `/resume <team>`
// write), a crash's hand-over, and a book a daemon from before several teams wrote.

import (
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// joinTeams writes one FrameTeam per team, in order, and waits for the daemon to
// report them all.
func joinTeams(c *testClient, id string, teams ...string) {
	c.t.Helper()
	for _, team := range teams {
		c.send(rpc.Frame{Kind: rpc.FrameTeam, SessionID: id, Text: team})
	}
	awaitTeams(c, id, teams...)
}

// awaitTeams waits for a status naming exactly these teams for id, in this order.
func awaitTeams(c *testClient, id string, teams ...string) rpc.SessionStatus {
	c.t.Helper()
	var got rpc.SessionStatus
	c.await("session "+id+" on teams "+strings.Join(teams, ","), func(f rpc.Frame) bool {
		if (f.Kind != rpc.FrameStatusPush && f.Kind != rpc.FrameStatusReply) || f.Status == nil {
			return false
		}
		got = sessionRow(*f.Status, id)
		return slices.Equal(got.TeamList(), teams)
	})
	return got
}

func TestTeamFramesJoinLeaveAndClear(t *testing.T) {
	fakeClaudeOnPath(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())

	joinTeams(c, idAlpha, "backend", "frontend", "infra")
	if st := c.status(); !slices.Equal(st.Teams, []string{"backend", "frontend", "infra"}) {
		t.Errorf("the report's teams = %v, want each team once in the order it was made", st.Teams)
	}

	c.send(rpc.Frame{Kind: rpc.FrameTeamLeave, SessionID: idAlpha, Text: "Frontend"})
	row := awaitTeams(c, idAlpha, "backend", "infra")
	if row.Team != "backend" {
		t.Errorf("the legacy team is %q, want the first, backend", row.Team)
	}

	// A team it is not on, and the clearing and reserved words, are refused and change nothing.
	for _, bad := range []string{"frontend", rpc.TeamNone, rpc.TeamLeave, ""} {
		c.send(rpc.Frame{Kind: rpc.FrameTeamLeave, SessionID: idAlpha, Text: bad})
		c.await("a refusal of leaving "+bad, func(f rpc.Frame) bool {
			return f.Kind == rpc.FrameError && f.SessionID == idAlpha
		})
	}
	if got := c.status(); !slices.Equal(sessionRow(got, idAlpha).TeamList(), []string{"backend", "infra"}) {
		t.Errorf("a refused leave changed the teams to %v", sessionRow(got, idAlpha).TeamList())
	}

	c.send(rpc.Frame{Kind: rpc.FrameTeam, SessionID: idAlpha, Text: rpc.TeamLeave})
	c.await("a refusal of a team named leave", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && f.SessionID == idAlpha
	})

	c.send(rpc.Frame{Kind: rpc.FrameTeam, SessionID: idAlpha, Text: rpc.TeamNone})
	awaitTeams(c, idAlpha)
}

// The park-ready file follows every change of the list, so a crash hands the
// whole list to the park book.
func TestAMultiTeamAgentIsKeptParkReadyWithEveryTeam(t *testing.T) {
	fakeClaudeOnPath(t, "")
	sock := tempSocket(t)
	d := startDaemonOn(t, sock)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())

	joinTeams(c, idAlpha, "backend", "frontend")
	rec := awaitReady(t, sock, idAlpha, "both teams", func(r parkedRecord) bool { return slices.Equal(r.Teams, []string{"backend", "frontend"}) })
	if rec.Team != "backend" {
		t.Errorf("the park-ready row's legacy team is %q, want backend", rec.Team)
	}
	c.send(rpc.Frame{Kind: rpc.FrameTeamLeave, SessionID: idAlpha, Text: "backend"})
	awaitReady(t, sock, idAlpha, "the team left", func(r parkedRecord) bool { return slices.Equal(r.Teams, []string{"frontend"}) })
}

// ⌃C then a wake in the same daemon, back to back, as /resume <team> writes them.
func TestAnAgentOnSeveralTeamsKeepsEveryOneThroughAParkAndAWake(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	joinTeams(c, idAlpha, "backend", "frontend", "infra")
	spawnTagged(c, idBeta, "sam", "backend")
	managerArgv(c, idAlpha)

	before := c.status()
	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idAlpha})
	if got := c.awaitState(idAlpha, rpc.StateParked).TeamList(); !slices.Equal(got, []string{"backend", "frontend", "infra"}) {
		t.Fatalf("alex parked on %v, want all three teams", got)
	}

	woken := wakeOutcome(c, idAlpha)
	if !woken.woke {
		t.Fatalf("alex was not woken: %s", woken.why)
	}
	if got := woken.row.TeamList(); !slices.Equal(got, []string{"backend", "frontend", "infra"}) {
		t.Errorf("alex woke on %v, want all three teams", got)
	}
	if woken.row.PID == sessionRow(before, idAlpha).PID {
		t.Error("the wake did not start a new process, so it proved nothing")
	}
	// The woken process is told every team, and sam as the one live mate on backend.
	argv := managerArgv(c, idAlpha)
	for _, want := range []string{"backend", "sam", "frontend", "infra"} {
		if !strings.Contains(argv, want) {
			t.Errorf("a woken agent's note is missing %q:\n%s", want, argv)
		}
	}
	// A teammate on a team of the woken one sees the report list both.
	if st := c.status(); !slices.Equal(st.Teams, []string{"backend", "frontend", "infra"}) {
		t.Errorf("the report's teams = %v", st.Teams)
	}
}

// ⌃Q parks the fleet and the next daemon offers every session back with every
// team; each way /resume wakes one - by id (`all`, a name), a team's members - brings it back on all of them.
func TestAFleetParkedByQuitComesBackOnEveryTeamOfEveryAgent(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	joinTeams(c, idAlpha, "backend", "frontend", "infra")
	spawnFor(c, idBeta, "sam", t.TempDir())
	joinTeams(c, idBeta, "frontend", "backend")
	spawnFor(c, idGamma, "riley", t.TempDir())
	for _, id := range []string{idAlpha, idBeta, idGamma} {
		c.awaitState(id, rpc.StateIdle)
		plantTranscript(t, id)
	}

	c.send(rpc.Frame{Kind: rpc.FrameParkAll})
	c.awaitClose()
	d.waitForExit(t)

	want := map[string][]string{
		idAlpha: {"backend", "frontend", "infra"},
		idBeta:  {"frontend", "backend"},
		idGamma: nil,
	}
	book := map[string]parkedRecord{}
	for _, rec := range loadParkBook(parkBookPath(d.socket)) {
		book[rec.ID] = rec
	}
	for id, teams := range want {
		rec, ok := book[id]
		if !ok {
			t.Fatalf("%s is not in the park book", id)
		}
		if !slices.Equal(rec.teamList(), teams) || (len(teams) > 0 && rec.Team != teams[0]) {
			t.Errorf("the book holds %s on Teams=%v Team=%q, want %v and the first as the legacy team", id, rec.Teams, rec.Team, teams)
		}
	}

	startDaemonOn(t, d.socket)
	c2 := attach(t, d.socket)
	parked := map[string]rpc.SessionStatus{}
	for _, p := range c2.status().Parked {
		parked[p.ID] = p
	}
	for id, teams := range want {
		if got := parked[id].TeamList(); !slices.Equal(got, teams) {
			t.Errorf("the next daemon offers %s back on %v, want %v: /resume cannot name a team it does not list", id, got, teams)
		}
	}

	// `/resume all` is one wake per parked session in one write.
	for id := range want {
		c2.send(rpc.Frame{Kind: rpc.FrameWake, SessionID: id})
	}
	// One push in which all three are woken on their own teams: a push carries
	// the whole report, so this is the fleet as /resume all left it.
	woken := c2.await("all three woken on their teams", func(f rpc.Frame) bool {
		if f.Kind != rpc.FrameStatusPush || f.Status == nil {
			return false
		}
		for id, teams := range want {
			s := sessionRow(*f.Status, id)
			if s.PID == 0 || s.State == rpc.StateParked || !slices.Equal(s.TeamList(), teams) {
				return false
			}
		}
		return true
	})
	st := *woken.Status
	for _, team := range []string{"backend", "frontend", "infra"} {
		var members []string
		for _, s := range st.Sessions {
			if slices.Contains(s.TeamList(), team) {
				members = append(members, s.Name)
			}
		}
		slices.Sort(members)
		wantMembers := map[string]string{"backend": "alex,sam", "frontend": "alex,sam", "infra": "alex"}[team]
		if strings.Join(members, ",") != wantMembers {
			t.Errorf("team %s has %v, want %s", team, members, wantMembers)
		}
	}
}

// A park book a daemon from before several teams wrote names one team, and still loads.
func TestAParkBookWithASingleTeamStillLoadsAndWakes(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	sock := tempSocket(t)
	plantTranscript(t, idAlpha)
	dir := t.TempDir()
	book := `[{"id":"` + idAlpha + `","name":"alex","dir":"` + dir + `","parked":"` + time.Now().UTC().Format(time.RFC3339) + `","team":"api"}]`
	if err := os.WriteFile(parkBookPath(sock), []byte(book), 0o600); err != nil {
		t.Fatal(err)
	}
	startDaemonOn(t, sock)
	c := attach(t, sock)
	if got := sessionRow(c.status(), idAlpha).TeamList(); !slices.Equal(got, []string{"api"}) {
		t.Fatalf("an old book's session is offered back on %v, want [api]", got)
	}
	woken := wakeOutcome(c, idAlpha)
	if !woken.woke || !slices.Equal(woken.row.TeamList(), []string{"api"}) {
		t.Errorf("an old book's session woke as %+v (%s), want it back on [api]", woken.row.TeamList(), woken.why)
	}
}

// The reaper hands a crashed fleet's agents to the park book with every team, and
// an old park-ready row with one still hands over.
func TestACrashHandOverKeepsEverySessionsTeams(t *testing.T) {
	sock := tempSocket(t)
	for _, id := range []string{idBeta, idGamma} {
		plantTranscript(t, id)
	}
	several := parkedRecord{ID: idBeta, Name: "alex", Dir: "/tmp/repo", Teams: []string{"api", "web"}, Team: "api"}
	old := parkedRecord{ID: idGamma, Name: "robin", Dir: "/tmp/repo", Team: "web"}
	writeReady(t, sock, map[string]parkedRecord{idAlpha: several, idEcho: old})
	writeRoster(t, rosterPath(sock), []record{
		{ID: idAlpha, Name: "alex", PID: deadPID(t), Started: time.Now().Add(-time.Hour)},
		{ID: idEcho, Name: "robin", PID: deadPID(t), Started: time.Now().Add(-time.Hour)},
	})
	s := newServer(sock)
	s.reapOrphans()

	byID := map[string]rpc.SessionStatus{}
	for _, p := range s.fleet().Parked {
		byID[p.ID] = p
	}
	if got := byID[idBeta].TeamList(); !slices.Equal(got, []string{"api", "web"}) {
		t.Errorf("a crashed agent on two teams is offered back on %v", got)
	}
	if got := byID[idGamma].TeamList(); !slices.Equal(got, []string{"web"}) {
		t.Errorf("a crashed agent on an old row's team is offered back on %v", got)
	}
}

// A fresh daemon over a book of team-tagged sessions lists those teams (the
// report's Teams was built from live sessions alone), so the headers and menus a
// woken agent lands under exist before it does. A book-parked agent is no sidebar
// row, so nothing here is drawn until a wake. The order is stable: each agent's own
// order of teams, agents by id.
func TestAFreshDaemonOverATeamTaggedBookListsThoseTeams(t *testing.T) {
	fakeClaudeOnPath(t, "") // the wake below starts a claude; never the machine's own
	sock := tempSocket(t)
	for _, id := range []string{idAlpha, idBeta, idGamma} {
		plantTranscript(t, id)
	}
	dir := t.TempDir()
	rec := func(id, name string, teams ...string) parkedRecord {
		r := parkedRecord{ID: id, Name: name, Dir: dir, Parked: time.Now().UTC()}
		r.setTeams(teams)
		return r
	}
	book := newParkBook(parkBookPath(sock))
	for _, r := range []parkedRecord{
		rec(idAlpha, "alex", "web", "api"),
		rec(idBeta, "sam", "ops"),
		rec(idGamma, "riley"),
	} {
		if err := book.add(r); err != nil {
			t.Fatal(err)
		}
	}
	startDaemonOn(t, sock)
	c := attach(t, sock)

	want := []string{"web", "api", "ops"}
	if got := c.status().Teams; !slices.Equal(got, want) {
		t.Fatalf("a fresh daemon over the book lists teams %v, want %v: the book's teams are missing from the report", got, want)
	}
	// A second client, and a later report, see the same order.
	if got := attach(t, sock).status().Teams; !slices.Equal(got, want) {
		t.Errorf("a second window is told %v, want the same order %v", got, want)
	}

	// Waking one keeps the order its team held while it was parked.
	woken := wakeOutcome(c, idBeta)
	if !woken.woke {
		t.Fatalf("the parked agent did not come back, so there is no order to compare: %s", woken.why)
	}
	if got := c.status().Teams; !slices.Equal(got, want) {
		t.Errorf("after a wake the teams are %v, want %v", got, want)
	}
}

// A team only the book holds is listed with no live member in the report, which
// is what lets the room's @team completion refuse it as a live team.
func TestAFreshDaemonListsABookTeamWithNoLiveMember(t *testing.T) {
	sock := tempSocket(t)
	plantTranscript(t, idAlpha)
	r := parkedRecord{ID: idAlpha, Name: "alex", Dir: t.TempDir(), Parked: time.Now().UTC()}
	r.setTeams([]string{"api"})
	if err := newParkBook(parkBookPath(sock)).add(r); err != nil {
		t.Fatal(err)
	}
	startDaemonOn(t, sock)
	st := attach(t, sock).status()
	if !slices.Equal(st.Teams, []string{"api"}) {
		t.Fatalf("teams = %v, want [api]", st.Teams)
	}
	for _, s := range st.Sessions {
		if slices.Contains(s.TeamList(), "api") && s.State != rpc.StateParked {
			t.Errorf("%s is live on api in a fleet where every member is parked", s.Name)
		}
	}
}
