package rpc

import (
	"slices"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

// A team tag is an operator's own grouping of the fleet, and NormalizeTeam is
// the fence both sides of the socket apply - the client before it sends and the
// daemon before it stores. It lives here for ValidWorktreeName's reason:
// internal/ui may not import the daemon, and it sends what was typed.
//
// Unlike a colour it is not a closed vocabulary - the operator names the team -
// so the fence is a shape, not a set: one lower-case token of the mention
// charset, so `@team` can address it, bounded so a header and a mention stay
// sane, with "none" and the empty string clearing, NormalizeColor's own rule.

func TestNormalizeTeamAcceptsAToken(t *testing.T) {
	for _, name := range []string{"backend", "frontend", "infra", "v2", "data-pipeline", "web_app"} {
		got, err := NormalizeTeam(name)
		if err != nil {
			t.Errorf("NormalizeTeam(%q) refused a valid team name: %v", name, err)
		}
		if got != name {
			t.Errorf("NormalizeTeam(%q) = %q, want it unchanged", name, got)
		}
	}
}

func TestNormalizeTeamFoldsCase(t *testing.T) {
	got, err := NormalizeTeam("Backend")
	if err != nil {
		t.Fatalf("NormalizeTeam(%q) refused a mixed-case name: %v", "Backend", err)
	}
	if got != "backend" {
		t.Errorf("NormalizeTeam(%q) = %q, want the canonical lower-case %q", "Backend", got, "backend")
	}
}

func TestNormalizeTeamClearsOnNoneAndEmpty(t *testing.T) {
	for _, clear := range []string{"", "none", "NONE", "  none  "} {
		got, err := NormalizeTeam(clear)
		if err != nil {
			t.Errorf("NormalizeTeam(%q) should clear, not refuse: %v", clear, err)
		}
		if got != "" {
			t.Errorf("NormalizeTeam(%q) = %q, want %q (cleared)", clear, got, "")
		}
	}
}

// A team name has to be one token: it is addressed as `@team`, and splitWord
// takes a whitespace-delimited word, so a two-word team could never be reached.
func TestNormalizeTeamRefusesWhitespaceAndPunctuation(t *testing.T) {
	for _, bad := range []string{"back end", "a/b", "team!", "front.end", "@backend", "back\nend", "a\tb", "x\x1b[0m"} {
		if _, err := NormalizeTeam(bad); err == nil {
			t.Errorf("NormalizeTeam(%q) was accepted; a team name must be one mention-safe token", bad)
		}
	}
}

// Agent names start with a letter; a team may start with a digit or an
// underscore, but not a dash: `wake status --team <name>` reads a word that
// starts with one as a flag, and every parser before it would take it for one.
func TestNormalizeTeamRefusesALeadingDash(t *testing.T) {
	for _, bad := range []string{"-ops", "-", "--fleet", "--model", "-Ops"} {
		if _, err := NormalizeTeam(bad); err == nil {
			t.Errorf("NormalizeTeam(%q) was accepted; a team that starts with a dash cannot be given to a flag", bad)
		}
	}
	for _, ok := range []string{"ops-", "a-b", "_x", "9lives"} {
		if got, err := NormalizeTeam(ok); err != nil || got != ok {
			t.Errorf("NormalizeTeam(%q) = %q, %v; a dash is only refused at the front", ok, got, err)
		}
	}
}

func TestNormalizeTeamRefusesAnOverlongName(t *testing.T) {
	long := strings.Repeat("a", maxTeamName+1)
	_, err := NormalizeTeam(long)
	if err == nil {
		t.Fatalf("NormalizeTeam accepted a %d-character name; it must be bounded", len(long))
	}
	if !strings.Contains(err.Error(), TeamNone) {
		t.Errorf("the refusal does not name the clear word %q: %q", TeamNone, err.Error())
	}
}

// The clear word is a team name nobody may claim, or clearing and setting a team
// called "none" would share a spelling - ColorNone's own rule.
func TestNormalizeTeamCannotBeNamedNone(t *testing.T) {
	got, err := NormalizeTeam(TeamNone)
	if err != nil {
		t.Fatalf("NormalizeTeam(%q) refused the clear word: %v", TeamNone, err)
	}
	if got != "" {
		t.Errorf("NormalizeTeam(%q) = %q, want it to clear rather than name a team", TeamNone, got)
	}
}

// "leave" is the word `/team leave <name>` is read by, so it is a team name
// nobody may claim, as "none" is: a team called leave could not be typed.
func TestNormalizeTeamRefusesTheLeaveWord(t *testing.T) {
	for _, word := range []string{TeamLeave, "Leave", " LEAVE "} {
		_, err := NormalizeTeam(word)
		if err == nil {
			t.Fatalf("NormalizeTeam(%q) was accepted; leave is a reserved word, not a team", word)
		}
		if !strings.Contains(err.Error(), TeamLeave) {
			t.Errorf("the refusal does not say which word is reserved: %q", err)
		}
	}
	if got, err := NormalizeTeam("leaves"); err != nil || got != "leaves" {
		t.Errorf("NormalizeTeam(%q) = %q, %v; only the exact word is reserved", "leaves", got, err)
	}
}

// A list is fenced name by name: the shape, the fold, the first spelling of a
// repeat kept where it first stood, and what is not a team dropped rather than
// refused, as a restored tag always was.
func TestNormalizeTeamsFencesEachNameKeepsJoinOrderAndDropsTheRest(t *testing.T) {
	got := NormalizeTeams([]string{"Frontend", "backend", "", "none", "bad name", "FRONTEND", "leave", "infra"})
	want := []string{"frontend", "backend", "infra"}
	if !slices.Equal(got, want) {
		t.Errorf("NormalizeTeams = %v, want %v", got, want)
	}
	if got := NormalizeTeams(nil); len(got) != 0 {
		t.Errorf("NormalizeTeams(nil) = %v, want nothing", got)
	}
}

// The list is joined for a reader that needs one value, and a name cannot hold
// the separator, so splitting it again returns the same names.
func TestTeamsJoinAndSplitRoundTrip(t *testing.T) {
	teams := []string{"backend", "front-end", "web_app"}
	joined := JoinTeams(teams)
	if strings.ContainsAny(joined, "\n\t") || joined != "backend front-end web_app" {
		t.Errorf("JoinTeams = %q", joined)
	}
	if got := SplitTeams(joined); !slices.Equal(got, teams) {
		t.Errorf("SplitTeams(JoinTeams(x)) = %v, want %v", got, teams)
	}
	if got := SplitTeams(""); len(got) != 0 {
		t.Errorf("SplitTeams(\"\") = %v, want nothing", got)
	}
}

// "none" is one word with two jobs: it clears an agent's teams (here) and addresses
// the agents with no team (core.NoTeamName). rpc cannot import core outside a test, so
// the two spellings are held equal here, and a team can never take the word.
func TestTheWordThatClearsTeamsIsTheOneThatAddressesNoTeam(t *testing.T) {
	if TeamNone != core.NoTeamName {
		t.Errorf("rpc.TeamNone = %q, core.NoTeamName = %q: one word, two spellings", TeamNone, core.NoTeamName)
	}
	if got, err := NormalizeTeam(core.NoTeamName); err != nil || got != "" {
		t.Errorf("NormalizeTeam(%q) = %q, %v, want it cleared: the word may never be a team", core.NoTeamName, got, err)
	}
}
