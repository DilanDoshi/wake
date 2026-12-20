package daemon

// The conversation a session already had, read back off claude's own disk.
//
// # Why the daemon reads it and not the TUI
//
// The file is a Claude format, and internal/ui may not know one - it sees Wake's
// own Event and nothing else. discover.go is already the airlock for this
// particular format and holds the three keys it reads to one file; this is the
// fourth reader of the same directory and it goes through core.
//
// # Why the path is found rather than built
//
// The project-dir slug is lossy - `/`, `.`, ` ` and `_` all map to `-` - so a
// path built from a directory is a guess, and slugOf may only ever appear as an
// operand of == or != for exactly that reason. A transcript is found by looking
// for its id as a *filename*, which is what sessionIDOf already reads.

import (
	"bufio"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// historyEvents bounds how many events one conversation hands back.
//
// The tail rather than the head: somebody reopening a conversation wants where
// it got to, and a transcript can be tens of thousands of lines. It is a client
// bound as much as a wire one - internal/ui renders every event it is given
// through glamour, and a re-wrap is proportional to what it holds.
const historyEvents = 400

// historyBytes bounds the same reply in bytes, and it is the bound that
// actually protects the client.
//
// 400 events is not a size: one line can be a megabyte, so 400 of them is 400.
// A review measured 400 realistic file-reading turns encoding to a **39MB**
// frame - past rpc's 16MB cap, which means the client's scanner refuses it,
// ReadFrames ends, and the socket ends with it. That is not a pane missing its
// history: it is every session's events stopping and the window reattaching.
//
// Four megabytes is a quarter of that cap, which leaves room for the frame's
// own envelope and for the events still arriving beside it.
const historyBytes = 4 << 20

// History is the conversation on disk for one session, oldest last-400 first,
// as its live branch - a rewind's dead turns are on disk and dropped here.
//
// An id with no transcript is not an error: a session that has never taken a
// turn has no file yet, and neither does one somebody started outside a
// directory claude tracks. The caller draws nothing, which is what it would
// have drawn anyway.
//
// Two passes over the file. The first reads only the tree - one small node per
// line, no content - and reconstructs which uuids are live; the second emits
// the events of the live lines, tail-bounded. Two passes rather than holding
// the file so that memory stays proportional to the node index plus the tail
// ring, never the whole file's content.
func History(id string) ([]core.Event, error) {
	path, ok := transcriptPath(id)
	if !ok {
		return nil, nil
	}
	return historyAt(path, id, -1)
}

// historyAt is History over the file at path, read only to its first size bytes
// when size is not negative. claude only appends, so a prefix is the
// conversation as it stood when the file was that long.
func historyAt(path, id string, size int64) ([]core.Event, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	var r io.ReadSeeker = f
	if size >= 0 {
		r = io.NewSectionReader(f, 0, size)
	}
	active, err := activeBranchOf(r)
	if err != nil {
		return nil, err
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	return liveHistory(r, id, active)
}

// transcriptSize is how long this session's transcript is now, 0 for none.
func transcriptSize(id string) int64 {
	path, ok := transcriptPath(id)
	if !ok {
		return 0
	}
	info, ok := regularTranscript(path)
	if !ok {
		return 0
	}
	return info.Size()
}

// activeBranchOf reads a transcript's tree - identity and rewind markers, no
// content - and returns the uuids on its live branch. Memory is one small node
// per line, never the line itself, which is the whole reason History reads the
// file twice rather than once into events. See core.ActiveBranch.
func activeBranchOf(r io.Reader) (map[string]bool, error) {
	br := bufio.NewReaderSize(r, 64*1024)
	var nodes []core.TranscriptNode
	for {
		line, err := readTranscriptLine(br)
		if len(line) > 0 {
			if n, ok := core.DecodeTranscriptNode(line); ok {
				nodes = append(nodes, n)
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return core.ActiveBranch(nodes), nil
			}
			return nil, err
		}
	}
}

// recordUUIDs is every record uuid in a transcript, dead branches included -
// identity only, no content, the way activeBranchOf reads it.
func recordUUIDs(r io.Reader) (map[string]bool, error) {
	br := bufio.NewReaderSize(r, 64*1024)
	uuids := make(map[string]bool)
	for {
		line, err := readTranscriptLine(br)
		if n, ok := core.DecodeTranscriptNode(line); len(line) > 0 && ok && n.UUID != "" {
			uuids[n.UUID] = true
			// A message taken up mid-turn restores under the stamp it carries.
			if n.Source != "" {
				uuids[n.Source] = true
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return uuids, nil
			}
			return nil, err
		}
	}
}

// trimRing drops events from the front of ring - and the bytes it counted for
// them - until both are back within historyEvents/historyBytes. The one
// tail-keeping rule a session's own history and a workflow agent's own
// transcript (workflowdisk.go) both read back under.
func trimRing(ring []core.Event, bytes int) ([]core.Event, int) {
	for len(ring) > historyEvents || (bytes > historyBytes && len(ring) > 1) {
		bytes -= len(ring[0].Text)
		ring = ring[1:]
	}
	return ring, bytes
}

// liveHistory emits the events of the live branch's lines, tail-bounded. A line
// whose node uuid is not in active is a rewound dead-branch turn: it is skipped
// whole and its content is never decoded. A line with no tree node - the
// on-disk chatter, and the rewind markers themselves - is not a branch node and
// passes through as before.
func liveHistory(r io.Reader, id string, active map[string]bool) ([]core.Event, error) {
	// A ring rather than everything-then-slice. A transcript carries whole file
	// contents inside attachment records, so "read it all and keep the last
	// 400" is memory proportional to the file - and the tail's backing array
	// would hold the rest of it alive afterwards.
	ring := make([]core.Event, 0, historyEvents)
	bytes := 0
	keep := func(ev core.Event) {
		// Raw is the undecoded line, and nothing above internal/core may read
		// it. Dropped here because it is the whole of what makes an event
		// large, and this is the one path that holds hundreds at once.
		ev.Raw = nil
		// Stamped because the on-disk key is `sessionId` where the stream's is
		// `session_id`, and this is the caller that knows which file it opened.
		ev.SessionID = id
		bytes += len(ev.Text)
		ring = append(ring, ev)
		ring, bytes = trimRing(ring, bytes)
	}

	// A probe (probe.go) leaves its command and its reply on disk; Wake
	// suppresses them live and drops them here on the way back, so a reopened
	// conversation never shows a question Wake asked on its own. See probeLine.
	// A resume (usagelimit.go) is kept, marked as Wake's.
	keepFiltered := func(ev core.Event) {
		if !probeLine(ev) {
			keep(resumedLine(ev))
		}
	}

	// bufio.Reader rather than Scanner: a Scanner *stops* on a line longer than
	// its buffer, so one oversized attachment would mean no history at all for
	// that conversation. This reads the long line in pieces and drops it.
	br := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := readTranscriptLine(br)
		if len(line) > 0 {
			// Skip only a line that carries a uuid the reconstruction ruled
			// dead; everything else - live nodes, chatter, markers - is kept.
			if node, ok := core.DecodeTranscriptNode(line); !ok || node.UUID == "" || active[node.UUID] {
				events, decErr := core.DecodeTranscriptLine(line)
				if decErr != nil {
					// One unreadable line is not an unreadable conversation.
					logf("wake: session %s has a transcript line that could not be decoded: %v", id, decErr)
				}
				for _, ev := range events {
					keepFiltered(ev)
				}
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return ring, nil
			}
			return nil, err
		}
	}
}

// probeLine reports whether a restored event is a probe's own: its bare command,
// or a reply only that command produces.
//
// The reply is on disk as a system/local_command record, which core drops
// whole, with or without the effort clause (testdata/transcript/model-reply-*.jsonl),
// so the assistant arm is belt and braces for an older shape. It matches the
// reply on its own shape: Claude's rendered line, which only a /model produces.
// An operator's /model is intercepted by internal/ui and never sent, so any such
// line on disk is a probe's.
//
// A /rename needs no arm: core already drops every line of its recorded on-disk
// form (testdata/transcript/rename.jsonl), Wake's probe and the operator's alike.
func probeLine(ev core.Event) bool {
	text := strings.TrimSpace(ev.Text)
	switch ev.Kind {
	case core.KindUserText:
		return text == slashPrefix+modelVerb
	case core.KindAssistantText:
		// Prefix and effort clause both, so a coincidental "Current model:"
		// line an agent wrote is not mistaken for the probe's reply.
		_, effort := core.EffortFromModelReply(text)
		return core.IsModelReply(text) && effort
	}
	return false
}

// readTranscriptLine returns one line, or nothing at all for a line longer than
// transcriptScanBytes - which it still consumes, so the next call starts at the
// next record rather than in the middle of this one.
func readTranscriptLine(br *bufio.Reader) ([]byte, error) {
	var out []byte
	for {
		chunk, more, err := br.ReadLine()
		if len(out) <= transcriptScanBytes {
			out = append(out, chunk...)
		}
		if !more || err != nil {
			if len(out) > transcriptScanBytes {
				return nil, err
			}
			return out, err
		}
	}
}

// regularTranscript is shared by both transcript readers. Lstat refuses a
// final-component symlink, which would let a transcript be read from anywhere
// on the machine, and a non-regular file such as a FIFO can block open
// forever. Neither is a thing claude writes.
func regularTranscript(path string) (os.FileInfo, bool) {
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	return info, true
}

// projectDirs is every project directory under projects: the places a
// transcript can be, for transcriptPath and for transcriptIndex's stamps alike.
func projectDirs(projects string) ([]os.DirEntry, error) {
	entries, err := os.ReadDir(projects)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(entries, func(e os.DirEntry) bool { return !e.IsDir() }), nil
}

// transcriptPath is where claude keeps this session's transcript, if it keeps
// one. Found by filename across every project directory, never built from a
// slug - see the header.
func transcriptPath(id string) (string, bool) {
	if !mintedByWake(id) {
		return "", false
	}
	projects := ProjectsDir()
	dirs, err := projectDirs(projects)
	if err != nil {
		return "", false
	}
	for _, e := range dirs {
		path := filepath.Join(projects, e.Name(), id+".jsonl")
		if _, ok := regularTranscript(path); ok {
			return path, true
		}
	}
	return "", false
}

// sendHistory answers one client's FrameHistory.
//
// Read on the connection's own goroutine rather than handed to the agent: there
// may be no agent - the whole point is a conversation whose process is gone -
// and the file is claude's rather than Wake's, so nothing here touches a
// session's state.
//
// A read failure is reported to the client that asked rather than logged and
// dropped. It is the difference between "this conversation had nothing before
// now" and "Wake could not tell you what it had", and the pane cannot tell
// those apart from an empty reply.
func (s *server) sendHistory(c *client, id string) {
	s.answerHistory(c, id, rpc.FrameHistoryReply, false)
}

// sendRoomHistory is the same read answered under the room's kind.
//
// A verb of its own rather than a parameter at the call site, because the
// manager guard scans internal/daemon's dispatch for every rpc constant it
// names: a reply kind spelled there would read as a verb the daemon serves and
// would need a verdict for something no client can send. See
// cmd/wake/mcpguard_test.go.
//
// A fork's room history leaves out what it inherited: the room draws that
// conversation under the session it came from.
func (s *server) sendRoomHistory(c *client, id string) {
	s.answerHistory(c, id, rpc.FrameRoomHistoryReply, true)
	s.releaseReopened(c, id) // the reply is queued: a resume line drawn now follows it
}

// answerHistory is the read both asks share. reply is the kind it goes back
// under; one reader of the format, two ledgers on the client. The room's ask
// leaves out what a fork inherited.
func (s *server) answerHistory(c *client, id, reply string, room bool) {
	var drop map[string]bool
	if room {
		drop = s.inheritedBy(id)
	}
	events, err := s.history(id, !room)
	if err != nil {
		c.enqueue(errorFrame(id, "could not read that conversation's transcript: "+err.Error()))
		return
	}
	kept := make([]core.Event, 0, len(events))
	for _, ev := range events {
		if ev.MessageID != "" && drop[ev.MessageID] {
			continue
		}
		// Addressed by the id the *client* knows, whatever file it came out of.
		ev.SessionID = id
		kept = append(kept, ev)
	}
	c.enqueue(rpc.Frame{Kind: reply, SessionID: id, Events: kept})
}

// history is the conversation one session holds. claude writes a fork's
// transcript only on the fork's first turn, opening it with a copy of its
// source's records, so until then, and only if inherited is asked for, it is the
// source's transcript as long as it was at the fork. A /clear since leaves the
// fork nothing of it, and in its gap (midClear) the conversation is not known
// yet, so nothing is read.
func (s *server) history(id string, inherited bool) ([]core.Event, error) {
	a, ok := s.agent(id)
	if !ok {
		return History(id)
	}
	a.mu.Lock()
	conv, gap := a.conversationLocked(), a.midClearLocked()
	a.mu.Unlock()
	if gap {
		return nil, nil
	}
	if a.forkFrom == "" || conv != id {
		return History(conv)
	}
	if own, ok := transcriptPath(id); ok {
		return historyAt(own, id, -1)
	}
	src, ok := transcriptPath(a.forkFrom)
	if !inherited || !ok {
		return nil, nil
	}
	return historyAt(src, a.forkFrom, a.forkBytes)
}

// inheritedBy is every record a fork's transcript copied from the conversation
// it was taken from - under the same uuids (testdata/transcript/fork-child.jsonl)
// - read from that transcript whole, since a copy can sit past the source's
// 400-event tail. nil for a session that is no fork, or whose source is gone.
func (s *server) inheritedBy(id string) map[string]bool {
	s.mu.Lock()
	a, ok := s.agents[id]
	s.mu.Unlock()
	if !ok || a.forkFrom == "" {
		return nil
	}
	path, ok := transcriptPath(a.forkFrom)
	if !ok {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		logf("wake: fork %s: could not read the conversation it was copied from: %v", id, err)
		return nil
	}
	defer func() { _ = f.Close() }()
	uuids, err := recordUUIDs(f)
	if err != nil {
		logf("wake: fork %s: could not read the conversation it was copied from: %v", id, err)
		return nil
	}
	return uuids
}

// transcriptID is the id claude is writing this conversation under, which is
// the agent's own until a /clear mints a new one and leaves the old transcript
// behind. Reading the old file would show a cleared agent the conversation it
// no longer has.
func (s *server) transcriptID(id string) string {
	s.mu.Lock()
	a, ok := s.agents[id]
	s.mu.Unlock()
	if !ok {
		return id
	}
	return a.conversation()
}
