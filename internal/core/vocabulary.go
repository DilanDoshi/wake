// Claude's vocabulary, resolved into Wake's - part of the airlock; see
// protocol.go.
//
// Everything here exists so that no file above the airlock has to name a
// Claude string. Each table maps a wire word onto one of Wake's own, and each
// carries the reason it lives behind the airlock rather than in the renderer
// that consumes it.
//
// The airlock is these seven files and nothing else in Wake knows Claude
// Code's stream-json format:
//
//	protocol.go    decoding - one wire line in, core.Events out
//	wire.go        the shapes it decodes into
//	vocabulary.go  Claude's words resolved into Wake's
//	encode.go      the frames Wake writes back
//	localreply.go  the text replies of local commands Wake parses
//	control.go     control requests Wake writes, and their receipts
//	ask.go         an interactive ask's kind and payload, resolved
//
// internal/core/airlock_test.go enforces that over the whole tree and reads
// the same list. protocol.go's header carries the full rule.

package core

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// --- Claude's vocabulary, resolved -------------------------------------------
//
// Everything in this section exists so that no file above the airlock has to
// name a Claude string. Each table maps a wire word onto one of Wake's own,
// and each has a documented reason for living behind the airlock rather than
// in the renderer that consumes it.

// systemNotice is the closed set of system subtypes a reader is told about.
// Everything else is lifecycle chatter - hook_started and hook_response alone
// are 396 of the 1004 recorded lines, and a view that draws them drowns.
//
// It is a resolution, not an allowlist of raw strings handed upward: the
// value is a Wake constant, so a renderer switches on Wake's vocabulary and a
// new subtype cannot be admitted by editing a map in the UI. See Notice.
var systemNotice = map[string]Notice{
	"compact_boundary":  NoticeContextCompacted,
	"permission_denied": NoticeToolDenied,
}

// The five system subtypes that report a dispatch's life, resolved to the
// phase each one reports. Membership is also what tells a task frame from
// every other system frame, so this map is the decoder's whole test for one.
//
// Four subtypes and three phases: task_updated and task_notification report
// the same ending and differ only in what they carry with it - but for a
// waiting subagent's notice, which taskUpdate reads as progress. Collapsing them
// here rather than above the airlock is the point of this file - a view that
// switched on two spellings of "ended" would be holding Claude's vocabulary.
//
// background_tasks_changed is absent deliberately and is not decoded at all:
// it heralds a membership change one line before the authoritative frame and
// carries strictly less - no dispatch, no status, no usage. See
// TestTheHeraldFrameIsRedundant, which holds that ordering to the corpus.
var taskPhases = map[string]TaskPhase{
	"task_started":      TaskStarted,
	"task_progress":     TaskProgress,
	"task_updated":      TaskEnded,
	"task_notification": TaskEnded,
}

// What a task_type means. Three are recorded, and the CLI's own wording names
// kinds this corpus has never produced - so an absent key is expected traffic
// rather than a defect, and resolves to TaskKindUnknown by the zero value
// being the wrong answer: see taskKind, which cannot use the bare lookup.
var taskKinds = map[string]TaskKind{
	"local_agent":    TaskAgent,
	"local_bash":     TaskShell,
	"local_workflow": TaskWorkflow,
}

// How a task ended. `completed` rides nine frames; `stopped` and `killed` ride
// one each, from the single interrupted background shell; `failed` rides a
// workflow's own deliberate throw. Nothing else may be added without a
// recording. An unmapped word is TaskStatusUnknown, the only honest reading
// of an ending nobody has seen - and unlike a Notice, where the cost of an
// unknown is a missing label, the cost here is a row claiming a subagent
// succeeded when it did not.
var taskStatuses = map[string]TaskStatus{
	"completed": TaskDone,
	"stopped":   TaskStopped,
	"killed":    TaskStopped,
	"failed":    TaskFailed,
}

