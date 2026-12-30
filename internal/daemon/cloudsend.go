package daemon

// A message to a cloud agent: `claude --print --cloud <id>`, one command that ends
// by itself in about a second. It is taken or refused in claude's own words, and
// the window hears which through the lifecycle every message gets, so its pin
// clears and its line is drawn - or not - as it is for a local agent.
//
// Not queued behind a turn: a cloud session reads it at its next tool boundary or
// as its next turn, and says nothing of it to Wake. A /model or /effort rides the
// same way and is remembered on the row for the status bar.

import (
	"context"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func (s *server) cloudSend(c *client, f rpc.Frame) {
	a, ok := s.cloud().get(f.SessionID)
	if !ok {
		return
	}
	text := strings.TrimSpace(f.Text)
	switch {
	case len(f.Images) > 0:
		c.enqueue(errorFrame(f.SessionID, a.Name+" is a cloud agent: it takes words only, no images, from here"))
		return
	case f.Shell != nil:
		c.enqueue(errorFrame(f.SessionID, a.Name+" is a cloud agent: a shell command's output cannot be handed to it from here"))
		return
	case text == "":
		return
	}
	s.cloud().noteWatched(a.ID, timeNow())
	s.start(func() { s.sendToCloud(c, a, f, text) })
}

// sendToCloud runs one send on its own goroutine, one at a time fleet-wide: two
// messages that swap places are two turns in the wrong order.
func (s *server) sendToCloud(c *client, a cloudAgent, f rpc.Frame, text string) {
	cl := s.cloud()
	cl.sendMu.Lock()
	err := cl.runner.Send(s.life, a.CloudID, text)
	cl.sendMu.Unlock()
	if err != nil {
		s.broadcastEvents(a.ID, core.RefusedMessageState(f.MessageID))
		c.enqueue(errorFrame(a.ID, "not sent to "+a.Name+": "+err.Error()))
		return
	}
	cl.update(a.ID, func(r *cloudAgent) bool {
		r.sent = append(r.sent, cloudSent{messageID: f.MessageID, text: text})
		return r.noteCommand(text)
	})
	s.broadcastEvents(a.ID, core.DeliveredMessageStates(f.MessageID)...)
	s.pushStatus() // the model or effort it may have changed
	s.cloudKick()  // its state is the next thing to learn
}

// noteCommand remembers a /model or /effort that was taken, for the row's own
// line, and reports whether what the book keeps changed.
func (a *cloudAgent) noteCommand(text string) bool {
	words := strings.Fields(text)
	if len(words) != 2 {
		return false
	}
	switch words[0] {
	case slashPrefix + "model":
		a.Model = words[1]
	case slashPrefix + "effort":
		a.Effort = words[1]
	default:
		return false
	}
	return true
}

// broadcastEvents hands events of one session to every window.
func (s *server) broadcastEvents(id string, events ...core.Event) {
	for _, ev := range events {
		ev := ev
		ev.SessionID = id
		s.broadcast(rpc.Frame{Kind: rpc.FrameEvent, SessionID: id, Event: &ev})
	}
}

// sendCommand sends claude a command to a cloud session on the daemon's own
// behalf (a /model or /effort a spawn asked for), without a window to answer to.
func (s *server) sendCommand(ctx context.Context, a cloudAgent, text string) error {
	cl := s.cloud()
	cl.sendMu.Lock()
	defer cl.sendMu.Unlock()
	if err := cl.runner.Send(ctx, a.CloudID, text); err != nil {
		return err
	}
	cl.update(a.ID, func(r *cloudAgent) bool { return r.noteCommand(text) })
	return nil
}
