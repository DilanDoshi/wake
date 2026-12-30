package daemon

// /usage over the socket: held figures at once, then claude's own /usage from a
// one-shot - this test binary, told apart by the --safe-mode in its argv.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	spenderScript    = "spender"
	fakeUsageEnv     = "WAKE_FAKE_USAGE"       // one of the usageMode* values; "" replays usage.jsonl
	fakeUsageRunsEnv = "WAKE_FAKE_USAGE_COUNT" // a file each run appends a line to

	usageModeTurn    = "turn"
	usageModeHang    = "hang"
	usageModeNoLogin = "nologin"
	usageModeHeld    = "held"
	// A model turn that then fails the run, or hangs it, and a run that leaves
	// a child holding its stdout.
	usageModeTurnFail = "turnfail"
	usageModeMidTurn  = "midturn"
	usageModeChild    = "child"

	// fakeRestoredEnv is the total a resumed spender opens with, and
	// fakeChildPIDEnv where the child mode writes its child's pid.
	fakeRestoredEnv = "WAKE_FAKE_RESTORED"
	fakeChildPIDEnv = "WAKE_FAKE_CHILD_PID"

	// spenderStep is the output tokens each of a spender's turns adds, and
	// spenderInherited what a forked one opens with (cost-state.jsonl's total).
	spenderStep      = 5
	spenderInherited = 16
)

func fakeUsageOneShot() int {
	if path := os.Getenv(fakeUsageRunsEnv); path != "" {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
		if err == nil {
			_, _ = fmt.Fprintln(f, "run")
			_ = f.Close()
		}
	}
	if !strings.Contains(readAll(os.Stdin), "/usage") {
		return 2
	}
	switch os.Getenv(fakeUsageEnv) {
	case usageModeTurn:
		fmt.Println(`{"type":"result","subtype":"success","num_turns":1,"result":"Sure."}`)
	case usageModeHang:
		time.Sleep(lingerFor)
	case usageModeTurnFail:
		fmt.Println(realModelFrame)
		fmt.Println(`{"type":"result","subtype":"error_during_execution","num_turns":1,"result":""}`)
		return 1
	case usageModeMidTurn:
		fmt.Println(realModelFrame)
		time.Sleep(lingerFor)
	case usageModeChild:
		child := exec.Command("sleep", "30")
		child.Stdout = os.Stdout
		if err := child.Start(); err != nil {
			return 2
		}
		_ = os.WriteFile(os.Getenv(fakeChildPIDEnv), []byte(fmt.Sprint(child.Process.Pid)), 0o600)
		emitLines(readFixture("usage.jsonl"))
	case usageModeNoLogin:
		emitLines(readFixture("usage-nologin.jsonl"))
	case usageModeHeld:
		for start := time.Now(); time.Since(start) < lingerFor; time.Sleep(10 * time.Millisecond) {
			if _, err := os.Stat(os.Getenv(fakeOneShotGateEnv)); err == nil {
				break
			}
		}
		emitLines(readFixture("usage.jsonl"))
	default:
		emitLines(readFixture("usage.jsonl"))
	}
	return 0
}

// realModelFrame is an answer from a model rather than claude's local reply.
const realModelFrame = `{"type":"assistant","message":{"model":"claude-sonnet-5-5","content":[{"type":"text","text":"Sure."}]}}`