// The permission modes Wake sets a running session to.
//
// A mode word is Claude's: it travels as JSON in a set_permission_mode request
// and comes back in that request's receipt, so a file above the airlock that
// spelled one would be comparing its own state against Claude's English.
// internal/ui holds a Mode of its own and resolves it through these.
//
// The CLI names six - acceptEdits, auto, bypassPermissions, default, dontAsk,
// plan (permission-mode-findings.md §6) - and all six are spelled here.
//
// PermissionModeBypass is the one a session reaches only if its process was
// started allowing it (Config.AllowBypass, recorded accepted in
// mode-bypass-allowed.jsonl and then left and re-entered). From any other
// process the request is refused with error_code bypass_not_launched
// (mode-bypass-refused.jsonl), so Wake sends the word only for an agent whose
// operator opted in.
//
// Which words ⇧⇥ walks is internal/ui/mode.go's ruling: four cycle positions,
// bypass a fifth for an opted-in agent alone, and dontAsk an exit.
//
// PermissionModeDefault is spelled the way the *receipt* spells it. `manual` is
// accepted and silently normalizes to `default`, so a cycle that sent `manual`
// would get back a word its own label could not match.
const (
	PermissionModePlan        = "plan"
	PermissionModeAuto        = "auto"
	PermissionModeDefault     = "default"
	PermissionModeAcceptEdits = "acceptEdits"
	PermissionModeDontAsk     = "dontAsk"
	PermissionModeBypass      = "bypassPermissions"
)

// subtypeInit is the system frame that opens a session and is the only one
// naming its model. It arrives once per *turn*, not once per process - see
// CLAUDE.md on result and init both being per-turn.
const subtypeInit = "init"

// subtypeStatus carries a session's transient status. The notice map cannot
// resolve it alone: a compaction sends two, told apart by their payload rather
// than the subtype. See systemNoticeFor. statusCompacting is the start's value.
const subtypeStatus = "status"
const statusCompacting = "compacting"

// rateLimitAllowed means nothing is wrong, and was the only
// rate_limit_info.status recorded until partial-turn.jsonl (2026-08-21)
// carried the corpus's first rateLimitWarning, which the switch below draws
// as rate-limited. The strip's line tells a warning from any other status and
// names its window (account.go's namedWindow), and the session bar tells the
// two apart too.
const (
	rateLimitAllowed = "allowed"
	rateLimitWarning = "allowed_warning"
)

// rateLimitFiveHour names the plan's five-hour session window, both as a
// rateLimitType and as a key of unifiedWindows.
const rateLimitFiveHour = "five_hour"

// A failed turn's top-level error kinds that change what recovers it: a dead
// login needs a new process (api-error-auth.jsonl), a usage limit waits for its
// reset, an API that never answered waits for the connection
// (api-error-unreachable.jsonl). Every other named kind is one turn failing; see
// apiNotice.
const (
	errorKindAuth        = "authentication_failed"
	errorKindUsageLimit  = "rate_limit"
	errorKindUnreachable = "server_error"
)

// rateLimitNotice resolves a quota status. Only a status that is *not* the
// benign one earns a notice; the status string itself still reaches a
// consumer as Event.Text, so a value nobody has seen is reported rather than
// swallowed.
func rateLimitNotice(status string) Notice {
	if status == "" || status == rateLimitAllowed {
		return ""
	}
	return NoticeRateLimited
}

// ToolSendMessage is the one built-in the manager is spawned with: it reaches
// the operator's other Claude sessions (owner, 2026-10-03; manager-tools.jsonl).
const ToolSendMessage = "SendMessage"

// primaryArg is the one argument worth showing beside a tool's name.
// Everything else is noise at a glance.
//
// It lives here rather than in internal/render because both halves of it are
// Claude's vocabulary: the argument keys and the tool names. Agent is the
// case that decides it - the wire name for a subagent dispatch is Agent while
// init.tools advertises Task, so a renderer keying on the advertised name
// would silently render a dispatch with no argument at all, which is what it
// did. Task is deliberately absent: no tool_use block in 1004 recorded lines
// is named Task, and adding a key on the strength of a tools list would be
// designing around a shape no recording shows.
var primaryArg = map[string]string{
	"Bash":      "command",
	"Read":      "file_path",
	"Edit":      "file_path",
	"Write":     "file_path",
	"Glob":      "pattern",
	"Grep":      "pattern",
	"WebFetch":  "url",
	"WebSearch": "query",
	"Agent":     "description",
}

