package daemon

// Searching the fleet's conversations, asked by a window's search box.
//
// One search at a time per client: a FrameSearch replaces the one in flight, an empty
// one only ends it, and a client that hangs up takes its search with it. Nothing is
// kept between searches - no index, no cache; the operating system's own is the
// memory - so a box that is closed costs nothing. Each agent's current conversation
// is read newest message first (searchscan.go), a few agents at once, and the answer
// goes out as snapshots: the newest hits so far and how far the read has got, each
// superseding the one before, because a window can lose a frame and must not be left
// short of one. See rpc/search.go for the frames.

import (
	"context"
	"io"
	"os"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// searchWorkers is how many transcripts are read at once.
	searchWorkers = 4

	// searchMaxHits is the most a snapshot carries, newest first across every agent.
	searchMaxHits = 200

	// searchFlush is the least time between two snapshots of a read that is still going.
	searchFlush = 120 * time.Millisecond
)

// searchReader is how a transcript is read; a var only so tests can hold a read.
var searchReader = func(f *os.File) io.ReaderAt { return f }

// searchHold is a client's search in flight: how to end it.
type searchHold struct {
	mu     sync.Mutex
	cancel context.CancelFunc
	closed bool
}

// beginSearch records cancel as the client's search, ending whichever it had. On a client
// that has hung up the search is ended at once.
func (c *client) beginSearch(cancel context.CancelFunc) {
	c.search.mu.Lock()
	prev, closed := c.search.cancel, c.search.closed
	c.search.cancel = cancel
	c.search.mu.Unlock()
	if prev != nil {
		prev()
	}
	if closed {
		cancel()
	}
}

// endSearch ends the client's search, if it has one. closing says it never starts another.
func (c *client) endSearch(closing bool) {
	c.search.mu.Lock()
	cancel := c.search.cancel
	c.search.cancel, c.search.closed = nil, c.search.closed || closing
	c.search.mu.Unlock()
	if cancel != nil {
		cancel()
	}
}

// askSearch answers one FrameSearch: it ends the client's search in flight, and unless the
// query is empty starts the one it names.
func (s *server) askSearch(ctx context.Context, c *client, f rpc.Frame) {
	c.endSearch(false)
	if f.Text == "" {
		return
	}
	q, ok := parseSearchQuery(f.Text)
	if !ok {
		c.enqueue(searchReply(f.RequestID, rpc.SearchFrame{Done: true}))
		return
	}
	run, cancel := context.WithCancel(ctx)
	c.beginSearch(cancel)
	s.start(func() {
		defer cancel()
		s.runSearch(run, c, f.RequestID, q)
	})
}

func searchReply(id string, snap rpc.SearchFrame) rpc.Frame {
	return rpc.Frame{Kind: rpc.FrameSearchReply, RequestID: id, Search: &snap}
}

// searchTarget is one conversation to read.
type searchTarget struct {
	id    string // the agent, by the id every client knows it under
	stamp string // the conversation its file holds
	path  string
	size  int64
	mod   time.Time
	skip  func(id string) bool
}

// searchTargets is every agent's current conversation that has a transcript to read, the
// most recently written first.
func (s *server) searchTargets(ctx context.Context) []searchTarget {
	s.mu.Lock()
	agents := make([]*agent, 0, len(s.agents))
	for _, a := range s.agents {
		agents = append(agents, a)
	}
	s.mu.Unlock()

	var out []searchTarget
	forks := map[string]*agent{} // by target id: the forks whose own file is read
	for _, a := range agents {
		path, stamp, _, ok := a.transcriptFile(false)
		if !ok {
			continue
		}
		info, ok := regularTranscript(path)
		if !ok {
			continue
		}
		out = append(out, searchTarget{id: a.id, stamp: stamp, path: path, size: info.Size(), mod: info.ModTime()})
		if a.forkFrom != "" && stamp == a.id {
			forks[a.id] = a
		}
	}
	for i, t := range out {
		if a, fork := forks[t.id]; fork && searchReads(out, a.forkFrom) {
			out[i].skip = s.lazyInherited(ctx, a.id)
		}
	}
	slices.SortFunc(out, func(a, b searchTarget) int { return b.mod.Compare(a.mod) })
	return out
}

