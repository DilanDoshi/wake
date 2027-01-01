// The fake agent, and the fake `wake daemon`.
//
// These tests drive the real thing end to end: a real daemon on a real unix
// socket, a real client speaking rpc, and real `claude` processes - except
// that `claude` is this test binary wearing a symlink. Nothing here ever
// invokes a live model; a live model is slow, nondeterministic and billed per
// CI run.
//
// The mechanism is the standard Go helper-process pattern, one turn further
// than core's: core substitutes its execCommand seam, but the daemon calls
// core.NewSession and has no seam to substitute. So the test puts a directory
// on PATH containing a symlink named `claude` pointing at the test binary, and
// TestMain below intercepts the re-entry before the testing package parses a
// single flag. What the daemon spawns is a genuine process, with a genuine
// stdout pipe, a genuine process group and a genuine exit - which is the only
// way to test a wedged agent, a stdout an orphan holds open, or a reaper.
//
// That makes this file a place in the package allowed to name Claude's JSON,
// for the same narrow reason core's session_test.go is: something has to speak
// the wire to prove the daemon never has to.
//
// It is no longer the only one. faketool_test.go holds the permission fake with
// a consequence, split off by subject when this file left the project's 200-400
// band - deliberately at that point rather than after the 800 hard max, which
// is the mistake decisions.md records the airlock making. The set is those two,
// and nothing else in internal/daemon may name the wire.

package daemon

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/testtmp"
)

// The markers that turn this binary into something other than a test run.
// Each branch unsets its own before doing anything that spawns: a child that
// re-entered the same branch would fork bomb, which is the trap core's helper
// documents having walked into.
const (
	fakeClaudeEnv    = "WAKE_FAKE_CLAUDE"
	fakeDaemonEnv    = "WAKE_FAKE_DAEMON"
	fakeDaemonPIDEnv = "WAKE_FAKE_DAEMON_PID"
	fakeLingerEnv    = "WAKE_FAKE_LINGER"
	fakeLingerSayEnv = "WAKE_FAKE_LINGER_SAY"
	fakeHoldStayEnv  = "WAKE_FAKE_HOLD_STAY"
	fakeScriptEnv    = "WAKE_FAKE_SCRIPT"
	fakeCountEnv     = "WAKE_FAKE_COUNT"
	fakeDelayEnv     = "WAKE_FAKE_DELAY"
	fakePsEnv        = "WAKE_FAKE_PS"
	fakeToolDirEnv   = "WAKE_FAKE_TOOL_DIR"
	fakeAdmitGateEnv = "WAKE_FAKE_ADMIT_GATE"
	// fakeExitGateEnv names the file fakeExitGated waits for after its stdin closes;
	// it writes <file>.closed first, which is how a test knows the close was read.
	fakeExitGateEnv = "WAKE_FAKE_EXIT_GATE"
)

// How the fake ps fails to answer. Empty is the refusing one.
const (
	psRefuses = "refuse"
	psHangs   = "hang"
	psQuiet   = "quiet"
	psPartial = "partial"
	// psElsewhere answers world.go's four columns with rows that read as another
	// machine's: well formed, and without the asker.
	psElsewhere = "elsewhere"
)

// lingerFor is how long a grandchild holds what it inherited. Long enough
// that a test timing out means a bound is missing rather than that the
// machine was slow.
const lingerFor = 30 * time.Second

// holdStayPoll is how often a leader held by fakeHoldStayEnv looks for its release.
const holdStayPoll = 10 * time.Millisecond

