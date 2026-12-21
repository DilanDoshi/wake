package main

import (
	"bytes"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/daemon"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// One switch with two inputs: the flag and WAKE_NO_API_KEY. Each alone sets it,
// and with neither it stays off - the case that matters to somebody who set
// neither and must not lose the key their fleet runs on.
func TestNoAPIKeyIsOnByTheFlagAloneOrTheVariableAloneAndOffWithNeither(t *testing.T) {
	for _, tc := range []struct {
		name string
		args []string
		env  string
		rest []string
		on   bool
	}{
		{"flag alone", []string{"new", "--no-api-key"}, "", []string{"new"}, true},
		{"flag anywhere", []string{"--no-api-key", "new", "sydney"}, "", []string{"new", "sydney"}, true},
		{"flag alone, bare wake", []string{"--no-api-key"}, "", []string{}, true},
		{"variable alone", []string{"new"}, "1", []string{"new"}, true},
		{"variable alone, true", nil, "true", []string{}, true},
		{"both", []string{"--no-api-key"}, "1", []string{}, true},
		{"flag over a variable that is off", []string{"--no-api-key"}, "0", []string{}, true},
		{"neither", []string{"new", "sydney"}, "", []string{"new", "sydney"}, false},
		{"variable off", []string{"new"}, "0", []string{"new"}, false},
		{"variable false", nil, "false", []string{}, false},
	} {
		rest, given, err := noAPIKeyFlag(tc.args)
		if err != nil {
			t.Fatalf("%s: noAPIKeyFlag(%q) = %v", tc.name, tc.args, err)
		}
		on, err := noAPIKeyOn(given, tc.env)
		if err != nil || on != tc.on || !slices.Equal(rest, tc.rest) {
			t.Errorf("%s: args %q env %q gave rest %q on %v (%v), want %q on %v", tc.name, tc.args, tc.env, rest, on, err, tc.rest, tc.on)
		}
	}
}

// A value the variable cannot be read as is refused by name, rather than read
// as "off": whoever typed it believes their fleet no longer runs on the key.
func TestNoAPIKeyRefusesWhatItCannotRead(t *testing.T) {
	if _, err := noAPIKeyOn(false, "yes"); err == nil || !strings.Contains(err.Error(), noAPIKeyEnv) {
		t.Errorf("noAPIKeyOn(false, \"yes\") = %v, want a refusal naming %s", err, noAPIKeyEnv)
	}
	if _, _, err := noAPIKeyFlag([]string{"--no-api-key", "--no-api-key"}); err == nil || !strings.Contains(err.Error(), noAPIKeyFlagName) {
		t.Errorf("a twice-given flag = %v, want a refusal naming it", err)
	}
}

// The flag sets how a fleet starts its agents, so it goes with a command that
// starts one: the verbs --max-agents goes with, and fork and import, which start
// a daemon and an agent as `new` does.
func TestNoAPIKeyGoesOnlyWithAVerbThatOpensAFleet(t *testing.T) {
	t.Setenv(daemon.SocketEnv, tempSocket(t))
	t.Setenv(noAPIKeyEnv, "")
	for _, args := range [][]string{
		{"status", "--no-api-key"},
		{"stop", "--no-api-key"},
		{"fleets", "--no-api-key"},
		{"mcp", "--no-api-key"},
	} {
		if err := run(args, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), noAPIKeyFlagName) {
			t.Errorf("run(%q) = %v, want the flag refused", args, err)
		}
	}
}

// The variable is a standing preference, so a verb that opens no fleet is not
// refused for it: it simply has nothing to apply it to.
func TestTheVariableDoesNotRefuseAVerbThatOpensNoFleet(t *testing.T) {
	t.Setenv(daemon.SocketEnv, tempSocket(t))
	t.Setenv(noAPIKeyEnv, "1")
	if err := run([]string{"fleets"}, &bytes.Buffer{}); err != nil && strings.Contains(err.Error(), noAPIKeyEnv) {
		t.Errorf("wake fleets was refused over %s: %v", noAPIKeyEnv, err)
	}
}

// run sets the switch afresh from this invocation's two inputs.
func TestRunTakesNoAPIKeyFromEitherInput(t *testing.T) {
	t.Setenv(daemon.SocketEnv, tempSocket(t))
	t.Cleanup(func() { fleetNoAPIKey = false })

	t.Setenv(noAPIKeyEnv, "")
	_ = run([]string{"attach", "nobody", "--no-api-key"}, &bytes.Buffer{})
	if !fleetNoAPIKey {
		t.Error("the flag alone did not set it")
	}
	_ = run([]string{"attach", "nobody"}, &bytes.Buffer{})
	if fleetNoAPIKey {
		t.Error("a run with neither input kept the last one's setting")
	}
	t.Setenv(noAPIKeyEnv, "1")
	_ = run([]string{"attach", "nobody"}, &bytes.Buffer{})
	if !fleetNoAPIKey {
		t.Error("the variable alone did not set it")
	}
}

