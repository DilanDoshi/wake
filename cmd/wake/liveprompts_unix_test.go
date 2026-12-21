//go:build unix

// The prompts the live scenarios (live*_unix_test.go) send, and the string
// each waits for. They sit outside the live build so `make ci` holds them: the
// scenarios cost money and run only on an operator's word.
//
// A scenario waits for an answer its prompt never spells, because the screen
// echoes the prompt and a wait on a word the prompt holds passes at once. That
// answer must not be the model's to compute: a model asked to spell KIWI
// backwards answered WIKI (v0.1.21's pre-release QA) and a scenario waiting for
// IWIK failed after 2m30s with Wake's frame correct. So each prompt asks the
// agent to run a command and quote what it prints, and the shell reverses.

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// askBash is a prompt for the agent to run command in bash and quote its output.
func askBash(lead, command string) string {
	return fmt.Sprintf("%s `%s` in bash and reply with only its output.", lead, command)
}

// revCommand prints word reversed, which the shell does and the model only quotes.
func revCommand(word string) string { return "echo " + word + " | rev" }

// askReversed is a prompt whose answer, reversed(word), it never spells.
func askReversed(word string) string { return askBash("Run", revCommand(word)) }

// askSlowReversed is a prompt for a foreground command that takes about a second
// per ping before it prints reversed(word): a turn that stays open long enough
// to send a message into.
func askSlowReversed(word string, pings int) string {
	return askBash("Run", fmt.Sprintf("ping -c %d 127.0.0.1 >/dev/null; %s", pings, revCommand(word)))
}

// alsoReversed is askReversed as a second message into a turn already running.
func alsoReversed(word string) string { return askBash("Also run", revCommand(word)) }

func reversed(word string) string {
	r := []rune(word)
	for i, j := 0, len(r)-1; i < j; i, j = i+1, j-1 {
		r[i], r[j] = r[j], r[i]
	}
	return string(r)
}

var (
	// bashPrompt is askBash's shape: its lead and its command captured.
	bashPrompt = regexp.MustCompile("^(Run|Also run) `(.+)` in bash and reply with only its output\\.$")
	// slowLead is the ping askSlowReversed puts before its command, its count captured.
	slowLead = regexp.MustCompile(`^ping -c ([0-9]+) 127\.0\.0\.1 >/dev/null; `)
	// askCall is a scenario's call of a prompt helper, its word and, for the slow one, its pings.
	askCall = regexp.MustCompile(`\b(askReversed|askSlowReversed|alsoReversed)\("([A-Z]+)"(?:, ([0-9]+))?\)`)
)

// askUse is one prompt a scenario builds.
type askUse struct {
	ask, word string
	pings     int
}

func (u askUse) prompt() string {
	switch u.ask {
	case "askSlowReversed":
		return askSlowReversed(u.word, u.pings)
	case "alsoReversed":
		return alsoReversed(u.word)
	}
	return askReversed(u.word)
}

// lead is how the helper's prompt opens: the steer is a second message into a turn.
func (u askUse) lead() string {
	if u.ask == "alsoReversed" {
		return "Also run"
	}
	return "Run"
}

// scenarioAsks is every prompt the live files build, read off their source, so a
// word a new scenario adds is held to the same checks without anyone editing a list.
func scenarioAsks(t *testing.T) []askUse {
	t.Helper()
	files, err := filepath.Glob("live*_unix_test.go")
	if err != nil {
		t.Fatalf("list the live files: %v", err)
	}
	var uses []askUse
	for _, file := range files {
		if file == "liveprompts_unix_test.go" {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatalf("read %s: %v", file, err)
		}
		for _, m := range askCall.FindAllStringSubmatch(string(src), -1) {
			use := askUse{ask: m[1], word: m[2]}
			if m[3] != "" {
				use.pings, _ = strconv.Atoi(m[3])
			}
			uses = append(uses, use)
		}
	}
	if len(uses) == 0 {
		t.Fatal("no live scenario builds a prompt: the scan is broken, or the helpers moved")
	}
	return uses
}

// A prompt asks the agent to run a command, never the model for an answer, never
// spells that answer (the screen's echo would satisfy the wait), and a slow one
// holds the turn open for the pings its scenario asked for.
func TestThePromptsTheLiveScenariosSendAskForACommandAndNeverSpellTheAnswer(t *testing.T) {
	for _, u := range scenarioAsks(t) {
		prompt := u.prompt()
		if strings.Contains(prompt, reversed(u.word)) {
			t.Errorf("%s(%q) spells its own answer %q: the screen's echo of it would satisfy the wait.\n%s", u.ask, u.word, reversed(u.word), prompt)
		}
		m := bashPrompt.FindStringSubmatch(prompt)
		if m == nil {
			t.Errorf("%s(%q) asks the model for an answer instead of a command's output.\n%s", u.ask, u.word, prompt)
			continue
		}
		if m[1] != u.lead() {
			t.Errorf("%s(%q) opens %q, want %q.\n%s", u.ask, u.word, m[1], u.lead(), prompt)
		}
		slow := slowLead.FindStringSubmatch(m[2])
		switch {
		case u.ask == "askSlowReversed" && (slow == nil || slow[1] != strconv.Itoa(u.pings)):
			t.Errorf("%s(%q, %d) does not hold the turn open for %d pings.\n%s", u.ask, u.word, u.pings, u.pings, prompt)
		case u.ask != "askSlowReversed" && slow != nil:
			t.Errorf("%s(%q) pings: a turn this prompt starts is not meant to stay open.\n%s", u.ask, u.word, prompt)
		}
	}
}

// The string a scenario waits for is what the shell prints for the command its
// prompt carries.
func TestTheShellPrintsWhatTheLiveScenariosWaitFor(t *testing.T) {
	if _, err := exec.LookPath("rev"); err != nil {
		t.Skip("no rev here: the live scenarios' agents could not run their prompts either")
	}
	for _, u := range scenarioAsks(t) {
		m := bashPrompt.FindStringSubmatch(u.prompt())
		if m == nil {
			continue // the shape test says so
		}
		out, err := exec.Command("sh", "-c", slowLead.ReplaceAllString(m[2], "")).Output()
		if err != nil {
			t.Errorf("%s(%q): its command %q failed: %v", u.ask, u.word, m[2], err)
			continue
		}
		if got := strings.TrimSpace(string(out)); got != reversed(u.word) {
			t.Errorf("%s(%q): its command prints %q, the scenarios wait for %q.", u.ask, u.word, got, reversed(u.word))
		}
	}
}
