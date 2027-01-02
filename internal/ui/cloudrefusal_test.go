package ui

// What a keystroke does to a cloud agent: nothing local, and a sentence that
// names the agent and the verb before the daemon has to.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// cloudRoom is backendRoom with two cloud agents on the backend team: nora working,
// luca waiting on its operator, and the roster cursor on nora.
func cloudRoom(t *testing.T) App {
	t.Helper()
	a := backendRoom(t,
		rpc.SessionStatus{ID: "c1", Name: "nora", Team: "backend", State: rpc.StateWorking, Dir: "/tmp/harbor",
			Cloud: &rpc.CloudStatus{ID: "session_01Nora", URL: "https://claude.ai/code/session_01Nora", StateKnown: true}},
		rpc.SessionStatus{ID: "c2", Name: "luca", Team: "backend", State: rpc.StateBlocked, Dir: "/tmp/harbor",
			Cloud: &rpc.CloudStatus{ID: "session_01Luca", URL: "https://claude.ai/code/session_01Luca", StateKnown: true, Waiting: true}},
	)
	a.roster.Selected = "c1"
	notice.Reset()
	return a
}

func noticeIs(t *testing.T, want ...string) {
	t.Helper()
	n, ok := notice.Latest()
	if !ok {
		t.Fatalf("nothing was said, want %q", want)
	}
	for _, w := range want {
		if !strings.Contains(n.Text, w) {
			t.Errorf("the notice reads %q, want %q in it", n.Text, w)
		}
	}
}

func framesOf(t *testing.T, a App, cmd tea.Cmd) []rpc.Frame {
	t.Helper()
	if cmd == nil {
		return nil
	}
	runEveryCmd(cmd)
	return recorderOf(t, a).taken(t)
}

func TestEveryLocalOnlyVerbHasASentenceNamingTheAgentAndTheVerb(t *testing.T) {
	nora := Agent{Name: "nora", cloud: &cloudSet{}}
	for verb, words := range map[cloudAction]string{
		cloudPark: "parked", cloudInterrupt: "interrupted", cloudMode: "permission mode", cloudFork: "forked", cloudMCP: "MCP",
	} {
		got := cloudRefusal(nora, verb)
		if !strings.HasPrefix(got, "@nora is a cloud agent") || !strings.Contains(got, words) {
			t.Errorf("verb %d says %q, want the agent named and %q", verb, got, words)
		}
	}
	if got := cloudRefusal(Agent{Name: "alex"}, cloudPark); got != "" {
		t.Errorf("a local agent is refused with %q", got)
	}
}

// ⌃C on a cloud agent parks nothing - not it, and not another - and says why.
func TestCtrlCOnACloudAgentParksNothingAndSaysWhy(t *testing.T) {
	a := cloudRoom(t)
	next, cmd := keyed(a, tea.KeyMsg{Type: tea.KeyCtrlC})
	if frames := framesOf(t, next, cmd); len(frames) != 0 {
		t.Fatalf("⌃C wrote %s", brief(frames))
	}
	noticeIs(t, "@nora is a cloud agent", "cannot be parked", quitVerb)
}

func TestEscOnACloudAgentInterruptsNothingAndSaysSo(t *testing.T) {
	a := cloudRoom(t)
	next, cmd := keyed(a, tea.KeyMsg{Type: tea.KeyEsc})
	if frames := framesOf(t, next, cmd); len(frames) != 0 {
		t.Fatalf("esc wrote %s", brief(frames))
	}
	noticeIs(t, "@nora is a cloud agent", "cannot be interrupted from here", "open it in the Claude app")
}

func TestShiftTabOnACloudAgentChangesNoMode(t *testing.T) {
	a := cloudRoom(t)
	next, cmd := keyed(a, tea.KeyMsg{Type: tea.KeyShiftTab})
	if frames := framesOf(t, next, cmd); len(frames) != 0 {
		t.Fatalf("⇧⇥ wrote %s", brief(frames))
	}
	noticeIs(t, "@nora is a cloud agent", "permission mode")
}

func TestForkAndMCPOnACloudAgentWriteNothing(t *testing.T) {
	for draft, want := range map[string]string{
		forkVerb + " @nora": "cannot be forked",
		mcpVerb + " @nora":  "MCP servers",
		"@nora " + forkVerb: "cannot be forked",
	} {
		a := cloudRoom(t)
		if frames := submittedFrames(t, a, draft); len(frames) != 0 {
			t.Errorf("%q wrote %s", draft, brief(frames))
		}
		noticeIs(t, "@nora is a cloud agent", want)
	}
}

func TestPauseOnACloudAgentSaysItCannotBeInterrupted(t *testing.T) {
	for _, draft := range []string{pauseVerb + " @nora", pauseVerb + " @luca"} {
		a := cloudRoom(t)
		if frames := submittedFrames(t, a, draft); len(frames) != 0 {
			t.Errorf("%q wrote %s", draft, brief(frames))
		}
		noticeIs(t, "is a cloud agent", "cannot be interrupted from here")
	}
}

// A team's pause reaches the local mid-turn members, and counts a cloud member as skipped,
// never as paused.
func TestPausingATeamSkipsItsCloudMembers(t *testing.T) {
	next, got := paused(t, cloudRoom(t), pauseVerb+" @backend")
	if len(got) != 1 || got[0] != "s2" {
		t.Errorf("/pause @backend interrupted %v, want thea alone (s2)", got)
	}
	room := strings.Join(strings.Fields(chatText(t, next, "")), " ")
	for _, want := range []string{"paused 1 of @backend (thea)", "@nora", "@luca", "cloud"} {
		if !strings.Contains(room, want) {
			t.Errorf("main chat reads %q, want %q in it", room, want)
		}
	}
}

func TestParkingATeamSkipsItsCloudMembersAndNamesThem(t *testing.T) {
	a := cloudRoom(t)
	frames := submittedFrames(t, a, parkVerb+" @backend")
	for _, f := range frames {
		if f.Kind == rpc.FramePark && (f.SessionID == "c1" || f.SessionID == "c2") {
			t.Fatalf("a park frame names the cloud agent %s", f.SessionID)
		}
	}
	if len(kindIDs(frames, rpc.FramePark)) == 0 {
		t.Fatalf("the local members were not parked: %s", brief(frames))
	}
	noticeIs(t, "@nora", "@luca", "cloud")
}

func TestParkingATeamOfOnlyCloudAgentsParksNothingAndSaysSo(t *testing.T) {
	a := cloudRoom(t).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Teams: []string{"clouds"}, Sessions: []rpc.SessionStatus{
		{ID: "c1", Name: "nora", Team: "clouds", State: rpc.StateWorking, Cloud: &rpc.CloudStatus{StateKnown: true}},
	}}})
	if frames := submittedFrames(t, a, parkVerb+" @clouds"); len(frames) != 0 {
		t.Fatalf("wrote %s", brief(frames))
	}
	noticeIs(t, "@nora", "cloud")
}

// /quit works on a cloud agent and says the session keeps running.
func TestQuitOnACloudAgentStopsItsRowAndSaysTheSessionKeepsRunning(t *testing.T) {
	a := cloudRoom(t)
	frames := submittedFrames(t, a, quitVerb+" @nora")
	if got := kindIDs(frames, rpc.FrameStop); len(got) != 1 || got[0] != "c1" {
		t.Fatalf("/quit @nora wrote %s", brief(frames))
	}
	noticeIs(t, "@nora", "keeps running", "plan")
}
