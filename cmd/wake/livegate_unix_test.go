//go:build live && unix

// The release gate's scripted scenarios: the bugs the v0.1.20 live QA found by
// hand (docs/release-qa.md), each driven through the real binary and a real
// claude and asserted on the screen. Run by `make live`, never by `make ci`.
//
// The setup they share, because a live test that goes wrong goes wrong on the
// operator's own machine:
//
//   - The fleet is a fresh scratch socket, always: an inherited WAKE_SOCKET (a Wake
//     session exports its own fleet's) is replaced, and one near ~/.wake is refused.
//   - ANTHROPIC*, CLAUDE* and CMUX* are dropped, so an API key cannot bill. The
//     login lives in the real HOME, the one thing left alone.
//   - The model is WAKE_LIVE_MODEL (a full id; Sonnet) at low effort, and the
//     transcripts are read back: a turn on another model fails the test.
//   - The transcripts and session-env of every session the run started, parked
//     ones included, are removed (kept when the test failed, for the diagnosis),
//     and a process still carrying one of their ids is reported. A go test
//     timeout skips every cleanup: `wake status` on the scratch socket and `ps` say what is left.

package main

import (
	"cmp"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/daemon"
)

const (
	// liveModelEnv names the model every live agent runs on; Sonnet at low effort
	// is the standing choice, and the model check below holds a run to it.
	liveModelEnv     = "WAKE_LIVE_MODEL"
	defaultLiveModel = "claude-sonnet-5-5"
	liveEffort       = "low"

	// liveIdleLinger is how long a turn is watched for after it should be over.
	liveIdleLinger = 8 * time.Second
)

// liveScrubbed is the prefixes of the variables a live run must not inherit.
var liveScrubbed = []string{"ANTHROPIC", "CLAUDE", "CMUX"}

// sessionUUID is the shape of an id Wake minted; anything else is never used to
// name a file to delete or a process to signal.
var sessionUUID = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func liveModel() string { return cmp.Or(os.Getenv(liveModelEnv), defaultLiveModel) }

// liveEnv gives a test the recipe's environment: scrubbed, pinned to the live
// model, SAFE_MODE (no MCP server starts, so a turn costs only its tokens) and a
// fresh scratch fleet. It returns that fleet's socket.
func liveEnv(t *testing.T) string {
	t.Helper()
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if slices.ContainsFunc(liveScrubbed, func(p string) bool { return strings.HasPrefix(key, p) }) {
			t.Setenv(key, "") // registers the restore
			if err := os.Unsetenv(key); err != nil {
				t.Fatalf("drop %s: %v", key, err)
			}
		}
	}
	if model := liveModel(); !strings.HasPrefix(model, "claude-") {
		t.Fatalf("%s=%q is not a full model id (claude-...): transcripts record full ids, and the model check reads them", liveModelEnv, model)
	}
	t.Setenv("ANTHROPIC_MODEL", liveModel())
	t.Setenv("CLAUDE_CODE_EFFORT_LEVEL", liveEffort)
	t.Setenv("CLAUDE_CODE_SAFE_MODE", "1")
	socket := tempSocket(t)
	t.Setenv("WAKE_SOCKET", socket)
	refuseARealFleet(t, socket)
	return socket
}

// refuseARealFleet fails the test before anything starts unless the scratch
// socket is under the temp directory and outside ~/.wake.
func refuseARealFleet(t *testing.T, socket string) {
	t.Helper()
	home, _ := os.UserHomeDir()
	switch {
	case !underTempDir(socket, ""):
		t.Fatalf("the scratch socket %q is not under the temp directory", socket)
	case home != "" && strings.HasPrefix(socket, filepath.Join(home, ".wake")+string(filepath.Separator)):
		t.Fatalf("the scratch socket %q is inside ~/.wake, the operator's real fleet", socket)
	}
}

// liveRun is one scenario's record of what it started, for the checks and the
// removals that run after it.
type liveRun struct {
	socket string
	ids    []string
}

// newLiveRun sets the environment up and registers the end-of-test checks. It is
// called first, so its cleanup runs last: after the clients are killed and the
// fleet is stopped.
func newLiveRun(t *testing.T) *liveRun {
	t.Helper()
	withRealAgent(t)
	r := &liveRun{socket: liveEnv(t)}
	t.Cleanup(func() { r.finish(t) })
	return r
}

// start is startWakeIn at the live size. It notes the sessions the fleet holds
// just before the window is closed, while the daemon can still say.
func (r *liveRun) start(t *testing.T, dir string, args ...string) *screen {
	t.Helper()
	if got := os.Getenv("WAKE_SOCKET"); got != r.socket {
		t.Fatalf("WAKE_SOCKET is %q, not this run's scratch socket %q: a live run never uses another fleet", got, r.socket)
	}
	s := startWakeIn(t, dir, liveCols, liveRows, args...)
	t.Cleanup(r.note)
	return s
}