// toolShape is how a tool's block is drawn beyond the one argument primaryArg
// picks: the input key whose value heads the line in place of the tool's name,
// the key drawn under the header, and what a folded result collapses to.
//
// Claude's vocabulary again, so it lives here for primaryArg's reason.
type toolShape struct {
	title   string // input key
	under   string // input key
	receipt string // a format with one %d for the result's line count
}

// toolShapes carries only tools the corpus records. A receipt hides a result
// body, so an unrecorded shape has not earned one - see ToolCall.Receipt.
var toolShapes = map[string]toolShape{
	"Bash": {title: detailKey, under: "command"},
	"Read": {receipt: "Read %d lines"},
}

// MCP server statuses, as claude spells them on the init frame.
//
// Wake's words rather than the caller's: internal/ui never spells one, which is
// the rule the permission modes already carry. Three values and no more - every
// one of the 523 server rows across 60 recorded fixtures is one of these.
const (
	MCPConnected = "connected"
	MCPNeedsAuth = "needs-auth"
	MCPPending   = "pending"
)

// The two halves of an edit, as Claude names them in the tool's own input.
const (
	diffOldKey = "old_string"
	diffNewKey = "new_string"

	// The task list, whose shape is stated by the tool's own description in
	// claude 2.1.229: each todo has content, status ("pending" | "in_progress"
	// | "completed") and activeForm, a present-tense label shown while the item
	// is the one being worked on.
	todosKey      = "todos"
	todoTextKey   = "content"
	todoStateKey  = "status"
	todoActiveKey = "activeForm"

	// The three statuses, resolved below into Wake's own vocabulary so that
	// nothing above the airlock compares against these words.
	wireTodoActive = "in_progress"
	wireTodoDone   = "completed"

	// The live checklist tools, which Claude Code offers by default only on an
	// allow-list of older models (opt in: CLAUDE_CODE_ENABLE_TODO_TOOLS=1; the
	// public docs' "Task tool availability"). They build a list from a run of
	// TaskCreate/TaskUpdate calls where TodoWrite sent it whole. Named rather
	// than payload-keyed like toolTodos: create and update share a generic
	// `subject`, and the create-vs-update distinction *is* the tool identity -
	// only the name tells a create that also happens to name a status from an
	// update.
	toolTaskCreate = "TaskCreate"
	toolTaskUpdate = "TaskUpdate"
	taskSubjectKey = "subject"
	taskIDKey      = "taskId"
	wireTodoGone   = "deleted"
)

// The envelope Claude wraps a slash command's stdout in. The wrapper is
// transcript plumbing; the output inside it is not, and neither is anything a
// reader should be shown.
const (
	localStdoutOpen  = "<local-command-stdout>"
	localStdoutClose = "</local-command-stdout>"
)

// The two strings Claude writes into the transcript when a turn is aborted:
// the first when it was generating, the second when a tool was running. Both
// are in the 2.1.226 binary and both are recorded - five and three of the
// eight markers in the corpus - so anything matching on one has to match on
// the other.
//
// They are matched exactly rather than by prefix. A third wording would go
// unresolved and be drawn as the user's turn, which is the behaviour this
// replaces and is recoverable; a prefix would let a person who typed one of
// these have their own message replaced by a label, which is not. The bytes
// are the authority and the bytes record two.
const (
	interruptedMarker     = "[Request interrupted by user]"
	interruptedToolMarker = "[Request interrupted by user for tool use]"
)

// interruptNotice resolves Claude's abort marker, and returns "" for every
// other run of user text.
//
// It is keyed on the text because the text is the only evidence there is. The
// frame carries no subtype, no isSynthetic and no isReplay - its key set is
// identical to a genuine user turn's - so this is the one notice that cannot
// be resolved from the envelope. Applied to the user's side only, which is the
// only side either literal has ever appeared on.
func interruptNotice(kind EventKind, text string) Notice {
	if kind != KindUserText {
		return ""
	}
	if text == interruptedMarker || text == interruptedToolMarker {
		return NoticeTurnInterrupted
	}
	return ""
}

