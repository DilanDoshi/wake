package ui

// p at the run level asks a run's agent to relaunch it, as Claude Code's own
// /workflows `p` resumes a stopped or failed one. Headless has no resume
// control request (pause_task, resume_task and resume_workflow are all
// refused), so the one route is the documented one: a message that has the
// model call Workflow with resumeFromRunId, which replays the run's saved
// results. It costs the agent a turn, so it is armed like the stop, and it is
// an ordinary message - written at once, pinned while the agent is busy - for
// the reasons a typed one is. docs/superpowers/notes/2026-09-23-workflow-findings.md,
// section 8.

import (
	"fmt"
	"maps"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// workflowRelaunchText names the run twice: once to say which, once as the
	// tool's own input. Recorded against a real claude, which called Workflow
	// with the script and resumeFromRunId (workflowrelaunch_test.go).
	workflowRelaunchText = `Relaunch workflow run %[1]s: call the Workflow tool with the same script ` +
		`and resumeFromRunId set to "%[1]s".`

	workflowRelaunchAsked  = "Asked %s%s to relaunch %s"
	workflowRelaunchEnded  = "%s%s has ended, so nothing more can be sent to it"
	workflowRelaunchFailed = "asking for a workflow relaunch" // sendFailed's pattern
)

// canRelaunch is whether a run offers p: one that ended unfinished, stopped or
// failed, whose record names it - a running run is stopped, a finished one has
// nothing to resume, and without the record's run id there is nothing to name -
// and that this view has not already asked for. The ask is held until the
// daemon's next records name a new task for the run, which moves the record off
// this row.
func canRelaunch(run workflowRunView) bool {
	return (run.Status == core.TaskStopped || run.Status == core.TaskFailed) && run.RunID != "" && !run.Relaunched
}

// relaunchable is the open run while it can be relaunched: what ↵ may ask for.
func (a App) relaunchable() (workflowRunView, bool) {
	run, ok := a.openRun()
	return run, ok && canRelaunch(run)
}

// relaunchRun writes the confirmed relaunch to the run's own agent - the room's
// view names none - as a message: an agent that is parked or ended gets the
// advice a typed one would, and a busy one has it written and pinned.
func (a App) relaunchRun() (App, tea.Cmd) {
	run, ok := a.relaunchable()
	if !ok { // settledArm has just held the arm to a relaunchable run
		return a, nil
	}
	id, name := run.Session, a.agentName(run.Session)
	switch {
	case a.parkedAgent(id):
		notice.Report(parkedAdvice, agentPrefix, name, name)
		return a, nil
	case a.endedAgent(id):
		notice.Report(workflowRelaunchEnded, agentPrefix, name)
		return a, nil
	}
	text := fmt.Sprintf(workflowRelaunchText, run.RunID)
	msg := newQueued(uuid.NewString(), text, text, nil, false)
	a = a.withMessaged(id)
	var frames []rpc.Frame
	if a.shouldQueue(id) {
		a, frames = a.toBusy(id, msg, false)
	} else {
		a, frames = a.markSent(id, msg), []rpc.Frame{sendFrame(id, msg)}
	}
	asked := maps.Clone(a.workflow.relaunched)
	if asked == nil {
		asked = map[[2]string]bool{}
	}
	asked[[2]string{id, run.Task}] = true
	a.workflow.relaunched = asked
	notice.Report(workflowRelaunchAsked, agentPrefix, name, oneLine(run.Name))
	return a, a.write(workflowRelaunchFailed, frames...)
}
