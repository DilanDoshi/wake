package main

// The lines that send the operator back to a fleet name it as it is now: a bare
// `wake` starts a new fleet and a bare verb reaches the unnamed one, so only a
// socket set by hand, which names no fleet, is reached bare.

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/daemon"
	"github.com/DilanDoshi/wake/internal/rpc"
	"github.com/DilanDoshi/wake/internal/testtmp"
	"github.com/DilanDoshi/wake/internal/ui"
)

// fleetLines is what each line says for a named fleet, the unnamed one and a
// socket set by hand.
var fleetLines = []struct{ fleet, reopen, status, stop string }{
	{"dev", "wake --fleet dev", "wake status --fleet dev", "wake stop --fleet dev"},
	{"default", "wake --fleet default", "wake status --fleet default", "wake stop --fleet default"},
	{"", "wake", "wake status", "wake stop"},
}

// fleetsHome is a scratch HOME holding a fleet called to, renamed from from when
// they differ, and returns the socket a window opened under from holds.
func fleetsHome(t *testing.T, from, to string) string {
	t.Helper()
	home, err := testtmp.New(testtmp.Home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(home) })
	t.Setenv("HOME", home)
	fleets := filepath.Join(home, ".wake", "fleets")
	if err := os.MkdirAll(filepath.Join(fleets, to), 0o700); err != nil {
		t.Fatal(err)
	}
	if from != to {
		if err := os.Symlink(to, filepath.Join(fleets, from)); err != nil {
			t.Fatal(err)
		}
	}
	return filepath.Join(fleets, from, "daemon.sock")
}

func TestCtrlQsLineNamesTheFleet(t *testing.T) {
	for _, tc := range fleetLines {
		confirmed := parkAllLine(2, 0, tc.fleet, ui.QueueAtQuit{}, nil)
		if want := "`" + tc.reopen + "` reopens main chat"; !strings.Contains(confirmed, want) {
			t.Errorf("on fleet %q a confirmed ⌃Q printed %q, want %q", tc.fleet, confirmed, want)
		}
		failed := parkAllLine(2, 0, tc.fleet, ui.QueueAtQuit{}, errTest)
		for _, want := range []string{"`" + tc.status + "` says what is still running", "`" + tc.reopen + "` reopens main chat"} {
			if !strings.Contains(failed, want) {
				t.Errorf("on fleet %q an unconfirmed ⌃Q printed %q, want %q", tc.fleet, failed, want)
			}
		}
	}
}

// ⌃O names the way back as well as the way to look and the way to end it, and
// the end names this fleet: a bare `wake stop` ends the unnamed one.
func TestTheDetachLineNamesTheWayBackToTheFleet(t *testing.T) {
	for _, tc := range fleetLines {
		running := detachLine(rpc.Status{Running: true, Fleet: tc.fleet, Sessions: []rpc.SessionStatus{{ID: "a", State: rpc.StateIdle}}}, nil)
		if want := tc.reopen + " · " + tc.status + " · " + tc.stop; !strings.HasSuffix(running, want) {
			t.Errorf("on fleet %q ⌃O printed %q, want it to end %q", tc.fleet, running, want)
		}
		if none := detachLine(rpc.Status{Running: true, Fleet: tc.fleet}, nil); !strings.HasSuffix(none, "    "+tc.reopen+" · "+tc.status+" · "+tc.stop) {
			t.Errorf("on fleet %q ⌃O with nothing running printed %q", tc.fleet, none)
		}
		orphans := detachLine(rpc.Status{Fleet: tc.fleet, Sessions: []rpc.SessionStatus{{ID: "a", State: rpc.StateOrphaned}}}, nil)
		if !strings.HasSuffix(orphans, "    "+tc.status) {
			t.Errorf("on fleet %q a crashed daemon's line is %q, want it to end %q", tc.fleet, orphans, tc.status)
		}
	}
}

func TestTheEmergencyLineNamesTheFleet(t *testing.T) {
	for _, tc := range fleetLines {
		want := "`" + tc.reopen + "` reopens main chat, `" + tc.status + "` says what is there"
		if got := emergencyLine(tc.fleet); !strings.Contains(got, want) {
			t.Errorf("on fleet %q ⌃C⌃C printed %q, want %q", tc.fleet, got, want)
		}
	}
}

