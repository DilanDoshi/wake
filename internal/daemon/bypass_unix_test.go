//go:build unix

package daemon

// The bypass opt-in, from the spawn frame to the argv, through a park and out
// of every way a session is brought back.
//
// The opt-in is per agent and only makes bypassPermissions reachable: the agent
// still starts in auto. Asserted on the argv a real process was started with,
// and through parked.json, which is what a successor daemon reads.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	allowFlag     = "--allow-dangerously-skip-permissions"
	startsInAuto  = "--permission-mode " + core.PermissionModeAuto
	dangerousOnly = " --dangerously-skip-permissions"
)

func spawnOptedIn(c *testClient, id, name, dir string) {
	c.t.Helper()
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: id, Text: name, Dir: dir, AllowBypass: true})
	c.pollState(id, rpc.StateIdle)
}

func requireAllowedAndStartedInAuto(t *testing.T, argv, what string) {
	t.Helper()
	if !strings.Contains(argv, allowFlag) {
		t.Errorf("%s was started as\n  %s\nwithout %s", what, argv, allowFlag)
	}
	if !strings.Contains(argv, startsInAuto) {
		t.Errorf("%s was started as\n  %s\nand does not start in auto", what, argv)
	}
	if strings.Contains(argv+" ", dangerousOnly+" ") {
		t.Errorf("%s was started as\n  %s\nwith the flag that starts a session in bypass", what, argv)
	}
}

func requireNotAllowed(t *testing.T, argv, what string) {
	t.Helper()
	if strings.Contains(argv, "dangerously-skip-permissions") {
		t.Errorf("%s was started as\n  %s\nand carries a bypass flag it was never opted in to", what, argv)
	}
	if strings.Contains(argv, "--permission-mode "+core.PermissionModeBypass) {
		t.Errorf("%s was started as\n  %s\nin bypass", what, argv)
	}
}

func bookedBypass(t *testing.T, d *testDaemon, id string) bool {
	t.Helper()
	for _, rec := range newParkBook(parkBookPath(d.socket)).records() {
		if rec.ID == id {
			return rec.AllowBypass
		}
	}
	t.Fatalf("no park book row for %s", id)
	return false
}

func TestASpawnThatOptsInIsAllowedBypassAndStartsInAutoAndOthersAreNot(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	d := startDaemon(t)
	c := attach(t, d.socket)

	spawnOptedIn(c, idAlpha, "alex", t.TempDir())
	requireAllowedAndStartedInAuto(t, managerArgv(c, idAlpha), "an opted-in agent")

	spawnFor(c, idBeta, "blake", t.TempDir())
	requireNotAllowed(t, managerArgv(c, idBeta), "an ordinary agent")

	st := c.status()
	if !sessionRow(st, idAlpha).BypassAvailable {
		t.Error("the report does not say the opted-in agent can reach bypass")
	}
	if sessionRow(st, idBeta).BypassAvailable {
		t.Error("the report says an agent that did not opt in can reach bypass")
	}
}

// The opt-in is a property of the process, and a wake builds a new process: one
// that did not carry it would make ⌃C the way out of the choice, and one that
// invented it would make a park the way in.
func TestTheOptInSurvivesAParkAndAWakeButIsNeverInvented(t *testing.T) {
	for _, tc := range []struct {
		name  string
		optIn bool
	}{{"opted in", true}, {"not opted in", false}} {
		t.Run(tc.name, func(t *testing.T) {
			fakeClaudeOnPath(t, "argv")
			d := startDaemon(t)
			c := attach(t, d.socket)

			c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: idAlpha, Text: "alex", Dir: t.TempDir(), AllowBypass: tc.optIn})
			c.pollState(idAlpha, rpc.StateIdle)
			managerArgv(c, idAlpha)
			c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idAlpha})
			c.awaitState(idAlpha, rpc.StateParked)

			if got := bookedBypass(t, d, idAlpha); got != tc.optIn {
				t.Errorf("the park book says opt-in = %v, want %v", got, tc.optIn)
			}
			if got := wakeOutcome(c, idAlpha); !got.woke {
				t.Fatalf("the parked session was not woken: %s", got.why)
			}
			woken := managerArgv(c, idAlpha)
			if tc.optIn {
				requireAllowedAndStartedInAuto(t, woken, "the woken agent")
			} else {
				requireNotAllowed(t, woken, "the woken agent")
			}
			if got := sessionRow(c.status(), idAlpha).BypassAvailable; got != tc.optIn {
				t.Errorf("the woken agent reports BypassAvailable = %v, want %v", got, tc.optIn)
			}
		})
	}
}

