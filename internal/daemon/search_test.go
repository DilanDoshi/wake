package daemon

import (
	"context"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// at is a record line given the time it was written.
func at(line, stamp string) string {
	return strings.Replace(line, "2026-09-29T10:00:00Z", stamp, 1)
}

func searchProjects(t *testing.T) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "-repo")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("WAKE_PROJECTS", filepath.Dir(dir))
	return dir
}

// searchAnswer is the last reply of the search a client asked for.
func searchAnswer(c *testClient, id string) *rpc.SearchFrame {
	c.t.Helper()
	f := c.await("the finished search "+id, func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameSearchReply && f.RequestID == id && f.Search != nil && f.Search.Done
	})
	return f.Search
}

func hitKeys(s *rpc.SearchFrame) []string {
	out := make([]string, len(s.Hits))
	for i, h := range s.Hits {
		out[i] = h.SessionID[:4] + ":" + h.MessageID
	}
	return out
}

func TestASearchAnswersWithTheNewestHitsOfEveryAgentAndEndsDone(t *testing.T) {
	fakeClaudeOnPath(t, "")
	dir := searchProjects(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	spawnFor(c, idBeta, "robin", t.TempDir())
	c.pollState(idAlpha, rpc.StateIdle)
	c.pollState(idBeta, rpc.StateIdle)
	writeTranscriptLines(t, dir, idAlpha,
		at(recordLine("user", "a-1", "", "please deploy the staging box"), "2026-09-29T10:00:00Z"),
		at(recordLine("assistant", "a-2", "a-1", "something unrelated"), "2026-09-29T10:01:00Z"))
	writeTranscriptLines(t, dir, idBeta,
		at(recordLine("assistant", "b-1", "", "the Staging DEPLOY is done"), "2026-09-29T11:00:00Z"))

	c.send(rpc.Frame{Kind: rpc.FrameSearch, Text: "staging deploy", RequestID: "q1"})
	got := searchAnswer(c, "q1")

	if want := "b22b:b-1|a11a:a-1"; strings.Join(hitKeys(got), "|") != want {
		t.Errorf("hits %v, want %s: newest first across agents, each under the id the client knows it by", hitKeys(got), want)
	}
	if got.Read != 2 || got.Of != 2 || got.Capped {
		t.Errorf("read %d of %d capped=%v, want both agents read and nothing capped", got.Read, got.Of, got.Capped)
	}
	if h := got.Hits[0]; !strings.Contains(h.Snippet, "Staging DEPLOY") || len(h.Spans) != 2 {
		t.Errorf("the newest hit is %+v, want its snippet with both terms spanned", h)
	}
}

func TestASearchReadsAParkedAgent(t *testing.T) {
	fakeClaudeOnPath(t, "")
	dir := searchProjects(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	c.pollState(idAlpha, rpc.StateIdle)
	writeTranscriptLines(t, dir, idAlpha, recordLine("user", "a-1", "", "deploy it"))
	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idAlpha})
	c.awaitState(idAlpha, rpc.StateParked)

	c.send(rpc.Frame{Kind: rpc.FrameSearch, Text: "deploy", RequestID: "q1"})

	if got := searchAnswer(c, "q1"); strings.Join(hitKeys(got), "|") != "a11a:a-1" {
		t.Errorf("hits %v, want the parked agent's message: it is on the roster and a click opens it", hitKeys(got))
	}
}

