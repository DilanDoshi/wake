package core

// A dynamic Workflow() run's own vocabulary - the shape TaskUpdate.Workflow
// carries when a dispatch is a workflow rather than a subagent or a shell.
// See docs/superpowers/notes/2026-09-23-workflow-findings.md for the wire
// this resolves.
//
// It is not an airlock file. It holds no JSON tags read from Claude -
// workflowSnapshotOf and workflowOf in protocol.go do that reading and build
// these values - and the one spelling it holds is runIDOf's wf_, the shape a
// run's id must have before it can be named in a message to an agent.

import (
	"strings"
	"time"
)

// WorkflowUpdate is a workflow task's own half of a TaskUpdate.
//
// Every field is what its frame carried: Name and Script arrive once, on
// task_started; Progress is the latest task_progress snapshot, replaced
// wholesale each time rather than merged, because Claude sends the whole
// state rather than a delta; Error arrives on the task_updated that ends a
// failed run.
type WorkflowUpdate struct {
	Name     string            `json:"name,omitempty"`     // meta.name, on task_started
	Script   string            `json:"script,omitempty"`   // the script, on task_started
	Error    string            `json:"error,omitempty"`    // a failed run's error, on task_updated
	Progress *WorkflowSnapshot `json:"progress,omitempty"` // latest snapshot, on task_progress
}

// WorkflowSnapshot is one task_progress's workflow_progress array, resolved:
// every phase the script has declared, and every agent it has started so
// far - a full replacement each time, never a delta.
type WorkflowSnapshot struct {
	Phases []WorkflowPhase `json:"phases,omitempty"`
	Agents []WorkflowAgent `json:"agents,omitempty"`
}

// Done counts the agents that have finished. Phases run in order but the
// agents inside one can run in parallel, so this is what a header's "N/M
// agents" reads rather than a count derived from Phase.
func (s WorkflowSnapshot) Done() int {
	n := 0
	for _, a := range s.Agents {
		if a.State == WorkflowAgentDone {
			n++
		}
	}
	return n
}

// PhaseAgents returns the agents of one phase, in the snapshot's own arrival
// order.
func (s WorkflowSnapshot) PhaseAgents(phase int) []WorkflowAgent {
	var out []WorkflowAgent
	for _, a := range s.Agents {
		if a.Phase == phase {
			out = append(out, a)
		}
	}
	return out
}

// WorkflowPhase is one phase() the script declared - a workflow_phase
// entry's 1-based index and title.
type WorkflowPhase struct {
	Index int    `json:"index"`
	Title string `json:"title"`
}

// WorkflowAgentState is a workflow_agent entry's state, resolved from
// Claude's own words - see workflowAgentStates for the four recorded ones.
// Unknown is every other word, whose own spelling WorkflowAgent.StateWord keeps.
type WorkflowAgentState string

const (
	WorkflowAgentRunning WorkflowAgentState = "running"
	WorkflowAgentDone    WorkflowAgentState = "done"
	WorkflowAgentFailed  WorkflowAgentState = "failed"
	WorkflowAgentUnknown WorkflowAgentState = "unknown"
)

// WorkflowAgent is one workflow_agent entry: one agent() call inside the
// script, at whatever state its latest snapshot reported.
//
// AgentID is the only decoded route to that agent's own words: a workflow
// agent forwards nothing (no parent_tool_use_id on either recording), so its
// transcript lives only on disk, keyed by this id. An agent refused before it
// started has none (workflow-agent-error.jsonl's "bad schema").
type WorkflowAgent struct {
	Index     int                `json:"index"`
	Phase     int                `json:"phase"`
	Label     string             `json:"label"`
	AgentID   string             `json:"agent"`
	Model     string             `json:"model,omitempty"`
	State     WorkflowAgentState `json:"state"`
	StateWord string             `json:"state_word,omitempty"` // the wire's own word, when State is unknown
	Error     string             `json:"error,omitempty"`      // why a failed agent failed, as the wire gives it
	Tokens    int                `json:"tokens,omitempty"`
	ToolCalls int                `json:"tool_calls,omitempty"`
	Duration  time.Duration      `json:"duration,omitempty"`
	Prompt    string             `json:"prompt,omitempty"` // promptPreview
	Result    string             `json:"result,omitempty"` // resultPreview
}

// WorkflowRun is one finished (or killed) run, read back off its own
// wf_*.json record on disk - a second source from the live task_progress
// snapshot, for a run whose session has moved on or ended. DecodeWorkflowRun
// in encode.go builds one; internal/daemon reads the file.
type WorkflowRun struct {
	TaskID   string            `json:"task"`
	RunID    string            `json:"run,omitempty"` // the id a relaunch names; "" when the record's was not the shape claude writes
	Name     string            `json:"name"`
	Summary  string            `json:"summary,omitempty"`
	Status   TaskStatus        `json:"status"`
	Error    string            `json:"error,omitempty"`
	Started  time.Time         `json:"started"`
	Duration time.Duration     `json:"duration,omitempty"`
	Script   string            `json:"script,omitempty"` // the daemon's, for a save; never sent to a client
	Progress *WorkflowSnapshot `json:"progress,omitempty"`
}

// maxRunIDLen bounds a run id: claude writes wf_ and twelve characters.
const maxRunIDLen = 64

// runIDOf is id when it is a run id's shape - wf_, then letters, digits and
// dashes - and "" otherwise. It names the run in a message to an agent, so a
// record that says anything else is read as having none.
func runIDOf(id string) string {
	rest, ok := strings.CutPrefix(id, "wf_")
	if !ok || rest == "" || len(id) > maxRunIDLen {
		return ""
	}
	for _, r := range rest {
		if r != '-' && (r < '0' || r > '9') && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') {
			return ""
		}
	}
	return id
}

// DecodeSidechainLine decodes one line of a workflow agent's own on-disk
// transcript - the isSidechain:true lines decodeTranscript otherwise drops,
// kept here because a workflow agent forwards nothing live (findings.md §3):
// its words exist only on this tree. A wrapper, not a decoder: decodeTranscript
// in protocol.go does the reading, so this names no wire word and sits outside
// the airlock, whose files the /mcp and workflow merge filled to the
// 800-line hard max.
func DecodeSidechainLine(line []byte) ([]Event, error) {
	return decodeTranscript(line, true)
}