// ⌃Q's line names the fleet the last report named - after a /wake-name, the new
// name - over the socket's: the daemon drops a rename's old names as it exits,
// and the socket then names the old one. ⌃Q's path never dials, so no daemon.
func TestCtrlQsLineNamesTheFleetTheLastReportNamed(t *testing.T) {
	socket := fleetsHome(t, "atlas", "atlas")
	seed := twoLiveAgents()
	seed.Fleet = "dev"
	got := leavingLine(ctrlQTwice(ui.NewRoomApp(nil, ui.Stream{}, &seed)), socket)
	if !strings.Contains(got, "`wake --fleet dev` reopens main chat") {
		t.Errorf("after ⌃Q on fleet dev, opened as atlas, `wake` printed %q", got)
	}
}

// A report that named no fleet - a daemon from before reports did - leaves the
// name to the socket, through the link a rename left.
func TestCtrlQsLineFallsBackToTheSocketsFleet(t *testing.T) {
	socket := fleetsHome(t, "atlas", "dev")
	got := leavingLine(ctrlQTwice(ui.NewRoomApp(nil, ui.Stream{}, statusOf(twoLiveAgents()))), socket)
	if !strings.Contains(got, "`wake --fleet dev` reopens main chat") {
		t.Errorf("after ⌃Q on a socket under atlas, renamed dev, `wake` printed %q", got)
	}
}

// A daemon from before reports named the fleet leaves the name to the socket.
func TestLeavingAnOlderDaemonNamesTheSocketsFleet(t *testing.T) {
	d := listenAs(t, &fakeDaemon{socket: fleetsHome(t, "dev", "dev"), status: twoLiveAgents()})
	if got := leavingLine(ui.NewRoomApp(nil, ui.Stream{}, nil), d.socket); !strings.HasSuffix(got, "wake stop --fleet dev") {
		t.Errorf("⌃O on fleet dev, whose daemon names no fleet, printed %q", got)
	}
}

func TestLeavingWithoutCtrlQNamesTheFleetTheDaemonReports(t *testing.T) {
	st := twoLiveAgents()
	st.Fleet = "dev"
	d := startFakeDaemon(t, 0, st)
	if got := leavingLine(ui.NewRoomApp(nil, ui.Stream{}, nil), d.socket); !strings.HasSuffix(got, "wake stop --fleet dev") {
		t.Errorf("⌃O on fleet dev printed %q", got)
	}
}

// ctrlQTwice arms and confirms ⌃Q, as the operator does.
func ctrlQTwice(a ui.App) tea.Model {
	armed, _ := a.Update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	m, _ := armed.Update(tea.KeyMsg{Type: tea.KeyCtrlQ})
	return m
}

// ⌃C⌃C asks the App nothing - its loop is what stopped - so the name is read off
// the socket when it fires, through the link the running daemon keeps.
func TestTheEmergencyExitNamesTheFleetARenameMoved(t *testing.T) {
	socket := fleetsHome(t, "atlas", "dev")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	read := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(r)
		read <- string(b)
	}()
	k := newKillSwitch(os.Stdin, w, nil, nil, nil)
	k.socket = socket
	k.restoreTerminal()
	_ = w.Close()
	if got := <-read; !strings.Contains(got, emergencyLine("dev")) {
		t.Errorf("⌃C⌃C under atlas, renamed dev, wrote %q, want %q", got, emergencyLine("dev"))
	}
}

// After a rename and the daemon's exit the link is gone and the socket names the
// old fleet; the name the window was last told is the one ⌃C⌃C prints.
func TestTheEmergencyExitNamesTheFleetTheWindowWasLastTold(t *testing.T) {
	socket := fleetsHome(t, "atlas", "atlas")
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	read := make(chan string, 1)
	go func() {
		b, _ := io.ReadAll(r)
		read <- string(b)
	}()
	k := newKillSwitch(os.Stdin, w, nil, nil, nil)
	k.socket = socket
	k.fleetNamed("dev")
	k.restoreTerminal()
	_ = w.Close()
	if got := <-read; !strings.Contains(got, emergencyLine("dev")) {
		t.Errorf("⌃C⌃C on a window told dev, opened as atlas, wrote %q, want %q", got, emergencyLine("dev"))
	}
}

func TestStatusNamesTheFleetADaemonWouldReap(t *testing.T) {
	got := formatStatus(rpc.Status{Fleet: "dev", Sessions: []rpc.SessionStatus{{ID: idAlpha, State: rpc.StateOrphaned}}}, "")
	if !strings.Contains(got, "Starting a daemon with `wake --fleet dev` reaps") {
		t.Errorf("`wake status` on fleet dev printed %q", got)
	}
}

