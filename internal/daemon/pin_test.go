package daemon

// The pinned message bar's daemon half: an agent is told its own session id
// through its environment, and the daemon serves the pin frames an agent's
// `wake pin` writes - into rpc.Status.Pins, in memory and nowhere else.

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// `wake pin` finds the agent that ran it by WAKE_SESSION_ID, so every start path
// has to put the id the daemon files the row under into the process's own
// environment. fakeArgv reports it the way a real claude's children would see it.
func TestAnAgentIsStartedWithItsOwnSessionIDInItsEnvironment(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	d := startDaemon(t)
	c := attach(t, d.socket)

	spawnFor(c, idBeta, "alex", t.TempDir())
	c.await("the agent reporting its session id", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameEvent && f.SessionID == idBeta && f.Event != nil &&
			strings.Contains(f.Event.Text, "session env: WAKE_SESSION_ID="+idBeta)
	})
}

// pinTexts is the notes in a report's pins, oldest first.
func pinTexts(pins []rpc.Pin) []string {
	out := make([]string, len(pins))
	for i, p := range pins {
		out[i] = p.Text
	}
	return out
}

// awaitPins waits for a report whose pins are exactly want, in that order, and
// returns them.
func awaitPins(c *testClient, want ...string) []rpc.Pin {
	c.t.Helper()
	var got []rpc.Pin
	c.await("a report with the pins "+strings.Join(want, " | "), func(f rpc.Frame) bool {
		if f.Status == nil || !slices.Equal(pinTexts(f.Status.Pins), want) {
			return false
		}
		got = f.Status.Pins
		return true
	})
	return got
}

// pinRefusal sends a frame and returns the daemon's refusal, or "" when the daemon
// took it: the status written behind it answers after any refusal (dispatch is
// serial per connection).
func pinRefusal(c *testClient, f rpc.Frame) string {
	c.t.Helper()
	c.send(f)
	c.send(rpc.Frame{Kind: rpc.FrameStatus})
	got := c.await("the refusal of "+f.Kind+" or the status behind it", func(r rpc.Frame) bool {
		return (r.Kind == rpc.FrameError && r.SessionID == f.SessionID) || r.Kind == rpc.FrameStatusReply
	})
	if got.Kind == rpc.FrameError {
		c.await("the status behind the refusal", func(r rpc.Frame) bool { return r.Kind == rpc.FrameStatusReply })
		return got.Text
	}
	return ""
}

// awaitReport waits for a report that satisfies ok: for a claim about a moment (an
// agent parked, an agent ended) the pins alone could match a report from before it.
func awaitReport(c *testClient, what string, ok func(rpc.Status) bool) rpc.Status {
	c.t.Helper()
	var got rpc.Status
	c.await(what, func(f rpc.Frame) bool {
		if f.Status == nil || !ok(*f.Status) {
			return false
		}
		got = *f.Status
		return true
	})
	return got
}

func TestAPinReachesTheReportAsTheAgentsOwnAndIsFenced(t *testing.T) {
	fakeClaudeOnPath(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idBeta, "alex", t.TempDir())

	if why := pinRefusal(c, rpc.Frame{Kind: rpc.FramePin, SessionID: idBeta, Text: "  need\tthe\n staging key \x1b[2J"}); why != "" {
		t.Fatalf("the daemon refused a pin from a live agent: %s", why)
	}
	pins := awaitPins(c, "need the staging key [2J")
	if pins[0].SessionID != idBeta || pins[0].ID == 0 {
		t.Errorf("the pin is %+v, want it filed under the agent that wrote it with an id", pins[0])
	}
}

func TestAFourthPinReplacesTheAgentsOldestAndTheSameNoteTwiceIsOne(t *testing.T) {
	fakeClaudeOnPath(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idBeta, "alex", t.TempDir())
	spawnFor(c, idAlpha, "sam", t.TempDir())

	for _, text := range []string{"one", "two", "two", "three"} {
		c.send(rpc.Frame{Kind: rpc.FramePin, SessionID: idBeta, Text: text})
	}
	c.send(rpc.Frame{Kind: rpc.FramePin, SessionID: idAlpha, Text: "sam's"})
	first := awaitPins(c, "one", "two", "three", "sam's")
	if first[0].ID == first[1].ID || first[1].ID == first[2].ID {
		t.Errorf("pins share an id: %+v", first)
	}

	c.send(rpc.Frame{Kind: rpc.FramePin, SessionID: idBeta, Text: "four"})
	awaitPins(c, "two", "three", "sam's", "four")
}

