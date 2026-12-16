//go:build unix

// The rewind picker, end to end: a real terminal, a real daemon reading a
// real (planted) transcript tree-aware, and a genuine rewind_conversation
// control request round-tripped through a scripted claude.
//
// The in-process tests in internal/ui prove the gate and the fold against
// tea.KeyMsg values and a hand-built rpc.Frame - this is the seam none of
// them can see: that `esc esc` on a real pty actually opens the picker drawn
// from the daemon's own disk read, and that picking a row carries a real
// wire round trip back into the composer. historyscreen_unix_test.go is the
// model for planting a transcript at the id the daemon minted.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The active-branch prompts testdata/transcript/rewind-tree.jsonl holds, and
// their uuids - internal/daemon/rewindtargets_test.go's own
// wantFirstUUID/wantLastUUID, restated here because the two packages share no
// test constants. The fixture rewinds past a "remember 42" turn and its
// answer, so the active branch is exactly these two prompts: the first turn
// and the post-rewind continuation, not the turn the rewind left behind.
const (
	rewindFixtureOldestUUID = "f4579490-9d9c-4bbb-ab21-eb956db99945"
	rewindFixtureOldestText = "Remember the number 7. Reply with exactly: ok"
	rewindFixtureNewestText = "List every number I asked you to remember, digits only, comma separated."
)

// TestEscEscOpensARewindPickerOfTheRealActiveBranch presses the real key
// bytes against a real daemon and a planted transcript, picks the older of
// two real prompts, and asserts the composer carries what a genuine
// rewind_conversation receipt said back - proving the picker's own uuid, not
// only that a receipt arrived at all.
func TestEscEscOpensARewindPickerOfTheRealActiveBranch(t *testing.T) {
	withScriptedAgent(t, scriptRewinds)
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")
	name := s.agentName()

	// The id is the daemon's own mint, so the transcript is found the way a
	// real one would be: by filename, never by a path this test chose.
	id := liveSessionID(t, name)
	fixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "transcript", "rewind-tree.jsonl"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(fixture), "\n"), "\n")
	plantedTranscript(t, projects, id, lines...)

	// Idle - the agent's opening turn already answered "ready" - and empty:
	// the first esc arms harmlessly (nothing is running and nothing is
	// typed), and the second opens the picker rather than clearing a draft
	// that does not exist. Two sends rather than one, so this is the slow
	// press; escscreen_unix_test.go covers the collapsed one for the
	// mechanism this reuses.
	s.send("\x1b")
	s.settle()
	s.send("\x1b")

	// Both active-branch prompts, drawn from the daemon's own tree-aware read
	// of the planted file - not from anything this client remembers saying.
	s.await(rewindFixtureNewestText)
	s.await(rewindFixtureOldestText)

	// Down from the cursor's resting place (newest, index 0) onto the older
	// prompt, then confirm. Moving first is what makes this prove the
	// picker's uuid mapping rather than only that index 0 happens to work.
	s.send("\x1b[B") // ↓
	s.settle()
	s.send("\r") // ↵

	// ↵ on a prompt previews its files; the cursor rests on the choice that
	// writes nothing to disk.
	s.await("Restore conversation")
	s.send("\r") // ↵

	// scriptRewinds' receipt carries the *target* uuid back inside
	// prefillText, so finding it in the composer proves the specific prompt
	// this test moved onto - not merely that some receipt landed.
	s.await(rewindPrefillPrefix + rewindFixtureOldestUUID)
}

// TestEscEscRestoresCodeAndConversation drives the second step on a real pty:
// the preview the daemon routed back, the armed code choice, and both's chain -
// the files restored, then the conversation rewound behind them.
func TestEscEscRestoresCodeAndConversation(t *testing.T) {
	withScriptedAgent(t, scriptRewinds)
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")
	fixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "transcript", "rewind-tree.jsonl"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	plantedTranscript(t, projects, liveSessionID(t, s.agentName()), strings.Split(strings.TrimRight(string(fixture), "\n"), "\n")...)

	s.send("\x1b")
	s.settle()
	s.send("\x1b")
	s.await(rewindFixtureOldestText)
	s.send("\x1b[B") // ↓ onto the older prompt
	s.settle()
	s.send("\r")

	s.await("1 file would change · +3 −1")
	s.await(rewindFakeFile)
	s.send("\x1b[B") // ↓ onto Restore code and conversation
	s.settle()
	s.send("\r")
	s.await("↵ again restores 1 file")
	s.send("\r")

	s.await("files were restored")
	s.await(rewindPrefillPrefix + rewindFixtureOldestUUID)
}

