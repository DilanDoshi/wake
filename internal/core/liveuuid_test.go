package core

// A live assistant or user frame carries its record's uuid onto the events it
// decodes to, as the transcript's own line does, so a window holding a
// conversation can name a place in it (the cursor a history page is asked
// before). The tests hold three things: the uuid is on every message event, it
// is on nothing else, and it is the uuid the transcript holds the record under.

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

type uuidLine struct {
	Type        string `json:"type"`
	UUID        string `json:"uuid"`
	CommandUUID string `json:"command_uuid"`
}

func readUUIDLine(t *testing.T, line string) uuidLine {
	t.Helper()
	var l uuidLine
	if err := json.Unmarshal([]byte(line), &l); err != nil {
		t.Fatalf("a fixture line is not JSON: %v", err)
	}
	return l
}

func isMessageFrame(l uuidLine) bool { return l.Type == "assistant" || l.Type == "user" }

func TestEveryEventOfALiveMessageFrameCarriesTheFramesUUID(t *testing.T) {
	checked := 0
	for _, path := range fixtureFiles(t) {
		for n, line := range fixtureLines(t, path) {
			l := readUUIDLine(t, line)
			if !isMessageFrame(l) || l.UUID == "" {
				continue
			}
			events, err := DecodeLine([]byte(line))
			if err != nil {
				t.Fatalf("%s:%d: %v", path, n+1, err)
			}
			for _, ev := range events {
				checked++
				if ev.MessageID != l.UUID {
					t.Errorf("%s:%d: a %s event carries MessageID %q, want the frame's uuid %q", filepath.Base(path), n+1, ev.Kind, ev.MessageID, l.UUID)
				}
			}
		}
	}
	if checked < 100 {
		t.Fatalf("only %d message events checked: the corpus no longer holds what this pins", checked)
	}
}

// Every consumer of MessageID reads it as a send's stamp somewhere: a lifecycle
// frame's is its command_uuid, and nothing else a stream carries has one. A
// system frame with a uuid of its own, a result, a control frame must not gain it.
func TestNoFrameButAMessageCarriesAUUIDAsItsMessageID(t *testing.T) {
	checked := 0
	for _, path := range fixtureFiles(t) {
		for n, line := range fixtureLines(t, path) {
			l := readUUIDLine(t, line)
			if isMessageFrame(l) {
				continue
			}
			events, err := DecodeLine([]byte(line))
			if err != nil {
				t.Fatalf("%s:%d: %v", path, n+1, err)
			}
			want := ""
			if l.Type == "command_lifecycle" {
				want = l.CommandUUID
			}
			for _, ev := range events {
				checked++
				if ev.MessageID != want {
					t.Errorf("%s:%d: a %q frame's %s event carries MessageID %q, want %q", filepath.Base(path), n+1, l.Type, ev.Kind, ev.MessageID, want)
				}
			}
		}
	}
	if checked < 100 {
		t.Fatalf("only %d other events checked", checked)
	}
}

// The reason it is the frame's uuid: a recorded stream and the transcript of the
// same conversation name each record alike, so a reader that held a live event
// can ask the disk for what came before it. Held over every recorded pair whose
// uuids overlap - a rewind, a file checkpoint and its resume.
func TestALiveEventAndItsRestoredTwinShareAMessageID(t *testing.T) {
	for _, pair := range []struct {
		stream, transcript string
		least              int
	}{
		{"rewind-conversation.jsonl", "rewind-tree.jsonl", 4},
		{"rewind-files.jsonl", "file-history.jsonl", 10},
		{"rewind-files-resume.jsonl", "file-history.jsonl", 4},
	} {
		t.Run(pair.stream, func(t *testing.T) {
			restored := map[string][]Event{}
			for _, line := range fixtureLines(t, filepath.Join("..", "..", "testdata", "transcript", pair.transcript)) {
				events, err := DecodeTranscriptLine([]byte(line))
				if err != nil {
					t.Fatalf("transcript line: %v", err)
				}
				for _, ev := range events {
					restored[ev.MessageID] = append(restored[ev.MessageID], ev)
				}
			}
			shared := 0
			for _, line := range fixtureLines(t, filepath.Join("..", "..", "testdata", "stream", pair.stream)) {
				l := readUUIDLine(t, line)
				twins, ok := restored[l.UUID]
				if !isMessageFrame(l) || !ok {
					continue
				}
				live, err := DecodeLine([]byte(line))
				if err != nil {
					t.Fatalf("stream line: %v", err)
				}
				for _, ev := range live {
					shared++
					if ev.MessageID != twins[0].MessageID || !strings.EqualFold(string(ev.Kind), string(twins[0].Kind)) {
						t.Errorf("live %s event %q and its restored twin %s %q do not match", ev.Kind, ev.MessageID, twins[0].Kind, twins[0].MessageID)
					}
				}
			}
			if shared < pair.least {
				t.Fatalf("only %d live events found their restored twin: the recorded pair no longer overlaps", shared)
			}
		})
	}
}
