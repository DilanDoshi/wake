package ui

// The resume picker's ticks and what ↵ does with them.
//
// ⇥ ticks the cursored row and ⌃A every tickable row the filter shows, in every
// picker (owner's 2026-12-22 ask: bring a stopped fleet's agents back at once);
// ticks are keyed by session id, so a filter hides a tick without losing it.
// ↵ resumes the ticked rows, or the cursored row when none is ticked, as one
// write of one-agent frames - the frames `/resume <team>` writes, no new kind.
//
// **Nothing ticked is dropped silently.** A tick the fleet cannot take (past its
// cap) or a row that read back with no directory is not sent: it stays in the
// picker, still ticked, under one line that gives the count first and then who.
// A notice would be replaced within a second by the `has been resumed.` ones.

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// resumeNoDirTick is ⇥ over a row nothing proves a directory for.
const resumeNoDirTick = "%s has no directory to resume in - open it where it lives"

// tickable is whether a row may be ticked: one still being read may, since ↵
// waits for it; one read back with no directory has nowhere to run.
func (r resumeRow) tickable() bool { return r.Resumable || r.Reading }

// named is how the left-out line names a row: the name it has on disk or as a
// parked agent, else its short id.
func (r resumeRow) named() string {
	if r.Title != "" {
		return collapseWhitespaceOneLine(r.Title)
	}
	return r.label()
}

// ticked is the ticked rows, in the held (newest first) order.
func (p ResumePicker) ticked() []resumeRow {
	var out []resumeRow
	for _, r := range p.Rows {
		if p.Selected[r.ID] {
			out = append(out, r)
		}
	}
	return out
}

// tickCount is how many rows are ticked.
func (p ResumePicker) tickCount() int {
	n := 0
	for _, r := range p.Rows {
		if p.Selected[r.ID] {
			n++
		}
	}
	return n
}

// withTicks is the picker with ids ticked or unticked, on a copied map (App's
// immutability rule). A changed tick takes the left-out line down: it was about
// the last ↵.
func (p ResumePicker) withTicks(on bool, ids ...string) ResumePicker {
	sel := make(map[string]bool, len(p.Selected)+len(ids))
	for id, v := range p.Selected {
		sel[id] = v
	}
	for _, id := range ids {
		if on {
			sel[id] = true
		} else {
			delete(sel, id)
		}
	}
	p.Selected, p.Note = sel, ""
	return p
}

// toggleResume flips the cursored match's tick. A row with no directory cannot be
// ticked - it is told so - but a tick it already holds (it read back as one after
// being ticked) can always be taken back.
func (a App) toggleResume() App {
	p := a.resumePicker
	f := p.filtered()
	if p.Cursor < 0 || p.Cursor >= len(f) {
		return a
	}
	r := f[p.Cursor]
	if !r.tickable() && !p.Selected[r.ID] {
		notice.Report(resumeNoDirTick, r.named())
		return a
	}
	a.resumePicker = p.withTicks(!p.Selected[r.ID], r.ID)
	return a
}

// tickAllResume is ⌃A: every tickable row the filter shows, or - when they all are
// already - takes those ticks back, along with a stale tick on a shown row that
// has no directory. Ticks a filter hides are left.
func (a App) tickAllResume() App {
	p := a.resumePicker
	var shown []string
	all := true
	for _, r := range p.filtered() {
		if r.tickable() {
			shown = append(shown, r.ID)
			all = all && p.Selected[r.ID]
		} else if p.Selected[r.ID] {
			shown = append(shown, r.ID)
		}
	}
	if len(shown) == 0 {
		return a
	}
	a.resumePicker = p.withTicks(!all, shown...)
	return a
}

// chosen is the rows ↵ resumes: the ticked ones, taken from the whole held set
// so a tick made before a filter still counts, else the cursored match.
func (p ResumePicker) chosen() []resumeRow {
	if t := p.ticked(); len(t) > 0 {
		return t
	}
	f := p.filtered()
	if p.Cursor >= 0 && p.Cursor < len(f) {
		return []resumeRow{f[p.Cursor]}
	}
	return nil
}

// resumeFrames is the mixed batch: a parked row wakes (FrameWake, unparkRecord),
// an on-disk row resumes in place (FrameResume). One write for the set, /resume
// all's rule - rpc's write lock is process-wide.
func resumeFrames(rows []resumeRow) []rpc.Frame {
	out := make([]rpc.Frame, 0, len(rows))
	for _, r := range rows {
		kind := rpc.FrameResume
		if r.Parked {
			kind = rpc.FrameWake
		}
		out = append(out, rpc.Frame{Kind: kind, SessionID: r.ID})
	}
	return out
}

// slotsFree is how many more sessions the fleet may run, counted as the daemon
// counts them (a parked or ended one holds no process), less what this window
// has asked to wake and no report shows running yet: a second ↵ before the
// report would otherwise send the same slots twice. known is false for a daemon
// that never said its cap.
func (a App) slotsFree() (free int, known bool) {
	if a.daemon.maxAgents <= 0 {
		return 0, false
	}
	live := 0
	for _, ag := range a.fleet.Agents() {
		if ag.State != rpc.StateParked && ag.State != rpc.StateEnded {
			live++
		}
	}
	for id := range a.waking {
		if ag, ok := a.fleet.Agent(id); !ok || ag.State == rpc.StateParked || ag.State == rpc.StateEnded {
			live++
		}
	}
	return max(a.daemon.maxAgents-live, 0), true
}