func TestMain(m *testing.M) {
	// Before the switch, so it reaches every daemon this binary runs: the
	// in-process ones startDaemon serves, and the forked `wake daemon` below,
	// which EnsureRunning execs as a separate process with its own copy of
	// this variable. testQuitGrace carries the argument for why the
	// production value cannot be one of them.
	quitGrace = testQuitGrace
	// One process lookup's 2s is a production deadline that `ps -A` outlives on
	// a loaded gate, refusing a wake a test is not about. The tests about a ps
	// that cannot answer compress it themselves (shortProbeTimeout).
	probeTimeout = testTimeout

	// The order of these is load-bearing, and each one cost a debugging round
	// somewhere in this project.
	//
	// ps first, and on argv[0] rather than on a marker. Every other branch
	// here is selected by an environment variable, and a ps spawned by a
	// daemon that is itself pretending to be claude would inherit both - so
	// whichever marker were checked first would win and the other branch
	// would never run. The name it was invoked under is the one thing that
	// cannot be inherited.
	//
	// Linger next: a grandchild inherits the claude marker from the agent
	// that spawned it, and appending a replacement does not override it -
	// Getenv returns the first match.
	//
	// Daemon before claude, because a forked daemon must inherit the claude
	// marker: its own children are the fake agents. Checked the other way
	// round, the daemon started life as an agent, read EOF from the
	// /dev/null a background process gets for stdin, and exited without a
	// word - which surfaced as "daemon did not start listening" with no
	// explanation anywhere.
	switch {
	case filepath.Base(os.Args[0]) == "ps":
		os.Exit(runFakePs())
	case filepath.Base(os.Args[0]) == "gh": // argv[0] for ps's reason: it inherits whatever marker the daemon holds
		os.Exit(runFakeGh())
	// The manager's self-test runs os.Executable as `wake mcp`; on argv for the
	// same reason as ps, since it inherits whatever marker the daemon holds.
	case len(os.Args) > 1 && os.Args[1] == mcpSubcommand:
		os.Exit(runFakeMCP())
	case os.Getenv(fakeLingerEnv) == "1":
		os.Exit(runLinger())
	case os.Getenv(fakeLeaderEnv) == "1":
		os.Exit(runGroupLeader())
	case os.Getenv(fakeDaemonEnv) == "1":
		os.Exit(runFakeDaemon())
	case core.AgentLauncherRequested():
		// A supervisor re-exec of this binary: become the supervisor, which then
		// execs the fake claude on PATH. Before the claude branch because a
		// supervisor inherits the fake-claude marker from the daemon that started
		// it - checked the other way round, the supervisor would run as the agent.
		if err := core.RunAgentLauncher(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		os.Exit(0)
	case os.Getenv(fakeClaudeEnv) == "1":
		os.Exit(runFakeClaude())
	}
	// Clear the scratch directories of runs killed before their cleanup, never a
	// live run's (BUG-120). After the switch: every re-exec of this binary above
	// (a fake daemon, agent, ps) is a child of a run, not one, and exits there.
	if _, err := testtmp.Reap(); err != nil {
		fmt.Fprintln(os.Stderr, "reap dead runs' scratch directories:", err)
	}
	// Agents run on the direct path unless a test opts into the supervisor (see
	// useRealSupervisor), so the reclaim, reaper and process-table suites are
	// unchanged by activation. Set as an inherited env so a forked daemon gets it
	// too. A supervisor re-exec never reaches this line - it os.Exits above.
	if err := os.Setenv(DirectAgentLauncherEnv, "1"); err != nil {
		fmt.Fprintln(os.Stderr, "set direct launcher:", err)
		os.Exit(1)
	}
	leaseR, leaseW, err := os.Pipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, "test parent lease:", err)
		os.Exit(1)
	}
	if err := os.Setenv(testParentLeaseSourceEnv, strconv.Itoa(int(leaseR.Fd()))); err != nil {
		fmt.Fprintln(os.Stderr, "test parent lease:", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = leaseW.Close()
	_ = leaseR.Close()
	os.Exit(code)
}

// runFakePs is a ps(1) that cannot answer, in one of the three ways a real one
// cannot. None of them is the same as a pid that is not there, and reading any
// of them as "gone" ends in a SIGKILL to a living agent's process group.
//
//   - refuse: runs and rejects the flags, which is what a container's busybox
//     does. Exits non-zero for every pid - exactly as the real thing does for
//     a missing pid - and says so on stderr, which is the only thing telling
//     the two apart.
//   - hang: outlives probeTimeout, so exec.CommandContext SIGKILLs it. That
//     one exits with *nothing* on either stream, which is why the exit status
//     itself has to be inspected. See inspect in reap_unix.go.
//   - quiet: exits 0 and says nothing. No stock ps does this, which is exactly
//     why it must not be read as an answer.
func runFakePs() int {
	switch os.Getenv(fakePsEnv) {
	case psHangs:
		time.Sleep(lingerFor)
		return 0
	case psQuiet:
		return 0
	case psElsewhere:
		fmt.Println("    1     0     1 Mon Jan  1 00:00:00 2001")
		fmt.Println("    2     1     2 Mon Jan  1 00:00:01 2001")
		return 0
	case psPartial:
		// Exits 0 with a listing that is well formed and incomplete. No stock
		// ps does this either, and it is the one failure the whole-machine
		// probe cannot notice any other way: absence from the listing is what
		// "gone" means to goneNow, so a ps that answers partially would declare
		// live agents dead - and every row here parses, so the empty-listing
		// refusal never fires. What catches it is that the caller is not in its
		// own machine's process table. See processTable.
		fmt.Println("    1 S /sbin/launchd")
		fmt.Println("    2 S /usr/libexec/logd")
		return 0
	}
	fmt.Fprintln(os.Stderr, "ps: unrecognized option: ww")
	fmt.Fprintln(os.Stderr, "BusyBox v1.36.1 multi-call binary.")
	return 1
}

// runLinger is the grandchild: it holds whatever it inherited for far longer
// than any bound Wake sets, and writes nothing unless it is asked to.
//
// Being asked to is what makes the wedge testable rather than racy. The
// agent that spawned it exits the instant Start returns, so a test that sent
// a message straight after the agent's last frame could still be writing to a
// process that had not quite gone - which is a test that passes for the wrong
// reason on a fast machine and fails on a slow one. This waits, then speaks
// on the stdout it inherited: a frame from here proves the agent has exited,
// and its input has no reader because fakeHold closed it first.
func runLinger() int {
	if sid := os.Getenv(fakeLingerSayEnv); sid != "" {
		waitForParentToExit()
		emitText(sid, "held")
	}
	time.Sleep(lingerFor)
	return 0
}

// parentAliveFD is the descriptor the agent hands its grandchild: the read
// end of a pipe whose only write end the agent itself holds. os/exec puts
// the first ExtraFiles entry at fd 3.
const parentAliveFD = 3

// waitForParentToExit blocks until the process that spawned this one is
// really gone, and it is deliberately an observation rather than a delay.
//
// Two earlier drafts of this were wrong in opposite directions, and both are
// worth knowing about:
//
//   - A 250ms sleep passed 3/3 without the race detector and failed 3/3 with
//     it. Under -race the agent's own exit is slow enough that the write the
//     test is about still landed in the pipe buffer of a process that had not
//     finished exiting - so the test asserted a wedge it had not created.
//   - Waiting for getppid to change never fires at all. The agent becomes a
//     *zombie*: reparenting happens when a process is reaped, and nothing
//     reaps this one - core's pump is parked in Scan, which is the whole
//     scenario. It stays this process's parent forever.
//
// The pipe has neither problem. Its only write end is held by the agent, so
// the read here returns EOF the moment that process's descriptors are
// released. That does not order its stdin's release, which the kernel may
// leave for later: fakeHold closes the stdin itself, first.
func waitForParentToExit() {
	alive := os.NewFile(parentAliveFD, "parent-alive")
	if alive == nil {
		return
	}
	defer func() { _ = alive.Close() }()
	_, _ = io.Copy(io.Discard, alive)
}

// runFakeClaude impersonates an agent: stream-json on stdout, newline JSON on
// stdin, alive until stdin closes.
func runFakeClaude() int {
	_ = os.Unsetenv(fakeClaudeEnv)
	if len(os.Args) > 1 && os.Args[1] == "auth" {
		return fakeAuthStatus() // the daemon's sign-in check - see loginwait_e2e_test.go
	}
	if slices.Contains(os.Args, "--safe-mode") {
		return fakeUsageOneShot() // the daemon's /usage one-shot - see usageask_test.go
	}
	if slices.Contains(os.Args, "--bare") {
		return fakeOneShot() // the daemon's /list-agents one-shot - see peers_test.go
	}
	sid := argValue(os.Args, "--session-id")

	switch os.Getenv(fakeScriptEnv) {
	case "ask":
		return fakeAsk(sid)
	case "twoasks":
		return fakeTwoAsks(sid)
	case "statefeed":
		return fakeStateFeed(sid)
	case limitSelfScript:
		return fakeLimitSelfTurn(sid) // see resumeturn_e2e_test.go
	case "mute":
		return fakeMute()
	case memoryScript:
		// The only fake whose identity cannot come from --session-id: a wake
		// is started with a bare `--resume <id>` and no --session-id at all
		// (identityArgs), so reading only the first would hand this fake an
		// empty key for exactly the process the test is about.
		if resume := argValue(os.Args, "--resume"); resume != "" {
			return fakeMemory(resume, true)
		}
		return fakeMemory(sid, false)
	case "hold":
		return fakeHold(sid)
	case "flood":
		return fakeFlood(sid)
	case "slow":
		return fakeSlowTurns(sid)
	case spenderScript:
		return fakeSpender(sid)
	case "noisyexit":
		return fakeNoisyExit(sid)
	case "delayedexit":
		return fakeDelayedExit(sid)
	case "exitgated":
		return fakeExitGated(sid)
	case "fdcheck":
		return fakeFDCheck(sid)
	case "leaseenv":
		return fakeLeaseEnvironment(sid)
	case "closedstdin":
		return fakeClosedStdin(sid)
	case "deaf":
		return fakeDeaf(sid)
	case "leak":
		return fakeLeak(sid)
	case "shellgroup":
		return fakeShellGroup(sid) // see world_fakes_test.go
	case "cwd":
		return fakeCwd(sid)
	case "supervised":
		return fakeSupervised(sid)
	case "interruptible":
		return fakeInterruptible(sid)
	case "busy":
		return fakeBusy(sid)
	case reopenScript:
		resume := argValue(os.Args, "--resume") // a wake carries no --session-id (identityArgs)
		return fakeReopen(cmp.Or(resume, sid), resume != "")
	case "clearquiet":
		return fakeClearQuietly(sid)
	case "mode":
		return fakeMode(sid)
	case "rewind":
		return fakeRewind(sid)
	case "mcp":
		return fakeMCP(sid)
	case "connectors":
		return fakeConnectors(sid)
	case "handshake":
		return fakeHandshake(sid, false) // see commands_test.go
	case "handshakerefused":
		return fakeHandshake(sid, true)
	case "credentialenv":
		return fakeCredentialEnv(sid) // see noapikey_test.go
	case "probe":
		return fakeModelProbe(sid, false)
	case "probestates":
		return fakeModelProbe(sid, true) // as "probe", but saying what it is doing: claudestate_e2e_test.go
	case "renamesync":
		return fakeRenameSync(sid, false) // see renamesync_test.go
	case "renamesynclate":
		return fakeRenameSync(sid, true)
	case "advertises":
		// An agent whose init advertises list-agents - see peers_test.go.
		return fakeAdvertises(sid)
	case "tool":
		return fakeTool(sid)
	case "prs":
		return fakePRs(sid)
	case "name":
		return fakeName(sid)
	case "send":
		return fakeSend(sid) // see sendto_test.go
	case "argv":
		return fakeArgv(sid)
	case "question":
		// Both of these replay recorded bytes rather than hand-written
		// frames, and take no session id for that reason: every line they
		// emit already carries the one the recording had, and the daemon
		// attributes an event to the session it arrived on. See
		// question_test.go.
		return fakeQuestion()
	case "plan":
		return fakePlan()
	case "subagent":
		// Replays a recorded dispatch's start and then holds it running - see
		// taskreplay_test.go.
		return fakeSubagentDispatch()
	case "usagelimit":
		return fakeUsageLimit(sid) // see usagelimit_e2e_test.go
	case "usage":
		return fakeUsage(sid) // see usage_test.go
	case "unreachable":
		return fakeUnreachable(sid) // see unreachable_e2e_test.go
	case "stoprun":
		// Starts a running workflow, a running subagent and a workflow that
		// immediately ends, then behaves like fakeTurns - see
		// workflowstop_test.go.
		return fakeWorkflowFleet(sid)
	default:
		return fakeTurns(sid)
	}
}

func fakeClosedStdin(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	_ = os.Stdin.Close()
	emitText(sid, "stdin closed; still working")
	time.Sleep(500 * time.Millisecond)
	return 0
}

func fakeLeaseEnvironment(sid string) int {
	var inherited []string
	for _, name := range []string{testParentLeaseSourceEnv, testParentLeaseDaemonEnv} {
		if value, ok := os.LookupEnv(name); ok {
			inherited = append(inherited, name+"="+value)
		}
	}
	state := "clean"
	if len(inherited) != 0 {
		state = strings.Join(inherited, ", ")
	}
	emitText(sid, "test lease environment "+state)
	emitResult(sid)
	for range stdinLines() {
	}
	return 0
}

func fakeFDCheck(sid string) int {
	fd, _ := strconv.Atoi(os.Getenv("WAKE_FAKE_FORBIDDEN_FD"))
	// The lease is an anonymous pipe. An open descriptor that is not one is the
	// runtime's (Go on Linux keeps its cgroup cpu.max open, usually as fd 3), so it
	// is looked at, never wrapped in an os.File that would close it. (A kqueue
	// fstats as a FIFO on darwin too; none is open at fd 3 when this runs.)
	var st syscall.Stat_t
	if syscall.Fstat(fd, &st) == nil && st.Mode&syscall.S_IFMT == syscall.S_IFIFO {
		emitText(sid, "test lease descriptor inherited")
	} else {
		emitText(sid, "test lease descriptor closed")
	}
	emitResult(sid)
	for range stdinLines() {
	}
	return 0
}

// fakeDelayedExit leaves enough time for its client to disconnect, then ends
// on its own so retirement is the only event that can stop the daemon.
func fakeDelayedExit(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	time.Sleep(500 * time.Millisecond)
	return 0
}

// fakeNoisyExit behaves normally and then ends badly: it takes its turns, sees
// stdin close, complains on stderr and exits non-zero.
//
// It exists because every other fake here exits 0, so no test in this package
// has ever driven an ending whose `sess.Err()` is non-nil through a path that
// has to *ignore* it. Park is that path - `core.waitDelay` turns a clean exit 0
// into an error whenever something the agent spawned held stderr past the
// bound, which is the routine case for an agent running a stdio MCP server, and
// none of it says anything about the transcript `--resume` reads.
//
// Exit 3 with something on stderr rather than exit 1 with nothing, and that is
// not arbitrary: `core.interruptedExit` suppresses exactly the second shape, so
// a fake using it would produce a *nil* error and the test over it would assert
// nothing.
func fakeNoisyExit(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	for line := range stdinLines() {
		emitText(sid, "echo: "+line)
		emitResult(sid)
	}
	fmt.Fprintln(os.Stderr, "the mcp server this agent started is still holding the pipe")
	return 3
}

// fakeInstantControlEnv makes fakeSlowTurns answer control requests (an
// interrupt) without its delay, as a real claude does.
const fakeInstantControlEnv = "WAKE_FAKE_INSTANT_CONTROL"

// fakeSlowTurns takes its time over a turn, which is what makes stop and kill
// distinguishable at all: stop has something to wait for, and kill has
// something to interrupt.
//
// With fakeTurnAfterEnv set a turn is not timed at all: it ends when the test
// writes that file, and stdin is read meanwhile as claude reads it mid-turn. A
// control request is answered at once, and the end of stdin is said in
// <file>.closed; the process then exits once its turns have. The test, not a
// clock, decides whether a turn ends before or after what the daemon does.
func fakeSlowTurns(sid string) int {
	delay, err := time.ParseDuration(os.Getenv(fakeDelayEnv))
	if err != nil {
		delay = 100 * time.Millisecond
	}
	gate := os.Getenv(fakeTurnAfterEnv)
	var turns sync.WaitGroup
	emitText(sid, "ready")
	emitResult(sid)
	for line := range stdinLines() {
		if gate != "" {
			fakeGatedLine(sid, line, gate, &turns)
			continue
		}
		// A real claude answers a control request at once; the knob lets a test have
		// that, where the default keeps every line as slow as the turns.
		if os.Getenv(fakeInstantControlEnv) != "1" || !strings.Contains(line, `"type":"control_request"`) {
			time.Sleep(delay)
		}
		emitText(sid, "echo: "+line)
		emitResult(sid)
	}
	if gate != "" {
		if err := os.WriteFile(gate+".closed", nil, 0o600); err != nil {
			fmt.Fprintln(os.Stderr, "slow:", err)
		}
		turns.Wait()
	}
	return 0
}

// fakeGatedLine answers one line of fakeSlowTurns's gated mode: a control request
// with the receipt an interrupt gets, anything else as a turn that ends on the gate.
func fakeGatedLine(sid, line, gate string, turns *sync.WaitGroup) {
	if strings.Contains(line, `"type":"control_request"`) {
		fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"still_queued":[]}}}`+"\n",
			controlRequestID(line))
		return
	}
	turns.Add(1)
	go func() {
		defer turns.Done()
		awaitGateFile(gate)
		emitText(sid, "echo: "+line)
		emitResult(sid)
	}()
}

// writeFakeDaemonPID records the fake daemon's pid whole or not at all: a poller
// must never read the file between its create and its write.
func writeFakeDaemonPID(path string) error {
	return WriteFileAtomically(path, "the fake daemon's pid", []byte(strconv.Itoa(os.Getpid())), 0o600)
}

// runFakeDaemon impersonates `wake daemon`, the background process
// EnsureRunning forks. It is the same call cmd/wake will make.
func runFakeDaemon() int {
	// Or every agent this daemon spawns becomes another daemon.
	_ = os.Unsetenv(fakeDaemonEnv)
	if path := os.Getenv(fakeDaemonPIDEnv); path != "" {
		if err := writeFakeDaemonPID(path); err != nil {
			fmt.Fprintln(os.Stderr, "fake daemon:", err)
			return 1
		}
	}
	socket, err := SocketPath()
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake daemon:", err)
		return 1
	}
	if gate := os.Getenv(fakeAdmitGateEnv); gate != "" {
		return runAdmissionGatedDaemon(socket, gate)
	}
	if err := Serve(context.Background(), socket); err != nil {
		fmt.Fprintln(os.Stderr, "fake daemon:", err)
		return 1
	}
	return 0
}

func runAdmissionGatedDaemon(socket, gatePath string) int {
	gate, err := net.Dial("unix", gatePath)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake gated daemon:", err)
		return 1
	}
	defer func() { _ = gate.Close() }()
	s := newServer(socket)
	s.admitMu.Lock()
	go func() {
		_, _ = io.Copy(io.Discard, gate)
		s.admitMu.Unlock()
	}()
	ln, err := listen(socket)
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake gated daemon:", err)
		return 1
	}
	if _, err := gate.Write([]byte{'L'}); err != nil {
		fmt.Fprintln(os.Stderr, "fake gated daemon:", err)
		return 1
	}
	go func() {
		for {
			s.parked.mu.Lock()
			reserved := len(s.parked.reserved) != 0
			s.parked.mu.Unlock()
			if reserved {
				_, _ = gate.Write([]byte{'R'})
				return
			}
			time.Sleep(time.Millisecond)
		}
	}()
	runErr := s.run(context.Background(), ln)
	shutdownErr := s.shutdown()
	closeErr := ln.Close()
	if err := errors.Join(runErr, shutdownErr, closeErr); err != nil {
		fmt.Fprintln(os.Stderr, "fake gated daemon:", err)
		return 1
	}
	return 0
}

// fakeTurns is the ordinary agent: one opening turn, then a turn per line on
// stdin, ending when stdin closes. That is how a real process behaves - it
// idles between turns and exits on EOF, which is what makes Stop work.
func fakeTurns(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	for line := range stdinLines() {
		emitText(sid, "echo: "+line)
		emitResult(sid)
	}
	return 0
}

// fakeExitGated is fakeTurns that, once its stdin closes, says so in <gate>.closed and
// ends only when <gate> exists: the test, not a clock, decides what is true by then.
func fakeExitGated(sid string) int {
	code := fakeTurns(sid)
	gate := os.Getenv(fakeExitGateEnv)
	if gate == "" {
		return code
	}
	if err := os.WriteFile(gate+".closed", nil, 0o600); err != nil {
		fmt.Fprintln(os.Stderr, "exitgated:", err)
	}
	for start := time.Now(); time.Since(start) < lingerFor; time.Sleep(holdStayPoll) {
		if _, err := os.Stat(gate); err == nil {
			break
		}
	}
	return code
}

// fakeLeak spawns a child that stays in the agent's own process group - the
// `npm run dev &` case - and then behaves like fakeTurns, so the agent still
// exits cleanly on EOF. It is the daemon analog of core's
// startOrphan(func(*exec.Cmd){}): fakeHold's grandchild leaves the group and
// holds stdout on purpose, and this one must do neither. Left in the group, it
// is reached only by retire's group sweep; holding none of the agent's pipes,
// it does not wedge the pump, so the clean-exit path runs at all. The parent
// records the pid so a test never races the child writing its own.
func fakeLeak(sid string) int {
	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), fakeLingerEnv+"=1")
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "leak:", err)
		return 1
	}
	// Appended, a line per agent, so a fleet of them can share one file.
	if pidfile := os.Getenv("WAKE_FAKE_PIDFILE"); pidfile != "" {
		if f, err := os.OpenFile(pidfile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			_, _ = fmt.Fprintln(f, cmd.Process.Pid)
			_ = f.Close()
		}
	}
	return fakeTurns(sid)
}

// fakeInterruptible answers an interrupt the way the recordings do, and keeps
// working afterwards.
//
// Both halves are the point. The receipt echoes the request_id back, which is
// the only correlator either end has - a permission answer at least names a
// tool, a receipt names nothing at all. And the process **stays alive**: an
// interrupt aborts a turn, not a session, so anything that let the daemon
// treat it as an ending would show here as a session that vanished.
func fakeInterruptible(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	for line := range stdinLines() {
		if !strings.Contains(line, `"subtype":"interrupt"`) {
			emitText(sid, "echo: "+line)
			emitResult(sid)
			continue
		}
		fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"still_queued":[]}}}`+"\n",
			controlRequestID(line))
		emitText(sid, "interrupted")
		emitResult(sid)
	}
	return 0
}

