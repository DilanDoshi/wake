package daemon

// A compacted conversation, reopened, shows what was said before the compaction too
// (the owner's 2027-01-01 yes), in its order: the turns before, the summary and the
// `Compacted` line, the turns after. The rewind picker is not moved by it: it keeps
// offering the records from the boundary on (BUG-125, BUG-103's deferral; QA read claude
// as refusing a rewind to an earlier message, unprobed). The same file as
// rewindcompact_test.go, and the same two shapes: a compaction alone, and a rewind
// before one.

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const summaryOpening = "This session is being continued"

// compactUUID is the fixture's record numbered n, as the fixture writes it.
func compactUUID(n int) string { return fmt.Sprintf("c%07d-0000-4000-8000-%012d", n, n) }

// compactedShapes is the two sessions the fixture holds, by what was done to them.
func compactedShapes(t *testing.T) map[string][]string {
	t.Helper()
	return map[string][]string{
		"a compaction alone":          withoutRewind(compactFixtureLines(t)),
		"a rewind, then a compaction": compactFixtureLines(t),
	}
}

// inOrder is a conversation's words with the compaction's summary cut to its opening.
func inOrder(events []core.Event) []string {
	out := make([]string, 0, len(events))
	for _, ev := range events {
		text := strings.TrimSpace(ev.Text)
		if strings.HasPrefix(text, summaryOpening) {
			text = summaryOpening
		}
		out = append(out, text)
	}
	return out
}

// What the fixture says, oldest first, once the rewound-away turn is out: before the
// compaction, the summary and `Compacted`, and after it.
var compactedConversation = []string{
	"first prompt", "first answer", "replacement prompt", "replacement answer",
	summaryOpening, "Compacted",
	afterCompactPrompt, "POST-COMPACT", afterCompactSecond, afterCompactAnswer,
}

func TestAReopenedCompactedConversationShowsWhatWasSaidBeforeTheCompaction(t *testing.T) {
	for name, lines := range compactedShapes(t) {
		t.Run(name, func(t *testing.T) {
			plantTranscript(t, histID, lines...)
			events, err := History(histID)
			if err != nil {
				t.Fatalf("History: %v", err)
			}
			if got := inOrder(events); !slices.Equal(got, compactedConversation) {
				t.Errorf("the reopened conversation reads\n  %q\nwant, in this order,\n  %q", got, compactedConversation)
			}
		})
	}
}

func TestTheRoomsRestoreOfACompactedSessionHoldsWhatWasSaidBeforeTheCompaction(t *testing.T) {
	for name, lines := range compactedShapes(t) {
		t.Run(name, func(t *testing.T) {
			fakeClaudeOnPath(t, "")
			projects := t.TempDir()
			t.Setenv("WAKE_PROJECTS", projects)
			d := startDaemon(t)
			c := attach(t, d.socket)

			dir := filepath.Join(projects, "-repo")
			if err := os.MkdirAll(dir, 0o700); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			id := uuid.NewString()
			writeTranscriptLines(t, dir, id, lines...)

			c.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: id})
			f := c.await("the room history reply", func(f rpc.Frame) bool {
				return f.Kind == rpc.FrameRoomHistoryReply && f.SessionID == id
			})
			if got := inOrder(f.Events); !slices.Equal(got, compactedConversation) {
				t.Errorf("the room's reply reads\n  %q\nwant, in this order,\n  %q", got, compactedConversation)
			}
		})
	}
}

// A rewind after a compaction: what was said before it stays, the turns rewound away stay out, and the
// picker offers the summary, the turns after it and the replacement - never a turn from before it.
func TestARewindAfterACompactionKeepsWhatWasSaidBeforeItAndDropsTheRewoundTurns(t *testing.T) {
	lines := append(compactedTurns(4, 4),
		`{"type":"last-prompt","rewound":true,"leafUuid":"after-1"}`,
		recordLine("user", "new-2", "after-1", "replacement after the compaction"),
		recordLine("assistant", "new-3", "new-2", "replacement answer"),
	)
	plantTranscript(t, histID, lines...)

	events, err := History(histID)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	want := []string{"turn 0", "turn 1", "turn 2", "turn 3", summaryOpening, "after 0", "after 1", "replacement after the compaction", "replacement answer"}
	if got := inOrder(events); !slices.Equal(got, want) {
		t.Errorf("the reopened conversation reads\n  %q\nwant\n  %q", got, want)
	}

	targets, tip, err := RewindTargets(histID)
	if err != nil {
		t.Fatalf("RewindTargets: %v", err)
	}
	got := make([]string, 0, len(targets))
	for _, tg := range targets {
		got = append(got, tg.UUID)
	}
	if wantTargets := []string{"summary", "after-0", "new-2"}; !slices.Equal(got, wantTargets) || tip != "new-2" {
		t.Errorf("the picker offers %v with tip %q, want %v with tip %q", got, tip, wantTargets, "new-2")
	}
}

// Held for the change not to move: the picker offers the records from the boundary on,
// the summary and `Compacted` among them (BUG-103's deferral), and the tip a rewind
// declares is claude's newest turn - never a prompt from before the compaction.
func TestTheRewindPickerOfACompactedSessionStaysAtTheCompactionsBoundary(t *testing.T) {
	want := []string{compactUUID(11), compactUUID(14), compactUUID(15), compactUUID(17)}
	for name, lines := range compactedShapes(t) {
		t.Run(name, func(t *testing.T) {
			plantTranscript(t, histID, lines...)
			targets, tip, err := RewindTargets(histID)
			if err != nil {
				t.Fatalf("RewindTargets: %v", err)
			}
			got := make([]string, 0, len(targets))
			for _, tg := range targets {
				got = append(got, tg.UUID)
			}
			if !slices.Equal(got, want) {
				t.Errorf("the picker offers %v, want the records from the boundary on, %v", got, want)
			}
			if tip != afterCompactTip {
				t.Errorf("the tip a rewind declares is %q, want claude's newest turn %q", tip, afterCompactTip)
			}
		})
	}
}

