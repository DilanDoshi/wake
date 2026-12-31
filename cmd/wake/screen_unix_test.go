//go:build unix

// A real pty, the real binary, a terminal emulator behind it - so a test can
// assert on what is actually on screen.
//
// Every other test in this tree asserts on strings a test handed the model.
// None had ever looked at a rendered frame, which is why the first person to
// run the build hit three layout bugs in a minute that 2,342 tests were green
// over.

package main

import (
	"bufio"
	"cmp"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/creack/pty"
	"github.com/hinshun/vt10x"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/termsetup"
	"github.com/DilanDoshi/wake/internal/testtmp"
)

// screenTimeout bounds every wait for something to appear on screen. Generous,
// because a first `wake` forks a daemon and spawns a session behind it.
const screenTimeout = 20 * time.Second

var (
	buildOnce sync.Once
	buildDir  string
	buildPath string
	buildErr  error
)

// homeAtStart is HOME before any test sets a scratch one: under a scratch HOME the
// build is cold, and its read-only module cache outlives the cleanup.
var homeAtStart, homeWasSet = os.LookupEnv("HOME")

// wakeBinary compiles cmd/wake once per test binary run. The real binary is the
// point: a test that re-entered this test binary would be asserting about a
// program nobody ships.
func wakeBinary(t *testing.T) string {
	t.Helper()
	buildOnce.Do(func() {
		buildDir, buildErr = testtmp.New(testtmp.Screen)
		if buildErr != nil {
			return
		}
		buildPath = filepath.Join(buildDir, "wake")
		build := exec.Command("go", "build", "-o", buildPath, ".")
		build.Env = slices.DeleteFunc(os.Environ(), func(e string) bool { return strings.HasPrefix(e, "HOME=") })
		if homeWasSet {
			build.Env = append(build.Env, "HOME="+homeAtStart)
		}
		out, err := build.CombinedOutput()
		if err != nil {
			buildErr = fmt.Errorf("go build: %v\n%s", err, out)
		}
	})
	if buildErr != nil {
		t.Fatalf("build wake: %v", buildErr)
	}
	return buildPath
}

// removeWakeBinary is called by TestMain after the suite, since the build is
// shared by every screen test and outlives all of them.
func removeWakeBinary() {
	if buildDir != "" {
		_ = os.RemoveAll(buildDir)
	}
}

type screen struct {
	t    *testing.T
	cmd  *exec.Cmd
	ptmx *os.File
	term vt10x.Terminal
	cols int
	rows int
	raw  rawTail // the bytes the binary wrote, for what vt10x reads and forgets

	configHome string // the scratch XDG_CONFIG_HOME the binary ran under
}

// screenTerminalEnv is the terminal a test makes the binary believe it runs in,
// added after the detection variables startWakeIn strips; empty (a terminal wake
// cannot tell) for every test but the ones that need one: see asTerminal.
var screenTerminalEnv []string

// asTerminal runs the next binaries a test starts in a terminal named by env
// entries such as "TERM_PROGRAM=ghostty".
func asTerminal(t *testing.T, env ...string) {
	t.Helper()
	screenTerminalEnv = env
	t.Cleanup(func() { screenTerminalEnv = nil })
}

// screenConfigHomeTold is whether startWakeIn marks the first-run notice seen in
// the scratch config home. True for every test but the one about the notice itself.
var screenConfigHomeTold = true

// rawTail keeps at least the newest rawTailKeep bytes a pty carried: a sequence
// the screen does not show (a title stack push, the pop that restores it) is
// only assertable from the bytes, and a long test must not keep every frame.
// It sits in the one goroutine draining the pty, so a write is a copy of p and,
// once per rawTailKeep of input, one trim - never a copy of the tail per read.
type rawTail struct {
	mu sync.Mutex
	b  []byte

	// total is every byte ever written, trimmed or not: how much a window drew
	// in a span is the difference of two reads (blurtickscreen_unix_test.go).
	total atomic.Int64
}

const rawTailKeep = 1 << 20

