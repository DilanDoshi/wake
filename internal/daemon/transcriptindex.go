package daemon

import (
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"
)

// settleWindow is how recent a project directory's modification time may be
// before a miss is not trusted: a clock that cannot tell two writes apart (whole
// seconds on HFS+ and ext3) leaves it unchanged by a file created right after a
// scan - git's racy-index rule, at twice the coarsest tick.
const settleWindow = 2 * time.Second

// dirStamp is one project directory as a report saw it. The mode is here since
// a lookup that could not enter a directory records a miss, and putting the
// permissions back moves no modification time.
type dirStamp struct {
	name string
	mod  int64
	mode fs.FileMode
}

// transcriptIndex remembers which park-book rows have a transcript, so a status
// report does not search the projects tree for every row. transcriptPath stays
// the one lookup; this decides only when it is asked again. A hit is revalidated
// by an Lstat each report. A miss is kept only while every project directory's
// time is unchanged and settled: creating a file moves its directory's time, so
// a fork's first transcript, a new project directory and one put back by hand
// are found. Nothing is decoded and no slug is read.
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
// so a row that left the park book leaves the index. The tree is stamped when a
// row needs more than its Lstat, and not at all for a book of validated hits.
func (x *transcriptIndex) present(ids []string) map[string]bool {
	x.mu.Lock()
	defer x.mu.Unlock()
	found := make(map[string]string, len(ids))
	absent := make(map[string]bool, len(ids))
	has := make(map[string]bool, len(ids))
	var settled, observed bool
	for _, id := range ids {
		if path, ok := x.found[id]; ok && stillATranscript(path) {
			found[id], has[id] = path, true
			continue
		}
		if !observed {
			settled, observed = x.observe(), true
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

// stillATranscript is what transcriptPath would say of this path: a regular file
// in a real project directory, which a directory since replaced by a symlink is not.
func stillATranscript(path string) bool {
	dir, err := os.Lstat(filepath.Dir(path))
	if err != nil || !dir.IsDir() {
		return false
	}
	_, ok := regularTranscript(path)
	return ok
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

// treeStamps is every project directory's name and modification time. False
// when the tree cannot be read whole.
func treeStamps(projects string) ([]dirStamp, bool) {
	dirs, err := projectDirs(projects)
	if err != nil {
		return nil, false
	}
	stamps := make([]dirStamp, 0, len(dirs))
	for _, e := range dirs {
		info, err := e.Info()
		if err != nil {
			return nil, false
		}
		stamps = append(stamps, dirStamp{name: e.Name(), mod: info.ModTime().UnixNano(), mode: info.Mode()})
	}
	return stamps, true
}
