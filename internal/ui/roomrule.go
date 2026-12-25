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
// first line the chat draws at or after its anchor's *place* (renderAll's ruleAbove).
// A place, not an id order: a history merge gives the lines it restores ids above every
// live line and puts them before them. So a narrowed chat shows the rule above the first
// line it still draws, and widening it puts the rule back above the line that was
// first. Like the conversation's, a rule stays where it was drawn, and the newest
// maxLastReadRules are kept; all of it is this window's, in memory.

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

// rulePending is the newest rule when no line has been drawn at or after its anchor yet:
// the one the next drawn line stands under. The line being appended (id nextLineID, not in
// the lines yet) may be the anchor itself. An older rule with a newer one after it is
// never drawn again once superseded (ruleAbove).
func (r Room) rulePending() (roomRule, bool) {
	if len(r.catchup.rules) == 0 {
		return roomRule{}, false
	}
	rule := r.catchup.rules[len(r.catchup.rules)-1]
	if rule.id == r.nextLineID {
		return rule, true
	}
	for i := r.said.len() - 1; i >= r.said.first(); i-- {
		line := r.said.at(i)
		if line.id == rule.id {
			return rule, line.rows == 0
		}
		if line.rows > 0 {
			return roomRule{}, false
		}
	}
	return roomRule{}, false // the line it stood over is gone
}

// anchoredRule is a rule and where in the lines being rendered its line is.
type anchoredRule struct {
	rule roomRule
	at   int
}

// anchored is the rules whose line is among lines, each with its place there, oldest
// first. A rule whose line the room no longer holds is not drawn.
func (c catchup) anchored(lines []roomLine) []anchoredRule {
	var out []anchoredRule
	for _, rule := range c.rules {
		if at := slices.IndexFunc(lines, func(l roomLine) bool { return l.id == rule.id }); at >= 0 {
			out = append(out, anchoredRule{rule, at})
		}
	}
	return out
}

// ruleAbove is the rule a whole render draws above the line at place i, given the lines
// are walked in order with next the first rule not yet placed: the first drawn line at or
// after a rule's place takes it, unless a newer rule's place is there too, in which case
// the older was superseded and draws nowhere.
func ruleAbove(i int, rules []anchoredRule, next *int) (roomRule, bool) {
	var found roomRule
	var ok bool
	for *next < len(rules) && i >= rules[*next].at {
		if *next == len(rules)-1 || i < rules[*next+1].at {
			found, ok = rules[*next].rule, true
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

// keptRules is c's rules whose line the room still holds: a trim takes the line a rule
// stood over and the rule with it. (A rule already drawn over a later line stays in
// that line's rows until the next re-wrap; deferred.md.)
func (c catchup) keptRules(said chunked[roomLine]) []roomRule {
	held := map[uint64]bool{}
	for _, l := range said.slice(said.first(), said.len()) {
		held[l.id] = true
	}
	return slices.DeleteFunc(slices.Clone(c.rules), func(rule roomRule) bool { return !held[rule.id] })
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

// renderedWithRule is blocks with b added to it, and the rule that goes above the line at
// place i before it, and how many rows both laid out to (renderAll's half of laidDown).
func (r Room) renderedWithRule(blocks []block, b block, i int, rules []anchoredRule, next *int) ([]block, int) {
	rows := 0
	if rule, ok := ruleAbove(i, rules, next); ok {
		mark := r.ruleBlock(rule)
		mark.laidOut = blockLines(mark, false)
		rows = len(mark.laidOut)
		blocks = append(blocks, mark)
		b.joined = true
	}
	b.laidOut = blockLines(b, false)
	return append(blocks, b), rows + len(b.laidOut)
}
