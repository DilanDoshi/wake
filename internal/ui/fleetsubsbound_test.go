package ui

// What a session's subagents' frames cost a window: freed with the session's
// rows, and held to subRetentionEvents under one rule however long the feed.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// The budget is a conversation's re-wrap budget: a dispatch's pane re-wraps its
// frames as a conversation's pane re-wraps its events, and a session's dispatches
// together keep what one conversation keeps. The number follows its basis.
func TestTheSubagentBudgetIsAConversationsReWrapBudget(t *testing.T) {
	if subRetentionEvents != dmRetentionEvents {
		t.Errorf("subRetentionEvents = %d, want dmRetentionEvents (%d): a dispatch's pane re-wraps as a conversation's does",
			subRetentionEvents, dmRetentionEvents)
	}
}

// feedFrames folds n numbered frames of one dispatch into f.
func feedFrames(f Fleet, session, dispatch string, from, n int) Fleet {
	for i := from; i < from+n; i++ {
		f, _ = f.Observe(spoke(dispatch, fmt.Sprintf("%s frame %d", dispatch, i)), session)
	}
	return f
}

// held is how many of a session's forwarded frames the fleet holds, whatever
// dispatch they belong to.
func held(f Fleet, session string) int {
	n := 0
	for _, frames := range f.subs[session].frames {
		n += frames.count()
	}
	return n
}

// The rows go with the session's park or end, and its /quit: nothing can open
// a dispatch of theirs, and a woken session starts none of them again.
func TestAParkedOrEndedSessionDropsItsDispatchFrames(t *testing.T) {
	for _, state := range []string{rpc.StateParked, rpc.StateEnded} {
		t.Run(state, func(t *testing.T) {
			f := NewFleet()
			f, _ = f.Observe(started("a1", subDispatch, "Auditing", "code-reviewer", core.TaskAgent), "sess-1")
			f = feedFrames(f, "sess-1", subDispatch, 0, 3)
			f = feedFrames(f, "sess-2", subDispatch, 0, 3)

			f = f.WithStatus(&rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
				{ID: "sess-1", State: state}, {ID: "sess-2", State: rpc.StateWorking},
			}})

			if got := f.SubBacklog("sess-1", subDispatch); got != nil {
				t.Errorf("a %s session keeps %d dispatch frames", state, len(got))
			}
			if got := f.SubBacklog("sess-2", subDispatch); len(got) != 3 {
				t.Errorf("a working session holds %d frames, want its 3 untouched", len(got))
			}
		})
	}
}

func TestAQuitSessionDropsItsDispatchFrames(t *testing.T) {
	f := NewFleet()
	f = feedFrames(f, "sess-1", subDispatch, 0, 3)
	f = feedFrames(f, "sess-2", subDispatch, 0, 3)

	f = f.drop(map[string]struct{}{"sess-1": {}})

	if got := f.SubBacklog("sess-1", subDispatch); got != nil {
		t.Errorf("a quit session keeps %d dispatch frames", len(got))
	}
	if got := f.SubBacklog("sess-2", subDispatch); len(got) != 3 {
		t.Errorf("another session holds %d frames, want its 3 untouched", len(got))
	}
}

// A dispatch that goes on speaking keeps its newest subRetentionEvents, within a
// chunk, and what is kept is the newest.
func TestADispatchKeepsItsNewestFramesAndNoMore(t *testing.T) {
	f := NewFleet()
	f, _ = f.Observe(started("a1", subDispatch, "Auditing", "code-reviewer", core.TaskAgent), "sess-1")
	const fed = 3*subRetentionEvents + 17
	f = feedFrames(f, "sess-1", subDispatch, 0, fed)

	got := f.SubBacklog("sess-1", subDispatch)
	if n := len(got); n < subRetentionEvents || n >= subRetentionEvents+chunkSize {
		t.Fatalf("a running dispatch holds %d of %d frames, want %d to %d", n, fed, subRetentionEvents, subRetentionEvents+chunkSize-1)
	}
	if last := got[len(got)-1].Text; !strings.HasSuffix(last, fmt.Sprintf("frame %d", fed-1)) {
		t.Errorf("the newest frame kept is %q, want frame %d", last, fed-1)
	}
	if first := got[0].Text; strings.HasSuffix(first, "frame 0") {
		t.Errorf("the oldest frame is still held")
	}
}

// A long-lived dispatcher is held to the budget: its finished dispatches go
// oldest first, what is running stays whole, and the newest finished one stays.
// Fed as the audit fed it, a dispatch after a dispatch, none with a row to say
// it is running.
func TestASessionsDispatchesTogetherKeepTheBudget(t *testing.T) {
	const per = subRetentionEvents / 5
	f := NewFleet()
	f, _ = f.Observe(started("run", "toolu_running", "Still going", "general-purpose", core.TaskAgent), "sess-1")
	f = feedFrames(f, "sess-1", "toolu_running", 0, 10)
	for i := range 40 {
		d := fmt.Sprintf("toolu_%d", i)
		f, _ = f.Observe(started(fmt.Sprintf("a%d", i), d, "Reading", "general-purpose", core.TaskAgent), "sess-1")
		f = feedFrames(f, "sess-1", d, 0, per)
		f, _ = f.Observe(ended(fmt.Sprintf("a%d", i), core.TaskDone), "sess-1")
		if n := held(f, "sess-1"); n >= subRetentionEvents+chunkSize+10 {
			t.Fatalf("after %d dispatches the session holds %d frames, want under %d plus a running dispatch's 10",
				i+1, n, subRetentionEvents+chunkSize)
		}
	}
	if got := f.SubBacklog("sess-1", "toolu_running"); len(got) != 10 {
		t.Errorf("the running dispatch holds %d frames, want its 10 whole", len(got))
	}
	if got := f.SubBacklog("sess-1", "toolu_39"); len(got) != per {
		t.Errorf("the newest finished dispatch holds %d frames, want its %d", len(got), per)
	}
	if got := f.SubBacklog("sess-1", "toolu_0"); got != nil {
		t.Errorf("the oldest finished dispatch still holds %d frames", len(got))
	}
}

