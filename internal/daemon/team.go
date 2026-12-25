package daemon

// Setting a session's team tag: the operator's own grouping of the fleet, which
// heads a roster and board section and is addressed as `@team`. Display and
// routing only - it never reaches an argv, because a team is Wake's own idea
// rather than something claude is told.
//
// It is colour's shape, and the reasons are colour's: the same lock, the same
// state verdict, and no registry - a team has no uniqueness to keep, since it
// *is* the set of sessions that share the tag, so two agents may share one
// exactly as two share a colour. The value is fenced by rpc.NormalizeTeam,
// which folds case and treats the empty string or rpc.TeamNone as "clear", so
// the daemon stores a canonical token or nothing.
//
// A parked or ended session is refused for colour's reason: a parked session's
// display halves live in the park book, written once by the park itself, and
// the team rides with them (recordFor) rather than being rewritten out of band.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// setTeam puts one session on a team, or off all of them: a name joins that team
// and keeps the others, TeamNone and the empty string leave every one.
//
// The state verdict comes before the value check, relabel's order: a parked
// session reports "parked" whatever team was typed, because the way round is to
// bring it back first, not to fix the spelling.
func (a *agent) setTeam(requested string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if why := renameableStates[a.stateLocked(time.Now())]; why != "" {
		return errors.New(why)
	}
	team, err := rpc.NormalizeTeam(requested)
	if err != nil {
		return err
	}
	if team == "" {
		a.teams = nil
		return nil
	}
	if err := joinable(team); err != nil {
		return err
	}
	if !slices.Contains(a.teams, team) {
		a.teams = append(slices.Clone(a.teams), team)
	}
	return nil
}

// joinable is why a canonical team name may not be worn, or nil.
//
// A team is addressed as `@team`, so it may not wear a word the router spends on
// something else: `@all` broadcasts and `@manager` reaches the service, and a team
// of either name would be a section nothing could address. reservedNames is the
// router's own set, so this cannot drift from what routing actually claims. (A team
// that collides with a live *agent* name is refused too, but that check needs the
// fleet registry and lands with teamOrder - see deferred.md.) Nor the manager's
// drawn name: main chat offers @manager-<part> as the manager, and teams route
// first, so a team of that name would take its mail.
func joinable(team string) error {
	if reservedNames[team] {
		return fmt.Errorf("%q is a reserved routing word, not a team name", team)
	}
	if strings.HasPrefix(team, core.ManagerPrefix) {
		return fmt.Errorf("%q is how a fleet's manager is named, not a team name", team)
	}
	return nil
}

// fencedTeam is the canonical team a spawn asks to start on, or why it cannot: the
// fence /team applies, minus the words that clear, which a start has no use for.
func fencedTeam(requested string) (string, error) {
	team, err := rpc.NormalizeTeam(requested)
	if err != nil {
		return "", err
	}
	if team == "" {
		return "", fmt.Errorf("%q names no team: leave it out to start on none", requested)
	}
	if err := joinable(team); err != nil {
		return "", err
	}
	return team, nil
}

// leaveTeam takes one session off one team and keeps its others. A team it is not
// on is a refusal that names the teams it is on, so a typo is read, not swallowed.
func (a *agent) leaveTeam(requested string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if why := renameableStates[a.stateLocked(time.Now())]; why != "" {
		return errors.New(why)
	}
	team, err := rpc.NormalizeTeam(requested)
	if err != nil {
		return err
	}
	if team == "" {
		return fmt.Errorf("name the team to leave, or %q to leave every one", rpc.TeamNone)
	}
	if !slices.Contains(a.teams, team) {
		return fmt.Errorf("%s is not on team %s (it is on %s)", a.name, team, teamsPhrase(a.teams))
	}
	a.teams = slices.DeleteFunc(slices.Clone(a.teams), func(t string) bool { return t == team })
	return nil
}

// teamsPhrase is a list of teams as a sentence part: the names, or "no team".
func teamsPhrase(teams []string) string {
	if len(teams) == 0 {
		return "no team"
	}
	return strings.Join(teams, ", ")
}

// teamList is this session's teams, copied under its lock.
func (a *agent) teamList() []string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return slices.Clone(a.teams)
}

// teamSession is the FrameTeam handler. Like colorSession it goes through
// withAgent, where "unknown session" is answered once, and publishes on success
// so the new teams reach every other window and a `wake status` after this
// daemon dies.
func (s *server) teamSession(c *client, f rpc.Frame) {
	s.withAgent(c, f, func(a *agent) error {
		if err := a.setTeam(f.Text); err != nil {
			return err
		}
		// Record the order here, at the successful assignment, rather than letting
		// orderTeams discover it from a UUID-sorted report: two clients that each
		// create a new team between two status pushes would otherwise take
		// session-id order instead of the order the /team commands completed - the
		// "creation order" the roster draws. setTeam already fenced it, so
		// NormalizeTeam reproduces the canonical name it stored.
		if team, err := rpc.NormalizeTeam(f.Text); err == nil {
			s.noteTeam(team)
		}
		s.published(a)
		return nil
	})
}

// leaveTeamSession is the FrameTeamLeave handler: one team off, the others kept.
func (s *server) leaveTeamSession(c *client, f rpc.Frame) {
	s.withAgent(c, f, func(a *agent) error {
		if err := a.leaveTeam(f.Text); err != nil {
			return err
		}
		s.published(a)
		return nil
	})
}

// noteTeam records a team's first appearance in creation order, appending under
// s.mu if it is new. orderTeams still discovers a team the *wake* path restores
// (its config never reaches here), as a backstop; the two are idempotent.
func (s *server) noteTeam(team string) {
	if team == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, t := range s.teamOrder {
		if t == team {
			return
		}
	}
	s.teamOrder = append(s.teamOrder, team)
}

// orderTeams is the teams of the sessions it is given in creation order, and where
// s.teamOrder grows. fleet() hands it the live sessions and the park book's, so a
// team only a parked agent wears still ships.
// Every path that tags a session - /team, and a woken session's restored tag -
// shows up in the report's sessions, so appending here as a new team first
// appears catches them all in one place rather than at each mutation site. The
// result is that order filtered to the teams one of them still wears, so an
// emptied team stops shipping but keeps its rank for when a member returns.
// Bounded by the distinct team names a human types. Under s.mu, which guards
// teamOrder; the sessions are sorted, so a new team's rank is deterministic
// across clients. Called from fleet().
func (s *server) orderTeams(sessions []rpc.SessionStatus) []string {
	present := make(map[string]bool)
	for _, ss := range sessions {
		for _, team := range ss.TeamList() {
			present[team] = true
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	seen := make(map[string]bool, len(s.teamOrder))
	for _, t := range s.teamOrder {
		seen[t] = true
	}
	for _, ss := range sessions {
		for _, team := range ss.TeamList() {
			if !seen[team] {
				s.teamOrder = append(s.teamOrder, team)
				seen[team] = true
			}
		}
	}
	out := make([]string, 0, len(present))
	for _, t := range s.teamOrder {
		if present[t] {
			out = append(out, t)
		}
	}
	return out
}
