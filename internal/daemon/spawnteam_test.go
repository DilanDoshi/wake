package daemon

// A spawn frame may carry the one team the agent starts on (`/new` in a team chat).
// It is fenced like /team's, before a name is claimed or anything is started, and
// it is the agent's team from its first report and in its fleet note.

import (
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// spawnOnTeam asks for an agent on a team and waits for its row in a report.
func spawnOnTeam(c *testClient, id, name, team string) rpc.SessionStatus {
	c.t.Helper()
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: id, Text: name, Dir: c.t.TempDir(), Team: team})
	var got rpc.SessionStatus
	c.await(name+" in a status reply", func(f rpc.Frame) bool {
		if f.Kind != rpc.FrameStatusReply || f.Status == nil {
			return false
		}
		got = sessionRow(*f.Status, id)
		return got.ID == id && got.State != rpc.StateEnded
	})
	return got
}

func TestASpawnOnATeamIsOnItInItsFirstReportAndItsFleetNote(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	d := startDaemon(t)
	c := attach(t, d.socket)

	first := spawnOnTeam(c, idAlpha, "alex", "Backend") // case folds, as /team's does
	if got := first.TeamList(); !slices.Equal(got, []string{"backend"}) {
		t.Fatalf("the first report names teams %v, want [backend]: the agent must never be seen team-less", got)
	}
	argv := managerArgv(c, idAlpha)
	if want := "--append-system-prompt " + fleetBrief(idAlpha, []membership{{"backend", nil}}); !strings.Contains(argv, want) {
		t.Errorf("a spawn on a team was started as\n  %s\nwant it to carry %q", argv, want)
	}

	spawnOnTeam(c, idBeta, "sam", "backend")
	argv = managerArgv(c, idBeta)
	if want := "--append-system-prompt " + fleetBrief(idBeta, []membership{{"backend", []string{"alex"}}}); !strings.Contains(argv, want) {
		t.Errorf("the second agent on the team was started as\n  %s\nwant it to name its live teammate: %q", argv, want)
	}
}

func TestASpawnWithNoTeamIsOnNone(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	d := startDaemon(t)
	c := attach(t, d.socket)

	if got := spawnOnTeam(c, idAlpha, "alex", "").TeamList(); got != nil {
		t.Errorf("a spawn that named no team is on %v", got)
	}
	if argv, want := managerArgv(c, idAlpha), fleetBrief(idAlpha, nil); !strings.Contains(argv, want) {
		t.Errorf("an ordinary spawn was started as\n  %s\nwant the plain fleet note", argv)
	}
}

// A team no /team could set is refused before a name is claimed, a directory made or a process started.
func TestASpawnOnATeamNoTeamCommandCouldSetStartsNothing(t *testing.T) {
	fakeClaudeOnPath(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)

	for _, team := range []string{
		core.BroadcastName, core.ManagerName, core.ManagerPrefix + "ops", core.NoTeamName, rpc.TeamLeave,
		"-ops", "has space", "bad!", strings.Repeat("x", 33),
	} {
		id := uuid.NewString()
		c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: id, Text: "kit", Dir: c.t.TempDir(), Team: team})
		if why := awaitRefusal(c, id); why == "" {
			t.Errorf("a spawn on team %q was refused with no reason", team)
		}
		if row := sessionRow(c.status(), id); row.ID != "" {
			t.Errorf("a spawn on team %q was refused and a session exists: %+v", team, row)
		}
	}
	if got := spawnFor(c, idAlpha, "kit", c.t.TempDir()); got.Name != "kit" {
		t.Errorf("the name kit came back as %q: a refused spawn must not claim it", got.Name)
	}
}

// configRefusal is the door that runs before a worktree is made, so it, and not
// configFor, is what keeps a refused team from leaving a worktree behind.
func TestTheFrameCheckRefusesATeamBeforeAnythingIsMade(t *testing.T) {
	s := newServer(tempSocket(t))
	if why := s.configRefusal(rpc.Frame{Worktree: "fix-1", Team: core.BroadcastName}); why == "" {
		t.Error("configRefusal took a spawn on the team all")
	}
	if why := s.configRefusal(rpc.Frame{Worktree: "fix-1", Team: "backend"}); why != "" {
		t.Errorf("configRefusal refused a spawn on backend: %s", why)
	}
}

func TestAParkedSpawnKeepsTheTeamItStartedOn(t *testing.T) {
	fakeClaudeOnPath(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)

	spawnOnTeam(c, idAlpha, "alex", "backend")
	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idAlpha})
	c.awaitState(idAlpha, rpc.StateParked)
	if got := sessionRow(c.status(), idAlpha).TeamList(); !slices.Equal(got, []string{"backend"}) {
		t.Errorf("the parked agent is on %v, want [backend]", got)
	}
}

// One fence for a team name, whoever sets it.
func TestFencedTeamIsTheFenceSetTeamAppliesToo(t *testing.T) {
	for _, tc := range []struct {
		in, want string
		refused  bool
	}{
		{in: "backend", want: "backend"},
		{in: " Back-End_2 ", want: "back-end_2"},
		{in: "", refused: true},
		{in: core.NoTeamName, refused: true},
		{in: core.BroadcastName, refused: true},
		{in: core.ManagerName, refused: true},
		{in: core.ManagerPrefix + "x", refused: true},
		{in: rpc.TeamLeave, refused: true},
		{in: "-x", refused: true},
	} {
		got, err := fencedTeam(tc.in)
		if (err != nil) != tc.refused || got != tc.want {
			t.Errorf("fencedTeam(%q) = %q, %v; want %q, refused=%v", tc.in, got, err, tc.want, tc.refused)
		}
		if tc.in == "" || tc.in == core.NoTeamName {
			continue // setTeam reads these as "clear", which a spawn has no use for
		}
		a := teamAgent(t)
		if err := a.setTeam(tc.in); (err != nil) != tc.refused {
			t.Errorf("setTeam(%q) refused=%v, fencedTeam refused=%v: two fences", tc.in, err != nil, tc.refused)
		}
	}
}
