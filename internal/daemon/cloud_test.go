package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
	"github.com/google/uuid"
)

// cloudRow is the status row for a cloud id, or false.
func cloudRow(st rpc.Status, id string) (rpc.SessionStatus, bool) {
	for _, s := range st.Sessions {
		if s.ID == id {
			return s, true
		}
	}
	return rpc.SessionStatus{}, false
}

func attachCloud(t *testing.T, c *testClient, name string) string {
	t.Helper()
	id := uuid.NewString()
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: id, Text: name, Dir: t.TempDir(),
		Cloud: &rpc.CloudFrame{Attach: "https://claude.ai/code/session_01Fake?from=cli&m=0"}})
	c.await("the cloud row in a report", func(f rpc.Frame) bool {
		if f.Status == nil {
			return false
		}
		_, ok := cloudRow(*f.Status, id)
		return ok
	})
	return id
}

func TestAnAttachedCloudSessionIsARosterRowWithItsAddress(t *testing.T) {
	installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	row, _ := cloudRow(c.status(), id)
	if row.Name != "nora" || row.Cloud == nil || row.Cloud.ID != "session_01Fake" ||
		row.Cloud.URL != "https://claude.ai/code/session_01Fake" {
		t.Fatalf("row = %+v (cloud %+v)", row, row.Cloud)
	}
	if row.State != rpc.StateIdle || row.Cloud.StateKnown {
		t.Fatalf("a row nothing has listed yet is idle and unknown: state %q known %v", row.State, row.Cloud.StateKnown)
	}
}

func TestAnAttachNamesTheSessionByAnIDOrALinkAndNothingElse(t *testing.T) {
	installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: uuid.NewString(), Text: "nora", Cloud: &rpc.CloudFrame{Attach: "nora"}})
	f := c.await("a refusal", func(f rpc.Frame) bool { return f.Kind == rpc.FrameError })
	if !strings.Contains(f.Text, "is not a Claude cloud session") {
		t.Fatalf("refusal = %q", f.Text)
	}
	// The name that was claimed for it is free again.
	attachCloud(t, c, "nora")
}

func TestACloudAgentTakesTheStateTheHelperListsItUnder(t *testing.T) {
	fake := installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")

	fake.setRows(core.CloudRow{Name: "nora", State: core.CloudRunning})
	c.await("working and known", func(f rpc.Frame) bool {
		row, ok := statusRow(f, id)
		return ok && row.State == rpc.StateWorking && row.Cloud.StateKnown
	})
	fake.setRows(core.CloudRow{Name: "nora", State: core.CloudWaiting})
	row := c.await("blocked and waiting", func(f rpc.Frame) bool {
		row, ok := statusRow(f, id)
		return ok && row.State == rpc.StateBlocked && row.Cloud.Waiting
	})
	if r, _ := statusRow(row, id); len(r.RequestIDs) != 0 {
		t.Fatalf("a cloud agent's question has no ask to answer: %v", r.RequestIDs)
	}
	// Two sessions under one title cannot be told apart: unknown, never a guess.
	fake.setRows(core.CloudRow{Name: "nora", State: core.CloudRunning}, core.CloudRow{Name: "nora", State: core.CloudIdle})
	c.await("unknown", func(f rpc.Frame) bool {
		row, ok := statusRow(f, id)
		return ok && !row.Cloud.StateKnown && row.State == rpc.StateIdle
	})
}

// statusRow is the cloud id's row in a frame that carries a report.
func statusRow(f rpc.Frame, id string) (rpc.SessionStatus, bool) {
	if f.Status == nil {
		return rpc.SessionStatus{}, false
	}
	return cloudRow(*f.Status, id)
}