// noResponseText is what claude writes, under the synthetic model, to close a turn
// left with no reply (an interrupt, a kill) when the session is resumed: on disk
// only (BUG-65, testdata/transcript/resume-interrupted.jsonl, resume-killed.jsonl).
const noResponseText = "No response requested."

// isResumeClose reports whether a message is that close: plumbing, drawn by
// nothing. The synthetic model is the gate, so an agent writing the words still speaks.
func isResumeClose(m wireMessage) bool {
	return m.Model == syntheticModel && messageText(m.Content) == noResponseText
}

// toolCall builds the ToolCall for an invocation, resolving the display
// argument and the diff so nothing above has to index Input.
func toolCall(id, name string, input map[string]any) *ToolCall {
	shape := toolShapes[name]
	return &ToolCall{
		ID:        id,
		Name:      name,
		Display:   primaryArgOf(name, input),
		Title:     stringArg(input, shape.title),
		Command:   stringArg(input, shape.under),
		Receipt:   shape.receipt,
		Diff:      toolDiff(input),
		Todos:     toolTodos(input),
		Checklist: toolChecklistOp(name, input),
		Send:      toolPeerSend(name, input),
		Loop:      toolLoopOp(name, input),
		Input:     input,
	}
}

// SendMessage's input keys: whom it reaches and what it says.
const (
	sendToKey   = "to"
	sendTextKey = "message"
)

// toolPeerSend is a SendMessage's recipient and words, and nil for every other
// call or for one with nobody to reach or nothing to say.
func toolPeerSend(name string, input map[string]any) *PeerSend {
	to, _ := input[sendToKey].(string)
	text, _ := input[sendTextKey].(string)
	if name != ToolSendMessage || strings.TrimSpace(to) == "" || strings.TrimSpace(text) == "" {
		return nil
	}
	return &PeerSend{To: to, Text: text}
}

// A send's `to` names a session by name, by `name [ref]` when two share it (the
// ref /list-agents prints, list-agents.jsonl), or by `uds:<socket>`: the from of
// the cross-session message a reply answers (cross-session.jsonl).
const sendSocketPrefix = "uds:"

var sendRef = regexp.MustCompile(`^(.+) \[[0-9a-f]+\]$`)

// SendAddress is the socket a send's to names, or the name a `name [ref]` names;
// both empty for a bare name, which is no address.
func SendAddress(to string) (socket, name string) {
	if path, ok := strings.CutPrefix(to, sendSocketPrefix); ok {
		return path, ""
	}
	if m := sendRef.FindStringSubmatch(to); m != nil {
		return "", m[1]
	}
	return "", ""
}

// Claude Code keeps <pid>.json per running session in its config directory's
// sessions/, beside a .key Wake never reads (testdata/sessions/78871.json, 2.1.311).
const (
	sessionRegistryDir = "sessions"
	sessionRecordExt   = ".json"
)

type wireSessionRecord struct {
	PID       int    `json:"pid"`
	SessionID string `json:"sessionId"`
	Name      string `json:"name"`
	Socket    string `json:"messagingSocketPath"`
}

// SessionRegistry is the directory under config holding the records.
func SessionRegistry(config string) string { return filepath.Join(config, sessionRegistryDir) }

// IsSessionRecord reports whether a file there is a session's record, not its key.
func IsSessionRecord(name string) bool { return strings.HasSuffix(name, sessionRecordExt) }

// DecodeSessionRecord reads one record; false for one naming no session or socket.
func DecodeSessionRecord(raw []byte) (SessionRecord, bool) {
	var r wireSessionRecord
	if json.Unmarshal(raw, &r) != nil || r.SessionID == "" || r.Socket == "" {
		return SessionRecord{}, false
	}
	return SessionRecord{PID: r.PID, ID: r.SessionID, Name: Contained(r.Name), Socket: r.Socket}, true
}

