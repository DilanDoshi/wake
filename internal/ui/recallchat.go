package ui

// Taking back and hurrying what a group chat sent. Main chat holds the keys as
// "" and a team's chat as team:<name>, never as an agent's id, so ↑ and ⌃] there
// have no one conversation's queue to ask claude for. ↑ asks for every line typed
// in the chat pressed that its agent has not read - each agent through the one
// recall a conversation's ↑ writes - and the words return to that chat's box, once
// per send however many agents it reached, in the order sent: a plain line routes
// by the chat it is typed in, so it may not go to another's box. A line claude read
// first stays sent, and a notice names who read it. ⌃] with an empty box hurries
// the agents holding such a line: their whole queues are taken back, since a send-now
// behind a queued line ends the turn instead of backgrounding its work.

import (
	"cmp"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// takenBackTooLate is said when claude read a line first, naming its agents. A
// conversation's pin moving into its transcript says so, and so does a chat's line entering it
// (roomqueue.go).
const takenBackTooLate = "too late: %s had already read it"

// takenBackChatClosed is said when the chat a take-back was for closed first.
const takenBackChatClosed = "that chat closed before claude gave this back: %s"

// roomQueued is the agents holding a line typed in r's chat that claude has not
// read, by id - one already being asked back included, so askBack can tell an
// agent that is busy from one with nothing.
func (a App) roomQueued(r recall) []string {
	var ids []string
	for id, q := range a.queued {
		if slices.ContainsFunc(q, func(m queuedMsg) bool { return m.fromRoom && m.pane == r.pane && !m.held && m.rename == "" }) {
			ids = append(ids, id)
		}
	}
	slices.Sort(ids)
	return ids
}

// askBack asks claude for what each of those agents holds, one recall per agent.
// ok is false with nothing to ask for, and true with nothing written while every
// agent holding something is already being asked (a conversation's take-back, a
// hurry): the line is still at claude, so ↑ must not draw the history as if it
// had come back.
func (a App) askBack(r recall) (App, tea.Cmd, bool) {
	var frames []rpc.Frame
	waiting := false
	for _, id := range a.roomQueued(r) {
		next, f, ok := a.startRecall(id, r)
		if !ok {
			waiting = true // a recall is out for id, or all it holds is a command a send-now leaves
			continue
		}
		a, frames = next, append(frames, f...)
	}
	if len(frames) == 0 {
		return a, nil, waiting
	}
	return a, a.write(sendFailed, frames...), true
}

// takeBackChat is ↑ in a group chat: it asks for what was typed in this chat, and
// while claude is still being asked for it - by this take-back or another recall -
// it waits, as a conversation's does.
func (a App) takeBackChat(pane string) (App, tea.Cmd, bool) {
	return a.askBack(recall{chat: true, pane: pane})
}

// settleChat finishes a group chat's take-back once every agent asked has
// answered: the words go to the box that was pressed, once per send, the room
// records each copy that never arrived, and one notice names every agent that
// read a line first.
func (a App) settleChat(pane string) App {
	var ids []string
	for id, r := range a.recalls {
		if !r.chat || r.pane != pane {
			continue
		}
		if !a.claudeAnswered(id) {
			return a
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var back []queuedMsg
	var late []string
	for _, id := range ids {
		r := a.recalls[id]
		a = a.withoutRecall(id).recordTakenBack(id, r.back)
		back = append(back, r.back...)
		if r.late {
			late = append(late, a.agentName(id))
		}
	}
	if len(late) > 0 {
		notice.Report(takenBackTooLate, strings.Join(late, ", "))
	}
	return a.putBackChat(pane, back)
}

// putBackChat returns what came back to pane's box as it was typed, once per send,
// oldest first. With the chat closed a notice carries the words.
func (a App) putBackChat(pane string, back []queuedMsg) App {
	slices.SortStableFunc(back, func(x, y queuedMsg) int { return cmp.Compare(x.seq, y.seq) })
	var lines []backLine
	seen := map[string]bool{}
	for _, m := range back {
		if seen[m.sendKey()] {
			continue
		}
		seen[m.sendKey()] = true
		lines = append(lines, backLine{typedWords(m), m.images})
	}
	if len(lines) == 0 {
		return a
	}
	if _, ok := a.composerFor(pane); !ok {
		texts := make([]string, len(lines))
		for i, l := range lines {
			texts[i] = l.text
		}
		notice.Report(takenBackChatClosed, strings.Join(texts, "\n"))
		return a
	}
	return a.returned(pane, lines)
}

// typedWords is a message as it was typed, less the chips of the images that
// return through the composer as new ones.
func typedWords(m queuedMsg) string {
	if len(m.images) == 0 {
		return m.echo
	}
	return strings.TrimSpace(stripImagePattern.ReplaceAllString(m.echo, "")) + " " // Attach writes the chip
}

// markedLate notes on id's recall that claude read m first while a group chat was
// taking it back; settleChat says so once, naming every such agent.
func (a App) markedLate(id string, m queuedMsg) App {
	r, out := a.recalls[id]
	if !out || m.recallID == "" || r.late {
		return a
	}
	r.late = true
	next := make(map[string]recall, len(a.recalls))
	for k, v := range a.recalls {
		next[k] = v
	}
	next[id] = r
	a.recalls = next
	return a
}
