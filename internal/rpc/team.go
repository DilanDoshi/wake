package rpc

// A per-agent team tag, and the fence both sides of the socket apply.
//
// Here rather than in internal/daemon for worktree.go's reason: both sides
// check it and internal/ui may not import the daemon, so it reads the shape
// from here - for the /team usage line and the completion it offers.
//
// A team is the operator's own grouping of the fleet, so unlike a colour it is
// not a closed vocabulary - the operator names it. What is fenced is the shape,
// because the name does two jobs: it heads a roster/board section, and it is
// addressed as `@team`, which the router splits on whitespace (router.go's
// splitWord). So a team name is one lower-case token of the mention charset,
// bounded, with "none" and the empty string clearing - NormalizeColor's rule
// for the same reason, that clearing and setting must not share a spelling.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
)

// FrameTeam sets a session's team tag: the operator's own grouping of the
// fleet, which heads a roster and board section and is addressed as `@team`. It
// is FrameColor's shape one field over - Text (a team name, or TeamNone to
// clear) and SessionID, display and routing only and never an argv word,
// refused for a parked or ended session for FrameRename's reason, and fenced by
// NormalizeTeam on both sides.
//
// Declared here rather than in wire.go beside the other frame kinds because
// wire.go was at the file-size hard max; team.go is where the rest of the team
// wire code lives, so the constant sits with its fence.
const FrameTeam = "team" // client → daemon: set a session's team tag

// FrameTeamLeave takes a session off one team and leaves its others: Text is the
// team's name, fenced as FrameTeam's is. A kind of its own rather than a flag on
// FrameTeam, because a daemon from before several teams reads an unknown kind as
// an error and an unknown field as nothing, which would turn a leave into an add.
const FrameTeamLeave = "team_leave" // client → daemon: take a session off one team

// TeamNone clears an agent's teams, all of them. A word rather than a name, and
// it may not be a real team, or clearing and setting one called "none" would collide.
// It is core's word for the agents with no team, which the router addresses.
const TeamNone = core.NoTeamName

// TeamLeave is the word `/team leave <name>` is read by, so it is no team's name
// either: a team called leave could not be typed.
const TeamLeave = "leave"

// TeamFilterFlag is `wake status`'s team filter. Here rather than in cmd/wake
// because the note the daemon appends to every agent's system prompt names it
// too, and a flag spelled in two packages is one that can drift.
const TeamFilterFlag = "--team"

// maxTeamName bounds the tag that heads a section and rides in a mention. A
// header is a couple of dozen columns and a mention is one token, so a long one
// serves nobody; the bound is small on purpose, not the OS's own by accident.
const maxTeamName = 32

// NormalizeTeam canonicalises a requested team tag, or says why it is not one.
//
// The empty string and TeamNone both clear, and TeamLeave is refused. A name folds to lower case, the way
// NormalizeColor folds a colour, so `@Backend` and `@backend` are one team;
// anything with whitespace or a character outside the mention set is refused, and
// so is a name that starts with a dash, which a flag parser takes for a flag,
// because a team that cannot be one `@`-token is a team that cannot be reached.
func NormalizeTeam(requested string) (string, error) {
	folded := strings.ToLower(strings.TrimSpace(requested))
	if folded == "" || folded == TeamNone {
		return "", nil
	}
	if folded == TeamLeave {
		return "", fmt.Errorf("%q is the word that takes an agent off a team, not a team name", TeamLeave)
	}
	if len(folded) > maxTeamName {
		return "", fmt.Errorf("a team name is at most %d characters, got %d (or %q to clear)",
			maxTeamName, len(folded), TeamNone)
	}
	if strings.HasPrefix(folded, "-") {
		return "", fmt.Errorf("%q cannot begin with a dash: `wake status %s` would read it as a flag (or %q to clear)",
			requested, TeamFilterFlag, TeamNone)
	}
	for _, r := range folded {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9':
		case r == '-', r == '_':
		default:
			return "", fmt.Errorf("%q cannot be a team name: it heads a section and is addressed as @%s, "+
				"so letters, digits, dash and underscore only (or %q to clear)", requested, folded, TeamNone)
		}
	}
	return folded, nil
}

// NormalizeTeams is a list of requested teams fenced name by name, in the order
// they were given: a repeat keeps the place of its first spelling, and what is not
// a team - a clearing word, a shape the fence refuses - is dropped rather than
// refused, as a restored tag always was (the daemon's wake paths read a park book
// somebody may have edited).
func NormalizeTeams(requested []string) []string {
	var out []string
	for _, name := range requested {
		if team, err := NormalizeTeam(name); err == nil && team != "" && !slices.Contains(out, team) {
			out = append(out, team)
		}
	}
	return out
}

// teamSeparator joins teams where one value has to hold them. A team name is the
// mention charset, which has no space, so a joined list splits back to the same names.
const teamSeparator = " "

// JoinTeams is a list of teams as one string - for a reader that must stay
// comparable (ui.Agent is compared whole), which a slice would not.
func JoinTeams(teams []string) string { return strings.Join(teams, teamSeparator) }

// SplitTeams is JoinTeams's inverse; "" is no team.
func SplitTeams(joined string) []string { return strings.Fields(joined) }
