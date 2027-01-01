// AIRLOCK. Wake's knowledge of Claude Code's stream-json wire format lives in
// nine files in this package and nowhere else in the tree. Everything above
// them consumes core.Event.
//
//	protocol.go    decoding - one wire line in, core.Events out (this file)
//	wire.go        the shapes it decodes into
//	vocabulary.go  Claude's words resolved into Wake's
//	encode.go      the frames Wake writes back
//	localreply.go  the text replies of local commands Wake parses
//	control.go     control requests Wake writes, and their receipts
//	ask.go         an interactive ask's kind and payload, resolved
//	account.go     the signed-in account, and when a usage limit resets
//	state.go       claude's own word on whether a session is running, idle or asking
//
// It was one file until it reached 1031 lines against this project's 800-line
// hard max. docs/notes/decisions.md ruled ahead of time that the rule would then
// name the airlock *files*, restated **before** the change that overflows it
// lands; this is that restatement. internal/core/airlock_test.go enforces it over
// the whole tree from the same list, so the set grows only by a ruling -
// localreply.go was the owner's, 2026-09-27, control.go 2026-10-02's, ask.go
// 2026-10-07's, account.go 2026-10-17's and state.go 2026-12-23's.
//
// The split is by direction and by job rather than by size, so a port has nine
// reviewable units instead of one unreadable one: what arrives, what it becomes,
// what Wake calls it, what Wake sends, what a command replies, the control
// exchange that steers a session, what an ask puts to the operator, who is
// signed in and when a limit lifts, and what claude says the session is doing.
//
// Every *inbound* shape is transcribed from testdata/stream/*.jsonl, recorded
// from live sessions in Task 1 - not from documentation. The outbound shapes
// in encode.go are the one exception, and say so where they appear: Wake
// writes them and never reads them, so no recording of stdout can contain
// them.
package core

import (
	"encoding/json"
	"fmt"
	"time"
)

// DecodeLine converts one line of Claude stream-json into zero or more Wake
// events. One assistant frame can carry several content blocks, so the
// return is a slice.
//
// An unrecognized frame type yields KindUnknown carrying the wire type
// rather than an error: a future Claude release must never crash the render
// loop. Only malformed JSON is an error.
//
// **Every event leaves here contained**: a child's strings have had the
// characters a terminal acts on replaced, because this is where its bytes first
// become a Wake value and DecodeTranscriptLine comes through here too. See
// contain.go for what that costs and what it deliberately leaves alone. It
// wraps the decode rather than sitting in each arm so a frame type added later
// cannot arrive uncontained.
func DecodeLine(line []byte) ([]Event, error) {
	events, err := decodeLine(line)
	if err != nil {
		return nil, err
	}
	for i, ev := range events {
		events[i] = ev.contained()
	}
	return events, nil
}

// decodeLine is the decode itself; DecodeLine is it plus the fence.
func decodeLine(line []byte) ([]Event, error) {
	var f wireFrame
	if err := json.Unmarshal(line, &f); err != nil {
		return nil, fmt.Errorf("decode stream-json line: %w", err)
	}
	if f.Type == "stream_event" {
		return partialEvent(f), nil // never given `raw`, nor its copy: see partialEvent
	}
	raw := json.RawMessage(append([]byte(nil), line...))

	switch f.Type {
	case "assistant", "user":
		return messageEvents(f, raw), nil
	case "system":
		return one(withSessionState(systemEvent(f, raw), f)), nil
	case "result":
		return one(Event{Kind: KindTurnEnd, SessionID: f.SessionID, Text: f.Result, Raw: raw, Session: resultFacts(f), LocalCommand: f.NumTurns != nil && *f.NumTurns == 0,
			Answered: f.UserMessageUUIDs}), nil
	case "control_request":
		// Note f.Request, not f.Subtype: see wireFrame.RequestID.
		return one(controlRequestEvent(f, raw)), nil
	case "control_response":
		return one(controlResponseEvent(f, raw)), nil
	case "control_cancel_request":
		// The ask this names is dead. RequestID is the entire frame - see
		// KindRequestWithdrawn for what may and may not be read into it.
		return one(Event{Kind: KindRequestWithdrawn, SessionID: f.SessionID, RequestID: f.RequestID, Raw: raw}), nil
	case "command_lifecycle":
		return one(messageStateEvent(f, raw)), nil
	case "rate_limit_event":
		return one(rateLimitEvent(f, raw)), nil
	case "conversation_reset":
		// SessionID is the id that just died, and it is the whole payload:
		// the successor is not on this frame, it arrives on the next one.
		return one(Event{Kind: KindSessionReset, SessionID: f.SessionID, Raw: raw}), nil
	default:
		return one(Event{Kind: KindUnknown, SessionID: f.SessionID, Text: f.Type, Raw: raw}), nil
	}
}

