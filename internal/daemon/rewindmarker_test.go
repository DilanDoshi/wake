package daemon

// A rewind's receipt goes out about 100 ms before claude's marker reaches disk
// (2.1.288, .310, .335 and .347, rewind-hop-*.jsonl), so the read a window asks
// for on that receipt used to come back with the turns just rewound. The daemon
// holds the receipt until the marker is on disk.

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// rewindTranscript is one, two and three, a turn-end attachment under the first
// answer: rewinding to "two" is leaf a1, cut u2.
func rewindTranscript() []string {
	user := func(id, parent, text string) string {
		return fmt.Sprintf(`{"type":"user","uuid":%q,"parentUuid":%s,"isSidechain":false,"message":{"role":"user","content":[{"type":"text","text":%q}]}}`, id, parentJSON(parent), text)
	}
	assistant := func(id, parent, text string) string {
		return fmt.Sprintf(`{"type":"assistant","uuid":%q,"parentUuid":%q,"isSidechain":false,"message":{"role":"assistant","content":[{"type":"text","text":%q}]}}`, id, parent, text)
	}
	return []string{
		user("u1", "", "one"), assistant("a1", "u1", "answer one"),
		`{"type":"attachment","uuid":"t1","parentUuid":"a1","isSidechain":false}`,
		user("u2", "t1", "two"), assistant("a2", "u2", "answer two"),
		user("u3", "a2", "three"), assistant("a3", "u3", "answer three"),
	}
}

func parentJSON(parent string) string {
	if parent == "" {
		return "null"
	}
	return strconv.Quote(parent)
}

// rewoundDaemon starts a daemon whose agent idAlpha has rewindTranscript on
// disk and whose fake claude appends its marker lagMS after answering a rewind.
func rewoundDaemon(t *testing.T, lagMS int) (*testDaemon, *testClient) {
	t.Helper()
	fakeClaudeOnPath(t, "rewind")
	path := plantTranscript(t, idAlpha, rewindTranscript()...)
	t.Setenv(fakeRewindMarkerEnv, fmt.Sprintf("%s|a1|%d", path, lagMS))
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	c.awaitEvent(idAlpha, "ready")
	return d, c
}

// rewoundHistory asks for a session's history and returns the texts it holds.
func rewoundHistory(c *testClient, id string) string {
	c.t.Helper()
	c.send(rpc.Frame{Kind: rpc.FrameHistory, SessionID: id})
	f := c.await("the history reply", func(f rpc.Frame) bool { return f.Kind == rpc.FrameHistoryReply && f.SessionID == id })
	var texts []string
	for _, ev := range f.Events {
		texts = append(texts, ev.Text)
	}
	return strings.Join(texts, " | ")
}

func requireRewound(t *testing.T, got string) {
	t.Helper()
	if !strings.Contains(got, "answer one") {
		t.Fatalf("the history lost the turn the rewind kept: %q", got)
	}
	if strings.Contains(got, "two") || strings.Contains(got, "three") {
		t.Fatalf("the history read on the rewind's receipt still holds the turns it dropped (stale: the marker was not on disk yet): %q", got)
	}
}

func TestAHistoryReadOnARewindReceiptSeesTheRewind(t *testing.T) {
	_, c := rewoundDaemon(t, 150)
	c.send(rpc.Frame{Kind: rpc.FrameRewind, SessionID: idAlpha, RewindTarget: "u2", RewindLastSeen: "u3"})
	c.await("the rewind's receipt", isConversationReceipt)
	requireRewound(t, rewoundHistory(c, idAlpha))
}

func TestAHistoryReadOnABothReceiptSeesTheRewind(t *testing.T) {
	_, c := rewoundDaemon(t, 150)
	c.send(rpc.Frame{Kind: rpc.FrameRewindBoth, SessionID: idAlpha, RewindTarget: "u2", RewindLastSeen: "u3"})
	c.await("the rewind's receipt", isConversationReceipt)
	requireRewound(t, rewoundHistory(c, idAlpha))
}

// The hold is one agent's fanOut: another agent's events, and every other frame,
// are delivered while a receipt waits for its marker - promptly, not once the
// hold has let go of whatever it was holding.
func TestAnotherAgentIsHeardWhileARewindReceiptWaits(t *testing.T) {
	const lagMS = 1500
	_, c := rewoundDaemon(t, lagMS)
	c.spawn(idBeta, "melbourne")
	c.awaitEvent(idBeta, "ready")

	c.send(rpc.Frame{Kind: rpc.FrameRewind, SessionID: idAlpha, RewindTarget: "u2", RewindLastSeen: "u3"})
	time.Sleep(lagMS * time.Millisecond / 5) // the receipt is at the daemon by now, and held
	sent := time.Now()
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idBeta, Text: "while you wait"})
	c.awaitEvent(idBeta, "while you wait")
	if heard := time.Since(sent); heard > lagMS*time.Millisecond/2 {
		t.Errorf("beta was heard after %v, with alpha's receipt held for %dms: the hold blocked more than alpha's own events", heard, lagMS)
	}
	for _, f := range c.seen {
		if isConversationReceipt(f) {
			t.Fatal("alpha's receipt went out before beta was heard: nothing was held")
		}
	}
	c.await("the rewind's receipt", isConversationReceipt)
}