func (r *rawTail) Write(p []byte) (int, error) {
	r.total.Add(int64(len(p)))
	r.mu.Lock()
	defer r.mu.Unlock()
	r.b = append(r.b, p...)
	if len(r.b) > 2*rawTailKeep {
		r.b = append([]byte(nil), r.b[len(r.b)-rawTailKeep:]...)
	}
	return len(p), nil
}

// String is everything kept so far.
func (r *rawTail) String() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return string(r.b)
}

// startWake runs the real binary in a pty of exactly this size.
//
// The caller must have called withScriptedAgent: the child inherits this
// process's environment, which is where the fake `claude` and the scratch
// WAKE_SOCKET live.
func startWake(t *testing.T, cols, rows int, args ...string) *screen {
	t.Helper()
	return startWakeIn(t, "", cols, rows, args...)
}

// startWakeIn is startWake from a chosen working directory, and the whole of
// what the directory changes is what the operator sees: the status bar's path,
// the branch beside it, and where a spawned agent starts. An empty dir is
// screenWorkspace's, never the checkout's.
func startWakeIn(t *testing.T, dir string, cols, rows int, args ...string) *screen {
	t.Helper()

	// A scratch socket, or none under a scratch HOME, where a bare `wake` makes its fleet.
	socket := os.Getenv("WAKE_SOCKET")
	if scratch := cmp.Or(socket, os.Getenv("HOME")); !underTempDir(scratch, dir) {
		t.Fatalf("WAKE_SOCKET must be a scratch path, or empty under a scratch HOME; got %q and HOME %q - "+
			"the default is the owner's real fleet", socket, os.Getenv("HOME"))
	}

	bin := wakeBinary(t)
	cmd := exec.Command(bin, args...)
	var home []string
	if dir == "" {
		ws, h := screenWorkspace(t)
		dir, home = ws, []string{"HOME=" + h}
	}
	cmd.Dir = dir
	// XDG_CONFIG_HOME is pinned to a scratch directory for the same reason
	// WAKE_SOCKET is asserted above: internal/termsetup reads it to find the
	// terminal configs `wake setup-terminal` and the first-run notice touch,
	// and the real binary run here would otherwise read and write the
	// machine's own ~/.config. termsetup.ConfigHome checks this before ever
	// falling back to $HOME, so this alone is enough - $HOME itself is left
	// real, which is what discover.go's ProjectsDir and fleet.go's own
	// ~/.wake fallback (reached here only under a scratch HOME) already assume.
	//
	// withoutTerminalDetectionEnv strips every variable internal/termsetup.Detect
	// or DetectMultiplexer reads, rather than overriding each with an empty
	// value: Detect's TERM_PROGRAM check is a value switch, so an empty override
	// works there, but KITTY_WINDOW_ID/WEZTERM_PANE/ALACRITTY_*/TMUX/STY are
	// presence checks, for which an *empty* env entry still counts as present -
	// appending "KITTY_WINDOW_ID=" would make a screen test report Kitty on a
	// machine that never set the variable at all. Without this a screen test run
	// from this developer's own Ghostty session renders the first-run notice in
	// every room it opens, which is a real behaviour change no screen test here
	// is asserting on - and it is what made TestTheRoomDrawsAWorkingLineOnARealScreen
	// flake under full-suite load.
	//
	// The notice is for every terminal on a machine that has not been told, so the
	// scratch config home carries the once-ever marker: a screen test is never the
	// machine's first launch.
	configHome := t.TempDir()
	if screenConfigHomeTold {
		if err := termsetup.MarkPromptSeen(configHome); err != nil {
			t.Fatalf("mark the first-run notice seen: %v", err)
		}
	}
	cmd.Env = append(withoutTerminalDetectionEnv(os.Environ()), "TERM=xterm-256color", "XDG_CONFIG_HOME="+configHome)
	cmd.Env = append(cmd.Env, screenTerminalEnv...)
	cmd.Env = append(cmd.Env, screenColourEnv...)
	cmd.Env = append(cmd.Env, home...)
	if testParentLeaseRead != nil {
		childFD := 3 + len(cmd.ExtraFiles)
		cmd.ExtraFiles = append(cmd.ExtraFiles, testParentLeaseRead)
		cmd.Env = testLeaseEnv(cmd.Env, childFD)
	}

	ptmx, err := pty.StartWithSize(cmd, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)})
	if err != nil {
		t.Fatalf("start wake in a pty: %v", err)
	}

	s := &screen{
		t:    t,
		cmd:  cmd,
		ptmx: ptmx,
		term: vt10x.New(vt10x.WithSize(cols, rows), vt10x.WithWriter(ptmx)),
		cols: cols,
		rows: rows,

		configHome: configHome,
	}

	go func() {
		br := bufio.NewReader(io.TeeReader(ptmx, &s.raw))
		for {
			if err := s.term.Parse(br); err != nil {
				return
			}
		}
	}()

	t.Cleanup(func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		_ = ptmx.Close()
		// The forked daemon outlives the client. With WAKE_SOCKET empty this reaches
		// only the scratch HOME's unnamed fleet; a named one ends by ⌃Q or the lease.
		stop := exec.Command(bin, "stop")
		stop.Env = cmd.Env
		stop.Dir = dir
		_ = stop.Run()
	})
	return s
}

