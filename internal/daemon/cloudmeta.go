package daemon

// What an operator may change about a cloud row: its name, colour and teams. All
// Wake's own display and routing, never sent to the cloud (its title there stays
// what it was started with, which is how the state helper finds it).

import (
	"errors"
	"fmt"
	"slices"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func (s *server) cloudMeta(c *client, f rpc.Frame) {
	if err := s.cloud().changeMeta(s, f); err != nil {
		c.enqueue(errorFrame(f.SessionID, err.Error()))
		return
	}
	s.pushStatus()
}

// changeMeta applies one rename, colour or team frame under the set's lock, with
// the fences the same verbs have for a local agent.
func (c *cloudSet) changeMeta(s *server, f rpc.Frame) error {
	var err error
	ok := c.update(f.SessionID, func(a *cloudAgent) bool {
		switch f.Kind {
		case rpc.FrameRename:
			var to string
			if to, err = s.names.rename(a.Name, f.Text); err == nil {
				a.Name = to
			}
		case rpc.FrameColor:
			var color string
			if color, err = rpc.NormalizeColor(f.Text); err == nil {
				a.Color = color
			}
		case rpc.FrameTeam:
			err = a.joinTeam(s, f.Text)
		case rpc.FrameTeamLeave:
			err = a.leaveTeamOf(f.Text)
		}
		return err == nil
	})
	if !ok {
		return errors.New("unknown session " + f.SessionID)
	}
	return err
}

// joinTeam adds a team, or clears them all for the clearing word, as /team does.
func (a *cloudAgent) joinTeam(s *server, requested string) error {
	team, err := rpc.NormalizeTeam(requested)
	if err != nil {
		return err
	}
	if team == "" {
		a.Teams = nil
		return nil
	}
	if err := joinable(team); err != nil {
		return err
	}
	if !slices.Contains(a.Teams, team) {
		a.Teams = append(slices.Clone(a.Teams), team)
	}
	s.noteTeam(team)
	return nil
}

// leaveTeamOf takes one team off, naming the teams it is on when it is not on that one.
func (a *cloudAgent) leaveTeamOf(requested string) error {
	team, err := rpc.NormalizeTeam(requested)
	if err != nil {
		return err
	}
	if team == "" {
		return fmt.Errorf("name the team to leave, or %q to leave every one", rpc.TeamNone)
	}
	if !slices.Contains(a.Teams, team) {
		return fmt.Errorf("%s is not on team %s (it is on %s)", a.Name, team, teamsPhrase(a.Teams))
	}
	a.Teams = slices.DeleteFunc(slices.Clone(a.Teams), func(t string) bool { return t == team })
	return nil
}

// cloudForget is /quit: the row goes and its name is free, the copy of its
// conversation is removed, and the cloud session is left running - Wake has no way to
// stop it, so the sentence says so and where to.
func (s *server) cloudForget(c *client, id string) {
	cl := s.cloud()
	a, ok := cl.remove(id)
	if !ok {
		return
	}
	s.names.release(a.Name)
	_ = removeIfPresent(cl.copyPath(id))
	if len(cl.ids()) == 0 {
		s.start(cl.runner.Close) // may wait for the helper's own answer: not on this connection's goroutine
	}
	// The ending a window drops the row on, as a local agent's quit leaves one.
	s.mu.Lock()
	s.rememberLocked(rpc.SessionStatus{ID: id, Name: a.Name, State: rpc.StateEnded})
	s.mu.Unlock()
	s.pushStatus()
	c.enqueue(errorFrame(id, fmt.Sprintf("%s is forgotten here. Its cloud session keeps running, and using your plan, until it is stopped and archived in the Claude app: %s", a.Name, a.URL)))
}

// cloudConfig is FrameCloudConfig: one setting changed, answered by the report.
func (s *server) cloudConfig(c *client, f rpc.Frame) {
	if f.Cloud == nil {
		c.enqueue(errorFrame(f.SessionID, "a cloud setting names which setting and its value"))
		return
	}
	if err := s.cloud().cfg.set(f.Cloud.Setting, f.Cloud.Team, f.Cloud.Value); err != nil {
		c.enqueue(errorFrame(f.SessionID, err.Error()))
		return
	}
	s.pushStatus()
}
