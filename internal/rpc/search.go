package rpc

// Searching the fleet's conversations, asked of the daemon. Declared here, with
// peers.go's reason: wire.go was at the file-size hard max.
//
// A FrameSearch carries the query in Text and a RequestID of the client's choosing;
// the daemon answers with FrameSearchReply snapshots under that RequestID until one
// says Done. A new FrameSearch from the same client replaces the one in flight, and
// an empty Text only cancels. See internal/daemon/search.go.

import (
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	FrameSearch      = "search"       // client → daemon: Text is the query; empty cancels
	FrameSearchReply = "search_reply" // daemon → client: SearchFrame, a snapshot of what the read has found
)

// SearchMinRunes is the shortest term a query may be built on: one letter would pass every
// line of every transcript. The daemon refuses a query with none, and a window does not ask.
const SearchMinRunes = 2

// SearchFrame is FrameSearchReply's payload, on Frame.Search. Each reply is the whole
// answer so far, not a delta: a window can lose frames, and the next one supersedes.
type SearchFrame struct {
	// Hits are the newest matches first, held to the daemon's per-agent and total caps.
	Hits []SearchHit `json:"hits,omitempty"`
	// Capped is whether a cap left matches out: the read stops an agent at its newest few.
	Capped bool `json:"capped,omitempty"`
	// Read of Of is how many agents' transcripts have been read.
	Read int `json:"read,omitempty"`
	Of   int `json:"of,omitempty"`
	// Done is set on the last reply of a search that ran to its end.
	Done bool `json:"done,omitempty"`
}

// SearchHit is one message that holds the query, and where to open it.
type SearchHit struct {
	// SessionID is the agent, by the id the client knows it under.
	SessionID string `json:"session_id"`
	// MessageID is the record's uuid; with SessionID it is the hit's key, one per record.
	MessageID string         `json:"message_id"`
	Kind      core.EventKind `json:"kind"`
	// At is the record's time, zero when its line carried none.
	At time.Time `json:"at,omitzero"`
	// Snippet is a window of the message around the first match, on one line, and Spans
	// are the rune ranges of Snippet each term matched.
	Snippet string   `json:"snippet"`
	Spans   [][2]int `json:"spans,omitempty"`
}