// screenNesting and screenBranch are where a test that names no directory runs
// wake: a fixed path and branch shaped like a main checkout's, the shape the
// suite was written against, in a repository under a scratch home. Every screen
// draws the checkout's path and branch (the status bar, a banner), so a word in
// a worktree's name was a word every await and count read ("/resume" in
// fix/resume-plumbing-is-not-a-reply, "fork" in a worktree path).
const (
	screenNesting = "Documents/wake-public/cmd/wake"
	screenBranch  = "main"
)

// screenWorkspace makes that repository, and returns it with the HOME wake runs
// under: a fresh one resolved through symlinks, as the child's getcwd reports it,
// so the bar draws ~/…; or the test's own scratch HOME, left as the test spelled
// it (its sockets are sized to it), where the bar draws the whole path.
func screenWorkspace(t *testing.T) (dir, home string) {
	t.Helper()
	// One per test, so a second window's agents are under the HOME it draws by.
	if ws, ok := workspaces.Load(t); ok {
		w := ws.([2]string)
		return w[0], w[1]
	}
	home = os.Getenv("HOME")
	if !strings.HasPrefix(home, os.TempDir()) {
		resolved, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatalf("resolve the screen workspace's home: %v", err)
		}
		home = resolved
	}
	dir = filepath.Join(home, screenNesting)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("make the screen workspace: %v", err)
	}
	for _, args := range [][]string{{"init", "--quiet"}, {"symbolic-ref", "HEAD", "refs/heads/" + screenBranch}} {
		git := exec.Command("git", args...)
		git.Dir = dir
		// Without GIT_* a hook's GIT_DIR cannot point these at a real repository.
		git.Env = slices.DeleteFunc(os.Environ(), func(kv string) bool { return strings.HasPrefix(kv, "GIT_") })
		if out, err := git.CombinedOutput(); err != nil {
			t.Fatalf("git %v in the screen workspace: %v\n%s", args, err, out)
		}
	}
	workspaces.Store(t, [2]string{dir, home})
	t.Cleanup(func() { workspaces.Delete(t) })
	return dir, home
}

// workspaces is each running test's screenWorkspace: dir, then home.
var workspaces sync.Map

