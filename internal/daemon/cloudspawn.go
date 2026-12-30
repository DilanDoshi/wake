package daemon

// Starting a cloud agent, or attaching one started elsewhere. Both end the same
// way: a row in the book under a name from the fleet's own pool, which a window
// finds in the next report. A start is the one slow step (claude takes about two
// seconds under its terminal), so it runs on its own goroutine as a worktree spawn
// does, with the name claimed first and given back on every path that ends without
// a running agent.

import (
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/gitref"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// cloudEnvironmentID is how an environment id is spelled (env_…, ccpool_…): one bounded token,
// since it goes onto claude's command line.
var cloudEnvironmentID = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

// cloudSpawnRefusal is why a cloud spawn cannot be taken, before a name is claimed
// or a process started, or "".
func (s *server) cloudSpawnRefusal(f rpc.Frame) string {
	switch {
	case s.life.Err() != nil:
		return "the daemon is shutting down"
	case f.SessionID == "" || !mintedByWake(f.SessionID):
		return "a session needs a Wake-assigned id"
	case s.holds(f.SessionID) || s.holdsCloud(f.SessionID):
		return "session " + f.SessionID + " already exists"
	case f.Dir != "" && !strings.HasPrefix(f.Dir, "/"):
		return "a session directory must be absolute, got " + f.Dir
	case f.Role == rpc.RoleManager:
		return "the manager is not a cloud agent"
	case f.Worktree != "" || len(f.AddDir) > 0 || f.Debug != "" || f.DebugFile != "" ||
		f.MaxBudgetUSD != "" || f.FallbackModel != "" || f.AllowBypass:
		return "a cloud agent takes none of --worktree, --add-dir, --debug, --max-budget-usd, --fallback-model or --bypass-permissions: it runs on Claude's machines, not Wake's"
	}
	if e := f.Cloud.Environment; e != "" && !cloudEnvironmentID.MatchString(e) {
		return fmt.Sprintf("%q is not a cloud environment's id", e)
	}
	for _, p := range []string{f.Cloud.Instructions, f.Cloud.SaveDir} {
		if p == "" {
			continue
		}
		if err := validCloudPath(p); err != nil {
			return err.Error()
		}
	}
	return ""
}

func (s *server) cloudSpawn(c *client, f rpc.Frame) {
	if why := s.cloudSpawnRefusal(f); why != "" {
		c.enqueue(errorFrame(f.SessionID, why))
		return
	}
	s.start(func() { s.runCloudSpawn(c, f) })
}

// runCloudSpawn claims a name, starts or attaches the session and takes the row.
func (s *server) runCloudSpawn(c *client, f rpc.Frame) {
	name, err := s.claimName(f.Text)
	if err != nil {
		c.enqueue(errorFrame(f.SessionID, err.Error()))
		return
	}
	row, err := s.newCloudRow(f, name)
	if err != nil {
		s.names.release(name)
		// Told to every window: a manager's start was asked on a connection that has
		// answered and gone by the time claude says it could not (a question it waits on).
		s.broadcast(errorFrame(f.SessionID, err.Error()))
		return
	}
	s.cloud().add(row)
	s.pushStatus()
	s.cloudKick()
	s.settleCloudModel(c, row, f)
}

// newCloudRow is the row for a spawn: an attached session as named, or a new one as
// claude made it.
func (s *server) newCloudRow(f rpc.Frame, name string) (*cloudAgent, error) {
	dir := spawnDir(f)
	team, err := cloudTeam(f.Team)
	if err != nil {
		return nil, err
	}
	rec := cloudRecord{
		ID: f.SessionID, Name: name, Title: name, Dir: dir, Label: labelFor(dir, nil),
		Repo: originRepo(dir), SaveDir: f.Cloud.SaveDir, Started: timeNow(),
	}
	if team != "" {
		rec.Teams = []string{team}
	}
	if f.Cloud.Attach != "" {
		id, ok := core.CloudIDFromLink(f.Cloud.Attach)
		if !ok {
			return nil, fmt.Errorf("%q is not a Claude cloud session: a link like https://claude.ai/code/session_… or its id", f.Cloud.Attach)
		}
		if other, taken := s.cloudWithClaudeID(id); taken {
			return nil, fmt.Errorf("that cloud session is already here as %s", other)
		}
		rec.CloudID, rec.URL = id, "https://claude.ai/code/"+id
		return &cloudAgent{cloudRecord: rec, seen: map[string]bool{}}, nil
	}
	start, err := s.startCloud(f, name, dir)
	if err != nil {
		return nil, err
	}
	rec.CloudID, rec.URL = start.ID, start.URL
	return &cloudAgent{cloudRecord: rec, seen: map[string]bool{}}, nil
}

// startCloud builds the first message, and starts the session with it.
func (s *server) startCloud(f rpc.Frame, name, dir string) (core.CloudStart, error) {
	team, _ := cloudTeam(f.Team)
	path := f.Cloud.Instructions
	if path == "" {
		path = s.cloud().cfg.load().instructionsFor(teamsFor(team))
	}
	var text string
	if path != "" {
		var err error
		if text, err = readInstructions(path); err != nil {
			return core.CloudStart{}, err
		}
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() {
		return core.CloudStart{}, fmt.Errorf("%s is not a directory", dir)
	}
	return s.cloud().runner.Start(s.life, dir, core.CloudStartConfig{
		Message: firstMessage(text, f.Cloud.Task), Name: name, Environment: f.Cloud.Environment, Model: f.Model,
	})
}

func teamsFor(team string) []string {
	if team == "" {
		return nil
	}
	return []string{team}
}

// cloudTeam is the team a spawn starts on, fenced as /new's is, or "".
func cloudTeam(requested string) (string, error) {
	if requested == "" {
		return "", nil
	}
	return fencedTeam(requested)
}

// cloudWithClaudeID is the row already holding a claude session id, by name.
func (s *server) cloudWithClaudeID(id string) (string, bool) {
	c := s.cloud()
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, a := range c.rows {
		if a.CloudID == id {
			return a.Name, true
		}
	}
	return "", false
}

// originRepo is the repository a directory's origin names, as owner/name, or "":
// what a cloud session started there ran on.
func originRepo(dir string) string { return gitref.Origin(dir) }

// settleCloudModel sends the /model and /effort a spawn asked for, once the
// session exists. A refusal is told to the window that asked and changes nothing.
func (s *server) settleCloudModel(c *client, row *cloudAgent, f rpc.Frame) {
	// The model was given at the start; the effort can only follow it.
	for _, cmd := range []string{commandWith(slashPrefix+"effort", f.Effort)} {
		if cmd == "" {
			continue
		}
		if err := s.sendCommand(s.life, row.copied(), cmd); err != nil {
			c.enqueue(errorFrame(row.ID, fmt.Sprintf("%s started, but %q was not taken: %v", row.Name, cmd, err)))
		}
	}
	s.pushStatus()
}

func commandWith(cmd, value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	return cmd + " " + strings.TrimSpace(value)
}