// resumeRefused stops waiting on a session the daemon refused to bring back, so
// its slot is free again and no `has been resumed.` is owed for it.
func (a App) resumeRefused(id string) App {
	if _, asked := a.waking[id]; !asked {
		return a
	}
	a.waking = maps.Clone(a.waking)
	delete(a.waking, id)
	return a
}

// fitCap splits ticked rows by what the cap lets through. A wake is exempt from
// the cap (the daemon's rule: it is not a new session) but takes a slot, so
// every wake goes and the on-disk rows share what is left, newest first.
func fitCap(rows []resumeRow, free int) (send, left []resumeRow) {
	wakes := 0
	for _, r := range rows {
		if r.Parked {
			wakes++
		}
	}
	slots := max(free-wakes, 0)
	for _, r := range rows {
		switch {
		case r.Parked:
			send = append(send, r)
		case slots > 0:
			send, slots = append(send, r), slots-1
		default:
			left = append(left, r)
		}
	}
	return send, left
}

// admitted splits the ticked rows into what is sent and what is left out, by
// the cap and by a directory read back as none.
func (a App) admitted(rows []resumeRow) (send, byCap, noDir []resumeRow) {
	for _, r := range rows {
		if r.tickable() {
			send = append(send, r)
		} else {
			noDir = append(noDir, r)
		}
	}
	if free, known := a.slotsFree(); known {
		send, byCap = fitCap(send, free)
	}
	return send, byCap, noDir
}

// What the left-out line says, a part for each reason.
const (
	leftOutCap    = "fleet cap %d: %s"
	leftOutNoDir  = "no directory: %s"
	leftOutRemedy = "park one to free a slot"
)

// leftOutLine says who was left out, the count first so a cut line still reads.
func leftOutLine(limit int, byCap, noDir []resumeRow) string {
	names := func(rows []resumeRow) string {
		out := make([]string, 0, len(rows))
		for _, r := range rows {
			out = append(out, r.named())
		}
		return strings.Join(out, ", ")
	}
	var why []string
	if len(byCap) > 0 {
		why = append(why, fmt.Sprintf(leftOutCap, limit, names(byCap)))
	}
	if len(noDir) > 0 {
		why = append(why, fmt.Sprintf(leftOutNoDir, names(noDir)))
	}
	if len(byCap) > 0 {
		why = append(why, leftOutRemedy)
	}
	return fmt.Sprintf("%d left out · %s", len(byCap)+len(noDir), strings.Join(why, " · "))
}

// afterSend is the picker with the rows that went taken out and the cursor still
// on its row, the rest still ticked - but for a row with no directory, which no
// next ↵ could send - under the line saying who stayed.
func (p ResumePicker) afterSend(sent, noDir []resumeRow, note string) ResumePicker {
	var cursored string
	if f := p.filtered(); p.Cursor >= 0 && p.Cursor < len(f) {
		cursored = f[p.Cursor].ID
	}
	gone := make([]string, 0, len(sent))
	for _, r := range sent {
		gone = append(gone, r.ID)
	}
	p.Rows = slices.DeleteFunc(slices.Clone(p.Rows), func(r resumeRow) bool { return slices.Contains(gone, r.ID) })
	for _, r := range noDir {
		gone = append(gone, r.ID)
	}
	p = p.withTicks(false, gone...)
	p.Note = note
	f := p.filtered()
	if at := slices.IndexFunc(f, func(r resumeRow) bool { return r.ID == cursored }); at >= 0 {
		p.Cursor = at
	}
	p.Cursor = clamp(p.Cursor, 0, max(len(f)-1, 0))
	return p
}

// confirmResume writes one wake or resume per row it sends and remembers the
// ids, so wakeArrived says each is back when its report shows it running. With
// ticks, a row the fleet cannot take stays behind (admitted); with none, the
// cursored row goes to the daemon as it always did, its refusal included.
func (a App) confirmResume() (App, tea.Cmd) {
	chosen := a.resumePicker.chosen()
	if holdsForReading(chosen) {
		return a, nil
	}
	send, byCap, noDir := chosen, []resumeRow(nil), []resumeRow(nil)
	if len(a.resumePicker.ticked()) > 0 {
		send, byCap, noDir = a.admitted(chosen)
	}
	note := ""
	if left := len(byCap) + len(noDir); left > 0 {
		note = leftOutLine(a.daemon.maxAgents, byCap, noDir)
		a.resumePicker = a.resumePicker.afterSend(send, noDir, note)
	} else {
		a = a.closeResume()
	}
	if len(send) > 0 {
		a = a.clearDraft()
		if len(send) == 1 {
			notice.Report(resumeAsked, "", send[0].label())
		} else {
			notice.Report(resumingN, len(send))
		}
	}
	if note != "" {
		notice.Report("%s", note)
	}
	if len(send) == 0 {
		return a, nil
	}
	ids := make([]string, 0, len(send))
	for _, r := range send {
		ids = append(ids, r.ID)
	}
	return a.awaitingWake(ids...), a.write(resumeFailed, resumeFrames(send)...)
}
