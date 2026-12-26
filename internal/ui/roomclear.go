package ui

// The room's own /clear.
//
// A bare /clear in the room empties main chat in this window and touches
// nothing else: no agent, no conversation, no frame (owner's 2026-10-19 ruling).
// The room trims its oldest messages by itself now (roomtrim.go), so this is for
// emptying it by hand. A re-opened window restores its history from the
// transcripts again; the clear is this window's.

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
)

const (
	roomCleared    = "cleared %s — agents and their conversations are untouched"
	roomClearUsage = "/clear on its own clears the chat; @name /clear clears one agent's conversation"
)

// clearRoom is the room's /clear. An argument is refused rather than guessed at:
// the room's clear takes none, and an agent is cleared by @name /clear.
func (a App) clearRoom(arg string) (App, tea.Cmd) {
	if arg != "" {
		notice.Report("%s", roomClearUsage)
		return a, nil
	}
	a = a.clearDraft()
	if a.focus == "" {
		a = a.heldAsked() // the room's own ledger; a team chat clears only itself
	}
	a = a.withRoomIn(a.focus, a.roomAt(a.focus).cleared(clock()))
	a.sel, a.selecting = selection{}, false
	notice.Report(roomCleared, roomName(a.roomAt(a.focus).chat))
	return a, nil
}

// cleared is this room with nothing in it: the banner again, no trim owed, and
// history older than at kept out when it is restored later.
// The view - size, focus, filter, draft - and ↑'s prompts stay.
func (r Room) cleared(at time.Time) Room {
	prompts := r.prompts()
	n := r.said.len()
	r.said = chunked[roomLine]{base: n, n: n}
	r.raw, r.hist, r.reclaimed, r.expanded, r.typedIn, r.lineMoves, r.runs, r.counts, r.notes = nil, 0, false, nil, nil, nil, nil, nil, nil
	r.clearedAt, r.trimmed, r.earlier = at, 0, prompts[max(len(prompts)-promptWindow, 0):]
	r.catchup = r.catchup.cleared()
	// No prefix: a room past its cap marks the history it reclaimed, and a
	// cleared room has reclaimed nothing.
	r.tr = r.tr.replaceFrom(renderRoom(r, nil), 0, "").toBottom()
	return r
}

// heldAsked marks every session the room holds lines for as already asked, the
// way askRoomHistory refuses one with lines on screen: a park and wake after the
// clear would otherwise ask, and restore a turn whose live echo is still here.
func (a App) heldAsked() App {
	next := roomAsk{at: make(map[string]askedAt, len(a.roomAsk.at)), pending: append([]string(nil), a.roomAsk.pending...)}
	for k, v := range a.roomAsk.at {
		next.at[k] = v
	}
	for _, l := range a.room.said.slice(a.room.said.first(), a.room.said.len()) {
		if _, asked := next.at[l.ev.SessionID]; l.ev.SessionID != "" && !asked {
			next.at[l.ev.SessionID] = askedAt{}
		}
	}
	a.roomAsk = next
	return a
}

// sinceClear keeps restored lines written after the room was cleared, or after
// the newest restored line a trim dropped.
func (r Room) sinceClear(lines []roomLine) []roomLine {
	if r.clearedAt.IsZero() {
		return lines
	}
	kept := make([]roomLine, 0, len(lines))
	for _, l := range lines {
		if l.ev.At.After(r.clearedAt) {
			kept = append(kept, l)
		}
	}
	return kept
}