// toolChecklistOp unwraps the one create-or-update a TaskCreate/TaskUpdate
// carries, and nil for every other call.
//
// Gated on the tool name for the reason stated at toolTaskCreate: unlike the
// TodoWrite list, there is no collision-free payload key that separates a
// create from an update, and the two are one concept the fold reassembles.
// A create with no subject is dropped - a nameless checklist row reads as a
// task nobody named, the rule toolTodos already keeps.
func toolChecklistOp(name string, input map[string]any) *ChecklistOp {
	switch name {
	case toolTaskCreate:
		subject, _ := input[taskSubjectKey].(string)
		if subject == "" {
			return nil
		}
		active, _ := input[todoActiveKey].(string)
		return &ChecklistOp{Text: subject, ActiveForm: active, Status: TodoPending}
	case toolTaskUpdate:
		id, _ := input[taskIDKey].(string)
		if id == "" {
			return nil
		}
		subject, _ := input[taskSubjectKey].(string)
		active, _ := input[todoActiveKey].(string)
		state, _ := input[todoStateKey].(string)
		if state == wireTodoGone {
			// A delete drops the item, so it carries no status of its own -
			// resolving "deleted" through todoStatus would land it at pending, a
			// value the fold never reads and the next caller might.
			return &ChecklistOp{Update: true, ID: id, Deleted: true}
		}
		return &ChecklistOp{
			Update:     true,
			ID:         id,
			Text:       subject,
			ActiveForm: active,
			Status:     todoStatus(state),
		}
	default:
		return nil
	}
}

// stringArg is one input value as a string, and "" for a key this tool has no
// shape for or an input that omits it.
func stringArg(input map[string]any, key string) string {
	if key == "" {
		return ""
	}
	v, ok := input[key].(string)
	if !ok {
		return ""
	}
	return v
}

// primaryArgOf returns the argument worth showing for this tool, or "" when
// the tool has no mapped argument or the input omits it.
func primaryArgOf(name string, input map[string]any) string {
	key, ok := primaryArg[name]
	if !ok {
		return ""
	}
	v, ok := input[key]
	if !ok {
		return ""
	}
	return fmt.Sprint(v)
}

// toolDiff unwraps the before and after an edit carries in its own input.
// Both halves must be present and both must be strings, so a tool that
// carries neither - Bash, Read, Write - yields nil rather than a half diff.
func toolDiff(input map[string]any) *ToolDiff {
	oldStr, ok := input[diffOldKey].(string)
	if !ok {
		return nil
	}
	newStr, ok := input[diffNewKey].(string)
	if !ok {
		return nil
	}
	return &ToolDiff{Old: oldStr, New: newStr}
}

// toolTodos unwraps the task list a TodoWrite carries, and nil for a call that
// carries none.
//
// Keyed on the payload rather than on the tool's name, the way toolDiff is: the
// list is recognisable from its own shape, and a name test would be one more
// place Claude's vocabulary decides what a renderer draws. An entry missing its
// text is dropped rather than drawn empty - a blank row in a checklist reads as
// a task nobody named.
//
// Status is passed through as it arrives. The three values are known, but the
// set is Claude's and an unrecognised one has to reach a reader as *something*
// rather than silently becoming "pending" - see render, which draws an unknown
// status as pending's glyph and says so there.
func toolTodos(input map[string]any) []Todo {
	raw, ok := input[todosKey].([]any)
	if !ok {
		return nil
	}
	out := make([]Todo, 0, len(raw))
	for _, item := range raw {
		fields, ok := item.(map[string]any)
		if !ok {
			continue
		}
		text, _ := fields[todoTextKey].(string)
		if text == "" {
			continue
		}
		state, _ := fields[todoStateKey].(string)
		active, _ := fields[todoActiveKey].(string)
		out = append(out, Todo{Text: text, Status: todoStatus(state), ActiveForm: active})
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// todoStatus resolves Claude's word into Wake's.
//
// Anything unrecognised is TodoPending, and that is the ruling rather than a
// fallback: the set is Claude's and can grow, an item nobody has ruled on is
// still one to do, and the alternative - a fourth state meaning "unknown" -
// would put a word no renderer knows how to draw in front of a reader. It is
// resolved here rather than above because these are Claude's strings, and a
// renderer comparing against them is the leak this airlock exists to stop.
func todoStatus(raw string) TodoStatus {
	switch raw {
	case wireTodoActive:
		return TodoActive
	case wireTodoDone:
		return TodoDone
	default:
		return TodoPending
	}
}

// stripLocalCommandStdout unwraps the envelope around a slash command's
// output (compaction.jsonl:36, the only line in 1004 that carries it).
// Applied to user text only, which is the only side of the transcript it has
// ever appeared on.
func stripLocalCommandStdout(s string) string {
	t := strings.TrimSpace(s)
	if !strings.HasPrefix(t, localStdoutOpen) || !strings.HasSuffix(t, localStdoutClose) {
		return s
	}
	return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(t, localStdoutOpen), localStdoutClose))
}

