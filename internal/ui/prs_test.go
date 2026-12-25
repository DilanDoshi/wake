package ui

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// The set keeps its pointer while a report says nothing new, which is what stops every report redrawing the
// status bar (BUG-5's rule), and replaces it when a PR arrives or one changes whose it is.
func TestAReportOnlyReplacesThePRsWhenTheyChange(t *testing.T) {
	a := Agent{}.withPRs([]rpc.PR{ownPR(29)})
	first := a.prs

	if same := a.withPRs([]rpc.PR{ownPR(29)}); same.prs != first {
		t.Error("an unchanged report replaced the set, so the status bar would redraw on every report")
	}
	if grown := a.withPRs([]rpc.PR{ownPR(29), ownPR(30)}); grown.prs == first || len(grown.prs.list()) != 2 {
		t.Errorf("a new PR did not replace the set: %v", grown.prs.list())
	}
	// The same number in the same repository whose own-ness the daemon now reports differently is a change.
	moved := a.withPRs([]rpc.PR{{Repo: "acme/widgets", Num: 29}})
	if moved.prs == first || moved.prs.list()[0].Own {
		t.Errorf("a PR that stopped being the session's own was not taken: %v", moved.prs.list())
	}
	// A report that names none leaves what the agent had: PRs only accumulate.
	if empty := a.withPRs(nil); empty.prs != first {
		t.Error("an empty report took the PRs away")
	}
}

func TestTheSetIsNotAliasedToTheReportItCameIn(t *testing.T) {
	in := []rpc.PR{ownPR(29)}
	a := Agent{}.withPRs(in)
	in[0].Num = 99
	if got := a.prs.list()[0].Num; got != 29 {
		t.Errorf("the agent's PR changed to %d with the report's slice", got)
	}
}

// What a tool printed is an agent's to choose, and the repository is drawn: the daemon keeps GitHub's own
// characters, and the bar does not rely on that.
func TestAPRsRepositoryNeverDrawsAControlCharacter(t *testing.T) {
	forceTrueColour(t)
	for _, class := range hostileClasses {
		bar := statusBar(Agent{Cwd: "/tmp/repo", Model: "claude-opus-5",
			prs: prsOf(rpc.PR{Repo: "owner/«" + class + "»", Num: 1})}, "", 200, 2)
		if text := stripANSI(bar); !strings.Contains(text, "PR «") || !strings.Contains(text, "»#1") {
			t.Fatalf("%q: the bar draws no PR segment, so this asserts nothing:\n%s", class, text)
		}
		if err := frameHoldsNoControlCharacter(bar); err != nil {
			t.Errorf("%q reaches the terminal through the PR segment: %v", class, err)
		}
	}
}
