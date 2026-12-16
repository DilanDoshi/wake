package daemon

// Restoring an agent's files: the daemon's half of FrameRewindPreview,
// FrameRewindFiles and FrameRewindBoth, over the real-process harness.
// Session.RewindFiles and the airlock have their own tests in internal/core.

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// fakeRewind answers rewind_files and rewind_conversation the way 2.1.288 does
// (rewind-files.jsonl, rewind-files-both.jsonl), and echoes every other line.
// A restore aimed at "FAIL" is refused with the bare error claude sends, one
// aimed at "SLOW" answers late, one aimed at "NEVER" is never answered, and a
// message saying "hold" starts a turn that does not end.
func fakeRewind(sid string) int {
	emitText(sid, "ready")
	emitResult(sid)
	for line := range stdinLines() {
		id := controlRequestID(line)
		switch {
		case strings.Contains(line, `"subtype":"initialize"`):
			// The daemon's opening handshake, initialize then mcp_status, is answered as
			// claude does, with no turn: echoing either ended a "hold" turn early.
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"pid":1}}}`+"\n", id)
		case strings.Contains(line, `"subtype":"mcp_status"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"mcpServers":[]}}}`+"\n", id)
		case strings.Contains(line, `"subtype":"rewind_files"`) && strings.Contains(line, `"dry_run":true`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"canRewind":true,"filesChanged":["/p/a.txt"],"insertions":1,"deletions":2}}}`+"\n", id)
		case strings.Contains(line, `"subtype":"rewind_files"`) && strings.Contains(line, `"NEVER"`):
		case strings.Contains(line, `"subtype":"rewind_files"`) && strings.Contains(line, `"FAIL"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"error","request_id":%q,"error":"No file checkpoint found for this message."}}`+"\n", id)
		case strings.Contains(line, `"subtype":"rewind_files"`):
			if strings.Contains(line, `"SLOW"`) {
				time.Sleep(300 * time.Millisecond)
			}
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"canRewind":true,"skippedLinks":0}}}`+"\n", id)
		case strings.Contains(line, `"subtype":"rewind_conversation"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"rewound":true,"targetMessageUuid":"T","prefillText":"again","precedingAssistantUuid":"A","error":null}}}`+"\n", id)
			writeLaggedMarker(line)
		case strings.Contains(line, "hold"):
			emitText(sid, "echo: "+line) // and no result: the turn stays open
		default:
			emitText(sid, "echo: "+line)
			emitResult(sid)
		}
	}
	return 0
}

// fakeRewindMarkerEnv is "<transcript>|<leaf>|<lag ms>": claude 2.1.288 on answers a
// rewind and, about 100 ms later, appends its marker (rewind-hop-*.jsonl), so
// fakeRewind does the same once a test names where. Unset, it writes none.
const fakeRewindMarkerEnv = "WAKE_FAKE_REWIND_MARKER"

func writeLaggedMarker(request string) {
	spec := strings.Split(os.Getenv(fakeRewindMarkerEnv), "|")
	if len(spec) != 3 {
		return
	}
	var req struct {
		Request struct {
			Target string `json:"target_message_uuid"`
		} `json:"request"`
	}
	lag, err := strconv.Atoi(spec[2])
	if err != nil || json.Unmarshal([]byte(request), &req) != nil {
		return
	}
	time.Sleep(time.Duration(lag) * time.Millisecond)
	f, err := os.OpenFile(spec[0], os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = fmt.Fprintf(f, `{"type":"last-prompt","lastPrompt":"x","leafUuid":%q,"explicit":true,"rewound":true,"cutUuid":%q}`+"\n", spec[1], req.Request.Target)
}

func isFilesReceipt(f rpc.Frame) bool {
	return f.Kind == rpc.FrameEvent && f.Event != nil && f.Event.Kind == core.KindFilesRewindReceipt
}

func isConversationReceipt(f rpc.Frame) bool {
	return f.Kind == rpc.FrameEvent && f.Event != nil && f.Event.Kind == core.KindRewindReceipt
}

// A preview goes to the window that asked and no other - the MCP answer's
// rule: two windows previewing at once would each take the other's.
func TestARewindPreviewGoesOnlyToTheWindowThatAsked(t *testing.T) {
	fakeClaudeOnPath(t, "rewind")
	d := startDaemon(t)
	asker := attach(t, d.socket)
	other := attach(t, d.socket)
	asker.spawn(idAlpha, "sydney")
	asker.awaitEvent(idAlpha, "ready")
	other.awaitEvent(idAlpha, "ready")

	asker.send(rpc.Frame{Kind: rpc.FrameRewindPreview, SessionID: idAlpha, RewindTarget: "T"})
	got := asker.await("its preview", isFilesReceipt).Event.Files
	if got == nil || !got.Preview || got.Target != "T" || len(got.Files) != 1 || got.Deletions != 2 {
		t.Fatalf("preview = %+v, want T's one file, labelled a preview", got)
	}

	asker.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "after"})
	other.awaitEvent(idAlpha, "after")
	for _, f := range other.seen {
		if isFilesReceipt(f) {
			t.Fatalf("another window received the asker's preview: %+v", f.Event.Files)
		}
	}
}

// A code restore is a restore, never a preview, and every window hears it.
func TestRewindFilesRestoresAndEveryWindowHearsIt(t *testing.T) {
	fakeClaudeOnPath(t, "rewind")
	d := startDaemon(t)
	asker := attach(t, d.socket)
	other := attach(t, d.socket)
	asker.spawn(idAlpha, "sydney")
	asker.awaitEvent(idAlpha, "ready")
	other.awaitEvent(idAlpha, "ready")

	asker.send(rpc.Frame{Kind: rpc.FrameRewindFiles, SessionID: idAlpha, RewindTarget: "T"})
	for _, c := range []*testClient{asker, other} {
		got := c.await("the restore's receipt", isFilesReceipt).Event.Files
		if got == nil || got.Preview || got.Both || !got.Restorable || got.Target != "T" {
			t.Fatalf("receipt = %+v, want T restored", got)
		}
	}
	for _, f := range asker.seen {
		if isConversationReceipt(f) {
			t.Fatal("a code restore rewound the conversation too")
		}
	}
}

// Both restores the files first and rewinds the conversation only on the
// restore's success, so the conversation receipt follows the files one.
func TestRewindBothRewindsTheConversationAfterTheRestore(t *testing.T) {
	fakeClaudeOnPath(t, "rewind")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	c.awaitEvent(idAlpha, "ready")

	c.send(rpc.Frame{Kind: rpc.FrameRewindBoth, SessionID: idAlpha, RewindTarget: "T", RewindLastSeen: "S"})
	files := c.await("the restore's receipt", isFilesReceipt).Event.Files
	if files == nil || !files.Both || !files.Restorable {
		t.Fatalf("receipt = %+v, want the code half of both, restored", files)
	}
	conv := c.await("the conversation rewind's receipt", isConversationReceipt).Event.Rewind
	if conv == nil || !conv.Rewound {
		t.Fatalf("rewind receipt = %+v, want rewound", conv)
	}
}

// A failed restore leaves the conversation alone: nothing more is written.
func TestRewindBothLeavesTheConversationWhenTheRestoreFails(t *testing.T) {
	fakeClaudeOnPath(t, "rewind")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	c.awaitEvent(idAlpha, "ready")

	c.send(rpc.Frame{Kind: rpc.FrameRewindBoth, SessionID: idAlpha, RewindTarget: "FAIL", RewindLastSeen: "S"})
	files := c.await("the refusal", isFilesReceipt).Event.Files
	if files == nil || !files.Both || files.Restorable || files.Error == "" {
		t.Fatalf("receipt = %+v, want a refused restore carrying claude's reason", files)
	}
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "after"})
	c.awaitEvent(idAlpha, "after")
	for _, f := range c.seen {
		if isConversationReceipt(f) {
			t.Fatal("the conversation was rewound over a restore that failed")
		}
	}
}

// The three writes are refused while the session is stopped on a permission
// ask, FrameRewind's own guard; a malformed frame is refused before stdin.
func TestTheFileRewindsAreRefusedWhileBlockedOrMalformed(t *testing.T) {
	fakeClaudeOnPath(t, "ask")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	c.await("the permission ask", func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameEvent && f.Event != nil && f.Event.Kind == core.KindPermissionRequest
	})
	for _, f := range []rpc.Frame{
		{Kind: rpc.FrameRewindFiles, SessionID: idAlpha, RewindTarget: "T"},
		{Kind: rpc.FrameRewindBoth, SessionID: idAlpha, RewindTarget: "T", RewindLastSeen: "S"},
	} {
		c.send(f)
		if got := c.await("a refusal", func(f rpc.Frame) bool { return f.Kind == rpc.FrameError }); !strings.Contains(got.Text, "permission request") {
			t.Errorf("%s: error = %q, want it to name the outstanding ask", f.Kind, got.Text)
		}
	}
	if got := stateOf(c.status(), idAlpha); got != rpc.StateBlocked {
		t.Errorf("after the refusals the session reports %q, want %q", got, rpc.StateBlocked)
	}
}

func TestAFileRewindWithoutItsUUIDsIsRefused(t *testing.T) {
	fakeClaudeOnPath(t, "rewind")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	c.awaitEvent(idAlpha, "ready")
	for _, f := range []rpc.Frame{
		{Kind: rpc.FrameRewindPreview, SessionID: idAlpha},
		{Kind: rpc.FrameRewindFiles, SessionID: idAlpha},
		{Kind: rpc.FrameRewindBoth, SessionID: idAlpha, RewindTarget: "T"},
	} {
		c.send(f)
		c.await(f.Kind+"'s refusal", func(f rpc.Frame) bool { return f.Kind == rpc.FrameError })
	}
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "after"})
	c.awaitEvent(idAlpha, "after")
	for _, f := range c.seen {
		if isFilesReceipt(f) || isConversationReceipt(f) {
			t.Fatalf("a refused frame still reached stdin: %+v", f.Event)
		}
	}
}

// A restore queued behind another window's send is refused: the send has
// marked its turn owed by the time the restore is applied, so a restore aimed
// from a stale idle never rewrites files under a running turn.
func TestARestoreIsRefusedWhileATurnIsRunning(t *testing.T) {
	fakeClaudeOnPath(t, "rewind")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	c.awaitEvent(idAlpha, "ready")

	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "hold this turn open"})
	for _, f := range []rpc.Frame{
		{Kind: rpc.FrameRewindFiles, SessionID: idAlpha, RewindTarget: "T"},
		{Kind: rpc.FrameRewindBoth, SessionID: idAlpha, RewindTarget: "T", RewindLastSeen: "S"},
	} {
		c.send(f)
		if got := c.await("a refusal", func(f rpc.Frame) bool { return f.Kind == rpc.FrameError }); !strings.Contains(got.Text, "working") {
			t.Errorf("%s: error = %q, want it to say the session is working", f.Kind, got.Text)
		}
	}
	for _, f := range c.seen {
		if isFilesReceipt(f) {
			t.Fatalf("a restore reached a session mid-turn: %+v", f.Event.Files)
		}
	}
}

// Both is one operation on the agent's input: a send queued behind it is not
// written until the conversation rewind is, so nothing can land between the
// restore and the rewind - the fake reads its stdin in order, so the
// conversation's receipt arriving before the send's echo is that order.
func TestBothHoldsTheAgentsInputUntilItsRestoreAnswers(t *testing.T) {
	fakeClaudeOnPath(t, "rewind")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	c.awaitEvent(idAlpha, "ready")

	c.send(rpc.Frame{Kind: rpc.FrameRewindBoth, SessionID: idAlpha, RewindTarget: "SLOW", RewindLastSeen: "S"})
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "after"})
	c.awaitEvent(idAlpha, "after")
	conversation := false
	for _, f := range c.seen {
		if isConversationReceipt(f) {
			conversation = true
		}
		if f.Event != nil && strings.Contains(f.Event.Text, "after") && !conversation {
			t.Fatal("the send reached stdin between both's restore and its conversation rewind")
		}
	}
}

// A turn Wake did not ask for - a background task's ending, a scheduled loop -
// runs its tools with nothing owed. The refusal reads the state the report
// draws, so a restore waits for that tool too.
func TestARestoreIsRefusedWhileAnUnaskedTurnRunsATool(t *testing.T) {
	a := newAgent("s1", "alex", "main", "/repo/api", "", nil, func() {})
	if err := a.restoreRefusal(); err != nil {
		t.Fatalf("an idle agent refused a restore: %v", err)
	}
	a.observe(core.Event{Kind: core.KindToolUse, Tool: &core.ToolCall{Name: "Write", Display: "a.go"}})
	if err := a.restoreRefusal(); err == nil || !strings.Contains(err.Error(), "working") {
		t.Fatalf("restoreRefusal = %v with a tool running on an unasked turn, want a refusal naming it working", err)
	}
}

// A restore claude never answers frees the agent's input after a bound rather
// than holding it - and every interrupt and stop queued behind it - for good.
func TestARestoreThatIsNeverAnsweredFreesTheInput(t *testing.T) {
	prev := restoreAnswerWait
	restoreAnswerWait = 200 * time.Millisecond
	t.Cleanup(func() { restoreAnswerWait = prev })
	fakeClaudeOnPath(t, "rewind")
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	c.awaitEvent(idAlpha, "ready")

	c.send(rpc.Frame{Kind: rpc.FrameRewindBoth, SessionID: idAlpha, RewindTarget: "NEVER", RewindLastSeen: "S"})
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "after"})
	if got := c.await("the restore's timeout", func(f rpc.Frame) bool { return f.Kind == rpc.FrameError }); !strings.Contains(got.Text, "did not answer") {
		t.Errorf("error = %q, want it to say the restore went unanswered", got.Text)
	}
	c.awaitEvent(idAlpha, "after")
	for _, f := range c.seen {
		if isConversationReceipt(f) {
			t.Fatal("the conversation was rewound over a restore nobody answered")
		}
	}
	if got := stateOf(c.status(), idAlpha); got == rpc.StateSilent {
		t.Errorf("an unanswered restore marked the agent %q: no write failed", got)
	}
}
