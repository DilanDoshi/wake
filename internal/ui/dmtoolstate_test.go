package ui

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

// A conversation's tool state - the calls it has seen, how each ended, which
// the operator opened - is kept only for the events the conversation keeps, so
// a call whose events were reclaimed stops pinning its input (a Write's whole
// contents, an Agent's prompt).

// toolTurn is one prose message and one call with its result, the call's input
// about n bytes as a Write carries it.
func toolTurn(id string, n int) []core.Event {
	call := core.Event{Kind: core.KindToolUse, Tool: &core.ToolCall{
		ID: id, Name: "Write", Display: "dm.go", Input: map[string]any{"content": strings.Repeat("x", n)},
	}}
	return []core.Event{prose("About to write " + id), call, result(id, "wrote it", false)}
}

// keptToolIDs is the tool ids of the events a conversation holds and of the
// frames its dispatches hold.
func keptToolIDs(d DM) map[string]bool {
	ids := map[string]bool{}
	for _, ev := range d.events.slice(d.events.first(), d.events.len()) {
		if ev.Tool != nil {
			ids[ev.Tool.ID] = true
		}
	}
	for _, sub := range d.subs.frames {
		for _, ev := range sub.slice(sub.first(), sub.len()) {
			if ev.Tool != nil {
				ids[ev.Tool.ID] = true
			}
		}
	}
	return ids
}

// feedToolTurns appends from turn first up to turn upTo.
func feedToolTurns(d DM, first, upTo, n int) DM {
	for i := first; i < upTo; i++ {
		for _, ev := range toolTurn(fmt.Sprintf("t%d", i), n) {
			d = d.Append(ev)
		}
	}
	return d
}

// Fed far past its cap, a conversation's calls and outcomes stay within what it
// holds, at every length: they are not a second history that only grows. The
// audit measured 2.6 KB a tool call, without end, on events flat at 3,100.
func TestToolStateIsBoundedByTheEventsAConversationKeeps(t *testing.T) {
	d := NewDM("s1", "alex").SetSize(80, 30)
	turns := 0
	for _, upTo := range []int{1_500, 3_000, 4_500} {
		d = feedToolTurns(d, turns, upTo, 2<<10)
		turns = upTo
		held := keptToolIDs(d)
		if len(d.calls) > len(held) || len(d.outcomes) > len(held) {
			t.Errorf("after %d turns the conversation keeps %d tool ids but holds %d calls and %d outcomes",
				turns, len(held), len(d.calls), len(d.outcomes))
		}
		for id := range d.calls {
			if !held[id] {
				t.Fatalf("after %d turns call %q is held but none of its events is", turns, id)
			}
		}
	}
	if !d.reclaimed() {
		t.Fatalf("%d events and nothing reclaimed: the test asserts nothing", d.events.len())
	}
}

// The state a kept event draws from is kept: what a pruned conversation draws is
// what one that replayed its kept events from nothing draws, line for line.
func TestAReclaimLeavesEveryKeptCallItsToolState(t *testing.T) {
	d := feedToolTurns(NewDM("s1", "alex").SetSize(80, 30), 0, 1_500, 64)
	if !d.reclaimed() {
		t.Fatalf("%d events and nothing reclaimed: the test asserts nothing", d.events.len())
	}
	kept := d.events.slice(d.events.first(), d.events.len())
	replayed := d
	replayed.calls, replayed.outcomes = nil, nil
	for _, ev := range kept {
		replayed = replayed.observedTool(ev)
	}
	want, got := linesOf(replayed.rewrapped()), linesOf(d.rewrapped())
	if !slices.Equal(want, got) {
		t.Errorf("the conversation draws differently with the state its kept events replay:\nwant %d lines, got %d", len(want), len(got))
	}
	for _, ev := range kept {
		if ev.Kind != core.KindToolResult {
			continue
		}
		if _, settled := d.outcomes[ev.Tool.ID]; !settled {
			t.Fatalf("kept result %q has no outcome", ev.Tool.ID)
		}
		if d.calls[ev.Tool.ID] == nil {
			t.Fatalf("kept result %q has lost its call", ev.Tool.ID)
		}
	}
}

