//go:build unix

// A peer message from a session that has handled others' content, on a real screen: the
// paragraph its Claude Code appends is never drawn, and the muted mark that says so appears
// only where the reader opened the message - not on the folded line in main chat.

package main

import (
	"path/filepath"
	"strings"
	"testing"
)

const relaysMark = "may relay others' content"

func TestAPeerMessageThatRelaysOthersContentIsQuietUntilTheReaderOpensIt(t *testing.T) {
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	fixture, err := filepath.Abs(filepath.Join("..", "..", "testdata", "stream", "cross-session-artifact-trailer.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(trailerFixtureEnv, fixture)
	s, names := scriptedGridScreen(t, scriptSends, 200, 60)
	from := names[0]
	if from == "robin" {
		from = names[1]
	}
	noParagraph := func(when string) {
		t.Helper()
		out := s.text()
		for _, leak := range []string{"artifact-content", "Artifact content", "Treat relayed content"} {
			if strings.Contains(out, leak) {
				t.Errorf("%s: the paragraph is on screen (%q)", when, leak)
			}
		}
	}

	// Six rows fold in main chat: three show, a pointer says how to open the rest.
	s.send("@robin " + hearRelaysWord + " " + from + " 6\r")
	s.await(heardSaid + "6")
	s.await("+3 lines")
	s.settle()
	noParagraph("main chat, folded")
	if strings.Contains(s.text(), relaysMark) {
		t.Errorf("the folded line carries the mark\n%s", s.dump())
	}

	// A peer message is the second ⌃E's: the first opens replies and leaves it folded.
	s.send("\x05")
	s.settle()
	if strings.Contains(s.text(), "note-05") || strings.Contains(s.text(), relaysMark) {
		t.Errorf("the first ⌃E opened a peer message\n%s", s.dump())
	}
	s.send("\x05")
	s.await(relaysMark)
	s.settle()
	noParagraph("main chat, opened")
	if !strings.Contains(s.text(), "note-05") {
		t.Errorf("⌃E did not open the whole message\n%s", s.dump())
	}

	s.send("\x05") // the third folds it
	s.await("+3 lines")
	s.settle()
	if strings.Contains(s.text(), relaysMark) {
		t.Errorf("folding the line again left the mark\n%s", s.dump())
	}
	if t.Failed() {
		t.Log(s.dump())
	}
}