// fakeInterruptLogEnv names a file fakeBusy and fakeAsk append a line to for
// every interrupt they are sent, so a test can tell whether one reached an agent.
const fakeInterruptLogEnv = "WAKE_FAKE_INTERRUPT_LOG"

func logInterrupt() {
	if path := os.Getenv(fakeInterruptLogEnv); path != "" {
		if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
			_, _ = f.WriteString("interrupt\n")
			_ = f.Close()
		}
	}
}

// fakeBusyPrompt is the message that starts fakeBusy's long turn. Anything else
// - the daemon's own handshake and probes included - is answered at once.
const fakeBusyPrompt = "run the long suite"

// fakeBusy holds a turn open until it is interrupted, the way a long tool call
// does: the end of its stdin does not end a turn in flight, so a stop alone
// leaves it running until something kills it. Idle, it ends on EOF like any
// agent. An interrupt is answered in fakeInterruptible's recorded shape, and as
// claude does (interrupt-queued-survives.jsonl) a line queued behind the turn
// runs next unless the interrupt cancelled it - here as another long turn. An
// interrupted one exits 1, as claude does.
func fakeBusy(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	busy, interrupted := false, false
	var queued []string
	for line := range stdinLines() {
		if !strings.Contains(line, `"subtype":"interrupt"`) {
			switch {
			case strings.Contains(line, `"type":"control_request"`):
				// Not a turn, so its answer is no turn end.
			case busy:
				queued = append(queued, line)
				emitText(sid, "queued")
			case strings.Contains(line, fakeBusyPrompt):
				busy = true
				emitText(sid, "working")
			default:
				emitText(sid, "echo: "+line)
				emitResult(sid)
			}
			continue
		}
		logInterrupt()
		fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"still_queued":[]}}}`+"\n",
			controlRequestID(line))
		interrupted = true
		if busy {
			busy = false
			emitText(sid, "interrupted")
			emitResult(sid)
		}
		if len(queued) > 0 && !strings.Contains(line, `"cancel_queued":true`) {
			queued, busy = queued[1:], true
			emitText(sid, "working")
		}
	}
	if busy {
		time.Sleep(lingerFor)
	}
	if interrupted {
		return 1
	}
	return 0
}

// controlRequestID reads the correlator off the envelope, where a
// control_request carries it - a control_response nests its own one level
// further, which is the trap on the other side of this exchange. Shared by both
// control_requests Wake sends.
func controlRequestID(line string) string {
	var f struct {
		RequestID string `json:"request_id"`
	}
	if err := json.Unmarshal([]byte(line), &f); err != nil {
		return ""
	}
	return f.RequestID
}

// fakeMode answers a set_permission_mode request the way 2.1.228 does, and the
// half that matters is the normalization: `manual` is accepted and comes back
// `default` (permission-mode-findings.md §6). Without that in the fake, nothing
// could tell a label that follows the receipt from one that follows the
// keystroke, because the two would never disagree.
func fakeMode(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	for line := range stdinLines() {
		if !strings.Contains(line, `"subtype":"set_permission_mode"`) {
			emitText(sid, "echo: "+line)
			emitResult(sid)
			continue
		}
		fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"mode":%q}}}`+"\n",
			controlRequestID(line), normalizeFakeMode(modeAsked(line)))
		emitResult(sid)
	}
	return 0
}

