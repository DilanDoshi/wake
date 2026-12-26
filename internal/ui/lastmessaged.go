package ui

// The agents this window has messaged lead the room's leading `@` menu, newest
// first (the owner's 2026-12-02 ask, widened by his 2026-12-22 ruling from one
// agent to every match). They are session ids, held on this window's App alone,
// and only a message typed to one agent counts: decisions.md has the rules.

import (
	"slices"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// messaged is the one agent a routed room draft was said to, or "" for a draft
// that was not. wire is what routed. A mention core resolved to a fleet agent
// counts whatever the mode left of its text; the manager is the service, so it
// counts only when core stripped a mention off the text (`@manager hi`) and not
// when the unaddressed line went to it by default.
func (r roomRoute) messaged(wire string) string {
	if r.Broadcast || r.Team != "" || len(r.Targets) != 1 {
		return ""
	}
	if r.mentioned || r.Text != wire {
		return r.Targets[0]
	}
	return ""
}

// withMessaged puts id first among the agents this window has messaged, once, and
// lets the oldest go past what a fleet can run; "" remembers nothing, so a draft
// that messaged no one leaves the list as it was.
func (a App) withMessaged(id string) App {
	if id == "" {
		return a
	}
	next := make([]string, 1, min(len(a.messaged)+1, rpc.MaxAgentsCeiling))
	next[0] = id
	for _, old := range a.messaged {
		if old != id && len(next) < rpc.MaxAgentsCeiling {
			next = append(next, old)
		}
	}
	a.messaged = next
	return a
}

// rekeyedMessaged is ids with from as to; when both are there, the earlier one's place stands.
func rekeyedMessaged(ids []string, from, to string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if id == from {
			id = to
		}
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	return out
}

// recentFirst is names with the offers of the agents messaged moved to the head,
// newest message first, and the rest in the order they had. offerOf is the offer
// each live agent matching what is typed is drawn as, by id (nil where nothing may
// move): an agent not in it (parked, ended, not matching) is not moved.
func (a App) recentFirst(names []string, offerOf map[string]string) []string {
	var recent []string
	for _, id := range a.messaged {
		if offer, ok := offerOf[id]; ok {
			recent = append(recent, offer)
		}
	}
	return floated(names, recent)
}

// floated is names with each of first moved to the head, in first's order, and the
// rest in the order they had. One place goes per name of first, so a name two rows
// share keeps its other row; a name of first that names does not hold is not added.
func floated(names, first []string) []string {
	if len(first) == 0 {
		return names
	}
	head, rest := make([]string, 0, len(first)), slices.Clone(names)
	for _, f := range first {
		if i := slices.Index(rest, f); i >= 0 {
			head = append(head, f)
			rest = slices.Delete(rest, i, i+1)
		}
	}
	return slices.Concat(head, rest)
}
