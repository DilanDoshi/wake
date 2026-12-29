package daemon

import (
	"cmp"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// noConversationYet is why a parent cannot be forked for want of a transcript, or "".
//
// A fork is `--resume <parent> --fork-session`, and claude exits 1 on an id with no
// transcript ("No conversation found"). It writes one on a session's first turn - a
// fork's too, so a fork that has taken none has none (BUG-92) - and a /clear starts
// a new conversation that has none until its first turn. The one lookup
// (transcriptPath: the reopen asks it directly, the park book's index through its
// `lookup`), asked of the conversation the fork would copy.
func noConversationYet(p rpc.SessionStatus) string {
	if _, ok := transcriptPath(cmp.Or(p.Conversation, p.ID)); ok {
		return ""
	}
	return cmp.Or(p.Name, p.ID) + " has no conversation to fork yet: send it a message first."
}