func TestEveryVerbThatNeedsAProcessIsRefusedByNameWithAWayOut(t *testing.T) {
	installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	for _, tc := range []struct{ kind, want string }{
		{rpc.FramePark, "nora is a cloud agent: it cannot be parked from here"},
		{rpc.FrameInterrupt, "there is no direct stop for a cloud agent: open it in the Claude app: https://claude.ai/code/session_01Fake"},
		{rpc.FrameMode, "cannot change its permission mode"},
		{rpc.FrameRewind, "bring it home with /home"},
		{rpc.FrameMCPList, "cannot show its MCP servers"},
		{rpc.FrameKill, "cannot be killed"},
	} {
		c.send(rpc.Frame{Kind: tc.kind, SessionID: id})
		f := c.await(tc.kind+" refused", func(f rpc.Frame) bool {
			return f.Kind == rpc.FrameError && strings.Contains(f.Text, tc.want)
		})
		if f.SessionID != id {
			t.Errorf("%s: the refusal is addressed to %q, want the row", tc.kind, f.SessionID)
		}
	}
	// Nothing was forked off a cloud row either.
	c.send(rpc.Frame{Kind: rpc.FrameFork, SessionID: uuid.NewString(), ParentID: id})
	c.await("fork refused", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, "cannot be forked from here")
	})
}

func TestAMessageToACloudAgentIsTakenAndItsPinClears(t *testing.T) {
	fake := installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	msg := uuid.NewString()
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: id, Text: "carry on", MessageID: msg})
	c.await("started then completed", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameEvent && f.Event != nil && f.Event.MessageEnded() && f.Event.MessageID == msg
	})
	if got := fake.sentTexts(); len(got) != 1 || got[0] != "session_01Fake: carry on" {
		t.Fatalf("sent = %q", got)
	}
}

func TestAMessageTheCloudRefusesIsCancelledAndSaidInClaudesWords(t *testing.T) {
	fake := installFakeCloud(t)
	fake.sendErr = errTestArchived
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	msg := uuid.NewString()
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: id, Text: "hello", MessageID: msg})
	c.await("cancelled", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameEvent && f.Event != nil && f.Event.MessageCancelled() && f.Event.MessageID == msg
	})
	c.await("the sentence", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, "not sent to nora: cloud session session_01Fake is archived")
	})
}

var errTestArchived = &testErr{"cloud session session_01Fake is archived and cannot accept new messages"}

type testErr struct{ s string }

func (e *testErr) Error() string { return e.s }

func TestAConversationIsCopiedDownAndServedAsHistory(t *testing.T) {
	fake := installFakeCloud(t)
	fake.copies = [][]string{transcriptLines(t, "cloud-teleport-running.jsonl")}
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")

	var reply rpc.Frame
	for range 50 { // the first copy is asked for when the row is taken
		c.send(rpc.Frame{Kind: rpc.FrameHistory, SessionID: id})
		reply = c.await("a history reply", func(f rpc.Frame) bool { return f.Kind == rpc.FrameHistoryReply })
		if len(reply.Events) > 0 {
			break
		}
		time.Sleep(40 * time.Millisecond)
	}
	var said []string
	for _, ev := range reply.Events {
		if ev.SessionID != id {
			t.Fatalf("an event of the conversation is addressed to %q, want the row", ev.SessionID)
		}
		said = append(said, string(ev.Kind)+": "+ev.Text)
	}
	if len(said) == 0 || !strings.Contains(strings.Join(said, "\n"), "TEST SESSION, no repository") {
		t.Fatalf("history = %q, want the conversation's own opening", said)
	}
	for _, ev := range reply.Events {
		if core.IsTeleportGap(ev.Text) {
			t.Fatalf("the copy's own stand-in is drawn as a result: %q", ev.Text)
		}
	}
}

func TestWhatTheNextCopyAddsReachesWindowsAsLiveEventsOnce(t *testing.T) {
	fake := installFakeCloud(t)
	first := transcriptLines(t, "cloud-teleport-running.jsonl")
	second := append(append([]string(nil), first...), cloudAssistantLine("the tests passed"))
	fake.copies = [][]string{first, second}
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	fake.setRows(core.CloudRow{Name: "nora", State: core.CloudRunning})

	c.await("the new words as an event", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameEvent && f.SessionID == id && f.Event != nil && f.Event.Text == "the tests passed"
	})
	// Copies that add nothing add nothing: the same words are not announced again.
	c.stayedQuiet(id, "the tests passed", 400*time.Millisecond)
}

