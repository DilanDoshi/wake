package core

import (
	"encoding/json"
	"strings"
	"testing"
	"unsafe"
)

// A record claude wrote to start a turn itself (BUG-118): a task notification, a scheduled
// wakeup, a peer's message. The transcript decoder gives the first two the started marker a
// loop's wakeup already had, so a room restore can end the broadcast's turn there. The fixtures
// are hand-built from the shape of recorded records, with made-up content.

const (
	notificationFixture = "../../testdata/transcript/broadcast-then-task-notification.jsonl"
	wakeupFixture       = "../../testdata/transcript/broadcast-then-scheduled-wakeup.jsonl"
	peerFixture         = "../../testdata/transcript/broadcast-then-peer-message.jsonl"
	handBackFixture     = "../../testdata/transcript/broadcast-then-subagent-handback.jsonl"
)

// startOf is the self-started record's line in a broadcast-then-… fixture (the third).
func startOf(t *testing.T, path string) string {
	t.Helper()
	lines := fixtureLines(t, path)
	if len(lines) != 4 {
		t.Fatalf("%s has %d lines, want the 4 of a broadcast, its answer, a self-started record and its answer", path, len(lines))
	}
	return lines[2]
}

func transcriptEvents(t *testing.T, line string) []Event {
	t.Helper()
	evs, err := DecodeTranscriptLine([]byte(line))
	if err != nil {
		t.Fatal(err)
	}
	return evs
}

func TestATaskNotificationRecordIsAStartedTurnTheTipDoesNotCount(t *testing.T) {
	evs := transcriptEvents(t, startOf(t, notificationFixture))
	if len(evs) != 1 || !evs[0].MessageStarted() {
		t.Fatalf("a task notification decoded to %+v, want one started marker", evs)
	}
	if evs[0].MessageID != "d1000003-0000-4000-8000-000000000003" || evs[0].At.IsZero() {
		t.Errorf("the marker carries uuid %q and time %v, want the record's own", evs[0].MessageID, evs[0].At)
	}
	if !evs[0].Uncounted || evs[0].CountedStart() {
		t.Errorf("the marker is Uncounted=%v CountedStart=%v: nothing shows claude counts a notification as a turn for a rewind", evs[0].Uncounted, evs[0].CountedStart())
	}
	if evs[0].LoopWakeup || evs[0].Text != "started" {
		t.Errorf("the marker is %+v, want a plain started state", evs[0])
	}
}

func TestAScheduledWakeupThatIsMetaIsAStartedTurnTheTipDoesNotCount(t *testing.T) {
	evs := transcriptEvents(t, startOf(t, wakeupFixture))
	if len(evs) != 1 || !evs[0].MessageStarted() || !evs[0].Uncounted || evs[0].CountedStart() {
		t.Fatalf("an isMeta scheduled wakeup decoded to %+v, want one started marker the tip does not count", evs)
	}
	if evs[0].LoopWakeup {
		t.Errorf("a schedule_wakeup is no loop's: %+v", evs[0])
	}
	// A loop's own wakeup keeps its flag whether claude wrote the record isMeta (2.1.358) or not.
	loop := strings.Replace(startOf(t, wakeupFixture), `"wakeupSource":"schedule_wakeup"`, `"wakeupSource":"loop_wakeup"`, 1)
	if evs := transcriptEvents(t, loop); len(evs) != 1 || !evs[0].LoopWakeup || !evs[0].Uncounted {
		t.Errorf("an isMeta loop wakeup decoded to %+v, want a started marker for the loop", evs)
	}
}

// The non-meta wakeup is the one claude was seen to count for a rewind (2.1.329): it stays so.
func TestANonMetaLoopWakeupStaysAStartedTurnTheTipCounts(t *testing.T) {
	lines := fixtureLines(t, loopWakeupFixture)
	evs := transcriptEvents(t, lines[0])
	if len(evs) != 1 || !evs[0].MessageStarted() || !evs[0].LoopWakeup || evs[0].Uncounted || !evs[0].CountedStart() {
		t.Fatalf("the recorded loop wakeup decoded to %+v, want a counted started marker for the loop", evs)
	}
}

// A message claude started nothing for stays as it was: isMeta alone starts no turn
// (injected-meta.jsonl: skill text, an image note, an idle notice, a cut-off resume).
func TestAnIsMetaRecordThatIsNotScheduledStillStartsNoTurn(t *testing.T) {
	for i, line := range fixtureLines(t, "../../testdata/transcript/injected-meta.jsonl") {
		if evs := transcriptEvents(t, line); len(evs) != 0 {
			t.Errorf("injected-meta.jsonl:%d decoded to %+v, want nothing", i+1, evs)
		}
	}
}

// The tags a notification wears, typed by the operator, are the operator's turn.
func TestATypedTurnQuotingATaskNotificationIsNotAStartedTurn(t *testing.T) {
	quoted := strings.Replace(startOf(t, notificationFixture), `"origin":{"kind":"task-notification","producer":"session-task"},`, ``, 1)
	evs := transcriptEvents(t, quoted)
	if len(evs) != 1 || evs[0].Kind != KindUserText || evs[0].MessageStarted() {
		t.Errorf("a record with the tags and no origin decoded to %+v, want the typed turn", evs)
	}
}