// The park book is how a successor daemon learns what to start. A row written
// by this build's own park and a row a hand edited both reach the same door.
func TestTheOptInComesBackFromAParkBookAfterARestart(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	socket := tempSocket(t)
	writeParkBook(t, socket, []parkedRecord{
		{ID: idAlpha, Name: "alex", Dir: t.TempDir(), AllowBypass: true},
		{ID: idBeta, Name: "blake", Dir: t.TempDir()},
	})
	d := startDaemonOn(t, socket)
	c := attach(t, d.socket)

	if got := wakeOutcome(c, idAlpha); !got.woke {
		t.Fatalf("the booked session was not woken: %s", got.why)
	}
	requireAllowedAndStartedInAuto(t, managerArgv(c, idAlpha), "the opted-in agent woken from the book")
	if got := wakeOutcome(c, idBeta); !got.woke {
		t.Fatalf("the booked session was not woken: %s", got.why)
	}
	requireNotAllowed(t, managerArgv(c, idBeta), "the agent woken from the book that never opted in")
}

// A fork is a new agent with no flag to choose with, and an import is a hand
// started claude: neither inherits what the operator chose for another process.
func TestAForkOfAnOptedInAgentIsNotOptedIn(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	plantTranscript(t, idAlpha) // a fork needs the parent's first turn on disk (forkturn.go); the fake claude writes none
	d := startDaemon(t)
	c := attach(t, d.socket)

	spawnOptedIn(c, idAlpha, "alex", t.TempDir())
	managerArgv(c, idAlpha)
	forkOf(c, idAlpha, idGamma, "")
	forked := c.awaitEvent(idGamma, "--resume "+idAlpha+" --fork-session --session-id "+idGamma).Event.Text
	requireNotAllowed(t, forked, "a fork of an opted-in agent")
	if sessionRow(c.status(), idGamma).BypassAvailable {
		t.Error("a fork of an opted-in agent reports that it can reach bypass")
	}
}

// The manager is the one session with tools on the fleet. It can never be
// started able to reach bypass, whoever asks and however the row got there.
func TestTheManagerCanNeverBeStartedAbleToReachBypass(t *testing.T) {
	t.Run("a spawn frame that asks for it is refused", func(t *testing.T) {
		fakeClaudeOnPath(t, "argv")
		d := startDaemon(t)
		c := attach(t, d.socket)

		c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: idAlpha, Role: rpc.RoleManager, Dir: t.TempDir(), AllowBypass: true})
		if why := awaitRefusal(c, idAlpha); !strings.Contains(why, "manager") {
			t.Errorf("the refusal reads %q, want it to say the manager cannot be started with it", why)
		}
		if sessionRow(c.status(), idAlpha).State != "" {
			t.Error("a manager was started on a frame that asked for bypass")
		}
	})

	t.Run("a hand-edited park row does not give it one", func(t *testing.T) {
		fakeClaudeOnPath(t, "argv")
		socket := tempSocket(t)
		writeParkBook(t, socket, []parkedRecord{{ID: idAlpha, Name: core.ManagerName, Dir: t.TempDir(), AllowBypass: true}})
		d := startDaemonOn(t, socket)
		c := attach(t, d.socket)

		if got := wakeOutcome(c, idAlpha); !got.woke {
			t.Fatalf("the booked manager was not woken: %s", got.why)
		}
		requireNotAllowed(t, managerArgv(c, idAlpha), "the manager woken from an edited row")
		if sessionRow(c.status(), idAlpha).BypassAvailable {
			t.Error("the manager reports that it can reach bypass")
		}
	})

	t.Run("a row rebuilt from an edited record holds none", func(t *testing.T) {
		rec := parkedRecord{ID: idAlpha, Name: core.ManagerName, Dir: t.TempDir(), AllowBypass: true}
		if parkedAgent(rec, core.ManagerName, true).currentBypass() {
			t.Error("a parked manager rebuilt from a record naming the opt-in holds it")
		}
		ordinary := parkedRecord{ID: idBeta, Name: "alex", Dir: t.TempDir(), AllowBypass: true}
		if !parkedAgent(ordinary, "alex", true).currentBypass() {
			t.Error("a parked ordinary agent rebuilt from a record naming the opt-in lost it")
		}
	})

	t.Run("a park never writes it", func(t *testing.T) {
		a := newAgent(idAlpha, core.ManagerName, "", t.TempDir(), "", core.NewSession(core.Config{SessionID: idAlpha}), func() {})
		a.allowBypass = true
		if recordFor(a).AllowBypass {
			t.Error("the manager's park record carries the opt-in")
		}
	})
}

