package ui

// What reaches an agent on several teams: `@team` writes it once for each team
// asked, a team's channel and its verbs take it in whichever team it is on, and
// leaving a team takes it out of that team's alone.

import (
	"slices"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// twoTeamRoom is alex on backend and frontend, bob on backend, cora on frontend,
// each having said a line.
func twoTeamRoom(t *testing.T, states ...string) App {
	t.Helper()
	st := multiTeamStatus()
	for i, s := range states {
		st.Sessions[i].State = s
	}
	a := newRoomApp(t).withSize(200, 40).applyStatus(&st)
	for _, f := range []rpc.Frame{
		frameText("s1", "alex shared work"),
		frameText("s2", "bob backend work"),
		frameText("s3", "cora frontend work"),
	} {
		a = a.applyFrame(f)
	}
	return a
}

// `@backend` and `@frontend` each reach alex, and each agent is written once.
func TestAtTeamReachesAnAgentOnSeveralTeamsOnce(t *testing.T) {
	for _, tc := range []struct {
		team string
		want []string
	}{
		{"backend", []string{"s1", "s2"}},
		{"frontend", []string{"s1", "s3"}},
	} {
		a := twoTeamRoom(t)
		m, cmd := typeAndSubmit(a, "@"+tc.team+" ship it")
		got := kindIDs(sentFrames(t, m.(App), cmd), rpc.FrameSend)
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("@%s wrote to %v, want %v, each once", tc.team, got, tc.want)
		}
	}
}

// A team's channel draws an agent on several teams in each of its teams, and a
// team it is not on draws nothing of it.
func TestAChannelTakesAnAgentOnSeveralTeamsInEveryTeamItIsOn(t *testing.T) {
	st := multiTeamStatus()
	st.Teams = []string{"backend", "frontend", "infra"}
	st.Sessions = append(st.Sessions, onTeams("s4", "dana", rpc.StateIdle, "infra"))
	a := newRoomApp(t).withSize(200, 40).applyStatus(&st)
	for _, f := range []rpc.Frame{
		frameText("s1", "alex shared work"), frameText("s2", "bob backend work"),
		frameText("s3", "cora frontend work"), frameText("s4", "dana infra work"),
	} {
		a = a.applyFrame(f)
	}

	assertRoomShows(t, a.selectChannel("backend"), []string{"alex shared work", "bob backend work"}, []string{"cora frontend work", "dana infra work"})
	assertRoomShows(t, a.selectChannel("frontend"), []string{"alex shared work", "cora frontend work"}, []string{"bob backend work", "dana infra work"})
	assertRoomShows(t, a.selectChannel("infra"), []string{"dana infra work"}, []string{"alex shared work"})
}

// /park @team parks the team's live members, an agent on both teams included, and
// the other team's park asks for it again only if it is still live.
func TestParkATeamParksAnAgentOnSeveralTeamsAndTheOtherTeamFindsItParked(t *testing.T) {
	a := twoTeamRoom(t)

	next, cmd, _ := a.slash(parkVerb + " @backend")
	got := kindIDs(sentFrames(t, next, cmd), rpc.FramePark)
	if !slices.Equal(got, []string{"s1", "s2"}) {
		t.Errorf("/park @backend parked %v, want alex and bob", got)
	}

	// The park confirmed, frontend has only cora left to park.
	a = twoTeamRoom(t, rpc.StateParked, rpc.StateParked, rpc.StateIdle)
	next, cmd, _ = a.slash(parkVerb + " @frontend")
	if got := kindIDs(sentFrames(t, next, cmd), rpc.FramePark); !slices.Equal(got, []string{"s3"}) {
		t.Errorf("/park @frontend, with alex already parked, parked %v, want cora alone", got)
	}
}

// /quit @team confirms over the team's live members, an agent on several teams once.
func TestQuitATeamNamesAnAgentOnSeveralTeamsOnce(t *testing.T) {
	a := twoTeamRoom(t)
	next, _, _ := a.slash(quitVerb + " @frontend")
	if !slices.Equal(next.picker.Targets, []string{"s1", "s3"}) {
		t.Errorf("/quit @frontend targets %v, want alex and cora", next.picker.Targets)
	}
	if n := strings.Count(shown(next), "@alex"); n != 1 {
		t.Errorf("the confirm names alex %d times, want once:\n%s", n, shown(next))
	}
}

// The team-quit card says who stays parked for the team asked: an agent parked on
// both teams once, one parked on another team's alone not at all.
func TestTheQuitCardNamesWhoStaysParkedOnTheTeamAsked(t *testing.T) {
	st := multiTeamStatus()
	st.Sessions = append(st.Sessions,
		onTeams("s4", "dana", rpc.StateParked, "backend", "frontend"),
		onTeams("s5", "eve", rpc.StateParked, "backend"))
	next, _, _ := newRoomApp(t).withSize(200, 40).applyStatus(&st).slash(quitVerb + " @frontend")
	if !slices.Equal(next.picker.Parked, []string{"dana"}) {
		t.Errorf("the confirm holds %v as staying parked, want dana alone", next.picker.Parked)
	}
	if n := strings.Count(shown(next), "@dana"); n != 1 {
		t.Errorf("the card names dana %d times, want once:\n%s", n, shown(next))
	}
	if strings.Contains(shown(next), "@eve") {
		t.Errorf("the card names eve, who is not on frontend:\n%s", shown(next))
	}
}

// /resume <team> wakes every parked member of that team: an agent parked on
// several teams comes back for either, and a team's other members are left alone.
func TestResumeATeamWakesAnAgentParkedOnSeveralTeams(t *testing.T) {
	for _, tc := range []struct {
		team string
		want []string
	}{
		{"backend", []string{"s1", "s2"}},
		{"frontend", []string{"s1", "s3"}},
	} {
		a := twoTeamRoom(t, rpc.StateParked, rpc.StateParked, rpc.StateParked)
		next, cmd, _ := a.slash(resumeVerb + " " + tc.team)
		got := kindIDs(sentFrames(t, next, cmd), rpc.FrameWake)
		slices.Sort(got)
		if !slices.Equal(got, tc.want) {
			t.Errorf("/resume %s woke %v, want %v", tc.team, got, tc.want)
		}
	}
}

// A leave takes the agent out of one team's channel and leaves the other's.
func TestAfterALeaveTheAgentIsInTheOtherTeamAlone(t *testing.T) {
	st := multiTeamStatus()
	st.Sessions[0] = onTeams("s1", "alex", rpc.StateIdle, "frontend") // left backend
	a := newRoomApp(t).withSize(200, 40).applyStatus(&st)
	a = a.applyFrame(frameText("s1", "alex shared work")).applyFrame(frameText("s2", "bob backend work"))

	assertRoomShows(t, a.selectChannel("backend"), []string{"bob backend work"}, []string{"alex shared work"})
	assertRoomShows(t, a.selectChannel("frontend"), []string{"alex shared work"}, nil)
	m, cmd := typeAndSubmit(a, "@backend again")
	if got := kindIDs(sentFrames(t, m.(App), cmd), rpc.FrameSend); !slices.Equal(got, []string{"s2"}) {
		t.Errorf("@backend after alex left wrote to %v, want bob alone", got)
	}
}