// partialEvent is the tokens of an assistant block that is still being
// written, and nothing for every other shape a stream_event carries.
//
// Returning no events is the ordinary outcome here rather than a degradation:
// six of the seven streaming types describe a block that arrives complete on
// the assistant frame behind it, and an event for one would be a second
// account of the same words. KindUnknown is wrong for the same reason - these
// are frames Wake models and declines, not frames it failed to read.
//
// **It carries no Raw**, alone among everything this file decodes. Raw pins
// the whole line for the life of the event, and a partial is one token: at the
// corpus's median 43.5 output tokens a second across thirty agents that is
// ~1,300 lines a second held alive to show a preview that is replaced within
// the turn. Nothing may read it either - a partial is dropped, never stored.
func partialEvent(f wireFrame) []Event {
	// A subagent's tokens are dropped rather than attributed, for the reason
	// spelled out below - checked once, ahead of both branches, because it is
	// the same ruling about both.
	if f.ParentToolUseID != "" {
		return nil
	}
	// An event that is not a stream event's object (absent, null, a string, a
	// mistyped field) is nothing, as every shape this does not draw is.
	var se wireStreamEvent
	if json.Unmarshal(f.StreamEvent, &se) != nil {
		return nil
	}
	switch se.Type {
	case streamMessageDelta:
		return turnTokensEvent(f.SessionID, se.Usage)
	case streamMessageStart:
		// The boundary and nothing else - see KindMessageStart for why its own
		// usage is left alone.
		return one(Event{Kind: KindMessageStart, SessionID: f.SessionID})
	}
	if se.Type != streamContentBlockDelta {
		return nil
	}
	d := se.Delta
	if d == nil || d.Type != streamTextDelta || d.Text == "" {
		return nil
	}
	return one(Event{Kind: KindPartialText, SessionID: f.SessionID, Text: d.Text})
}

// turnTokensEvent is what one message of a turn produced, and nothing else.
//
// A zero is no event rather than a zero figure: a message that produced nothing
// says nothing about the turn, and a consumer holding "0" cannot tell it from
// "not said yet" - which is the distinction every count on this wire is
// careful about.
//
// The dropped subagent case is partialEvent's, checked before this is reached:
// a subagent's turn is not the one on screen, exactly as its text and its tool
// calls are not.
func turnTokensEvent(sessionID string, u *wireStreamUsage) []Event {
	if u == nil || u.OutputTokens <= 0 {
		return nil
	}
	return one(Event{
		Kind:      KindTurnTokens,
		SessionID: sessionID,
		Session:   &SessionFacts{TurnOutputTokens: u.OutputTokens},
	})
}

// DecodeTranscriptLine decodes one line of claude's **on-disk** transcript.
//
// That file is a different format from the stream: camelCase keys, a dozen
// fields stdout never carries, and record types (`custom-title`,
// `queue-operation`, `attachment`) that exist only on disk. But the two agree
// on the part Wake reads - `type`, and the Anthropic `message` under it - so
// this is a filter in front of DecodeLine rather than a second decoder. The one
// attachment it reads is a message claude took up mid-turn, handed to DecodeLine
// as the user line it was written as (Event.Absorbed). A
// second decoder is the parallel implementation this package exists to prevent,
// and it would drift on exactly the block shapes that are hardest to get right.
//
// It reads no session id. The on-disk key is `sessionId` where the stream's is
// `session_id`, and the caller knows which session's file it opened - stamping
// it there is one fact in one place rather than two spellings in the airlock.
//
// A sidechain line is a subagent's; dropped here, kept by DecodeSidechainLine.
// It reads two keys only the line knows - the exception above: `timestamp`, so
// the room can interleave several transcripts (a record with no readable time
// keeps its turn and loses only the stamp; see Event.At), and the record's
// `uuid`, so it can tell a fork's copied record from a new one (MessageID).
func DecodeTranscriptLine(line []byte) ([]Event, error) { return decodeTranscript(line, false) }