func TestAPinIsRefusedWhenThereIsNothingToPinFor(t *testing.T) {
	fakeClaudeOnPath(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idBeta, "alex", t.TempDir())
	spawnManager(c, idAlpha)

	cases := []struct {
		name, id, text, want string
	}{
		{"no words", idBeta, "  \n ", rpc.PinNeedsWords},
		{"an unknown session", uuid.NewString(), "hello", "unknown session"},
		{"the manager", idAlpha, "hello", "manager"},
	}
	for _, tc := range cases {
		if why := pinRefusal(c, rpc.Frame{Kind: rpc.FramePin, SessionID: tc.id, Text: tc.text}); !strings.Contains(why, tc.want) {
			t.Errorf("%s: refusal %q, want it to say %q", tc.name, why, tc.want)
		}
	}

	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idBeta})
	awaitReport(c, "the park", func(st rpc.Status) bool { return stateOf(st, idBeta) == rpc.StateParked })
	if why := pinRefusal(c, rpc.Frame{Kind: rpc.FramePin, SessionID: idBeta, Text: "hello"}); !strings.Contains(why, "parked") {
		t.Errorf("a parked agent's refusal is %q, want it to say it is parked", why)
	}
}

func TestUnpinTakesOnePinOrAllOfAnAgentsAndAStaleIdIsNothing(t *testing.T) {
	fakeClaudeOnPath(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idBeta, "alex", t.TempDir())
	spawnFor(c, idAlpha, "sam", t.TempDir())
	for _, text := range []string{"a", "b"} {
		c.send(rpc.Frame{Kind: rpc.FramePin, SessionID: idBeta, Text: text})
	}
	c.send(rpc.Frame{Kind: rpc.FramePin, SessionID: idAlpha, Text: "sam's"})
	pins := awaitPins(c, "a", "b", "sam's")

	c.send(rpc.Frame{Kind: rpc.FrameUnpin, SessionID: idBeta, Text: strconv.FormatUint(pins[0].ID, 10)})
	awaitPins(c, "b", "sam's")
	if why := pinRefusal(c, rpc.Frame{Kind: rpc.FrameUnpin, SessionID: idBeta, Text: strconv.FormatUint(pins[0].ID, 10)}); why != "" {
		t.Errorf("a pin that is already gone was refused (%q): two windows dismissing at once both mean it", why)
	}
	if why := pinRefusal(c, rpc.Frame{Kind: rpc.FrameUnpin, SessionID: idBeta, Text: "all of them"}); why == "" {
		t.Error("an unpin with a word for an id was taken")
	}
	c.send(rpc.Frame{Kind: rpc.FrameUnpin, SessionID: idBeta})
	awaitPins(c, "sam's")
}

func TestAnAgentsPinsGoWithItsEndingAndStayThroughAPark(t *testing.T) {
	fakeClaudeOnPath(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idBeta, "alex", t.TempDir())
	spawnFor(c, idAlpha, "sam", t.TempDir())
	c.send(rpc.Frame{Kind: rpc.FramePin, SessionID: idBeta, Text: "alex's"})
	c.send(rpc.Frame{Kind: rpc.FramePin, SessionID: idAlpha, Text: "sam's"})
	awaitPins(c, "alex's", "sam's")

	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idBeta})
	awaitReport(c, "alex parked and both pins kept", func(st rpc.Status) bool {
		return stateOf(st, idBeta) == rpc.StateParked && slices.Equal(pinTexts(st.Pins), []string{"alex's", "sam's"})
	})

	c.send(rpc.Frame{Kind: rpc.FrameStop, SessionID: idAlpha})
	awaitReport(c, "sam ended and only alex's pin left", func(st rpc.Status) bool {
		return stateOf(st, idAlpha) == rpc.StateEnded && slices.Equal(pinTexts(st.Pins), []string{"alex's"})
	})
}

