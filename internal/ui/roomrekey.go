package ui

// An agent a /clear moved onto a new claude conversation and a wake brought back is
// filed under that conversation's id (resume.go's rekeyed). A thread is a comparison
// of ids, so what main chat held under the old one would drop out of the agent's
// narrowed `@name` and of its teams' threads: the lines are filed under the new id
// too.

import (
	"maps"
	"slices"
)

// swapID is a thread key with from replaced by to, and whether it named from.
func swapID(key, from, to string) (string, bool) {
	if !addressedTo(key, from) {
		return key, false
	}
	ids := slices.Collect(splitIDs(key))
	for i, id := range ids {
		if id == from {
			ids[i] = to
		}
	}
	return joinIDs(ids), true
}

// rekeyed is the line filed under to wherever it named from, and whether it did.
func (l roomLine) rekeyed(from, to string) (roomLine, bool) {
	moved := false
	if l.ev.SessionID == from {
		l.ev.SessionID, moved = to, true
	}
	if l.by.ID == from {
		l.by.ID, moved = to, true
	}
	if l.recipient.ID == from {
		l.recipient.ID, moved = to, true
	}
	if key, ok := swapID(l.to, from, to); ok {
		l.to, moved = key, true
	}
	return l, moved
}

// rekeyed is this chat with its lines, its restored ones included (a later history
// reply re-derives the leading lines from them), filed under to. The thread a draft
// narrows to is re-derived from the fleet by the same report (retarget), so a chat
// that narrows draws again by itself.
func (r Room) rekeyed(from, to string) Room {
	r.said = r.said.mapped(func(l roomLine) (roomLine, bool) { return l.rekeyed(from, to) })
	r.raw = slices.Clone(r.raw)
	for i, l := range r.raw {
		r.raw[i], _ = l.rekeyed(from, to)
	}
	if run, open := r.runs[from]; open {
		r.runs = maps.Clone(r.runs)
		delete(r.runs, from)
		r.runs[to] = run
	}
	return r
}

// rekeyedRooms files what every chat holds under from under to.
func (a App) rekeyedRooms(from, to string) App {
	return a.eachRoomKept(func(r Room) Room { return r.rekeyed(from, to) })
}