// isLocalCommandPlumbing reports whether user string content is a whole
// slash-command invocation (<command-name>…</command-args>) or caveat envelope -
// plumbing dropped so a reopened conversation does not draw the raw tags. A whole
// envelope only, like stripLocalCommandStdout, and only the bare string the CLI
// writes these as, so the same tags inside an array block are kept.
func isLocalCommandPlumbing(s string) bool {
	t := strings.TrimSpace(s)
	return (strings.HasPrefix(t, "<command-name>") && strings.HasSuffix(t, "</command-args>")) ||
		(strings.HasPrefix(t, "<local-command-caveat>") && strings.HasSuffix(t, "</local-command-caveat>"))
}

// isAgentMessage reports whether user string content carries the envelope a
// subagent's message to this session arrives in - its SubagentHandback report
// (subagent-handback.jsonl), the job <task-notification> did before it - which
// is claude's note, never the operator's turn. Asked only of a frame claude
// marked isSynthetic, so a typed turn quoting it stays typed; on disk the line
// is isMeta, which decodeTranscript's fail-safe drops.
func isAgentMessage(s string) bool {
	open := strings.Index(s, "<agent-message")
	return open >= 0 && strings.Contains(s[open:], "</agent-message>")
}

// forwardedSubagent attributes a frame the CLI forwarded from a subagent, and
// returns nil for one the agent itself produced.
//
// parent_tool_use_id is the discriminator and the other two are the name:
// measured over the corpus, 80 frames carry a non-null parent_tool_use_id and
// every one of those 80 also carries subagent_type and task_description,
// while none of the 40 parent frames carries any of the three.
//
// Called per block rather than per frame so no two events share a pointer -
// Event is a value type everywhere above here and a shared *Subagent would
// make one block's edit visible on its siblings.
func forwardedSubagent(f wireFrame) *Subagent {
	if f.ParentToolUseID == "" {
		return nil
	}
	return &Subagent{
		Dispatch: f.ParentToolUseID,
		Type:     f.SubagentType,
		Task:     f.TaskDescription,
	}
}

// dispatchReceipt reads the tool result the *parent* gets back when a
// subagent it dispatched finishes or launches, and returns nil for every
// other tool result.
//
// The signal is tool_use_result.agentId: present on exactly the 9 dispatch
// receipts in the corpus and on none of the other 35 tool results. The
// tool_result block itself names only a tool_use_id, so without this key the
// frame reporting a subagent's completion is indistinguishable from any other
// result - and its content is a verbatim repeat of prose the reader has
// already been shown.
//
// Dispatch comes from the block's own tool_use_id, and that is the join the
// findings note reports as missing. Checked over all 9 receipts in all 7
// subagent fixtures: the receipt's tool_use_id is always one of that file's
// Agent dispatch ids, and equals the parent_tool_use_id its forwarded frames
// carried. So a receipt and the speech it summarises can be tied to the same
// subagent from these two frames alone, with no task_started lookup - which
// §7 of the note believed was required. Agent is set as well, from agentId,
// which equals the agent_id on that subagent's permission ask
// (ab1b72d53680ae187, subagent-permission.jsonl:22 and :35).
//
// So this frame is where the two identifier spaces meet - and it is the
// *last* frame of the dispatch, which is the whole of the qualification.
// Subagent's doc comment states the consequence once and is the place to
// read: a receipt joins backward, nothing joins forward.
func dispatchReceipt(f wireFrame, b wireBlock) *Subagent {
	if !isJSONObject(f.ToolUseResult) {
		return nil
	}
	var r wireToolUseResult
	if err := json.Unmarshal(f.ToolUseResult, &r); err != nil || r.AgentID == "" {
		return nil
	}
	return &Subagent{
		Dispatch: b.ToolUseID,
		Agent:    r.AgentID,
		Type:     r.AgentType,
		Result:   dispatchResult(r.Status),
	}
}