// note adds every session the fleet holds, live or parked, to the run's. The
// daemon's own report is asked: a session parked by hand has left its roster file.
func (r *liveRun) note() {
	st, err := daemon.Status(r.socket)
	if err != nil {
		return
	}
	for _, row := range slices.Concat(st.Sessions, st.Parked) {
		if sessionUUID.MatchString(row.ID) && !slices.Contains(r.ids, row.ID) {
			r.ids = append(r.ids, row.ID)
		}
	}
}

// liveProjectRoot holds the scratch directories agents run in: short, because a
// pane's status bar gives its path the room its labels need, and the temp
// directory of a Mac is eighty characters long.
const liveProjectRoot = "/tmp"

// liveProject is a scratch directory for an agent to run in, removed with the test.
func liveProject(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp(liveProjectRoot, "wl")
	if err != nil {
		t.Fatalf("make a project directory: %v", err)
	}
	t.Cleanup(func() {
		if err := os.RemoveAll(dir); err != nil {
			t.Errorf("remove %s: %v", dir, err)
		}
	})
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatalf("resolve the project directory: %v", err)
	}
	return resolved
}

// startLiveAgent is `wake new <name>`: a fleet, an agent and its conversation
// with the keys, on the live model, idle.
func startLiveAgent(t *testing.T, r *liveRun, name string) *screen {
	t.Helper()
	s := r.start(t, liveProject(t), cmdNew, name, "--max-budget-usd", liveBudget)
	if got := s.agentName(); got != name {
		t.Fatalf("`wake new %s` opened a conversation with @%s.\n%s", name, got, s.dump())
	}
	liveIdle(t, s)
	return s
}

// liveReply sends text where the keys are, waits for a reply carrying want (a
// string the text never spells) and then for the turn to be over.
func liveReply(t *testing.T, s *screen, text, want string) {
	t.Helper()
	s.send(text + "\r")
	if !awaitLive(t, s, "the reply to "+strconv.Quote(text), want) {
		t.FailNow()
	}
	liveIdle(t, s)
}

// The glyphs a sidebar row wears: idle, or idle with a finished turn the window
// watched (✔); working, which is a heartbeat frame that turns over; parked by hand.
const (
	idleGlyphs    = "○✔"
	workingGlyphs = "◐·✢✳✶✻✽"
	parkedGlyphs  = "▪"
)

// rosterGlyphRow is a sidebar row: its state glyph, then the agent's name.
var rosterGlyphRow = regexp.MustCompile(`│ ([●◐○▪◌·!✔✢✳✶✻✽]) ([a-z][a-z0-9-]*)`)

// rosterRowOf is the screen row and the state glyph of agent name's sidebar row.
func rosterRowOf(s *screen, name string) (y int, glyph string, ok bool) {
	for y, line := range s.lines() {
		for _, m := range rosterGlyphRow.FindAllStringSubmatch(line, -1) {
			if m[2] == name {
				return y, m[1], true
			}
		}
	}
	return 0, "", false
}

// awaitRosterState waits for agent name's sidebar row to wear one of glyphs.
func awaitRosterState(t *testing.T, s *screen, name, glyphs string) {
	t.Helper()
	for deadline := time.Now().Add(liveTimeout); time.Now().Before(deadline); time.Sleep(100 * time.Millisecond) {
		if _, g, ok := rosterRowOf(s, name); ok && strings.Contains(glyphs, g) {
			return
		}
	}
	_, g, _ := rosterRowOf(s, name)
	t.Fatalf("@%s's row never wore one of %q (it wears %q).\n%s", name, glyphs, g, s.dump())
}

// openRosterAgent clicks agent name's sidebar row, whatever state it is in:
// openAgentAny's pattern has no ✔, the mark a finished turn leaves on the row.
func openRosterAgent(t *testing.T, s *screen, name string) {
	t.Helper()
	y, _, ok := rosterRowOf(s, name)
	if !ok {
		t.Fatalf("no sidebar row for @%s.\n%s", name, s.dump())
	}
	s.click(s.cols-3, y)
	s.settle()
}

// logFrame writes the screen as -v shows it: the frames are what a person reads,
// so a green run proves only what they say. Blank rows are left out.
func logFrame(t *testing.T, s *screen, what string) {
	t.Helper()
	var b strings.Builder
	for y, row := range s.lines() {
		if row = strings.TrimRight(row, " "); row != "" {
			fmt.Fprintf(&b, "%2d|%s\n", y, row)
		}
	}
	t.Logf("%s\n%s", what, b.String())
}

// conversationOpen is whether a conversation with agent name is drawn: its
// composer's top border names it.
func conversationOpen(s *screen, name string) bool {
	return regexp.MustCompile(`╭─+ @` + regexp.QuoteMeta(name) + `[ ·]`).MatchString(s.text())
}

// closeConversation is ⌃W over agent name's conversation, and the wait for main
// chat to hold the keys: it is on screen all along, so it cannot be what is waited on.
func closeConversation(t *testing.T, s *screen, name string) {
	t.Helper()
	s.send("\x17") // ⌃W
	for deadline := time.Now().Add(screenTimeout); conversationOpen(s, name); time.Sleep(50 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("⌃W left @%s's conversation open.\n%s", name, s.dump())
		}
	}
	s.settle()
}

