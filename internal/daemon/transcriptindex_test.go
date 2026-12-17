package daemon

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

// The park book's transcript check ran a full projects-directory lookup per row
// on every status report (the large-fleet audit's C4). These tests
// hold the replacement to the three things it must keep: a report costs one look
// at the tree plus a lookup only for a row it has not settled, a transcript that
// appears or goes is never hidden, and a clock too coarse to tell two writes
// apart cannot hide one.

type parkTree struct {
	t        *testing.T
	projects string
}

func newParkTree(t *testing.T, dirs int) *parkTree {
	t.Helper()
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	pt := &parkTree{t: t, projects: projects}
	for i := range dirs {
		pt.mkdir(fmt.Sprintf("-work-project-%02d", i))
	}
	return pt
}

func (pt *parkTree) mkdir(name string) string {
	pt.t.Helper()
	dir := filepath.Join(pt.projects, name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		pt.t.Fatal(err)
	}
	return dir
}

func (pt *parkTree) plant(dir string) (id string) {
	pt.t.Helper()
	id = uuid.NewString()
	pt.plantAs(dir, id)
	return id
}

func (pt *parkTree) plantAs(dir, id string) string {
	pt.t.Helper()
	path := filepath.Join(pt.projects, dir, id+".jsonl")
	if err := os.WriteFile(path, []byte("{}\n"), 0o644); err != nil {
		pt.t.Fatal(err)
	}
	return path
}

// settle makes the tree look as it does a minute after anything last wrote to
// it: every directory's modification time older than the settle window.
func (pt *parkTree) settle() {
	pt.t.Helper()
	old := time.Now().Add(-10 * settleWindow)
	entries, err := os.ReadDir(pt.projects)
	if err != nil {
		pt.t.Fatal(err)
	}
	for _, e := range entries {
		if err := os.Chtimes(filepath.Join(pt.projects, e.Name()), old, old); err != nil {
			pt.t.Fatal(err)
		}
	}
	if err := os.Chtimes(pt.projects, old, old); err != nil {
		pt.t.Fatal(err)
	}
}

func records(ids ...string) []parkedRecord {
	recs := make([]parkedRecord, len(ids))
	for i, id := range ids {
		recs[i] = parkedRecord{ID: id, Name: fmt.Sprintf("agent-%d", i), Dir: "/work", Parked: time.Now()}
	}
	return recs
}

// countingIndex is an index whose lookups are counted: the one place a report
// reads the whole projects tree for a row.
func countingIndex() (*transcriptIndex, *int) {
	idx := newTranscriptIndex()
	n := new(int)
	lookup := idx.lookup
	idx.lookup = func(id string) (string, bool) {
		*n++
		return lookup(id)
	}
	return idx, n
}

func reported(t *testing.T, idx *transcriptIndex, recs []parkedRecord) map[string]bool {
	t.Helper()
	got := make(map[string]bool)
	for _, st := range parkedStatuses(recs, idx) {
		got[st.ID] = true
	}
	return got
}

// A row's lookup is paid once, however many reports follow: a hit is revalidated
// by one Lstat, a miss is remembered while the tree is unchanged and settled.
// Before, every report paid one lookup per row.
func TestParkedRowsAreLookedUpOnceNotOncePerReport(t *testing.T) {
	pt := newParkTree(t, 12)
	with := []string{pt.plant("-work-project-01"), pt.plant("-work-project-07"), pt.plant("-work-project-11")}
	without := []string{uuid.NewString(), uuid.NewString(), uuid.NewString()}
	recs := records(append(append([]string(nil), with...), without...)...)
	pt.settle()

	idx, lookups := countingIndex()
	const reports = 25
	for range reports {
		got := reported(t, idx, recs)
		if len(got) != len(with) {
			t.Fatalf("a report offers %d rows, want the %d with a transcript", len(got), len(with))
		}
		for _, id := range with {
			if !got[id] {
				t.Fatalf("a report left out %s, which has a transcript", id)
			}
		}
	}
	if *lookups != len(recs) {
		t.Errorf("%d reports over %d rows made %d projects-tree lookups, want %d (one per row, then none): "+
			"each report must not pay per row", reports, len(recs), *lookups, len(recs))
	}
}

