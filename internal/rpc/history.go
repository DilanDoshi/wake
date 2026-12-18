// The read queries a client can ask about a session's transcript, and their
// reply kinds. Split from wire.go, which owns the frame envelope and the two
// directions it travels, on lifecycle.go's own precedent: wire.go was
// crowding its 800-line hard max, and this is the subject seam - three
// questions about the same on-disk file, each answered by its own reply kind
// rather than by a field on FrameStatusReply's design.

package rpc

const (
	// FrameHistory asks for the conversation a session already had, and
	// FrameHistoryReply answers with it. Two kinds for FrameStatusReply's
	// reason: a client that could not tell an answer from an announcement
	// would seed a conversation from whichever arrived first.
	//
	// The reply carries events rather than transcript lines, so nothing above
	// internal/core sees claude's on-disk format - which is a different format
	// from the stream, and the one internal/daemon/discover.go already fences.
	//
	// A FrameHistory whose MessageID names a record asks for the page before it
	// - the conversation's events that precede that record, under the same bounds
	// as the newest page - and the reply's More says whether older ones remain.
	// The cursor is a record's uuid, which is what a restored event carries as
	// its MessageID; one the conversation does not hold pages to nothing. The reply
	// echoes the cursor as its RequestID, which is how a window knows it is the page
	// it asked for and not a stale one.
	FrameHistory      = "history"       // client → daemon: what did this session say
	FrameHistoryReply = "history_reply" // daemon → client: what it said

	// FrameRoomHistory is the same question asked for the room, and
	// FrameRoomHistoryReply answers it. The daemon reads the same file with the
	// same function; two kinds exist because the *client* keeps a ledger per
	// surface.
	//
	// A conversation is asked about once per session per client, or a second
	// fold would draw it twice. If the room shared that ledger, then opening a
	// conversation for a session the room had already asked about would find
	// the ask spent and leave the pane empty - which is the bug history.go was
	// written to remove, arriving through the feature that reuses it. Two
	// questions about one file, for two surfaces, with two answers.
	FrameRoomHistory      = "room_history"       // client → daemon: what did this session say, for the room
	FrameRoomHistoryReply = "room_history_reply" // daemon → client: what it said
)
