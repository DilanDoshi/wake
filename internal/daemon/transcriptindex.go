package daemon

import (
	"os"
	"slices"
	"sync"
	"time"
)

// settleWindow is how recent a project directory's modification time may be
// before a miss recorded beside it is not trusted. A filesystem whose clock
// cannot tell two writes apart (HFS+ and ext3 keep whole seconds) leaves the
// time unchanged by a file created right after a scan, so a directory touched
// inside the window is looked at again - git's racy-index rule - at twice the
// coarsest tick.
const settleWindow = 2 * time.Second

// dirStamp is one project directory as a report saw it.
type dirStamp struct {
	name string
	mod  int64
}

// transcriptIndex remembers which park-book rows have a transcript, so a status
// report does not search the projects tree for every row (perf-audit-2026-12,
// C4: 26 ms of CPU a report at 50 rows). transcriptPath stays the one lookup;
// this decides only when it is asked again.
//
//   - A hit is revalidated by an Lstat each report, so a deleted transcript is
//     never reported from memory and a moved one is found where it went.
//   - A miss is remembered only while the tree is unchanged since it was proved
//     and settled (settleWindow). Creating a file moves its project directory's
//     time, which is how a fork's first transcript, a new project directory and
//     one put back by hand are all found. Nothing is read off a slug or decoded.
type transcriptIndex struct {
	mu     sync.Mutex
	lookup func(id string) (string, bool) // transcriptPath; a field so a test can count it
	found  map[string]string
	absent map[string]bool
	stamps []dirStamp // the tree absent was proved against; nil when it is not trusted
}

func newTranscriptIndex() *transcriptIndex {
	return &transcriptIndex{lookup: transcriptPath, found: map[string]string{}, absent: map[string]bool{}}
}

// present is which of ids have a transcript. It holds only the rows it is given,
// so a row that left the park book leaves the index.
func (x *transcriptIndex) present(ids []string) map[string]bool {
	if len(ids) == 0 {
		return nil
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	settled := x.observe()
	found := make(map[string]string, len(ids))
	absent := make(map[string]bool, len(ids))
	has := make(map[string]bool, len(ids))
	for _, id := range ids {
		if path, ok := x.found[id]; ok {
			if _, ok := regularTranscript(path); ok {
				found[id], has[id] = path, true
				continue
			}
		}
		if x.absent[id] {
			absent[id] = true
			continue
		}
		if path, ok := x.lookup(id); ok {
			found[id], has[id] = path, true
		} else if settled {
			absent[id] = true
		}
	}
	x.found, x.absent = found, absent
	return has
}

// observe takes this report's stamps of the projects tree, forgets the misses
// they no longer vouch for and reports whether a miss may be recorded now.
func (x *transcriptIndex) observe() bool {
	now := time.Now()
	stamps, ok := treeStamps(ProjectsDir())
	settled := ok && !slices.ContainsFunc(stamps, func(s dirStamp) bool {
		return s.mod >= now.Add(-settleWindow).UnixNano()
	})
	if !settled || !slices.Equal(stamps, x.stamps) {
		clear(x.absent)
	}
	x.stamps = nil
	if settled {
		x.stamps = stamps
	}
	return settled
}

// treeStamps is every project directory's name and modification time, the same
// directories transcriptPath looks in. False when the tree cannot be read whole.
func treeStamps(projects string) ([]dirStamp, bool) {
	entries, err := os.ReadDir(projects)
	if err != nil {
		return nil, false
	}
	stamps := make([]dirStamp, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, false
		}
		stamps = append(stamps, dirStamp{name: e.Name(), mod: info.ModTime().UnixNano()})
	}
	return stamps, true
}
