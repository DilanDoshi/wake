package ui

// "You left off here" in main chat and a team's chat: the conversation pane's
// last-read rule (lastread.go) with the time the reader left, earned by the first
// line to land after they were away.
//
// Away is presence.left: the window blurred, or no key or click for awayAfter. It
// is judged when a line arrives - nothing runs on a timer - so a reader who comes
// back to find nothing new has no rule, as a conversation's absence that nothing
// arrived during draws none (BUG-69).
//
// The anchor is a line's id, not a row or a scroll offset: a re-wrap, a focus change
// and a history merge all re-derive the rows, and the rule is drawn again above the
// first line the chat draws at or after its anchor (renderAll's ruleAbove). So a
// narrowed chat shows it above the first line it still draws, and a hidden line
// earns nothing. Like the conversation's, a rule stays where it was drawn, and the
// newest maxLastReadRules are kept; all of it is this window's, in memory.

import (
	"cmp"
	"slices"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// catchup is what a Room keeps to catch its reader up: where the reader is and how long
// away is (the App hands both over as lines arrive and at the draw; awayAfter 0 is the
// default), the rules newest last and the absence the newest was earned for, the count's
// cache shared by every copy of the room (roomcatchup.go), and where the last jump to a
// message you sent left the reader (lastsent.go).
type catchup struct {
	presence  presence
	awayAfter time.Duration
	rules     []roomRule
	ruled     time.Time
	cache     *marksCache
	sent      sentCursor
}

// cleared is c with the rules and the jump forgotten, as a /clear forgets the lines they
// stood over. Where the reader is stays, and so does the absence the last rule was for: the
// first line after a clear is not a new absence's.
func (c catchup) cleared() catchup {
	c.rules, c.sent = nil, sentCursor{}
	return c
}

// roomRule is one rule: the line it stands above, when the reader left, and when
// it was drawn - a key or click after that is the reader having seen it
// (roomcatchup.go's pointer row).
type roomRule struct {
	id          uint64
	left, drawn time.Time
}

// withPresence is the room told whether its reader is here, and how long with no
// input makes them away (0 is awayAfter). Set at the draw and as lines arrive.
func (r Room) withPresence(p presence, after time.Duration) Room {
	r.catchup.presence, r.catchup.awayAfter = p, after
	return r
}

// earned is the rule line owes if it lands after an absence this room has not
// drawn one for. What the reader typed is them being here, so it never earns one.
func (r Room) earned(line roomLine) (roomRule, bool) {
	if line.ev.Kind == core.KindUserText {
		return roomRule{}, false
	}
	now := clock()
	left, away := r.catchup.presence.left(now, cmp.Or(r.catchup.awayAfter, awayAfter))
	if !away || left.Equal(r.catchup.ruled) {
		return roomRule{}, false
	}
	return roomRule{id: r.nextLineID + 1, left: left, drawn: now}, true
}

// withRule keeps rule, and the newest maxLastReadRules of those held.
func (r Room) withRule(rule roomRule) Room {
	rules := append(slices.Clone(r.catchup.rules), rule)
	r.catchup.rules, r.catchup.ruled = rules[max(len(rules)-maxLastReadRules, 0):], rule.left
	return r
}

// rulePending is the newest rule when no line at or after its anchor has been
// drawn yet: the one the next drawn line stands under. An older rule with a newer
// one after it is never drawn again once superseded (ruleAbove).
func (r Room) rulePending() (roomRule, bool) {
	if len(r.catchup.rules) == 0 {
		return roomRule{}, false
	}
	rule := r.catchup.rules[len(r.catchup.rules)-1]
	for i := r.said.len() - 1; i >= r.said.first(); i-- {
		line := r.said.at(i)
		if line.id < rule.id {
			break
		}
		if line.rows > 0 {
			return roomRule{}, false
		}
	}
	return rule, true
}

// ruleAbove is the rule a whole render draws above the line with this id, given
// the lines are walked in order with next the first rule not yet placed: the first
// drawn line at or after a rule's anchor takes it, unless a newer rule's anchor is
// there too, in which case the older was superseded and draws nowhere.
func (r Room) ruleAbove(id uint64, next *int) (roomRule, bool) {
	var found roomRule
	var ok bool
	for *next < len(r.catchup.rules) && id >= r.catchup.rules[*next].id {
		if *next == len(r.catchup.rules)-1 || id < r.catchup.rules[*next+1].id {
			found, ok = r.catchup.rules[*next], true
		}
		*next++
	}
	return found, ok
}

// ruleBlock is the rule as a block: lastread.go's line, stamped with the time the
// reader left in the window's zone.
func (r Room) ruleBlock(rule roomRule) block {
	when := stampTime(rule.left, clock(), r.stamps.zone.location())
	return block{text: lastReadLine(r.blockWidth(), when)}
}

// keptRules is c's rules whose line the room still holds: a trim takes the line a rule stood
// over and the rule with it.
func (c catchup) keptRules(said chunked[roomLine]) []roomRule {
	if said.count() == 0 {
		return nil
	}
	oldest := said.at(said.first()).id
	return slices.DeleteFunc(slices.Clone(c.rules), func(rule roomRule) bool { return rule.id < oldest })
}

// earning is r with the rule line owes, when it is one that lands after an absence and the
// chat draws it: a hidden line earns nothing.
func (r Room) earning(line roomLine, hidden bool) Room {
	if rule, ok := r.earned(line); ok && !hidden {
		return r.withRule(rule)
	}
	return r
}

// laidDown puts b at the end of the transcript, under the rule it owes if one is pending,
// and says how many rows that took in all: the rule's go in the line's, so every sum of a
// room's rows stays right.
func (r Room) laidDown(b block) (Room, int) {
	var rows, n int
	if rule, ok := r.rulePending(); ok {
		r.tr, rows = r.tr.addMeasured(r.ruleBlock(rule))
		b.joined = true // the head sits directly under its rule
	}
	r.tr, n = r.tr.addMeasured(b)
	return r, rows + n
}

// renderedWithRule is blocks with b added to it, and the rule that goes above the line with
// this id before it, and how many rows both laid out to (renderAll's half of laidDown).
func (r Room) renderedWithRule(blocks []block, b block, id uint64, next *int) ([]block, int) {
	rows := 0
	if rule, ok := r.ruleAbove(id, next); ok {
		mark := r.ruleBlock(rule)
		mark.laidOut = blockLines(mark, false)
		rows = len(mark.laidOut)
		blocks = append(blocks, mark)
		b.joined = true
	}
	b.laidOut = blockLines(b, false)
	return append(blocks, b), rows + len(b.laidOut)
}
