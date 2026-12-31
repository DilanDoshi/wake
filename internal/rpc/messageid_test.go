package rpc

import (
	"testing"

	"github.com/google/uuid"
)

// A Wake-minted uuid carries its send and its flags, and a random one carries
// neither: what lets a restore tell a room send or a resume from anything else.
func TestAMessageIDCarriesItsSendAndFlags(t *testing.T) {
	send := NewMessageSend(MessageResumed)
	a, b := send.ID(), send.ID()
	if a == b {
		t.Fatal("two targets of one send got the same uuid")
	}
	for _, id := range []string{a, b} {
		u, err := uuid.Parse(id)
		if err != nil || u.Variant() != uuid.RFC4122 {
			t.Fatalf("%q is not a uuid claude takes: %v", id, err)
		}
		if _, flags, ok := MessageOf(id); !ok || flags != MessageResumed {
			t.Errorf("%q reads as flags %b, ok %v; want the resume flag", id, flags, ok)
		}
	}
	sa, _, _ := MessageOf(a)
	sb, _, _ := MessageOf(b)
	other, _, _ := MessageOf(NewMessageSend(MessageResumed).ID())
	if sa != sb || sa == other {
		t.Error("the send a uuid carries does not group one send's targets")
	}
	if _, flags, _ := MessageOf(NewMessageSend(MessageDirect).ID()); flags != MessageDirect {
		t.Errorf("a direct send reads as flags %b", flags)
	}
	if _, _, ok := MessageOf(uuid.NewString()); ok {
		t.Error("a random uuid reads as Wake's")
	}
	if MessageDirect&MessageResumed|MessageDirect&MessageTeam|MessageResumed&MessageTeam|MessageSolo&(MessageDirect|MessageResumed|MessageTeam) != 0 {
		t.Error("the flags share a bit")
	}
}

// A team mark rides beside the other flags and survives the uuid.
func TestATeamSendKeepsItsOtherFlags(t *testing.T) {
	_, flags, ok := MessageOf(NewMessageSend(MessageDirect).ForTeam().ID())
	if !ok || flags != MessageDirect|MessageTeam {
		t.Errorf("a direct team send reads as flags %b, ok %v; want direct and team", flags, ok)
	}
	if _, flags, _ := MessageOf(NewMessageSend(0).ID()); flags&MessageTeam != 0 {
		t.Error("a send that was not marked reads as a team's")
	}
}

// A solo mark - the send reached one session - rides beside the other flags and
// survives the uuid.
func TestASoloSendKeepsItsOtherFlags(t *testing.T) {
	_, flags, ok := MessageOf(NewMessageSend(MessageDirect).ForSolo().ID())
	if !ok || flags != MessageDirect|MessageSolo {
		t.Errorf("a direct solo send reads as flags %b, ok %v; want direct and solo", flags, ok)
	}
	if _, flags, _ := MessageOf(NewMessageSend(0).ID()); flags&MessageSolo != 0 {
		t.Error("a send that was not marked reads as solo")
	}
}

// A resume the daemon sent because it reopened the fleet rides the resume mark
// with a mark of its own, which survives the uuid and shares no bit.
func TestAReopenedResumeKeepsItsOtherFlags(t *testing.T) {
	_, flags, ok := MessageOf(NewMessageSend(MessageResumed | MessageReopened).ID())
	if !ok || flags != MessageResumed|MessageReopened {
		t.Errorf("a reopen's resume reads as flags %b, ok %v; want the resume and reopen flags", flags, ok)
	}
	if _, flags, _ := MessageOf(NewMessageSend(MessageResumed).ID()); flags&MessageReopened != 0 {
		t.Error("a usage limit's resume reads as a reopen's")
	}
	others := MessageDirect | MessageResumed | MessageTeam | MessageSolo | MessageReconnected | MessageShell
	if MessageReopened&others != 0 {
		t.Error("the reopen flag shares a bit with another flag")
	}
}

// A send the manager's tools wrote carries a mark of its own, which survives the
// uuid and shares no bit, so a restore can tell it from the operator's.
func TestAManagerSendKeepsItsMark(t *testing.T) {
	_, flags, ok := MessageOf(NewMessageSend(MessageManager).ID())
	if !ok || flags != MessageManager {
		t.Errorf("a manager's send reads as flags %b, ok %v; want the manager flag", flags, ok)
	}
	others := MessageDirect | MessageResumed | MessageTeam | MessageSolo | MessageReconnected | MessageShell | MessageReopened
	if MessageManager&others != 0 {
		t.Error("the manager flag shares a bit with another flag")
	}
	if _, flags, _ := MessageOf(NewMessageSend(MessageDirect).ID()); flags&MessageManager != 0 {
		t.Error("an operator's send reads as the manager's")
	}
}

// ManagerSent says yes to the manager's mark alone: not to an operator's send with
// every other flag, a resume, nor a uuid that is not Wake's.
func TestManagerSentIsTrueOnlyForTheManagersMark(t *testing.T) {
	if !ManagerSent(NewMessageSend(MessageManager).ID()) || !ManagerSent(NewMessageSend(MessageManager|MessageSolo).ID()) {
		t.Error("the manager's send does not read as the manager's")
	}
	every := MessageDirect | MessageResumed | MessageTeam | MessageSolo | MessageReconnected | MessageShell | MessageReopened
	for name, id := range map[string]string{
		"an operator's send with every other flag": NewMessageSend(every).ID(),
		"an operator's room send":                  NewMessageSend(MessageDirect).ID(),
		"a random uuid":                            uuid.NewString(),
		"nothing":                                  "",
	} {
		if ManagerSent(id) {
			t.Errorf("%s reads as the manager's", name)
		}
	}
}

// A message written again is one more target of the send it was: the same send
// and flags, a uuid of its own.
func TestSendOfMintsAnotherTargetOfTheSameSend(t *testing.T) {
	first := NewMessageSend(MessageDirect).ForTeam().ID()
	send, ok := SendOf(first)
	if !ok {
		t.Fatal("a Wake uuid has no send")
	}
	again := send.ID()
	if again == first {
		t.Error("the new target has the old uuid")
	}
	was, wasFlags, _ := MessageOf(first)
	now, nowFlags, ok := MessageOf(again)
	if !ok || was != now || wasFlags != nowFlags {
		t.Errorf("the new target reads as send %x flags %b, want %x flags %b", now, nowFlags, was, wasFlags)
	}
	if _, ok := SendOf(uuid.NewString()); ok {
		t.Error("a random uuid has a send")
	}
}
