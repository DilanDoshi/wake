package daemon

// Reading a cloud conversation: copy it down, show what is new, keep the copy.
//
// The copy is Wake's file, one per agent beside the socket, replaced at each read.
// History is read from it like any transcript; what a window has not seen is the
// records whose uuids the previous copy did not hold, decoded like a live event
// and broadcast as one, so a conversation on screen grows without a re-read. No
// state is kept in memory for this: the previous copy is the memory, which is what
// lets a restarted daemon show only what happened since.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// copyPath is where this row's conversation is kept.
func (c *cloudSet) copyPath(id string) string { return filepath.Join(c.dir, id+".jsonl") }

// begin marks a copy-down running, once. It reports false for a row that is gone
// or already being read.
func (c *cloudSet) begin(id string) (cloudAgent, bool) {
	var a cloudAgent
	ok := false
	c.update(id, func(r *cloudAgent) bool {
		if r.reading {
			return false
		}
		r.reading, ok = true, true
		a = r.copied()
		return false
	})
	return a, ok
}

// cloudRead copies one conversation down and shows what is new. Failures are
// logged and leave the row as it was: the next due read tries again.
func (s *server) cloudRead(ctx context.Context, id string) {
	c := s.cloud()
	a, ok := c.begin(id)
	if !ok {
		return
	}
	defer c.update(id, func(r *cloudAgent) bool { r.reading = false; return false })

	dst := c.copyPath(id)
	fresh := dst + ".new"
	if err := os.MkdirAll(c.dir, 0o700); err != nil {
		logf("wake: the cloud directory: %v", err)
		return
	}
	repo, err := c.runner.Copy(ctx, a.CloudID, a.Repo, fresh)
	if err != nil {
		logf("wake: could not copy %s's cloud conversation down: %v", a.Name, err)
		c.update(id, func(r *cloudAgent) bool { r.retryAt = timeNow().Add(cloudRetryAfter); return false })
		return
	}
	events, err := newCloudRecords(dst, fresh, id)
	if err != nil {
		_ = os.Remove(fresh)
		logf("wake: could not read %s's cloud conversation: %v", a.Name, err)
		return
	}
	// Replaced under any reader of the old copy (history), as every file here is.
	if err := keepFresh(fresh, dst); err != nil {
		logf("wake: could not keep %s's cloud conversation: %v", a.Name, err)
		return
	}
	var kept []core.Event
	repoChanged := false
	c.update(id, func(r *cloudAgent) bool {
		kept = r.withoutEchoes(events)
		r.copy, r.readAt, r.edge = dst, time.Now(), false
		if repo != r.Repo { // claude said which repository this session was cloned from
			r.Repo, repoChanged = repo, true
			return true
		}
		return false
	})
	for _, ev := range kept {
		ev := ev
		s.broadcast(rpc.Frame{Kind: rpc.FrameEvent, SessionID: id, Event: &ev})
	}
	if repoChanged {
		s.pushStatus()
	}
	s.cloudSave(id, dst)
}

// newCloudRecords is the events of the records in fresh that old does not hold,
// oldest first, as live events of the session id. The copy's own stand-ins are
// left out: a call it had not seen finish (core.IsTeleportGap) is no result.
func newCloudRecords(old, fresh, id string) ([]core.Event, error) {
	held, hadOld := map[string]bool{}, false
	if f, err := os.Open(old); err == nil {
		hadOld = true
		held, err = recordUUIDs(f)
		_ = f.Close()
		if err != nil {
			return nil, err
		}
	}
	f, err := os.Open(fresh)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	br := bufio.NewReaderSize(f, 64*1024)
	var out []core.Event
	for {
		line, err := readTranscriptLine(br)
		if n, ok := core.DecodeTranscriptNode(line); len(line) > 0 && ok && n.UUID != "" && !held[n.UUID] {
			out = append(out, cloudEventsOf(line, id)...)
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				// A conversation not seen before is every record new, and history serves it to
				// whoever opens it: what a window that already has it open is shown is its tail.
				if !hadOld && len(out) > cloudFirstEvents {
					out = out[len(out)-cloudFirstEvents:]
				}
				return out, nil
			}
			return nil, err
		}
	}
}

// cloudFirstEvents bounds what the first read of a conversation announces as live events.
const cloudFirstEvents = 100