// fakeSpender advertises /usage and reports a running total on every turn, as
// claude does: a /clear starts a new conversation counted from nothing, and a
// fork opens with its source's.
func fakeSpender(sid string) int {
	if sid == "" {
		sid = argValue(os.Args, "--resume")
	}
	total := 0
	if slices.Contains(os.Args, "--fork-session") {
		total = spenderInherited
	} else if slices.Contains(os.Args, "--resume") {
		total, _ = strconv.Atoi(os.Getenv(fakeRestoredEnv))
	}
	initLine := func() {
		fmt.Printf(`{"type":"system","subtype":"init","session_id":%q,"model":"claude-sonnet-5-5","slash_commands":["usage"]}`+"\n", sid)
	}
	result := func(turns int) {
		fmt.Printf(`{"type":"result","subtype":"success","session_id":%q,"num_turns":%d,"result":"ok",`+
			`"usage":{"output_tokens":%d},"modelUsage":{"claude-sonnet-5-5":{"outputTokens":%d,"contextWindow":200000}}}`+"\n",
			sid, turns, spenderStep, total)
	}
	for line := range stdinLines() {
		switch {
		case strings.Contains(line, `"type":"control_request"`):
		case strings.Contains(line, `"text":"/model"`):
			// A reply the daemon swallows, then its end; a bare result reaches clients
			// as a turn end, and turn() counted it as the turn's own.
			emitLocalReply(sid, "Current model: claude-sonnet-5-5")
		case strings.Contains(line, `"text":"/rename`):
			result(0)
		case strings.Contains(line, clearCommand):
			fmt.Printf(`{"type":"conversation_reset","session_id":%q,"new_conversation_id":%q}`+"\n", sid, uuid.NewString())
			sid, total = uuid.NewString(), 0
			initLine()
			result(0)
		default:
			initLine()
			total += spenderStep
			result(1)
		}
	}
	return 0
}

// spenders fakes claude: agents that spend, and a one-shot in mode.
func spenders(t *testing.T, mode string) (runs func() int) {
	t.Helper()
	replayingClaudeOnPath(t, spenderScript)
	t.Setenv(fakeUsageEnv, mode)
	path := filepath.Join(t.TempDir(), "runs")
	t.Setenv(fakeUsageRunsEnv, path)
	return func() int {
		b, _ := os.ReadFile(path)
		return strings.Count(string(b), "run")
	}
}

// turn sends one line and waits for its result.
func turn(c *testClient, id, text string) {
	c.t.Helper()
	before := resultsSeen(c, id)
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: id, Text: text})
	c.await("the turn's end", func(rpc.Frame) bool { return resultsSeen(c, id) > before })
}

func resultsSeen(c *testClient, id string) int {
	n := 0
	for _, f := range c.seen {
		if f.Kind == rpc.FrameEvent && f.SessionID == id && f.Event != nil && f.Event.Kind == core.KindTurnEnd {
			n++
		}
	}
	return n
}

// statusSessions is a report frame's sessions.
func statusSessions(f rpc.Frame) []rpc.SessionStatus {
	if f.Status == nil {
		return nil
	}
	return f.Status.Sessions
}

// usageReplies are the next replies to one ask, up to the one not checking.
func usageReplies(c *testClient) []rpc.UsageReport {
	c.t.Helper()
	c.send(rpc.Frame{Kind: rpc.FrameUsage})
	var out []rpc.UsageReport
	for {
		f := c.await("a usage reply", func(f rpc.Frame) bool { return f.Kind == rpc.FrameUsageReply })
		if f.Usage == nil {
			c.t.Fatal("a usage reply carried no report")
		}
		out = append(out, *f.Usage)
		if !f.Usage.Plan.Checking {
			return out
		}
	}
}

// agentIn is id's row in a report.
func agentIn(r rpc.UsageReport, id string) (rpc.AgentUsage, int) {
	for _, a := range r.Agents {
		if a.SessionID != id {
			continue
		}
		out := 0
		for _, m := range a.Spend {
			out += m.Output
		}
		return a, out
	}
	return rpc.AgentUsage{}, 0
}

