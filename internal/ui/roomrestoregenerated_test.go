package ui

// A turn the room restored as public stays open across a record claude wrote
// itself (BUG-103): a compaction's summary and a local command's output are user
// records no one typed, so they neither close a turn nor open one.

import (
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// transcriptEvents is a recorded transcript read the way the daemon reads one
// for the room: line by line through the airlock, stamped with the session it came off.
func transcriptEvents(t *testing.T, path, session string) []core.Event {
	t.Helper()
	var out []core.Event
	for _, line := range fixtureLinesAt(t, path) {
		evs, err := core.DecodeTranscriptLine([]byte(line))
		if err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		for _, ev := range evs {
			ev.SessionID = session
			out = append(out, ev)
		}
	}
	return out
}

// restoredFromTranscript is the main chat after two agents' transcripts came back:
// the recorded one, and a second that holds the same first turn within the
// broadcast window, which is what proves the turn was public.
func restoredFromTranscript(t *testing.T, path string) []string {
	t.Helper()
	first := transcriptEvents(t, path, "s1")
	if len(first) == 0 || first[0].Kind != core.KindUserText {
		t.Fatalf("%s: the transcript does not open on a turn the operator sent: %+v", path, first)
	}
	copied := first[0]
	copied.SessionID, copied.At, copied.MessageID = "s2", copied.At.Add(40*time.Millisecond), ""
	cutoff := first[0].At.Add(time.Hour)

	r := NewRoom().SetSize(80, 24)
	r = r.Before(roomHistoryLines(first, cutoff, named))
	r = r.Before(roomHistoryLines([]core.Event{copied}, cutoff, named))
	return texts(r)
}

func TestACompactionSummaryDoesNotCloseTheBroadcastTurnItInterrupts(t *testing.T) {
	got := restoredFromTranscript(t, "../../testdata/transcript/compaction-summary.jsonl")
	want := []string{"carry on", "working on it before the compaction", "still working on it after the compaction"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("the restored main chat holds %q, want %q: the summary closed the public turn and took the agent's later answer with it", got, want)
	}
}

func TestALocalCommandsOutputDoesNotCloseTheBroadcastTurnItInterrupts(t *testing.T) {
	got := restoredFromTranscript(t, "../../testdata/transcript/local-command-stdout.jsonl")
	want := []string{"carry on", "working on it before the command", "still working on it after the command"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("the restored main chat holds %q, want %q: the command's output closed the public turn and took the agent's later answer with it", got, want)
	}
}

// The same words in two transcripts inside the window are a broadcast, unless a
// record claude wrote is what holds them: two agents that each compacted, or each
// ran a local command, would otherwise come back as one thing the operator said.
func TestTheSameGeneratedRecordInTwoTranscriptsIsNotABroadcast(t *testing.T) {
	record := func(generated bool) []string {
		mk := func(id string, at time.Time) core.Event {
			ev := typed(id, "Compacted", at)
			ev.Generated = generated
			return ev
		}
		return texts(restored(
			[]core.Event{mk("s1", base)},
			[]core.Event{mk("s2", base.Add(40*time.Millisecond))},
		))
	}
	if got := record(false); len(got) != 1 {
		t.Fatalf("control: the same typed words in two transcripts came back as %q, want one broadcast line", got)
	}
	if got := record(true); len(got) != 0 {
		t.Errorf("a generated record found in two transcripts came back as %q, want nothing", got)
	}
}

// A summary inside a turn claude started itself is that turn's start, not a record to leave
// out: the broadcast's turn ends there as it did before BUG-103, so what the scheduled turn
// says afterwards is not restored as the broadcast's.
func TestASummaryInAScheduledTurnStillEndsTheBroadcastTurn(t *testing.T) {
	got := restoredFromTranscript(t, "../../testdata/transcript/compaction-summary-scheduled.jsonl")
	if len(got) == 0 || got[0] != "carry on" {
		t.Fatalf("the restored main chat holds %q: the broadcast itself did not come back, so this asserts nothing", got)
	}
	for _, text := range got {
		if text == "scheduled turn, after the compaction" {
			t.Errorf("the restored main chat holds %q: a scheduled turn's prose came back as the broadcast's", got)
		}
	}
}