// underTempDir is whether path, resolved against dir as the child resolves it, is
// inside os.TempDir() once cleaned. Lexical: `..` cannot climb out, a symlink can.
func underTempDir(path, dir string) bool {
	if path == "" {
		return false
	}
	if !filepath.IsAbs(path) {
		base, err := filepath.Abs(dir)
		if err != nil {
			return false
		}
		path = filepath.Join(base, path)
	}
	rel, err := filepath.Rel(os.TempDir(), filepath.Clean(path))
	return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func testLeaseEnv(env []string, fd int) []string {
	prefix := testParentLeaseSourceEnv + "="
	out := make([]string, 0, len(env)+1)
	for _, entry := range env {
		if !strings.HasPrefix(entry, prefix) {
			out = append(out, entry)
		}
	}
	return append(out, fmt.Sprintf("%s=%d", testParentLeaseSourceEnv, fd))
}

// terminalDetectionVars is every variable internal/termsetup.Detect or
// DetectMultiplexer reads. Named once so startWakeIn's filter and any test
// that wants to opt back into a specific one (none does yet) share the list.
var terminalDetectionVars = []string{
	"TERM_PROGRAM", "WEZTERM_PANE", "KITTY_WINDOW_ID",
	"ALACRITTY_WINDOW_ID", "ALACRITTY_SOCKET", "ALACRITTY_LOG",
	"TMUX", "STY",
	"ZELLIJ", "NVIM", "VIM_TERMINAL", // cmd/wake's own reads (friends.go's embeddedTerminals)
}

// hostClipboardVars name the host's display, which picks the Linux clipboard tool
// (ui.nativeCommands): a drag released in a screen test must not reach the
// developer's own clipboard.
var hostClipboardVars = []string{"DISPLAY", "WAYLAND_DISPLAY"}

// withoutTerminalDetectionEnv drops every entry whose key is in
// terminalDetectionVars or hostClipboardVars, so a spawned wake reports
// internal/termsetup.Unknown with no multiplexer regardless of what the host
// running this suite happens to be. Filtering rather than overriding with an empty value matters for the
// presence-based checks (KITTY_WINDOW_ID and friends) - an empty override is
// still a present key, per startWakeIn's own comment.
func withoutTerminalDetectionEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, entry := range env {
		key, _, _ := strings.Cut(entry, "=")
		if !slices.Contains(terminalDetectionVars, key) && !slices.Contains(hostClipboardVars, key) {
			out = append(out, entry)
		}
	}
	return out
}

// startWakeInAConversation is `wake new`: an agent, and its conversation with
// the keys - which is what bare `wake` did on first run until openroom.go
// stopped opening a pane nobody had asked for.
//
// Nearly every test in this suite is about a conversation rather than about the
// front door, and each one used to reach one by being the first `wake` on a
// scratch socket. This is the verb that still means "an agent, and put me in
// it", so those tests kept exactly the state they were written against instead
// of gaining setup apiece. The ones that *are* about the front door call
// startWake directly - openroomscreen_unix_test.go, and the second window in
// the two reopen tests.
func startWakeInAConversation(t *testing.T, cols, rows int) *screen {
	t.Helper()
	return startWake(t, cols, rows, cmdNew)
}

// send writes raw key bytes, which is what a keyboard sends.
func (s *screen) send(keys string) {
	s.t.Helper()
	if _, err := s.ptmx.WriteString(keys); err != nil {
		s.t.Fatalf("write %q to the pty: %v", keys, err)
	}
}

// lines is the screen as text, one string per row, right-trimmed.
func (s *screen) lines() []string {
	rows, _ := s.frame()
	return rows
}

// frame is lines, and whether every row above the last is one frame's: Bubble
// Tea paints top to bottom and parks the cursor on the last row, and vt10x
// parses a frame across several lock holds (BUG-68). Outside the alt screen -
// before the TUI, after it exits - nothing paints frames. The one place that
// rule is.
func (s *screen) frame() (rows []string, whole bool) {
	s.term.Lock()
	defer s.term.Unlock()

	out := make([]string, s.rows)
	for y := range s.rows {
		var b strings.Builder
		for x := range s.cols {
			b.WriteRune(s.term.Cell(x, y).Char)
		}
		out[y] = strings.TrimRight(b.String(), " ")
	}
	return out, s.term.Mode()&vt10x.ModeAltScreen == 0 || s.term.Cursor().Y == s.rows-1
}

// awaitFrame waits for a whole frame ok accepts and returns its rows, so what
// the caller reads is the frame the wait saw rather than a later, partial one.
// Whole is frame's: every row above the last, never the notice row itself.
func (s *screen) awaitFrame(what string, ok func(rows []string) bool) []string {
	s.t.Helper()
	deadline := time.Now().Add(screenTimeout)
	for time.Now().Before(deadline) {
		if rows, whole := s.frame(); whole && ok(rows) {
			return rows
		}
		time.Sleep(20 * time.Millisecond)
	}
	_, whole := s.frame()
	s.t.Fatalf("no whole frame showed %s (the newest read was whole: %v).\n%s", what, whole, s.dump())
	return nil
}

