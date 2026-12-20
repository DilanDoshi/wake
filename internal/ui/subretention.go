package ui

import (
	"maps"
	"slices"

	"github.com/DilanDoshi/wake/internal/core"
)

// subRetentionEvents is what a window keeps of one dispatch's frames, and of a
// session's dispatches in all. A pane drawn on a dispatch re-wraps its frames as
// a conversation's pane re-wraps its events, so the budget measured and accepted
// for that is this one's. What goes is still on claude's disk (subtranscript.go).
const subRetentionEvents = dmRetentionEvents

// subReclaimedHistory heads a dispatch pane whose oldest frames were let go of.
const subReclaimedHistory = "… older subagent frames reclaimed"

// subLog is one session's forwarded frames by dispatch, with the dispatches in
// the order their first frame came. A value: every change returns a new one.
//
// A dispatch keeps its newest subRetentionEvents. Over budget in all, the oldest
// dispatches go whole - never the one that just spoke, nor one keep names (what is
// running, or on screen). Reclaimed a chunk at a time, as a conversation's are.
type subLog struct {
	frames map[string]chunked[core.Event]
	order  []string
	total  int
	// settled is where the last reclaim left total: a log held over budget by
	// what it may not drop is next walked a chunk later, not on every frame.
	settled int
}

// with files evs under dispatch and holds the log to its budget.
func (l subLog) with(dispatch string, keep func(string) bool, evs ...core.Event) (subLog, bool) {
	return l.set(dispatch, l.frames[dispatch].append(evs...), keep)
}

// set files held as dispatch's frames, replacing what it had, and holds the log
// to its budget. It says whether any frame went that the log held or was given.
func (l subLog) set(dispatch string, held chunked[core.Event], keep func(string) bool) (subLog, bool) {
	out := subLog{frames: make(map[string]chunked[core.Event], len(l.frames)+1), order: l.order, total: l.total, settled: l.settled}
	maps.Copy(out.frames, l.frames)
	was, known := l.frames[dispatch]
	if !known {
		out.order = append(slices.Clone(l.order), dispatch)
	}
	out.total -= was.count()
	shed := held.count() >= subRetentionEvents+chunkSize
	if shed {
		held = held.trimBefore(held.len() - subRetentionEvents)
	}
	out.frames[dispatch] = held
	out.total += held.count()
	if out.total >= max(subRetentionEvents, out.settled)+chunkSize {
		shed = out.reclaim(dispatch, keep) || shed
	}
	return out, shed
}

// reclaim drops the oldest dispatches, but spare and those keep names, until the
// log is within budget or has nothing left it may drop, and says whether it
// dropped any. In place: l is the copy set has just made, which nothing else holds.
func (l *subLog) reclaim(spare string, keep func(string) bool) bool {
	kept := make([]string, 0, len(l.order))
	for _, id := range l.order {
		if l.total > subRetentionEvents && id != spare && !keep(id) {
			l.total -= l.frames[id].count()
			delete(l.frames, id)
			continue
		}
		kept = append(kept, id)
	}
	dropped := len(kept) < len(l.order)
	l.order, l.settled = kept, l.total
	return dropped
}

// only is the log with just the dispatches keep names, in the order they were.
func (l subLog) only(keep func(string) bool) subLog {
	out := subLog{frames: make(map[string]chunked[core.Event], len(l.frames))}
	for _, id := range l.order {
		if keep(id) {
			out.frames[id] = l.frames[id]
			out.order = append(out.order, id)
			out.total += l.frames[id].count()
		}
	}
	return out
}

// keepViewed is the keep rule of a conversation's own log: the dispatch its pane
// is drawing stays whole, whatever its age. Given the string, not the DM: a
// method value would copy the whole conversation on every frame.
func keepViewed(viewing string) func(string) bool {
	return func(dispatch string) bool { return dispatch != "" && dispatch == viewing }
}

// withSubs takes a changed log, and lets go of the tool state of the frames it
// shed: a session that mostly dispatches reclaims little of its own conversation.
func (d DM) withSubs(next subLog, shed bool) DM {
	d.subs = next
	if shed {
		d = d.withToolStateOfWhatIsKept()
	}
	return d
}