// A hit is checked again every report by the one Lstat a lookup ends in, so a
// transcript deleted since is never reported from memory.
func TestAFoundTranscriptThatGoesIsNotReportedFromMemory(t *testing.T) {
	pt := newParkTree(t, 4)
	id := pt.plant("-work-project-01")
	recs := records(id)
	pt.settle()
	idx := newTranscriptIndex()

	if !reported(t, idx, recs)[id] {
		t.Fatal("the row with a transcript was not offered")
	}
	if err := os.Remove(filepath.Join(pt.projects, "-work-project-01", id+".jsonl")); err != nil {
		t.Fatal(err)
	}
	if reported(t, idx, recs)[id] {
		t.Error("a transcript deleted since the last report was still offered")
	}
}

// A transcript moved to another project directory is found there, in the report
// that sees it gone from where it was.
func TestAFoundTranscriptThatMovesIsFoundWhereItWent(t *testing.T) {
	pt := newParkTree(t, 4)
	id := pt.plant("-work-project-01")
	recs := records(id)
	pt.settle()
	idx := newTranscriptIndex()

	if !reported(t, idx, recs)[id] {
		t.Fatal("the row with a transcript was not offered")
	}
	from := filepath.Join(pt.projects, "-work-project-01", id+".jsonl")
	to := filepath.Join(pt.projects, "-work-project-03", id+".jsonl")
	if err := os.Rename(from, to); err != nil {
		t.Fatal(err)
	}
	if !reported(t, idx, recs)[id] {
		t.Error("a transcript moved to another project directory was no longer offered")
	}
	if got := idx.found[id]; got != to {
		t.Errorf("the index remembers %q, want the new path %q", got, to)
	}
}

// A fork writes its transcript on its first turn, into a project directory that
// already exists: nothing at the root of the tree moves, so a miss remembered
// against the root alone would hide it for good. And a transcript put back by
// hand shows up the same way.
func TestATranscriptThatAppearsLaterInAnExistingDirectoryIsFound(t *testing.T) {
	pt := newParkTree(t, 6)
	id := uuid.NewString()
	recs := records(id)
	pt.settle()
	idx, lookups := countingIndex()

	if reported(t, idx, recs)[id] {
		t.Fatal("a row with no transcript was offered")
	}
	reported(t, idx, recs)
	if *lookups != 1 {
		t.Fatalf("the miss was looked up %d times over two settled reports, want it remembered after one", *lookups)
	}

	pt.plantAs("-work-project-04", id)
	if !reported(t, idx, recs)[id] {
		t.Error("a transcript created in an existing project directory stayed hidden by the remembered miss")
	}
}

func TestATranscriptThatAppearsInANewProjectDirectoryIsFound(t *testing.T) {
	pt := newParkTree(t, 3)
	id := uuid.NewString()
	recs := records(id)
	pt.settle()
	idx := newTranscriptIndex()

	if reported(t, idx, recs)[id] {
		t.Fatal("a row with no transcript was offered")
	}
	pt.plantAs(pt.mkdirName("-work-brand-new"), id)
	if !reported(t, idx, recs)[id] {
		t.Error("a transcript in a project directory created since the last report stayed hidden")
	}
}

func (pt *parkTree) mkdirName(name string) string {
	pt.t.Helper()
	pt.mkdir(name)
	return name
}

// A filesystem whose clock cannot tell two writes in one tick apart leaves a
// directory's modification time unchanged by a file created right after a scan
// of it. A tree touched within the settle window is therefore never trusted for
// a miss - the rule git's racy index uses - so the later file is found.
func TestAMissIsNotRememberedWhileATreeIsStillSettling(t *testing.T) {
	pt := newParkTree(t, 3)
	pt.settle()
	dir := filepath.Join(pt.projects, "-work-project-01")
	recent := time.Now()
	if err := os.Chtimes(dir, recent, recent); err != nil {
		t.Fatal(err)
	}
	id := uuid.NewString()
	recs := records(id)
	idx, lookups := countingIndex()

	if reported(t, idx, recs)[id] {
		t.Fatal("a row with no transcript was offered")
	}
	// A creation the clock cannot see: the directory keeps the time it had.
	pt.plantAs("-work-project-01", id)
	if err := os.Chtimes(dir, recent, recent); err != nil {
		t.Fatal(err)
	}
	if !reported(t, idx, recs)[id] {
		t.Error("a transcript written inside the clock's tick of the last scan stayed hidden by a remembered miss")
	}
	if *lookups < 2 {
		t.Errorf("%d lookups over two reports of an unsettled tree, want the miss asked again", *lookups)
	}
}

