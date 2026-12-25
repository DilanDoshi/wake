package ui

// A conversation's banner is laid out with its transcript, so a pane that was open
// before its model was known, or before a runtime /model, has to be laid out again
// when a report changes the banner's own row.

import (
	"fmt"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func pushedReport(a App, st rpc.SessionStatus) App {
	return a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Sessions: []rpc.SessionStatus{st}}})
}

func TestTheBannerOfAnOpenPaneFollowsTheReports(t *testing.T) {
	a := clickAgent(t, jumpApp(t, 140, 44, jumpSpec{name: "maya"}), "s1")
	if rowHaving(jumpPanes(a), "maya · ") >= 0 && rowHaving(jumpPanes(a), "Opus") >= 0 {
		t.Fatal("the banner named a model before there was one")
	}
	a = pushedReport(a, rpc.SessionStatus{ID: "s1", Name: "maya", State: rpc.StateIdle, Model: "claude-opus-5-5", Effort: "low"})
	if rowHaving(jumpPanes(a), "maya · Opus 5.5 · low effort") < 0 {
		t.Errorf("the open pane's banner did not name the model once a report had it:\n%s", jumpPanesText(a))
	}
	// A runtime /model: the init id is a turn stale, the probe's name is not.
	a = pushedReport(a, rpc.SessionStatus{ID: "s1", Name: "maya", State: rpc.StateIdle, Model: "claude-opus-5-5", ConfirmedModel: "Sonnet 5.5", Effort: "low"})
	if rowHaving(jumpPanes(a), "maya · Sonnet 5.5 · low effort") < 0 {
		t.Errorf("the open pane's banner did not follow a runtime /model:\n%s", jumpPanesText(a))
	}
}

// Laying the banner again moves no line: a reader who scrolled back keeps their place.
func TestRefreshingTheBannerKeepsAReadersPlace(t *testing.T) {
	a := clickAgent(t, jumpApp(t, 140, 44, jumpSpec{name: "maya"}), "s1")
	d := *a.dms["s1"]
	for i := range 80 {
		d = d.Append(core.Event{Kind: core.KindUserText, SessionID: "s1", Text: fmt.Sprintf("line %d", i)})
	}
	d = d.ScrollUp(5)
	a = a.withDM("s1", d)
	before := a.dms["s1"].tr
	if before.atBottom() {
		t.Fatal("the reader did not scroll back")
	}
	a = pushedReport(a, rpc.SessionStatus{ID: "s1", Name: "maya", State: rpc.StateIdle, Model: "claude-opus-5-5"})
	if after := a.dms["s1"].tr; after.scroll != before.scroll || after.atBottom() {
		t.Errorf("the refresh moved the reader: scroll %d -> %d, at bottom %v", before.scroll, after.scroll, after.atBottom())
	}
}

func jumpPanesText(a App) string {
	out := ""
	for _, r := range jumpPanes(a) {
		out += r + "\n"
	}
	return out
}
