package ui

// The conversation's half of stamps.go: the head of your own turn wears the time.
// An agent's reply has no head to put it on (the turn's done line already says
// when it ended), and a subagent's prompt or a replayed record was not typed now.

import "github.com/DilanDoshi/wake/internal/core"

// stampedTurn is a user block with the time on its head, when it is a human's turn.
func (d DM) stampedTurn(block string, ev core.Event, width int) string {
	if ev.Subagent != nil || ev.Echoed {
		return block
	}
	return withStamp(block, d.stamps.text(ev.At), width)
}

// withStamps is the conversation drawn again under a new setting. A head is one
// clipped row either way, so no row moves and the reader keeps their place.
func (d DM) withStamps(s stampStyle) DM {
	if d.stamps.same(s) {
		return d
	}
	d.stamps = s
	d.tr = d.rewrapped()
	return d
}