// decodeTranscript is the shared body; keepSidechain true is DecodeSidechainLine's (workflow.go).
func decodeTranscript(line []byte, keepSidechain bool) ([]Event, error) {
	var f struct {
		Type      string `json:"type"`
		UUID      string `json:"uuid"`
		Sidechain bool   `json:"isSidechain"`
		Timestamp string `json:"timestamp"`
		// On-disk markers of lines that are not conversation, dropped: a failed turn's
		// synthetic frame (see KindAPIError), which would restore as agent speech, and
		// a line claude wrote (claudeOwnMarks) as the operator's turn. isApiErrorMessage
		// is is_api_error_message on the stream.
		APIError bool `json:"isApiErrorMessage"`
		// A compaction's summary: claude's record of the context it dropped, never a typed turn.
		CompactSummary bool `json:"isCompactSummary"`
		claudeOwnMarks
		Origin struct {
			Kind string `json:"kind"`
		} `json:"origin"`
		Attachment json.RawMessage `json:"attachment"`
	}
	if err := json.Unmarshal(line, &f); err != nil {
		return nil, fmt.Errorf("decode transcript line: %w", err)
	}
	if f.APIError || (f.Sidechain && !keepSidechain) {
		return nil, nil
	}
	if f.Origin.Kind == "task-notification" { // a background task's ending starts a turn of claude's own
		return notificationStart(f.Type, f.UUID, f.Timestamp, f.Sidechain), nil
	}
	// The record's own uuid rides every event it decodes to: a fork copies it,
	// and on a turn Wake sent it is the one Wake stamped. See Event.MessageID.
	id, absorbed := f.UUID, false
	switch {
	case f.Type == "attachment":
		q, ok, err := queuedPrompt(f.Attachment)
		if err == nil && ok {
			// Its content as the user line it was written as, through DecodeLine.
			line, err = json.Marshal(q.asUserLine())
		}
		if err != nil {
			return nil, fmt.Errorf("decode transcript line: queued command: %w", err)
		}
		if !ok {
			return nil, nil
		}
		id, absorbed = q.SourceUUID, true
	case f.Type != "assistant" && f.Type != "user":
		return nil, nil
	}
	events, err := DecodeLine(line)
	if err != nil {
		return events, err
	}
	at, tErr := time.Parse(time.RFC3339, f.Timestamp)
	for i := range events {
		events[i].MessageID, events[i].Absorbed = id, absorbed
		// Not on a claimed record: its text becomes the turn claude started (claudesTurn), which keeps its effect.
		events[i].Generated = events[i].Generated || (f.Type == "user" && f.CompactSummary && !f.claimed())
		if tErr == nil {
			events[i].At = at
		}
	}
	if f.claimed() { // a line claude wrote is never the operator's turn unless a decoder claimed it (injected-meta.jsonl)
		events = f.claudesTurn(events, f.Origin.Kind == "peer" && !f.Sidechain)
	}
	return events, nil
}