// liveIdle waits for no agent to be working, and for the frame to settle.
func liveIdle(t *testing.T, s *screen) {
	t.Helper()
	if !gone(s, "working", liveTimeout) {
		t.Fatalf("an agent was still working after %s.\n%s", liveTimeout, s.dump())
	}
	s.settle()
}

// liveTranscript reads the transcript of session id from the real HOME.
func liveTranscript(t *testing.T, id string) string {
	t.Helper()
	for deadline := time.Now().Add(liveTimeout); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		if path, ok := transcriptPath(id); ok {
			if raw, err := os.ReadFile(path); err == nil {
				return string(raw)
			}
		}
	}
	t.Fatalf("no transcript for session %s within %s", id, liveTimeout)
	return ""
}

// transcriptPath finds a session's transcript under the real HOME's claude
// projects, by id, whatever directory the session ran in.
func transcriptPath(id string) (string, bool) {
	if !sessionUUID.MatchString(id) {
		return "", false
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", false
	}
	found, _ := filepath.Glob(filepath.Join(home, ".claude", "projects", "*", id+".jsonl"))
	if len(found) != 1 {
		return "", false
	}
	return found[0], true
}

// finish is the end of a run: nothing left running, every turn on the live
// model, and the sessions' files gone from the operator's ~/.claude.
func (r *liveRun) finish(t *testing.T) {
	t.Helper()
	if st, err := daemon.Status(r.socket); err != nil || st.Running {
		t.Errorf("the scratch fleet's daemon is still running after the test (status error %v)", err)
	}
	r.reportLeftovers(t)
	for _, id := range r.ids {
		r.checkModel(t, id)
		if path, ok := transcriptPath(id); ok && t.Failed() {
			t.Logf("kept for the diagnosis (delete it when done): %s", path)
			continue
		}
		forgetSession(t, id)
	}
}

// reportLeftovers fails the test for each agent process still started with one
// of the run's session ids, and signals it: the id is the run's own, minted by Wake.
func (r *liveRun) reportLeftovers(t *testing.T) {
	t.Helper()
	for deadline := time.Now().Add(10 * time.Second); ; time.Sleep(250 * time.Millisecond) {
		left := r.leftovers()
		if len(left) == 0 {
			return
		}
		if time.Now().After(deadline) {
			for _, pid := range left {
				t.Errorf("process %d outlived the fleet it was started by", pid)
				_ = syscall.Kill(pid, syscall.SIGKILL)
			}
			return
		}
	}
}

func (r *liveRun) leftovers() []int {
	out, err := exec.Command("ps", "-axo", "pid=,command=").Output()
	if err != nil {
		return nil
	}
	var pids []int
	for line := range strings.SplitSeq(string(out), "\n") {
		pid, cmd, _ := strings.Cut(strings.TrimSpace(line), " ")
		n, err := strconv.Atoi(pid)
		if err == nil && slices.ContainsFunc(r.ids, func(id string) bool {
			return slices.ContainsFunc(core.SessionArgvMarkers(id), func(m string) bool { return strings.Contains(cmd, m) })
		}) {
			pids = append(pids, n)
		}
	}
	return pids
}

// assistantModel is the model an assistant record on disk names.
var assistantModel = regexp.MustCompile(`"model":"([^"]+)"`)

// checkModel fails the test if any assistant turn of session id ran on a model
// other than the live one (a synthetic record is claude's own).
func (r *liveRun) checkModel(t *testing.T, id string) {
	t.Helper()
	path, ok := transcriptPath(id)
	if !ok {
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return
	}
	for line := range strings.SplitSeq(string(raw), "\n") {
		if !strings.Contains(line, `"type":"assistant"`) {
			continue
		}
		if m := assistantModel.FindStringSubmatch(line); m != nil && m[1] != "<synthetic>" && !strings.HasPrefix(m[1], liveModel()) {
			t.Errorf("session %s ran a turn on %q, not %q: the run cost more than a live gate should", id, m[1], liveModel())
			return
		}
	}
}

// forgetSession deletes a session's transcript, its tool-result directory and
// its session-env directory from the real HOME, and its project directory when
// that is left empty - the only things a run puts in ~/.claude.
func forgetSession(t *testing.T, id string) {
	t.Helper()
	home, err := os.UserHomeDir()
	if err != nil || !sessionUUID.MatchString(id) {
		return
	}
	if path, ok := transcriptPath(id); ok {
		dir := filepath.Dir(path)
		for _, p := range []string{path, filepath.Join(dir, id)} {
			if err := os.RemoveAll(p); err != nil {
				t.Errorf("remove %s: %v", p, err)
			}
		}
		_ = os.Remove(dir) // only while empty
	}
	if err := os.RemoveAll(filepath.Join(home, ".claude", "session-env", id)); err != nil {
		t.Errorf("remove the session-env of %s: %v", id, err)
	}
}
