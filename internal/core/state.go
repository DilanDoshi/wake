package core

// Claude's own word on what a session is doing: system/session_state_changed,
// sent only when CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS is set (agentEnv sets it).
// The ninth airlock file (owner's 2026-12-23 ruling), so no spelling of the frame
// lives outside it. What the frame says that the rest of the stream does not, and
// where it sits, is docs/superpowers/notes/2026-12-23-session-state-findings.md.

// SessionState is one of the words claude uses for what a session is doing. The
// set is open, so a state this build does not know is still decoded as one.
type SessionState string

const (
	SessionRunning        SessionState = "running"
	SessionIdle           SessionState = "idle"
	SessionRequiresAction SessionState = "requires_action"
)

const subtypeSessionState = "session_state_changed"

// withSessionState is ev, a decoded system frame, as the state event it is when
// f names a state, and unchanged otherwise (a frame naming none says nothing).
func withSessionState(ev Event, f wireFrame) Event {
	if f.Subtype != subtypeSessionState || f.State == "" {
		return ev
	}
	ev.Kind, ev.Text = KindSessionState, f.State
	return ev
}

// ClaudeState is what a KindSessionState event says, and "" for any other event.
func (e Event) ClaudeState() SessionState {
	if e.Kind != KindSessionState {
		return ""
	}
	return SessionState(e.Text)
}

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