// The newest prompt of the same planted conversation, and the answer the rewind
// to it leaves as the live leaf.
const (
	rewindFixtureNewestUUID = "54bef517-1e4c-48a2-a09b-0fc6fbac2841"
	rewindFixtureKeptLeaf   = "e1a3188f-12d6-4b11-9ba5-86f2a346ac32"

	// A line of the dropped turn's answer, which a pane drawing it shows.
	rewindFixtureDroppedAnswer = "So the only number they asked me to remember is 7."
)

// TestARewindRedrawsThePaneWithoutTheTurnItDropped: claude answers a rewind a
// moment before its marker reaches disk, and the pane the receipt redraws must
// still come back without the prompt that was rewound. Before the daemon held
// the receipt for the marker, the redraw read the file in between and drew the
// whole conversation again, the dropped turn included.
func TestARewindRedrawsThePaneWithoutTheTurnItDropped(t *testing.T) {
	withScriptedAgent(t, scriptRewinds)
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv(fakeRewindLagEnv, "150|"+rewindFixtureKeptLeaf)

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")
	fixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "transcript", "rewind-tree.jsonl"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	plantedTranscript(t, projects, liveSessionID(t, s.agentName()), strings.Split(strings.TrimRight(string(fixture), "\n"), "\n")...)

	s.send("\x1b")
	s.settle()
	s.send("\x1b")
	s.await(rewindFixtureNewestText)
	s.send("\r") // the cursor rests on the newest prompt
	s.await("Restore conversation")
	s.send("\r")

	s.await(rewindPrefillPrefix + rewindFixtureNewestUUID)
	// The pane is redrawn from the daemon's read: the turn the rewind kept, or,
	// on a stale read, the whole conversation with the dropped answer at its foot.
	s.awaitFrame("the pane redrawn on the receipt", func(rows []string) bool {
		text := strings.Join(rows, "\n")
		return strings.Contains(text, rewindFixtureOldestText) || strings.Contains(text, rewindFixtureDroppedAnswer)
	})
	if text := s.text(); strings.Contains(text, rewindFixtureDroppedAnswer) || strings.Contains(text, rewindFixtureNewestText) {
		t.Fatalf("the pane draws the turn the rewind dropped:\n%s", s.dump())
	}
}

// TestARewindToTheFirstPromptEmptiesThePane: the oldest prompt has nothing before
// it, so claude's marker names no leaf and the re-read the receipt asks for comes back
// with no turns at all. The pane the receipt emptied must draw that; it kept drawing
// what it had until something else was read (qa-020, 2.1.347).
func TestARewindToTheFirstPromptEmptiesThePane(t *testing.T) {
	withScriptedAgent(t, scriptRewinds)
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv(fakeRewindLagEnv, "150|") // a marker with no leaf, as a rewind to the first prompt writes

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")
	s.send("first words\r")
	s.await(heardPrefix + "first words") // the pane draws a turn the rewind will remove
	fixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "transcript", "rewind-tree.jsonl"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	plantedTranscript(t, projects, liveSessionID(t, s.agentName()), strings.Split(strings.TrimRight(string(fixture), "\n"), "\n")...)

	s.send("\x1b")
	s.settle()
	s.send("\x1b")
	s.await(rewindFixtureOldestText)
	s.send("\x1b[B") // ↓ onto the first prompt
	s.settle()
	s.send("\r")
	s.await("Restore conversation")
	s.send("\r")

	s.await(rewindPrefillPrefix + rewindFixtureOldestUUID)
	s.awaitGone(heardPrefix + "first words")
}