func TestAMessageWakeSentIsNotDrawnAgainWhenTheCopyReturnsIt(t *testing.T) {
	fake := installFakeCloud(t)
	first := transcriptLines(t, "cloud-teleport-running.jsonl")
	echo := `{"parentUuid":null,"isSidechain":false,"type":"user","uuid":"` + uuid.NewString() + `","timestamp":"2026-12-30T01:00:00.000Z","message":{"role":"user","content":"carry on"}}`
	fake.copies = [][]string{first, append(append([]string(nil), first...), echo, cloudAssistantLine("on it"))}
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: id, Text: "carry on", MessageID: uuid.NewString()})
	fake.setRows(core.CloudRow{Name: "nora", State: core.CloudRunning})
	c.await("the answer", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameEvent && f.Event != nil && f.Event.Text == "on it"
	})
	for _, f := range c.seen {
		if f.Kind == rpc.FrameEvent && f.Event != nil && f.Event.Kind == core.KindUserText && f.Event.Text == "carry on" {
			t.Fatalf("the operator's own line came back as an event: %+v", f.Event)
		}
	}
}

// stayedQuiet fails if an event of the session carrying text arrives within d.
func (c *testClient) stayedQuiet(id, text string, d time.Duration) {
	c.t.Helper()
	deadline := time.After(d)
	for {
		select {
		case f, ok := <-c.frames:
			if !ok {
				return
			}
			c.seen = append(c.seen, f)
			if f.Kind == rpc.FrameEvent && f.SessionID == id && f.Event != nil && f.Event.Text == text {
				c.t.Fatalf("%q was announced again: %+v", text, f.Event)
			}
		case <-deadline:
			return
		}
	}
}

func TestForgettingACloudAgentFreesItsNameAndSaysItKeepsRunning(t *testing.T) {
	fake := installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	c.send(rpc.Frame{Kind: rpc.FrameStop, SessionID: id})
	f := c.await("the sentence", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, "keeps running, and using your plan")
	})
	if !strings.Contains(f.Text, "https://claude.ai/code/session_01Fake") {
		t.Fatalf("the sentence names no address to stop it at: %q", f.Text)
	}
	// Gone as a live row: a window drops it on the ending the daemon leaves in its place.
	if row, ok := cloudRow(c.status(), id); !ok || row.State != rpc.StateEnded {
		t.Fatalf("after the quit the report has %+v (listed %v), want the row ended", row, ok)
	}
	attachCloud(t, c, "nora") // the name is free
	if fake.closed == 0 {
		t.Error("the helper was left running with no cloud agent to list")
	}
}

func TestACloudAgentIsStillThereWhenTheDaemonStartsAgain(t *testing.T) {
	installFakeCloud(t)
	socket := tempSocket(t)
	d := startDaemonOn(t, socket)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	c.send(rpc.Frame{Kind: rpc.FrameColor, SessionID: id, Text: "blue"})
	c.send(rpc.Frame{Kind: rpc.FrameTeam, SessionID: id, Text: "ops"})
	c.await("coloured and teamed", func(f rpc.Frame) bool {
		row, ok := statusRow(f, id)
		return ok && row.Color == "blue" && slices.Equal(row.TeamList(), []string{"ops"})
	})
	c.close()
	d.stop(t)

	d2 := startDaemonOn(t, socket)
	c2 := attach(t, d2.socket)
	row, ok := cloudRow(c2.status(), id)
	if !ok || row.Name != "nora" || row.Cloud == nil || row.Cloud.ID != "session_01Fake" || row.Color != "blue" {
		t.Fatalf("after a restart: %+v ok=%v", row, ok)
	}
}

