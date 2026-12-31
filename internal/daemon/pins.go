package daemon

// The notes agents have pinned, in memory and nowhere else.
//
// Wake owns almost no state, and a note somebody has not yet dismissed is not
// worth a file: nothing here reaches the park book, parkready.json or the roster,
// so a daemon that restarts, and a fleet parked with ⌃Q and reopened, start with
// none. What a ⌃C park keeps is the agent's pins, since the process that wrote them
// is only asleep; a wake that files the agent under a new id (a /clear moved its
// conversation) moves them with it, and an ending takes them down - an ended
// agent's row ages out of the report, and a pin with no name, colour or team to
// scope it by would have nothing to say who wrote it.
//
// A pin is agent-authored text. It reaches clients only as rpc.Status.Pins, which
// the manager's tools never read, and is fenced once, by rpc.NormalizePin, where it
// comes in.

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// managerPins is why the manager is refused: it is the service, and has no shell
// to run `wake pin` from.
const managerPins = "the manager cannot pin: it operates the fleet and has no shell to run `wake pin` in"

// pinBook is every pin, per agent, oldest first. Its own lock: a frame handler and
// the report both read it under no other.
type pinBook struct {
	mu   sync.Mutex
	next uint64
	by   map[string][]rpc.Pin
}

// add pins a note for an agent and reports whether anything changed. A note the
// agent already has pinned changes nothing, so a loop that pins the same line over
// and over cannot push a report each time; a fourth replaces the agent's oldest.
func (b *pinBook) add(agentID, text string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	held := b.by[agentID]
	if slices.ContainsFunc(held, func(p rpc.Pin) bool { return p.Text == text }) {
		return false
	}
	if b.by == nil {
		b.by = map[string][]rpc.Pin{}
	}
	b.next++
	if len(held) >= rpc.MaxPinsPerAgent {
		held = held[len(held)-rpc.MaxPinsPerAgent+1:]
	}
	b.by[agentID] = append(slices.Clone(held), rpc.Pin{ID: b.next, SessionID: agentID, Text: text})
	return true
}

// remove takes one of an agent's pins down, or all of them, and reports whether
// anything was there to take.
func (b *pinBook) remove(agentID string, id uint64, all bool) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	held := b.by[agentID]
	kept := slices.DeleteFunc(slices.Clone(held), func(p rpc.Pin) bool { return all || p.ID == id })
	if len(kept) == len(held) {
		return false
	}
	if len(kept) == 0 {
		delete(b.by, agentID)
	} else {
		b.by[agentID] = kept
	}
	return true
}

// forget takes an ended agent's pins down.
func (b *pinBook) forget(agentID string) bool { return b.remove(agentID, 0, true) }

// move files an agent's pins under the id a wake brought it back as.
func (b *pinBook) move(from, to string) bool {
	if from == to {
		return false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	held, ok := b.by[from]
	if !ok {
		return false
	}
	delete(b.by, from)
	moved := slices.Clone(held)
	for i := range moved {
		moved[i].SessionID = to
	}
	merged := slices.Concat(b.by[to], moved)
	slices.SortFunc(merged, func(x, y rpc.Pin) int { return cmp.Compare(x.ID, y.ID) })
	b.by[to] = merged[max(len(merged)-rpc.MaxPinsPerAgent, 0):]
	return true
}

// list is every pin, oldest first, as a slice no caller shares.
func (b *pinBook) list() []rpc.Pin {
	b.mu.Lock()
	defer b.mu.Unlock()
	var out []rpc.Pin
	for _, held := range b.by {
		out = append(out, held...)
	}
	slices.SortFunc(out, func(x, y rpc.Pin) int { return cmp.Compare(x.ID, y.ID) })
	return out
}

// mayPin is why this session cannot pin, or nil: the manager never, and no agent
// without a process - the state verdict display actions share (renameableStates).
func (a *agent) mayPin() error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.name == core.ManagerName {
		return errors.New(managerPins)
	}
	if state := a.stateLocked(time.Now()); renameableStates[state] != "" {
		return fmt.Errorf("%s is %s, so it cannot pin: `wake pin` runs inside a live agent", a.name, state)
	}
	return nil
}

// servePin is dispatch's one case for both pin frames, which keeps server.go under
// its line cap.
func (s *server) servePin(c *client, f rpc.Frame) {
	if f.Kind == rpc.FramePin {
		s.pinSession(c, f)
		return
	}
	s.unpinSession(c, f)
}

// pinSession is the FramePin handler. The state verdict comes before the note's
// own check, relabel's order, and the announcement is the report: a pin is only
// a pin once every window has been told.
func (s *server) pinSession(c *client, f rpc.Frame) {
	s.withAgent(c, f, func(a *agent) error {
		if err := a.mayPin(); err != nil {
			return err
		}
		text, _, err := rpc.NormalizePin(f.Text)
		if err != nil {
			return err
		}
		changed, err := s.pinTo(a, text)
		if changed {
			s.pushStatus()
		}
		return err
	})
}

// pinTo files a note under an agent the fleet still holds, in one step under the
// fleet's lock: retire deletes the agent and forgets its pins under that same lock,
// so a pin cannot land after the ending and stay until the daemon exits. It reports
// whether the book changed (an identical note is no change).
func (s *server) pinTo(a *agent, text string) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.agents[a.id] != a {
		return false, errors.New("this session has ended, so it cannot pin") // no name: it is written under the agent's own lock, which is never taken under s.mu
	}
	return s.pins.add(a.id, text), nil
}

// unpinSession is the FrameUnpin handler. It asks for no live agent: a window's
// dismissal of the pin it drew is meant even if its agent has gone since, and a pin
// that is not there is nothing to refuse.
func (s *server) unpinSession(c *client, f rpc.Frame) {
	id, all, err := rpc.ParsePinID(f.Text)
	if err != nil {
		c.enqueue(errorFrame(f.SessionID, err.Error()))
		return
	}
	if s.pins.remove(f.SessionID, id, all) {
		s.pushStatus()
	}
}

// carryPins keeps a wake's pins with the agent: it came back under the id it
// resumed, which a /clear moved off the one it was spawned under.
func (s *server) carryPins(replaces *agent, cfg core.Config) {
	if replaces != nil {
		s.pins.move(replaces.id, cfg.SessionID)
	}
}
