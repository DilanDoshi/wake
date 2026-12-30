package daemon

// Bringing a cloud agent home: its conversation is copied down into the directory
// it was started from and resumed there as an ordinary local agent. The cloud
// session is not touched and keeps running, so there are then two; the row says
// where the local one is. claude refuses the copy in a checkout with uncommitted
// changes, and says so, which is the answer given.

import (
	"fmt"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func (s *server) cloudHome(c *client, f rpc.Frame) {
	a, ok := s.cloud().get(f.SessionID)
	switch {
	case !ok:
		c.enqueue(errorFrame(f.SessionID, "unknown session "+f.SessionID))
	case a.Dir == "":
		c.enqueue(errorFrame(f.SessionID, a.Name+" has no directory to come home to"))
	default:
		s.start(func() { s.bringHome(c, a) })
	}
}

func (s *server) bringHome(c *client, a cloudAgent) {
	local, err := s.cloud().runner.CopyHome(s.life, a.CloudID, a.Dir)
	if err != nil {
		c.enqueue(errorFrame(a.ID, "could not bring "+a.Name+" home: "+err.Error()))
		return
	}
	name, err := s.claimName(a.Name + "-home")
	if err != nil {
		c.enqueue(errorFrame(a.ID, "could not bring "+a.Name+" home: "+err.Error()))
		return
	}
	if !s.launch(c, core.Config{
		SessionID: local, ResumeFrom: local, Name: name, Dir: a.Dir, PermissionMode: spawnPermissionMode,
	}, "", nil, nil) {
		s.names.release(name)
		return
	}
	s.cloud().update(a.ID, func(r *cloudAgent) bool { r.Home = local; return true })
	s.pushStatus()
	c.enqueue(errorFrame(a.ID, fmt.Sprintf("%s is home as %s. Its cloud session is still running: /quit forgets the cloud row, and it is stopped in the Claude app", a.Name, name)))
}