// fakeMCP answers the three MCP asks in the shapes mcp-control.jsonl recorded:
// a status payload, a bare success for a toggle, and a reconnect refused the
// way a server that needs authenticating refuses it.
func fakeMCP(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	for line := range stdinLines() {
		id := controlRequestID(line)
		switch {
		case strings.Contains(line, `"subtype":"mcp_status"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"mcpServers":[`+
				`{"name":"linear","status":"needs-auth","scope":"user","config":{"type":"http","url":"https://mcp.linear.app/mcp"}}]}}}`+"\n", id)
		case strings.Contains(line, `"subtype":"mcp_reconnect"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"error","request_id":%q,"error":"Server status: needs-auth"}}`+"\n", id)
		case strings.Contains(line, `"subtype":"mcp_toggle"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q}}`+"\n", id)
		case strings.Contains(line, `"subtype":"mcp_authenticate"`): // the shapes of mcp-authenticate-2-1-358.jsonl
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"authUrl":"http://127.0.0.1:18931/authorize?response_type=code\u0026state=s","requiresUserAction":true,"callbackExpected":true,"redirectScheme":"localhost","state":"s","callbackPort":51539}}}`+"\n", id)
		case strings.Contains(line, `"subtype":"mcp_oauth_callback_url"`):
			if strings.Contains(line, "code=good") {
				fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q}}`+"\n", id)
			} else {
				fmt.Printf(`{"type":"control_response","response":{"subtype":"error","request_id":%q,"error":"Callback URL not accepted: it belongs to a different sign-in attempt"}}`+"\n", id)
			}
		case strings.Contains(line, `"subtype":"mcp_clear_auth"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{}}}`+"\n", id)
		default:
			emitText(sid, "echo: "+line)
			emitResult(sid)
		}
	}
	return 0
}

