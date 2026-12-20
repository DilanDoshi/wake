package ui

// A live assistant or user event now carries its record's uuid as MessageID
// (core.Event.MessageID), which a restored one always did. The window reads
// MessageID as a send's stamp - the queue's pins, the resume lines, the room's
// provenance and fork copies - and none of that may move because a live record's
// uuid is now there. This folds every recorded stream twice, once as decoded and
// once with the uuid taken off the events that never carried one before, and
// holds everything the window keeps to be the same.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// foldedStream is what a window holds after a recorded stream has been applied
// to the conversation it has open.
type foldedStream struct {
	dm, room []string
	queued   []string
	state    string
	ids      int
}

func foldStream(t *testing.T, path string, stripped bool) foldedStream {
	t.Helper()
	conn, _ := pipeClient(t)
	a := dmApp(conn, Stream{}, "s1", "alex").withSize(140, 40)
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	var out foldedStream
	for _, line := range strings.Split(strings.TrimRight(string(body), "\n"), "\n") {
		events, err := core.DecodeLine([]byte(line))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, ev := range events {
			if ev.MessageID != "" && ev.Kind != core.KindMessageState {
				out.ids++
				if stripped {
					ev.MessageID = ""
				}
			}
			ev.SessionID = "s1"
			a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &ev})
		}
	}
	out.dm = dmLines(t, a, "s1")
	for i := a.room.tr.lines.first(); i < a.room.tr.lines.len(); i++ {
		out.room = append(out.room, ansi.Strip(a.room.tr.lines.at(i)))
	}
	for _, q := range a.queued["s1"] {
		out.queued = append(out.queued, q.id)
	}
	if ag, ok := a.fleet.Agent("s1"); ok {
		out.state = ag.State
	}
	return out
}

func TestALiveRecordsUUIDChangesNothingTheWindowKeeps(t *testing.T) {
	fresh(t)
	files, err := filepath.Glob("../../testdata/stream/*.jsonl")
	if err != nil || len(files) == 0 {
		t.Fatalf("no recorded streams found (%v): this would pass over nothing", err)
	}
	carried := 0
	for _, path := range files {
		t.Run(filepath.Base(path), func(t *testing.T) {
			with, without := foldStream(t, path, false), foldStream(t, path, true)
			carried += with.ids
			if strings.Join(with.dm, "\n") != strings.Join(without.dm, "\n") {
				t.Errorf("the conversation reads differently with a live record's uuid on its events")
			}
			if strings.Join(with.room, "\n") != strings.Join(without.room, "\n") {
				t.Errorf("main chat reads differently with a live record's uuid on its events")
			}
			if strings.Join(with.queued, ",") != strings.Join(without.queued, ",") {
				t.Errorf("the queue holds %v with the uuid and %v without", with.queued, without.queued)
			}
			if with.state != without.state {
				t.Errorf("the agent reads %q with the uuid and %q without", with.state, without.state)
			}
		})
	}
	if carried < 500 {
		t.Fatalf("only %d live events carried a uuid in the whole corpus: this holds nothing", carried)
	}
}

// The replay of Wake's own send comes back under the uuid Wake stamped, which is
// now on the live event: the pin it names stays pinned until claude's lifecycle
// says it was taken up, and the replay is no second copy of it in the pane.
func TestAReplayedSendUnderItsStampLeavesItPinned(t *testing.T) {
	a, f := sendTo(t, busyDM(t), "use the other fixture")

	for _, ev := range []core.Event{
		{Kind: core.KindUserText, SessionID: "s1", MessageID: f.MessageID, Text: "use the other fixture", Echoed: true},
		{Kind: core.KindAssistantText, SessionID: "s1", MessageID: f.MessageID, Text: "an unrelated reply"},
	} {
		kind := ev.Kind
		a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &ev})
		if q := a.queued["s1"]; len(q) != 1 || q[0].id != f.MessageID {
			t.Fatalf("after a live %s event under its stamp the queue holds %+v, want the message still pinned", kind, q)
		}
	}
	if echoedInDM(a, "s1", "use the other fixture") {
		t.Error("a replay of the send drew it as a turn before claude took it up")
	}

	a = a.applyFrame(lifecycleFrame("s1", f.MessageID, "started"))
	if len(a.queued["s1"]) != 0 {
		t.Errorf("queued = %v: the lifecycle that takes it up no longer does", a.queued["s1"])
	}
}

// The stamp a room send, a resume or a bang carries in its uuid is read only off
// a restored line (roomprovenance.go, the resume labels). A live record under the
// same kind of uuid - the replay of that very send - is drawn as it always was:
// no provenance, no resume label, no change to main chat.
func TestALiveRecordUnderAStampedUUIDIsNotReadAsProvenance(t *testing.T) {
	fresh(t)
	for name, stamp := range map[string]string{
		"a room send":  rpc.NewMessageSend(rpc.MessageDirect).ID(),
		"a team send":  rpc.NewMessageSend(rpc.MessageDirect).ForTeam().ID(),
		"a resume":     rpc.NewMessageSend(rpc.MessageResumed).ID(),
		"a bang's run": rpc.NewMessageSend(rpc.MessageShell).ID(),
	} {
		t.Run(name, func(t *testing.T) {
			conn, _ := pipeClient(t)
			a := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(140, 40)
			b := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(140, 40)
			for _, text := range []string{"continue", "please look at it", "an answer"} {
				kind := core.KindUserText
				if text == "an answer" {
					kind = core.KindAssistantText
				}
				with := core.Event{Kind: kind, SessionID: "s1", MessageID: stamp, Text: text, Echoed: kind == core.KindUserText}
				without := with
				without.MessageID = ""
				a = a.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &with})
				b = b.apply(rpc.Frame{Kind: rpc.FrameEvent, SessionID: "s1", Event: &without})
			}
			if got, want := strings.Join(dmLines(t, a, "s1"), "\n"), strings.Join(dmLines(t, b, "s1"), "\n"); got != want {
				t.Errorf("the conversation reads differently under %s's uuid:\n%s\n---\n%s", name, got, want)
			}
			var roomA, roomB []string
			for i := a.room.tr.lines.first(); i < a.room.tr.lines.len(); i++ {
				roomA = append(roomA, ansi.Strip(a.room.tr.lines.at(i)))
			}
			for i := b.room.tr.lines.first(); i < b.room.tr.lines.len(); i++ {
				roomB = append(roomB, ansi.Strip(b.room.tr.lines.at(i)))
			}
			if strings.Join(roomA, "\n") != strings.Join(roomB, "\n") {
				t.Errorf("main chat reads differently under %s's uuid:\n%q\n---\n%q", name, roomA, roomB)
			}
		})
	}
}