func TestACloudAgentCanBeRenamedAndLeavesATeam(t *testing.T) {
	installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	c.send(rpc.Frame{Kind: rpc.FrameTeam, SessionID: id, Text: "ops"})
	c.send(rpc.Frame{Kind: rpc.FrameTeam, SessionID: id, Text: "dev"})
	c.send(rpc.Frame{Kind: rpc.FrameTeamLeave, SessionID: id, Text: "ops"})
	c.send(rpc.Frame{Kind: rpc.FrameRename, SessionID: id, Text: "luca"})
	c.await("renamed, on dev only", func(f rpc.Frame) bool {
		row, ok := statusRow(f, id)
		return ok && row.Name == "luca" && slices.Equal(row.TeamList(), []string{"dev"})
	})
}

func TestARenamedCloudAgentIsStillFoundUnderItsTitle(t *testing.T) {
	fake := installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	c.send(rpc.Frame{Kind: rpc.FrameRename, SessionID: id, Text: "luca"})
	fake.setRows(core.CloudRow{Name: "nora", State: core.CloudRunning})
	c.await("working under the new name", func(f rpc.Frame) bool {
		row, ok := statusRow(f, id)
		return ok && row.Name == "luca" && row.State == rpc.StateWorking && row.Cloud.StateKnown
	})
}

func startCloud(t *testing.T, c *testClient, name string, cloud rpc.CloudFrame) string {
	t.Helper()
	id := uuid.NewString()
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: id, Text: name, Dir: t.TempDir(), Cloud: &cloud})
	return id
}

func TestAStartGivesTheAgentItsInstructionsRulesAndTaskAsOneFirstMessage(t *testing.T) {
	fake := installFakeCloud(t)
	brief := filepath.Join(t.TempDir(), "brief.md")
	if err := os.WriteFile(brief, []byte("You are a Wake implementer.\nUse TDD.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := startCloud(t, c, "nora", rpc.CloudFrame{Instructions: brief, Task: "fix the redirect", Environment: "env_01"})
	c.await("the started row", func(f rpc.Frame) bool { _, ok := statusRow(f, id); return ok })

	if len(fake.started) != 1 {
		t.Fatalf("started %d sessions, want 1", len(fake.started))
	}
	cfg := fake.started[0]
	if !strings.HasPrefix(cfg.Name, "nora-") || len(cfg.Name) != len("nora-")+6 || cfg.Environment != "env_01" {
		t.Fatalf("start config = %+v", cfg)
	}
	if strings.HasPrefix(cfg.Message, "-") {
		t.Fatal("a first message that opens with a dash is an option to claude")
	}
	i, j, k := strings.Index(cfg.Message, "You are a Wake implementer."), strings.Index(cfg.Message, "Never add a Claude-Session line"), strings.Index(cfg.Message, "Task:\nfix the redirect")
	if i < 0 || j < i || k < j {
		t.Fatalf("the first message is not instructions, rules, task in that order:\n%s", cfg.Message)
	}
	row, _ := cloudRow(c.status(), id)
	if row.Cloud.ID != "session_01Fake" {
		t.Fatalf("the row names %q, want what claude printed", row.Cloud.ID)
	}
}

func TestATeamsInstructionsOverrideTheDefaultAndNoTaskWaitsForOne(t *testing.T) {
	fake := installFakeCloud(t)
	dir := t.TempDir()
	def, team := filepath.Join(dir, "default.md"), filepath.Join(dir, "ops.md")
	_ = os.WriteFile(def, []byte("DEFAULT BRIEF"), 0o600)
	_ = os.WriteFile(team, []byte("OPS BRIEF"), 0o600)
	d := startDaemon(t)
	c := attach(t, d.socket)
	for _, set := range []rpc.CloudFrame{
		{Setting: rpc.CloudSettingInstructions, Value: def},
		{Setting: rpc.CloudSettingInstructions, Team: "ops", Value: team},
	} {
		set := set
		c.send(rpc.Frame{Kind: rpc.FrameCloudConfig, Cloud: &set})
	}
	c.await("the settings on the report", func(f rpc.Frame) bool {
		return f.Status != nil && f.Status.CloudSettings != nil && f.Status.CloudSettings.Teams["ops"] == team
	})
	id := uuid.NewString()
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: id, Text: "nora", Dir: t.TempDir(), Team: "ops", Cloud: &rpc.CloudFrame{}})
	c.await("started", func(f rpc.Frame) bool { _, ok := statusRow(f, id); return ok })
	msg := fake.started[0].Message
	if !strings.Contains(msg, "OPS BRIEF") || strings.Contains(msg, "DEFAULT BRIEF") || !strings.Contains(msg, cloudWaiting) {
		t.Fatalf("first message = %q", msg)
	}
	id2 := uuid.NewString()
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: id2, Text: "luca", Dir: t.TempDir(), Cloud: &rpc.CloudFrame{Task: "go"}})
	c.await("the second started", func(f rpc.Frame) bool { _, ok := statusRow(f, id2); return ok })
	if !strings.Contains(fake.started[1].Message, "DEFAULT BRIEF") {
		t.Fatalf("an agent on no team takes the default: %q", fake.started[1].Message)
	}
}