// DecodeTranscriptNode reads only the tree structure of one on-disk
// transcript line - identity, parentage, rewind markers - for the active-branch
// reconstruction in daemon/history.go. It decodes no message content;
// DecodeTranscriptLine still does that for the lines the walk keeps. ok is
// false for a line that carries no uuid and is not a rewind marker - a
// queue-operation, a latch, and the rest of the on-disk-only records that
// are neither - and for a sidechain line, the same as DecodeTranscriptLine
// and for the same reason: a subagent's line is not the tree the operator's
// conversation lives on, and letting one in could make the walk pick a
// subagent leaf as the active one.
func DecodeTranscriptNode(line []byte) (TranscriptNode, bool) {
	var f struct {
		Type              string `json:"type"`
		UUID              string `json:"uuid"`
		ParentUUID        string `json:"parentUuid"`
		LogicalParentUUID string `json:"logicalParentUuid"`
		Rewound           bool   `json:"rewound"`
		LeafUUID          string `json:"leafUuid"`
		Sidechain         bool   `json:"isSidechain"`
		// any rather than string: only a queued_command's is read, and an
		// attachment of another shape must not cost its node.
		Attachment struct {
			SourceUUID any `json:"source_uuid"`
		} `json:"attachment"`
	}
	if err := json.Unmarshal(line, &f); err != nil {
		return TranscriptNode{}, false
	}
	if f.Sidechain {
		return TranscriptNode{}, false
	}
	if f.Type == "last-prompt" {
		return TranscriptNode{Kind: f.Type, Rewound: f.Rewound, LeafUUID: f.LeafUUID}, f.Rewound
	}
	if f.UUID == "" {
		return TranscriptNode{}, false
	}
	source, _ := f.Attachment.SourceUUID.(string)
	return TranscriptNode{UUID: f.UUID, ParentUUID: f.ParentUUID, LogicalParentUUID: f.LogicalParentUUID, Kind: f.Type, Source: source}, true
}

func one(ev Event) []Event { return []Event{ev} }

// systemEvent is lifecycle chatter and the few frames inside it a reader
// should be told about.
//
// Text stays the raw subtype - the passthrough is deliberate and the set is
// open, so an unmodelled subtype arrives as a system event rather than
// degrading. Notice is the resolved half: the few subtypes worth showing a
// reader, named in Wake's vocabulary. See Notice for why the resolution is
// behind the airlock and not in a renderer.
//
// permission_denied also carries a human string in Message; it is the
// after-the-fact report, not the ask - see KindPermissionRequest.
// PermissionMode rides through unresolved. init is the only subtype that
// carries one, so it is empty everywhere else without needing a branch, and
// what it means is the reader's ruling rather than this decoder's - see
// Event.PermissionMode.
func systemEvent(f wireFrame, raw json.RawMessage) Event {
	ev := Event{
		Kind:           systemKind(f),
		SessionID:      f.SessionID,
		Text:           systemText(f),
		Notice:         apiRetryNotice(f, systemNoticeFor(f)),
		PermissionMode: f.PermissionMode,
		Raw:            raw,
		Session:        initFacts(f),
		Task:           taskUpdate(f),
		Retry:          retryOf(f),
	}
	// Only a successful compaction's boundary carries a summary. See CompactSummary.
	if m := f.CompactMetadata; m != nil {
		ev.Compaction = &CompactSummary{Trigger: m.Trigger, PreTokens: m.PreTokens, PostTokens: m.PostTokens, Dropped: m.Dropped, DurationMs: m.DurationMs}
	}
	return ev
}

// systemNoticeFor resolves a system frame to its notice. It reads the payload
// for the one subtype the map cannot tell apart: a compaction brackets its work
// with two status frames - the start carries statusCompacting, the end a
// compact_result - so each earns its own notice while every other status frame
// earns none. The end keys on compact_result and not on the compact_boundary
// the map resolves, because a failed compaction emits the former and never the
// latter (slash-commands.jsonl).
func systemNoticeFor(f wireFrame) Notice {
	if f.Subtype == subtypeStatus {
		switch {
		case f.Status == statusCompacting:
			return NoticeCompacting
		case f.CompactResult != "":
			return NoticeCompacted
		}
	}
	return systemNotice[f.Subtype]
}

// taskUpdate is the dispatch lifecycle a system frame reports, and nil for
// every subtype that reports none - which is all but four of them.
//
// The fields are read unconditionally within those four because absent decodes
// to the zero value and every zero here already means "this frame did not
// say", and Kind is read once and reused rather than resolved twice.
func taskUpdate(f wireFrame) *TaskUpdate {
	phase, ok := taskPhases[f.Subtype]
	if !ok {
		return nil
	}
	// A frame that names no outcome is no ending: task_updated also patches
	// is_backgrounded, and reading that as the end drops a running shell. Nor is
	// a subagent's notice that it is waiting on its own work (subagentWaiting).
	unnamed := f.Status == "" && (f.Patch == nil || f.Patch.Status == "")
	if phase == TaskEnded && (unnamed || waitingNotice(f.Summary)) {
		phase = TaskProgress
	}
	kind := taskKind(f.TaskType)
	return &TaskUpdate{
		ID:       f.TaskID,
		Parent:   f.ParentTaskID,
		Dispatch: f.ToolUseID,
		Kind:     kind,
		Phase:    phase,
		Status:   taskStatus(phase, f),
		Label:    f.Description,
		Type:     f.SubagentType,
		Tool:     f.LastToolName,
		Tokens:   taskTokens(f.Usage),
		Elapsed:  taskElapsed(f.Usage),
		Workflow: workflowOf(f, kind),
	}
}