// connect hands the daemon the switch on the verb's own connection, once, and
// says so.
func TestConnectTellsTheDaemonToStripTheKey(t *testing.T) {
	d := startRealDaemon(t)
	notice.Reset()
	t.Cleanup(notice.Reset)
	fleetNoAPIKey = true
	t.Cleanup(func() { fleetNoAPIKey = false })
	conn, _, err := connect(d.socket, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = conn.Close() }()
	if fleetNoAPIKey {
		t.Error("the switch was not spent by the connect that sent it")
	}
	var st rpc.Status
	for range 50 {
		if st, err = daemon.Status(d.socket); err == nil && st.NoAPIKey {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err != nil || !st.NoAPIKey {
		t.Errorf("after --no-api-key the fleet does not say so: %+v (%v)", st.NoAPIKey, err)
	}
	if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, "ANTHROPIC_API_KEY") || !strings.Contains(n.Text, "claude.ai login") {
		t.Errorf("the room was not told what the switch does: %q", n.Text)
	}
}

// Without it the daemon keeps what it was given: nothing sent, nothing said.
func TestConnectWithoutTheSwitchLeavesTheFleetAsItWas(t *testing.T) {
	d := startRealDaemon(t)
	conn, _, err := connect(d.socket, &bytes.Buffer{})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	defer func() { _ = conn.Close() }()
	st, err := daemon.Status(d.socket)
	if err != nil || st.NoAPIKey {
		t.Errorf("a plain connect left NoAPIKey = %v (%v)", st.NoAPIKey, err)
	}
}

func TestStatusSaysWhenTheFleetIgnoresTheEnvironmentCredentials(t *testing.T) {
	on := formatStatus(rpc.Status{Running: true, MaxAgents: 50, NoAPIKey: true}, "")
	if !strings.Contains(on, "ANTHROPIC_API_KEY") || !strings.Contains(on, noAPIKeyFlagName) {
		t.Errorf("status does not say the fleet ignores the key:\n%s", on)
	}
	off := formatStatus(rpc.Status{Running: true, MaxAgents: 50}, "")
	if strings.Contains(off, noAPIKeyFlagName) {
		t.Errorf("status mentions %s for a fleet that does not use it:\n%s", noAPIKeyFlagName, off)
	}
}

// A mistyped variable stops a verb it would apply to and no other: `wake stop`
// must still stop a fleet for somebody who wrote WAKE_NO_API_KEY=yes.
func TestAMistypedVariableOnlyStopsTheVerbsItAppliesTo(t *testing.T) {
	t.Setenv(daemon.SocketEnv, tempSocket(t))
	t.Setenv(noAPIKeyEnv, "yes")
	if err := run([]string{"attach", "nobody"}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), noAPIKeyEnv) {
		t.Errorf("attach with a mistyped variable = %v, want the variable named", err)
	}
	if err := run([]string{"stop"}, &bytes.Buffer{}); err != nil && strings.Contains(err.Error(), noAPIKeyEnv) {
		t.Errorf("wake stop was refused over %s: %v", noAPIKeyEnv, err)
	}
}

// Where the switch applies is decided past any spawn flags, so a flag before the
// verb does not hide it: `wake --effort max new` is `new`.
func TestTheSwitchIsDecidedByTheVerbPastSpawnFlags(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"new", "sydney"}, true},
		{[]string{"--effort", "max", "new", "sydney"}, true},
		{[]string{"new", "--effort", "max", "sydney"}, true},
		{[]string{"--model", "opus", "manager"}, true},
		{[]string{"fork", "sydney"}, true},
		{[]string{"import", "abcd"}, true},
		{[]string{"attach", "sydney"}, true},
		{[]string{"status"}, false},
		{[]string{"stop"}, false},
		{[]string{"--effort", "max", "status"}, false}, // refused on its own account, not read as a verb it is not
	} {
		if got := noAPIKeyApplies(tc.args); got != tc.want {
			t.Errorf("noAPIKeyApplies(%q) = %v, want %v", tc.args, got, tc.want)
		}
	}
}

// fork and import start a daemon and an agent as new does, and the standing
// variable is the only way to tell them: an operator who quit the fleet and runs
// `wake fork x` against it must not find the forked agent on the key.
func TestTheSwitchReachesForkAndImportFromEitherInput(t *testing.T) {
	t.Setenv(daemon.SocketEnv, tempSocket(t))
	t.Cleanup(func() { fleetNoAPIKey = false })
	for _, verb := range []string{cmdFork, cmdImport} {
		t.Setenv(noAPIKeyEnv, "1")
		fleetNoAPIKey = false
		_ = run([]string{verb, "nobody"}, &bytes.Buffer{})
		if !fleetNoAPIKey {
			t.Errorf("wake %s: the variable did not set the switch", verb)
		}
		t.Setenv(noAPIKeyEnv, "")
		fleetNoAPIKey = false
		_ = run([]string{verb, "nobody", noAPIKeyFlagName}, &bytes.Buffer{})
		if !fleetNoAPIKey {
			t.Errorf("wake %s: the flag did not set the switch", verb)
		}
	}
}
