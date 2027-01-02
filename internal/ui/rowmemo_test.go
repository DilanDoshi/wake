package ui

// A roster item is drawn again only when something its drawing reads has changed
// (rowmemo.go). Every test here compares what the sidebar gets (rowLines) with what the
// plain drawing gives (drawnRowLines) after the table has been given a chance to answer
// from an older state, so a key that leaves out an input shows up as a stale row.

import (
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const memoRowWidth = 23

// rows and drawnRowLines are the drawing under the glyph the clock gives now: what the tests of a
// row's words and of the table call, where production hands the glyph down (rowGlyphOf).
func (r Roster) rows(a Agent, subs []Task, width int) []string {
	return r.rowsAt(a, subs, width, r.rowGlyphOf(a, len(subs) > 0))
}

func (r Roster) drawnRowLines(item rosterItem, subs subsOf, width int) []string {
	return r.drawnRowLinesAt(item, subs, width, r.rowGlyphOf(item.agent, len(subsFor(subs, item.agent.ID)) > 0))
}

// The colour profiles a test draws under: true colour, where the hues render apart, and none.
func trueColour()  { lipgloss.SetColorProfile(0) }
func asciiColour() { lipgloss.SetColorProfile(3) }

// emptyMemos gives the draw tables nothing to answer from, until the returned func puts them
// back: a frame drawn between is the plain drawing, and a test that counts what the tables
// answered starts from none.
func emptyMemos() (restore func()) {
	rows, boxes := rowLinesMemo, boxMemo
	rowLinesMemo, boxMemo = newMemoTable[rowLinesKey, []string](rowMemoGeneration), newMemoTable[boxKey, string](boxMemoGeneration)
	return func() { rowLinesMemo, boxMemo = rows, boxes }
}

// rowInputs is everything a drawn item reads that a test can move.
type rowInputs struct {
	r      Roster
	item   rosterItem
	width  int
	at     time.Time // the clock
	colour func()    // sets the colour profile: lipgloss.SetColorProfile takes a termenv.Profile, which these tests need not name
	dark   bool      // the terminal's background
}

// memoBase is a working agent in the backend team's box, first and last of it, with a
// token count, an unread count and a tool: a row that shows every part of the drawing.
func memoBase(name string) rowInputs {
	start := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	a := Agent{ID: "id-" + name, Name: "kit", State: rpc.StateWorking, startedAt: start, watchedStart: true,
		Unread: 2, Tool: "Read", ToolArg: "internal/ui/roster.go", TurnTokens: 1500, teams: "backend", box: 1}
	return rowInputs{
		item:   rosterItem{agent: a, header: "backend", gap: true, footer: true},
		width:  memoRowWidth,
		at:     start.Add(300 * time.Millisecond),
		colour: trueColour, // the hues render apart
		dark:   true,
	}
}

// drawn is the plain drawing and kept the table's answer, under the inputs' own clock and
// colour profile.
func (in rowInputs) drawn(t *testing.T) []string {
	t.Helper()
	in.set(t)
	return in.r.drawnRowLines(in.item, noSubsOf, in.width)
}

func (in rowInputs) kept(t *testing.T) []string {
	t.Helper()
	in.set(t)
	return in.r.rowLines(in.item, noSubsOf, in.width)
}

func (in rowInputs) set(t *testing.T) {
	t.Helper()
	prevClock, prevProfile, prevDark := clock, lipgloss.ColorProfile(), lipgloss.HasDarkBackground()
	t.Cleanup(func() {
		clock = prevClock
		lipgloss.SetColorProfile(prevProfile)
		lipgloss.SetHasDarkBackground(prevDark)
	})
	at := in.at
	clock = func() time.Time { return at }
	in.colour()
	lipgloss.SetHasDarkBackground(in.dark)
}

func TestAnItemsRowsAreDrawnOnceWhileNothingTheyReadChanges(t *testing.T) {
	t.Cleanup(emptyMemos())
	in := memoBase("once")
	hits0, misses0 := rowLinesMemo.stats()
	first, second := in.kept(t), in.kept(t)
	hits, misses := rowLinesMemo.stats()
	if misses-misses0 != 1 || hits-hits0 != 1 {
		t.Fatalf("two draws made %d misses and %d hits, want 1 and 1", misses-misses0, hits-hits0)
	}
	if !slices.Equal(first, second) || !slices.Equal(first, in.drawn(t)) {
		t.Fatalf("the kept rows differ from the plain drawing:\nkept  %q\nplain %q", second, in.drawn(t))
	}
}

// What the table hands out is the caller's to write on: a second draw is not changed by it.
func TestWhatTheTableHandsOutIsNotSharedWithTheNextDraw(t *testing.T) {
	t.Cleanup(emptyMemos())
	in := memoBase("owned")
	drawn := in.kept(t) // the first draw puts its rows in the table
	want := slices.Clone(drawn)
	drawn[0] = "scribbled over"
	answered := in.kept(t) // the second is the table's answer
	if !slices.Equal(answered, want) {
		t.Fatalf("a caller's write on a draw reached the table: %q", answered)
	}
	answered[0] = "scribbled over"
	if got := in.kept(t); !slices.Equal(got, want) {
		t.Fatalf("a caller's write on an answer reached the next draw: %q", got)
	}
}

// Each case moves one thing the drawing reads. It is drawn through the table after the
// base, and must equal the plain drawing: a thing missing from the key returns the base's
// rows. The change must show in the rows, or the case proves nothing.
func TestAnItemsRowsAreDrawnAgainWhenAnythingTheyReadChanges(t *testing.T) {
	cases := []struct {
		name   string
		both   func(*rowInputs) // moved on the base and the changed alike, so the change shows
		change func(*rowInputs)
	}{
		{"its name", nil, func(in *rowInputs) { in.item.agent.Name = "renamed" }},
		{"its unread count", nil, func(in *rowInputs) { in.item.agent.Unread = 9 }},
		{"its tool", nil, func(in *rowInputs) { in.item.agent.Tool = "Edit" }},
		{"its tool's argument alone", nil, func(in *rowInputs) { in.item.agent.ToolArg = "internal/ui/composer.go" }},
		{"its tokens", nil, func(in *rowInputs) { in.item.agent.TurnTokens = 98000 }},
		{"its state", nil, func(in *rowInputs) { in.item.agent.State = rpc.StateIdle }},
		{"its colour", nil, func(in *rowInputs) { in.item.agent.Color = "red" }},
		{"its goal", func(in *rowInputs) { in.item.agent.Tool = "" }, func(in *rowInputs) { in.item.agent.goal.Active = true }},
		{"its loop", func(in *rowInputs) { in.item.agent.Tool = "" }, func(in *rowInputs) { in.item.agent.loop = LoopState{Active: true, SelfPaced: true} }},
		{"its team", func(in *rowInputs) { in.r.channel = "qa" }, func(in *rowInputs) { in.item.agent.teams = "qa" }},
		{"the team header", nil, func(in *rowInputs) { in.item.header = "qa" }},
		{"the gap above it", nil, func(in *rowInputs) { in.item.gap = false }},
		{"the box's closing row", nil, func(in *rowInputs) { in.item.footer = false }},
		{"the cursor on one of its dispatches", func(in *rowInputs) { in.r.Selected, in.r.Box = in.item.agent.ID, "backend" },
			func(in *rowInputs) { in.r.SelectedTask = "d1" }},
		{"the box of its teams it stands in", func(in *rowInputs) { in.item.agent.teams = "backend qa"; in.r.channel = "backend" },
			func(in *rowInputs) { in.item.agent.box = 2 }},
		{"the cursor on it", nil, func(in *rowInputs) { in.r.Selected, in.r.Box = in.item.agent.ID, "backend" }},
		{"the cursor on a copy of it", nil, func(in *rowInputs) { in.r.Selected, in.r.Box = in.item.agent.ID, "other" }},
		{"the picked channel", nil, func(in *rowInputs) { in.r.channel = "backend" }},
		{"the channel header the cursor is on", nil, func(in *rowInputs) { in.r.Header = "backend" }},
		{"the column's width", nil, func(in *rowInputs) { in.width = 31 }},
		{"the agent being in bypass", nil, func(in *rowInputs) {
			in.r = in.r.WithModes(map[string]string{in.item.agent.ID: core.PermissionModeBypass})
		}},
		{"claude retrying its request", nil, func(in *rowInputs) {
			in.r = in.r.WithRetrying(map[string]apiRetry{in.item.agent.ID: {since: in.at}})
		}},
		{"the glyph the clock gives it", nil, func(in *rowInputs) { in.at = in.at.Add(4 * glyphStep) }},
		{"the colour profile", nil, func(in *rowInputs) { in.colour = asciiColour }},
		{"the terminal's background", nil, func(in *rowInputs) { in.dark = false }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			base, changed := memoBase("changes-"+c.name), memoBase("changes-"+c.name)
			if c.both != nil {
				c.both(&base)
				c.both(&changed)
			}
			c.change(&changed)
			if slices.Equal(base.drawn(t), changed.drawn(t)) {
				t.Fatalf("the change is not visible in the rows, so this case proves nothing: %q", base.drawn(t))
			}
			base.kept(t)
			if got, want := changed.kept(t), changed.drawn(t); !slices.Equal(got, want) {
				t.Fatalf("after the base was kept, the changed item drew\n%q\nwant\n%q", got, want)
			}
		})
	}
}

