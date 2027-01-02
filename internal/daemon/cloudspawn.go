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

// cloudTaskMax bounds the task: it travels as part of one argument of claude's command line, whose
// limit is 128 KB on Linux, and the instructions file (cloudInstructionsMax) and Wake's rules ride in it too.
const cloudTaskMax = 32 << 10

// cloudWordsRefusal is why the words a cloud spawn carries cannot be used, or "".
func (s *server) cloudWordsRefusal(f rpc.Frame) string {
	c := f.Cloud
	switch {
	case c.Environment != "" && !cloudEnvironmentID.MatchString(c.Environment):
		return fmt.Sprintf("%q is not a cloud environment's id", c.Environment)
	case len(c.Task) > cloudTaskMax:
		return fmt.Sprintf("a cloud agent's task is at most %d KB", cloudTaskMax>>10)
	case strings.ContainsFunc(c.Task, func(r rune) bool { return r < ' ' && r != '\n' && r != '\t' }):
		return "a task has no control characters but a line break and a tab"
	case f.Effort != "" && !core.ValidEffort(f.Effort):
		return fmt.Sprintf("%q is not an effort level", f.Effort)
	case f.Model != "" && !core.ValidModel(f.Model):
		return fmt.Sprintf("%q is not a model", f.Model)
	case c.Attach != "" && (c.Environment != "" || c.Instructions != ""):
		return "an attached session is already running: it takes no environment and no instructions, only a task to send it"
	case c.Title != "" && (c.Attach == "" || len(c.Title) > 100 || strings.ContainsFunc(c.Title, func(r rune) bool { return r < ' ' || r == 0x7f })):
		return "a title goes only with an attach, one line of at most 100 characters"
	}
	return ""
}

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
	if why := s.cloudWordsRefusal(f); why != "" {
		return why
	}
	if n, limit := len(s.cloud().ids()), s.agentCap(); n >= limit {
		return fmt.Sprintf("%d cloud agents are already here, which is this fleet's cap (--max-agents raises it, up to %d): each uses the plan until it is stopped in the Claude app. /quit forgets one here", n, rpc.MaxAgentsCeiling)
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
		s.broadcast(errorFrame(f.SessionID, err.Error()))
		return
	}
	cl := s.cloud()
	if f.Cloud.Attach == "" { // one `claude --cloud` under a terminal at a time
		cl.startMu.Lock()
		defer cl.startMu.Unlock()
	}
	row, err := s.newCloudRow(f, name)
	if err != nil {
		s.names.release(name)
		// Told to every window: a manager's start was asked on a connection that has
		// answered and gone by the time claude says it could not (a question it waits on).
		s.broadcast(errorFrame(f.SessionID, err.Error()))
		return
	}
	snap := row.copied()
	cl.add(row)
	s.pushStatus()
	s.cloudKick()
	s.settleCloudModel(c, snap, f)
}

// cloudTitle is the title a new session is given in the cloud: the name and a few characters of
// its id. The listing that tells its state finds it by title, so two sessions - one of this fleet's
// names come round again, one of another fleet - must not share one.
func cloudTitle(name, id string) string {
	short := strings.ReplaceAll(id, "-", "")
	if len(short) > 6 {
		short = short[:6]
	}
	return name + "-" + short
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
		ID: f.SessionID, Name: name, Title: cloudTitle(name, f.SessionID), Dir: dir, Label: labelFor(dir, nil),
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
		rec.CloudID, rec.URL, rec.Title = id, "https://claude.ai/code/"+id, name
		if f.Cloud.Title != "" {
			rec.Title = f.Cloud.Title
		}
		return &cloudAgent{cloudRecord: rec}, nil
	}
	start, err := s.startCloud(f, rec.Title, dir)
	if err != nil {
		return nil, err
	}
	rec.CloudID, rec.URL = start.ID, start.URL
	return &cloudAgent{cloudRecord: rec}, nil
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

// settleCloudModel sends what a spawn asked for once the session exists: the effort (the
// model rode the start) and, for an attached session, the task. A refusal is told to every
// window, since the asker may be a manager whose connection has gone, and changes nothing.
func (s *server) settleCloudModel(c *client, row cloudAgent, f rpc.Frame) {
	words := []string{commandWith(slashPrefix+"effort", f.Effort)}
	if f.Cloud.Attach != "" {
		words = append(words, strings.TrimSpace(f.Cloud.Task))
	}
	for _, text := range words {
		if text == "" {
			continue
		}
		if err := s.sendCommand(s.life, row, text); err != nil {
			s.broadcast(errorFrame(row.ID, fmt.Sprintf("%s was started, but %q was not taken: %v", row.Name, oneLineText(text), err)))
		}
	}
	s.pushStatus()
}

// oneLineText is words cut to one short line for a sentence.
func oneLineText(text string) string {
	line := strings.Join(strings.Fields(text), " ")
	if len(line) > 60 {
		line = line[:60] + "…"
	}
	return line
}

func commandWith(cmd, value string) string {
	if strings.TrimSpace(value) == "" {
		return ""
	}
	return cmd + " " + strings.TrimSpace(value)
}