// fakeConnectors answers the handshake, then reports two claude.ai connectors
// and one ordinary server all needing auth, the way mcp-connectors.jsonl
// recorded a fresh session: Gmail is signed in on claude.ai and connects on a
// reconnect, Slack is not and refuses. Each reconnect it is sent is said aloud,
// so a test can see exactly which ones the daemon asked for.
func fakeConnectors(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	for line := range stdinLines() {
		id := controlRequestID(line)
		switch {
		case strings.Contains(line, `"subtype":"initialize"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"pid":1}}}`+"\n", id)
		case strings.Contains(line, `"subtype":"mcp_status"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"mcpServers":[`+
				`{"name":"claude.ai Gmail","status":"needs-auth","scope":"claudeai","config":{"type":"claudeai-proxy","url":"https://api.anthropic.com/v1/x","id":"mcpsrv_1"}},`+
				`{"name":"claude.ai Slack","status":"needs-auth","scope":"claudeai","config":{"type":"claudeai-proxy","url":"https://api.anthropic.com/v1/x","id":"mcpsrv_2"}},`+
				`{"name":"firecrawl","status":"needs-auth","scope":"user","config":{"type":"http","url":"https://example.com/mcp"}}]}}}`+"\n", id)
		case strings.Contains(line, `"subtype":"mcp_reconnect"`):
			var f struct {
				Request struct {
					ServerName string `json:"serverName"`
				} `json:"request"`
			}
			_ = json.Unmarshal([]byte(line), &f)
			emitText(sid, "reconnect asked: "+f.Request.ServerName)
			if f.Request.ServerName == "claude.ai Gmail" {
				fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q}}`+"\n", id)
			} else {
				fmt.Printf(`{"type":"control_response","response":{"subtype":"error","request_id":%q,"error":"Server status: needs-auth"}}`+"\n", id)
			}
		default:
			emitText(sid, "echo: "+line)
			emitResult(sid)
		}
	}
	return 0
}

// modeAsked reads the mode out of a set_permission_mode request, one level down
// beside its subtype.
func modeAsked(line string) string {
	var f struct {
		Request struct {
			Mode string `json:"mode"`
		} `json:"request"`
	}
	if err := json.Unmarshal([]byte(line), &f); err != nil {
		return ""
	}
	return f.Request.Mode
}

// normalizeFakeMode is the one recorded rewrite the CLI performs.
func normalizeFakeMode(mode string) string {
	if mode == "manual" {
		return core.PermissionModeDefault
	}
	return mode
}

// fakeCwd says where it is running, which is the only way to find out what
// directory the daemon actually spawned it in.
// fakeSupervised reports whether it is its own process-group leader or a child
// of one. On the direct path the target is the leader Wake put a Setpgid on
// (pid == pgid); under the supervisor it is a non-leader child in the
// supervisor's group (pid != pgid). That difference is the only in-band proof
// that activation actually put a supervisor between the daemon and claude.
func fakeSupervised(sid string) int {
	role := "leader"
	if os.Getpid() != syscall.Getpgrp() {
		role = "child"
	}
	emitText(sid, "supervised: "+role)
	emitResult(sid)
	for range stdinLines() {
	}
	return 0
}

func fakeCwd(sid string) int {
	wd, err := os.Getwd()
	if err != nil {
		fmt.Fprintln(os.Stderr, "cwd:", err)
		return 1
	}
	emitText(sid, "cwd: "+wd)
	emitResult(sid)
	for range stdinLines() {
	}
	return 0
}

// fakeName says what --name it was given, which is the only way to find out
// whether the name the daemon assigned reached the agent at all.
//
// It matters because the name is not decoration: spec §7 routes on `@name`, and
// a name the daemon holds and the process has never heard of is a name that
// cannot be routed to. core.Config.Name is what puts it on the command line.
func fakeName(sid string) int {
	emitText(sid, "name: "+argValue(os.Args, "--name"))
	emitResult(sid)
	for range stdinLines() {
	}
	return 0
}

// fakeSend registers in Claude Code's session registry as claude does, calls
// SendMessage with each line's words as its to, the way a reply copies the from
// of the message it answers, and takes /clear as claude does, registering under
// the new conversation - see sendto_test.go.
func fakeSend(sid string) int {
	config, pid, name := os.Getenv("CLAUDE_CONFIG_DIR"), os.Getpid(), argValue(os.Args, "--name")
	socket := filepath.Join(config, "socks", name+".sock")
	record := fmt.Sprintf("%d.json", pid)
	if err := writeRecord(config, record, pid, sid, name, socket); err != nil {
		fmt.Fprintln(os.Stderr, "fake: register:", err)
		return 1
	}
	emitText(sid, "ready")
	emitResult(sid)
	for line := range stdinLines() {
		if strings.Contains(line, clearCommand) {
			successor := uuid.NewString()
			if err := writeRecord(config, record, pid, successor, name, socket); err != nil {
				fmt.Fprintln(os.Stderr, "fake: register:", err)
				return 1
			}
			fmt.Printf(`{"type":"conversation_reset","session_id":%q,"new_conversation_id":%q}`+"\n", sid, uuid.NewString())
			emitInit(successor)
			emitResult(successor)
			sid = successor
			continue
		}
		var f struct {
			Message struct {
				Content []struct {
					Text string `json:"text"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal([]byte(line), &f) != nil || len(f.Message.Content) == 0 {
			continue
		}
		fmt.Printf(`{"type":"assistant","session_id":%q,"message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_send","name":"SendMessage","input":{"to":%q,"message":"hello"}}]}}`+"\n",
			sid, f.Message.Content[0].Text)
		emitResult(sid)
	}
	return 0
}

