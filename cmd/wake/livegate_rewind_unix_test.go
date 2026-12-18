//go:build live && unix

// The rewind scenarios of the release gate (livegate_unix_test.go): what the
// v0.1.20 live QA found when it rewound a real conversation.
//
//   - #290: the pane kept drawing the turns a rewind removed, and the prompt sent
//     after one vanished when the pane was read back. Claude answers the rewind a
//     moment before its marker reaches disk.
//   - #292: a rewind behind a built-in command's record (Wake's own /model probe
//     lands after the first turn of every agent) or a message taken up mid-turn
//     was refused as an `unseen later turn`, and a rewind to the FIRST prompt left
//     the pane drawn.
//
// Every expected answer is a word a prompt asks to have spelled backwards, so a
// string the screen holds can only have come from the model.

package main

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"
)

// askReversed is a prompt whose answer, reversed(word), it never spells.
func askReversed(word string) string {
	return fmt.Sprintf("Reply with the word %s spelled backwards, in capital letters. Nothing else.", word)
}

// askSlowReversed is a prompt for a foreground command that takes about a second
// per ping before it prints reversed(word): a turn that stays open long enough
// to send a message into.
func askSlowReversed(word string, pings int) string {
	return fmt.Sprintf("Run this bash command and reply with only its output: ping -c %d 127.0.0.1 >/dev/null; echo %s | rev", pings, word)
}

// promptHead is the start of a prompt, which is all a pane can be asked to hold
// on one row: a composer wraps what is longer than it is wide.
func promptHead(prompt string) string { return prompt[:min(len(prompt), 36)] }

// boxStarts is whether a composer on rows holds a draft that begins as prompt does.
func boxStarts(rows []string, prompt string) bool {
	return strings.Contains(strings.Join(rows, "\n"), "│ > "+promptHead(prompt))
}