func TestAStartThatFailsCostsNoNameAndSaysWhy(t *testing.T) {
	fake := installFakeCloud(t)
	fake.startErr = errors.New("claude --cloud did not finish in 1m0s: it is probably asking a question only you may answer")
	d := startDaemon(t)
	c := attach(t, d.socket)
	startCloud(t, c, "nora", rpc.CloudFrame{Task: "x"})
	c.await("the refusal", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, "only you may answer")
	})
	fake.startErr = nil
	id := startCloud(t, c, "nora", rpc.CloudFrame{Task: "x"}) // the name is free again
	c.await("started", func(f rpc.Frame) bool { _, ok := statusRow(f, id); return ok })
}

func TestAnInstructionsFileThatCannotBeReadStartsNothing(t *testing.T) {
	fake := installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	startCloud(t, c, "nora", rpc.CloudFrame{Instructions: "/nonexistent/brief.md"})
	c.await("the refusal", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, "the instructions file /nonexistent/brief.md cannot be read")
	})
	if len(fake.started) != 0 {
		t.Fatal("a cloud session was started without its instructions")
	}
}

func TestACloudSpawnTakesNoLocalOnlyOption(t *testing.T) {
	installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: uuid.NewString(), Text: "nora", Worktree: "fix", Cloud: &rpc.CloudFrame{}})
	c.await("refused", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, "a cloud agent takes none of --worktree")
	})
}

func TestACloudSettingIsFencedAndKeptOnThisMachine(t *testing.T) {
	installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.send(rpc.Frame{Kind: rpc.FrameCloudConfig, Cloud: &rpc.CloudFrame{Setting: rpc.CloudSettingInstructions, Value: "relative/brief.md"}})
	c.await("a relative path refused", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, "is not an absolute path")
	})
	c.send(rpc.Frame{Kind: rpc.FrameCloudConfig, Cloud: &rpc.CloudFrame{Setting: "nonsense", Value: "/x"}})
	c.await("an unknown setting refused", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, `"nonsense" is no cloud setting`)
	})
	c.send(rpc.Frame{Kind: rpc.FrameCloudConfig, Cloud: &rpc.CloudFrame{Setting: rpc.CloudSettingSaveDir, Value: "/tmp/wake-cloud-saves"}})
	c.await("saved", func(f rpc.Frame) bool {
		return f.Status != nil && f.Status.CloudSettings != nil && f.Status.CloudSettings.SaveDir == "/tmp/wake-cloud-saves"
	})
}

func TestAFinishedAgentsConversationIsSavedWhereTheOperatorAsked(t *testing.T) {
	fake := installFakeCloud(t)
	fake.copies = [][]string{transcriptLines(t, "cloud-teleport-running.jsonl")}
	saves := t.TempDir()
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.send(rpc.Frame{Kind: rpc.FrameCloudConfig, Cloud: &rpc.CloudFrame{Setting: rpc.CloudSettingSaveDir, Value: saves}})
	id := attachCloud(t, c, "nora")
	fake.setRows(core.CloudRow{Name: "nora", State: core.CloudIdle})
	want := filepath.Join(saves, "nora-session_01Fake.jsonl")
	cloudWaitFor(t, "the saved conversation", func() bool { _, err := os.Stat(want); return err == nil })
	// Working agents are not saved mid-turn: the file only follows an idle one.
	_ = id
}

