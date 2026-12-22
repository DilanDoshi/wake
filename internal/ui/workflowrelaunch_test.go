package ui

// p then ↵ asks the run's agent to relaunch a stopped or failed run, as Claude
// Code's own /workflows `p` does: headless has no resume control request, so
// the one route is a message that has the model call Workflow with
// resumeFromRunId (workflow-findings.md, section 8).

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	wfRunID = "wf_26668675-d75"

	// relaunchText is the words recorded live against a real claude 2.1.356
	// (Sonnet 5.5, low), which answered with a Workflow call carrying
	// resumeFromRunId: pinned so a rewording is a decision, not a drift.
	relaunchText = `Relaunch workflow run wf_26668675-d75: call the Workflow tool with the same script ` +
		`and resumeFromRunId set to "wf_26668675-d75".`

	relaunchCue  = "↵ ask alex to relaunch count-lines · any key cancels"
	relaunchKeys = "↑↓ select · ↵ open · f filter · p resume · s save · esc back"
)

// endedWithRecord is count-lines at the run level, ended as status says, with
// the daemon's reply naming its record (its run id).
func endedWithRecord(t *testing.T, status core.TaskStatus, runID string) App {
	t.Helper()
	a := runOpen(t).applyFrame(taskFrame("s1", ended(wfTask, status)))
	return a.workflowReplied(rpc.Frame{Kind: rpc.FrameWorkflowsReply, SessionID: "s1",
		Workflow: &rpc.WorkflowFrame{Runs: []core.WorkflowRun{{TaskID: wfTask, RunID: runID, Status: status}}}})
}

// sendsWritten is the FrameSend frames a command tree wrote.
func sendsWritten(t *testing.T, a App, cmd tea.Cmd) []rpc.Frame {
	t.Helper()
	var out []rpc.Frame
	for _, f := range writtenFrames(t, a, cmd) {
		if f.Kind == rpc.FrameSend {
			out = append(out, f)
		}
	}
	return out
}

func TestPOnAStoppedOrFailedRunWithARecordArmsAndTheKeyLineSaysSo(t *testing.T) {
	for _, status := range []core.TaskStatus{core.TaskStopped, core.TaskFailed} {
		a := endedWithRecord(t, status, wfRunID)
		if keys := keyRow(drawnView(t, a)); keys != relaunchKeys {
			t.Errorf("%s: the key line is %q, want %q", status, keys, relaunchKeys)
		}
		a, cmd := pressKey(a, wfRune('p'))
		if !a.workflow.view.Armed || !a.workflow.view.Relaunch {
			t.Fatalf("%s: p did not arm a relaunch: %+v", status, a.workflow.view)
		}
		if got := sendsWritten(t, a, cmd); len(got) != 0 {
			t.Errorf("%s: p alone wrote %d messages, want none until ↵", status, len(got))
		}
		if keys := keyRow(drawnView(t, a)); keys != relaunchCue {
			t.Errorf("%s: the armed key line is %q, want %q", status, keys, relaunchCue)
		}
	}
}

