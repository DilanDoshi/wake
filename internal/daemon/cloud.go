package daemon

// Cloud agents: sessions that run on Claude's cloud, which Wake lists, reads and
// messages and never runs. This file is the registry and what it remembers.
//
// A cloud agent is no process, so it is no `agent`: nothing here is a stdin, a
// pid or a claude to interrupt. It is a row the report carries (cloud.go's
// snapshot, rpc.SessionStatus.Cloud), and one hook at the top of dispatch
// (cloudhook.go) answers every frame addressed to it. The rest of Wake - the
// roster, teams, colours, @name - sees an ordinary session.
//
// # What Wake keeps, and why this is an exception to "Wake owns almost no state"
//
// Claude keeps the cloud session. What only Wake knows is which of them are its
// agents: the id claude printed when one was started (a listing carries titles and
// no ids), the name, teams and colour the operator gave it, and where its
// conversation is saved. That is `cloud.json` beside the socket, ruled by the
// owner for this test branch (decisions.md). It carries no token and no
// credential: the login is claude's.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	cloudBookName = "cloud.json"
	cloudDirName  = "cloud"
	// cloudWorkDirName is the folder inside it Wake runs claude in (the helper, copies).
	cloudWorkDirName = "work"
	cloudBookPerm    = 0o600
)

// cloudRecord is what is written down of one cloud agent.
type cloudRecord struct {
	// ID is Wake's id for the row, the SessionID every frame carries. CloudID is
	// claude's (`session_…`), Title the name it was given in the cloud, which is
	// how the state helper's listing finds it again and which a later /name does
	// not change.
	ID      string    `json:"id"`
	CloudID string    `json:"cloud_id"`
	Name    string    `json:"name"`
	Title   string    `json:"title"`
	URL     string    `json:"address,omitempty"`
	Repo    string    `json:"repo,omitempty"`
	Dir     string    `json:"dir,omitempty"`
	Label   string    `json:"label,omitempty"`
	Teams   []string  `json:"teams,omitempty"`
	Color   string    `json:"color,omitempty"`
	Model   string    `json:"model,omitempty"`
	Effort  string    `json:"effort,omitempty"`
	SaveDir string    `json:"save_dir,omitempty"`
	Home    string    `json:"home,omitempty"`
	Started time.Time `json:"started"`
}

// cloudSent is a message Wake sent, held until the copy-down returns it as the
// operator's turn, so it is drawn once: the window already has its own line.
type cloudSent struct {
	messageID string
	text      string
	at        time.Time
}

// cloudSentFor is how long a sent message waits to be returned before it is forgotten: a copy
// that never returns it would otherwise swallow the same words typed in the Claude app.
const cloudSentFor = 10 * time.Minute

// cloudAgent is one row and what the daemon has seen of it since it started.
type cloudAgent struct {
	cloudRecord

	state   core.CloudState
	known   bool
	readAt  time.Time
	copy    string // Wake's own copy of the conversation as last read, "" before the first
	sent    []cloudSent
	reading bool // a copy-down is running
	// watchedAt is when a window last said it had this conversation on screen, and
	// edge that its state changed since it was last read: the two reasons to copy it
	// down again (cloudwatch.go).
	watchedAt time.Time
	edge      bool
	edgeAt    time.Time // an edge is read no sooner than this: a send owes a read a moment after it
	saved     string    // the size of the copy last saved, so one is saved once
	retryAt   time.Time // a copy that failed is not tried again before this
}

// cloudSet is every cloud agent of this fleet. Its lock is never held across a process or a
// write to a client; it is held across the book's own small write (one fsync), which is why
// the rest of the daemon takes it last and briefly.
type cloudSet struct {
	once sync.Once
	mu   sync.Mutex
	// sendMu serialises sends: two messages that swap places are two turns out of order.
	sendMu sync.Mutex
	// startMu serialises starts: each is a claude under a terminal, and a manager may ask for several.
	startMu sync.Mutex
	path    string
	dir     string // Wake's copies of cloud conversations, beside the socket
	rows    map[string]*cloudAgent
	runner  cloudRunner
	watch   cloudWatch
	cfg     cloudSettingsFile
}

// newCloudRunner builds the runner a daemon uses; a var only so tests can put a
// fake in its place.
var newCloudRunner = func(s *server) cloudRunner { return newClaudeCloud(s) }

// cloud is the fleet's cloud agents, opened on first use: a fleet with none
// reads no file, starts no process and costs nothing.
func (s *server) cloud() *cloudSet {
	c := &s.cloudAgents
	c.once.Do(func() {
		c.path = filepath.Join(filepath.Dir(s.socket), cloudBookName)
		c.dir = filepath.Join(filepath.Dir(s.socket), cloudDirName)
		c.rows = make(map[string]*cloudAgent)
		c.cfg = newCloudSettingsFile(cloudSettingsPath())
		c.runner = newCloudRunner(s)
		for _, rec := range loadCloudBook(c.path) {
			c.rows[rec.ID] = &cloudAgent{cloudRecord: rec}
			if _, err := s.names.claim(rec.Name); err != nil {
				logf("wake: cloud agent %q cannot have its name back: %v", rec.Name, err)
			}
		}
	})
	return c
}