func TestAWorkingAgentsConversationIsNotSavedUntilItStops(t *testing.T) {
	fake := installFakeCloud(t)
	fake.copies = [][]string{transcriptLines(t, "cloud-teleport-running.jsonl")}
	saves := t.TempDir()
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.send(rpc.Frame{Kind: rpc.FrameCloudConfig, Cloud: &rpc.CloudFrame{Setting: rpc.CloudSettingSaveDir, Value: saves}})
	attachCloud(t, c, "nora")
	fake.setRows(core.CloudRow{Name: "nora", State: core.CloudRunning})
	time.Sleep(500 * time.Millisecond)
	if entries, _ := os.ReadDir(saves); len(entries) != 0 {
		t.Fatalf("saved %d files while the agent was working", len(entries))
	}
}

func TestBringingAnAgentHomeCopiesItIntoItsDirectoryAndResumesThere(t *testing.T) {
	fake := installFakeCloud(t)
	fake.homeID = uuid.NewString()
	fake.copyErr = errors.New("You have uncommitted changes. Commit or stash them before using it")
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	c.send(rpc.Frame{Kind: rpc.FrameCloudHome, SessionID: id})
	c.await("claude's own words", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, "could not bring nora home") && strings.Contains(f.Text, "uncommitted changes")
	})
	if len(fake.copyDirs) != 1 || fake.copyDirs[0] == "" {
		t.Fatalf("the copy was made in %q, want the agent's own directory", fake.copyDirs)
	}
}

// cloudWaitFor polls a condition for up to the test timeout.
func cloudWaitFor(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(testTimeout)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func TestAStopForgetsTheCloudAgentsAndAParkKeepsThem(t *testing.T) {
	for _, tc := range []struct {
		verb string
		kept bool
	}{{rpc.FrameQuit, false}, {rpc.FrameParkAll, true}} {
		t.Run(tc.verb, func(t *testing.T) {
			installFakeCloud(t)
			socket := tempSocket(t)
			d := startDaemonOn(t, socket)
			c := attach(t, d.socket)
			attachCloud(t, c, "nora")
			c.send(rpc.Frame{Kind: tc.verb})
			d.waitForExit(t)
			book := filepath.Join(filepath.Dir(socket), cloudBookName)
			_, err := os.Stat(book)
			if kept := err == nil; kept != tc.kept {
				t.Fatalf("after %s the cloud book exists = %v, want %v", tc.verb, kept, tc.kept)
			}
			if !tc.kept {
				if _, err := os.Stat(filepath.Join(filepath.Dir(socket), cloudDirName)); err == nil {
					t.Fatal("the copies of cloud conversations were left behind by a stop")
				}
			}
		})
	}
}

func TestACloudAgentFromAnEarlierDaemonIsListedOnceAWindowAsks(t *testing.T) {
	fake := installFakeCloud(t)
	socket := tempSocket(t)
	d := startDaemonOn(t, socket)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	c.close()
	d.stop(t)

	fake.setRows(core.CloudRow{Name: "nora", State: core.CloudRunning})
	d2 := startDaemonOn(t, socket)
	c2 := attach(t, d2.socket)
	c2.send(rpc.Frame{Kind: rpc.FrameStatus})
	c2.await("working and known after a restart", func(f rpc.Frame) bool {
		row, ok := statusRow(f, id)
		return ok && row.State == rpc.StateWorking && row.Cloud.StateKnown
	})
}

func TestTheRepositoryClaudeNamesIsKeptAndAsksTheNextCopyThere(t *testing.T) {
	fake := installFakeCloud(t)
	fake.copies = [][]string{transcriptLines(t, "cloud-teleport-running.jsonl")}
	fake.needsRepo = "acme/web"
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	c.await("the repository on the row", func(f rpc.Frame) bool {
		row, ok := statusRow(f, id)
		return ok && row.Cloud.Repo == "acme/web"
	})
	fake.setRows(core.CloudRow{Name: "nora", State: core.CloudRunning})
	c.await("working", func(f rpc.Frame) bool { row, ok := statusRow(f, id); return ok && row.State == rpc.StateWorking })
	cloudWaitFor(t, "a second copy asked in that repository", func() bool {
		fake.mu.Lock()
		defer fake.mu.Unlock()
		return len(fake.copyRepos) >= 2 && fake.copyRepos[len(fake.copyRepos)-1] == "acme/web"
	})
}

func TestACloudEnvironmentIsOneBoundedTokenBecauseItGoesOntoClaudesCommandLine(t *testing.T) {
	fake := installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	startCloud(t, c, "nora", rpc.CloudFrame{Environment: "--dangerously-skip-permissions"})
	c.await("refused", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, "is not a cloud environment's id")
	})
	if len(fake.started) != 0 {
		t.Fatal("a cloud session was started with an environment that is an option")
	}
}