func TestStopNamesTheFleetInEveryWayOnward(t *testing.T) {
	for _, st := range []rpc.Status{
		{Running: true, Fleet: "dev"},
		{Fleet: "dev", Sessions: []rpc.SessionStatus{{ID: idAlpha, State: rpc.StateOrphaned}}},
		{Fleet: "dev", ProbeIncomplete: true},
	} {
		if _, err := stoppedOutcome(st, nil, true); err == nil || !strings.Contains(err.Error(), "check `wake status --fleet dev`") {
			t.Errorf("a stop of fleet dev that ended with %+v failed with %v", st, err)
		}
	}
	for _, tc := range []struct {
		name string
		st   rpc.Status
		want string
	}{
		{"parked", rpc.Status{Fleet: "default", Sessions: []rpc.SessionStatus{{ID: idAlpha, State: rpc.StateParked}}},
			"`wake --fleet default` starts a daemon that holds them again, and `wake stop --fleet default` run while that daemon is up forgets them"},
		{"orphans", rpc.Status{Fleet: "dev", Sessions: []rpc.SessionStatus{{ID: idAlpha, State: rpc.StateOrphaned}}},
			"Starting a daemon with `wake --fleet dev` reaps"},
		{"a short sweep", rpc.Status{Fleet: "dev", ProbeIncomplete: true}, "Check `wake status --fleet dev`"},
	} {
		var out bytes.Buffer
		_ = reportNothingToStop(tc.st, tempSocket(t), &out)
		if !strings.Contains(out.String(), tc.want) {
			t.Errorf("`wake stop` with no daemon and %s printed %q, want %q", tc.name, out.String(), tc.want)
		}
	}
	frames, errs := make(chan rpc.Frame), make(chan error, 1)
	close(frames)
	errs <- os.ErrDeadlineExceeded
	if err := waitForTheDaemonToLetGo(frames, errs, "dev"); err == nil || !strings.Contains(err.Error(), "check `wake status --fleet dev`") {
		t.Errorf("a daemon that did not let go of fleet dev failed with %v", err)
	}
}

func TestAttachNamesTheFleetItCannotOpen(t *testing.T) {
	d := startFakeDaemon(t, 0, rpc.Status{Running: true, Fleet: "dev", Sessions: []rpc.SessionStatus{
		{ID: idAlpha, Name: "marco", State: rpc.StateParked},
		{ID: idBeta, Name: "sydney", State: rpc.StateOrphaned},
	}})
	for who, want := range map[string]string{
		"marco":  "run `wake --fleet dev` and type `/resume marco` to bring this conversation back, or `wake fork marco --fleet dev`",
		"sydney": "check `wake status --fleet dev`",
	} {
		if _, _, err := liveSession(d.socket, who); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("`wake attach %s` on fleet dev failed with %v, want %q", who, err, want)
		}
	}
}

func TestTheManagerLineNamesTheFleet(t *testing.T) {
	withScriptedAgent(t, "")
	socket := fleetsHome(t, "dev", "dev")
	d := startRealDaemonAt(t, socket)

	var out bytes.Buffer
	if err := startManager(d.socket, spawnOpts{}, &out); err != nil {
		t.Fatalf("`wake manager` on fleet dev was refused: %v", err)
	}
	if !strings.Contains(out.String(), "`wake --fleet dev` opens main chat") {
		t.Errorf("`wake manager` on fleet dev said %q", out.String())
	}
}

// Since bare `wake` started making fleets, the unnamed one is reached by its word.
func TestFleetsNamesTheWordForTheUnnamedFleet(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	var out bytes.Buffer
	if err := printFleets(&out); err != nil {
		t.Fatalf("printFleets: %v", err)
	}
	if got := out.String(); !strings.Contains(got, "`wake --fleet default` is the unnamed fleet") || strings.Contains(got, "a bare `wake` is the unnamed fleet") {
		t.Errorf("an empty listing said %q", got)
	}
}

// BUG-70: HOME=h is the working directory's h, so a fleet under it keeps its
// name instead of reading as a socket set by hand.
func TestAFleetUnderARelativeHomeKeepsItsName(t *testing.T) {
	dir, err := testtmp.New(testtmp.Home)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	t.Chdir(dir)
	t.Setenv("HOME", "h")
	t.Setenv("WAKE_SOCKET", "")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}

	// Fatal before FleetSocketPath, which would make the fleet wherever the root is.
	if root, err := daemon.StateRoot(); err != nil || root != filepath.Join(wd, "h", ".wake") {
		t.Fatalf("StateRoot under HOME=h is %q (%v), want %q", root, err, filepath.Join(wd, "h", ".wake"))
	}
	sock, err := daemon.FleetSocketPath("dev")
	if err != nil {
		t.Fatalf("FleetSocketPath(dev): %v", err)
	}
	if got := daemon.FleetName(sock); got != "dev" {
		t.Errorf("the fleet at %q is called %q under HOME=h, want dev", sock, got)
	}
}