// Only a run that has ended unfinished, and whose record names it, can be
// relaunched: a running one is stopped, a finished one has nothing to resume.
func TestPOfferedToNoOtherRun(t *testing.T) {
	cases := map[string]App{
		"running":        runOpen(t).workflowReplied(rpc.Frame{Kind: rpc.FrameWorkflowsReply, SessionID: "s1", Workflow: &rpc.WorkflowFrame{Runs: []core.WorkflowRun{{TaskID: wfTask, RunID: wfRunID}}}}),
		"done":           endedWithRecord(t, core.TaskDone, wfRunID),
		"unknown":        endedWithRecord(t, core.TaskStatusUnknown, wfRunID),
		"no record":      runOpen(t).applyFrame(taskFrame("s1", ended(wfTask, core.TaskStopped))),
		"no run id":      endedWithRecord(t, core.TaskStopped, ""),
		"another's task": runOpen(t).applyFrame(taskFrame("s1", ended(wfTask, core.TaskStopped))).workflowReplied(rpc.Frame{Kind: rpc.FrameWorkflowsReply, SessionID: "s1", Workflow: &rpc.WorkflowFrame{Runs: []core.WorkflowRun{{TaskID: "wother", RunID: wfRunID, Status: core.TaskStopped}}}}),
	}
	for name, a := range cases {
		a, cmd := pressKey(a, wfRune('p'))
		if a.workflow.view.Armed || a.workflow.view.Relaunch {
			t.Errorf("%s: p armed a relaunch", name)
		}
		a, more := pressKey(a, wfKey(tea.KeyEnter))
		if got := sendsWritten(t, a, tea.Batch(cmd, more)); len(got) != 0 {
			t.Errorf("%s: p then ↵ wrote %d messages", name, len(got))
		}
		if keys := keyRow(drawnView(t, a)); strings.Contains(keys, "p resume") {
			t.Errorf("%s: the key line offers p: %q", name, keys)
		}
	}
}

func TestEnterOnAnArmedRelaunchWritesOneMessageToTheRunsAgent(t *testing.T) {
	a, _ := pressKey(endedWithRecord(t, core.TaskStopped, wfRunID), wfRune('p'))
	a, cmd := pressKey(a, wfKey(tea.KeyEnter))
	got := sendsWritten(t, a, cmd)
	if len(got) != 1 {
		t.Fatalf("↵ on the armed relaunch wrote %d messages, want 1", len(got))
	}
	if f := got[0]; f.SessionID != "s1" || f.Text != relaunchText || f.MessageID == "" {
		t.Errorf("the message is %+v, want %q to alex under a stamped id", f, relaunchText)
	}
	if v := a.workflow.view; v.Armed || !v.Open() || v.Level != levelRun {
		t.Errorf("after the relaunch the view is %+v, want it disarmed and still on the run", v)
	}
}

// alex is working in this fixture: the message is written at once and pinned,
// as a typed one is (queue.go), not refused and not held.
func TestARelaunchToABusyAgentIsWrittenAtOnceAndPinned(t *testing.T) {
	a, _ := pressKey(endedWithRecord(t, core.TaskStopped, wfRunID), wfRune('p'))
	if agent, _ := a.fleet.Agent("s1"); !turnInFlight(agent.State) {
		t.Fatalf("the fixture's alex is %s, want a turn in flight", agent.State)
	}
	a, cmd := pressKey(a, wfKey(tea.KeyEnter))
	if got := sendsWritten(t, a, cmd); len(got) != 1 {
		t.Fatalf("a busy agent was written %d messages, want 1", len(got))
	}
	if q := a.queued["s1"]; len(q) != 1 || q[0].echo != relaunchText {
		t.Errorf("alex's queue is %+v, want the relaunch pinned", q)
	}
}

func TestARelaunchToAnIdleAgentIsInFlightAtOnce(t *testing.T) {
	a := endedWithRecord(t, core.TaskStopped, wfRunID).withRoster(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s2", Name: "sydney", State: rpc.StateIdle})
	a, _ = pressKey(a, wfRune('p'))
	a, cmd := pressKey(a, wfKey(tea.KeyEnter))
	if got := sendsWritten(t, a, cmd); len(got) != 1 {
		t.Fatalf("an idle agent was written %d messages, want 1", len(got))
	}
	if len(a.queued["s1"]) != 0 || len(a.inflight["s1"]) != 1 {
		t.Errorf("queued %v, in flight %v: want the message in flight, none queued", a.queued["s1"], a.inflight["s1"])
	}
}

// A parked agent has no process to read it and an ended one is over: the
// advice a typed message would get, and nothing written.
func TestARelaunchToAParkedOrEndedAgentWritesNothingAndSaysWhy(t *testing.T) {
	for state, want := range map[string]string{rpc.StateParked: "is parked", rpc.StateEnded: "has ended"} {
		notice.Reset()
		a := endedWithRecord(t, core.TaskStopped, wfRunID)
		a, _ = pressKey(a, wfRune('p'))
		a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: state},
			rpc.SessionStatus{ID: "s2", Name: "sydney", State: rpc.StateIdle})
		a.workflow.view.Armed, a.workflow.view.Relaunch = true, true // the arm outlives a report, the agent's state does not
		a, cmd := pressKey(a, wfKey(tea.KeyEnter))
		if got := sendsWritten(t, a, cmd); len(got) != 0 {
			t.Errorf("%s: %d messages written", state, len(got))
		}
		if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, want) {
			t.Errorf("%s: the notice is %q, want it to say %q", state, n.Text, want)
		}
	}
}