// compactedTurns is a long conversation compacted once: pre turns before the boundary
// (rec-0 .. rec-(pre-1)), the boundary, its summary, and post turns after it.
func compactedTurns(pre, post int) []string {
	lines := chainLines(pre, plainText)
	last := "rec-" + fmt.Sprint(pre-1)
	lines = append(lines,
		`{"type":"system","subtype":"compact_boundary","content":"Conversation compacted","uuid":"boundary","parentUuid":null,"logicalParentUuid":"`+last+`","isSidechain":false,"timestamp":"2026-09-29T10:00:00Z"}`,
		`{"type":"user","uuid":"summary","parentUuid":"boundary","isSidechain":false,"timestamp":"2026-09-29T10:00:00Z","isCompactSummary":true,"isVisibleInTranscriptOnly":true,"message":{"role":"user","content":"`+summaryOpening+`. Summary: the earlier turns."}}`,
	)
	parent := "summary"
	for i := range post {
		id, kind := fmt.Sprintf("after-%d", i), "user"
		if i%2 == 1 {
			kind = "assistant"
		}
		lines = append(lines, recordLine(kind, id, parent, fmt.Sprintf("after %d", i)))
		parent = id
	}
	return lines
}

// A long history before the compaction pages back like any conversation: every page is
// bounded, none splits a record, and together they tile it from the first turn to the last.
func TestALongHistoryBeforeACompactionPagesBackAndIsNotLoadedWhole(t *testing.T) {
	pre, post := 2*historyEvents+37, 3
	path := plantTranscript(t, histID, compactedTurns(pre, post)...)

	pages := pagesBack(t, path)

	if len(pages) < 3 {
		t.Errorf("%d turns before a compaction were read in %d pages, want them paged", pre, len(pages))
	}
	var got []string
	for i := len(pages) - 1; i >= 0; i-- {
		if n := len(pages[i].events); n > historyEvents {
			t.Errorf("a page holds %d events, past the bound of %d", n, historyEvents)
		}
		got = append(got, inOrder(pages[i].events)...)
	}
	var want []string
	for i := range pre {
		want = append(want, plainText(i))
	}
	want = append(want, summaryOpening)
	for i := range post {
		want = append(want, fmt.Sprintf("after %d", i))
	}
	if !slices.Equal(got, want) {
		t.Fatalf("the pages hold %d events, want the whole conversation, %d: a seam repeated or lost one, or the first turn is out of reach", len(got), len(want))
	}
}

// A fork's transcript opens with a copy of the conversation it was taken from, under the
// same uuids. Compacted, that copy holds the boundary and the turns before it: the fork's
// conversation shows them, the room - which draws them under the parent - does not.
func TestAForkOfACompactedSessionShowsWhatWasSaidBeforeTheCompactionOnlyInItsConversation(t *testing.T) {
	fakeClaudeOnPath(t, "")
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	d := startDaemon(t)
	c := attach(t, d.socket)
	spawnFor(c, idAlpha, "alex", t.TempDir())
	c.pollState(idAlpha, rpc.StateIdle)

	dir := filepath.Join(projects, "-repo")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	inherited := compactedTurns(4, 2)
	writeTranscriptLines(t, dir, idAlpha, inherited...)
	forkOf(c, idAlpha, idGamma, "")
	c.pollState(idGamma, rpc.StateIdle)
	writeTranscriptLines(t, dir, idGamma, append(inherited,
		recordLine("user", "own-1", "after-1", "the fork was asked"),
		recordLine("assistant", "own-2", "own-1", "the fork answered"))...)

	if got, want := strings.Join(historyTexts(c, rpc.FrameRoomHistory, rpc.FrameRoomHistoryReply, idGamma), "|"), "the fork was asked|the fork answered"; got != want {
		t.Errorf("the fork's room history is %q, want only its own turns %q", got, want)
	}
	conv := historyTexts(c, rpc.FrameHistory, rpc.FrameHistoryReply, idGamma)
	if len(conv) == 0 || conv[0] != "turn 0" {
		t.Errorf("the fork's conversation begins %q, want the turns before the compaction it copied, from %q", conv, "turn 0")
	}
}

// The room's restore is one tail per agent, as before: a compacted session with more turns
// after its compaction than the tail holds restores the newest of them, never the oldest, and
// says older ones remain - what was said before the compaction is behind them.
func TestTheRoomsTailOfALongCompactedSessionIsItsNewestTurns(t *testing.T) {
	fakeClaudeOnPath(t, "")
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	d := startDaemon(t)
	c := attach(t, d.socket)

	dir := filepath.Join(projects, "-repo")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	id, post := uuid.NewString(), 2*historyEvents+37
	writeTranscriptLines(t, dir, id, compactedTurns(50, post)...)

	c.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: id})
	f := c.await("the room history reply", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameRoomHistoryReply && f.SessionID == id
	})
	got := inOrder(f.Events)
	if len(got) != historyEvents {
		t.Fatalf("the room's tail holds %d events, want the bound, %d", len(got), historyEvents)
	}
	if first, last := fmt.Sprintf("after %d", post-historyEvents), fmt.Sprintf("after %d", post-1); got[0] != first || got[len(got)-1] != last {
		t.Errorf("the room's tail runs from %q to %q, want the newest %d turns, %q to %q", got[0], got[len(got)-1], historyEvents, first, last)
	}
	if !f.More {
		t.Error("the room's reply does not say older turns remain, with the compaction's and everything before it unread")
	}
}