// cloudEventsOf is one record's events as live ones. A record that reads as none
// is one claude wrote for itself.
func cloudEventsOf(line []byte, id string) []core.Event {
	events, err := core.DecodeTranscriptLine(line)
	if err != nil {
		return nil
	}
	out := events[:0]
	for _, ev := range events {
		if ev.Kind == core.KindToolResult && core.IsTeleportGap(ev.Text) {
			continue
		}
		ev.SessionID = id
		if ev.At.IsZero() {
			ev.At = time.Now()
		}
		out = append(out, ev)
	}
	return out
}

// withoutEchoes drops the user turns that are messages Wake sent and the window
// already drew, one for each, and keeps the rest. The caller holds the set's lock.
func (a *cloudAgent) withoutEchoes(events []core.Event) []core.Event {
	kept := make([]core.Event, 0, len(events))
	for _, ev := range events {
		if ev.Kind == core.KindUserText && a.takeSent(strings.TrimSpace(ev.Text)) {
			continue
		}
		kept = append(kept, ev)
	}
	return kept
}

// takeSent removes the oldest sent message with this text, and reports whether
// there was one.
func (a *cloudAgent) takeSent(text string) bool {
	a.sent = slices.DeleteFunc(a.sent, func(m cloudSent) bool { return timeNow().Sub(m.at) > cloudSentFor })
	for i, m := range a.sent {
		if strings.TrimSpace(m.text) == text {
			a.sent = append(a.sent[:i:i], a.sent[i+1:]...)
			return true
		}
	}
	return false
}

// cloudSave keeps a copy of the conversation where the operator asked, once the
// agent is not working: the agent's own directory, else the machine's.
func (s *server) cloudSave(id, copied string) {
	c := s.cloud()
	a, ok := c.get(id)
	if !ok || !a.known || a.state == core.CloudRunning { // a state nobody has told is no state to save at
		return
	}
	dir := a.SaveDir
	if dir == "" {
		dir = c.cfg.load().SaveDir
	}
	if dir == "" {
		return
	}
	info, err := os.Stat(copied)
	if err != nil || fmt.Sprint(info.Size()) == a.saved {
		return
	}
	data, err := os.ReadFile(copied)
	if err == nil {
		err = os.MkdirAll(dir, 0o700)
	}
	if err == nil {
		err = WriteFileAtomically(filepath.Join(dir, a.Name+"-"+a.CloudID+".jsonl"), "saved cloud conversation", data, cloudBookPerm)
	}
	if err != nil {
		logf("wake: could not save %s's cloud conversation: %v", a.Name, err)
		return
	}
	c.update(id, func(r *cloudAgent) bool { r.saved = fmt.Sprint(info.Size()); return false })
}

// cloudHistory is a cloud row's conversation as its last copy holds it, read like any
// transcript, and ok for a cloud row whether or not it has been copied yet (one not
// copied yet answers an empty page, and its first copy is asked for by the
// watch the history frame starts).
//
// Every record counts as on the live branch: a copy's records do not chain (the
// note claude adds to the end hangs from a record the copy does not hold), so the
// tree walk that prunes a local transcript would drop the conversation's opening.
// The copy's own stand-ins are left out.
func (s *server) cloudHistory(id, before string, around bool) (historyPage, bool, error) {
	c := s.cloud()
	if _, ok := c.get(id); !ok {
		return historyPage{}, false, nil
	}
	page, err := readCloudCopy(c.copyPath(id), id, before, around)
	return page, true, err
}

func readCloudCopy(path, id, before string, around bool) (historyPage, error) {
	if _, ok := regularTranscript(path); !ok {
		return historyPage{}, nil
	}
	f, err := os.Open(path)
	if err != nil {
		return historyPage{}, err
	}
	defer func() { _ = f.Close() }()
	all, err := recordUUIDs(f)
	if err != nil {
		return historyPage{}, err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return historyPage{}, err
	}
	page, err := liveHistory(f, id, all, before, around)
	page.events = slices.DeleteFunc(page.events, func(ev core.Event) bool {
		return ev.Kind == core.KindToolResult && core.IsTeleportGap(ev.Text)
	})
	return page, err
}

// keepFresh makes the new copy the kept one, atomically, and removes the new copy.
func keepFresh(fresh, dst string) error {
	defer func() { _ = os.Remove(fresh) }()
	data, err := os.ReadFile(fresh)
	if err != nil {
		return err
	}
	return WriteFileAtomically(dst, "cloud conversation", data, cloudBookPerm)
}
