//go:build unix

package main

// The sidebar says why a stopped agent stopped, on a real screen: a blocked agent's
// tool row opens with `?`, a question's own words stand where the tool would, and a
// finished agent that opened a pull request names it. internal/ui holds the rows'
// arithmetic (rosterask_test.go); this is the real binary drawing them from the
// frames a fake claude wrote.

import (
	"slices"
	"strings"
	"testing"
)

// rowUnder is the sidebar row beneath the member row named, or "" with ok false.
func rowUnder(rows []string, name string) (string, bool) {
	i := slices.IndexFunc(rows, hasMember(name))
	if i < 0 || i+1 >= len(rows) {
		return "", false
	}
	return rows[i+1], true
}

func TestTheSidebarSaysWhyAStoppedAgentStopped(t *testing.T) {
	withScriptedAgent(t, scriptSidebarAsks)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	// In a repository whose origin is the one the PR's address names: only its own repository's PR is news.
	s := startWakeIn(t, repoDirWithOrigin(t, "git@github.com:acme/harbor.git"), boxCols, 34, cmdNew)
	s.await("ready")
	s.send("\x17") // ⌃W: the opened pane closes, main chat keeps the keys
	s.await("main chat")

	for _, name := range []string{"blk", "qst", "fin"} {
		s.send("/new " + name + "\r")
		s.await("> @" + name) // the draft itself: an esc before it clears nothing
		s.send("\x1b")
		s.settle()
	}
	s.send("@blk " + sidebarBlock + "\r")
	s.settle()
	s.send("@qst " + sidebarQuestion + "\r")
	s.settle()
	s.send("@fin " + sidebarPR + "\r")

	rows := s.awaitFrame("the three rows", func(rows []string) bool {
		side := sidebarRows(rows)
		blk, _ := rowUnder(side, "blk")
		qst, _ := rowUnder(side, "qst")
		fin, _ := rowUnder(side, "fin")
		return strings.Contains(blk, "? Bash(") && strings.Contains(qst, "? Bind") && strings.Contains(fin, "↗ PR")
	})

	side := sidebarRows(rows)
	for name, want := range map[string]string{
		"blk": "? Bash(" + sidebarCommand + ")",
		"qst": "? Bind the dev…",
		"fin": "↗ PR #" + sidebarPRNumbers,
	} {
		got, _ := rowUnder(side, name)
		if !strings.Contains(got, want) {
			t.Errorf("%s: the row under its name is %q, want it to hold %q.\n%s", name, got, want, s.dump())
		}
	}
	// A blocked agent's call wears the mark, not the bullet of a tool that is running.
	if strings.Contains(strings.Join(side, "\n"), "⏺ Bash("+sidebarCommand) {
		t.Errorf("the blocked agent's call still wears the running tool's bullet.\n%s", s.dump())
	}
	t.Logf("SCREENSHOT the sidebar says why an agent stopped:\n%s", s.dump())

	// The PR was that turn's news: the next turn ends with the agent finished again and the row gone.
	s.send("@fin " + sidebarPlain + "\r")
	s.awaitFrame("fin finished a turn that opened nothing", func(rows []string) bool {
		side := sidebarRows(rows)
		i := slices.IndexFunc(side, hasMember("fin"))
		return i >= 0 && strings.Contains(side[i], "✔") && !strings.Contains(strings.Join(side, "\n"), "↗ PR")
	})
}
