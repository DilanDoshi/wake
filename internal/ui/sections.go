package ui

// The fleet grouped into sections for the roster and board: a header-less top
// block of the manager and every un-tagged session, then each team in the
// daemon's creation order, every group attention-ranked within.
//
// The grouping is a stable partition of an already-ranked slice, so attention.go
// stays pure and untouched and within-section order is exactly today's order
// restricted to that team - no second ranking. The section order is the daemon's
// (Fleet.teamOrder, off the report), because only the daemon sees the whole fleet;
// a client's own order would differ (see the teams spec).
//
// When no team exists the result is one header-less section holding every agent,
// which is the flat roster this build has always drawn - so a fleet with no teams
// renders byte-for-byte as before, and the sections are visible only once a /team
// is typed.
//
// **An agent on several teams is drawn in each of their boxes** (owner's 2026-12-08
// ask): one copy per box, every copy the same agent (same id, same state) with its
// own Box. A copy stands where its team's own ranking puts it, so a team's box is
// exactly that team's members in attention order.

import (
	"math"
	"slices"
	"strings"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// TeamList is every team this agent is on, in its own order.
func (a Agent) TeamList() []string { return rpc.SplitTeams(a.teams) }

// Box is the team box this copy of the agent is drawn in, "" for the block of
// agents on no team and for an agent that was never placed by Fleet.sections.
func (a Agent) Box() string {
	i := 0
	for team := range strings.FieldsSeq(a.teams) { // in place: Box is asked per row and per hit-test
		if i++; i == int(a.box) {
			return team
		}
	}
	return ""
}

// boxed is the copy of an agent drawn in the box of team, which it must be on.
func (a Agent) boxed(team string) Agent {
	a.box = 0
	if i := slices.Index(a.TeamList(), team); i >= 0 && i < math.MaxUint16 {
		a.box = uint16(i + 1)
	}
	return a
}

// OnTeam is whether the agent is on team. The empty string is no team.
func (a Agent) OnTeam(team string) bool { return team != "" && slices.Contains(a.TeamList(), team) }

// Section is one drawn group: a team's members under its header, or the top block
// when Team is "". Each agent is a copy with its Box set to the section's team.
type Section struct {
	Team   string
	Agents []Agent
}

// sectioned reorders a ranked slice into section-draw order - the header-less top
// block, then each team in the daemon's order, attention rank preserved within.
// The roster and board hand this to their View, walk and hit so all three agree
// on where a header falls. With no team it returns the slice unchanged in order;
// an agent on several teams appears once per box.
func (f Fleet) sectioned(ranked []Agent) []Agent {
	out := make([]Agent, 0, len(ranked))
	for _, s := range f.sections(ranked) {
		out = append(out, s.Agents...)
	}
	return out
}

// sections partitions a ranked slice into the top block then the team sections.
//
// The caller hands in the slice it draws - the roster its Agents(), the board its
// OnRoster() - so the grouping never re-ranks, matching the roster's refusal to
// hold a second opinion on order. An agent none of whose teams is in the daemon's
// order (an ended row lingering after its team emptied) draws in the top block
// rather than being dropped for want of a section: the sections must cover every
// agent the caller passed, or a click lands on the wrong row. One whose teams are
// only partly in it draws in those it has.
func (f Fleet) sections(ranked []Agent) []Section {
	ordered := make(map[string]bool, len(f.teamOrder))
	for _, t := range f.teamOrder {
		ordered[t] = true
	}
	var top []Agent
	byTeam := make(map[string][]Agent)
	for _, a := range ranked {
		placed := false
		for _, team := range a.TeamList() {
			if !ordered[team] {
				continue
			}
			placed = true
			byTeam[team] = append(byTeam[team], a.boxed(team))
		}
		if !placed {
			a.box = 0 // a is a copy: this marks the one in the top block
			top = append(top, a)
		}
	}
	out := []Section{{Agents: top}}
	for _, team := range f.teamOrder {
		if members := byTeam[team]; len(members) > 0 {
			out = append(out, Section{Team: team, Agents: members})
		}
	}
	return out
}

// groupedByBox groups an already sectioned slice back into its sections: each run of
// agents with one Box. The tiled board lays out the same slice every other board
// walk reads, so a tile and its row can never disagree about which copy is which.
func groupedByBox(sectioned []Agent) []Section {
	var out []Section
	for _, a := range sectioned {
		if n := len(out); n > 0 && out[n-1].Team == a.Box() {
			out[n-1].Agents = append(out[n-1].Agents, a)
			continue
		}
		out = append(out, Section{Team: a.Box(), Agents: []Agent{a}})
	}
	return out
}
