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
	"context"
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

// historyAroundProse is how many messages after a record an around page holds, so a
// reader landing on it finds the conversation that follows and not the pane's edge.
const historyAroundProse = 20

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
	page, err := historyPageOf(id, "", false)
	return page.events, err
}

// historyPageOf is History to a cursor: the page of the conversation before the
// record before names, or its tail for none.
func historyPageOf(id, before string, around bool) (historyPage, error) {
	path, ok := transcriptPath(id)
	if !ok {
		return historyPage{}, nil
	}
	return historyAt(path, id, -1, before, around)
}

// historyPage is one bounded read of a conversation: the events, oldest first,
// and whether older ones remain on disk than it holds. behind is an around page
// that stops before the transcript's end.
type historyPage struct {
	events []core.Event
	more   bool
	behind bool
}

// historyAt is History over the file at path, read only to its first size bytes
// when size is not negative. claude only appends, so a prefix is the
// conversation as it stood when the file was that long. A before names the
// record to stop at: the page is the events preceding it, under the same bounds.
// With around, before names the record the page holds instead, and it stops a few
// messages after it.
func historyAt(path, id string, size int64, before string, around bool) (historyPage, error) {
	f, err := os.Open(path)
	if err != nil {
		return historyPage{}, err
	}
	defer func() { _ = f.Close() }()

	var r io.ReadSeeker = f
	if size >= 0 {
		r = io.NewSectionReader(f, 0, size)
	}
	branch, err := activeBranchOf(r)
	if err != nil {
		return historyPage{}, err
	}
	if _, err := r.Seek(0, io.SeekStart); err != nil {
		return historyPage{}, err
	}
	return liveHistory(r, id, branch.Live, before, around)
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
// content - and returns its live branch: history reads all of it, a compaction's
// earlier turns included, and the rewind picker the part a rewind can name. Memory
// is one small node per line, never the line itself, which is the whole reason
// History reads the file twice rather than once into events. See core.ActiveBranch.
func activeBranchOf(r io.Reader) (core.Branch, error) {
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
			return core.Branch{}, err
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
// them - until both are back within historyEvents/historyBytes, and says how many
// it dropped. The one tail-keeping rule a session's own history and a workflow
// agent's own transcript (workflowdisk.go) both read back under.
func trimRing(ring []core.Event, bytes int) ([]core.Event, int, int) {
	dropped := 0
	for len(ring) > historyEvents || (bytes > historyBytes && len(ring) > 1) {
		bytes -= len(ring[0].Text)
		ring = ring[1:]
		dropped++
	}
	return ring, bytes, dropped
}

// historyRing is the newest events a page holds, within the bounds, oldest first.
//
// A ring rather than everything-then-slice. A transcript carries whole file
// contents inside attachment records, so "read it all and keep the last 400" is
// memory proportional to the file - and the tail's backing array would hold the
// rest of it alive afterwards.
type historyRing struct {
	id     string
	events []core.Event
	bytes  int
	// more is whether events older than the ring's first have gone, and
	// dropped is the record the last of them belonged to.
	more    bool
	dropped string

	// anchor is the record an around page holds. anchored is whether a live event of
	// it has been kept, and after the messages kept past it.
	anchor   string
	anchored bool
	after    int
}

func (h *historyRing) keep(ev core.Event) {
	// Raw is the undecoded line, and nothing above internal/core may read it.
	// Dropped here because it is the whole of what makes an event large, and
	// this is the one path that holds hundreds at once.
	ev.Raw = nil
	// Stamped because the on-disk key is `sessionId` where the stream's is
	// `session_id`, and this is the caller that knows which file it opened.
	ev.SessionID = h.id
	h.bytes += len(ev.Text)
	h.events = append(h.events, ev)
	full := h.events
	var n int
	h.events, h.bytes, n = trimRing(full, h.bytes)
	if n > 0 {
		h.more, h.dropped = true, full[n-1].MessageID
	}
	// A record is one unit for the cursor that pages before it: what is left of
	// one whose first events went would be skipped whole by that page.
	for h.dropped != "" && len(h.events) > 1 && h.events[0].MessageID == h.dropped {
		h.bytes -= len(h.events[0].Text)
		h.events = h.events[1:]
	}
}

// liveHistory emits the events of the live branch's lines, tail-bounded - or, with
// a before, the tail of what precedes the record it names. A line whose node uuid
// is not in active is a rewound dead-branch turn: it is skipped whole and its
// content is never decoded. A line with no tree node - the on-disk chatter, and
// the rewind markers themselves - is not a branch node and passes through as
// before. A before the file never reaches is not this conversation's (a /clear
// moved it on), so it pages to nothing rather than back to the tail.
func liveHistory(r io.Reader, id string, active map[string]bool, before string, around bool) (historyPage, error) {
	ring := &historyRing{id: id, events: make([]core.Event, 0, historyEvents)}
	if around { // a page about a record stops by messages after it, never at a cursor
		ring.anchor, before = before, ""
	}
	// bufio.Reader rather than Scanner: a Scanner *stops* on a line longer than
	// its buffer, so one oversized attachment would mean no history at all for
	// that conversation. This reads the long line in pieces and drops it.
	br := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := readTranscriptLine(br)
		if len(line) > 0 && ring.foldLine(line, active, before) {
			return historyPage{events: ring.events, more: ring.more, behind: around}, nil
		}
		switch {
		case err == nil:
		case errors.Is(err, io.EOF) && before == "":
			return historyPage{events: ring.events, more: ring.more}, nil
		case errors.Is(err, io.EOF):
			return historyPage{}, nil
		default:
			return historyPage{}, err
		}
	}
}

// foldLine puts one transcript line's events in the ring, and reports whether the
// line is the record a page stops before.
func (h *historyRing) foldLine(line []byte, active map[string]bool, before string) (stop bool) {
	node, ok := core.DecodeTranscriptNode(line)
	// A message claude took up mid-turn is held under the uuid Wake stamped, which
	// its attachment records as the source.
	if before != "" && ok && (node.UUID == before || node.Source == before) {
		return true
	}
	// Skip only a line that carries a uuid the reconstruction ruled dead;
	// everything else - live nodes, chatter, markers - is kept.
	if ok && node.UUID != "" && !active[node.UUID] {
		return false
	}
	events, err := core.DecodeTranscriptLine(line)
	if err != nil {
		// One unreadable line is not an unreadable conversation.
		logf("wake: session %s has a transcript line that could not be decoded: %v", h.id, err)
	}
	for _, ev := range events {
		// A probe (probe.go) leaves its command and its reply on disk; Wake
		// suppresses them live and drops them here on the way back, so a reopened
		// conversation never shows a question Wake asked on its own. See probeLine.
		// A resume (usagelimit.go) is kept, marked as Wake's.
		if !probeLine(ev) {
			kept := resumedLine(ev)
			if h.pushesOutAnchor(kept) {
				return true // the page ends here: past this its own record would be the ring's first to go
			}
			h.keep(kept)
			h.pastAnchor(kept)
		}
	}
	return h.anchored && h.after >= historyAroundProse
}

// pushesOutAnchor says keeping ev would trim the around page's own record off the front of the
// ring: twenty messages of an agent working with tools can be more than the ring holds.
func (h *historyRing) pushesOutAnchor(ev core.Event) bool {
	if !h.anchored || len(h.events) == 0 || h.events[0].MessageID != h.anchor {
		return false
	}
	return len(h.events) >= historyEvents || h.bytes+len(ev.Text) > historyBytes
}

// pastAnchor counts the messages kept after the around page's record, whose own
// events are not among them.
func (h *historyRing) pastAnchor(ev core.Event) {
	switch {
	case h.anchor == "":
	case ev.MessageID == h.anchor:
		h.anchored = true
	case h.anchored && isProse(ev):
		h.after++
	}
}

// isProse is a message somebody wrote: the operator's turn, an agent's words or a
// peer's - what a search looks in, and what an around page counts.
func isProse(ev core.Event) bool {
	switch ev.Kind {
	case core.KindUserText:
		return !ev.Shell && !ev.Generated
	case core.KindAssistantText, core.KindCrossSession:
		return true
	}
	return false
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
func (s *server) sendHistory(c *client, id, before string, around bool) {
	s.answerHistory(c, id, rpc.FrameHistoryReply, false, before, around)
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
	s.answerHistory(c, id, rpc.FrameRoomHistoryReply, true, "", false)
	s.releaseReopened(c, id) // the reply is queued: a resume line drawn now follows it
}

// answerHistory is the read both asks share. reply is the kind it goes back
// under; one reader of the format, two ledgers on the client. The room's ask
// leaves out what a fork inherited. A before pages to the events preceding that
// record, and the reply says whether more remain behind it.
func (s *server) answerHistory(c *client, id, reply string, room bool, before string, around bool) {
	var drop map[string]bool
	if room {
		drop = s.inheritedBy(context.Background(), id)
	}
	page, err := s.history(id, !room, before, around)
	if err != nil {
		c.enqueue(errorFrame(id, "could not read that conversation's transcript: "+err.Error()))
		return
	}
	kept := make([]core.Event, 0, len(page.events))
	for _, ev := range page.events {
		if ev.MessageID != "" && drop[ev.MessageID] {
			continue
		}
		// Addressed by the id the *client* knows, whatever file it came out of.
		ev.SessionID = id
		kept = append(kept, ev)
	}
	c.enqueue(rpc.Frame{Kind: reply, SessionID: id, Events: kept, More: page.more, Behind: page.behind, RequestID: before})
}

// history is the conversation one session holds. claude writes a fork's
// transcript only on the fork's first turn, opening it with a copy of its
// source's records, so until then, and only if inherited is asked for, it is the
// source's transcript as long as it was at the fork. A /clear since leaves the
// fork nothing of it, and in its gap (midClear) the conversation is not known
// yet, so nothing is read.
func (s *server) history(id string, inherited bool, before string, around bool) (historyPage, error) {
	a, ok := s.agent(id)
	if !ok {
		return historyPageOf(id, before, around)
	}
	path, stamp, size, ok := a.transcriptFile(inherited)
	if !ok {
		return historyPage{}, nil
	}
	return historyAt(path, stamp, size, before, around)
}

// transcriptFile is where this agent's conversation is read from: the file, the id its
// events are stamped with, and how many of its bytes are the conversation (-1 for all).
// Not ok when there is nothing to read: a /clear's gap, a conversation with no file yet,
// or - unless inherited - a fork before its first turn, which has only its source's.
func (a *agent) transcriptFile(inherited bool) (path, stamp string, size int64, ok bool) {
	a.mu.Lock()
	conv, gap := a.conversationLocked(), a.midClearLocked()
	a.mu.Unlock()
	if gap {
		return "", "", 0, false
	}
	if a.forkFrom == "" || conv != a.id {
		path, ok = transcriptPath(conv)
		return path, conv, -1, ok
	}
	if own, ok := transcriptPath(a.id); ok {
		return own, a.id, -1, true
	}
	src, ok := transcriptPath(a.forkFrom)
	if !inherited || !ok {
		return "", "", 0, false
	}
	return src, a.forkFrom, a.forkBytes, true
}

// inheritedBy is every record a fork's transcript copied from the conversation
// it was taken from - under the same uuids (testdata/transcript/fork-child.jsonl)
// - read from that transcript whole, since a copy can sit past the source's
// 400-event tail. nil for a session that is no fork, or whose source is gone.
func (s *server) inheritedBy(ctx context.Context, id string) map[string]bool {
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
	uuids, err := recordUUIDs(ctxReader{ctx, f})
	if err != nil {
		if ctx.Err() == nil {
			logf("wake: fork %s: could not read the conversation it was copied from: %v", id, err)
		}
		return nil
	}
	return uuids
}

// ctxReader is a reader that ends with its context's error, so a long read can be stopped.
type ctxReader struct {
	ctx context.Context
	r   io.Reader
}

func (c ctxReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	return c.r.Read(p)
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
