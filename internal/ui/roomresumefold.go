package ui

// The room folds an agent's repeated "↻ resumed" lines into one with a count
// (decisions.md, 2026-11-18). The daemon sends a real `continue` per account flip and
// the limit stops the agent again, so only the room's drawing folds: a resume of an
// agent whose run is open is not a line at all, and the run's first line is redrawn in
// place as `↻ name resumed after the usage limit ×N`.
//
// A run ends at any other line of the agent's thread (focusAdmits), so an answered
// resume is followed by a new line. Not ending it: the next resume of the same kind,
// and a turn-end marker the API failed (the first stays drawn, the rest fold); a
// marker it did not fail ends the run and stays. The count is Room.counts by the
// head's id because roomLine takes no field: room_retention_test.go budgets its
// copies. One pure step, run per change by appendLine and over a restore by foldHist.

import (
	"fmt"
	"maps"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
)

// resumeCountFormat is the count a folded line ends in; it is drawn last so a
// narrow pane cuts the words and keeps the figure, which is the news.
const resumeCountFormat = " ×%d"

// noticeFailedTurn is the room's stamp on a turn-end marker whose turn the API
// failed, read off the fleet's per-agent bit (turnoutcome.go) as the line is
// appended. UI-only, like noticeTakenBack.
const noticeFailedTurn core.Notice = "failed_turn"

// resumeRun is one agent's open run: the said index of the line that draws it,
// which cause its resumes have and whether a failed turn's marker is already drawn
// under it.
type resumeRun struct {
	head   int
	cause  resumeCause
	marked bool
}

// resumeRuns is every open run by agent id. Copied on write, like the Room that
// holds it.
type resumeRuns map[string]resumeRun

type resumeAction int

const (
	resumeNothing  resumeAction = iota // the line is drawn as any other
	resumeHeads                        // a resume that opens a run
	resumeFolds                        // a resume that joins one: the head counts it
	resumeSwallows                     // a failed turn's marker the run already drew
)

// resumeStep is what one line did to the runs: the action, for a fold the said
// index of the head that now stands for it, and for a failed turn's marker - drawn
// or swallowed - that the head's resume did not take (stops).
type resumeStep struct {
	action resumeAction
	head   int
	stops  bool
}

// hides reports a line that is not drawn because a counted line stands for it.
func (s resumeStep) hides() bool { return s.action == resumeFolds || s.action == resumeSwallows }

func isResume(ev core.Event) bool {
	return ev.Kind == core.KindUserText && ev.Notice == core.NoticeAutoResumed
}

func failedMarker(ev core.Event) bool {
	return ev.Kind == core.KindTurnEnd && ev.Notice == noticeFailedTurn
}

// withFailedStamp is l with its marker stamped if its turn failed.
func withFailedStamp(l roomLine) roomLine {
	if l.ev.Kind == core.KindTurnEnd && l.by.failed {
		l.ev.Notice = noticeFailedTurn
	}
	return l
}

// step is the whole rule: what l, which would sit at index at of a history whose
// oldest line is first, does to the open runs. A head older than first has been
// reclaimed and cannot be folded into.
func (s resumeRuns) step(l roomLine, at, first int) (resumeRuns, resumeStep) {
	id := l.ev.SessionID
	switch run, open := s[id]; {
	case isResume(l.ev):
		cause := resumeCauseOf(l.ev.MessageID)
		if open && run.head >= first && run.cause == cause {
			return s, resumeStep{action: resumeFolds, head: run.head}
		}
		return s.with(id, resumeRun{head: at, cause: cause}), resumeStep{action: resumeHeads}
	case failedMarker(l.ev) && open && run.head >= first:
		if run.marked {
			return s, resumeStep{action: resumeSwallows, head: run.head, stops: true}
		}
		run.marked = true
		return s.with(id, run), resumeStep{head: run.head, stops: true}
	case failedMarker(l.ev):
		return s, resumeStep{}
	default:
		return s.endedBy(l), resumeStep{}
	}
}

// with is s holding run for id.
func (s resumeRuns) with(id string, run resumeRun) resumeRuns {
	next := maps.Clone(s)
	if next == nil {
		next = resumeRuns{}
	}
	next[id] = run
	return next
}

// endedBy is s without the runs of every thread l belongs to - the agent's own
// line, a message to it, a broadcast - and s itself when it ends none.
func (s resumeRuns) endedBy(l roomLine) resumeRuns {
	var ended []string
	for id := range s {
		if focusAdmits(l, id) {
			ended = append(ended, id)
		}
	}
	if len(ended) == 0 {
		return s
	}
	next := maps.Clone(s)
	for _, id := range ended {
		delete(next, id)
	}
	return next
}

