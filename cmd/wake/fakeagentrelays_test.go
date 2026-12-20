package main

// A peer whose Claude Code appends its relays-others paragraph to what it sends: the
// recorded message supplies the paragraph, so the screen draws what Claude Code wrote
// and not what this file remembers of it.

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

// hearRelaysWord is sendsTurn's fourth word: `hearrelays <name> <rows>` replays a
// message of <rows> short rows from <name>, relays-others paragraph included.
const hearRelaysWord = "hearrelays"

// trailerFixtureEnv names the recorded stream line the paragraph is lifted from.
const trailerFixtureEnv = "WAKE_TEST_TRAILER_FIXTURE"

// relaysParagraph is what the recording carries between its body and the envelope's close.
func relaysParagraph() string {
	raw, err := os.ReadFile(os.Getenv(trailerFixtureEnv))
	var frame struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err == nil {
		err = json.Unmarshal(raw, &frame)
	}
	content := frame.Message.Content
	_, tail, found := strings.Cut(content, "\n\n<artifact-content-authored-by-others/>")
	if err != nil || !found {
		fmt.Fprintf(os.Stderr, "fake agent: no relays-others paragraph in %s (%v)\n", os.Getenv(trailerFixtureEnv), err)
		os.Exit(2)
	}
	body, _, _ := strings.Cut(tail, "\n</cross-session-message>")
	return "<artifact-content-authored-by-others/>" + body
}

// noteRows is n short rows, note-00 first.
func noteRows(n int) string {
	rows := make([]string, n)
	for i := range rows {
		rows[i] = fmt.Sprintf("note-%02d", i)
	}
	return strings.Join(rows, "\n")
}

// sayHeardRelaying is sayHeard for a peer that has handled others' content.
func sayHeardRelaying(sid, from, name string, rows int) {
	sayHeard(sid, from, name, noteRows(rows)+"\n\n"+relaysParagraph())
}