// What a report remembers is bounded by what the park book holds: a row that
// left the book (a wake, a stop) leaves the index with it.
func TestTheIndexForgetsRowsThatLeftTheBook(t *testing.T) {
	pt := newParkTree(t, 3)
	kept, gone := pt.plant("-work-project-00"), uuid.NewString()
	pt.settle()
	idx := newTranscriptIndex()
	parkedStatuses(records(kept, gone, uuid.NewString()), idx)

	parkedStatuses(records(kept), idx)
	if n := len(idx.found) + len(idx.absent); n != 1 {
		t.Errorf("the index holds %d rows after the book shrank to one, want 1", n)
	}
}

// fleet() is called from reports, spawns, names and imports on several
// goroutines; one index serves them all.
func TestTheServerKeepsOneIndexAcrossReports(t *testing.T) {
	pt := newParkTree(t, 8)
	s := newServer(tempSocket(t))
	var ids []string
	for i := range 6 {
		id := uuid.NewString()
		if i%2 == 0 {
			pt.plantAs("-work-project-03", id)
		}
		ids = append(ids, id)
		if err := s.parked.add(parkedRecord{ID: id, Name: fmt.Sprintf("agent-%d", i), Dir: "/work", Parked: time.Now()}); err != nil {
			t.Fatal(err)
		}
	}
	pt.settle()
	lookups := new(int)
	lookup := s.tindex.lookup
	s.tindex.lookup = func(id string) (string, bool) {
		*lookups++
		return lookup(id)
	}

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 5 {
				if got := len(s.fleet().Parked); got != 3 {
					t.Errorf("a report lists %d parked rows, want the 3 with a transcript", got)
				}
			}
		})
	}
	wg.Wait()
	if *lookups != len(ids) {
		t.Errorf("20 reports over %d park-book rows made %d lookups, want %d", len(ids), *lookups, len(ids))
	}
}

// An empty book is the ordinary case: it costs the tree no look at all, and
// whatever the index held for rows that left is let go.
func TestAnEmptyBookDoesNotReadTheTree(t *testing.T) {
	pt := newParkTree(t, 3)
	idx := newTranscriptIndex()
	parkedStatuses(records(pt.plant("-work-project-00"), uuid.NewString()), idx)
	idx.stamps = []dirStamp{{name: "sentinel", mod: 1}}

	if got := parkedStatuses(nil, idx); len(got) != 0 {
		t.Fatalf("an empty book reports %d rows", len(got))
	}
	if len(idx.stamps) != 1 || idx.stamps[0].name != "sentinel" {
		t.Errorf("an empty book took a look at the tree: stamps are %v", idx.stamps)
	}
	if n := len(idx.found) + len(idx.absent); n != 0 {
		t.Errorf("the index holds %d rows after the book emptied, want none", n)
	}
}

// A book whose every row is a hit needs no more than each row's Lstat: the tree
// is stamped only when a row has to be looked up.
func TestABookOfValidatedHitsDoesNotReadTheTree(t *testing.T) {
	pt := newParkTree(t, 3)
	recs := records(pt.plant("-work-project-00"), pt.plant("-work-project-02"))
	pt.settle()
	idx := newTranscriptIndex()
	if got := parkedStatuses(recs, idx); len(got) != 2 {
		t.Fatalf("the first report offers %d rows, want 2", len(got))
	}
	idx.stamps = []dirStamp{{name: "sentinel", mod: 1}}

	if got := parkedStatuses(recs, idx); len(got) != 2 {
		t.Fatalf("the second report offers %d rows, want 2", len(got))
	}
	if len(idx.stamps) != 1 || idx.stamps[0].name != "sentinel" {
		t.Errorf("a report of validated hits took a look at the tree: stamps are %v", idx.stamps)
	}
}