// The audit's own probe: 1,600 dispatches of 60 forwarded frames, none with a
// row. Not a gate, so it asserts a bound, not a heap.
func TestADispatchWithNoRowIsHeldToTheBudgetToo(t *testing.T) {
	f := NewFleet()
	for i := range 1_600 {
		f = feedFrames(f, "sess-1", fmt.Sprintf("toolu_%d", i), 0, 60)
	}
	if n := held(f, "sess-1"); n >= subRetentionEvents+chunkSize+60 {
		t.Errorf("1,600 dispatches left %d frames held, want under %d", n, subRetentionEvents+chunkSize+60)
	}
}

// A dispatch evicted from the window's memory still opens: the pane asks for
// claude's own file as it does for a running one, and draws its tail. Without
// it, the pane of an old finished dispatch the cursor is still on would be empty.
func TestAnEvictedFinishedDispatchOpensFromItsFile(t *testing.T) {
	a := lateAttached(t)
	for i := range 20 {
		a = a.applyFrame(taskFrame("s1", spoke("toolu_1", fmt.Sprintf("first dispatch %d", i))))
	}
	a = a.applyFrame(taskFrame("s1", ended("a1", core.TaskDone)))
	a = a.applyFrame(taskFrame("s1", started("a2", "toolu_2", "Grep the tree", "general-purpose", core.TaskAgent)))
	for i := range 2 * subRetentionEvents {
		a = a.applyFrame(taskFrame("s1", spoke("toolu_2", fmt.Sprintf("second dispatch %d", i))))
	}
	a = a.applyFrame(taskFrame("s1", ended("a2", core.TaskDone)))
	if got := a.fleet.SubBacklog("s1", "toolu_1"); got != nil {
		t.Fatalf("the first dispatch is still held (%d frames): the test asserts nothing", len(got))
	}

	a, frames := opened(t, a) // the cursor is still on the dispatch that finished
	asks := subagentAsks(frames)
	if len(asks) != 1 || asks[0].Workflow == nil || asks[0].Workflow.Agent != "a1" {
		t.Fatalf("opening a finished dispatch wrote %+v, want one FrameSubagent for a1", frames)
	}
	if got := viewedBy(t, a, "s1"); got != "toolu_1" {
		t.Fatalf("the pane is viewing %q, want the dispatch that was opened", got)
	}

	a = subagentReply(a, "a1", diskEvents("from the file: the tail"))
	d := paneOf(t, a)
	assertShows(t, d, d.width, d.height, "from the file: the tail")
}

// Over its budget on what is running, a session still keeps the dispatch that is
// speaking: a rule that let go of it as it arrived would keep a pane on it empty.
func TestTheDispatchThatJustSpokeIsNeverTheOneLetGo(t *testing.T) {
	f := NewFleet()
	f, _ = f.Observe(started("run", "toolu_running", "Still going", "general-purpose", core.TaskAgent), "sess-1")
	f = feedFrames(f, "sess-1", "toolu_running", 0, subRetentionEvents)
	f = feedFrames(f, "sess-1", "toolu_new", 0, 2*chunkSize)

	if got := f.SubBacklog("sess-1", "toolu_new"); len(got) != 2*chunkSize {
		t.Errorf("the dispatch that just spoke holds %d frames, want its %d", len(got), 2*chunkSize)
	}
	if got := f.SubBacklog("sess-1", "toolu_running"); len(got) != subRetentionEvents {
		t.Errorf("the running dispatch holds %d frames, want its %d", len(got), subRetentionEvents)
	}
}

// Over budget, the oldest dispatches go and only until what is left fits: the
// newest ones stay in memory, and the budget is not a license to drop them all.
func TestASessionKeepsTheNewestDispatchesThatFitItsBudget(t *testing.T) {
	const per = 700 // five of them pass the budget by 500, and one oldest brings it under
	f := NewFleet()
	for i := range 5 {
		f = feedFrames(f, "sess-1", fmt.Sprintf("toolu_%d", i), 0, per)
	}
	if got := f.SubBacklog("sess-1", "toolu_0"); got != nil {
		t.Errorf("the oldest dispatch still holds %d frames over the budget", len(got))
	}
	for i := 1; i < 5; i++ {
		if got := f.SubBacklog("sess-1", fmt.Sprintf("toolu_%d", i)); len(got) != per {
			t.Errorf("dispatch %d holds %d frames, want its %d: it fits the budget", i, len(got), per)
		}
	}
}

// A finished dispatch the window still holds is not asked for: a file read is
// decoded again and may hold more events than the live frames did, so reading it
// would trade a whole pane for the tail of its file.
func TestAFinishedDispatchHeldWholeIsNotAskedFor(t *testing.T) {
	a := lateAttached(t)
	for i := range 20 {
		a = a.applyFrame(taskFrame("s1", spoke("toolu_1", fmt.Sprintf("said %d", i))))
	}
	a = a.applyFrame(taskFrame("s1", ended("a1", core.TaskDone)))

	_, frames := opened(t, a)

	if asks := subagentAsks(frames); len(asks) != 0 {
		t.Errorf("opening a finished dispatch held whole wrote %+v, want no FrameSubagent", asks)
	}
}