func TestAForksInheritedRecordsAreItsSourcesHitsAndCountOnce(t *testing.T) {
	fakeClaudeOnPath(t, "")
	dir := searchProjects(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	c.pollState(idAlpha, rpc.StateIdle)
	writeTranscriptLines(t, dir, idAlpha, recordLine("user", "u-0", "", "the parent's first turn")) // a fork needs it on disk
	forkOf(c, idAlpha, idGamma, "")
	c.pollState(idGamma, rpc.StateIdle)
	inherited := []string{
		at(recordLine("user", "u-1", "", "deploy was asked"), "2026-09-29T10:00:00Z"),
		at(recordLine("assistant", "u-2", "u-1", "deploy was answered"), "2026-09-29T10:01:00Z"),
	}
	writeTranscriptLines(t, dir, idAlpha, inherited...)
	writeTranscriptLines(t, dir, idGamma, append(inherited, at(recordLine("user", "u-3", "u-2", "deploy again, as the fork"), "2026-09-29T10:02:00Z"))...)

	c.send(rpc.Frame{Kind: rpc.FrameSearch, Text: "deploy", RequestID: "q1"})
	got := searchAnswer(c, "q1")

	if want := "c33c:u-3|a11a:u-2|a11a:u-1"; strings.Join(hitKeys(got), "|") != want {
		t.Errorf("hits %v, want %s: the fork's copies are the source's hits, not its own", hitKeys(got), want)
	}
}

// heldReads makes every transcript read wait until release is closed, so a test can
// act while a search is mid-read. entered closes on the first read.
func heldReads(t *testing.T) (entered <-chan struct{}, release func()) {
	t.Helper()
	in, gate := make(chan struct{}), make(chan struct{})
	var once, open sync.Once
	prev := searchReader
	searchReader = func(f *os.File) io.ReaderAt {
		return readerFunc(func(p []byte, off int64) (int, error) {
			once.Do(func() { close(in) })
			<-gate
			return f.ReadAt(p, off)
		})
	}
	release = func() { open.Do(func() { close(gate) }) }
	t.Cleanup(func() { release(); searchReader = prev })
	return in, release
}

type readerFunc func(p []byte, off int64) (int, error)

func (f readerFunc) ReadAt(p []byte, off int64) (int, error) { return f(p, off) }

func searchedAgent(t *testing.T) (*testClient, func()) {
	t.Helper()
	fakeClaudeOnPath(t, "")
	dir := searchProjects(t)
	entered, release := heldReads(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	c.pollState(idAlpha, rpc.StateIdle)
	writeTranscriptLines(t, dir, idAlpha, recordLine("user", "a-1", "", "deploy it"))
	c.send(rpc.Frame{Kind: rpc.FrameSearch, Text: "deploy", RequestID: "q1"})
	select {
	case <-entered:
	case <-time.After(testTimeout):
		t.Fatal("the search never began reading")
	}
	return c, release
}

// readFor takes in what arrives for d: c.seen fills only while a wait reads.
func (c *testClient) readFor(d time.Duration) {
	deadline := time.After(d)
	for {
		select {
		case f, open := <-c.frames:
			if !open {
				return
			}
			c.seen = append(c.seen, f)
		case <-deadline:
			return
		}
	}
}

func searchedAfter(c *testClient, id string) bool {
	for _, f := range c.seen {
		if f.Kind == rpc.FrameSearchReply && f.RequestID == id && f.Search != nil && f.Search.Done {
			return true
		}
	}
	return false
}

func TestANewSearchReplacesTheOneInFlight(t *testing.T) {
	c, release := searchedAgent(t)

	c.send(rpc.Frame{Kind: rpc.FrameSearch, Text: "deploy", RequestID: "q2"})
	c.readFor(quietFor) // the daemon has the second ask before the first is let go
	release()
	got := searchAnswer(c, "q2")

	if strings.Join(hitKeys(got), "|") != "a11a:a-1" {
		t.Errorf("the second search found %v, want the agent's message", hitKeys(got))
	}
	c.readFor(quietFor)
	if searchedAfter(c, "q1") {
		t.Error("the replaced search still ended Done: its read must stop and say nothing")
	}
}

func TestAnEmptyQueryOnlyCancels(t *testing.T) {
	c, release := searchedAgent(t)

	c.send(rpc.Frame{Kind: rpc.FrameSearch, Text: "", RequestID: "q1"})
	c.readFor(quietFor)
	release()
	c.readFor(quietFor)

	if searchedAfter(c, "q1") {
		t.Error("a cancelled search ended Done")
	}
}

func TestAQueryWithNoWordLongEnoughIsAnsweredDoneAtOnce(t *testing.T) {
	fakeClaudeOnPath(t, "")
	searchProjects(t)
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.send(rpc.Frame{Kind: rpc.FrameSearch, Text: "a b", RequestID: "q1"})

	if got := searchAnswer(c, "q1"); len(got.Hits) != 0 {
		t.Errorf("hits %v for a query nothing can be built on, want none and Done", hitKeys(got))
	}
}

func TestClosingAClientCancelsItsSearch(t *testing.T) {
	mine, theirs := net.Pipe()
	t.Cleanup(func() { _ = theirs.Close() })
	c := newClient(mine)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c.beginSearch(cancel)
	c.close()

	if ctx.Err() == nil {
		t.Error("a client that hung up left its search running")
	}
}

func TestASearchBeganOnAClientThatHasHungUpIsCancelledAtOnce(t *testing.T) {
	mine, theirs := net.Pipe()
	t.Cleanup(func() { _ = theirs.Close() })
	c := newClient(mine)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	c.close()
	c.beginSearch(cancel)

	if ctx.Err() == nil {
		t.Error("a search began after the hang-up kept running")
	}
}

func TestASnapshotHoldsTheNewestTwoHundredAndSaysWhenItCutAny(t *testing.T) {
	run := &searchRun{of: 3}
	base := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := range 250 {
		run.hits = append(run.hits, rpc.SearchHit{SessionID: "s", MessageID: "m" + strconv.Itoa(i), At: base.Add(time.Duration(i) * time.Minute)})
	}

	snap := run.snapshot(false)

	if len(snap.Hits) != searchMaxHits || snap.Hits[0].MessageID != "m249" || snap.Hits[searchMaxHits-1].MessageID != "m50" || !snap.Capped || snap.Done {
		t.Errorf("snapshot of %d hits capped=%v done=%v, first %s last %s, want the newest %d, capped, not done",
			len(snap.Hits), snap.Capped, snap.Done, snap.Hits[0].MessageID, snap.Hits[len(snap.Hits)-1].MessageID, searchMaxHits)
	}
}

func TestASnapshotPutsAHitWithNoTimeAfterEveryOneWithOne(t *testing.T) {
	run := &searchRun{hits: []rpc.SearchHit{
		{SessionID: "s", MessageID: "no-time"},
		{SessionID: "s", MessageID: "old", At: time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)},
	}}

	if got := run.snapshot(true).Hits; got[0].MessageID != "old" || got[1].MessageID != "no-time" {
		t.Errorf("order %s then %s, want the dated hit first", got[0].MessageID, got[1].MessageID)
	}
}

func TestSnapshotsOfAReadGoOutOnceAtOnceAndOnceMoreAfterAPause(t *testing.T) {
	var sent atomic.Int32
	sender := &searchSender{send: func() { sent.Add(1) }}

	for range 5 { // five files finish together
		sender.changed()
	}
	if got := sent.Load(); got != 1 {
		t.Fatalf("%d snapshots went out for a burst, want the first at once and no more yet", got)
	}
	time.Sleep(3 * searchFlush)
	if got := sent.Load(); got != 2 {
		t.Errorf("%d snapshots after the pause, want the burst's rest said once more", got)
	}
	sender.changed() // the pause was long enough to go out at once
	sender.changed() // and this one is a snapshot due, on its timer
	sender.stop()
	time.Sleep(3 * searchFlush)
	if got := sent.Load(); got != 3 {
		t.Errorf("%d snapshots after stop, want 3: a finished read says its last itself, and a timer left behind says nothing", got)
	}
}

// A fork's pane shows what it inherited, and a search is of what a pane shows: when the source is
// not itself searched - it was ended - the fork's copy is the only one there is.
func TestAForkOfAnEndedSourceKeepsWhatItInherited(t *testing.T) {
	fakeClaudeOnPath(t, "")
	dir := searchProjects(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	c.pollState(idAlpha, rpc.StateIdle)
	writeTranscriptLines(t, dir, idAlpha, recordLine("user", "u-0", "", "the parent's first turn")) // a fork needs it on disk
	forkOf(c, idAlpha, idGamma, "")
	c.pollState(idGamma, rpc.StateIdle)
	inherited := []string{
		at(recordLine("user", "u-1", "", "deploy was asked"), "2026-09-29T10:00:00Z"),
		at(recordLine("assistant", "u-2", "u-1", "deploy was answered"), "2026-09-29T10:01:00Z"),
	}
	writeTranscriptLines(t, dir, idAlpha, inherited...)
	writeTranscriptLines(t, dir, idGamma, append(inherited, at(recordLine("user", "u-3", "u-2", "deploy again, as the fork"), "2026-09-29T10:02:00Z"))...)
	c.send(rpc.Frame{Kind: rpc.FrameStop, SessionID: idAlpha})
	c.awaitState(idAlpha, rpc.StateEnded)

	c.send(rpc.Frame{Kind: rpc.FrameSearch, Text: "deploy", RequestID: "q1"})
	got := searchAnswer(c, "q1")

	if want := "c33c:u-3|c33c:u-2|c33c:u-1"; strings.Join(hitKeys(got), "|") != want {
		t.Errorf("hits %v, want %s: nothing else holds the copy, so the fork's pane's messages are the fork's hits", hitKeys(got), want)
	}
}
