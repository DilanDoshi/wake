package ui

// The one ticker in Wake, and the whole of what makes an animated status line
// affordable next to thirty agents.
//
// The first non-negotiable is that Wake is cheap to leave open: no work per
// frame that could be work per change, and no process on a timer. A shimmer is
// work per frame by definition, so the cost is bounded the only two ways left.
//
//   - One ticker for the fleet, never one per agent. Thirty working agents
//     schedule exactly as many wake-ups as one does.
//   - It stops dead. The tick is rescheduled only while some agent is actually
//     working, so an idle Wake - which is most of them, most of the time -
//     schedules nothing at all and costs what it did before this existed.
//
// The animation reads wall-clock elapsed rather than counting ticks, so the
// tick rate decides only how smooth the line looks, never where the sweep is.
// A dropped or late tick loses a frame; it never desynchronises anything.
//
// So a blurred window ticks once per spinner frame (glyphStep; owner's 2027-01-02
// ask, replacing the 1/s of 2026-12-27), on the same one ticker, so the spinner
// moves at its true speed and only the shimmer steps coarser; whatever a message
// brings still draws on arrival.

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// blurredBeatStep is the tick's period while the terminal says the window lacks
// the keyboard, one spinner frame so the asterisk keeps its speed; shimmerStep is
// its period otherwise.
const blurredBeatStep = glyphStep

// heartbeatMsg is one redraw of every working agent's line. gen is the tick's
// generation: a refocus replaces a blurred tick, which then lands stale.
type heartbeatMsg struct{ gen uint64 }

// heartbeatTimer is the seam the tick is scheduled through, for the same
// reason settleTimer is one: a test that hand-delivers the message never runs
// the command, so it cannot see whether the loop stops when the fleet goes
// quiet - which is the only property here worth guarding.
var heartbeatTimer = tea.Tick

// clock is time.Now behind a seam, so a test can hold a turn at a chosen age.
var clock = time.Now

// beat schedules the next redraw, or lets the loop end.
//
// Idempotent while one is already in flight: every status frame calls this, and
// a fleet of thirty announcing themselves would otherwise start thirty
// concurrent tickers that never stop.
func (a App) beat() (App, tea.Cmd) {
	// A compacting session animates the same shimmer while it summarises, though
	// no turn is in flight - so it keeps the ticker alive the way a working one
	// does. Both stop it when they end.
	if a.beating || (!a.fleet.anyWorking() && !a.anyCompacting()) {
		return a, nil
	}
	a.beating = true
	gen, every := a.beatGen, shimmerStep
	if a.windowBlurred {
		every = blurredBeatStep
	}
	return a, heartbeatTimer(every, func(time.Time) tea.Msg { return heartbeatMsg{gen: gen} })
}

// beatRegained starts the fast tick the moment a blurred window has the keyboard
// again, and the blurred one still asleep lands stale. A quiet fleet starts nothing.
func (a App) beatRegained(wasBlurred bool) (App, tea.Cmd) {
	if !wasBlurred || a.windowBlurred {
		return a, nil
	}
	a.beatGen++
	a.beating = false
	return a.beat()
}

// beatArrived is one tick landing: the frame is already drawn by the time this
// runs, so all that is left is deciding whether there is another.
func (a App) beatArrived() (App, tea.Cmd) {
	a.beating = false
	return a.beat()
}

// anyWorking reports whether a single agent has a turn in flight. It is what
// the ticker asks before scheduling, so it must stay a scan of a map rather
// than anything that touches a process.
func (f Fleet) anyWorking() bool {
	for _, a := range f.agents {
		if a.State == rpc.StateWorking {
			return true
		}
	}
	return false
}

// turnAge is how long a turn in state that began at started has been running,
// and 0 for one that is not working. A turn whose start was never stamped - an
// agent already working when this client attached - reads as having just begun
// rather than as having run since the zero time.
func turnAge(state string, started time.Time) time.Duration {
	if state != rpc.StateWorking || started.IsZero() {
		return 0
	}
	return clock().Sub(started)
}

// roomMoreFormat counts the working agents the room's one row does not name.
const roomMoreFormat = metaSep + "+%d more working"