// A subagent's calls live in d.subs, not d.events, and draw from the same maps:
// a reclaim of the conversation's own events must not take them.
func TestAReclaimKeepsAnOpenDispatchsToolState(t *testing.T) {
	d := NewDM("s1", "alex").SetSize(80, 30)
	sub := &core.Subagent{Dispatch: "toolu_d"}
	call := core.Event{Kind: core.KindToolUse, Subagent: sub, Tool: &core.ToolCall{ID: "sub-1", Name: "Read", Display: "main.go"}}
	done := core.Event{Kind: core.KindToolResult, Subagent: sub, Text: "12 lines", Tool: &core.ToolCall{ID: "sub-1", IsError: true}}
	d = d.Append(call).Append(done)
	d = feedToolTurns(d, 0, 1_500, 64)
	if !d.reclaimed() {
		t.Fatalf("%d events and nothing reclaimed: the test asserts nothing", d.events.len())
	}
	if d.calls["sub-1"] == nil {
		t.Errorf("the dispatch's call was pruned with the conversation's events")
	}
	if failed, settled := d.outcomes["sub-1"]; !settled || !failed {
		t.Errorf("the dispatch's outcome is (%v, %v), want settled and failed", failed, settled)
	}
}

// What the operator opened is kept for a call still on screen and let go for one
// that is not, so a click leaves nothing behind past the cap either.
func TestAReclaimLetsGoOfAnOpenedCallItReclaimed(t *testing.T) {
	d := feedToolTurns(NewDM("s1", "alex").SetSize(80, 30), 0, 3, 64)
	d.opened, d.runOpen = map[string]bool{"t0": true}, map[string]bool{"t0": true}
	d = feedToolTurns(d, 3, 1_500, 64)
	d.opened["t1499"] = true // the newest call, still on screen
	d = feedToolTurns(d, 1_500, 1_700, 64)
	if !d.reclaimed() {
		t.Fatalf("%d events and nothing reclaimed: the test asserts nothing", d.events.len())
	}
	if d.opened["t0"] || d.runOpen["t0"] {
		t.Errorf("the reclaimed call t0 is still marked opened (%v) or its run open (%v)", d.opened["t0"], d.runOpen["t0"])
	}
	if !d.opened["t1499"] {
		t.Errorf("the kept call t1499 lost its opened mark")
	}
}

// A copy of the conversation from before a reclaim goes on reading what it held:
// the maps are shared across copies and written in place, so a reclaim builds
// new ones and never deletes from the old.
func TestAReclaimDoesNotTakeToolStateFromAnOlderCopy(t *testing.T) {
	d := feedToolTurns(NewDM("s1", "alex").SetSize(80, 30), 0, 1_500, 64)
	older, was := d, d.events.first()
	oldest := fmt.Sprintf("t%d", was/3+1) // a call the next reclaim cuts
	for i := 1_500; d.events.first() == was; i++ {
		d = feedToolTurns(d, i, i+1, 64)
	}
	if _, ok := older.calls[oldest]; !ok {
		t.Fatalf("the older copy lost call %q: a reclaim wrote through the shared map", oldest)
	}
	if _, ok := d.calls[oldest]; ok {
		t.Fatalf("call %q is still held after the reclaim that cut its events: the test asserts nothing", oldest)
	}
}

// The two paths that drop events that are not a reclaim: an older page that pushes
// the window past its bound lets the newest end go, and a rewind or a reload
// empties the conversation. Both leave no call behind whose events went.
func TestToolStateFollowsAnEvictionAndAReset(t *testing.T) {
	a := readingApp(t, 0, 0, true)
	d := *a.dms["s1"]
	d = feedToolTurns(d, 0, 900, 1<<10) // 2,700 events
	a = a.withDM("s1", d)

	older := make([]core.Event, 0, 900)
	for i := 2_000; i < 2_300; i++ {
		older = append(older, toolTurn(fmt.Sprintf("older%d", i), 1<<10)...)
	}
	for i := range older {
		older[i].MessageID = fmt.Sprintf("older-rec-%d", i)
	}
	got, _ := a.dms["s1"].prepended(older, nil)
	if !got.win.detached {
		t.Fatalf("the window holds %d events: nothing was evicted, so this tests nothing", got.events.count())
	}
	assertToolStateIsKept(t, "after an eviction at the newest end", got)

	a = a.withDM("s1", got).resetDM("s1")
	if n := len(a.dms["s1"].calls); n != 0 {
		t.Errorf("a reset left %d calls of the events it emptied", n)
	}
}

func assertToolStateIsKept(t *testing.T, what string, d DM) {
	t.Helper()
	held := keptToolIDs(d)
	for id := range d.calls {
		if !held[id] {
			t.Errorf("%s: call %q is held but none of its events is", what, id)
			return
		}
	}
	if len(d.outcomes) > len(held) {
		t.Errorf("%s: %d outcomes for %d kept tool ids", what, len(d.outcomes), len(held))
	}
}