// dispatchResult maps the receipt's status onto what a reader needs to know:
// whether this frame is a completed subagent's report (and therefore a
// duplicate of prose already drawn) or a launch acknowledgement for one that
// has not started work yet.
//
// An unrecorded status becomes SubagentUnknown rather than either of them,
// because both known values license *hiding* something and a status nobody
// has seen must not inherit that licence.
func dispatchResult(status string) SubagentResult {
	switch status {
	case dispatchCompleted:
		return SubagentFinished
	case dispatchLaunched:
		return SubagentLaunched
	default:
		return SubagentUnknown
	}
}

// toolResultText renders a tool_result block's content as prose.
//
// The content is a bare string on 34 of the 44 recorded tool results and an
// array of blocks on the other 10 - and the array shape is not exotic: it is
// what every one of the 9 subagent dispatch receipts carries, the single most
// important frame a subagent produces. Handing that array to jsonString put a
// JSON literal in front of the reader ("[{\"type\":\"text\",\"text\":\"All
// four files end with…"), which is the one thing the airlock exists to
// prevent, arriving through it rather than around it.
//
// Text and image blocks contribute; an image reads as ImagePlaceholder, the
// same text blockEvent gives a decoded image on a user turn, because a Read of
// a PNG records its tool_result as a lone image block and dropping it rendered
// the result as nothing. The corpus also holds one array with neither - a lone
// tool_reference (interrupt-cancel-queued-empty.jsonl:28) - and that still
// yields "" rather than its JSON: a result with no prose has no prose to show,
// and its ⏺ header still names the call, so the event is not lost. Modelling
// tool_reference itself would mean designing a field around a shape seen once
// whose meaning is unestablished.
func toolResultText(content json.RawMessage) string {
	if !isJSONArray(content) {
		return jsonString(content)
	}
	var blocks []json.RawMessage
	if err := json.Unmarshal(content, &blocks); err != nil {
		return ""
	}
	parts := make([]string, 0, len(blocks))
	for _, rb := range blocks {
		var b struct {
			Type string `json:"type"`
			Text string `json:"text"`
		}
		if err := json.Unmarshal(rb, &b); err != nil {
			continue
		}
		switch {
		case b.Type == blockTypeText && b.Text != "":
			parts = append(parts, receiptSentence(b.Text))
		case b.Type == blockTypeImage:
			parts = append(parts, ImagePlaceholder)
		}
	}
	return strings.Join(parts, "\n\n")
}

// receiptSentence is a text block as prose: a SendMessage receipt - its three
// recorded keys and no other, success, message and a msg_id - reads as its
// message (manager-relay.jsonl), and so does a subagent's SubagentHandback
// receipt, exactly (subagent-nested.jsonl). Any other text, JSON or not, is left
// whole: the block names no tool, so only the receipt's own shape says it is one.
func receiptSentence(text string) string {
	var r struct {
		Success *bool           `json:"success"`
		Message *string         `json:"message"`
		MsgID   json.RawMessage `json:"msg_id"`
	}
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if !strings.HasPrefix(text, "{") || dec.Decode(&r) != nil || dec.More() ||
		r.Success == nil || r.Message == nil {
		return text
	}
	var id string
	sent := r.MsgID != nil && json.Unmarshal(r.MsgID, &id) == nil && id != ""
	handedBack := r.MsgID == nil && *r.Success && *r.Message == handbackDelivered
	if !sent && !handedBack {
		return text
	}
	return *r.Message
}

