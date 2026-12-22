package main

import (
	"slices"
	"strings"
	"testing"
)

// --bypass-permissions is a switch, not a value: it takes the word after it for
// nothing, so a name beside it is still a name.
func TestSpawnFlagsTakesBypassPermissionsAsASwitchWhereverItIs(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		rest []string
	}{
		{"after the verb", []string{"new", "--bypass-permissions"}, []string{"new"}},
		{"before the name", []string{"new", "--bypass-permissions", "alex"}, []string{"new", "alex"}},
		{"after the name", []string{"new", "alex", "--bypass-permissions"}, []string{"new", "alex"}},
		{"before the verb", []string{"--bypass-permissions", "new", "alex"}, []string{"new", "alex"}},
		{"beside a valued flag", []string{"new", "--effort", "low", "--bypass-permissions", "alex"}, []string{"new", "alex"}},
		{"given twice", []string{"new", "--bypass-permissions", "--bypass-permissions"}, []string{"new"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rest, opts, err := spawnFlags(tc.args)
			if err != nil {
				t.Fatalf("spawnFlags(%v): %v", tc.args, err)
			}
			if !opts.AllowBypass {
				t.Error("the opt-in was not carried")
			}
			if !slices.Equal(rest, tc.rest) {
				t.Errorf("rest = %v, want %v", rest, tc.rest)
			}
		})
	}
}

func TestSpawnFlagsLeavesBypassOffUnlessAsked(t *testing.T) {
	_, opts, err := spawnFlags([]string{"new", "alex", "--effort", "low"})
	if err != nil {
		t.Fatal(err)
	}
	if opts.AllowBypass {
		t.Error("the opt-in was set by a command that did not give it")
	}
}

// The manager is started by a verb the shared parser also serves, and it can
// never be started able to reach bypass: refused in a sentence, before a socket.
func TestTheManagerVerbRefusesBypassPermissionsWhereverTheFlagIs(t *testing.T) {
	for _, args := range [][]string{
		{"manager", "--bypass-permissions"},
		{"--bypass-permissions", "manager"},
		{"manager", "--effort", "low", "--bypass-permissions"},
	} {
		_, _, err := spawnFlags(args)
		if err == nil {
			t.Fatalf("wake %v was accepted", args)
		}
		if !strings.Contains(err.Error(), "manager") || !strings.Contains(err.Error(), bypassFlag) {
			t.Errorf("the refusal %q does not name the verb and the flag", err)
		}
	}
}

// A verb that starts no session refuses it as it refuses every spawn flag.
func TestAVerbThatStartsNothingRefusesBypassPermissions(t *testing.T) {
	if _, _, err := spawnFlags([]string{"status", "--bypass-permissions"}); err == nil {
		t.Fatal("wake status --bypass-permissions was accepted")
	}
}

func TestTheUsageNamesBypassPermissionsAndWhatItDoesNotDo(t *testing.T) {
	if !strings.Contains(usage, bypassFlag) {
		t.Fatalf("the usage text does not name %s", bypassFlag)
	}
	line := ""
	for _, l := range strings.Split(usage, "\n") {
		if strings.Contains(l, bypassFlag) {
			line = l
		}
	}
	for _, word := range []string{"reach", "auto"} {
		if !strings.Contains(line, word) {
			t.Errorf("the flag's line %q does not say it only makes bypass reachable and the agent still starts in auto (missing %q)", line, word)
		}
	}
}