// Only a user record is a turn's start: one of another type carrying the origin decodes to nothing, as it did.
func TestARecordThatIsNotAUserTurnCarryingTheNotificationOriginStartsNoTurn(t *testing.T) {
	line := strings.Replace(startOf(t, notificationFixture), `"type":"user"`, `"type":"assistant"`, 1)
	if evs, err := DecodeTranscriptLine([]byte(line)); err != nil || len(evs) != 0 {
		t.Errorf("an assistant record with the origin decoded to %d events (%v), want none", len(evs), err)
	}
}

// A hand-back a subagent got from a subagent of its own is no turn of the session's either.
func TestASidechainHandBackIsNoStartedTurn(t *testing.T) {
	line := strings.Replace(startOf(t, handBackFixture), `"isSidechain":false`, `"isSidechain":true`, 1)
	for name, decode := range map[string]func([]byte) ([]Event, error){"transcript": DecodeTranscriptLine, "sidechain": DecodeSidechainLine} {
		if evs, err := decode([]byte(line)); err != nil || len(evs) != 0 {
			t.Errorf("%s decode of a sidechain hand-back = %d events (%v), want none", name, len(evs), err)
		}
	}
}

// A workflow agent's own transcript is read whole through DecodeSidechainLine and a subagent's
// records are no turn of the session's.
func TestASidechainTaskNotificationIsNoStartedTurn(t *testing.T) {
	line := strings.Replace(startOf(t, notificationFixture), `"isSidechain":false`, `"isSidechain":true`, 1)
	for name, decode := range map[string]func([]byte) ([]Event, error){"transcript": DecodeTranscriptLine, "sidechain": DecodeSidechainLine} {
		evs, err := decode([]byte(line))
		if err != nil || len(evs) != 0 {
			t.Errorf("%s decode of a sidechain notification = %+v, %v, want nothing", name, evs, err)
		}
	}
}

// Only the on-disk decoder reads these marks: the same records on the live stream decode as they did.
func TestTheLiveDecodeOfAStartingRecordCarriesNoMarker(t *testing.T) {
	for _, path := range []string{notificationFixture, wakeupFixture, peerFixture, handBackFixture} {
		evs, err := DecodeLine([]byte(startOf(t, path)))
		if err != nil {
			t.Fatal(err)
		}
		for _, ev := range evs {
			if ev.MessageStarted() || ev.Uncounted {
				t.Errorf("%s: the live decode produced %+v: a started marker is the transcript's alone", path, ev)
			}
		}
	}
}

// A peer's message is already a decoded event, so it needs no marker of its own.
func TestAPeersMessageRecordIsACrossSessionEventNotAStartedMarker(t *testing.T) {
	evs := transcriptEvents(t, startOf(t, peerFixture))
	if len(evs) != 1 || evs[0].Kind != KindCrossSession || evs[0].Absorbed {
		t.Fatalf("a peer's message decoded to %+v, want one cross-session event that was not taken up mid-turn", evs)
	}
}

// An Event is copied by value everywhere and a room retains thousands: the flag sits in the padding after
// LocalCommand, and is the daemon's alone, so a frame never carries it.
func TestUncountedCostsAnEventNoMemoryAndIsNotOnTheWire(t *testing.T) {
	var e Event
	if gap := int(unsafe.Offsetof(e.Uncounted)) - int(unsafe.Offsetof(e.LocalCommand)); gap != 1 {
		t.Errorf("Uncounted is %d bytes after LocalCommand, want 1: it grew the Event, which a room retains thousands of", gap)
	}
	if next := int(unsafe.Offsetof(e.Subagent)) - int(unsafe.Offsetof(e.LocalCommand)); next != 8 {
		t.Errorf("the next field is %d bytes after LocalCommand, want 8: LocalCommand and Uncounted share the one word they always took", next)
	}
	raw, err := json.Marshal(Event{Kind: KindMessageState, Text: "started", Uncounted: true})
	if err != nil || strings.Contains(string(raw), "ncounted") {
		t.Errorf("an Uncounted event marshals as %s (%v): the flag is the daemon's, never on a frame", raw, err)
	}
}

// A subagent's hand-back is an isMeta record from a peer whose text is no cross-session message: it
// starts a turn claude answers, and decoded to nothing. A peer's own message (above) is left alone.
func TestASubagentsHandBackRecordIsAStartedTurnTheTipDoesNotCount(t *testing.T) {
	evs := transcriptEvents(t, startOf(t, handBackFixture))
	if len(evs) != 1 || !evs[0].MessageStarted() || !evs[0].Uncounted || evs[0].CountedStart() || evs[0].LoopWakeup {
		t.Fatalf("a hand-back decoded to %+v, want one started marker the tip does not count", evs)
	}
	if evs[0].MessageID != "d4000003-0000-4000-8000-000000000003" || evs[0].At.IsZero() {
		t.Errorf("the marker carries uuid %q and time %v, want the record's own", evs[0].MessageID, evs[0].At)
	}
	// The recorded hand-back (subagent-handback.jsonl) reads the same.
	if evs := transcriptEvents(t, fixtureLines(t, "../../testdata/transcript/subagent-handback.jsonl")[0]); len(evs) != 1 || !evs[0].MessageStarted() || !evs[0].Uncounted {
		t.Errorf("the recorded hand-back decoded to %+v, want one started marker the tip does not count", evs)
	}
}
