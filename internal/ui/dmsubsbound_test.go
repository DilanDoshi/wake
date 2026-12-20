package ui

// A conversation's own copy of its dispatches' frames is held to the same rule
// as the fleet's (subretention.go), and what it lets go of takes its tool state
// with it.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

// forwardedTurn is a dispatch's call and its result, as the daemon forwards
// them, the call's input about n bytes.
func forwardedTurn(dispatch, id string, n int) []core.Event {
	sub := &core.Subagent{Dispatch: dispatch}
	return []core.Event{
		{Kind: core.KindToolUse, Subagent: sub, Tool: &core.ToolCall{
			ID: id, Name: "Read", Display: "dm.go", Input: map[string]any{"content": fmt.Sprintf("%0*d", n, 0)}}},
		{Kind: core.KindToolResult, Subagent: sub, Text: "12 lines", Tool: &core.ToolCall{ID: id}},
	}
}

func dispatchFrames(d DM, dispatch string) int { return d.subs.frames[dispatch].count() }

func TestAConversationKeepsADispatchsNewestFramesAndNoMore(t *testing.T) {
	d := conversation(t)
	const fed = 3*subRetentionEvents + 17
	for i := range fed {
		d = d.Append(spoke(subDispatch, fmt.Sprintf("frame %d", i)))
	}
	if n := dispatchFrames(d, subDispatch); n < subRetentionEvents || n >= subRetentionEvents+chunkSize {
		t.Errorf("the conversation holds %d of %d frames of one dispatch, want %d to %d",
			n, fed, subRetentionEvents, subRetentionEvents+chunkSize-1)
	}
	if got := d.subs.frames[subDispatch]; got.len() != fed {
		t.Errorf("the dispatch's frames end at %d, want %d: what is kept is the newest", got.len(), fed)
	}
}

// The dispatch a pane draws is never let go of for its age; the same dispatch
// off screen is the oldest and goes first.
func TestTheDispatchOnScreenIsKeptWholeWhateverItsAge(t *testing.T) {
	const old, per = 100, 500
	for _, viewed := range []bool{true, false} {
		t.Run(fmt.Sprintf("viewed=%v", viewed), func(t *testing.T) {
			d := conversation(t)
			for i := range old {
				d = d.Append(spoke("toolu_old", fmt.Sprintf("old %d", i)))
			}
			if viewed {
				d = d.Viewing("toolu_old")
			}
			for i := range 12 {
				for j := range per {
					d = d.Append(spoke(fmt.Sprintf("toolu_%d", i), fmt.Sprintf("later %d.%d", i, j)))
				}
			}
			want := 0
			if viewed {
				want = old
			}
			if got := dispatchFrames(d, "toolu_old"); got != want {
				t.Errorf("the old dispatch holds %d frames with viewed=%v, want %d", got, viewed, want)
			}
			if n := d.subs.total; n >= subRetentionEvents+chunkSize+old {
				t.Errorf("the conversation holds %d frames, want under the budget %d plus the dispatch on screen", n, subRetentionEvents+chunkSize)
			}
		})
	}
}

// A session that mostly dispatches reclaims little of its own conversation, so
// the tool state its dispatches' frames left would only grow without this.
func TestTheToolStateOfAShedDispatchFrameIsShedWithIt(t *testing.T) {
	d := conversation(t)
	for i := range 3 * subRetentionEvents / 2 {
		for _, ev := range forwardedTurn(subDispatch, fmt.Sprintf("sub-%d", i), 1<<10) {
			d = d.Append(ev)
		}
	}
	held := keptToolIDs(d)
	if len(d.calls) > len(held) || len(d.outcomes) > len(held) {
		t.Errorf("the conversation holds %d frames' tool ids but %d calls and %d outcomes", len(held), len(d.calls), len(d.outcomes))
	}
	if len(held) == 0 || len(held) >= 3*subRetentionEvents/2 {
		t.Fatalf("%d tool ids held: the test asserts nothing", len(held))
	}
}

// A dispatch's frames that the log trimmed are no longer held, but a read from
// claude's own file longer than what is held still replaces them: the comparison
// is with what is kept, not with how many frames ever arrived.
func TestAFileReadLongerThanWhatIsKeptReplacesIt(t *testing.T) {
	d := conversation(t)
	for i := range 3 * subRetentionEvents {
		d = d.Append(spoke(subDispatch, fmt.Sprintf("frame %d", i)))
	}
	kept := dispatchFrames(d, subDispatch)
	if kept >= d.subs.frames[subDispatch].len() {
		t.Fatalf("nothing was trimmed (%d of %d): the test asserts nothing", kept, d.subs.frames[subDispatch].len())
	}
	read := make([]core.Event, kept+50)
	for i := range read {
		read[i] = spoke(subDispatch, fmt.Sprintf("read %d", i))
	}

	d = d.withSubBacklog(subDispatch, read)

	if got := dispatchFrames(d, subDispatch); got != len(read) {
		t.Errorf("the dispatch holds %d frames after a read of %d, want the read", got, len(read))
	}
}