// roomWorkingLine is the same line for a surface that has many agents on it:
// the oldest running turn, named, with the rest as a count.
//
// **One row or none, at every fleet size.** A row per working agent is thirty
// rows taken from the transcript at fleet size, and a block of rows that comes
// and goes changes a pane's height at an arbitrary moment - which is the
// alt-screen failure DM.chrome exists for, where a frame one row taller than
// the pane scrolls the screen away on every draw.
//
// **Every figure on the row belongs to one agent.** A fleet-summed token total
// beside a longest-of-several age would be two agents' numbers in one sentence,
// readable as neither. The oldest turn is the one worth naming - it is the one
// that has been running long enough to wonder about - and the count beside it
// is a plain fact.
//
// It is not the awareness strip's job: the strip counts states and answers
// "should I stop what I am doing", where this answers "how long has it been and
// how much has come back". Same line as the conversation pane's, reached
// through the same function.
//
// A turn claude is retrying against the API (retrying, apiretry.go) says so in
// place of its word: the row is still the oldest turn's, and the fact worth the
// glance is why it has run so long with nothing to show.
func roomWorkingLine(agents []Agent, retrying map[string]apiRetry, width int) string {
	var oldest Agent
	working := 0
	for _, a := range agents {
		if a.State != rpc.StateWorking {
			continue
		}
		working++
		if oldest.ID == "" || a.startedAt.Before(oldest.startedAt) {
			oldest = a
		}
	}
	if working == 0 {
		return ""
	}

	more := ""
	if working > 1 {
		more = fmt.Sprintf(roomMoreFormat, working-1)
	}
	// The name is the room's own addition: a group chat has to say whose turn
	// it is, where a conversation pane names its agent in its own header. The
	// line itself is roomHeartbeatLine's minimal `✻ Sailed for 49s` rather than
	// the DM's fuller form - the room is the glance, so it drops the tokens.
	head := agentPrefix + oldest.Name + " "
	age, room := turnAge(oldest.State, oldest.startedAt), max(width-ansi.StringWidth(head)-ansi.StringWidth(more), 1)
	var body string
	if r, ok := retrying[oldest.ID]; ok {
		body = roomRetryLine(r, age, room)
	} else {
		body = roomHeartbeatLine(roomWorkingWord(oldest.ID, oldest.Doing, oldest.startedAt), age, room)
	}
	return ansi.Truncate(HintStyle.Render(head)+body+HintStyle.Render(more), width, ellipsis)
}

// workingLine is the heartbeat drawn for an agent with a turn in flight, and ""
// for one without.
//
// A function rather than a method on either holder: the conversation pane draws
// this, the room draws it, and the fleet's own record is where the times come
// from - a copy on each would be renderings of the same line free to disagree.
// The word is held for the whole turn by seeding on the turn's start.
//
// tokens is the *turn's* figure rather than the session's, which is what the
// caller passes and what Claude Code's own bar shows. See Agent.TurnTokens.
func workingLine(id, state, doing string, started time.Time, tokens, width int) string {
	if state != rpc.StateWorking {
		return ""
	}
	// The agent's own word for what it is doing, when it has written one. This
	// is claude's activeForm and claude puts it on exactly this line; the pool
	// is the fallback for the ordinary agent that keeps no task list.
	word := doing
	if word == "" {
		word = heartbeatWord(turnSeed(id, started))
	}
	// activeForm is agent-authored and the airlock keeps its newlines (Contained
	// strips only terminal control), but this line is budgeted as exactly one row
	// - a multiline word draws past it and, beside a card, pushes the key line off
	// screen. Flattened here, the way the status bar keeps to one row. See oneRow.
	return heartbeatLine(oneRow(word), turnAge(state, started), tokens, width)
}

// compactingWord is what the compacting line names - Claude Code's own, drawn
// while it summarises a conversation to fit.
const compactingWord = "Compacting conversation"

const (
	// compactBarCells is the indeterminate bar's width, compactBarLit its moving
	// block's, and compactBarStep how long the block spends on one cell.
	compactBarCells = 10
	compactBarLit   = 2
	compactBarStep  = 90 * time.Millisecond

	// compactBarFull is a lit cell, compactBarEmpty the dim track under it.
	compactBarFull  = "▮"
	compactBarEmpty = "▯"
)

