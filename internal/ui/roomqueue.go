package ui

// What main chat and a team's chat sent to a working agent, until claude reads it.
//
// A line typed in a chat to an agent that is busy is written at once and queued at
// claude (queue.go), as a conversation's is. It is not drawn in the chat yet: it
// waits in a pin above that chat's box, one row per send, naming the agents that
// hold it when it reached several, and enters the chat - everywhere that chat's
// lines go - when the first of them takes it up, where the model read it, as Claude
// Code moves a queued message into its conversation (owner's 2026-12-27 pick, option
// A of the mockups). Before, the line was drawn at send, looked the same after the
// agent read it, and was seeded into a conversation opened later beside its own pin
// row (BUG-90).
//
// A line is held only while every agent it reached has it queued: one that went to a
// free agent was read at once and is drawn now, once, with no pin row. And only
// while it is a message claude will read: a held /rename, and a line sent now, are
// drawn at once.
//
// What ends a hold: claude taking the message up (takenUp, with its lost-started
// backstops) draws the line; a take-back gives it back and frees the hold once no
// agent holds a copy, since it never entered the chat (recordTakenBack); and anything
// that makes claude's read unknowable - an agent that ended or parked, a reattach, a
// lost frame, a hurry that sends the words now, a team chat closing - draws it as
// sent, lines released together in the order sent. The hold lives in memory per
// window, like the queue. A chat's pin shows only the lines that chat would draw.

import (
	"cmp"
	"maps"
	"slices"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
)

// heldLine is a chat line waiting for claude: what to draw and where, and the pin
// row it stands as. key is the send's queuedMsg.sendKey, seq its place in the
// order sent, pane the chat it was typed in - the one whose pin shows it.
type heldLine struct {
	key, text, pane  string
	seq              uint64
	echo, told       core.Event
	to, sentIn, chat string
}

// sendLine puts a room send's line in the chat: now, or in the pin when each of
// its targets has it queued at claude. targets is how many agents it reached and
// since the queue's sequence before its copies were made, so its copies are told
// from older ones with the same words by number and not by guess.
func (a App) sendLine(h heldLine, targets int, since uint64, now bool) App {
	if !now {
		if key, seq, ok := a.waitingSend(h.pane, since, targets); ok {
			h.key, h.seq = key, seq
			return a.withHeldLine(h, true)
		}
	}
	return a.drawLine(h)
}

// waitingSend is the send whose copies were queued after since in pane, when each
// of its targets holds one claude will read as a message - none free (read at
// once, so no copy), none a held /rename (not written) - so there is a pin row to
// show it by.
func (a App) waitingSend(pane string, since uint64, targets int) (key string, seq uint64, ok bool) {
	copies := 0
	for _, q := range a.queued {
		for _, m := range q {
			if m.seq <= since || !m.fromRoom || m.pane != pane {
				continue
			}
			if m.held || m.rename != "" {
				return "", 0, false
			}
			if copies == 0 || m.seq < seq {
				key, seq = m.sendKey(), m.seq
			}
			copies++
		}
	}
	return key, seq, copies > 0 && copies == targets
}

// withHeldLine adds or removes one held line, copy-on-write like withQueue.
func (a App) withHeldLine(h heldLine, keep bool) App {
	next := make(map[string]heldLine, len(a.held)+1)
	maps.Copy(next, a.held)
	if keep {
		next[h.key] = h
	} else {
		delete(next, h.key)
	}
	a.held = next
	return a
}

// drawLine draws a line in every chat: as typed in the chat it was typed in, and
// headed with the team in every other (what each records of whose it was).
func (a App) drawLine(h heldLine) App {
	return a.eachRoom(func(r Room) Room {
		if r.chat != h.chat {
			return r.appendUser(h.told, h.to, h.sentIn)
		}
		return r.appendUser(h.echo, h.to, h.sentIn)
	})
}

// releaseLine draws a held line - claude read it, or can no longer be asked - and
// ends its hold. A send with no hold, or already released, is nothing.
func (a App) releaseLine(key string) App {
	h, ok := a.held[key]
	if !ok {
		return a
	}
	return a.withHeldLine(h, false).drawLine(h)
}

