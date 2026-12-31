package main

import (
	"cmp"
	"fmt"
	"os"

	"github.com/google/uuid"
)

// scriptClears is the agent a /clear is tried against: it ends the conversation it
// is in and carries on in a new one, as claude does - a conversation_reset naming
// the id that died, then the first frame under the successor, whose transcript it
// leaves on disk so the new conversation can be forked and woken.
const scriptClears = "clears"

// clearedMarker is the first thing the new conversation says.
const clearedMarker = "a fresh conversation"

func fakeAgentClears(sid string) int {
	// A woken session is told its id by --resume alone.
	sid = cmp.Or(sid, agentArg(os.Args, "--resume"))
	sayText(sid, "ready")
	sayResult(sid)

	for line := range agentStdin() {
		text, ok := userTextOf(line)
		switch {
		case !ok, text == wakeModelProbe:
		case text == "/clear":
			next := uuid.NewString()
			if projects := os.Getenv("WAKE_PROJECTS"); projects != "" {
				_ = writeFakeTranscript(projects, next)
			}
			fmt.Printf(`{"type":"conversation_reset","session_id":%q,"new_conversation_id":%q,"trigger":"clear"}`+"\n", sid, next)
			sid = next
			sayText(sid, clearedMarker)
			sayResult(sid)
		default:
			sayText(sid, heardPrefix+text)
			sayResult(sid)
		}
	}
	return 0
}
