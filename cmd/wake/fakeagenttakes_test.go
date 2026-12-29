//go:build unix

package main

// scriptTakes is scriptSteers (docs/superpowers/notes/2026-10-02-mid-turn-delivery-findings.md)
// that also takes up its oldest queued line when a file named take appears in
// $WAKE_FAKE_TAKE_DIR, saying so with a `started` lifecycle and a reply: the one
// thing a screen test cannot ask of the stream, since claude reads a queued line
// at its own tool boundary. The test makes the file; the agent polls for it.

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

const scriptTakes = "takes"

// takenPrefix is what the agent says about a line it took up.
const takenPrefix = "took up: "

// fakeTakePoll is how often the agent looks for the file.
const fakeTakePoll = 50 * time.Millisecond

func fakeAgentTakes(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)
	take := filepath.Join(os.Getenv("WAKE_FAKE_TAKE_DIR"), "take")
	type waiting struct{ id, text string }
	var queued []waiting
	running := false
	lines := agentStdin()
	tick := time.NewTicker(fakeTakePoll)
	defer tick.Stop()
	for {
		select {
		case <-tick.C:
			if _, err := os.Stat(take); err != nil || len(queued) == 0 {
				continue
			}
			_ = os.Remove(take)
			sayLifecycle(sid, queued[0].id, "started")
			sayText(sid, takenPrefix+queued[0].text)
			queued = queued[1:]
		case line, ok := <-lines:
			if !ok {
				return 0
			}
			f, text, ok := steersFrame(line)
			if !ok {
				continue
			}
			switch {
			case f.Request.Subtype == "cancel_async_message":
				i := slices.IndexFunc(queued, func(w waiting) bool { return w.id == f.Request.MessageUUID })
				if i >= 0 {
					queued = slices.Delete(queued, i, i+1)
					sayLifecycle(sid, f.Request.MessageUUID, "cancelled")
				}
				fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"cancelled":%t}}}`+"\n", f.RequestID, i >= 0)
			case f.Type != "user":
			case !running:
				running = true
				sayLifecycle(sid, f.UUID, "started")
				sayText(sid, workingMarker+": "+text)
			case f.Priority == "now":
				sayLifecycle(sid, f.UUID, "started")
				sayText(sid, heardPrefix+text)
			default:
				sayLifecycle(sid, f.UUID, "queued")
				queued = append(queued, waiting{f.UUID, text})
			}
		}
	}
}
