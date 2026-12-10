package ui

// Cases the first round of several-teams tests left to a mutation to find: the
// roster window and ⇧↓ over a cursor in a later box, a parked agent from the book
// on more than one team, a second team that only live agents wear, and a click on a
// dispatch row under an agent's other box.

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// A roster taller than its window scrolls to the row the cursor is on, which for an
// agent in two boxes is the one in its Box, not the agent's first.
func TestTheRosterWindowFollowsTheCursorsOwnCopy(t *testing.T) {
	var sessions []rpc.SessionStatus
	sessions = append(sessions, onTeams("s0", "alex", rpc.StateIdle, "backend", "frontend"))
	for i := 1; i <= 12; i++ {
		sessions = append(sessions, onTeams(fmt.Sprintf("s%d", i), fmt.Sprintf("filler%02d", i), rpc.StateIdle, "backend"))
	}
	agents := multiTeamAgents(t, rpc.Status{Running: true, Teams: []string{"backend", "frontend"}, Sessions: sessions})

	out := stripANSI(Roster{Selected: "s0", Box: "frontend"}.View(agents, noSubsOf, boxedWidth, 7))
	if !strings.Contains(out, "alex") || !strings.Contains(out, "frontend") {
		t.Errorf("the window does not show the cursor's row, alex in frontend, below a tall backend box:\n%s", out)
	}
}

// ⇧↓ from a cursor whose box the agent has left steps on from the agent's own row,
// not from the top of the sidebar.
func TestMoveFromABoxTheAgentHasLeftStepsOnFromItsOwnRow(t *testing.T) {
	st := rpc.Status{Running: true, Teams: []string{"backend", "frontend"}, Sessions: []rpc.SessionStatus{
		onTeams("s1", "alex", rpc.StateIdle, "frontend"), // left backend
		onTeams("s2", "bob", rpc.StateIdle, "backend"),
		onTeams("s3", "cora", rpc.StateIdle, "frontend"),
	}}
	agents := multiTeamAgents(t, st)
	got := Roster{Selected: "s1", Box: "backend"}.Move(agents, noSubsOf, 1)
	if got.Selected != "s3" {
		t.Errorf("⇧↓ from alex (whose backend box is gone) landed on %q, want cora, the row after alex's frontend one", got.Selected)
	}
}

// An agent parked from the book on two teams is offered and resumed by each: the
// book's list is the whole list, not its first team.
func TestAParkBookAgentOnSeveralTeamsIsResumedByEachOfThem(t *testing.T) {
	st := rpc.Status{Running: true, Parked: []rpc.SessionStatus{onTeams("p1", "alex", rpc.StateParked, "backend", "frontend")}}
	for _, team := range []string{"backend", "frontend"} {
		a := newRoomApp(t).withSize(200, 40).applyStatus(&st)
		if a = a.withDraft(resumeVerb + " " + team[:3]); !slices.Contains(a.completion.offers, team) {
			t.Errorf("/resume %s offers %v, want the team %s", team[:3], a.completion.offers, team)
		}
		next, cmd, _ := a.slash(resumeVerb + " " + team)
		if got := kindIDs(sentFrames(t, next, cmd), rpc.FrameWake); !slices.Equal(got, []string{"p1"}) {
			t.Errorf("/resume %s woke %v, want the parked agent p1", team, got)
		}
	}
}

// `@frontend` is offered when the team is only some live agent's second one.
func TestATeamIsOfferedOnAnAgentsSecondTeamToo(t *testing.T) {
	st := multiTeamStatus()
	st.Sessions = st.Sessions[:2] // alex on backend and frontend, bob on backend: frontend is alex's second
	a := newRoomApp(t).withSize(200, 40).applyStatus(&st).withDraft("@fron")
	if !slices.Contains(a.completion.offers, agentPrefix+"frontend") {
		t.Errorf("@fron offers %v, want @frontend: alex is live on it", a.completion.offers)
	}
}

// A click on a dispatch row under an agent's second box puts the cursor on that box.
func TestAClickOnADispatchRowInTheSecondBoxPutsTheCursorThere(t *testing.T) {
	a := multiTeamApp(t, multiTeamStatus())
	sub := started("t1", "d1", "counting lines", "general-purpose", core.TaskAgent)
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &sub})
	for y := range a.paneHeight() {
		spot, ok := a.clickedRow(y)
		if !ok || spot.dispatch != "d1" || spot.agent.Box() != "frontend" {
			continue
		}
		a, _ = click(a, sidebarX(a), y)
		if a.roster.Selected != "s1" || a.roster.Box != "frontend" || a.roster.SelectedTask != "d1" {
			t.Errorf("the cursor is %+v after a click on alex's dispatch under frontend, want alex, frontend, d1", a.roster)
		}
		return
	}
	t.Fatal("no dispatch row is drawn under alex's frontend box")
}