// A marker that never comes holds the receipt for the bound and no longer.
func TestARewindReceiptIsForwardedWhenItsMarkerNeverLands(t *testing.T) {
	prev := rewindMarkerWait
	rewindMarkerWait = 200 * time.Millisecond
	t.Cleanup(func() { rewindMarkerWait = prev })
	log := captureLog(t)
	_, c := rewoundDaemon(t, 60_000)

	started := time.Now()
	c.send(rpc.Frame{Kind: rpc.FrameRewind, SessionID: idAlpha, RewindTarget: "u2", RewindLastSeen: "u3"})
	c.await("the rewind's receipt", isConversationReceipt)
	if held := time.Since(started); held < rewindMarkerWait {
		t.Errorf("the receipt came after %v, before the %v bound: the marker was not waited for", held, rewindMarkerWait)
	}
	log.waitFor(t, "rewind marker was not on disk")
	if n := strings.Count(log.String(), "rewind marker was not on disk"); n != 1 {
		t.Errorf("the daemon logged the missing marker %d times, want once", n)
	}
}

const rewoundMarker = `{"type":"last-prompt","lastPrompt":"x","leafUuid":"a1","explicit":true,"rewound":true,"cutUuid":"u2"}`

func appendTo(t *testing.T, path string, lines ...string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer func() { _ = f.Close() }()
	if _, err := f.WriteString(strings.Join(lines, "\n")); err != nil {
		t.Fatalf("append: %v", err)
	}
}

func fileSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	return info.Size()
}

// The wait sees a marker already there, one that lands later, and one whose
// line is still being written; it ignores one from before the request; and it
// leaves no goroutine or watch behind, however it ends.
func TestAwaitRewindMarker(t *testing.T) {
	tests := []struct {
		name  string
		setup func(t *testing.T, path string, from int64) // runs after the wait starts
		prior bool                                        // a marker from an earlier rewind is already in the file
		want  bool
	}{
		{name: "already there", setup: func(t *testing.T, path string, _ int64) { appendTo(t, path, rewoundMarker, "") }, want: true},
		{name: "lands later", setup: func(t *testing.T, path string, _ int64) {
			time.Sleep(100 * time.Millisecond)
			appendTo(t, path, rewoundMarker, "")
		}, want: true},
		{name: "a line still being written", setup: func(t *testing.T, path string, _ int64) {
			appendTo(t, path, rewoundMarker[:40])
			time.Sleep(60 * time.Millisecond)
			appendTo(t, path, rewoundMarker[40:], "")
		}, want: true},
		{name: "an earlier rewind's marker is not this one's", prior: true, want: false},
		{name: "none ever", want: false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path := plantTranscript(t, idGamma, append(rewindTranscript(), func() []string {
				if tc.prior {
					return []string{rewoundMarker}
				}
				return nil
			}()...)...)
			from := fileSize(t, path)
			before := settledGoroutines()
			done := make(chan bool, 1)
			go func() { done <- awaitRewindMarker(path, from, 400*time.Millisecond) }()
			if tc.setup != nil {
				tc.setup(t, path, from)
			}
			if got := <-done; got != tc.want {
				t.Errorf("awaitRewindMarker = %v, want %v", got, tc.want)
			}
			waitForGoroutines(t, before)
		})
	}
}

// A marker already in the file when the request goes out is not the request's.
func TestARewindsMarkIsTheTranscriptThisConversationIsOn(t *testing.T) {
	cleared := testSessionID("d44d")
	spawned := plantTranscript(t, idGamma, rewindTranscript()...)
	current := plantTranscript(t, cleared, rewindTranscript()...)
	appendTo(t, current, `{"type":"user","uuid":"u4"}`, "")
	a := &agent{id: idGamma, claudeID: cleared}
	a.noteRewindMark()
	if a.rewindMark.path != current || a.rewindMark.path == spawned {
		t.Errorf("the mark is %q, want the cleared conversation's transcript %q, not the spawn id's %q", a.rewindMark.path, current, spawned)
	}
	if a.rewindMark.from != fileSize(t, current) {
		t.Errorf("the mark starts at %d, want the transcript's length %d", a.rewindMark.from, fileSize(t, current))
	}
}

// A refusal has no marker coming, and a receipt for no rewind of ours is not
// held either: neither waits out the bound.
func TestOnlyARewoundReceiptWithAMarkToWatchIsHeld(t *testing.T) {
	path := plantTranscript(t, idGamma, rewindTranscript()...)
	prev := rewindMarkerWait
	rewindMarkerWait = 5 * time.Second
	t.Cleanup(func() { rewindMarkerWait = prev })
	receipt := func(rewound bool) core.Event {
		return core.Event{Kind: core.KindRewindReceipt, Rewind: &core.RewindResult{Rewound: rewound}}
	}
	for name, tc := range map[string]struct {
		mark rewindMark
		ev   core.Event
	}{
		"a refusal":          {rewindMark{path, fileSize(t, path)}, receipt(false)},
		"no mark noted":      {rewindMark{}, receipt(true)},
		"some other receipt": {rewindMark{path, fileSize(t, path)}, core.Event{Kind: core.KindControlReceipt}},
	} {
		t.Run(name, func(t *testing.T) {
			a := &agent{id: idGamma, rewindMark: tc.mark}
			started := time.Now()
			a.holdRewindReceipt(tc.ev)
			if held := time.Since(started); held > time.Second {
				t.Errorf("held for %v, want no wait", held)
			}
			if tc.ev.Kind == core.KindRewindReceipt && a.rewindMark != (rewindMark{}) {
				t.Errorf("the mark %+v outlived its receipt", a.rewindMark)
			}
		})
	}
}