// taskStatus is how the task ended, and TaskRunning for a frame that is not an
// ending. The two terminal frames carry the word in two different places and
// neither can stand in for the other, so both are read and whichever is
// present wins.
//
// A phase of TaskEnded with a word this build does not recognise is
// TaskStatusUnknown rather than TaskDone: the frame said the task stopped
// happening, not that it succeeded.
func taskStatus(phase TaskPhase, f wireFrame) TaskStatus {
	if phase != TaskEnded {
		return TaskRunning
	}
	word := f.Status
	if f.Patch != nil && f.Patch.Status != "" {
		word = f.Patch.Status
	}
	if s, ok := taskStatuses[word]; ok {
		return s
	}
	return TaskStatusUnknown
}

// taskTokens and taskElapsed read the *task* half of a usage object. See
// wireUsage: one wire key carries two disjoint payloads, and these two are the
// only readers of the second.
func taskTokens(u *wireUsage) int {
	if u == nil {
		return 0
	}
	return u.TotalTokens
}

func taskElapsed(u *wireUsage) time.Duration {
	if u == nil {
		return 0
	}
	return time.Duration(u.DurationMS) * time.Millisecond
}

// workflowSnapshotOf resolves one workflow_progress array into a snapshot,
// and nil when the frame carried none - every task_progress but the ones
// that changed the phase or agent list.
func workflowSnapshotOf(items []wireWorkflowItem) *WorkflowSnapshot {
	if items == nil {
		return nil
	}
	s := &WorkflowSnapshot{}
	for _, it := range items {
		switch it.Type {
		case workflowPhaseItem:
			s.Phases = append(s.Phases, WorkflowPhase{Index: it.Index, Title: it.Title})
		case workflowAgentItem:
			ag := WorkflowAgent{Index: it.Index, Phase: it.PhaseIndex, Label: it.Label, AgentID: it.AgentID,
				Model: it.Model, State: WorkflowAgentUnknown, StateWord: it.State, Error: it.Error,
				Tokens: it.Tokens, ToolCalls: it.ToolCalls, Duration: time.Duration(it.DurationMs) * time.Millisecond,
				Prompt: it.PromptPreview, Result: it.ResultPreview}
			if state, ok := workflowAgentStates[it.State]; ok {
				ag.State, ag.StateWord = state, "" // the word is kept only when nothing resolves it
			}
			s.Agents = append(s.Agents, ag)
		}
	}
	return s
}

// workflowOf is a task frame's workflow half, and nil on every frame that
// says nothing about one - every task frame but a workflow's task_started, a
// task_progress carrying a snapshot, and the task_updated that ends one.
func workflowOf(f wireFrame, kind TaskKind) *WorkflowUpdate {
	w := WorkflowUpdate{Progress: workflowSnapshotOf(f.WorkflowProgress)}
	if kind == TaskWorkflow {
		w.Name, w.Script = f.WorkflowName, f.Prompt
	}
	if f.Patch != nil {
		w.Error = f.Patch.Error
	}
	if w == (WorkflowUpdate{}) {
		return nil
	}
	return &w
}

// taskSet is the live set background_tasks_changed carries, and nil on every
// other frame. It is deliberately not folded into taskUpdate: that frame
// reports no phase, no status and no dispatch for any of its members, so a
// TaskUpdate built from one would claim three things nothing said.

// initFacts is the model an init frame names, and nil for any other system
// frame. Only init carries one; reading f.Model unconditionally would stamp an
// empty model onto every other system subtype.
func initFacts(f wireFrame) *SessionFacts {
	// Either fact is enough: this says what the wire said, and a frame naming
	// one of the two is not a frame naming neither.
	if f.Subtype != subtypeInit || (f.Model == "" && f.Cwd == "") {
		return nil
	}
	return &SessionFacts{
		Model: f.Model, Dir: f.Cwd,
		KeySource:     f.APIKeySource,
		MCPServers:    mcpServers(f.MCPServers),
		SlashCommands: nonEmpty(f.SlashCommands),
		Agents:        nonEmpty(f.Agents),
	}
}