func TestTwoCloudSessionsOfOneNameAreStartedUnderTitlesOfTheirOwn(t *testing.T) {
	fake := installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	a := startCloud(t, c, "nora", rpc.CloudFrame{Task: "x"})
	c.await("the first", func(f rpc.Frame) bool { _, ok := statusRow(f, a); return ok })
	c.send(rpc.Frame{Kind: rpc.FrameStop, SessionID: a}) // the name comes round again
	b := startCloud(t, c, "nora", rpc.CloudFrame{Task: "y"})
	c.await("the second", func(f rpc.Frame) bool { _, ok := statusRow(f, b); return ok })
	if len(fake.started) != 2 || fake.started[0].Name == fake.started[1].Name {
		t.Fatalf("titles %q and %q: a listing that finds a session by title needs them apart", fake.started[0].Name, fake.started[1].Name)
	}
}

func TestAnAttachedSessionIsFoundUnderTheTitleItWasGivenAndHearsItsTask(t *testing.T) {
	fake := installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := uuid.NewString()
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: id, Text: "nora", Dir: t.TempDir(),
		Cloud: &rpc.CloudFrame{Attach: "session_01Fake", Title: "Fix the redirect", Task: "carry on from here"}})
	c.await("attached", func(f rpc.Frame) bool { _, ok := statusRow(f, id); return ok })
	fake.setRows(core.CloudRow{Name: "Fix the redirect", State: core.CloudRunning})
	c.await("working and known under its own title", func(f rpc.Frame) bool {
		row, ok := statusRow(f, id)
		return ok && row.State == rpc.StateWorking && row.Cloud.StateKnown
	})
	cloudWaitFor(t, "the task sent", func() bool { return len(fake.sentTexts()) == 1 })
	if got := fake.sentTexts()[0]; got != "session_01Fake: carry on from here" {
		t.Fatalf("sent %q", got)
	}
}

func TestACloudSpawnWordsAreFencedByTheDaemonToo(t *testing.T) {
	installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	for _, tc := range []struct {
		name  string
		frame rpc.Frame
		want  string
	}{
		{"an effort that is none", rpc.Frame{Effort: "loud", Cloud: &rpc.CloudFrame{}}, `"loud" is not an effort level`},
		{"a task with a control character", rpc.Frame{Cloud: &rpc.CloudFrame{Task: "go\x1b[31m"}}, "a task has no control characters"},
		{"a task too long", rpc.Frame{Cloud: &rpc.CloudFrame{Task: strings.Repeat("x", cloudTaskMax+1)}}, "a cloud agent's task is at most"},
		{"an attach with instructions", rpc.Frame{Cloud: &rpc.CloudFrame{Attach: "session_01Fake", Instructions: "/x"}}, "an attached session is already running"},
		{"a title with a start", rpc.Frame{Cloud: &rpc.CloudFrame{Title: "x"}}, "a title goes only with an attach"},
	} {
		f := tc.frame
		f.Kind, f.SessionID, f.Text, f.Dir = rpc.FrameSpawn, uuid.NewString(), "kit", t.TempDir()
		c.send(f)
		c.await(tc.name, func(fr rpc.Frame) bool { return fr.Kind == rpc.FrameError && strings.Contains(fr.Text, tc.want) })
	}
}

