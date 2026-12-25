package ui

// How the room keeps itself small: when it holds roomRetentionEvents messages it
// drops the oldest roomTrimEvents at once, so it swings between the two and never
// holds the cap (owner's 2026-11-23 ruling). A message is one line of the room's
// canonical store, said.count() - a line a focus hides included - so the cap is
// the room's own, never a channel's. The window's view only: no agent, no
// conversation and no transcript is touched, and a window opened later restores
// what its transcripts hold.

import (
	"fmt"

	"github.com/DilanDoshi/wake/internal/notice"
)

const (
	// roomRetentionEvents is what the room may hold before it trims: every line
	// is re-wrapped on a resize and kept in memory (the DM's bound is its own).
	roomRetentionEvents = 3_000

	// roomTrimEvents is the oldest chunk dropped at once, so a trim is felt once
	// per chunk appended rather than by every message at the cap.
	roomTrimEvents = 1_000

	roomTrimmedFmt = "cleared the oldest %s messages from %s — agents untouched"
)

// roomTrimCount is how many of the oldest messages a room holding held sheds:
// none under the cap, then whole chunks until it is under again. Live, the room
// reaches the cap one message at a time, so it is exactly one chunk; a restore
// that lands among the live lines can hold more, and sheds by the same rule.
func roomTrimCount(held int) int {
	if held < roomRetentionEvents {
		return 0
	}
	return ((held-roomRetentionEvents)/roomTrimEvents + 1) * roomTrimEvents
}

// roomTrimNotice is the notice for n messages the chat (a team's, or "" for main
// chat) trimmed.
func roomTrimNotice(chat string, n int) string {
	return fmt.Sprintf(roomTrimmedFmt, thousands(n), roomName(chat))
}

// announceTrim says so once for every message trimmed since it last did, in an
// ordinary notice that times out like every other. App.withRoom asks only while
// the room holds the keys, so a trim that happens while a conversation does is
// said as the room takes them back (App.withFocus), the thousands added together.
func (r Room) announceTrim() Room {
	if r.trimmed > 0 {
		notice.Report("%s", roomTrimNotice(r.chat, r.trimmed))
		r.trimmed = 0
	}
	return r
}

// reclaimOldest removes whole event blocks from both representations. The
// first reclamation replaces the opening banner with the fixed boundary; later
// ones advance the two chunked fronts without rebuilding retained content.
func (r Room) reclaimOldest(drop int) Room {
	drop = min(max(drop, 0), r.said.count())
	if drop == 0 {
		return r
	}
	oldFirst := r.tr.first()
	evicted := r.said.slice(r.said.first(), r.said.first()+drop)
	r.expanded, r.typedIn, r.counts, r.notes = forgotten(r.expanded, evicted), forgotten(r.typedIn, evicted), forgotten(r.counts, evicted), forgotten(r.notes, evicted)
	cut := r.tr.lines.first() + roomRenderedLines(evicted) + r.bannerRows()
	// App.withRoom must distinguish the marker newly placed at cut-1 from the
	// evicted content row that previously occupied that absolute index. Retained
	// content keeps its indices; only an already-existing marker moves to the new
	// boundary.
	moves := roomLineMoves{{from: cut, to: cut, rows: r.tr.lines.len() - cut}}
	if r.reclaimed {
		moves = append(moves, roomLineMove{from: oldFirst, to: cut - 1, rows: 1})
	}
	r.said = r.said.trimBefore(r.said.first() + drop)
	r.catchup.rules = r.catchup.keptRules(r.said)
	// Before re-derives history from raw, which a trim leaves alone: what went stays
	// out, as after a clear, or the next restore would bring it back above the tail.
	if gone := min(drop, r.hist); gone > 0 {
		if at := evicted[gone-1].ev.At; at.After(r.clearedAt) {
			r.clearedAt = at
		}
	}
	r.hist = max(r.hist-drop, 0)
	if !r.reclaimed {
		r.reclaimed = true
		r.tr.prefix = HintStyle.Render(roomReclaimedHistory)
	}
	r.tr = r.tr.trimBefore(cut)
	r.tr.scroll = max(r.tr.scroll, r.tr.first())
	r.lineMoves = moves
	return r
}