// A change older than the settle window by the time the next report comes - a
// quiet fleet may not report for a minute - is told from the tree's stamps
// alone: the directory reads settled, and only its different time says a file
// came. Held apart from the settle rule, which a report right after the change
// satisfies by itself.
func TestAChangeAlreadyOlderThanTheSettleWindowIsFoundByTheTreesStamps(t *testing.T) {
	for _, c := range []struct{ name, dir string }{
		{"an existing project directory (a fork's first turn)", "-work-project-01"},
		{"a new project directory", "-work-project-new"},
	} {
		t.Run(c.name, func(t *testing.T) {
			pt := newParkTree(t, 3)
			id := uuid.NewString()
			recs := records(id)
			pt.settle()
			idx, lookups := countingIndex()
			if reported(t, idx, recs)[id] {
				t.Fatal("a row with no transcript was offered")
			}

			if c.dir != "-work-project-01" {
				pt.mkdir(c.dir)
			}
			pt.plantAs(c.dir, id)
			older := time.Now().Add(-5 * settleWindow) // settled, and not the time it had
			if err := os.Chtimes(filepath.Join(pt.projects, c.dir), older, older); err != nil {
				t.Fatal(err)
			}
			if !reported(t, idx, recs)[id] {
				t.Errorf("a transcript created in %s stayed hidden by the remembered miss, with the tree settled", c.name)
			}
			if *lookups != 2 {
				t.Errorf("%d lookups, want the miss asked again once the tree changed (2)", *lookups)
			}
		})
	}
}

// A hit under a project directory that has since become a symlink is a path
// transcriptPath would not look in (a wake would be refused), so it is not offered.
func TestAHitUnderADirectoryThatBecameASymlinkIsNotOffered(t *testing.T) {
	pt := newParkTree(t, 3)
	id := pt.plant("-work-project-01")
	recs := records(id)
	pt.settle()
	idx := newTranscriptIndex()
	if !reported(t, idx, recs)[id] {
		t.Fatal("the row with a transcript was not offered")
	}

	away := filepath.Join(t.TempDir(), "-work-project-01")
	dir := filepath.Join(pt.projects, "-work-project-01")
	if err := os.Rename(dir, away); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(away, dir); err != nil {
		t.Fatal(err)
	}
	if _, want := transcriptPath(id); want {
		t.Fatal("transcriptPath finds a transcript behind a symlinked project directory: the probe asserts nothing")
	}
	if reported(t, idx, recs)[id] {
		t.Error("a transcript behind a symlinked project directory was still offered from memory")
	}
}

// A lookup that cannot enter a directory records a miss, and putting the
// permissions back moves no modification time: the directory's mode is part of
// what a miss is held against.
func TestAMissFromAnUnreadableDirectoryEndsWhenItsPermissionsReturn(t *testing.T) {
	pt := newParkTree(t, 3)
	id := pt.plant("-work-project-02")
	recs := records(id)
	pt.settle()
	dir := filepath.Join(pt.projects, "-work-project-02")
	if err := os.Chmod(dir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	idx := newTranscriptIndex()
	if reported(t, idx, recs)[id] {
		t.Skip("this user can read a directory with no permissions")
	}

	if err := os.Chmod(dir, 0o755); err != nil { // no Chtimes: the directory's time is what it was
		t.Fatal(err)
	}
	if !reported(t, idx, recs)[id] {
		t.Error("a transcript stayed hidden after its directory became readable again")
	}
}

// settleWindow must outlast the coarsest modification-time tick a filesystem
// keeps (a whole second on HFS+ and ext3), or a file created right after a scan
// can leave a directory's time unchanged and the miss stands.
func TestTheSettleWindowOutlastsTheCoarsestClockTick(t *testing.T) {
	const coarsestTick = time.Second
	if settleWindow < 2*coarsestTick {
		t.Errorf("settleWindow is %v, want at least twice the %v tick of a whole-second clock", settleWindow, coarsestTick)
	}
}
