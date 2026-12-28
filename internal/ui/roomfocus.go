package ui

import (
	"iter"
	"slices"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
)

// focusSep joins the ids of a team into one key. A session id never holds it.
const focusSep = ","

// joinIDs is the key the room keeps for a thread: an agent's own id when the
// thread is one agent's, so a lone @name compares and filters as it always did,
// and a team's ids sorted, so the key follows who is on the team and not the
// order a report lists them in. A roomLine's `to` is the same key.
func joinIDs(ids []string) string {
	return strings.Join(slices.Sorted(slices.Values(ids)), focusSep)
}

func splitIDs(key string) iter.Seq[string] { return strings.SplitSeq(key, focusSep) }

// focusAdmits reports whether a room line is drawn while the room is focused on
// one thread: an agent's, or a team's, which is the union of its members'. It is
// a pure id comparison - the room holds focus and the line's own ids, and never
// resolves a name - so it stays testable without a fleet, the way attention.go
// does.
//
// focus == "" is the unfocused room and admits everything, so the filter is the
// identity until a target resolves. A user line (the operator's own turn) is
// admitted when it is a broadcast no one's reach is known of (to == "") or
// addressed to a member - a broadcast is addressed to the sessions that got it,
// so an agent spawned later does not show one it never read; the
// daemon's resume of an agent (core.NoticeAutoResumed), which has no addressee
// and is Wake's, when it is a member's; an agent-produced line (prose, turn-end,
// permission ask) when it is a member's.
// The manager's own lines are hidden like any other agent's; a message it sends
// a member is a peer message, which belongs to the member's thread. Everything
// else is hidden.
func focusAdmits(l roomLine, focus string) bool {
	if focus == "" {
		return true
	}
	for id := range splitIDs(focus) {
		var admit bool
		switch l.ev.Kind {
		case core.KindUserText:
			if l.ev.Notice == core.NoticeAutoResumed {
				// The daemon's resume has no addressee but is no broadcast: it
				// is its own agent's line, which the stamped session id names.
				admit = l.ev.SessionID == id
			} else {
				admit = l.to == "" || addressedTo(l.to, id)
			}
		case core.KindCrossSession:
			// A peer message belongs to both threads: the sender's (l.by,
			// resolved at Append) and the receiver's (l.ev.SessionID). Either
			// narrowing shows it. l.by.ID is empty for an outside sender or a
			// restore, which leaves it in the receiver's thread only - still an
			// id comparison. One several sessions read (a proved broadcast no
			// mark vouches for) is addressed to each of them.
			admit = l.by.ID == id || l.ev.SessionID == id || addressedTo(l.to, id)
		default:
			// `to` is set for an operator-made record that names several threads (/pause).
			admit = l.ev.SessionID == id || addressedTo(l.to, id)
		}
		if admit {
			return true
		}
	}
	return false
}

// sharesAgent is whether two thread keys name a common agent.
func sharesAgent(a, b string) bool {
	for id := range splitIDs(a) {
		if addressedTo(b, id) {
			return true
		}
	}
	return false
}

// addressedTo is whether the thread key a user line was addressed to holds id.
func addressedTo(to, id string) bool {
	for t := range splitIDs(to) {
		if t == id {
			return true
		}
	}
	return false
}
