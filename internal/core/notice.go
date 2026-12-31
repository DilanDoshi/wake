package core

// Notice is an event a reader should be told about, named in Wake's
// vocabulary rather than Claude's.
//
// This is the narrowed half of the airlock ruling, and the narrowing is the
// point. KindSystem's Text is a deliberate passthrough - the subtype set is
// open, so an unmodelled subtype must still arrive as a system event rather
// than degrade - but a *presentation* allowlist keyed on those raw subtypes
// is a category, not an enumeration: it grows by one map entry per subtype
// with no review, and the subagent corpus alone lands 56 more of them.
//
// So the decoder keeps the passthrough (Text is still the raw subtype) and
// the *label* is resolved here, into a closed set of Wake's own words. A
// renderer maps Notice values to glyphs and English; it never sees a wire
// subtype. Showing a new one therefore costs a constant in this file and a
// review of it, which is the price the ruling's bottom two rows were missing.
type Notice string

const (
	// NoticeContextCompacted is the conversation being summarised to fit. It is
	// the compact_boundary that lands *after* a successful compaction, and it is
	// the transcript label - distinct from the two below, which bracket the work
	// while it runs so a reader can draw a "compacting…" status line.
	NoticeContextCompacted Notice = "context_compacted"

	// NoticeCompacting and NoticeCompacted bracket a compaction. Both ride a
	// system/status frame - the start carries status:"compacting", the end
	// carries a compact_result - so the pair is resolved from the payload rather
	// than the shared subtype. The end keys on compact_result and *not* on the
	// boundary above, because a failed compaction emits a compact_result and no
	// boundary at all (slash-commands.jsonl). See systemEvent.
	NoticeCompacting Notice = "context_compacting"
	NoticeCompacted  Notice = "context_compacted_done"

	// NoticeToolDenied is the after-the-fact report that a tool call was
	// refused - not the ask, which is KindPermissionRequest.
	NoticeToolDenied Notice = "tool_denied"

	// NoticeRateLimited is quota exhaustion, and it is resolved only for a
	// status that is *not* the benign one: the single value every recorded
	// sample carries means nothing is wrong, and drawing it is chrome.
	// Event.Text still carries the status itself.
	NoticeRateLimited Notice = "rate_limited"

	// NoticeAPIError rides a KindAPIError for a login the API refused, so the UI
	// raises a pop-up rather than a transcript line and marks the session for a
	// new process. Text is the API message.
	NoticeAPIError Notice = "api_error"

	// NoticeTurnFailed rides a KindAPIError of any other named kind - a rejected
	// request, a model that does not exist. It fails one turn and the next send
	// retries, so the UI tells it and neither marks nor parks.
	NoticeTurnFailed Notice = "turn_failed"

	// NoticeUsageLimit rides a KindAPIError that is a session or weekly usage
	// limit. Unlike every other failed turn it recovers on its own when the quota
	// resets, so it neither parks the agent nor asks for /reauth.
	NoticeUsageLimit Notice = "usage_limit"

	// NoticeAPIUnreachable rides a KindAPIError for a turn the API never answered
	// - the connection lost, the machine asleep, an overload - after claude's own
	// retries. It recovers once the API answers again, so like a usage limit it
	// neither parks the agent nor asks for /reauth; the daemon resumes it.
	NoticeAPIUnreachable Notice = "api_unreachable"

	// NoticeAPIRetrying rides a KindSystem for each of claude's own retries of a
	// request the API did not answer - the connection gone, an overload - before
	// it gives the turn up. Event.Retry carries the count and the pause, so a
	// reader can say claude is retrying where a working line would say nothing.
	// A 401 retry is not one: it rides KindAPIError as NoticeAPIError.
	NoticeAPIRetrying Notice = "api_retrying"

	// NoticeTurnInterrupted is Claude's own account of a turn Wake aborted.
	//
	// It is the one notice resolved from a frame's *content* rather than from
	// a subtype, because that is the only place the fact appears: the marker
	// arrives as an ordinary user frame carrying neither isReplay nor
	// isSynthetic, with the same key set a genuine user turn has. Nothing else
	// on it says the human did not type it, so a view that trusts the frame
	// draws Claude's abort notice under the operator's own name - and does it
	// on every interrupt, which is about to be the most common thing anyone
	// does here.
	NoticeTurnInterrupted Notice = "turn_interrupted"

	// NoticeQuestionAnswered and NoticeQuestionCancelled are the room's record
	// that the operator resolved an agent's question - answered, or refused.
	//
	// Unlike every notice above they are authored above the airlock (internal/ui
	// when it settles a question card), never decoded from a frame - the way
	// Event.FromRoom is set by the App rather than the decoder. So the group chat
	// shows the ask closing rather than its own warn line going stale. See
	// internal/ui/cardroom.go.
	NoticeQuestionAnswered  Notice = "question_answered"
	NoticeQuestionCancelled Notice = "question_cancelled"

	// NoticeAutoResumed rides the "continue" the daemon writes to an agent a
	// usage limit stopped, once a login elsewhere or the reset lifts it, or an
	// unreachable API stopped, once the connection is back, or one a ⌃Q left
	// mid-turn, once the fleet is reopened - Wake's words, not the operator's.
	// Authored above the airlock like the two above, live by the daemon and on
	// restore from the uuid it stamped (rpc.MessageResumed, beside
	// rpc.MessageReconnected or rpc.MessageReopened for the others).
	NoticeAutoResumed Notice = "auto_resumed"

	// NoticeLoginNotReady is the daemon's word that a resume a login made reached a
	// process that could not take the new login yet ("Not logged in", or the old
	// account's limit again), and when it will try again: Event.Retry carries the
	// try that failed, how many it makes, and the wait before the next - none left
	// when the wait is zero. A KindSystem the daemon authors, with no frame behind
	// it (internal/daemon/loginretry.go).
	NoticeLoginNotReady Notice = "login_not_ready"

	// NoticeManagerStarted is main chat's line for an agent the manager started in
	// a directory the fleet had no agent in (owner's 2026-12-19 ruling), read off
	// the manager's own spawn_agent answer (ManagerStart), never off a frame.
	NoticeManagerStarted Notice = "manager_started"

	// NoticeSendFailed is main chat's line for a SendMessage it drew from the call
	// that came back refused, or with anything but the delivery receipt: Text is
	// what the result said. Authored above the airlock, never decoded from a frame
	// (internal/ui/sendfailed.go).
	NoticeSendFailed Notice = "send_failed"
)
