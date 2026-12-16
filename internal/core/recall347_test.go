package core

// A take-back on claude 2.1.347, recorded through Wake itself
// (testdata/stream/midturn-recall-now-2-1-347.jsonl): a line queued behind a
// running Bash is cancelled, then written again as one send-now. What 2.1.288
// recorded still holds - the lifecycle says cancelled before the receipt, and the
// cancelled line never runs - and the receipt now also names the message.

import (
	"slices"
	"testing"
)

const (
	recall347Stream = "../../testdata/stream/midturn-recall-now-2-1-347.jsonl"
	recall347Cancel = "49684295-cadc-4b4c-b9a8-ae8bb7749ad3"
	recall347Now    = "6d8cb41f-9efe-4642-84d9-6067dd4a8708"
	recall347First  = "08f7704a-f359-4842-987f-c753f8076e0b"
	recall347Req    = "f8a07ed2-125c-44b2-b9d2-d93c607d4d2b"
)

// The lines Wake writes for a take-back and a send-now are the recorded ones,
// byte for byte.
func TestTheRecallAndSendNowLinesAreTheRecorded2_1_347Ones(t *testing.T) {
	cancel, err := EncodeCancelAsyncMessage(recall347Req, recall347Cancel)
	if err != nil {
		t.Fatal(err)
	}
	if want := recordedInput(t, "midturn-recall-now-2-1-347.stdin.jsonl", 3); string(cancel) != want {
		t.Errorf("recall: got  %s want %s", cancel, want)
	}
	now, err := EncodeUserMessage("after that, also say world", nil, recall347Now, true)
	if err != nil {
		t.Fatal(err)
	}
	if want := recordedInput(t, "midturn-recall-now-2-1-347.stdin.jsonl", 4); string(now) != want {
		t.Errorf("send-now: got  %s want %s", now, want)
	}
}

// claude says the line was cancelled before it says the receipt, the receipt is
// the cancel's own and carries the bool the extra message_uuid does not disturb,
// and the line never starts; the send-now that replaces it does, and the turn
// ends answering it and the first message but not the cancelled one.
func TestATakeBackOnClaude2_1_347CancelsBeforeItsReceiptAndTheLineNeverRuns(t *testing.T) {
	var order []string
	started := map[string]bool{}
	var answered []string
	for _, line := range fixtureLines(t, recall347Stream) {
		events, err := DecodeLine([]byte(line))
		if err != nil {
			t.Fatalf("%s: %v", line, err)
		}
		for _, ev := range events {
			switch {
			case ev.MessageCancelled() && ev.MessageID == recall347Cancel:
				order = append(order, "cancelled")
			case ev.Kind == KindControlReceipt && ev.RequestID == recall347Req:
				if ev.Control == nil || ev.Control.Recalled == nil || !*ev.Control.Recalled {
					t.Fatalf("the receipt decoded to %+v, want Recalled true", ev.Control)
				}
				order = append(order, "receipt")
			case ev.MessageStarted():
				started[ev.MessageID] = true
			case ev.Kind == KindTurnEnd:
				answered = append(answered, ev.Answered...)
			}
		}
	}
	if !slices.Equal(order, []string{"cancelled", "receipt"}) {
		t.Errorf("claude said %v, want the lifecycle before the receipt", order)
	}
	if started[recall347Cancel] {
		t.Error("the cancelled line started")
	}
	if !started[recall347Now] {
		t.Error("the send-now that replaced it never started")
	}
	if want := []string{recall347First, recall347Now}; !slices.Equal(answered, want) {
		t.Errorf("the turn answered %v, want %v and not the cancelled line", answered, want)
	}
}
