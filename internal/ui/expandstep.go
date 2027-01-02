package ui

// How far ⌃E has opened a pane (owner's 2027-01-01 ruling): a step, read through one
// table by the room and a conversation alike. The order is the reader's: what agents said
// to the operator, then the messages agents sent each other, then tool output - and one
// press past the last folds it all back. A pane walks only the steps for what it can
// fold, and decides by what it draws, never by what it holds: main chat and the team
// chats draw no tool output and a conversation folds no replies.

import (
	"slices"

	"github.com/DilanDoshi/wake/internal/core"
)

type expandStep uint8

const (
	stepFolded  expandStep = iota
	stepReplies            // an agent's reply to the operator, and a `!cmd`'s output, which is the operator's own
	stepPeers              // a message agents sent each other, and a conversation's own send
	stepTools              // a tool result, and a folded run of tool calls

	// secondKey is how a pointer names a fold's second press, whatever step the pane is at;
	// read after the first press, it means one more.
	secondKey = "2nd " + expandKey
)

// foldOpensAt is the step that opens an event's fold: the one table ⌃E, a line arriving
// under a step and every pointer's words read. A kind that folds nothing falls to tools,
// the last step, which no pane's fold of it reads.
func foldOpensAt(ev core.Event) expandStep {
	switch {
	case ev.Kind == core.KindAssistantText, ev.Kind == core.KindUserText && ev.Shell:
		return stepReplies
	case ev.Kind == core.KindCrossSession, sentOf(ev) != nil:
		return stepPeers
	default:
		return stepTools
	}
}

// opens reports whether this step has opened the fold an event draws.
func (s expandStep) opens(ev core.Event) bool { return s >= foldOpensAt(ev) }

// expandCycle is the steps one kind of pane walks with ⌃E, folded first, each press moving
// to the next and the last returning to folded.
type expandCycle []expandStep

var (
	roomCycle = expandCycle{stepFolded, stepReplies, stepPeers}
	dmCycle   = expandCycle{stepFolded, stepPeers, stepTools}

	// subagentCycle is a conversation's view of one subagent, which draws that subagent's own
	// frames: no peer messages, so only its tool output folds.
	subagentCycle = expandCycle{stepFolded, stepTools}
)

// next is the first step this pane walks past s, and folded when there is none: a pane left at a
// step it does not walk (a conversation's view of a subagent, at the step its conversation took)
// goes on to its own next.
func (c expandCycle) next(s expandStep) expandStep {
	if i := slices.IndexFunc(c, func(at expandStep) bool { return at > s }); i >= 0 {
		return c[i]
	}
	return c[0]
}

// key is how a pointer names the press that reaches a step in this pane: ⌃E for the first,
// the second ⌃E for the one after it.
func (c expandCycle) key(at expandStep) string {
	if slices.Index(c, at) > 1 {
		return secondKey
	}
	return expandKey
}

// keyFor is key for the step an event's fold opens at.
func (c expandCycle) keyFor(ev core.Event) string { return c.key(foldOpensAt(ev)) }