// mcpServers is the wire's rows as Wake's, and nil for a frame that named none.
//
// Nil rather than an empty slice: "this session holds no MCP servers" and "no
// init has arrived yet" must not be two different values that render the same,
// and the first is the ordinary case.
func mcpServers(rows []wireMCPServer) []MCPServer {
	if len(rows) == 0 {
		return nil
	}
	out := make([]MCPServer, 0, len(rows))
	for _, r := range rows {
		out = append(out, MCPServer{Name: r.Name, State: r.Status})
	}
	return out
}

// resultFacts is how full the context is after a turn, and nil for a result
// that did not account for one.
//
// The window is looked up by the model the frame names, but a result frame
// carries none across the whole corpus, so the fallback resolves it: the
// largest window among the entries. That fixes the false 0% a failover leaves
// (a stale small window under a growing level); the inverse, a failover onto the
// smaller model, is overstated instead - the "a failover is invisible" blind
// spot in docs/notes/deferred.md, since no wire signal names a result's model.
func resultFacts(f wireFrame) *SessionFacts {
	if f.Usage == nil {
		return nil
	}
	// The context level is the input side of the turn's *final* API call, not
	// the top-level usage - which sums input across every tool-use round-trip,
	// over-reporting by roughly the call count on a multi-tool turn.
	// usage.iterations' last element is that final call; the corpus omits it
	// only when the turn produced no usage - a no-op or an interrupted turn,
	// both carrying a zero top-level sum - so the fallback is exact there.
	level := f.Usage.InputTokens + f.Usage.CacheCreationTokens + f.Usage.CacheReadTokens
	if n := len(f.Usage.Iterations); n > 0 {
		it := f.Usage.Iterations[n-1]
		level = it.InputTokens + it.CacheCreationTokens + it.CacheReadTokens
	}
	facts := SessionFacts{
		Model:         f.Model,
		ContextTokens: level,
		OutputTokens:  f.Usage.OutputTokens,
	}
	if m, ok := f.ModelUsage[f.Model]; ok {
		facts.ContextWindow = m.ContextWindow
	} else {
		// No top-level model to key on (every recorded result frame): take the
		// largest entry, so a failover keeps the running window over the fallback's.
		for _, m := range f.ModelUsage {
			facts.ContextWindow = max(facts.ContextWindow, m.ContextWindow)
		}
	}
	return withSpend(facts, f.ModelUsage)
}

// messageStateEvent reports what became of a message Wake sent.
//
// No degradation for a missing State, unlike the control frames either side
// of it in DecodeLine: a control frame keeps its identity in its nested body,
// so a body-less one is unrecognizable, while this frame's identity is its
// top-level type. A state Wake cannot read is an empty Text on a message
// state, the same ruling rateLimitEvent gets.
func messageStateEvent(f wireFrame, raw json.RawMessage) Event {
	return Event{
		Kind:       KindMessageState,
		SessionID:  f.SessionID,
		MessageID:  f.CommandUUID,
		Text:       f.State,
		LoopWakeup: f.WakeupSource == wakeupLoop,
		Raw:        raw,
	}
}

// rateLimitEvent reports quota status. A frame with no rate_limit_info at all
// still arrives, carrying an empty status - see messageStateEvent for why a
// payload-less frame of a self-identifying type is not a degraded frame.
func rateLimitEvent(f wireFrame, raw json.RawMessage) Event {
	var status string
	if f.RateLimit != nil {
		status = f.RateLimit.Status
	}
	return Event{
		Kind:         KindRateLimit,
		SessionID:    f.SessionID,
		Text:         status,
		Notice:       rateLimitNotice(status),
		SessionUsage: planUsage(f.RateLimit),
		Raw:          raw,
	}
}