// The retrying set and the cards come to the roster as new pointers at every draw, so a key
// that held them would never hit; what the row reads of them is keyed apart.
func TestARosterHandedNewPointersAtEveryDrawStillAnswersFromTheTable(t *testing.T) {
	t.Cleanup(emptyMemos())
	in := memoBase("pointers")
	in.set(t)
	draw := func() {
		r := in.r.WithRetrying(map[string]apiRetry{"someone-else": {since: in.at}}).WithAsks(Cards{}).WithModes(map[string]string{"someone-else": core.PermissionModeBypass})
		r.rowLines(in.item, noSubsOf, in.width)
	}
	draw()
	hits0, misses0 := rowLinesMemo.stats()
	draw()
	hits, misses := rowLinesMemo.stats()
	if misses != misses0 || hits-hits0 != 1 {
		t.Fatalf("a second draw with fresh pointers made %d misses and %d hits, want 0 and 1", misses-misses0, hits-hits0)
	}
}

// The drawing reads the clock once, for the glyph in the key, so a stored row is the row of
// the glyph it is stored under even when a glyph step falls between two reads.
func TestARowReadsTheClockOnceWhetherTheTableAnswersOrNot(t *testing.T) {
	t.Cleanup(emptyMemos())
	was := verifyMemo
	verifyMemo = false // the check draws a second time on purpose
	t.Cleanup(func() { verifyMemo = was })
	in := memoBase("clock-once")
	in.set(t)
	reads := 0
	at := in.at
	clock = func() time.Time { reads++; at = at.Add(2 * glyphStep); return at }
	for _, draw := range []string{"missing", "answered"} {
		reads = 0
		in.r.rowLines(in.item, noSubsOf, in.width)
		if reads != 1 {
			t.Errorf("a draw the table %s read the clock %d times, want 1", draw, reads)
		}
	}
}