// awaitAgentRow waits for a named agent's roster row on a whole frame: the daemon's
// report is what draws it. A string the keypress draws ("starting @robin…") is on
// screen before the agent exists, so a wait on it counts the roster too early.
func (s *screen) awaitAgentRow(name string) {
	s.t.Helper()
	s.awaitFrame("@"+name+"'s roster row", func(rows []string) bool {
		return slices.Contains(agentsIn(rows), name)
	})
}

// awaitManagerRow waits for the manager's row on a whole frame; before it,
// `/manager` reads "none" and spawns a second one, which the daemon refuses.
func (s *screen) awaitManagerRow() {
	s.t.Helper()
	s.awaitFrame("the manager's roster row", func(rows []string) bool {
		return slices.ContainsFunc(rosterNamesIn(rows), core.IsManager)
	})
}

func (s *screen) text() string { return strings.Join(s.lines(), "\n") }

// await blocks until want is on screen, and fails with the screen if it is not.
func (s *screen) await(want string) {
	s.t.Helper()
	deadline := time.Now().Add(screenTimeout)
	for time.Now().Before(deadline) {
		if strings.Contains(s.text(), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.t.Fatalf("%q never appeared on screen.\n%s", want, s.dump())
}

// awaitGone blocks until want is off screen, and fails with the screen if it
// is still there.
//
// The negative of await, and it exists because settle answers a different
// question. settle waits for the frame to stop moving, which is not the same
// as waiting for a verb to have finished: a notice line is the last thing the
// client knows, so the frame can be still while the roster it is drawn from is
// one report behind. An assertion about a string a *pending* verb will remove
// has to wait for the removal, not for quiet.
//
// Use settle for a string that should never appear at all - there is nothing
// to wait for there, and no amount of waiting would decide it.
//
// **Only meaningful once want is known to be on screen**, because this answers
// "is it gone now" rather than "did it appear and then leave": called before the
// string has ever been drawn it returns on the first poll and asserts nothing.
// Its one caller awaits "parked" before parking is asked for. Not the
// awaitGone(pid, within) in detach_unix_test.go, which waits on a process.
func (s *screen) awaitGone(want string) {
	s.t.Helper()
	deadline := time.Now().Add(screenTimeout)
	for time.Now().Before(deadline) {
		if !strings.Contains(s.text(), want) {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.t.Fatalf("%q never left the screen.\n%s", want, s.dump())
}

// awaitCount blocks until want is on screen exactly n times.
//
// The third member of the family, and the one whose absence has cost this
// package two flakes. await answers "has it appeared" and awaitGone "has it
// left"; neither can express what a *fan-out* needs. N agents are asked one
// thing, so the reply belongs on screen N times, and the first one arriving
// says nothing about the rest. Reaching for settle there asserts the count the
// moment the frame stops moving, which is after the first reply and not after
// the last - docs/notes/bugs.md BUG-7.
//
// **It waits for equality rather than for "at least n".** A count that
// overshoots is a real failure - a broadcast echoed twice, one agent answering
// into two panes - and a >= test passes over exactly that. So a deadline
// reached with too *many* on screen fails as loudly as too few, and the message
// says which it was.
//
// awaitGone's precondition, one shape over: this asks "is the count n now", so
// a caller that has not yet caused any of them and passes n=0 returns on the
// first poll having asserted nothing. Every caller today is waiting to reach a
// count it has already asked for.
func (s *screen) awaitCount(want string, n int) {
	s.t.Helper()
	deadline := time.Now().Add(screenTimeout)
	got := -1
	for time.Now().Before(deadline) {
		if got = strings.Count(s.text(), want); got == n {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	s.t.Fatalf("%q is on screen %d times, want %d.\n%s", want, got, n, s.dump())
}

// settle waits for the frame to stop changing, for assertions about what is
// *not* there - which no amount of waiting for a string can decide. It returns
// the rows it settled on, and returns only on a whole frame (frame's sense):
// two equal reads of half a paint are a stall, not quiet.
func (s *screen) settle() []string {
	s.t.Helper()
	prev := ""
	for deadline := time.Now().Add(screenTimeout); time.Now().Before(deadline); {
		time.Sleep(80 * time.Millisecond)
		rows, whole := s.frame()
		now := strings.Join(rows, "\n")
		if whole && now == prev {
			return rows
		}
		prev = now
	}
	s.t.Fatalf("the frame never settled.\n%s", s.dump())
	return nil
}

// click presses the left button at a cell, in the SGR encoding, whose
// coordinates are 1-based.
func (s *screen) click(x, y int) {
	s.t.Helper()
	s.send(fmt.Sprintf("\x1b[<0;%d;%dM", x+1, y+1))
	s.send(fmt.Sprintf("\x1b[<0;%d;%dm", x+1, y+1))
}

// rosterNames reads the activity sidebar off the screen, in the order it is
// drawn - which is attention order, and is what ↑↓ walks.
func (s *screen) rosterNames() []string { return rosterNamesIn(s.lines()) }

// rosterNamesIn is rosterNames over rows already read.
func rosterNamesIn(rows []string) []string {
	var out []string
	for _, line := range rows {
		if m := rosterRow.FindStringSubmatch(line); m != nil {
			out = append(out, m[1])
		}
	}
	return out
}

// Anchored on the sidebar's own left border (or the start of the dump) rather
// than on the glyph alone: `·` is also StateEnded's own state glyph, but it is
// bare in the room's own target line too - "→ @robin · direct" - which a
// fresh `/new` now leaves drawn (see starts.go's draftMention), and an
// unanchored match read "direct" off that line as a roster row. A member is
// drawn between its box's walls, so a row starts with the divider and then the
// left wall - requiring that adjacency is exact rather than heuristic.
var rosterRow = regexp.MustCompile(`(?:^|│)│ [●◐○▪·] ([a-z][a-z0-9-]*)`)

// rosterHeader is a channel header row in the sidebar: a team's top edge, anchored
// on the divider for rosterRow's reason. `no team` has a space, so it is never one.
var rosterHeader = regexp.MustCompile(`(?:^|│)╭─+ ([a-z][a-z0-9_-]*) ─`)

// rosterAllRule is the all row: a plain rule, `all · N`, no corners.
var rosterAllRule = regexp.MustCompile(`(?:^|│)─+ (all) · \d+ ─`)

// allRow is the screen row drawing the all rule, or -1 once it has scrolled away.
func (s *screen) allRow() int { return s.rowOf("─ all · ") }

// rosterStops is every sidebar row ⇧↑↓ stops on, in the order it walks them:
// agents by name and channel headers as "── <name>".
func (s *screen) rosterStops() []string {
	var out []string
	for _, line := range s.lines() {
		if m := rosterRow.FindStringSubmatch(line); m != nil {
			out = append(out, m[1])
		} else if m := rosterHeader.FindStringSubmatch(line); m != nil {
			out = append(out, "── "+m[1])
		} else if m := rosterAllRule.FindStringSubmatch(line); m != nil {
			out = append(out, "── "+m[1])
		}
	}
	return out
}

// agentsOnRoster is every roster row that is not the manager, in screen order.
//
// Every room starts a manager now, so a test that made two agents sees three
// rows. The service is filtered out rather than counted, because what these
// tests set up is agents and what they assert about is agents; asserting on
// three would be asserting on a number rather than on a fleet.
func agentsOnRoster(s *screen) []string { return agentsIn(s.lines()) }

// agentsIn is agentsOnRoster over rows already read.
func agentsIn(rows []string) []string {
	var out []string
	for _, name := range rosterNamesIn(rows) {
		if !core.IsManager(name) { // the manager is drawn as manager-<fleet>
			out = append(out, name)
		}
	}
	return out
}

// pickRoster walks the roster cursor from one named row onto another with ⇧↓ -
// the roster's key since plain ↑↓ took Claude Code's prompt-history recall.
//
// The count is read off the screen rather than assumed to be one. Three things
// made "⇧↓ to the other agent" stop naming a row a test can predict: every room
// holds a manager as well as the agents a test made, and it sits among them in
// arrival order - Roster.Move **wraps**, so ⇧↑ from the top row, a no-op while a
// roster had a single row, now lands on the service instead - and the channel
// headers are rows the cursor stops on too.
func (s *screen) pickRoster(from, to string) {
	s.t.Helper()
	rows := s.rosterStops()
	at, want := slices.Index(rows, from), slices.Index(rows, to)
	if at < 0 || want < 0 {
		s.t.Fatalf("the roster is %v and has no row for %q or %q.\n%s", rows, from, to, s.dump())
	}
	for range ((want-at)%len(rows) + len(rows)) % len(rows) {
		s.send("\x1b[1;2B") // ⇧↓
	}
	s.settle()
}

// openAgent opens one agent's conversation by clicking its roster row.
//
// By name rather than ⌃D on whoever ranks first: a fleet of equally idle agents
// is ranked stably, so the top row is whatever order the daemon's own map
// happened to iterate in when it assembled the report - and the manager is in
// that draw now. ⌃D on "the first one" was a coin flip the moment the room
// started seating a service.
func (s *screen) openAgent(name string) {
	s.t.Helper()
	row := s.rowOf("○ " + name)
	if row < 0 {
		s.t.Fatalf("no roster row for %q.\n%s", name, s.dump())
	}
	s.click(s.cols-3, row)
	s.await("@" + name)
}

// paneRows is the screen's rows without the right sidebar. The sidebar's boxes
// open with ╭ and close with ╰, as every composer's do, so a test that finds a
// composer by its corner reads the rows of the panes only. A window narrower than
// the sidebar's breakpoint draws none, and one with the roster closed (⌃R) has
// nothing to cut: nothing that looks for a pane's corners is run in that state.
func paneRows(s *screen) []string { return paneRowsOf(s.lines(), s.cols) }

// paneRowsOf is paneRows over rows already read.
func paneRowsOf(rows []string, cols int) []string {
	if cols < sidebarShownColumns {
		return rows
	}
	return leftOf(rows, cols)
}

// sidebarShownColumns is the window width from which the sidebar is drawn -
// ui.sidebarsHideColumns, spelled here because internal/ui does not export it.
const sidebarShownColumns = 100

// rowOf is the first screen row containing text, or -1.
func (s *screen) rowOf(text string) int { return rowIn(s.lines(), text) }

// rowIn is rowOf over rows already read.
func rowIn(rows []string, text string) int {
	for y, line := range rows {
		if strings.Contains(line, text) {
			return y
		}
	}
	return -1
}

// resize is a window drag: the kernel signals the child and the emulator has to
// be told too, or the assertion is against a grid nobody is drawing on.
func (s *screen) resize(cols, rows int) {
	s.t.Helper()
	if err := pty.Setsize(s.ptmx, &pty.Winsize{Cols: uint16(cols), Rows: uint16(rows)}); err != nil {
		s.t.Fatalf("resize the pty: %v", err)
	}
	s.term.Resize(cols, rows)
	s.cols, s.rows = cols, rows
}

// agentName reads the handle out of the conversation's own composer border,
// which is where the pane's name is drawn. The pool assigns it, so a test
// cannot know it in advance. Read from the whole frame that drew it: a border
// can be on screen before the name on it is.
func (s *screen) agentName() string {
	s.t.Helper()
	name := ""
	s.awaitFrame("a conversation name on a composer border", func(rows []string) bool {
		for _, line := range paneRowsOf(rows, s.cols) {
			if m := paneTitle.FindStringSubmatch(line); m != nil && strings.Contains(line, "╭") {
				name = m[1]
				return true
			}
		}
		return false
	})
	return name
}

var paneTitle = regexp.MustCompile(`@([a-z][a-z0-9-]*) `)

// dump renders the screen with a column ruler, for failure messages. A layout
// bug is unreadable without one.
func (s *screen) dump() string {
	var b strings.Builder
	fmt.Fprintf(&b, "--- %dx%d ---\n", s.cols, s.rows)
	for y, line := range s.lines() {
		fmt.Fprintf(&b, "%2d|%s\n", y, line)
	}
	return b.String()
}
