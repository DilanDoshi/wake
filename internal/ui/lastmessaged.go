package ui

// The agent this window last messaged leads the room's leading `@` menu (the
// owner's 2026-12-02 ask). It is a session id, held on this window's App alone,
// and only a message typed to that one agent counts: decisions.md has the rules.

import (
	"slices"
	"strings"
)

// messaged is the one agent a routed room draft was said to, or "" for a draft
// that was not. wire is what routed. A mention core resolved to a fleet agent
// counts whatever the mode left of its text; the manager is the service, so it
// counts only when core stripped a mention off the text (`@manager hi`) and not
// when the unaddressed line went to it by default. A draft with no words and no
// image sends nothing - the daemon refuses it - so it counts for no one.
func (r roomRoute) messaged(wire string, images int) string {
	if r.Broadcast || r.Team != "" || len(r.Targets) != 1 || (strings.TrimSpace(r.Text) == "" && images == 0) {
		return ""
	}
	if r.mentioned || r.Text != wire {
		return r.Targets[0]
	}
	return ""
}

// withMessaged remembers id as the agent last messaged; "" remembers nothing, so
// a draft that messaged no one leaves the memory as it was.
func (a App) withMessaged(id string) App {
	if id != "" {
		a.lastMessaged = id
	}
	return a
}

// toFront moves the offer at i to the head of names and keeps the rest in
// order; an i that is already first, or not found, moves nothing.
func toFront(names []string, i int) []string {
	if i <= 0 {
		return names
	}
	return slices.Concat(names[i:i+1], names[:i], names[i+1:])
}