// The first reply is what the daemon holds, at once; the second is after
// claude's /usage, whose session reading also reaches the roster's bar.
func TestUsageAnswersAtOnceAndAgainOnceClaudeHasRead(t *testing.T) {
	spenders(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	turn(c, idAlpha, "hello")

	got := usageReplies(c)
	if len(got) != 2 || !got[0].Plan.Checking || got[0].Plan.Week != nil {
		t.Fatalf("replies = %+v, want one checking and one read", got)
	}
	read := got[1].Plan
	if read.Week == nil || read.Week.Percent != 32 || read.Session == nil || read.Session.Percent != 34 ||
		len(read.Models) != 1 || read.Models[0].Name != "Fable" || read.Models[0].Percent != 1 || read.ReadAt.IsZero() || read.Problem != "" {
		t.Fatalf("plan = %+v (week %+v session %+v)", read, read.Week, read.Session)
	}
	c.await("a status naming the session reading", func(f rpc.Frame) bool {
		return f.Status != nil && f.Status.SessionUsage != nil && f.Status.SessionUsage.Percent == 34
	})
}

// One row per live agent: a /clear keeps what came before it, and a park and
// wake - which files the agent under its new conversation - keeps it all.
func TestUsageKeepsAnAgentsTotalThroughAClearAndAWake(t *testing.T) {
	spenders(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	turn(c, idAlpha, "one")
	turn(c, idAlpha, "two")
	turn(c, idAlpha, clearCommand)
	turn(c, idAlpha, "three")

	row, out := agentIn(usageReplies(c)[0], idAlpha)
	if row.Turns != 3 || out != 3*spenderStep {
		t.Fatalf("turns %d output %d, want 3 and %d", row.Turns, out, 3*spenderStep)
	}

	c.send(rpc.Frame{Kind: rpc.FramePark, SessionID: idAlpha})
	var conversation string
	c.await("the park", func(f rpc.Frame) bool {
		for _, s := range statusSessions(f) {
			if s.ID == idAlpha && s.State == rpc.StateParked {
				conversation = s.Conversation
				return true
			}
		}
		return false
	})
	if got := usageReplies(c)[0]; len(got.Agents) != 0 {
		t.Errorf("a parked agent is listed: %+v", got.Agents)
	}
	c.send(rpc.Frame{Kind: rpc.FrameWake, SessionID: conversation})
	c.await("the wake", func(f rpc.Frame) bool {
		for _, s := range statusSessions(f) {
			if s.ID == conversation && s.State == rpc.StateIdle {
				return true
			}
		}
		return false
	})
	if row, out := agentIn(usageReplies(c)[0], conversation); row.Turns != 3 || out != 3*spenderStep {
		t.Fatalf("after the wake: turns %d output %d, want 3 and %d", row.Turns, out, 3*spenderStep)
	}
}

// A fork's claude opens with its source's total, which the source already counts.
func TestAForkIsNotChargedWithWhatItInherited(t *testing.T) {
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "transcript", "cost-state.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	spenders(t, "")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	turn(c, idAlpha, "hello")
	dir := filepath.Join(projects, "-tmp-p")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, idAlpha+".jsonl"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	c.send(rpc.Frame{Kind: rpc.FrameFork, SessionID: idBeta, ParentID: idAlpha})
	c.await("the fork", func(f rpc.Frame) bool {
		for _, s := range statusSessions(f) {
			if s.ID == idBeta && s.State == rpc.StateIdle {
				return true
			}
		}
		return false
	})
	turn(c, idBeta, "more")

	// The inheritance is read off the source's transcript behind the launch.
	deadline := time.Now().Add(5 * time.Second)
	for {
		time.Sleep(20 * time.Millisecond)
		_, out := agentIn(usageReplies(c)[0], idBeta)
		if out == spenderStep {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("the fork's output = %d, want %d: its own turn and nothing inherited", out, spenderStep)
		}
	}
}

// A one-shot that ran a model turn is not the local command recorded, so this
// daemon runs no more of them.
func TestAUsageOneShotThatTookATurnIsNotRunAgain(t *testing.T) {
	runs := spenders(t, usageModeTurn)
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	turn(c, idAlpha, "hello")
	for range 2 {
		got := usageReplies(c)
		last := got[len(got)-1].Plan
		if last.Week != nil || last.Problem == "" {
			t.Fatalf("plan = %+v, want no reading and a problem", last)
		}
	}
	if n := runs(); n != 1 {
		t.Fatalf("the one-shot ran %d times, want 1", n)
	}
}

func TestAHungUsageOneShotIsEndedAndSaidSo(t *testing.T) {
	usageDeadline = 200 * time.Millisecond
	t.Cleanup(func() { usageDeadline = defaultUsageDeadline })
	spenders(t, usageModeHang)
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	turn(c, idAlpha, "hello")
	got := usageReplies(c)
	if last := got[len(got)-1].Plan; last.Problem == "" || last.Checking {
		t.Fatalf("plan = %+v, want a problem and no run left", last)
	}
}

// With no agent offering /usage a claude that does not know it is never run.
func TestNoUsageRunWithoutAnAgentThatOffersIt(t *testing.T) {
	runs := spenders(t, "")
	d := startDaemon(t)
	got := usageReplies(attach(t, d.socket))
	if len(got) != 1 || got[0].Plan.Checking || got[0].Plan.Problem == "" {
		t.Fatalf("replies = %+v, want one that says why", got)
	}
	if n := runs(); n != 0 {
		t.Fatalf("the one-shot ran %d times with no agent offering /usage", n)
	}
}

func TestALoginWithNoPlanSaysSo(t *testing.T) {
	spenders(t, usageModeNoLogin)
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	turn(c, idAlpha, "hello")
	got := usageReplies(c)
	if last := got[len(got)-1].Plan; last.Problem != noPlanProblem || last.Week != nil {
		t.Fatalf("plan = %+v, want %q", last, noPlanProblem)
	}
}

// Every window that asks while a run is in flight is answered by that run.
func TestOneRunAnswersEveryAsker(t *testing.T) {
	release := filepath.Join(t.TempDir(), "go")
	t.Setenv(fakeOneShotGateEnv, release)
	runs := spenders(t, usageModeHeld)
	d := startDaemon(t)
	first, second := attach(t, d.socket), attach(t, d.socket)
	first.spawn(idAlpha, "sydney")
	turn(first, idAlpha, "hello")
	for _, c := range []*testClient{first, second, first} {
		c.send(rpc.Frame{Kind: rpc.FrameUsage})
		c.await("a checking reply", func(f rpc.Frame) bool { return f.Kind == rpc.FrameUsageReply && f.Usage.Plan.Checking })
	}
	// Every run writes its line as it starts: time for a second one to show.
	time.Sleep(300 * time.Millisecond)
	if n := runs(); n != 1 {
		t.Fatalf("the one-shot ran %d times while the first was still in flight, want 1", n)
	}
	if err := os.WriteFile(release, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	for _, c := range []*testClient{first, second} {
		c.await("the reading", func(f rpc.Frame) bool { return f.Kind == rpc.FrameUsageReply && f.Usage.Plan.Week != nil })
	}
	if n := runs(); n != 1 {
		t.Fatalf("the one-shot ran %d times, want 1", n)
	}
}

// Wake's own /usage one-shot is in Claude's session registry while it runs, and
// is no session an operator has: it is left out by its name and its directory.
func TestAListingLeavesWakesOwnOneShotOut(t *testing.T) {
	dir := t.TempDir()
	listed := []core.Peer{
		{Name: core.UsageOneShotName, Dir: "/x"}, {Name: "x-5c", Dir: dir},
		{Name: "manager-f", Dir: "/x"}, {Name: "work", Dir: "/x"},
	}
	got := withoutUsageRun(listed, dir)
	if len(got) != 2 || got[0].Name != "manager-f" || got[1].Name != "work" {
		t.Fatalf("listing = %+v, want the manager and work", got)
	}
}

// A model turn latches the one-shot off however its run ends: failing, or cut
// off at the deadline mid-answer.
func TestAModelTurnLatchesTheOneShotOffHoweverItEnds(t *testing.T) {
	for _, mode := range []string{usageModeTurnFail, usageModeMidTurn} {
		t.Run(mode, func(t *testing.T) {
			if mode == usageModeMidTurn {
				usageDeadline = time.Second
				t.Cleanup(func() { usageDeadline = defaultUsageDeadline })
			}
			runs := spenders(t, mode)
			d := startDaemon(t)
			c := attach(t, d.socket)
			c.spawn(idAlpha, "sydney")
			turn(c, idAlpha, "hello")
			for range 3 {
				usageReplies(c)
			}
			if n := runs(); n != 1 {
				t.Fatalf("the one-shot ran %d times, want 1", n)
			}
		})
	}
}

// Only the window that asked is answered.
func TestOnlyTheAskingWindowIsAnsweredItsUsage(t *testing.T) {
	spenders(t, "")
	d := startDaemon(t)
	asker, other := attach(t, d.socket), attach(t, d.socket)
	asker.spawn(idAlpha, "sydney")
	turn(asker, idAlpha, "hello")
	usageReplies(asker)
	other.status()
	for _, f := range other.seen {
		if f.Kind == rpc.FrameUsageReply {
			t.Fatal("a window that asked nothing was sent the usage reply")
		}
	}
}

// A fork's claude carries its source's total after a restart too, and the
// fork's own transcript says which conversation it came from (the recorded
// fork-derived.jsonl over its source's cost-state.jsonl).
func TestAForkIsNotChargedWithWhatItInheritedAfterARestart(t *testing.T) {
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	real := t.TempDir()
	plant := func(id, fixture string) {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "transcript", fixture))
		if err != nil {
			t.Fatal(err)
		}
		body := strings.NewReplacer("6dd0103b-f3a7-47ef-95bd-3e4604cc3cf8", idAlpha,
			"8ec8489d-f588-4613-93a1-84b5c28b9a8d", idBeta, "/private/tmp/wake-usage-probe.992khe/proj", real).Replace(string(raw))
		dir := filepath.Join(projects, slugOf(real))
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	spenders(t, "")
	t.Setenv(fakeRestoredEnv, strconv.Itoa(spenderInherited+spenderStep))
	socket := tempSocket(t)
	first := startDaemonOn(t, socket)
	c := attach(t, first.socket)
	c.spawn(idAlpha, "sydney")
	turn(c, idAlpha, "hello")
	plant(idAlpha, "cost-state.jsonl")
	plant(idBeta, "fork-derived.jsonl")
	first.stop(t)

	d := startDaemonOn(t, socket)
	c = attach(t, d.socket)
	c.send(rpc.Frame{Kind: rpc.FrameResume, SessionID: idBeta})
	c.await("the resumed fork", func(f rpc.Frame) bool {
		for _, s := range statusSessions(f) {
			if s.ID == idBeta && s.State == rpc.StateIdle {
				return true
			}
		}
		return false
	})
	turn(c, idBeta, "more")
	deadline := time.Now().Add(5 * time.Second)
	for {
		time.Sleep(20 * time.Millisecond)
		_, out := agentIn(usageReplies(c)[0], idBeta)
		if out == 2*spenderStep {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("output = %d, want %d: its own two turns and nothing inherited", out, 2*spenderStep)
		}
	}
}

// A stopped agent's figures go with it: a /resume of its conversation counts
// that conversation alone, not what the agent spent after a /clear.
func TestAStoppedAgentsFiguresDoNotFollowItsConversationBack(t *testing.T) {
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	real := t.TempDir()
	spenders(t, "")
	t.Setenv(fakeRestoredEnv, strconv.Itoa(spenderStep))
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	turn(c, idAlpha, "one")
	turn(c, idAlpha, clearCommand)
	turn(c, idAlpha, "two")
	writeTranscript(t, projects, slugOf(real), idAlpha, real)
	c.send(rpc.Frame{Kind: rpc.FrameStop, SessionID: idAlpha})
	c.await("the stop", func(f rpc.Frame) bool {
		for _, s := range statusSessions(f) {
			if s.ID == idAlpha && s.State == rpc.StateEnded {
				return true
			}
		}
		return false
	})
	c.send(rpc.Frame{Kind: rpc.FrameResume, SessionID: idAlpha})
	c.await("the resume", func(f rpc.Frame) bool {
		for _, s := range statusSessions(f) {
			if s.ID == idAlpha && s.State == rpc.StateIdle {
				return true
			}
		}
		return false
	})
	turn(c, idAlpha, "three")
	if row, out := agentIn(usageReplies(c)[0], idAlpha); row.Turns != 1 || out != 2*spenderStep {
		t.Fatalf("turns %d output %d, want 1 turn and %d", row.Turns, out, 2*spenderStep)
	}
}