// compactBar is the indeterminate sweep: a lit block of compactBarLit cells
// crossing compactBarCells and wrapping, its position read off elapsed so it
// advances on the one shimmer ticker like the glyph and the shimmer do. It is
// motion, never a percentage - the wire has no mid-compaction progress figure to
// fill a determinate bar from, so a filling one would be invented (the
// non-negotiable). Claude Code's own bar computes its percentage inside its
// interactive TUI, off nothing a headless session emits.
func compactBar(elapsed time.Duration) string {
	pos := int(elapsed/compactBarStep) % compactBarCells
	if pos < 0 {
		pos += compactBarCells
	}
	var b strings.Builder
	for i := 0; i < compactBarCells; i++ {
		lit := false
		for k := 0; k < compactBarLit; k++ {
			if (pos+k)%compactBarCells == i {
				lit = true
				break
			}
		}
		if lit {
			b.WriteString(AccentStyle.Render(compactBarFull))
		} else {
			b.WriteString(HintStyle.Render(compactBarEmpty))
		}
	}
	return b.String()
}

// compactingLine is the working line a DM draws while a compaction runs: a
// shimmering `✻ Compacting conversation`, an indeterminate bar, and the elapsed
// time - `✻ Compacting conversation  ▮▮▯▯▯▯▯▯▯▯ · 14s`. "" when nothing is
// compacting.
//
// The bar is indeterminate on purpose (see compactBar). The elapsed timer is
// what the operator watches to gauge how long it has run, since a long
// compaction is otherwise silent. since drives the glyph, the shimmer, the bar
// and the timer - one clock at four rates, so the line cannot say one thing and
// animate another. It is truncated timer-first then bar, so the narrowest pane
// keeps the word that says a compaction is live.
func compactingLine(since time.Time, width int) string {
	if since.IsZero() || width < 1 {
		return ""
	}
	elapsed := clock().Sub(since)
	word := heartbeatGlyph(elapsed) + " " + compactingWord
	line, used := shimmer(word, sweepPos(elapsed, ansi.StringWidth(word)), Accent, AccentShimmer), ansi.StringWidth(word)
	// Word, then bar, then timer - each added whole only if it fits, so a narrow
	// pane drops a clause rather than cutting one and the word (which says a
	// compaction is live) always survives. The timer rides on the bar: the bar is
	// the main signal, so the timer is not kept once the bar has been dropped.
	if bar, timer := "  "+compactBar(elapsed), metaSep+elapsedText(elapsed); used+barWidth <= width {
		line += bar
		if used+barWidth+ansi.StringWidth(timer) <= width {
			line += HintStyle.Render(timer)
		}
	}
	return ansi.Truncate(line, width, ellipsis)
}

// barWidth is the compacting bar's display width: its cells plus the two-space
// gap that sets it off from the word.
const barWidth = 2 + compactBarCells

const (
	// The compaction completion line's parts, joined onto compactedLabel. Every
	// figure is the boundary's own - see core.CompactSummary.
	compactedArrow  = " → "
	compactedTokens = " tokens"
	compactedFreed  = "freed "

	// compactTriggerAuto is the trigger value the line marks with `· auto`. Only
	// "manual" is recorded (compaction.jsonl); "auto" is the expected value for a
	// context-limit compaction but is unverified, so a real word that differs
	// simply does not draw the clause - the safe failure. Record one to confirm.
	compactTriggerAuto = "auto"
)

// compactedSummaryLine is the line a finished /compact leaves in the transcript:
// `✻ Compacted · 50.8k → 4.5k tokens · freed 46.3k · 16s`, static and dim, where
// the animated compactingLine was. Every figure is the boundary's own
// (core.CompactSummary) - nothing here is derived or estimated. `· auto` marks a
// compaction the context limit triggered; a manual one stays quiet, the done
// line's rule for the ordinary case. It follows the transcript's own truncation
// (mutedLine), so a narrow pane keeps the word and drops the tail.
func compactedSummaryLine(s *core.CompactSummary, width int) string {
	line := compactedLabel +
		metaSep + humanTokens(s.PreTokens) + compactedArrow + humanTokens(s.PostTokens) + compactedTokens +
		metaSep + compactedFreed + humanTokens(s.Dropped) +
		metaSep + elapsedText(time.Duration(s.DurationMs)*time.Millisecond)
	if s.Trigger == compactTriggerAuto {
		line += metaSep + compactTriggerAuto
	}
	return mutedLine(line, width)
}

