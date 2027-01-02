package ui

// The review's findings: what a cloud agent is never given or told, on every surface that
// acts on or describes an agent, not only the ones the first pass found.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// A !command runs on this machine, in a directory the agent has no copy of here: refused first.
func TestABangOnACloudAgentRunsNothingHere(t *testing.T) {
	for draft, name := range map[string]string{"@nora !echo hi": "main chat", "@luca !echo hi": "main chat, waiting one"} {
		m, cmd := cloudRoom(t).withDraft(draft).submit(false)
		if cmd != nil {
			t.Errorf("%s: %q started a command", name, draft)
		}
		noticeIs(t, "is a cloud agent", "cannot run a !command")
		if got := m.(App).composer().Value(); got != draft {
			t.Errorf("%s: the refused draft was cleared (%q): it stays to be fixed", name, got)
		}
	}
	dm := cloudRoom(t).openDMWith("c1", "nora").withSize(160, 40)
	if _, cmd := typeAndSubmit(dm, "!echo hi"); cmd != nil {
		t.Error("a !command typed in a cloud conversation started a command")
	}
	noticeIs(t, "@nora is a cloud agent", "cannot run a !command")
	// A local agent's bang still runs, so this is no refusal of every bang.
	if _, cmd := cloudRoom(t).withDraft("@sydney !echo hi").submit(false); cmd == nil {
		t.Error("a !command to a local agent no longer runs")
	}
}

// ⌃C on the board's cursored row parks nothing and registers no park wait.
func TestBoardCtrlCOnACloudRowParksNothing(t *testing.T) {
	m, _ := typeAndSubmit(cloudRoom(t), boardVerb)
	a := m.(App)
	for range 12 { // walk the board's cursor onto a cloud row
		if a.boardAgents()[a.boardCursor(a.boardAgents())].IsCloud() {
			break
		}
		next, _ := a.Update(tea.KeyMsg{Type: tea.KeyDown})
		a = next.(App)
	}
	if got := a.boardAgents()[a.boardCursor(a.boardAgents())]; !got.IsCloud() {
		t.Fatalf("setup: the board's cursor is on %s, not a cloud row", got.Name)
	}
	next, cmd := a.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if cmd != nil {
		t.Fatalf("⌃C on a cloud row wrote %s", brief(framesOf(t, next.(App), cmd)))
	}
	if !next.(App).board.Up || len(next.(App).parking) != 0 {
		t.Errorf("the refused park closed the board or left a park wait: up=%v waits=%v", next.(App).board.Up, next.(App).parking)
	}
	noticeIs(t, "is a cloud agent", "cannot be parked")
}

// unknownRoom is cloudRoom with remy, a cloud agent whose state claude has not said.
func unknownRoom(t *testing.T) (App, Agent) {
	t.Helper()
	a := cloudRoom(t).withRoster(rpc.SessionStatus{ID: "c3", Name: "remy", State: rpc.StateIdle, Dir: "/tmp/harbor", Cloud: &rpc.CloudStatus{ID: "session_01Remy"}})
	agent, _ := a.fleet.Agent("c3")
	return a, agent
}

// An unknown state is never idle: not on the board, a tile, /status, the jump box or the away picker.
func TestAnUnknownCloudStateIsNeverIdleOnAnySurface(t *testing.T) {
	a, remy := unknownRoom(t)
	local := Agent{Name: "sydney", State: rpc.StateIdle}
	if stateWordOf(local) != rpc.StateIdle || stateWordOf(remy) == rpc.StateIdle {
		t.Fatalf("the helper says %q for a local idle agent and %q for an unknown cloud one", stateWordOf(local), stateWordOf(remy))
	}
	surfaces := map[string]string{
		"board row": boardRow(remy, false, 8, 8, 70, markNone),
		"tile":      a.tile(remy, 40, 8, markNone),
		"jump row":  a.jumpRow(remy, false, 100),
	}
	for name, drawn := range surfaces {
		got := stripANSI(drawn)
		if strings.Contains(got, "idle") || strings.Contains(got, glyphOf(rpc.StateIdle)) || !strings.Contains(got, "unknown") {
			t.Errorf("%s draws an unknown state as\n%s", name, got)
		}
	}
	name := ""
	for _, row := range a.statusRows(remy, StatusView{}) {
		if row[0] == "Name" {
			name = row[1]
		}
	}
	if strings.Contains(name, "idle") || !strings.Contains(name, "unknown") {
		t.Errorf("/status says %q", name)
	}
	if got := a.awayGlyph("c3"); got != unknownGlyph {
		t.Errorf("the away picker marks it %q, want %q", got, unknownGlyph)
	}
	if w, _ := boardColumns([]Agent{remy}); w == 0 {
		t.Error("the board's columns do not measure the row")
	}
}

// A cloud agent runs no workflow here: main chat's /workflows asks for none of theirs, and one aimed at a
// cloud agent is refused with a sentence.
func TestWorkflowsNeverAsksACloudAgent(t *testing.T) {
	frames := submittedFrames(t, cloudRoom(t), workflowsVerb)
	asked := kindIDs(frames, rpc.FrameWorkflows)
	if len(asked) == 0 {
		t.Fatalf("setup: /workflows asked nobody: %s", brief(frames))
	}
	for _, id := range asked {
		if id == "c1" || id == "c2" {
			t.Errorf("/workflows asked the cloud agent %s", id)
		}
	}
	if frames := submittedFrames(t, cloudRoom(t), workflowsVerb+" @nora"); len(frames) != 0 {
		t.Errorf("/workflows @nora wrote %s", brief(frames))
	}
	noticeIs(t, "@nora is a cloud agent", "no workflows")
}