// handbackDelivered is a delivered SubagentHandback receipt's whole message,
// matched against Claude Code and maintained by hand: every one of the 2,264 on
// the recording machine read it (2.1.314). Any other two-key result stays whole.
const handbackDelivered = "Report delivered to your caller."

// subagentWaiting is the whole summary of a 2.1.322 task_notification that ends
// nothing: the subagent ended its turn while its own background work runs, then
// starts again under the same id and reports (subagent-waits-background.jsonl:53).
// Matched against Claude Code and maintained by hand; any other summary is prose.
const subagentWaiting = "This agent has not reported yet: it is waiting on its own background work and will deliver its report through SubagentHandback when that finishes."

// waitingNotice reads a task frame's summary as that sentence, whole: only a
// string, and only the sentence, so a reply that quotes it or rewords it ends.
func waitingNotice(summary json.RawMessage) bool {
	var s string
	return json.Unmarshal(summary, &s) == nil && strings.TrimSpace(s) == subagentWaiting
}

// MessageEnded reports whether a KindMessageState says the message Wake sent, or
// the turn claude started itself (LoopWakeup), is over - completed or cancelled.
// Both free the wire for the next. See queue.go.
func (e Event) MessageEnded() bool {
	return e.Kind == KindMessageState && (e.Text == "completed" || e.Text == "cancelled")
}

// wakeupLoop is the wakeup_source of a turn claude starts itself for a self-paced
// loop's next iteration (loop-self-paced-end.jsonl:53).
const wakeupLoop = "loop_wakeup"

// claudeOwnMarks say claude wrote a user record itself, never the operator's turn (loop-wakeup-turn.jsonl).
type claudeOwnMarks struct {
	Meta         bool   `json:"isMeta"`
	WakeupSource string `json:"wakeupSource"`
	TurnOrigin   string `json:"turnOrigin"`
}

func (m claudeOwnMarks) claimed() bool {
	return m.Meta || m.WakeupSource != "" || m.TurnOrigin == "scheduled"
}

// claudesTurn takes the operator's turn out of such a record. One that started a turn is restored as
// the started state the live stream gives it (a loop's: LoopWakeup); an isMeta record starts none.
func (m claudeOwnMarks) claudesTurn(events []Event) []Event {
	out, started := make([]Event, 0, len(events)), false
	for _, ev := range events {
		switch {
		case ev.Kind != KindUserText || ev.Notice != "":
			out = append(out, ev)
		case !m.Meta && !started:
			ev.Kind, ev.Text, ev.LoopWakeup, started = KindMessageState, "started", m.WakeupSource == wakeupLoop, true
			out = append(out, ev)
		}
	}
	return out
}

// MessageStarted reports claude taking up a message Wake sent: into the running
// turn at a tool boundary, or as a turn of its own (midturn-absent.jsonl:37,
// midturn-later.jsonl:52); or starting a loop's wakeup turn (LoopWakeup).
func (e Event) MessageStarted() bool { return e.Kind == KindMessageState && e.Text == "started" }

// MessageCancelled reports a message that will never run: taken back before
// claude took it up (midturn-cancel.jsonl:32), or the running one an interrupt ended.
func (e Event) MessageCancelled() bool { return e.Kind == KindMessageState && e.Text == "cancelled" }

// DeliveredMessageStates are the lifecycle a message to a cloud session gets once
// claude has taken it: started, then completed, since a cloud session has no wire
// of Wake's to queue behind. Wake writes them itself because that session's own
// frames never reach it (see daemon/cloudsend.go).
func DeliveredMessageStates(messageID string) []Event {
	return []Event{
		{Kind: KindMessageState, Text: "started", MessageID: messageID},
		{Kind: KindMessageState, Text: "completed", MessageID: messageID},
	}
}

// RefusedMessageState is the lifecycle of a message a cloud session did not take.
func RefusedMessageState(messageID string) Event {
	return Event{Kind: KindMessageState, Text: "cancelled", MessageID: messageID}
}