// controlRequestEvent decodes the permission ask. Anything that is not
// can_use_tool still blocks the process, so it keeps its RequestID even
// though Phase 1 has no answer for it.
func controlRequestEvent(f wireFrame, raw json.RawMessage) Event {
	ev := Event{
		Kind:      KindUnknown,
		SessionID: f.SessionID,
		RequestID: f.RequestID,
		Text:      f.Type,
		Raw:       raw,
	}
	if f.Request == nil {
		return ev
	}
	if f.Request.Subtype != "can_use_tool" {
		ev.Text = f.Request.Subtype
		return ev
	}
	ev.Kind = KindPermissionRequest
	ev.Text = f.Request.Description
	ev.Tool = toolCall(f.Request.ToolUseID, f.Request.ToolName, f.Request.Input)
	// What this ask wants from the operator, and it is not knowable from the
	// subtype: the same can_use_tool carries all three. See AskKind for which,
	// and ToolCall.Ask for what - a client cannot answer a question without
	// both, since the answer is keyed on the question's own text.
	ev.Ask = askKind(f.Request)
	ev.Tool.Ask = askDetail(ev.Ask, f.Request.Input)
	if f.Request.AgentID != "" {
		// A subagent is asking. The envelope names no parent_tool_use_id, so
		// this is the Agent half of the two identifier spaces and Dispatch
		// stays empty - see Subagent.
		ev.Subagent = &Subagent{Agent: f.Request.AgentID}
	}
	return ev
}

// messageEvents decodes an assistant or user frame, branching on the two
// places the wire is polymorphic before it can fail on either.
func messageEvents(f wireFrame, raw json.RawMessage) []Event {
	base := frameEvent(f, raw)

	// A failed turn is a synthetic assistant frame; pulled out before the text
	// path renders the API's message under the agent's name. See KindAPIError.
	if f.IsAPIErrorMessage {
		base.Kind, base.Text, base.Notice = KindAPIError, apiErrorText(f.Message), f.apiNotice()
		return one(base)
	}

	if !isJSONObject(f.Message) {
		base.Kind, base.Text, base.Notice = frameText(f.Type, jsonString(f.Message))
		return one(base)
	}
	var m wireMessage
	if err := json.Unmarshal(f.Message, &m); err != nil {
		base.Kind, base.Text = KindUnknown, f.Type
		return one(base)
	}
	// The native /goal lifecycle, recognised before the text path renders its
	// synthetic announcement or Stop-hook feedback as prose. See goalOp, KindGoal.
	if op, ok := goalOp(f.Type, m); ok {
		base.Kind, base.Goal = KindGoal, &op
		return one(base)
	}
	if isResumeClose(m) {
		return nil
	}
	if !isJSONArray(m.Content) {
		// Compaction summaries, <local-command-stdout>, a peer's
		// <cross-session-message> and bash mode's records all land here as string content.
		text := unwrapSkillCall(jsonString(m.Content))
		if body, name, ok := crossSession(f.Type, text); ok {
			base = peerEvent(base, body, name)
			return one(base)
		}
		// A `!cmd` record: claude's bash mode, or Wake's own bang. Not a typed turn.
		if block, ok := shellRecord(text); ok && f.Type == "user" {
			base.Kind, base.Text, base.Echoed, base.Shell = KindUserText, block, true, true
			return one(base)
		}
		if f.Type == "user" && (isLocalCommandPlumbing(text) || (f.IsSynthetic && isAgentMessage(text))) {
			return nil
		}
		base.Kind, base.Text, base.Notice = frameText(f.Type, text)
		base.Generated = f.Type == "user" && isLocalCommandStdout(text)
		return one(base)
	}
	// Decoded one block at a time rather than into []wireBlock, which is
	// all-or-nothing: one block whose shape collides with wireBlock would
	// otherwise collapse the whole frame to a single content-free
	// KindUnknown and discard the assistant's real prose alongside it.
	var raws []json.RawMessage
	if err := json.Unmarshal(m.Content, &raws); err != nil || len(raws) == 0 {
		base.Kind, base.Text = KindUnknown, f.Type
		return one(base)
	}
	return blockEvents(f, raws, raw, m.Model == syntheticModel)
}

