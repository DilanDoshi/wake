package rpc

// The `/` menu's second column is what each command does. Claude's own words for
// it ride the initialize handshake, which only the daemon sees, and a report that
// carried them would hold every agent's hundred-odd lines in every window's every
// push. So a window asks for one session's the first time its `/` menu opens, and
// is answered alone (Frame.CommandNotes), once the handshake has answered.
const (
	FrameCommandNotes      = "command_notes"       // client → daemon: SessionID's commands' menu lines
	FrameCommandNotesReply = "command_notes_reply" // daemon → client: SessionID, and Frame.CommandNotes
)