// freeLine ends a hold without drawing the line: claude gave every copy back, so it
// never entered the chat. While another agent still holds a copy - a conversation's
// ↑ gives back only its own agent's - the line stays held and enters the chat when
// that agent reads it.
func (a App) freeLine(key string) App {
	if h, ok := a.held[key]; ok && len(a.holders(key)) == 0 {
		return a.withHeldLine(h, false)
	}
	return a
}

// releaseWhere releases every held line pred picks, oldest first, so they enter the
// chat in the order they were sent.
func (a App) releaseWhere(pred func(heldLine) bool) App {
	var lines []heldLine
	for _, h := range a.held {
		if pred(h) {
			lines = append(lines, h)
		}
	}
	slices.SortFunc(lines, func(x, y heldLine) int { return cmp.Compare(x.seq, y.seq) })
	for _, h := range lines {
		a = a.releaseLine(h.key)
	}
	return a
}

// releaseHeldBy releases the lines any of ids holds that a send-now takes back: it
// asks for those agents' messages and writes them again with the draft, so they are
// sent now, ahead of it. A command stays where it is (recallable), and so does its line.
func (a App) releaseHeldBy(ids []string) App {
	return a.releaseWhere(func(h heldLine) bool {
		return slices.ContainsFunc(ids, func(id string) bool {
			return slices.ContainsFunc(a.queued[id], func(m queuedMsg) bool {
				return m.sendKey() == h.key && recallable(m, recall{now: true})
			})
		})
	})
}

// releaseAllLines releases every held line: frames were lost, perhaps the `started`
// that would have moved them, and nothing says which.
func (a App) releaseAllLines() App {
	return a.releaseWhere(func(heldLine) bool { return true })
}

// releaseLinesOf releases the line of each room send among msgs, oldest first.
func (a App) releaseLinesOf(msgs []queuedMsg) App {
	keys := map[string]bool{}
	for _, m := range msgs {
		if m.fromRoom {
			keys[m.sendKey()] = true
		}
	}
	if len(keys) == 0 {
		return a
	}
	return a.releaseWhere(func(h heldLine) bool { return keys[h.key] })
}

// roomQueuedTexts is the pin of the chat in pane: a row per line typed there that
// is held and that chat would draw - a chat narrowed to one agent or in a channel
// shows only its own thread's, as its transcript does - oldest first, the words as
// typed, then the agents that hold it when it reached several. nil when nothing
// is held, the ordinary case, at no cost.
func (a App) roomQueuedTexts(pane string) []string {
	if len(a.held) == 0 {
		return nil
	}
	var lines []heldLine
	room := a.roomAt(pane)
	for _, h := range a.held {
		if h.pane == pane && room.admitsHeld(h) {
			lines = append(lines, h)
		}
	}
	slices.SortFunc(lines, func(x, y heldLine) int { return cmp.Compare(x.seq, y.seq) })
	rows := make([]string, len(lines))
	for i, h := range lines {
		rows[i] = h.text
		if names := a.holders(h.key); len(names) > 1 {
			rows[i] += " · " + strings.Join(names, ", ")
		}
	}
	return rows
}

// holders is the agents that still hold a copy of the send, by name.
func (a App) holders(key string) []string {
	var names []string
	for id, q := range a.queued {
		if slices.ContainsFunc(q, func(m queuedMsg) bool { return m.sendKey() == key && !m.held }) {
			names = append(names, a.agentName(id))
		}
	}
	slices.Sort(names)
	return names
}

// admitsHeld is admits for a line still held: whether this chat, in its channel and
// narrowed as it is, would draw it once it entered.
func (r Room) admitsHeld(h heldLine) bool {
	l := roomLine{ev: h.echo, to: h.to}
	return (h.sentIn == r.channel || focusAdmits(l, r.channelKey)) && focusAdmits(l, r.effectiveFocus())
}

// WithQueued is the pin this chat draws, for the draw only.
func (r Room) WithQueued(rows []string) Room {
	r.queued = rows
	return r
}

// queuedRows is what the chat's chrome reserves for its pin.
func (r Room) queuedRows() int { return queuedPinRowCount(len(r.queued), r.height, true) }