// How long an agent has been quiet moves with every report and is drawn nowhere in its row, so
// a report is no reason to draw the fleet's rows again.
func TestARowIsStillKeptWhenAReportMovesHowLongItHasBeenQuiet(t *testing.T) {
	t.Cleanup(emptyMemos())
	in := memoBase("quiet")
	in.item.agent.State, in.item.agent.Tool = rpc.StateIdle, ""
	in.kept(t)
	hits0, misses0 := rowLinesMemo.stats()
	in.item.agent.QuietMS += 7_000
	in.kept(t)
	hits, misses := rowLinesMemo.stats()
	if misses != misses0 || hits-hits0 != 1 {
		t.Fatalf("a row after its agent's quiet time moved made %d misses and %d hits, want 0 and 1", misses-misses0, hits-hits0)
	}
}

// ...which is why leaving it out of the key is sound: this is the guard. A row that starts to
// draw it turns this red, and QuietMS goes back in the key.
func TestARosterRowDoesNotDrawHowLongAnAgentHasBeenQuiet(t *testing.T) {
	for _, state := range []string{rpc.StateIdle, rpc.StateWorking, rpc.StateSilent, rpc.StateParked, rpc.StateEnded} {
		a, b := memoBase("quiet-guard"), memoBase("quiet-guard")
		a.item.agent.State, b.item.agent.State = state, state
		b.item.agent.QuietMS = 3 * 60 * 60 * 1000
		if got, want := b.drawn(t), a.drawn(t); !slices.Equal(got, want) {
			t.Errorf("%s: the row draws how long the agent has been quiet:\n%q\n%q", state, got, want)
		}
	}
}

