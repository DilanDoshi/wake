package ui

// A cloud agent's conversation: the bar and the banner name the cloud and draw
// only the facts it has, and a session asking its operator something carries one
// pinned line saying where to answer it, since no card can.

import (
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// cloudClockAt holds the clock the bar reads, and puts it back.
func cloudClockAt(t *testing.T, now time.Time) {
	t.Helper()
	was := cloudNow
	cloudNow = func() time.Time { return now }
	t.Cleanup(func() { cloudNow = was })
}

var cloudEpoch = time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC)

func TestCloudReadWordsSayHowStaleWhatIsOnScreenCanBe(t *testing.T) {
	cloudClockAt(t, cloudEpoch)
	read := func(ago time.Duration) string {
		return cloudReadWords(Agent{cloud: &cloudSet{readAt: cloudEpoch.Add(-ago).UnixMilli()}})
	}
	for ago, want := range map[time.Duration]string{
		0: "read just now", 4 * time.Second: "read just now", 12 * time.Second: "read 10s ago", 59 * time.Second: "read 55s ago",
		60 * time.Second: "read 1m ago", 59 * time.Minute: "read 59m ago", 3 * time.Hour: "read 3h ago", 50 * time.Hour: "read 2d ago",
		-time.Minute: "read just now",
	} {
		if got := read(ago); got != want {
			t.Errorf("%v ago says %q, want %q", ago, got, want)
		}
	}
	if got := cloudReadWords(Agent{cloud: &cloudSet{}}); got != "not read yet" {
		t.Errorf("a conversation never copied down says %q", got)
	}
	if got := cloudReadWords(Agent{}); got != "" {
		t.Errorf("a local agent says %q", got)
	}
}

func TestACloudBarNamesTheCloudAndDrawsNoLocalFact(t *testing.T) {
	cloudClockAt(t, cloudEpoch)
	a := cloudAgent(t, "nora", rpc.StateIdle, rpc.CloudStatus{StateKnown: true, Repo: "acme/widgets", ReadAt: cloudEpoch.Add(-12 * time.Second).UnixMilli()})
	a.Model, a.ContextTokens, a.ContextWindow, a.Effort = "claude-sonnet-5-5", 100, 1000, "max"
	bar := stripANSI(statusBar(a, "auto", 100, dmBarRows))
	for _, want := range []string{cloudGlyph + " cloud", "acme/widgets", "read 10s ago"} {
		if !strings.Contains(bar, want) {
			t.Errorf("the bar reads %q, want %q in it", bar, want)
		}
	}
	for _, not := range []string{"permissions", "ctx:", "Sonnet", "effort:"} {
		if strings.Contains(bar, not) {
			t.Errorf("a cloud bar draws %q: %q", not, bar)
		}
	}
	if got := stripANSI(statusBar(cloudAgent(t, "luca", rpc.StateIdle, rpc.CloudStatus{}), "auto", 100, dmBarRows)); !strings.Contains(got, "state unknown") {
		t.Errorf("a state claude did not say is not in the bar: %q", got)
	}
}

// The bar is drawn per change: the words move when the age crosses a step, and not before.
func TestACloudBarRedrawsWhenTheReadAgeMovesAStep(t *testing.T) {
	a := cloudAgent(t, "nora", rpc.StateIdle, rpc.CloudStatus{StateKnown: true, ReadAt: cloudEpoch.UnixMilli()})
	d := DM{Agent: a}
	cloudClockAt(t, cloudEpoch.Add(10*time.Second))
	first := d.withBar(80)
	cloudClockAt(t, cloudEpoch.Add(12*time.Second))
	if again := first.withBar(80); again.barFrom != first.barFrom {
		t.Error("the bar was drawn again inside one step of the age")
	}
	cloudClockAt(t, cloudEpoch.Add(30*time.Second))
	if later := first.withBar(80); later.barFrom == first.barFrom || !strings.Contains(stripANSI(later.bar), "read 30s ago") {
		t.Errorf("the bar did not follow the age: %q", stripANSI(later.bar))
	}
}

func TestACloudBannerNamesTheCloudAgent(t *testing.T) {
	a := cloudAgent(t, "nora", rpc.StateIdle, rpc.CloudStatus{StateKnown: true, Repo: "acme/widgets"})
	got := stripANSI(dmBanner(a, 100).text)
	if !strings.Contains(got, "nora · "+cloudGlyph+" cloud agent · acme/widgets") {
		t.Errorf("the banner reads %q", got)
	}
}

// cloudDM is the conversation of one cloud agent, open in a pane of its own size.
func cloudDM(t *testing.T, c rpc.CloudStatus, state string, width int) DM {
	t.Helper()
	a := newRoomApp(t).withSize(width, 40).withRoster(
		rpc.SessionStatus{ID: "c1", Name: "nora", State: state, Dir: "/tmp/harbor", Cloud: &c},
	).openDMWith("c1", "nora").withSize(width, 40)
	return a.dmFor("c1")
}

// The waiting line is one row of chrome the pane counts, so a pane with it is no taller than its size.
func TestAWaitingCloudAgentsConversationPinsWhereToAnswerIt(t *testing.T) {
	cloudClockAt(t, cloudEpoch)
	waiting := cloudDM(t, rpc.CloudStatus{StateKnown: true, Waiting: true}, rpc.StateBlocked, 200)
	idle := cloudDM(t, rpc.CloudStatus{StateKnown: true}, rpc.StateIdle, 200)
	if got := stripANSI(waiting.View(waiting.width, waiting.height)); !strings.Contains(got, "waiting on you: open it in the Claude app ("+appVerb+")") {
		t.Errorf("a waiting cloud agent's conversation carries no pin:\n%s", got)
	}
	if got := stripANSI(idle.View(idle.width, idle.height)); strings.Contains(got, "waiting on you") {
		t.Errorf("an idle cloud agent's conversation says it is waiting:\n%s", got)
	}
	if rows := strings.Count(waiting.View(waiting.width, waiting.height), "\n") + 1; rows != waiting.height {
		t.Errorf("the pane is %d rows tall in a %d-row pane: the pin is chrome the layout has to count", rows, waiting.height)
	}
}

// In a pane too narrow for the sentence the command is still whole.
func TestTheWaitingPinKeepsTheCommandWhenThePaneIsNarrow(t *testing.T) {
	narrow := cloudDM(t, rpc.CloudStatus{StateKnown: true, Waiting: true}, rpc.StateBlocked, 120)
	got := stripANSI(narrow.View(narrow.width, narrow.height))
	if !strings.Contains(got, cloudWaitingShort) {
		t.Errorf("a narrow pane (%d columns) pins %q", narrow.width, got)
	}
}
