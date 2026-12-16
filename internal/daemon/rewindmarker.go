package daemon

// Holding a rewind's receipt until claude's marker is on disk.
//
// Claude answers a rewind_conversation on stdout at once and appends the
// last-prompt marker that makes the rewind real about 100 ms later, in its
// transcript writer's next batch (2.1.288 to 2.1.347, rewind-hop-*.jsonl). A
// window re-reads the conversation when the receipt reaches it, so a receipt
// that went out first sent the read to a file with no marker yet: it came back
// with the turns just rewound. fanOut waits here instead, so the receipt is
// what the window's re-read has always taken it for.

import (
	"bufio"
	"io"
	"os"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// rewindMarkerWait bounds how long a rewind's receipt is held for its marker.
var rewindMarkerWait = 2 * time.Second

// rewindMark is where a rewind's marker will land: the transcript the agent was
// writing, and how long it was before the request went out.
type rewindMark struct {
	path string
	from int64
}

// rewind writes a rewind_conversation, noting first the transcript it will
// mark. Both of the verbs that rewind a conversation go through it.
func (a *agent) rewind(target, lastSeen string) error {
	a.noteRewindMark()
	_, err := a.sess.Rewind(target, lastSeen)
	return err
}

// noteRewindMark records the conversation claude is writing now - after a
// /clear that is not the id this agent was spawned under - and its length.
func (a *agent) noteRewindMark() {
	var mark rewindMark
	if path, ok := transcriptPath(a.conversation()); ok {
		if info, ok := regularTranscript(path); ok {
			mark = rewindMark{path: path, from: info.Size()}
		}
	}
	a.mu.Lock()
	a.rewindMark = mark
	a.mu.Unlock()
}

// holdRewindReceipt blocks fanOut, and so this agent's events alone, until the
// marker a rewound receipt stands for is on disk, or the bound passes.
func (a *agent) holdRewindReceipt(ev core.Event) {
	if ev.Kind != core.KindRewindReceipt || ev.Rewind == nil {
		return
	}
	a.mu.Lock()
	mark := a.rewindMark
	a.rewindMark = rewindMark{}
	a.mu.Unlock()
	if !ev.Rewind.Rewound || mark.path == "" {
		return
	}
	if !awaitRewindMarker(mark.path, mark.from, rewindMarkerWait) {
		logf("wake: session %s: claude's rewind marker was not on disk after %s; its receipt goes out without it", a.id, rewindMarkerWait)
	}
}

// awaitRewindMarker reports whether a rewound marker is in the transcript past
// from, waiting up to bound for one. The watch is armed before the first look,
// so a write between the two is not missed, and it is closed before this
// returns. With no watch to wait on it looks once.
func awaitRewindMarker(path string, from int64, bound time.Duration) bool {
	changes, stop := WatchConfig(path, logf)
	defer stop()
	if changes == nil {
		return markerPast(path, from)
	}
	timer := time.NewTimer(bound)
	defer timer.Stop()
	for {
		if markerPast(path, from) {
			return true
		}
		select {
		case <-changes:
		case <-timer.C:
			return markerPast(path, from)
		}
	}
}

// markerPast reads only what the transcript gained since from. A line still
// being written does not decode, and is looked at again on the next change.
func markerPast(path string, from int64) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return false
	}
	br := bufio.NewReaderSize(f, 64*1024)
	for {
		line, err := readTranscriptLine(br)
		if n, ok := core.DecodeTranscriptNode(line); ok && n.Rewound {
			return true
		}
		if err != nil {
			return false
		}
	}
}