// launch is the last door before the argv, so a Config that reaches it with the
// manager's name and the opt-in is refused whichever path built it.
func TestLaunchRefusesTheManagerWithTheOptIn(t *testing.T) {
	s := newServer(tempSocket(t))
	if why := s.launchRefusal(core.Config{SessionID: idAlpha, Name: core.ManagerName, Dir: t.TempDir(), AllowBypass: true}); why == "" {
		t.Error("launchRefusal admits the manager with the bypass opt-in")
	}
	if why := s.launchRefusal(core.Config{SessionID: idAlpha, Name: "alex", Dir: t.TempDir(), AllowBypass: true}); why != "" {
		t.Errorf("launchRefusal refuses an ordinary agent's opt-in: %s", why)
	}
}

// The daemon is the last door before claude, so a request for bypass on an agent
// that was not opted in stops here with a sentence naming the flag, rather than
// reaching claude to be refused in claude's words about a flag Wake never offers.
func TestAModeFrameForBypassReachesOnlyAnAgentThatOptedIn(t *testing.T) {
	fakeClaudeOnPath(t, "mode")
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: idAlpha, Text: "alex", Dir: t.TempDir(), AllowBypass: true})
	c.awaitEvent(idAlpha, "ready")
	spawnFor(c, idBeta, "blake", t.TempDir())
	c.awaitEvent(idBeta, "ready")

	c.send(rpc.Frame{Kind: rpc.FrameMode, SessionID: idBeta, Mode: core.PermissionModeBypass})
	if why := awaitRefusal(c, idBeta); !strings.Contains(why, "--bypass-permissions") {
		t.Errorf("the refusal reads %q, want it to name the opt-in that was not given", why)
	}

	c.send(rpc.Frame{Kind: rpc.FrameMode, SessionID: idAlpha, Mode: core.PermissionModeBypass})
	receipt := c.await("the opted-in agent's receipt", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameEvent && f.SessionID == idAlpha && f.Event != nil && f.Event.Kind == core.KindControlReceipt
	})
	if receipt.Event.PermissionMode != core.PermissionModeBypass {
		t.Errorf("the receipt names %q, want the mode the opted-in agent was moved to", receipt.Event.PermissionMode)
	}
}

// A window that attaches late, or reattaches after a gap, has no belief about
// what mode an agent is in, and claude reports it only on a receipt and on each
// turn's init. The daemon saw both, so it says what it last saw on the report:
// otherwise a bar and a marker that are only ever one window's memory read `auto`
// for an agent that is still in bypass.
func TestTheReportCarriesTheModeTheDaemonLastSawAndNothingForAParkedAgent(t *testing.T) {
	fakeClaudeOnPath(t, "mode")
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: idAlpha, Text: "alex", Dir: t.TempDir(), AllowBypass: true})
	c.awaitEvent(idAlpha, "ready")
	c.send(rpc.Frame{Kind: rpc.FrameMode, SessionID: idAlpha, Mode: core.PermissionModeBypass})
	c.await("the receipt", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameEvent && f.Event != nil && f.Event.Kind == core.KindControlReceipt
	})

	late := attach(t, d.socket)
	if got := sessionRow(late.status(), idAlpha).PermissionMode; got != core.PermissionModeBypass {
		t.Errorf("a client that attached after the receipt is told the mode is %q, want bypass", got)
	}

	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idAlpha})
	c.awaitState(idAlpha, rpc.StateParked)
	if got := sessionRow(late.status(), idAlpha).PermissionMode; got != "" {
		t.Errorf("a parked agent is reported in mode %q: it has no process, and the woken one starts in auto", got)
	}
}