// loadCloudBook reads what the last daemon wrote. A missing file is the ordinary
// case, and an unreadable one is reported and treated as empty, as the park
// book's is: a cloud agent forgotten here still runs in the cloud.
func loadCloudBook(path string) []cloudRecord {
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			logf("wake: cannot read the cloud book %s: %v", path, err)
		}
		return nil
	}
	var recs []cloudRecord
	if err := json.Unmarshal(data, &recs); err != nil {
		logf("wake: cloud book %s is unreadable, so the cloud agents in it are not listed: %v", path, err)
		return nil
	}
	return recs
}

// writeLocked saves the book. The caller holds c.mu.
func (c *cloudSet) writeLocked() error {
	recs := make([]cloudRecord, 0, len(c.rows))
	for _, a := range c.rows {
		recs = append(recs, a.cloudRecord)
	}
	slices.SortFunc(recs, func(a, b cloudRecord) int { return a.Started.Compare(b.Started) })
	data, err := json.Marshal(recs)
	if err != nil {
		return fmt.Errorf("encode cloud book: %w", err)
	}
	return WriteFileAtomically(c.path, "cloud book", data, cloudBookPerm)
}

// add takes a row and writes the book. A failed write is reported and the row
// stays, since the agent is already running in the cloud: dropping it would only
// hide it.
func (c *cloudSet) add(a *cloudAgent) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rows[a.ID] = a
	if err := c.writeLocked(); err != nil {
		logf("wake: %v", err)
	}
}

// remove forgets a row and writes the book, returning it.
func (c *cloudSet) remove(id string) (*cloudAgent, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a, ok := c.rows[id]
	if !ok {
		return nil, false
	}
	delete(c.rows, id)
	if err := c.writeLocked(); err != nil {
		logf("wake: %v", err)
	}
	return a, true
}

// update changes one row under the lock and writes the book if it changed what is
// kept. fn reports whether it did.
func (c *cloudSet) update(id string, fn func(*cloudAgent) (persisted bool)) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	a, ok := c.rows[id]
	if !ok {
		return false
	}
	if fn(a) {
		if err := c.writeLocked(); err != nil {
			logf("wake: %v", err)
		}
	}
	return true
}

// get is a row's copy, taken under the lock.
func (c *cloudSet) get(id string) (cloudAgent, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a, ok := c.rows[id]
	if !ok {
		return cloudAgent{}, false
	}
	return a.copied(), true
}

// copied is the agent with its slices and maps its own, so a reader holds no
// memory the daemon still edits.
func (a *cloudAgent) copied() cloudAgent {
	out := *a
	out.Teams = slices.Clone(a.Teams)
	out.sent = slices.Clone(a.sent)
	return out
}

// ids is every row's id.
func (c *cloudSet) ids() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]string, 0, len(c.rows))
	for id := range c.rows {
		out = append(out, id)
	}
	return out
}

// holds reports whether id is a cloud row. A daemon that has none opens nothing.
func (s *server) holdsCloud(id string) bool {
	_, ok := s.cloud().get(id)
	return ok
}

// cloudSessions is the cloud rows for a report.
func (s *server) cloudSessions() []rpc.SessionStatus {
	c := s.cloud()
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]rpc.SessionStatus, 0, len(c.rows))
	for _, a := range c.rows {
		out = append(out, a.snapshot())
	}
	return out
}

// snapshot is the row as the report carries it. The state is the nearest local
// one - running is working, waiting on the operator is blocked - and carries no
// request id: the ask can only be answered in the Claude app.
func (a *cloudAgent) snapshot() rpc.SessionStatus {
	st := rpc.SessionStatus{
		ID: a.ID, Name: a.Name, Label: a.Label, Color: a.Color, Dir: a.Dir,
		Model: a.Model, Effort: a.Effort, State: rpc.StateIdle,
		Cloud: &rpc.CloudStatus{
			ID: a.CloudID, URL: a.URL, Repo: a.Repo, StateKnown: a.known,
			SaveDir: a.SaveDir, Home: a.Home,
		},
	}
	st.SetTeams(a.Teams)
	if !a.readAt.IsZero() {
		st.Cloud.ReadAt = a.readAt.UnixMilli()
	}
	switch a.state {
	case core.CloudRunning:
		st.State = rpc.StateWorking
	case core.CloudWaiting:
		st.State, st.Cloud.Waiting = rpc.StateBlocked, true
	}
	return st
}

// forgetAll is `wake stop`: every cloud agent is forgotten, its book and copies are
// removed and its names are not kept. The cloud sessions are not touched - Wake
// cannot stop one - which `wake stop` says by name before it forgets them.
func (c *cloudSet) forgetAll() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.rows = map[string]*cloudAgent{}
	if err := removeIfPresent(c.path); err != nil {
		logf("wake: could not remove the cloud book: %v", err)
	}
	if err := removeCloudDir(c.dir); err != nil {
		logf("wake: could not remove the cloud conversations: %v", err)
	}
}