// writeRecord writes a session's record into the registry under config as file,
// as Claude Code writes one (testdata/sessions/78871.json) as <pid>.json.
func writeRecord(config, file string, pid int, id, name, socket string) error {
	dir := filepath.Join(config, "sessions")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	raw, err := json.Marshal(map[string]any{"pid": pid, "sessionId": id, "name": name, "messagingSocketPath": socket})
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, file), raw, 0o600)
}

// fakeArgv reports the whole command line it was started with, so a test can
// assert on flags no other fake exposes.
//
// The whole line rather than one flag's value: the fork's three identity flags
// are only correct *together and in order*, and argValue would happily report
// a --session-id sitting beside a --resume that is going to be refused at
// startup with nothing on stdout.
func fakeArgv(sid string) int {
	emitText(sid, "argv: "+strings.Join(os.Args, " "))
	emitText(sid, "session env: WAKE_SESSION_ID="+os.Getenv("WAKE_SESSION_ID"))
	emitResult(sid)
	for line := range stdinLines() {
		if strings.Contains(line, clearCommand) {
			sid = clearMemory(sid)
		}
	}
	return 0
}

// clearCommand starts a new conversation, the way claude's own /clear does.
const clearCommand = "/clear"

// fakeClearQuietly answers /clear with clearMemory's reset and successor init
// but no turn end, and only after a beat, so no status push follows the
// successor: the only thing left to carry the new conversation to the
// park-ready file is the event itself. The beat lets the push the send made
// finish first, so it cannot carry it instead.
func fakeClearQuietly(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	for line := range stdinLines() {
		switch {
		case strings.Contains(line, `"type":"control_request"`):
		case strings.Contains(line, clearCommand):
			time.Sleep(fakeClearBeat)
			successor := uuid.NewString()
			fmt.Printf(`{"type":"conversation_reset","session_id":%q,"new_conversation_id":%q}`+"\n", sid, uuid.NewString())
			emitInit(successor)
			sid = successor
		default:
			emitText(sid, "echo: "+line)
			emitResult(sid)
		}
	}
	return 0
}

// fakeClearBeat is how long fakeClearQuietly waits before it answers a /clear:
// far longer than a status push takes to write the park-ready file.
const fakeClearBeat = 200 * time.Millisecond

// clearMemory is /clear in claude's recorded shape (slash-commands.jsonl): a
// reset under the id that dies, whose new_conversation_id is NOT the successor,
// then an init and a zero-turn result under the successor. It returns the
// successor, which starts with no memory.
func clearMemory(dying string) string {
	successor := uuid.NewString()
	fmt.Printf(`{"type":"conversation_reset","session_id":%q,"new_conversation_id":%q}`+"\n", dying, uuid.NewString())
	emitInit(successor)
	emitResult(successor)
	return successor
}

// fakeDeaf never reads its stdin, so it outlives the daemon that spawned it.
//
// That is what makes it the reaper's case. A daemon dying closes the stdin it
// held, and an agent waiting on stdin would take the EOF and exit on its own -
// but an agent *mid-turn* is not waiting on stdin, and neither is anything it
// spawned. Those are the trees a SIGKILLed daemon leaves behind, and there is
// no handle to any of them.
func fakeDeaf(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	time.Sleep(lingerFor)
	return 0
}

// fakeAsk blocks on a permission request the way --permission-prompt-tool
// stdio does: the ask goes out and nothing else happens until an answer
// arrives on stdin.
func fakeAsk(sid string) int {
	fmt.Printf(`{"type":"control_request","request_id":%q,"request":{"subtype":"can_use_tool","tool_name":"Write","input":{"file_path":"note.txt","content":"ok"},"tool_use_id":"toolu_1"}}`+"\n", askRequestID)
	aborted := false
	for line := range stdinLines() {
		switch {
		case strings.Contains(line, `"subtype":"interrupt"`):
			logInterrupt()
			fakeWithdrawTheAsk(line)
			aborted = true
			continue
		case aborted:
			// The aborted turn's end, held back until now. See
			// fakeWithdrawTheAsk for why the gap is deliberate.
			aborted = false
			emitText(sid, "interrupted")
			emitResult(sid)
			continue
		}
		if !strings.Contains(line, `"type":"control_response"`) {
			continue
		}
		behavior := "deny"
		if strings.Contains(line, `"behavior":"allow"`) {
			behavior = "allow"
		}
		emitText(sid, "permission "+behavior)
		emitResult(sid)
	}
	return 0
}