// A wake after a /clear files the agent under its new conversation, and its pins
// follow it there.
func TestAWokenAgentKeepsItsPinsUnderItsNewId(t *testing.T) {
	spenders(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	turn(c, idAlpha, "one")
	turn(c, idAlpha, clearCommand)
	c.send(rpc.Frame{Kind: rpc.FramePin, SessionID: idAlpha, Text: "carry me"})
	awaitPins(c, "carry me")

	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idAlpha})
	var conversation string
	c.await("the park", func(f rpc.Frame) bool {
		for _, s := range statusSessions(f) {
			if s.ID == idAlpha && s.State == rpc.StateParked {
				conversation = s.Conversation
				return true
			}
		}
		return false
	})
	if conversation == "" || conversation == idAlpha {
		t.Fatalf("the park reports conversation %q, so this test is not about a re-keying wake", conversation)
	}
	c.send(rpc.Frame{Kind: rpc.FrameWake, SessionID: conversation})
	awaitReport(c, "the pin filed under the id the agent came back as", func(st rpc.Status) bool {
		return stateOf(st, conversation) == rpc.StateIdle && len(st.Pins) == 1 && st.Pins[0].SessionID == conversation
	})
}

// Wake owns almost no state: a pin is in the daemon's memory and in no file.
func TestAPinIsWrittenNowhereOnDisk(t *testing.T) {
	fakeClaudeOnPath(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idBeta, "alex", t.TempDir())
	c.send(rpc.Frame{Kind: rpc.FramePin, SessionID: idBeta, Text: "a-note-nobody-may-write-down"})
	awaitPins(c, "a-note-nobody-may-write-down")
	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idBeta})
	awaitReport(c, "the park", func(st rpc.Status) bool { return stateOf(st, idBeta) == rpc.StateParked })

	err := filepath.WalkDir(filepath.Dir(d.socket), func(path string, e os.DirEntry, err error) error {
		if err != nil || e.IsDir() || e.Type()&os.ModeSocket != 0 {
			return nil
		}
		if raw, rerr := os.ReadFile(path); rerr == nil && strings.Contains(string(raw), "a-note-nobody-may-write-down") {
			t.Errorf("%s holds a pin: pins are memory only", path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

// A pin cannot land after its agent's ending took the agent's pins down: the check
// that the agent is still held and the add are one step under the fleet's lock, as
// retire's delete and forget are.
func TestAPinCannotLandOnAnAgentThatHasEnded(t *testing.T) {
	s := newServer(tempSocket(t))
	held, gone := &agent{id: idBeta}, &agent{id: idAlpha}
	s.agents[idBeta] = held
	if changed, err := s.pinTo(held, "kept"); !changed || err != nil {
		t.Fatalf("a held agent's pin: changed %v, err %v", changed, err)
	}
	if changed, err := s.pinTo(gone, "late"); changed || err == nil {
		t.Errorf("a pin for an agent the fleet no longer holds: changed %v, err %v, want a refusal", changed, err)
	}
	if got := pinTexts(s.pins.list()); !slices.Equal(got, []string{"kept"}) {
		t.Errorf("the book holds %q, want only the held agent's note", got)
	}
}

// Every launch path puts the agent's own id in its environment - a wake after a
// /clear files the agent under its conversation, and its new process is told that.
func TestAWokenAgentIsStartedWithTheIdItWasFiledUnder(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idBeta, "alex", t.TempDir())
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idBeta, Text: clearCommand})
	var conversation string
	awaitReport(c, "the conversation after a /clear", func(st rpc.Status) bool {
		conversation = sessionRow(st, idBeta).Conversation
		return conversation != "" && conversation != idBeta
	})
	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idBeta})
	awaitReport(c, "the park", func(st rpc.Status) bool { return stateOf(st, idBeta) == rpc.StateParked })
	c.send(rpc.Frame{Kind: rpc.FrameWake, SessionID: conversation})
	c.await("the woken agent reporting its session id", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameEvent && f.Event != nil && strings.Contains(f.Event.Text, "session env: WAKE_SESSION_ID="+conversation)
	})
}