// foldHist folds a restored history: the lines a run's later resumes and
// swallowed markers stand for are dropped, in place - the slice is the caller's
// own copy, as renderAll writes rows into one - and the heads' counts are
// returned by line id. What Room.appendLine would have made of them one by one.
func foldHist(lines []roomLine) ([]roomLine, map[uint64]int) {
	var runs resumeRuns
	var counts map[uint64]int
	kept := lines[:0]
	for _, l := range lines {
		var st resumeStep
		runs, st = runs.step(l, len(kept), 0)
		switch st.action {
		case resumeFolds:
			id := kept[st.head].id
			if counts == nil {
				counts = map[uint64]int{}
			}
			counts[id] = max(counts[id], 1) + 1
		case resumeSwallows:
		default:
			kept = append(kept, l)
		}
	}
	return kept, counts
}

// openRuns is the runs still open after lines, the first of which sits at index
// at0 of its history: what the live part of a merged history goes on folding into.
func openRuns(lines []roomLine, at0 int) resumeRuns {
	var runs resumeRuns
	for i, l := range lines {
		runs, _ = runs.step(l, at0+i, at0)
	}
	return runs
}

// withCount is counts holding n for id, copied on write.
func withCount(counts map[uint64]int, id uint64, n int) map[uint64]int {
	next := maps.Clone(counts)
	if next == nil {
		next = map[uint64]int{}
	}
	next[id] = n
	return next
}

// unionCounts is a and b together, nil when both are empty.
func unionCounts(a, b map[uint64]int) map[uint64]int {
	if len(a)+len(b) == 0 {
		return nil
	}
	out := maps.Clone(a)
	if out == nil {
		out = make(map[uint64]int, len(b))
	}
	maps.Copy(out, b)
	return out
}

// drawn is the block for one line: roomBlock's, except a resume that stands for
// several or is being told, which draws once with the count.
func (r Room) drawn(l roomLine, expanded bool) block {
	note, told := r.notes[l.id]
	return r.drawnAs(l, note, told, expanded)
}

// drawnAs is drawn with the way a resume's line is told given, for the head about
// to be appended, which has no id yet to look it up by.
func (r Room) drawnAs(l roomLine, note resumeNote, told, expanded bool) block {
	if n := r.counts[l.id]; n > 1 || told {
		return block{text: repeatedResume(l.ev, l.by, max(n, 1), note, r.blockWidth())}
	}
	ev := l.ev
	if r.foldOff {
		ev.RelaysOthers = false // drawn whole, never opened: the mark is for a fold the reader opened
	}
	return r.stamped(renderRoomBlock(ev, l.by, l.recipient, r.blockWidth(), expanded || r.foldOff), l)
}

// repeatedResume is the resume line as it is told, with its count after the
// first, cut to width from the words so the count stays.
func repeatedResume(ev core.Event, a Agent, n int, note resumeNote, width int) string {
	count := ""
	if n > 1 {
		count = fmt.Sprintf(resumeCountFormat, n)
	}
	words := ansi.Truncate(resumeWords(ev, a, note), max(width-ansi.StringWidth(count), 0), ellipsis)
	return mutedLine(words+count, width)
}

// folded is the room after a line the runs folded away: it is not appended, so
// nothing is spent but the runs, and a fold redraws its head.
func (r Room) folded(runs resumeRuns, st resumeStep, ev core.Event) Room {
	r.lineMoves, r.runs = nil, runs
	switch {
	case st.action == resumeFolds:
		r = r.countedHead(st.head, ev)
	case st.stops:
		r = r.toldAt(st.head, resumeStopped, 0, resumeTrying)
	}
	return r
}

// countedHead counts one more resume on the run's head line and redraws its row,
// told as under way when the daemon has just written it. A try the daemon writes
// onto a line still being told - one that failed, or is not yet answered - is the
// same resume again and is not counted: the line says how it went. The row is the
// one it already had - a resume is one muted line however wide the pane - so
// nothing below it moves and no reader's place needs translating.
func (r Room) countedHead(idx int, ev core.Event) Room {
	head := r.said.at(idx)
	if _, told := r.notes[head.id]; !ev.Resuming || !told {
		r.counts = withCount(r.counts, head.id, max(r.counts[head.id], 1)+1)
	}
	if ev.Resuming {
		r.notes = withNote(r.notes, head.id, resumeNote{agent: ev.SessionID, state: resumeTrying})
	}
	if head.rows == 0 { // a focus hides it; the count waits for it to be shown
		return r
	}
	r.tr = r.tr.rewritten(r.lastRowOf(idx), r.blockWidth(), r.drawn(head, false).text)
	return r
}

// lastRowOf is the absolute transcript row of the last row of the line at said
// index idx, counted back from the end: a head is almost always near it.
func (r Room) lastRowOf(idx int) int {
	at := r.tr.lines.len() - 1
	for i := idx + 1; i < r.said.len(); i++ {
		at -= r.said.at(i).rows
	}
	return at
}