// A finished agent's pull request is kept by a pointer that is replaced when the set changes:
// the row of the same agent with only that replaced is the row of the new set.
func TestAnItemsRowsFollowItsPullRequestsWhenOnlyThoseChange(t *testing.T) {
	t.Cleanup(emptyMemos())
	forceColour(t)
	waiting, _ := afterATurnPrinting(t, ownPRVerdict(29, rpc.PRVerdictReview)).Agent("s1")
	other, _ := afterATurnPrinting(t, ownPRVerdict(29, rpc.PRVerdictMerged)).Agent("s1")
	merged := waiting
	merged.prs = other.prs // the only thing that differs
	r := Roster{}
	draw := func(a Agent) []string { return r.rowLines(rosterItem{agent: a}, noSubsOf, memoRowWidth) }
	plain := func(a Agent) []string { return r.drawnRowLines(rosterItem{agent: a}, noSubsOf, memoRowWidth) }
	if slices.Equal(plain(waiting), plain(merged)) {
		t.Fatal("the verdict is not visible in the row, so this proves nothing")
	}
	draw(waiting)
	if got, want := draw(merged), plain(merged); !slices.Equal(got, want) {
		t.Fatalf("after the review row was kept, the merged one drew %q, want %q", got, want)
	}
}

// The pull-request row is news about the turn that just finished: which turn that was is the
// agent's start, and a done agent's glyph does not say it.
func TestAFinishedAgentsPullRequestRowFollowsWhichTurnItWas(t *testing.T) {
	t.Cleanup(emptyMemos())
	forceColour(t)
	a, _ := afterATurnPrinting(t, ownPRVerdict(29, rpc.PRVerdictReview)).Agent("s1")
	later := a
	later.startedAt = a.startedAt.Add(time.Hour) // a turn that began after the PR was first seen
	r := Roster{}
	draw := func(a Agent) []string { return r.rowLines(rosterItem{agent: a}, noSubsOf, memoRowWidth) }
	plain := func(a Agent) []string { return r.drawnRowLines(rosterItem{agent: a}, noSubsOf, memoRowWidth) }
	if slices.Equal(plain(a), plain(later)) {
		t.Fatal("the turn's start is not visible in the row, so this proves nothing")
	}
	draw(a)
	if got, want := draw(later), plain(later); !slices.Equal(got, want) {
		t.Fatalf("after the row of the turn that printed the PR was kept, a later turn drew %q, want %q", got, want)
	}
}

// A finished agent with a dispatch still running is not shown as done: the glyph is read with the
// dispatch counted, which is what the rows that bypass the table rely on.
func TestAFinishedAgentWithARunningDispatchDrawsNoDoneGlyph(t *testing.T) {
	a := Agent{ID: "s1", Name: "kit", State: rpc.StateIdle, doneAt: time.Now()}
	running := []Task{{ID: "t1", Dispatch: "d1", Kind: core.TaskAgent, Name: "scout"}}
	if got := (Roster{}).rows(a, nil, memoRowWidth)[0]; !strings.Contains(got, turnDoneGlyph) {
		t.Fatalf("a finished agent's row %q has no done glyph, so this proves nothing", got)
	}
	if got := (Roster{}).rows(a, running, memoRowWidth)[0]; strings.Contains(got, turnDoneGlyph) {
		t.Fatalf("a finished agent with a running dispatch is drawn as done: %q", got)
	}
}