func TestCloudAgentsAreHeldToTheFleetsCap(t *testing.T) {
	installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.send(rpc.Frame{Kind: rpc.FrameSetMaxAgents, MaxAgents: 2})
	attachCloud(t, c, "nora")
	luca := uuid.NewString()
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: luca, Text: "luca", Dir: t.TempDir(), Cloud: &rpc.CloudFrame{Attach: "session_01Second"}})
	c.await("luca", func(f rpc.Frame) bool { _, ok := statusRow(f, luca); return ok })
	c.send(rpc.Frame{Kind: rpc.FrameSpawn, SessionID: uuid.NewString(), Text: "maya", Dir: t.TempDir(), Cloud: &rpc.CloudFrame{Attach: "session_01Third"}})
	c.await("refused at the cap", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, "2 cloud agents are already here, which is this fleet's cap")
	})
}

func TestACloudAgentHasNoCommandsAndTheAskIsAnsweredNotRefused(t *testing.T) {
	installFakeCloud(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	c.send(rpc.Frame{Kind: rpc.FrameCommandNotes, SessionID: id})
	c.await("an empty answer", func(f rpc.Frame) bool { return f.Kind == rpc.FrameCommandNotesReply && f.SessionID == id })
}

func TestMainChatsRestoreIsNoOneReadingACloudConversation(t *testing.T) {
	fake := installFakeCloud(t)
	fake.copies = [][]string{transcriptLines(t, "cloud-teleport-running.jsonl")}
	socket := tempSocket(t)
	d := startDaemonOn(t, socket)
	c := attach(t, d.socket)
	id := attachCloud(t, c, "nora")
	c.close()
	d.stop(t)
	fake.mu.Lock()
	fake.copied = 0
	fake.copyRepos = nil
	fake.mu.Unlock()
	// A restart, a window that only restores main chat: nothing is copied for it.
	d2 := startDaemonOn(t, socket)
	c2 := attach(t, d2.socket)
	c2.send(rpc.Frame{Kind: rpc.FrameRoomHistory, SessionID: id})
	c2.await("the restore answered", func(f rpc.Frame) bool { return f.Kind == rpc.FrameRoomHistoryReply })
	time.Sleep(300 * time.Millisecond)
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.copied > 1 { // at most the one a young row is owed
		t.Fatalf("a restore of main chat copied the conversation %d times", fake.copied)
	}
}

func TestASettingsFileThatCannotBeReadIsNotOverwritten(t *testing.T) {
	fake := installFakeCloud(t)
	_ = fake
	file := os.Getenv(cloudSettingsFileEnv)
	if err := os.WriteFile(file, []byte(`{"instructions": "/a",`), 0o600); err != nil {
		t.Fatal(err)
	}
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.send(rpc.Frame{Kind: rpc.FrameCloudConfig, Cloud: &rpc.CloudFrame{Setting: rpc.CloudSettingSaveDir, Value: "/tmp/x"}})
	c.await("refused", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameError && strings.Contains(f.Text, "cannot be read")
	})
	if raw, _ := os.ReadFile(file); string(raw) != `{"instructions": "/a",` {
		t.Fatalf("the hand edit was overwritten: %q", raw)
	}
}

func TestTheMachinesSettingsAndAFleetsBookNeverShareAFile(t *testing.T) {
	if cloudSettingsName == cloudBookName {
		t.Fatal("the unnamed fleet's directory is the machine's: one name for both would make a book of the settings")
	}
}