// The refusal of the manager's opt-in costs nothing: a spawn frame is refused
// before a name is claimed, a directory made or a worktree added, as every
// configuration refusal is (spawnconfig.go).
func TestAManagerSpawnThatAsksForBypassCostsNoWorktree(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	d := startDaemon(t)
	c := attach(t, d.socket)
	repo := tempRepo(t)

	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: idAlpha, Role: rpc.RoleManager, Dir: repo, Worktree: "wt", AllowBypass: true})
	if why := awaitRefusal(c, idAlpha); !strings.Contains(why, "manager") {
		t.Errorf("the refusal reads %q, want it to say the manager cannot be started with it", why)
	}
	if _, err := os.Stat(filepath.Join(repo, ".wake", "worktrees", "wt")); err == nil {
		t.Error("a worktree was made for a manager spawn that was refused")
	}
}

// Nothing starts a session in bypass: the start mode is a spawn constant on
// every path, and the launch door refuses any other that would reach it.
func TestLaunchRefusesAStartInBypassWhateverBuiltTheConfig(t *testing.T) {
	s := newServer(tempSocket(t))
	for _, optedIn := range []bool{false, true} {
		cfg := core.Config{SessionID: idAlpha, Name: "alex", Dir: t.TempDir(), PermissionMode: core.PermissionModeBypass, AllowBypass: optedIn}
		if why := s.launchRefusal(cfg); why == "" {
			t.Errorf("launchRefusal admits a session that starts in bypass (opted in: %v)", optedIn)
		}
	}
	if why := s.launchRefusal(core.Config{SessionID: idAlpha, Name: "alex", Dir: t.TempDir(), PermissionMode: spawnPermissionMode, AllowBypass: true}); why != "" {
		t.Errorf("launchRefusal refuses the start mode every agent has: %s", why)
	}
}

// A fork frame that asks for the opt-in is not a spawn: the daemon reads none off
// it, and the fork starts in the spawn mode like every other agent.
func TestAForkWhoseFrameAsksForTheOptInStartsInAutoWithNone(t *testing.T) {
	fakeClaudeOnPath(t, "argv")
	plantTranscript(t, idAlpha) // a fork needs the parent's first turn on disk (forkturn.go); the fake claude writes none
	d := startDaemon(t)
	c := attach(t, d.socket)

	spawnOptedIn(c, idAlpha, "alex", t.TempDir())
	managerArgv(c, idAlpha)
	c.send(rpc.Frame{Kind: rpc.FrameFork, SessionID: idGamma, ParentID: idAlpha, AllowBypass: true})
	forked := c.awaitEvent(idGamma, "--resume "+idAlpha+" --fork-session --session-id "+idGamma).Event.Text
	requireNotAllowed(t, forked, "a fork whose frame asked for the opt-in")
	if !strings.Contains(forked, startsInAuto) {
		t.Errorf("the fork was started as\n  %s\nand does not start in auto", forked)
	}
}

// Where a core.Config gets its opt-in and its start mode, read off the source of
// every non-test file here, because a fork, a resume and an import each build one
// by hand and a line added to any of them would carry what it must not.
func TestOnlyTheCarryingPathsSetTheOptInAndEveryStartModeIsTheSpawnConstant(t *testing.T) {
	carries := map[string]map[string]bool{
		"park.go":        {"a.currentBypass()": true, "bookBypass(rec)": true},
		"spawnconfig.go": {"f.AllowBypass": true},
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	checked, modes := 0, 0
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		fset := token.NewFileSet()
		parsed, err := parser.ParseFile(fset, file, src, 0)
		if err != nil {
			t.Fatal(err)
		}
		text := func(e ast.Expr) string {
			return string(src[fset.Position(e.Pos()).Offset:fset.Position(e.End()).Offset])
		}
		ast.Inspect(parsed, func(n ast.Node) bool {
			kv, ok := n.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			key, ok := kv.Key.(*ast.Ident)
			if !ok {
				return true
			}
			switch key.Name {
			case "AllowBypass":
				checked++
				if !carries[file][text(kv.Value)] {
					t.Errorf("%s sets a Config's AllowBypass from %s: only a spawn frame, a live wake and a book wake carry the opt-in", file, text(kv.Value))
				}
			case "PermissionMode":
				modes++
				if v := text(kv.Value); v != "spawnPermissionMode" {
					t.Errorf("%s starts a session in %s: every start mode is spawnPermissionMode", file, v)
				}
			}
			return true
		})
	}
	if checked < 3 || modes < 4 {
		t.Fatalf("the scan found %d opt-in sites and %d start modes: it is broken or the paths moved", checked, modes)
	}
}
