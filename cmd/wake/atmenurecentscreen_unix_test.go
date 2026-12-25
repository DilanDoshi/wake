//go:build unix

package main

// Every agent this window has messaged that matches what is typed leads the leading
// @ menu, newest first, in main chat and in a team's chat, on the real binary (the
// owner's 2026-12-22 ruling; internal/ui/lastmessaged.go). The unit tests hold the
// rules; this puts the keys, the daemon's round trip and the drawn rows through a pty.

import (
	"slices"
	"strings"
	"testing"
)

const recentDocs = "cg-docs-agent"

// mentions is the offers as the agents' names, without their @.
func mentions(offers []string) []string {
	names := make([]string, len(offers))
	for i, o := range offers {
		names[i] = strings.TrimPrefix(o, "@")
	}
	return names
}

// chatTell sends a draft from the team chat holding the keys and waits for the
// reply, which main chat draws for any agent and the chat only for its own team's.
func chatTell(s *screen, draft, heard string) {
	s.send(draft + "\r")
	s.await(heardPrefix + heard)
	s.settle()
}

// Messaging the agents `@cg` matches, newest first, floats each above the one never
// messaged, and a message to an agent it does not match changes none of that: the
// agent last messaged does not lead alone.
func TestAtMenuFloatsEveryAgentMessagedThatMatchesNewestFirst(t *testing.T) {
	s := roomOf(t, lastOrch, lastMerge, recentDocs, lastAlex)
	base, _ := offersAfter(t, s, "@cg")
	if len(base) != 3 {
		t.Fatalf("@cg offers %v before anyone is messaged, want the three cg agents.\n%s", base, s.dump())
	}
	n := mentions(base)

	// The second and then the third of the baseline: the newest first is n[2] then
	// n[1], the roster's order among them is the opposite, so neither the old one-agent
	// memory nor the roster's order can pass.
	tellAgent(s, "@"+n[1]+" one", "one")
	tellAgent(s, "@"+n[2]+" two", "two")
	tellAgent(s, "@"+lastAlex+" three", "three")

	want := []string{"@" + n[2], "@" + n[1], "@" + n[0]}
	if got, cursor := offersAfter(t, s, "@cg"); !slices.Equal(got, want) || cursor != 0 {
		t.Fatalf("@cg offers %v (cursor %d) after messaging %s, %s and %s, want %v with the cursor on the first.\n%s",
			got, cursor, n[1], n[2], lastAlex, want, s.dump())
	}
}

// The same in a team's chat: its leading @ menu floats the agents messaged from the
// chat, newest first, and a message to one the prefix does not match changes none of it.
func TestAtMenuInATeamChatFloatsEveryAgentMessagedThatMatchesNewestFirst(t *testing.T) {
	const cols, rows = 200, 40
	s := teamChatFleet(t, cols, rows)
	base, _ := offersAfter(t, s, "@w")
	// w1, w2 and w3 in the roster's order: the fleet's first agent has a pool name, and
	// one such as wren shares the prefix and stays a row nobody messaged.
	var n []string
	for _, o := range base {
		if slices.Contains([]string{"@w1", "@w2", "@w3"}, o) {
			n = append(n, strings.TrimPrefix(o, "@"))
		}
	}
	if len(n) != 3 {
		t.Fatalf("@w offers %v in the chat before anyone is messaged, want w1, w2 and w3 among them.\n%s", base, s.dump())
	}

	// The manager, which `@w` does not match, by its drawn name.
	all, _ := offersAfter(t, s, "@manager")
	if len(all) == 0 || !strings.HasPrefix(all[0], "@manager-") {
		t.Fatalf("@manager offers %v, want the manager's drawn name.\n%s", all, s.dump())
	}
	manager := strings.TrimPrefix(all[0], "@")

	// n[1] then n[2]: the newest first is the opposite of the roster's order among them.
	chatTell(s, "@"+n[1]+" one", "one")
	chatTell(s, "@"+n[2]+" two", "two")
	chatTell(s, "@"+manager+" three", "three")

	want := slices.Concat([]string{"@" + n[2], "@" + n[1]}, offersLess(offersLess(base, "@"+n[1]), "@"+n[2]))
	if got, cursor := offersAfter(t, s, "@w"); !slices.Equal(got, want) || cursor != 0 {
		t.Fatalf("@w offers %v (cursor %d) in the chat after messaging %s, %s and the manager, want %v with the cursor on the first.\n%s",
			got, cursor, n[1], n[2], want, s.dump())
	}
}
