package ui

// What the manager sent, and a turn nothing vouches for.
//
// A turn on disk is the same bytes whoever wrote it, so main chat knows whose it was
// only by the uuid Wake stamps (rpc/messageid.go). The operator's room sends carry
// one; so do the manager's, with a mark of its own. Before this file a
// manager's message to several agents read as a broadcast found in several
// transcripts, which is drawn as the operator's own line and shown in every thread
// (BUG-91).

import (
	"fmt"
	"strings"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// senderUnknown heads a line whose sender nothing proves.
const senderUnknown = "sender unknown"

// roomSendsMarkedFrom is when the operator's room sends began carrying Wake's uuid:
// commit e4a0a6bb, first released as v0.1.8, tagged 2026-09-30 21:33 PDT. From then
// an unmarked turn found in two transcripts is no room send of theirs (bar a Wake
// older than that release, which never marked); before it, the same words in several
// transcripts were the only evidence a broadcast left, and still read as one.
var roomSendsMarkedFrom = time.Date(2026, time.October, 1, 4, 33, 17, 0, time.UTC)

// managerSent is whether a uuid is one the manager's send tools stamped.
func managerSent(id string) bool {
	_, flags, ok := rpc.MessageOf(id)
	return ok && flags&rpc.MessageManager != 0
}

// isManagerSend is a user turn the manager wrote to an agent: a message, as a peer's
// is, from the manager to the session whose transcript or stream carried it.
func isManagerSend(ev core.Event) bool {
	return ev.Kind == core.KindUserText && ev.Subagent == nil && !blank(ev.Text) && managerSent(ev.MessageID)
}

// isManagerLine is that turn as the room holds it, a peer line from the manager.
func isManagerLine(l roomLine) bool {
	return l.ev.Kind == core.KindCrossSession && managerSent(l.ev.MessageID)
}

// asPeer is the line main chat draws for such a turn: the same event, headed
// `↪ sender → recipient` like any message one session sent another.
func asPeer(ev core.Event) core.Event {
	ev.Kind = core.KindCrossSession
	return ev
}

// managerSender is the manager as the line's sender: its row, running or parked, or
// its name where the fleet has none.
func (f Fleet) managerSender() Agent {
	if a, ok := f.manager(); ok {
		return a
	}
	return Agent{Name: f.shown(core.ManagerName)}
}

// withManagerSender puts the manager's row on the restored lines it sent, which
// roomHistoryLines cannot name: it holds sessions' ids and no fleet.
func (a App) withManagerSender(lines []roomLine) []roomLine {
	manager := a.fleet.managerSender()
	for i := range lines {
		if isManagerLine(lines[i]) {
			lines[i].by = manager
		}
	}
	return lines
}

// unsigned reads a proved broadcast no mark vouches for. Found in two or more
// transcripts, after the operator's own sends were marked, it is nothing the
// operator is known to have typed - the manager's before it was marked, a script's,
// the same words pasted into two conversations - so it is drawn as a message from an
// unknown sender to the agents that held it, never as theirs. A marked send, and one
// from before marks existed, are returned as they came.
func unsigned(l roomLine, lines []roomLine, members []int) roomLine {
	if _, _, room := roomSendOf(l.ev.MessageID); room || l.ev.At.Before(roomSendsMarkedFrom) {
		return l
	}
	names := make([]string, 0, len(members)+1)
	unnamed := 0
	for _, k := range members {
		if name := lines[k].by.Name; name != "" {
			names = append(names, name)
		} else {
			unnamed++ // a session the fleet no longer names
		}
	}
	if unnamed > 0 {
		names = append(names, fmt.Sprintf("+%d more", unnamed))
	}
	l.ev = asPeer(l.ev)
	l.by = Agent{Name: senderUnknown}
	l.recipient = Agent{Name: strings.Join(names, ", ")}
	return l
}
