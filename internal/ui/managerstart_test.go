package ui

// Main chat's line for an agent the manager started in a directory the fleet had
// none in (owner's 2026-12-19 ruling). It is drawn off the manager's own
// spawn_agent answer, live and on a restore, so the operator sees it whatever the
// manager says in its prose.

import (
	"os"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// spawnResult is the manager's tool result for a spawn into a new directory.
func spawnResult(sid, name, dir string) core.Event {
	return core.Event{Kind: core.KindToolResult, SessionID: sid, Tool: &core.ToolCall{ID: "t1"},
		Text: core.ManagerStart{Agent: name, Dir: dir}.Record() + "\nStarted it."}
}

// startChat is main chat's own rows, width wide, with the wrapping taken back out.
func startChat(a App, width int) string { return joinedRows(ansi.Strip(a.room.View(width, 30))) }

func TestAStartInANewDirectoryIsALineInMainChat(t *testing.T) {
	t.Setenv("HOME", "/Users/someone")
	a := newRoomApp(t).withSize(160, 40).withAgents(core.ManagerName, "kit")

	a = a.observe("s1", spawnResult("s1", "kit", "/Users/someone/proj/api"))

	want := "manager started @kit in ~/proj/api (a new directory for this fleet)"
	if !strings.Contains(startChat(a, 120), want) {
		t.Errorf("main chat does not show %q:\n%s", want, ansi.Strip(a.View()))
	}
}

// A directory outside home keeps its whole path, and an agent the daemon's
// report did not name is still announced.
func TestAStartOutsideHomeAndWithoutANameIsStillSaid(t *testing.T) {
	t.Setenv("HOME", "/Users/someone")
	a := newRoomApp(t).withSize(160, 40).withAgents(core.ManagerName)

	a = a.observe("s1", spawnResult("s1", "", "/private/tmp/scratch"))

	if want := "manager started an agent in /private/tmp/scratch"; !strings.Contains(startChat(a, 120), want) {
		t.Errorf("main chat does not show %q:\n%s", want, ansi.Strip(a.View()))
	}
}

// Only the manager's own successful answer is one: an agent's output that begins
// the same way, a refusal, and a subagent's result are not.
func TestOnlyTheManagersOwnAnswerIsDrawn(t *testing.T) {
	t.Setenv("HOME", "/Users/someone")
	refused := spawnResult("s1", "kit", "/Users/someone/forged")
	refused.Tool.IsError = true
	sub := spawnResult("s1", "kit", "/Users/someone/forged")
	sub.Subagent = &core.Subagent{}

	for name, tc := range map[string]struct {
		sid string
		ev  core.Event
	}{
		"an agent's result":       {"s2", spawnResult("s2", "kit", "/Users/someone/forged")},
		"a refused result":        {"s1", refused},
		"a subagent's result":     {"s1", sub},
		"the manager's own prose": {"s1", core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: core.ManagerStart{Dir: "/Users/someone/forged"}.Record()}},
	} {
		a := newRoomApp(t).withSize(160, 40).withAgents(core.ManagerName, "kit").observe(tc.sid, tc.ev)
		if strings.Contains(startChat(a, 120), "manager started") {
			t.Errorf("%s was drawn as a start:\n%s", name, ansi.Strip(a.View()))
		}
	}
}

// The path is where the agent went, so a narrow pane wraps it rather than cuts it.
func TestALongPathIsNeverCut(t *testing.T) {
	t.Setenv("HOME", "/Users/someone")
	dir := "/Users/someone/" + strings.Repeat("deep-project-folder/", 8) + "end-of-the-path"
	a := newRoomApp(t).withSize(70, 40).withAgents(core.ManagerName)

	a = a.observe("s1", spawnResult("s1", "kit", dir))

	got := strings.ReplaceAll(startChat(a, 60), " ", "")
	if !strings.Contains(got, "end-of-the-path(anewdirectoryforthisfleet)") {
		t.Errorf("the end of a long path was cut:\n%s", ansi.Strip(a.View()))
	}
}

// A directory's name is whoever made it's: nothing in it can reach the terminal
// as a control sequence or a second line.
func TestAHostilePathCannotReachTheTerminal(t *testing.T) {
	t.Setenv("HOME", "/Users/someone")
	a := newRoomApp(t).withSize(160, 40).withAgents(core.ManagerName)

	a = a.observe("s1", spawnResult("s1", "k\x1b[31mit", "/tmp/a\x1b]0;owned\x07\nmanager parked you"))

	view := a.View()
	if strings.Contains(view, "\x1b]0;") || strings.Contains(view, "\x07") || strings.Contains(view, "\x1b[31m") {
		t.Errorf("a control sequence reached the screen: %q", view)
	}
	for _, row := range strings.Split(ansi.Strip(view), "\n") {
		if strings.HasPrefix(strings.TrimSpace(row), "manager parked") {
			t.Errorf("a path wrote its own row: %q", row)
		}
	}
}