func blockEvents(f wireFrame, raws []json.RawMessage, raw json.RawMessage, synthetic bool) []Event {
	evs := make([]Event, 0, len(raws))
	for _, rb := range raws {
		ev := blockEvent(f, rb, raw)
		ev.LocalCommand = synthetic // Claude's own reply to a local command, which ran no inference
		evs = append(evs, ev)
	}
	return evs
}

// blockEvent decodes one content block. A block that fails to decode
// degrades to KindUnknown on its own, leaving its siblings intact.
func blockEvent(f wireFrame, rb, raw json.RawMessage) Event {
	ev := frameEvent(f, raw)

	var b wireBlock
	if err := json.Unmarshal(rb, &b); err != nil {
		ev.Kind, ev.Text = KindUnknown, blockType(rb, f.Type)
		return ev
	}
	switch b.Type {
	case blockTypeText:
		ev.Kind, ev.Text, ev.Notice = frameText(f.Type, b.Text)
	case blockTypeThinking:
		ev.Kind, ev.Text = KindThinking, b.Thinking
	case blockTypeImage:
		// An image on a user message, read back off a transcript. The bytes
		// are not carried up - a transcript has no way to draw one - so this is
		// the placeholder that keeps a reopened conversation from rendering the
		// image as nothing. See CLAUDE.md's image ruling and the findings note.
		ev.Kind, ev.Text = KindUserText, ImagePlaceholder
	case blockTypeToolUse:
		ev.Kind = KindToolUse
		ev.Tool = toolCall(b.ID, b.Name, b.Input)
	case blockTypeToolResult:
		ev.Kind = KindToolResult
		ev.Tool = &ToolCall{ID: b.ToolUseID, IsError: b.IsError}
		ev.Text = toolResultText(b.Content)
		if ev.Subagent == nil {
			// Only when the frame is not itself forwarded. A forwarded one
			// carrying a dispatch's result is a subagent's own dispatch
			// (subagent-nested.jsonl:56, which carries no tool_use_result):
			// the speaker attribution wins and the body is drawn, the one
			// place the outer subagent's pane shows what its child reported,
			// since the child's own frames are filed under the child's row.
			ev.Subagent = dispatchReceipt(f, b)
		}
	default:
		ev.Kind, ev.Text = KindUnknown, b.Type
	}
	return ev
}

// frameEvent seeds an event with what every event from a frame shares: Echoed,
// the subagent attribution and the record's uuid are frame-level, so a frame
// producing several blocks marks them all - see Event.Echoed, Subagent, MessageID.
func frameEvent(f wireFrame, raw json.RawMessage) Event {
	return Event{
		SessionID: f.SessionID,
		MessageID: f.UUID,
		Echoed:    f.IsReplay || f.IsSynthetic,
		Subagent:  forwardedSubagent(f),
		Raw:       raw,
	}
}

// frameText picks the kind for a run of text, cleans it, and resolves the one
// notice that can only be read off the content.
//
// The unwrapping is here rather than in a renderer because the markers are
// pure wire format with no argument on the other side - the first row of the
// airlock ruling. Only the user's side is unwrapped: that is the only side of
// the transcript the envelope has ever appeared on.
//
// The notice is the same argument one step further. Claude's abort marker is
// an ordinary user frame whose *text* is the only thing that identifies it, so
// resolving it anywhere else would mean a renderer comparing against a wire
// literal - and getting it wrong means drawing Claude's abort notice as
// something the operator typed. See interruptNotice.
func frameText(frameType, text string) (EventKind, string, Notice) {
	kind := textKind(frameType)
	if kind == KindUserText {
		text = stripLocalCommandStdout(text)
	}
	return kind, text, interruptNotice(kind, text)
}

// blockType recovers a block's own type when the rest of the block fails to
// decode, so a field collision elsewhere does not also cost us its name.
// Falls back to the frame type for a block that is not an object at all.
func blockType(rb json.RawMessage, fallback string) string {
	var probe struct {
		Type string `json:"type"`
	}
	if err := json.Unmarshal(rb, &probe); err == nil && probe.Type != "" {
		return probe.Type
	}
	return fallback
}

// textKind separates the user's side of the transcript from the agent's.
// Folding them together would render a compaction summary as agent speech.
func textKind(frameType string) EventKind {
	if frameType == "user" {
		return KindUserText
	}
	return KindAssistantText
}