// fakeWithdrawTheAsk answers an interrupt that landed on an outstanding ask,
// in the order the recording puts these frames on the wire:
// interrupt-pending-basic.jsonl has the withdrawal at :14, the interrupt's own
// receipt at :15, and the aborted turn's result at :18.
//
// The withdrawal names the *ask*; the receipt names the *interrupt*. The two
// ids never meet on one frame, and the receipt says nothing at all about the
// ask it destroyed (findings §3), which is why the withdrawal is the only
// frame a client can retire an ask on.
//
// **The turn end is deliberately not emitted here**, and that is the whole
// reason this exists as its own step. The recording puts the result four
// frames and single-digit milliseconds after the withdrawal, and the daemon
// clears an outstanding ask on a turn end too - so a fake that emitted both at
// once would leave a test asserting the ask was retired passing whether or not
// anything acts on the withdrawal at all. Wake's caller releases the turn end
// by writing the next line to stdin, which holds the window open long enough
// for a test to look inside it. The gap is widened; the order is not changed.
func fakeWithdrawTheAsk(interrupt string) {
	fmt.Printf(`{"type":"control_cancel_request","request_id":%q}`+"\n", askRequestID)
	fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"still_queued":[]}}}`+"\n",
		controlRequestID(interrupt))
}

// askRequestID is the correlator the fake ask carries. A permission request
// has no session_id on Claude's wire, so this is the only thing tying an
// answer to it.
//
// Every fake here uses the same one, including two sessions asking at the same
// time, and that is deliberate rather than lazy: the CLI numbers requests per
// process, so `req-1` really is what two agents' first asks are both called.
// An answer is routed by the session Wake stamped on the ask - see
// core.Session.attribute - and a daemon that correlated on this string instead
// would run the wrong agent's tool. TestAnAllowRunsTheToolOfOnlyTheSessionItNames
// is where that is held.
const askRequestID = "req-1"

// askRequestID2 is the second correlator fakeTwoAsks carries, for the case a
// session is blocked on two asks at once. The CLI numbers requests per process,
// so a real second ask in one turn really is `req-2`.
const askRequestID2 = "req-2"

// fakeTwoAsks blocks on two permission requests at once - the concurrent-ask
// shape a parent and its subagent, or two parallel tool calls, produce - and
// ends the turn only once both have been answered on stdin. It is the
// whole-stack half of concurrent_ask_test.go: that one proves the daemon tracks
// both, this drives both through the socket so a report naming only one - the
// bug - would leave the second answer with nothing to correlate against.
func fakeTwoAsks(sid string) int {
	for _, rid := range []string{askRequestID, askRequestID2} {
		fmt.Printf(`{"type":"control_request","request_id":%q,"request":{"subtype":"can_use_tool","tool_name":"Write","input":{"file_path":"note.txt","content":"ok"},"tool_use_id":"toolu_1"}}`+"\n", rid)
	}
	answered := 0
	for line := range stdinLines() {
		if !strings.Contains(line, `"type":"control_response"`) {
			continue
		}
		if answered++; answered < 2 {
			continue
		}
		emitText(sid, "both answered")
		emitResult(sid)
	}
	return 0
}

// fakeMute reads its input and says nothing at all. It is a session that owes
// a turn end and never produces one, which is the state the daemon has to
// call silent rather than idle.
func fakeMute() int {
	for range stdinLines() {
	}
	return 0
}

// fakeHold is the wedged agent, and the reason these tests spawn real
// processes. It hands its stdout to a grandchild in another process group and
// exits: the process is gone, but the pipe Wake is reading is not, so core's
// pump stays parked in Scan with Err() nil and Events() open. From outside it
// is indistinguishable from an agent thinking hard.
func fakeHold(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	_ = os.Stdout.Sync()

	// Input first. The grandchild's "held" is the kernel releasing aliveW at
	// exit, and nothing orders that after it releases this stdin: a write could
	// land in a leader its own death signal calls gone, and succeed. On the
	// direct launcher this leaves the input with no reader; a supervisor keeps
	// its own copy of it.
	_ = os.Stdin.Close()

	// The write end is never closed and never written to: this process
	// holding it is the whole signal, and its exit is what delivers the EOF
	// that tells the grandchild the wedge is real.
	//
	// Deliberately never closed here, not even on the way out: a defer would
	// close it while this process is still very much alive, which is exactly
	// the wrong moment and cost a debugging round. Only process exit may
	// deliver this EOF, because process exit is what the reader is waiting to
	// learn about. The one exception is fakeHoldStayEnv, which sends it early
	// and stays alive until its file appears: an order the kernel is free to take.
	aliveR, aliveW, err := os.Pipe()
	if err != nil {
		fmt.Fprintln(os.Stderr, "hold:", err)
		return 1
	}

	cmd := exec.Command(os.Args[0])
	cmd.Env = append(os.Environ(), fakeLingerEnv+"=1", fakeLingerSayEnv+"="+sid)
	cmd.Stdout = os.Stdout
	cmd.ExtraFiles = []*os.File{aliveR}
	leaveProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		fmt.Fprintln(os.Stderr, "hold:", err)
		return 1
	}
	_ = aliveR.Close()
	if pidfile := os.Getenv("WAKE_FAKE_PIDFILE"); pidfile != "" {
		_ = os.WriteFile(pidfile, []byte(strconv.Itoa(cmd.Process.Pid)), 0o600)
	}
	if release := os.Getenv(fakeHoldStayEnv); release != "" {
		_ = aliveW.Close()
		for deadline := time.Now().Add(lingerFor); time.Now().Before(deadline); time.Sleep(holdStayPoll) {
			if _, err := os.Stat(release); err == nil {
				break
			}
		}
	}
	return 0
}

// fakeFlood emits a burst far larger than any client queue and then idles, so
// a client that stops reading is guaranteed to fall behind.
func fakeFlood(sid string) int {
	n, err := strconv.Atoi(os.Getenv(fakeCountEnv))
	if err != nil || n <= 0 {
		n = 1
	}
	w := bufio.NewWriterSize(os.Stdout, 256*1024)
	for i := range n {
		_, _ = fmt.Fprintf(w, `{"type":"assistant","session_id":%q,"message":{"role":"assistant","content":[{"type":"text","text":"burst %d"}]}}`+"\n", sid, i)
	}
	if err := w.Flush(); err != nil {
		return 1
	}
	// The marker that matters. It is emitted only if every frame above got
	// out, and after a lull so a client that fell behind during the burst has
	// caught up by the time it arrives. An agent frozen by backpressure never
	// reaches this line.
	time.Sleep(floodSettle)
	emitText(sid, "flood done")
	for range stdinLines() {
	}
	return 0
}

// floodSettle is the pause before the marker: long enough that the daemon has
// drained what it can, short enough not to dominate the test.
const floodSettle = 300 * time.Millisecond

func emitText(sid, text string) {
	fmt.Printf(`{"type":"assistant","session_id":%q,"message":{"role":"assistant","content":[{"type":"text","text":%q}]}}`+"\n", sid, text)
}

// emitLocalReply answers as claude answers a local command: a <synthetic>
// assistant frame, then a result that ran no turn (bare-model-effort.jsonl).
func emitLocalReply(sid, text string) {
	fmt.Printf(`{"type":"assistant","session_id":%q,"message":{"model":"<synthetic>","role":"assistant","content":[{"type":"text","text":%q}]}}`+"\n", sid, text)
	fmt.Printf(`{"type":"result","subtype":"success","is_error":false,"num_turns":0,"session_id":%q,"result":%q}`+"\n", sid, text)
}

// emitInit emits a system/init frame - the frame real claude sends before any
// input, which initFacts decodes to a SessionFacts and firstInit probes on.
func emitInit(sid string) {
	fmt.Printf(`{"type":"system","subtype":"init","session_id":%q,"model":"claude-opus-5","cwd":"/tmp/repo","permissionMode":"default"}`+"\n", sid)
}

// fakeModelProbe answers a bare /model with a "Current model: … (effort: X)"
// line the way 2.1.232 does, reporting whatever level the last /effort set, so
// the daemon's startup probe and its re-probe after /effort can both be seen to
// confirm the level end to end. Everything else it echoes like fakeTurns.
//
// init is withheld until the first stdin line, as the header of that turn -
// never emitted eagerly, because a spawned-and-unprompted session sends none
// at all (session.go). Emitting it before any input used to let the daemon's
// startup probe fire with no real turn ever in flight to race, which is not
// the timing this fake exists to exercise.
func fakeModelProbe(sid string, states bool) int {
	effort, model := "max", "Opus 5 (1M context)"
	initSent := false
	for line := range stdinLines() {
		// A turn, not a control request: claude sends a state frame for the first
		// only, and answers the second with a control_response.
		says := states && isUserLine(line)
		if states && !says {
			continue
		}
		if says {
			emitState(sid, "running")
		}
		if says && strings.Contains(line, `"text":"/model"`) {
			touchStateFile("probe-running") // the probe is in flight: held there until the test lets it go
			waitForStateFile("probe-release")
		}
		if !initSent {
			emitInit(sid)
			initSent = true
		}
		switch {
		case strings.Contains(line, `"text":"/model"`):
			emitLocalReply(sid, "Current model: "+model+" (effort: "+effort+")")
		case strings.Contains(line, `"text":"/model `):
			// A runtime /model change: the next bare-/model probe reports it, the
			// way 2.1.232 renders the newly selected model back.
			model = argAskedIn(line, "/model ")
			emitText(sid, "echo: "+line)
			emitResult(sid)
		case strings.Contains(line, `"text":"/effort `):
			effort = argAskedIn(line, "/effort ")
			emitText(sid, "echo: "+line)
			emitResult(sid)
		default:
			emitText(sid, "echo: "+line)
			emitResult(sid)
		}
		if says {
			emitState(sid, "idle")
		}
	}
	return 0
}