func TestAnyOtherKeyTakesTheRelaunchBackWithoutWriting(t *testing.T) {
	for name, k := range map[string]tea.KeyMsg{
		"↓": wfKey(tea.KeyDown), "esc": wfKey(tea.KeyEsc), "p": wfRune('p'), "x": wfRune('x'), "s": wfRune('s'),
	} {
		a, _ := pressKey(endedWithRecord(t, core.TaskStopped, wfRunID), wfRune('p'))
		a, cmd := pressKey(a, k)
		if got := sendsWritten(t, a, cmd); len(got) != 0 {
			t.Errorf("%s on the armed relaunch wrote %d messages", name, len(got))
		}
		if a.workflow.view.Armed {
			t.Errorf("%s left the relaunch armed", name)
		}
		if keys := keyRow(drawnView(t, a)); strings.Contains(keys, "↵ ask") {
			t.Errorf("%s left the armed cue drawn: %q", name, keys)
		}
	}
}

// The relaunch overwrites the run's record under a new task id, so the daemon's
// next reply no longer names this one: the arm goes with the id it named.
func TestTheRecordMovingOnUnderTheArmDisarmsIt(t *testing.T) {
	a, _ := pressKey(endedWithRecord(t, core.TaskStopped, wfRunID), wfRune('p'))
	a = a.workflowReplied(rpc.Frame{Kind: rpc.FrameWorkflowsReply, SessionID: "s1",
		Workflow: &rpc.WorkflowFrame{Runs: []core.WorkflowRun{{TaskID: "wnewtask1", RunID: wfRunID, Status: core.TaskDone}}}})
	if a.workflow.view.Armed {
		t.Error("the reply that moved the record on left the relaunch armed")
	}
	a, cmd := pressKey(a, wfKey(tea.KeyEnter))
	if got := sendsWritten(t, a, cmd); len(got) != 0 {
		t.Errorf("↵ wrote %d messages after the record moved on", len(got))
	}
}

// A run that ends under the open view has no record in the view yet: the ending
// is what asks the daemon for one, once, so p is offered without a reopen.
func TestARunEndingUnderTheViewAsksForItsRecord(t *testing.T) {
	a := runOpen(t)
	a.workflow.asks = nil
	a = a.applyFrame(taskFrame("s1", ended(wfTask, core.TaskStopped)))
	if got := a.workflow.asks; len(got) != 1 || got[0] != "s1" {
		t.Errorf("the ending queued asks %v, want one for alex", got)
	}
	a.workflow.asks = nil
	a = a.applyFrame(taskFrame("s1", ended("wsomeother", core.TaskStopped)))
	if len(a.workflow.asks) != 0 {
		t.Errorf("another task's ending queued asks %v", a.workflow.asks)
	}
}

// A press is not the confirm, as for the stop.
func TestAPressTakesTheRelaunchBack(t *testing.T) {
	a, _ := pressKey(endedWithRecord(t, core.TaskStopped, wfRunID), wfRune('p'))
	x, y, ok := viewCell(a, "2 Sum")
	if !ok {
		t.Fatalf("the Sum phase is not on screen:\n%s", stripANSI(a.View()))
	}
	a, _ = a.mouse(pressAt(x, y))
	if a.workflow.view.Armed {
		t.Error("a press left the relaunch armed")
	}
}
