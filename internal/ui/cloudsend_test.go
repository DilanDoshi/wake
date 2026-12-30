package ui

// Sending to a cloud agent is the ordinary send path: a cloud row is in the
// roster as a live session and never as a parked one, @name routes to it, and
// the daemon's word on a message - started then completed when the cloud took it,
// an error frame and a cancelled lifecycle when it did not - reaches the queue
// the way any agent's does.

import (
	"slices"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestACloudAgentIsLiveAndNeverParked(t *testing.T) {
	a := cloudRoom(t)
	live := a.live()
	for _, id := range []string{"c1", "c2"} {
		if !slices.ContainsFunc(live, func(w core.Addressee) bool { return w.ID == id }) {
			t.Errorf("%s is not among the agents a message can reach", id)
		}
		if a.parkedAgent(id) || a.endedAgent(id) {
			t.Errorf("%s reads as parked or ended", id)
		}
	}
	for _, agent := range a.fleet.Parked() {
		if agent.IsCloud() {
			t.Errorf("a cloud agent is in the park book: %+v", agent)
		}
	}
}

func TestAMentionReachesACloudAgentThroughTheOrdinarySend(t *testing.T) {
	frames := submittedFrames(t, cloudRoom(t), "@nora look at the failing test")
	sends := sendsOf(frames)
	if len(sends) != 1 || sends[0].SessionID != "c1" || !strings.Contains(sends[0].Text, "look at the failing test") || sends[0].MessageID == "" {
		t.Errorf("wrote %s, want one stamped send to nora", brief(frames))
	}
}

func TestAMessageTypedInACloudConversationIsAnOrdinarySend(t *testing.T) {
	app := newRoomApp(t).withSize(120, 40).withRoster(
		rpc.SessionStatus{ID: "c1", Name: "nora", State: rpc.StateIdle, Dir: "/tmp/harbor", Cloud: &rpc.CloudStatus{StateKnown: true}},
	).openDMWith("c1", "nora").withSize(120, 40)
	_, f := sendTo(t, app, "hello")
	if f.Kind != rpc.FrameSend || f.SessionID != "c1" || f.Text != "hello" || f.MessageID == "" {
		t.Errorf("wrote %+v, want an ordinary stamped send to the cloud agent", f)
	}
}

// The daemon refuses a send with an error frame, as it does any frame it will not do, and the
// window shows its sentence as the notice it already is.
func TestADaemonErrorAboutACloudAgentIsShownAsItIs(t *testing.T) {
	a := cloudRoom(t)
	notice.Reset()
	const said = "nora's cloud session did not take the message: claude said it is not signed in"
	a.applyFrame(rpc.Frame{Kind: rpc.FrameError, SessionID: "c1", Text: said})
	if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, said) {
		t.Errorf("the notice reads %q, want the daemon's sentence", n.Text)
	}
}

// A cancelled lifecycle - what the daemon sends for a send the cloud did not take - clears
// the pin and says nothing was taken back: no recall was asked, so no record of one is drawn.
func TestACancelledCloudSendClearsItsPinAndDrawsNoTakenBackRecord(t *testing.T) {
	a, ids := roomSends(t, cloudRoom(t), "@nora ship it")
	if len(a.queued["c1"]) != 1 {
		t.Fatalf("setup: the line to a working cloud agent is not pinned: %v", a.queued["c1"])
	}
	a = cancelled(a, ids, "c1")
	if len(a.queued["c1"]) != 0 || len(pinRowsOf(a, "")) != 0 {
		t.Errorf("the pin survives a cancelled send: queued %v, rows %q", a.queued["c1"], pinRowsOf(a, ""))
	}
	if roomSays(a, "took back a message") {
		t.Errorf("a refused send is drawn as taken back:\n%s", chatPin(a, ""))
	}
}

// What the cloud took is told as any agent's: started moves the pin into the chat.
func TestAStartedCloudSendEntersTheChatAsAnyAgentsDoes(t *testing.T) {
	a, ids := roomSends(t, cloudRoom(t), "@nora ship it")
	a = a.applyFrame(lifecycleFrame("c1", ids["c1"], "started"))
	if len(pinRowsOf(a, "")) != 0 || !roomSays(a, "@nora ship it") {
		t.Errorf("the line did not enter main chat when the cloud took it:\n%s", chatPin(a, ""))
	}
	a = a.applyFrame(lifecycleFrame("c1", ids["c1"], "completed"))
	if a.inflight["c1"][ids["c1"]] {
		t.Error("a completed send is still in flight")
	}
}
