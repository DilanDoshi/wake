package daemon

// A session rewound and then compacted, reopened. testdata/transcript/rewind-then-compact.jsonl
// is hand-built in the shape claude 2.1.358 writes (see core's activebranchcompact_test.go):
// a turn is rewound away, a replacement follows, a /compact writes a parentless boundary, and
// two turns come after it. Every reader of the conversation shares activeBranchOf, so each
// one is asked about the same file.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	rewoundAwayPrompt  = "prompt that gets rewound away"
	afterCompactPrompt = "say POST-COMPACT only"
	afterCompactSecond = "second prompt after the compaction"
	afterCompactAnswer = "second answer after the compaction"
	// The fixture's last prompt: claude's newest turn, which a rewind declares.
	afterCompactTip = "c0000017-0000-4000-8000-000000000017"
)

func compactFixtureLines(t *testing.T) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", "transcript", "rewind-then-compact.jsonl"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	return strings.Split(strings.TrimRight(string(data), "\n"), "\n")
}

// withoutRewind is the fixture with the rewound-away turn and the marker taken out: a
// compaction alone, the control.
func withoutRewind(lines []string) []string {
	var out []string
	for _, l := range lines {
		if strings.Contains(l, rewoundAwayPrompt) || strings.Contains(l, "answer that gets rewound away") {
			continue
		}
		out = append(out, l)
	}
	return out
}

func eventTexts(events []core.Event) string {
	var b strings.Builder
	for _, ev := range events {
		b.WriteString(ev.Text)
		b.WriteByte('\n')
	}
	return b.String()
}

func TestTheConversationOfARewoundThenCompactedSessionKeepsTheTurnsAfterTheCompaction(t *testing.T) {
	plantTranscript(t, histID, compactFixtureLines(t)...)
	events, err := History(histID)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	got := eventTexts(events)
	for _, want := range []string{afterCompactPrompt, "POST-COMPACT", afterCompactSecond, afterCompactAnswer} {
		if !strings.Contains(got, want) {
			t.Errorf("the reopened conversation is missing %q, written after the compaction:\n%s", want, got)
		}
	}
	if strings.Contains(got, rewoundAwayPrompt) {
		t.Errorf("the reopened conversation holds the turn that was rewound away:\n%s", got)
	}
}

func TestTheRoomHistoryReplyOfARewoundThenCompactedSessionKeepsTheTurnsAfterTheCompaction(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(strings.Join(compactFixtureLines(t), "\n")+"\n"), 0o600); err != nil {
		t.Fatalf("write transcript: %v", err)
	}

	c.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: id})
	f := c.await("the room history reply", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameRoomHistoryReply && f.SessionID == id
	})
	got := eventTexts(f.Events)
	for _, want := range []string{afterCompactPrompt, afterCompactSecond} {
		if !strings.Contains(got, want) {
			t.Errorf("the room's reply is missing %q, written after the compaction:\n%s", want, got)
		}
	}
	if strings.Contains(got, rewoundAwayPrompt) {
		t.Errorf("the room's reply holds the turn that was rewound away:\n%s", got)
	}
}

// The picker offers the prompts claude can still rewind to and declares the newest turn as the
// tip. Before the compaction's boundary is on the branch, it offered only prompts from before
// the compaction, and its tip was the last record before it.
func TestTheRewindTargetsOfARewoundThenCompactedSessionAreThePromptsAfterTheCompaction(t *testing.T) {
	plantTranscript(t, histID, compactFixtureLines(t)...)
	targets, tip, err := RewindTargets(histID)
	if err != nil {
		t.Fatalf("RewindTargets: %v", err)
	}
	var texts []string
	for _, tg := range targets {
		texts = append(texts, tg.Text)
	}
	got := strings.Join(texts, "\n")
	for _, want := range []string{afterCompactPrompt, afterCompactSecond} {
		if !strings.Contains(got, want) {
			t.Errorf("the picker does not offer %q, a prompt after the compaction; it offers:\n%s", want, got)
		}
	}
	for _, gone := range []string{"first prompt", "replacement prompt", rewoundAwayPrompt} {
		if strings.Contains(got, gone) {
			t.Errorf("the picker offers %q, written before the compaction, which claude can no longer find:\n%s", gone, got)
		}
	}
	if tip != afterCompactTip {
		t.Errorf("the tip a rewind declares is %q, want claude's newest turn %q", tip, afterCompactTip)
	}
}

// Held for the fix not to move: a compaction with no rewind reads back its turns after
// the boundary and offers those prompts.
func TestACompactionAloneReadsBackTheTurnsAfterItsBoundary(t *testing.T) {
	plantTranscript(t, histID, withoutRewind(compactFixtureLines(t))...)
	events, err := History(histID)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	got := eventTexts(events)
	for _, want := range []string{afterCompactPrompt, afterCompactSecond, afterCompactAnswer} {
		if !strings.Contains(got, want) {
			t.Errorf("the control's conversation is missing %q:\n%s", want, got)
		}
	}
	for _, gone := range []string{"first prompt", "replacement prompt"} {
		if strings.Contains(got, gone) {
			t.Errorf("the control's conversation holds %q, from before the compaction:\n%s", gone, got)
		}
	}
	targets, tip, err := RewindTargets(histID)
	if err != nil {
		t.Fatalf("RewindTargets: %v", err)
	}
	if tip != afterCompactTip || len(targets) == 0 || targets[len(targets)-1].Text != afterCompactSecond {
		t.Errorf("the control's picker ends at %+v with tip %q, want %q with tip %q", targets, tip, afterCompactSecond, afterCompactTip)
	}
}