// argAskedIn pulls the argument out of a "text":"<cmd> <arg>" user line, for
// the fake to echo back what a runtime /effort or /model asked for.
func argAskedIn(line, cmd string) string {
	marker := `"text":"` + cmd
	i := strings.Index(line, marker)
	if i < 0 {
		return ""
	}
	rest := line[i+len(marker):]
	if j := strings.IndexByte(rest, '"'); j >= 0 {
		return strings.TrimSpace(rest[:j])
	}
	return ""
}

func emitResult(sid string) {
	fmt.Printf(`{"type":"result","subtype":"success","is_error":false,"session_id":%q,"result":"done"}`+"\n", sid)
}

// stdinLines yields whole newline-delimited frames until stdin closes, which
// is the EOF that ends a real agent too.
func stdinLines() <-chan string {
	out := make(chan string)
	go func() {
		defer close(out)
		sc := bufio.NewScanner(os.Stdin)
		sc.Buffer(make([]byte, 0, 64*1024), 16*1024*1024)
		for sc.Scan() {
			out <- sc.Text()
		}
	}()
	return out
}

// argValue reads a flag's value out of the command line the daemon built.
// The session id is the one thing the fake has to agree with Wake about: it
// stamps every frame with it, so a daemon that routed by anything else would
// be caught here.
func argValue(args []string, name string) string {
	for i, a := range args {
		if a == name && i+1 < len(args) {
			return args[i+1]
		}
		if v, ok := strings.CutPrefix(a, name+"="); ok {
			return v
		}
	}
	return ""
}

// fakeClaudeOnPath puts a `claude` on PATH that is this test binary, and
// selects which script it runs.
//
// The daemon calls core.NewSession directly and core resolves "claude" on
// PATH, so this is the only seam there is - and it is a better one than a
// function pointer, because what gets spawned is a real process.
func fakeClaudeOnPath(t *testing.T, script string) {
	t.Helper()

	shadowOnPath(t, "claude")
	t.Setenv(fakeClaudeEnv, "1")
	t.Setenv(fakeScriptEnv, script)
}

// brokenPsOnPath shadows ps(1) with one that cannot answer, in the named way.
//
// It shadows rather than removes on purpose: the dangerous case is not a
// missing ps - exec fails, which is already unknown - but a ps that *runs* and
// then fails to answer, which a reader of the exit status alone cannot tell
// from "there is no such process".
func brokenPsOnPath(t *testing.T, how string) {
	t.Helper()
	shadowOnPath(t, "ps")
	t.Setenv(fakePsEnv, how)
}

// shortProbeTimeout compresses how long one process lookup may take. Two
// seconds is the right production value and an impossible test.
func shortProbeTimeout(t *testing.T, d time.Duration) {
	t.Helper()
	prev := probeTimeout
	probeTimeout = d
	t.Cleanup(func() { probeTimeout = prev })
}

// shortFleetProbeBudget compresses the one deadline FleetOnDisk holds over its
// whole liveness sweep. statusTimeout is the right production value and an
// impossible test.
func shortFleetProbeBudget(t *testing.T, d time.Duration) {
	t.Helper()
	prev := fleetProbeBudget
	fleetProbeBudget = d
	t.Cleanup(func() { fleetProbeBudget = prev })
}

// shadowOnPath puts a symlink to this test binary at the front of PATH under
// the given name. TestMain dispatches on it.
func shadowOnPath(t *testing.T, name string) {
	t.Helper()

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("locate test binary: %v", err)
	}
	dir := t.TempDir()
	if err := os.Symlink(exe, filepath.Join(dir, name)); err != nil {
		t.Fatalf("symlink fake %s: %v", name, err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}