// The same through the pane's own open: the daemon's answer is compared with what
// is kept, so a read longer than the trimmed frames the pane holds is drawn.
func TestACappedPaneTakesALongerReadOffDisk(t *testing.T) {
	a := lateAttached(t)
	for i := range 3 * subRetentionEvents {
		a = a.applyFrame(taskFrame("s1", spoke("toolu_1", fmt.Sprintf("frame %d", i))))
	}
	a, _ = opened(t, a)
	kept := dispatchFrames(paneOf(t, a), "toolu_1")
	if kept >= paneOf(t, a).subs.frames["toolu_1"].len() {
		t.Fatalf("nothing was trimmed (%d held): the test asserts nothing", kept)
	}
	texts := make([]string, kept+50)
	for i := range texts {
		texts[i] = fmt.Sprintf("from the file %d", i)
	}

	a = subagentReply(a, "a1", diskEvents(texts...))

	if got := dispatchFrames(paneOf(t, a), "toolu_1"); got != len(texts) {
		t.Errorf("the pane holds %d frames after a read of %d, want the read", got, len(texts))
	}
}

// A dispatch the session's budget lets go of whole takes its tool state with it,
// though none of its frames was trimmed one by one.
func TestTheToolStateOfAnEvictedDispatchIsShedWithIt(t *testing.T) {
	d := conversation(t)
	for i := range 100 {
		for _, ev := range forwardedTurn("toolu_old", fmt.Sprintf("old-%d", i), 64) {
			d = d.Append(ev)
		}
	}
	const newTurns = subRetentionEvents/2 + 50 // frames: under a trim of its own, over the budget with the old
	for i := range newTurns {
		for _, ev := range forwardedTurn("toolu_new", fmt.Sprintf("new-%d", i), 64) {
			d = d.Append(ev)
		}
	}
	if dispatchFrames(d, "toolu_old") != 0 || dispatchFrames(d, "toolu_new") != 2*newTurns {
		t.Fatalf("the old dispatch holds %d and the new %d, want 0 and %d: the test asserts nothing",
			dispatchFrames(d, "toolu_old"), dispatchFrames(d, "toolu_new"), 2*newTurns)
	}
	if _, ok := d.calls["old-0"]; ok {
		t.Errorf("the evicted dispatch's call is still held")
	}
	if d.calls["new-0"] == nil {
		t.Errorf("the kept dispatch lost its call")
	}
}

// The pane lays out what is kept: sized by the frames it holds, not by how many
// the dispatch ever sent, which only grows.
func TestAPaneOnATrimmedDispatchIsSizedByWhatIsKept(t *testing.T) {
	d := conversation(t)
	for i := range 3*subRetentionEvents + 17 {
		d = d.Append(spoke(subDispatch, fmt.Sprintf("frame %d", i)))
	}
	d = d.Viewing(subDispatch)

	kept, laid := dispatchFrames(d, subDispatch), d.renderForwarded()

	if cap(laid) > kept {
		t.Errorf("the pane reserves %d blocks for %d frames kept of %d sent", cap(laid), kept, d.subs.frames[subDispatch].len())
	}
}

// A pane that has lost the start of its dispatch says so, as a conversation's
// does, and an untrimmed one does not.
func TestAPaneOnATrimmedDispatchSaysItsStartIsGone(t *testing.T) {
	trimmed, whole := conversation(t), conversation(t)
	for i := range 2 * subRetentionEvents {
		trimmed = trimmed.Append(spoke("toolu_trimmed", fmt.Sprintf("frame %d", i)))
	}
	whole = whole.Append(spoke("toolu_whole", "one frame"))

	trimmed, whole = trimmed.Viewing("toolu_trimmed"), whole.Viewing("toolu_whole")

	if got := stripANSI(trimmed.tr.prefix); !strings.Contains(got, subReclaimedHistory) {
		t.Errorf("a pane on a trimmed dispatch is headed %q, want %q", got, subReclaimedHistory)
	}
	if got := stripANSI(whole.tr.prefix); got != "" {
		t.Errorf("a pane on a whole dispatch is headed %q, want nothing", got)
	}
	if got := stripANSI(trimmed.Viewing("").tr.prefix); strings.Contains(got, subReclaimedHistory) {
		t.Errorf("the conversation is headed %q: the dispatch's line stayed behind", got)
	}
}
