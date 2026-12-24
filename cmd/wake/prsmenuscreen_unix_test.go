//go:build unix

package main

// `/prs` on a real screen: the binary's daemon runs the fake gh off its PATH, the menu draws what it said in the
// order that puts what needs you first, `o` runs the machine's opener (a fake one, never a browser), `d` hides a
// row from the bar too, and the sidebar's PR row takes the one word the daemon holds. internal/ui and
// internal/daemon hold the rules; this is the whole path through the real binary.

import (
	"slices"
	"strings"
	"testing"
	"time"
)

func TestSlashPRsListsWhatGitHubSaidFirstWhatNeedsYouAndOpensAndDismissesARow(t *testing.T) {
	withScriptedAgent(t, scriptPRs)
	g := withFakeGh(t)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	g.answer(prOtherRepo, prOtherNum, ghJSON("Header reference", "REVIEW_REQUIRED", "BLOCKED", "SUCCESS", "FAILURE"))
	g.answer(prOwnRepo, prOwnNum, ghJSON("Token-bucket rate limits", "APPROVED", "CLEAN", "SUCCESS", "SUCCESS"))
	other := "https://github.com/" + prOtherRepo + "/pull/17"

	s := startWakeIn(t, repoDirWithOrigin(t, "git@github.com:"+prOwnRepo+".git"), 150, 40, cmdNew)
	s.await("ready")
	s.send(sayPRs + "\r")
	s.await("PR wake-landing#17, #412")

	s.send("/prs\r")
	rows := s.awaitFrame("both answers", func(rows []string) bool {
		text := strings.Join(rows, "\n")
		return strings.Contains(text, "Header reference") && strings.Contains(text, "Token-bucket rate limits")
	})
	t.Logf("SCREENSHOT /prs lists what GitHub said, what needs you first:\n%s", strings.Join(rows, "\n"))
	text := strings.Join(rows, "\n")
	if strings.Index(text, "Header reference") > strings.Index(text, "Token-bucket rate limits") {
		t.Errorf("the PR with failing checks is listed after the approved one:\n%s", s.dump())
	}
	for _, want := range []string{"Pull requests · ", "✘ 1/2", "✔ 2/2", "approved", "mergeable"} {
		if !strings.Contains(text, want) {
			t.Errorf("the view lacks %q:\n%s", want, s.dump())
		}
	}
	if got := g.asked(other); got != 1 {
		t.Errorf("gh was asked about the other repository's PR %d times for one menu opening, want once", got)
	}

	// o: the cursored row is the failing one, and the opener the machine has is run on its address.
	s.send("o")
	prsEventually(t, "the opener to be run", func() bool { return strings.Contains(g.opened(), other) })
	if !strings.Contains(strings.Join(s.lines(), "\n"), "Pull requests") {
		t.Errorf("o closed the view:\n%s", s.dump())
	}

	// d: hidden from the list and from the status bar, for this window.
	s.send("d")
	s.awaitFrame("the dismissed PR gone everywhere", func(rows []string) bool {
		text := strings.Join(rows, "\n")
		return !strings.Contains(text, "wake-landing#17") && strings.Contains(text, "Token-bucket rate limits")
	})

	s.send("\x1b")
	s.awaitGone("Pull requests · ")
}

func TestTheSidebarRowTakesTheWordGitHubSaidAndANewAskMovesIt(t *testing.T) {
	withScriptedAgent(t, scriptSidebarAsks)
	g := withFakeGh(t)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	g.answer("acme/harbor", 320, ghJSON("Harbor", "APPROVED", "CLEAN", "SUCCESS"))

	s := startWakeIn(t, repoDirWithOrigin(t, "git@github.com:acme/harbor.git"), boxCols, 34, cmdNew)
	s.await("ready")
	s.send("\x17") // ⌃W: the opened pane closes, main chat keeps the keys
	s.await("main chat")
	s.send("/new fin\r")
	s.await("> @fin")
	s.send("\x1b")
	s.settle()
	s.send("@fin " + sidebarPR + "\r")

	finRow := func(rows []string) string {
		row, _ := rowUnder(sidebarRows(rows), "fin")
		return row
	}
	// Cold, the row is as it was; a turn end asks GitHub, and its word follows.
	rows := s.awaitFrame("the row with its word", func(rows []string) bool { return strings.Contains(finRow(rows), "↗ #320 approved") })
	t.Logf("SCREENSHOT the sidebar row takes the word GitHub's answer came to:\n%s", strings.Join(rows, "\n"))

	// A merge made on GitHub is not seen until a person asks: /prs, then the row says merged.
	g.answer("acme/harbor", 320, strings.Replace(ghJSON("Harbor", "APPROVED", "CLEAN", "SUCCESS"), `"OPEN"`, `"MERGED"`, 1))
	if !slices.ContainsFunc(s.lines(), func(l string) bool { return strings.Contains(l, "↗ #320 approved") }) {
		t.Fatalf("the word moved before anything asked:\n%s", s.dump())
	}
	s.send("/prs\r")
	s.awaitFrame("the row says merged", func(rows []string) bool { return strings.Contains(finRow(rows), "merged") })
	s.send("\x1b")
}

// prsEventually polls a condition that lives outside the screen, such as a file the fake opener wrote.
func prsEventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.Fatalf("waited 20s for %s", what)
}