const (
	// doneGlyph opens the done line: the settled asterisk, static, because the
	// turn is over and nothing about it is animating.
	doneGlyph = "✻"

	// doneClock is how the done time is written - Claude Code's own "6:48 PM".
	doneClock = "3:04 PM"

	// doneFor is what sits between the word and the elapsed clause.
	doneFor = " for "

	// doneMeta heads the done time, the working line's own separator.
	doneMeta = metaSep + "done "
)

// doneLine is the line a DM shows once a turn has finished: `✻ Cooked for 1m 59s
// · done 6:48 PM`, dim and static. "" when nothing has finished (doneAt zero).
//
// The word is held for the finished turn by seeding on its start, the way the
// working word is - so it does not change while the line stands. The elapsed
// clause is kept and the done-time dropped when the width is tight, which is
// boundedShimmerLine's rule without the shimmer: the turn is not alive, so
// nothing here pulses, and the whole line recedes as chrome about a past turn.
func doneLine(id string, started, doneAt time.Time, dur time.Duration, width int) string {
	if doneAt.IsZero() || width < 1 {
		return ""
	}
	head := doneGlyph + " " + doneWord(turnSeed(id, started)) + doneFor + elapsedText(dur)
	meta := doneMeta + doneAt.Format(doneClock)
	head = ansi.Truncate(head, width, ellipsis)
	if width-ansi.StringWidth(head) < ansi.StringWidth(meta) {
		meta = ""
	}
	return HintStyle.Render(head + meta)
}

const (
	// loopWaitWord heads the waiting line: the idle agent is still looping, so it
	// reads "Looping" rather than the generic done word it replaces.
	loopWaitWord = "Looping"

	// loopWaitDone follows the iteration count on the waiting line.
	loopWaitDone = " done"

	// loopNextMeta heads the next-fire time, the done line's own separator.
	loopNextMeta = metaSep + "next "

	// loopWorkClause marks a working turn as one iteration of a self-paced loop.
	// Presence only, no number: iter counts completed iterations, so a count here
	// would be one behind the turn on screen.
	loopWorkClause = metaSep + loopGlyph + " looping"
)

// loopWaitLine is the line a DM draws while an active /loop waits between
// iterations - `✻ Looping · iter 4 done · next 6:48 PM` - dim and static, in the
// row the done line it replaces would take. "" for no loop.
//
// The next-fire is a wall-clock time rather than a live-ticking countdown, the
// way the done line writes its done time: a countdown would need the one ticker
// running through an idle wait, which the cheap-to-leave-open non-negotiable
// forbids. A fixed loop names its cadence instead - a cron-fire carries no wire
// marker to count an iteration or a next fire from.
func loopWaitLine(l LoopState, width int) string {
	if !l.Active || width < 1 {
		return ""
	}
	head := doneGlyph + " " + loopWaitWord
	switch {
	case l.SelfPaced:
		if l.Iter > 0 {
			head += metaSep + "iter " + strconv.Itoa(l.Iter) + loopWaitDone
		}
	case loopCadence(l.Cron) != "":
		head += metaSep + loopCadence(l.Cron)
	}
	// Only a fire still in the future is drawn: a self-paced loop that ended
	// silently (the model stopped rescheduling) leaves its last next-fire behind,
	// and asserting a specific time that has already passed reads as a fire that is
	// coming when none is. Once it elapses the clause drops to a bare "Looping".
	meta := ""
	if l.NextFire.After(clock()) {
		meta = loopNextMeta + l.NextFire.Format(doneClock)
	}
	head = ansi.Truncate(head, width, ellipsis)
	if width-ansi.StringWidth(head) < ansi.StringWidth(meta) {
		meta = ""
	}
	return HintStyle.Render(head + meta)
}

// loopWorkingClause is the ` · ↻ looping` suffix a working line takes while the
// turn is one iteration of a self-paced loop, and "" otherwise.
func loopWorkingClause(l LoopState) string {
	if l.Active && l.SelfPaced {
		return loopWorkClause
	}
	return ""
}
