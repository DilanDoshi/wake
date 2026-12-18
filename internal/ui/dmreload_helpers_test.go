package ui

// Helpers for the tests of a conversation that is let go on close and read back
// off disk on reopen.

import (
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// heldEvents is the events a conversation holds, as a disk read of it would
// return them: each with its record's uuid, as live and restored events carry.
func heldEvents(a App, id string) []core.Event {
	d := a.dms[id]
	return d.events.slice(d.events.first(), d.events.len())
}

// historyReply is the daemon's answer to a conversation's first read.
func historyReply(id string, more bool, events ...core.Event) rpc.Frame {
	return rpc.Frame{Kind: rpc.FrameHistoryReply, SessionID: id, Events: events, More: more}
}

// olderReply is the answer to the older page asked for before a record.
func olderReply(id, before string, more bool, events ...core.Event) rpc.Frame {
	f := historyReply(id, more, events...)
	f.RequestID = before
	return f
}

// reopenedWith opens a conversation and answers its first read with events.
func reopenedWith(t *testing.T, a App, id, name string, more bool, events ...core.Event) App {
	t.Helper()
	a = a.openDMWith(id, name)
	if _, asked := a.askedHistory[id]; !asked {
		t.Fatalf("opening %s asked nothing, so there is nothing to answer", id)
	}
	return a.apply(historyReply(id, more, events...))
}

// identified stamps a live event frame with the uuid its record carries.
func identified(f rpc.Frame, id string) rpc.Frame {
	f.Event.MessageID = id
	return f
}

// diskRecord is an assistant event as the disk holds it: a record uuid and its words.
func diskRecord(id, text string) core.Event {
	return core.Event{Kind: core.KindAssistantText, SessionID: "s1", MessageID: id, Text: text}
}