// searchReads says some target is a conversation by that id: what a fork copied from it is
// found there, as the source's own, and not in the fork.
func searchReads(targets []searchTarget, stamp string) bool {
	return slices.ContainsFunc(targets, func(t searchTarget) bool { return t.stamp == stamp })
}

// lazyInherited is a fork's copies of its source's records, read on the first ask: most
// forks never match, and the set costs a decode of the source's whole transcript.
func (s *server) lazyInherited(ctx context.Context, id string) func(string) bool {
	var once sync.Once
	var set map[string]bool
	return func(rec string) bool {
		once.Do(func() { set = s.inheritedBy(ctx, id) })
		return set[rec]
	}
}

// searchRun is what a search has found so far.
type searchRun struct {
	mu     sync.Mutex
	hits   []rpc.SearchHit
	capped bool
	read   int
	of     int
}

func (r *searchRun) add(hits []rpc.SearchHit, capped bool) {
	r.mu.Lock()
	r.hits = append(r.hits, hits...)
	r.capped = r.capped || capped
	r.read++
	r.mu.Unlock()
}

// snapshot is the answer so far: the newest searchMaxHits across agents, a hit with no time
// after every one with.
func (r *searchRun) snapshot(done bool) rpc.SearchFrame {
	r.mu.Lock()
	defer r.mu.Unlock()
	hits := slices.Clone(r.hits)
	sort.SliceStable(hits, func(i, j int) bool {
		a, b := hits[i], hits[j]
		if !a.At.Equal(b.At) {
			return a.At.After(b.At)
		}
		return a.SessionID+a.MessageID < b.SessionID+b.MessageID
	})
	capped := r.capped || len(hits) > searchMaxHits
	return rpc.SearchFrame{Hits: hits[:min(len(hits), searchMaxHits)], Capped: capped, Read: r.read, Of: r.of, Done: done}
}

// searchSender spaces the snapshots of a read that is going on: one at once, then at most
// one a searchFlush, the last of a burst on a one-shot timer so a quiet read still says
// what it found.
type searchSender struct {
	mu      sync.Mutex
	last    time.Time
	timer   *time.Timer
	stopped bool
	send    func()
}

func (s *searchSender) changed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopped || s.timer != nil {
		return // a snapshot is already due, and it will hold this too
	}
	if wait := searchFlush - time.Since(s.last); wait > 0 {
		s.timer = time.AfterFunc(wait, s.flush)
		return
	}
	s.last = time.Now()
	s.send()
}

func (s *searchSender) flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.timer = nil
	if !s.stopped {
		s.last = time.Now()
		s.send()
	}
}

// stop ends the snapshots; a timer already armed runs once more and finds it so.
func (s *searchSender) stop() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.stopped = true
}

// runSearch reads every target and answers c: snapshots as files finish, and a last one
// saying Done - unless ctx ended first, when it says nothing more.
func (s *server) runSearch(ctx context.Context, c *client, id string, q searchQuery) {
	targets := s.searchTargets(ctx)
	run := &searchRun{of: len(targets)}
	say := func(done bool) {
		if ctx.Err() == nil {
			c.enqueue(searchReply(id, run.snapshot(done)))
		}
	}
	sender := &searchSender{send: func() { say(false) }}
	jobs := make(chan searchTarget)
	var wg sync.WaitGroup
	for range min(searchWorkers, max(len(targets), 1)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for t := range jobs {
				hits, capped := searchOne(ctx, t, q)
				run.add(hits, capped)
				sender.changed()
			}
		}()
	}
	for _, t := range targets {
		select {
		case jobs <- t:
			continue
		case <-ctx.Done():
		}
		break
	}
	close(jobs)
	wg.Wait()
	sender.stop()
	say(true)
}

// searchOne reads one conversation. A file that cannot be read costs that agent's hits and
// is logged; it is not the search's failure.
func searchOne(ctx context.Context, t searchTarget, q searchQuery) ([]rpc.SearchHit, bool) {
	f, err := os.Open(t.path)
	if err != nil {
		logf("wake: search could not open %s's transcript: %v", t.id, err)
		return nil, false
	}
	defer func() { _ = f.Close() }()
	hits, capped, err := scanTranscript(ctx, searchReader(f), t.size, q, searchPerAgent, t.skip)
	if err != nil && ctx.Err() == nil {
		logf("wake: search could not read %s's transcript: %v", t.id, err)
	}
	for i := range hits {
		hits[i].SessionID = t.id
	}
	return hits, capped
}