func TestTheAllRowIsDrawnAgainWhenTheCountMoves(t *testing.T) {
	base := rowInputs{item: rosterItem{all: true}, width: memoRowWidth, at: time.Now(), colour: trueColour}
	base.r.total = 3
	moved := base
	moved.r.total = 4
	base.kept(t)
	if got, want := moved.kept(t), moved.drawn(t); !slices.Equal(got, want) {
		t.Fatalf("the all row after the count moved is %q, want %q", got, want)
	}
}

// The glyph is the one place a roster row reads the clock. A row that reads it anywhere
// else (an elapsed time, a countdown) would go stale under a key that holds only the
// glyph, so this draws every kind of row at clocks from a tick to a day apart and holds
// each to the plain drawing: a new clock() in a row turns it red.
func TestARosterRowReadsTheClockOnlyThroughItsGlyph(t *testing.T) {
	clocks := []time.Duration{0, 50 * time.Millisecond, 120 * time.Millisecond, time.Second, 61 * time.Second,
		time.Hour, 25 * time.Hour}
	states := []string{rpc.StateIdle, rpc.StateWorking, rpc.StateBlocked, rpc.StateSilent, rpc.StateParked, rpc.StateEnded, rpc.StateOrphaned}
	for _, state := range states {
		for _, extra := range []string{"", "a tool", "a goal", "a loop", "a finished turn", "a finished turn with an own PR", "a retry", "in several boxes"} {
			name := fmt.Sprintf("%s %s", state, extra)
			t.Run(name, func(t *testing.T) {
				in := memoBase("clock-" + name)
				in.item.agent.State = state
				switch extra {
				case "a tool":
				case "a goal":
					in.item.agent.Tool, in.item.agent.goal.Active = "", true
				case "a loop":
					in.item.agent.Tool, in.item.agent.loop = "", LoopState{Active: true, NextFire: in.at.Add(time.Hour)}
				case "a finished turn":
					in.item.agent.Tool, in.item.agent.doneAt = "", in.at
				case "a finished turn with an own PR":
					done, _ := afterATurnPrinting(t, ownPRVerdict(29, rpc.PRVerdictReview)).Agent("s1")
					in.item.agent.Tool, in.item.agent.prs = "", done.prs
					in.item.agent.startedAt, in.item.agent.doneAt = done.startedAt, done.doneAt
					in.at = done.doneAt.Add(time.Minute) // the clocks below are measured from this turn
				case "in several boxes":
					in.item.agent.Tool, in.item.agent.teams, in.item.agent.box = "", "backend qa", 2
				case "a retry":
					in.r = in.r.WithRetrying(map[string]apiRetry{in.item.agent.ID: {since: in.at}})
				default:
					in.item.agent.Tool = ""
				}
				start := in.at
				for _, d := range clocks {
					in.at = start.Add(d)
					if got, want := in.kept(t), in.drawn(t); !slices.Equal(got, want) {
						t.Fatalf("at +%v the row is %q, the plain drawing %q: it reads the clock beyond its glyph", d, got, want)
					}
				}
			})
		}
	}
}

// A row with a dispatch under it and a blocked agent's row (its question comes off the
// cards) read more than the key holds, so they are never kept.
func TestARowWithADispatchOrAQuestionIsNeverKept(t *testing.T) {
	t.Cleanup(emptyMemos())
	in := memoBase("never-kept")
	with := func(string) []Task { return []Task{{ID: "t1", Dispatch: "d1", Kind: core.TaskAgent, Name: "scout"}} }
	in.set(t)
	held := rowLinesMemo.held()
	in.r.rowLines(in.item, with, in.width)
	blocked := in
	blocked.item.agent.State = rpc.StateBlocked
	blocked.r.rowLines(blocked.item, noSubsOf, blocked.width)
	if got := rowLinesMemo.held(); got != held {
		t.Fatalf("the table holds %d entries after rows it must not keep, was %d", got, held)
	}
}

