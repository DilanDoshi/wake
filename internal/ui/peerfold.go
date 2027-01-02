package ui

// A peer's cross-session message folds past peerFoldRows, in the room and in a
// conversation, and the pointer under it is the body's own Muted so a fold reads
// as one colour. ⌃E opens it in steps (expandstep.go): a conversation's first press and the
// room's second; a click opens one - the room's by its line
// id (roomexpand.go), a conversation's by peerKey through openTool. An agent's long
// reply folds the room's way too, to replyFoldRows under the same pointer.

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	// peerFoldRows is how many rows of a peer's message show before it folds -
	// enough to read what is being asked, not the whole brief another session wrote.
	peerFoldRows = 3

	// replyFoldRows is how many rows of an agent's long reply show in the room
	// (decisions.md, 2026-12-23): a short paragraph and the list under it, where
	// the two rows it had held one line and the blank under it.
	replyFoldRows = 6

	// replyFoldTail is what a reply's pointer adds: the DM, where a long reply is
	// read in earnest.
	replyFoldTail = " · " + openDMHint

	// peerFoldFormat is the pointer under a fold: the rows it hides, then the press
	// that opens it (expandstep.go's expandCycle.key).
	peerFoldFormat = "⤷ +%s · %s or click to expand"

	// peerKeyPrefix keeps a peer message's click key apart from a tool_use id.
	peerKeyPrefix = "peer:"

	// peerKeyBytes is how much of the digest is kept: far more than the messages
	// of one conversation can collide in.
	peerKeyBytes = 8

	// sentKeyLead marks a send's recipient in its key, so it never collides with
	// an incoming message from a session of the same name.
	sentKeyLead = "→"

	// sentArrow is what a delivery receipt puts before the recipient.
	sentArrow = "→ "

	// peerRelaysMark follows a peer's head, in Muted, when its sender's Claude Code said it had
	// handled content others wrote (Event.RelaysOthers). "May": that is the sender session's
	// state, not a claim about this message.
	peerRelaysMark = " · may relay others' content"
)

// withRelaysMark is a peer's head with the mark after it when the message relays others' content
// and is drawn open - and only if the whole mark fits, since a head cut mid-phrase reads worse
// than none. Nearly every peer line may carry the flag, so the mark appears only where the reader
// has opened one (wake-orch's ruling on the owner's report, 2026-12-16).
func withRelaysMark(head string, ev core.Event, open bool, width int) string {
	if !ev.RelaysOthers || !open {
		return head
	}
	mark := HintStyle.Render(peerRelaysMark)
	if lipgloss.Width(head)+lipgloss.Width(mark) > width {
		return head
	}
	return head + mark
}

// bodyFolds reports whether a drawn peer body has rows to hide: the one measure of a fold, which
// peerFolds, foldRows and the marks of a room line and a conversation block all read.
func bodyFolds(body string) bool { return renderedRows(body) > peerFoldRows }

// peerFolds reports whether a peer's message draws as a pointer at this width.
func peerFolds(text string, width int) bool { return bodyFolds(crossSessionBody(text, width)) }

// peerBody is a peer's message as a conversation draws it: foldRows of its body.
func peerBody(text string, width int, expanded bool) string {
	return foldRows(crossSessionBody(text, width), width, expanded, dmCycle.key(stepPeers))
}

// foldRows is a drawn body whole when it fits peerFoldRows or is expanded, else its
// first peerFoldRows rows under the pointer, which names key - a peer's message, and
// what a room bang printed (roombang.go).
func foldRows(body string, width int, expanded bool, key string) string {
	if expanded || !bodyFolds(body) {
		return body
	}
	return foldWithPointer(body, foldPointer(renderedRows(body)-peerFoldRows, key, "", width), width, peerFoldRows)
}

// foldPointer is the line under a fold: the rows it hides, how to open them (key
// names the press), and tail - what else the reader can do from there - when the
// whole of it fits width: a hint cut mid-phrase reads worse than none.
func foldPointer(hidden int, key, tail string, width int) string {
	line := fmt.Sprintf(peerFoldFormat, plural(hidden, "line"), key)
	if lipgloss.Width(line+tail) > width {
		return line
	}
	return line + tail
}

// peerKey is what a click on a conversation's folded peer message resolves to. A
// live message carries no id of its own, so the key is its sender and words:
// the same words twice open together, which is the same message to read. A send
// is keyed by its recipient and words, apart from an incoming one's.
func peerKey(ev core.Event) string {
	from, text := ev.FromName, ev.Text
	if s := sentOf(ev); s != nil {
		from, text = sentKeyLead+s.To, s.Text
	}
	sum := sha256.Sum256([]byte(from + "\x00" + text))
	return peerKeyPrefix + hex.EncodeToString(sum[:peerKeyBytes])
}

// sentOf is the message one of this conversation's own SendMessage calls carries,
// and nil for any other event - a subagent's send is its own, in its own view.
func sentOf(ev core.Event) *core.PeerSend {
	if ev.Kind != core.KindToolUse || ev.Tool == nil || ev.Subagent != nil {
		return nil
	}
	return ev.Tool.Send
}

// delivered reports whether text is the delivery receipt of a send to s.To, in the
// shape its address form gets: `“summary” → <name> (…)` for a name
// (manager-relay.jsonl), `“summary” → uds:<socket>; …` for a socket
// (send-by-address.jsonl).
func delivered(s *core.PeerSend, text string) bool {
	return s != nil && (strings.Contains(text, sentArrow+s.To+" (") || strings.Contains(text, sentArrow+s.To+"; "))
}