func reversed(word string) string {
	r := []rune(word)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

// liveRewind rewinds the conversation of agent name, in the pane that holds the
// keys, to its newest prompt, restoring the conversation only: esc esc opens the
// picker (which starts on the newest prompt), ↵ picks it and ↵ again takes the
// first choice.
func liveRewind(t *testing.T, s *screen, name string) {
	t.Helper()
	s.send("\x1b")
	s.settle()
	s.send("\x1b")
	if !awaitLive(t, s, "the rewind picker", "rewind @"+name+" to…") {
		t.FailNow()
	}
	s.send("\r")
	if !awaitLive(t, s, "the rewind's second step", "Restore conversation") {
		t.FailNow()
	}
	s.send("\r")
}

// awaitRewound waits for the rewind to be taken: the prompt it was rewound to
// back in the box, as a receipt says it was, and the answer to the turn it
// removed off the screen. A refusal is a notice that does not stay long, so the
// wait stops at the first frame that shows one and fails with its words.
func awaitRewound(t *testing.T, s *screen, prompt, droppedAnswer string) {
	t.Helper()
	for deadline := time.Now().Add(screenTimeout); ; time.Sleep(20 * time.Millisecond) {
		rows, whole := s.frame()
		if whole && boxStarts(rows, prompt) {
			break
		}
		if i := slices.IndexFunc(rows, func(r string) bool { return strings.Contains(r, "refused that rewind") }); whole && i >= 0 {
			t.Fatalf("the rewind was refused: %s\n%s", strings.TrimSpace(rows[i]), s.dump())
		}
		if time.Now().After(deadline) {
			t.Fatalf("the prompt never came back in the box, and nothing said why.\n%s", s.dump())
		}
	}
	if !gone(s, droppedAnswer, liveTimeout) {
		t.Errorf("the pane still draws %q, the answer of a turn the rewind removed.\n%s", droppedAnswer, s.dump())
	}
	s.settle()
}

// A rewind redraws the pane without the turn it removed, and a prompt sent after
// it is still there when the pane is opened again.
func TestLiveRewindRedrawsThePaneAndKeepsTheReplacement(t *testing.T) {
	r := newLiveRun(t)
	s := startLiveAgent(t, r, "maya")

	liveReply(t, s, askReversed("PLUM"), reversed("PLUM"))
	liveReply(t, s, askReversed("CHERRY"), reversed("CHERRY"))
	liveRewind(t, s, "maya")
	awaitRewound(t, s, askReversed("CHERRY"), reversed("CHERRY"))
	if !strings.Contains(s.text(), reversed("PLUM")) {
		t.Errorf("the rewind to the second prompt dropped the first turn too.\n%s", s.dump())
	}

	// A fresh prompt in place of the restored one, as a person sends it.
	s.send("\x1b")
	s.settle()
	s.send("\x1b")
	s.awaitFrame("the restored prompt cleared", func(rows []string) bool { return !boxStarts(rows, askReversed("CHERRY")) })
	liveReply(t, s, askReversed("GRAPE"), reversed("GRAPE"))

	// The pane read back from the transcript: close it and open it again.
	closeConversation(t, s, "maya")
	openRosterAgent(t, s, "maya")
	awaitLive(t, s, "the reopened conversation", reversed("GRAPE"))
	s.settle()
	for want, present := range map[string]bool{reversed("PLUM"): true, reversed("GRAPE"): true, reversed("CHERRY"): false} {
		if strings.Contains(s.text(), want) != present {
			t.Errorf("the reopened pane draws %q: %v, want %v.\n%s", want, !present, present, s.dump())
		}
	}
}

// A conversation of one prompt cannot be rewound unless the tip claude counts
// includes the /model probe Wake sends after its first turn, and the rewind to
// that first prompt empties the pane.
func TestLiveRewindToTheOnlyPromptIsAcceptedAndEmptiesThePane(t *testing.T) {
	r := newLiveRun(t)
	s := startLiveAgent(t, r, "otto")

	liveReply(t, s, askReversed("LEMON"), reversed("LEMON"))
	awaitLocalCommandRecord(t, r, "otto")
	logFrame(t, s, "one turn answered, before the rewind")
	liveRewind(t, s, "otto")
	awaitRewound(t, s, askReversed("LEMON"), reversed("LEMON"))
	logFrame(t, s, "after the rewind to the only prompt")
	if n := strings.Count(s.text(), promptHead(askReversed("LEMON"))); n != 1 {
		t.Errorf("the prompt is on screen %d times after the rewind, want once (the box): the pane drew the removed turn.\n%s", n, s.dump())
	}
}

// awaitLocalCommandRecord waits for the /model probe's record in the transcript
// of agent name: without it the scenario would not be exercising the tip.
func awaitLocalCommandRecord(t *testing.T, r *liveRun, name string) {
	t.Helper()
	id := liveSessionID(t, name)
	r.note()
	for deadline := time.Now().Add(liveTimeout); time.Now().Before(deadline); time.Sleep(500 * time.Millisecond) {
		if strings.Contains(liveTranscript(t, id), "<command-name>/model</command-name>") {
			return
		}
	}
	t.Fatalf("the transcript of %s never gained a /model record: this scenario no longer exercises a local command's tip", name)
}

// A message taken up mid-turn is not a prompt, and it is a later turn claude
// counts: a rewind to the prompt before it is accepted. The first turn comes
// first, and its /model record: that record is the tip a rewind declares whenever
// nothing counted is later, so it must be behind the steered turn for the steer
// to be what decides.
func TestLiveRewindBehindASteerIsAccepted(t *testing.T) {
	r := newLiveRun(t)
	s := startLiveAgent(t, r, "nell")

	liveReply(t, s, askReversed("FIG"), reversed("FIG"))
	awaitLocalCommandRecord(t, r, "nell")

	s.send(askSlowReversed("KIWI", 8) + "\r")
	if !seen(s, "working", liveTimeout) {
		t.Fatalf("the turn never started.\n%s", s.dump())
	}
	s.send("Also reply with the word MANGO spelled backwards, in capital letters.\r")
	if !awaitLive(t, s, "the reply to the prompt", reversed("KIWI")) || !awaitLive(t, s, "the reply to the steer", reversed("MANGO")) {
		t.FailNow()
	}
	liveIdle(t, s)
	if !strings.Contains(liveTranscript(t, liveSessionID(t, "nell")), `"queued_command"`) {
		t.Fatalf("claude read the second message as a turn, not mid-turn: this scenario no longer exercises a steer's tip.\n%s", s.dump())
	}
	r.note()

	liveRewind(t, s, "nell")
	awaitRewound(t, s, askSlowReversed("KIWI", 8), reversed("KIWI"))
	if text := s.text(); strings.Contains(text, reversed("MANGO")) || !strings.Contains(text, reversed("FIG")) {
		t.Errorf("after the rewind the pane should keep the first turn and lose the steer's answer.\n%s", s.dump())
	}
}
