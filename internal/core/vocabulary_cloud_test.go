package core

import "testing"

func TestADeliveredCloudMessageIsStartedThenCompleted(t *testing.T) {
	got := DeliveredMessageStates("m1")
	if len(got) != 2 || !got[0].MessageStarted() || !got[1].MessageEnded() || got[1].MessageCancelled() {
		t.Fatalf("DeliveredMessageStates = %+v, want started then completed", got)
	}
	if got[0].MessageID != "m1" || got[1].MessageID != "m1" {
		t.Fatalf("the states name %q and %q, want the message", got[0].MessageID, got[1].MessageID)
	}
}

func TestARefusedCloudMessageIsCancelled(t *testing.T) {
	if ev := RefusedMessageState("m1"); !ev.MessageCancelled() || !ev.MessageEnded() || ev.MessageID != "m1" {
		t.Fatalf("RefusedMessageState = %+v", ev)
	}
}