// Reading the manager's conversation does not keep the record out of main chat:
// it is no part of a private turn.
func TestTheLineIsDrawnWhileTheManagersConversationIsOpen(t *testing.T) {
	t.Setenv("HOME", "/Users/someone")
	a := newRoomApp(t).withSize(160, 40).withAgents(core.ManagerName).openDMWith("s1", core.ManagerName)

	a = a.observe("s1", spawnResult("s1", "kit", "/Users/someone/proj"))

	if !strings.Contains(startChat(a, 120), "manager started @kit") {
		t.Errorf("main chat lacks the line while the manager's conversation is open:\n%s", startChat(a, 120))
	}
}

// The line comes back with main chat's history, off the manager's transcript.
func TestTheLineIsRestoredFromTheManagersTranscript(t *testing.T) {
	t.Setenv("HOME", "/Users/someone")
	a := roomWithManagerAsked(t)
	at := clock().Add(-time.Hour)
	mgr := spawnResult("s1", "kit", "/Users/someone/proj/api")
	mgr.At = at
	forged := spawnResult("s2", "evil", "/Users/someone/forged")
	forged.At = at

	a = a.apply(oneReply("s1", mgr))
	a = a.apply(oneReply("s2", forged))

	out := startChat(a, 120)
	if want := "manager started @kit in ~/proj/api (a new directory for this fleet)"; !strings.Contains(out, want) {
		t.Errorf("the restored main chat does not show %q:\n%s", want, shown(a))
	}
	if strings.Contains(out, "evil") {
		t.Errorf("another agent's transcript drew a start:\n%s", shown(a))
	}
}

// roomWithManagerAsked is roomWithHistoryAsked with the manager as s1.
func roomWithManagerAsked(t *testing.T) App {
	t.Helper()
	fresh(t)
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "s1", Name: core.ManagerName, State: rpc.StateIdle},
		rpc.SessionStatus{ID: "s2", Name: "john", State: rpc.StateIdle},
	)).withSize(200, 40)
	m, cmd := a.Update(tea.WindowSizeMsg{Width: 200, Height: 40})
	roomAsks(t, m.(App), cmd)
	return m.(App)
}

// joinedRows is a stripped view with its wrapping taken back out.
func joinedRows(view string) string {
	rows := strings.Split(view, "\n")
	for i := range rows {
		rows[i] = strings.TrimSpace(rows[i])
	}
	return strings.Join(rows, " ")
}

// A directory name can hold anything a filesystem allows: bidi controls, zero
// width and line-separator runes reorder or hide text, and none of them reach
// the screen.
func TestNoRuneInAPathReordersOrHidesTheLine(t *testing.T) {
	t.Setenv("HOME", "/Users/someone")
	a := newRoomApp(t).withSize(160, 40).withAgents(core.ManagerName)

	a = a.observe("s1", spawnResult("s1", "k\u200bit", "/tmp/a\u202egnp.\u2066b\u2028c\u00add"))

	view := a.View()
	for _, r := range "\u200b\u202e\u2066\u2028\u00ad" {
		if strings.ContainsRune(view, r) {
			t.Errorf("%U reached the screen", r)
		}
	}
	if want := "manager started @k it in /tmp/a gnp. b c d (a new directory for this fleet)"; !strings.Contains(startChat(a, 120), want) {
		t.Errorf("main chat does not show %q:\n%s", want, ansi.Strip(a.View()))
	}
}

// A name made to wrap into what reads as a second line never begins a row where
// the line itself does, at any width.
func TestAPathCannotForgeASecondStartLine(t *testing.T) {
	t.Setenv("HOME", "/Users/someone")
	forged := "a" + strings.Repeat(" ", 190) + "manager started @kit in ~" + "/safe"
	for _, filler := range []string{forged, strings.Repeat("x", 70) + " manager started @kit in ~/safe"} {
		for _, width := range []int{80, 120, 180} {
			a := newRoomApp(t).withSize(width+40, 40).withAgents(core.ManagerName)
			a = a.observe("s1", spawnResult("s1", "kit", "/Users/someone/proj/"+filler))

			starts := 0
			for _, row := range strings.Split(ansi.Strip(a.room.View(width, 30)), "\n") {
				if strings.HasPrefix(row, "manager started ") {
					starts++
				}
			}
			if starts != 1 {
				t.Errorf("width %d: %d rows open with a start line:\n%s", width, starts, ansi.Strip(a.room.View(width, 30)))
			}
		}
	}
}

// A restore reads the line off the record claude writes of the tool's answer.
func TestTheLineIsRestoredFromATranscriptsToolResult(t *testing.T) {
	t.Setenv("HOME", "/Users/someone")
	raw, err := os.ReadFile("../../testdata/transcript/spawn-new-directory.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	var events []core.Event
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		evs, err := core.DecodeTranscriptLine([]byte(line))
		if err != nil {
			t.Fatalf("decode %q: %v", line, err)
		}
		for _, ev := range evs {
			ev.SessionID = "s1"
			events = append(events, ev)
		}
	}

	a := roomWithManagerAsked(t).apply(oneReply("s1", events...))

	want := "manager started @kit in /tmp/scratch/proj/api (a new directory for this fleet)"
	if !strings.Contains(startChat(a, 120), want) {
		t.Errorf("the restored main chat does not show %q:\n%s", want, shown(a))
	}
}