// What a key holds by reference is read through the reference, so every one is a decision:
// the roster's two are cleared from the key and drawn from by the caller, and an agent's
// four are copy-on-write sets, replaced when they change and never written in place. A new
// one is neither, until somebody looks.
func TestEveryReferenceAnAgentOrARosterHoldsIsAccountedForByTheRowKey(t *testing.T) {
	refs := func(v any) []string {
		var out []string
		rt := reflect.TypeOf(v)
		for i := range rt.NumField() {
			switch rt.Field(i).Type.Kind() {
			case reflect.Pointer, reflect.Map, reflect.Slice, reflect.Func, reflect.Interface, reflect.Chan:
				out = append(out, rt.Field(i).Name)
			}
		}
		return out
	}
	if got, want := refs(Roster{}), []string{"retrying", "modes", "pinned", "asks"}; !slices.Equal(got, want) {
		t.Errorf("Roster holds references %v, want %v: clear a new one in rowLinesKeyOf or key what it reads", got, want)
	}
	if got, want := refs(Agent{}), []string{"advertised", "subagentTypes", "prs", "cloud"}; !slices.Equal(got, want) {
		t.Errorf("Agent holds references %v, want %v: a new one must be copy-on-write, or the row key must read through it", got, want)
	}
}

// A fleet at the ceiling, half of it working, drawn every tick: after one turn of the
// glyph's cycle the table answers nearly every item, or the memo spends a hash and a
// copy on each for nothing.
func TestAFleetAtTheCeilingIsAnsweredFromTheTableOnceItsGlyphsHaveCycled(t *testing.T) {
	t.Cleanup(emptyMemos())
	items := make([]rowInputs, rpc.MaxAgentsCeiling)
	for i := range items {
		items[i] = memoBase(fmt.Sprintf("fleet-%02d", i))
		if i%2 == 0 {
			items[i].item.agent.State, items[i].item.agent.Tool = rpc.StateIdle, ""
		}
	}
	start := items[0].at
	tick := func(n int) {
		for _, in := range items {
			in.at = start.Add(time.Duration(n) * 50 * time.Millisecond)
			in.kept(t)
		}
	}
	cycle := 2 * len(heartbeatFrames) * int(glyphStep/(50*time.Millisecond)+1)
	for n := range cycle {
		tick(n)
	}
	hits0, misses0 := rowLinesMemo.stats()
	for n := cycle; n < 2*cycle; n++ {
		tick(n)
	}
	hits, misses := rowLinesMemo.stats()
	if hits-hits0+misses-misses0 == 0 {
		t.Fatal("the table was never asked, so there is no rate to read")
	}
	if rate := float64(hits-hits0) / float64(hits-hits0+misses-misses0); rate < 0.95 {
		t.Fatalf("a fleet at the ceiling was answered from the table %.0f%% of the time, want at least 95%%", 100*rate)
	}
}

// A table that held a wrong answer would show it in the first test that drew the item, so
// the suite runs with every hit drawn again and compared (verifyMemo, set in TestMain). This
// proves that check can fail.
func TestAStaleRowIsCaughtWhenTheSuiteChecksEveryHit(t *testing.T) {
	t.Cleanup(emptyMemos())
	if !verifyMemo {
		t.Fatal("the suite does not run with verifyMemo, so no test checks the table")
	}
	in := memoBase("stale")
	in.set(t)
	in.kept(t)
	key := rowLinesKeyOf(in.r, in.item, in.width, in.r.rowGlyphOf(in.item.agent, false))
	rowLinesMemo.put(key, []string{"a row nobody drew"})
	defer func() {
		if recover() == nil {
			t.Fatal("a stale row was handed out without a word")
		}
	}()
	in.kept(t)
}
