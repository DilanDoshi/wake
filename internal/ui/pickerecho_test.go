package ui

// A /model or /effort pick in main chat or a team's chat is drawn as the typed form
// is: the words as the operator aimed them, `@thea /model claude-opus-5-6`, so the
// line says who it went to. It used to draw the bare command, which named nobody
// (Dilan, 2026-12-27). A conversation names its agent in its own header and draws
// the bare command still.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// pickedFrom types draft (a bare /model or /effort, aimed or not) in the focused
// chat and confirms the menu's first row, returning the App and what reached the daemon.
func pickedFrom(t *testing.T, a App, draft string) (App, []rpc.Frame) {
	t.Helper()
	m, _ := typeAndSubmit(a, draft)
	a = m.(App)
	if !a.picker.Open() {
		t.Fatalf("%q opened no menu", draft)
	}
	got, cmd := pressKey(a, kmsg(tea.KeyEnter))
	if got.picker.Open() {
		t.Fatalf("%q: the menu is still up after ↵", draft)
	}
	return got, sentFrames(t, got, cmd)
}

// echoedRows is the rows of a pane that carry a /model or /effort line.
func echoedRows(t *testing.T, a App, id string) []string {
	t.Helper()
	var rows []string
	for _, row := range strings.Split(chatText(t, a, id), "\n") {
		if row = strings.TrimSpace(row); strings.Contains(row, "/model") || strings.Contains(row, "/effort") {
			rows = append(rows, row)
		}
	}
	return rows
}

// Every way to aim a bare command draws once, with the words that aimed it, and
// writes one frame per agent it reached.
func TestAPickIsDrawnWithWhoItWasAimedAtInMainChat(t *testing.T) {
	for _, tc := range []struct {
		draft, echo string
		frames      int
	}{
		{"@thea /model", "@thea /model claude-opus-5-6", 1},
		{"@thea /effort", "@thea /effort low", 1},
		{"@backend /model", "@backend /model claude-opus-5-6", 2},
		{"@all /effort", "@all /effort low", 4},
		{"@Backend /model", "@Backend /model claude-opus-5-6", 2}, // as typed, not as the team is named
		{"/model", "/model claude-opus-5-6", 1},                   // nobody named: the manager, as every unaddressed line
	} {
		t.Run(tc.draft, func(t *testing.T) {
			a, frames := pickedFrom(t, channelRoom(t), tc.draft)
			if len(frames) != tc.frames {
				t.Errorf("%d frames written, want %d: %+v", len(frames), tc.frames, frames)
			}
			if rows := echoedRows(t, a, a.focus); len(rows) != 1 || rows[0] != tc.echo {
				t.Errorf("main chat draws %q, want exactly [%q]", rows, tc.echo)
			}
		})
	}
}

// A team's chat draws it as the team's own pane does, and main chat beside it too.
func TestAPickInATeamChatIsDrawnWithWhoItWasAimedAt(t *testing.T) {
	for _, tc := range []struct{ draft, echo string }{
		{"@thea /model", "@thea /model claude-opus-5-6"},
		{"@sydney /effort", "@sydney /effort low"},
		{"/model", "/model claude-opus-5-6"},
	} {
		t.Run(tc.draft, func(t *testing.T) {
			a, frames := pickedFrom(t, backendChat(t), tc.draft)
			if len(frames) != 1 {
				t.Errorf("%d frames written, want 1: %+v", len(frames), frames)
			}
			for _, pane := range []string{teamChatID("backend"), ""} {
				if rows := echoedRows(t, a, pane); len(rows) != 1 || rows[0] != tc.echo {
					t.Errorf("pane %q draws %q, want exactly [%q]", pane, rows, tc.echo)
				}
			}
		})
	}
}

// The pick takes the typed form's channel rule: drawn where it was typed, said to be
// outside when its agents are, and hidden from a channel it has nothing to do with.
func TestAPickKeepsTheChannelItWasTypedIn(t *testing.T) {
	for _, tc := range []struct {
		channel, draft, echo, who string
		outside                   bool
	}{
		{"frontend", "@backend /model", "@backend /model claude-opus-5-6", "@backend", true},
		{"frontend", "@sydney /effort", "@sydney /effort low", "@sydney", true},
		{"frontend", "@delta /model", "@delta /model claude-opus-5-6", "@delta", false},
		{"frontend", "@all /model", "@all /model claude-opus-5-6", "@all", false},
		{"frontend", "/model", "/model claude-opus-5-6", "@" + core.ManagerName, false},
	} {
		t.Run(tc.channel+" "+tc.draft, func(t *testing.T) {
			a, _ := pickedFrom(t, threeTeamRoom(t).selectChannel(tc.channel), tc.draft)
			if !strings.Contains(shown(a), tc.echo) {
				t.Errorf("the pick typed in %s is not drawn there:\n%s", tc.channel, shown(a))
			}
			assertOutsideNotice(t, tc.who, tc.channel, tc.outside)
		})
	}
	a, _ := pickedFrom(t, threeTeamRoom(t).selectChannel("frontend"), "@backend /model")
	if got := shown(a.selectChannel("infra")); strings.Contains(got, "@backend /model claude-opus-5-6") {
		t.Errorf("a pick aimed at backend is drawn under infra:\n%s", got)
	}
	for _, channel := range []string{"backend", core.BroadcastName} {
		if got := shown(a.selectChannel(channel)); !strings.Contains(got, "@backend /model claude-opus-5-6") {
			t.Errorf("a pick aimed at backend is not drawn under %s:\n%s", channel, got)
		}
	}
}

// A pick messaged who it reached alone, as the typed form did: that agent leads the
// room's @ menu.
func TestAPickCountsAsMessagingTheAgentItReached(t *testing.T) {
	a, _ := pickedFrom(t, channelRoom(t), "@thea /model")
	if len(a.messaged) == 0 || a.messaged[0] != "s2" {
		t.Errorf("messaged %v, want thea (s2) first", a.messaged)
	}
	a, _ = pickedFrom(t, channelRoom(t), "@backend /model")
	if len(a.messaged) != 0 {
		t.Errorf("a team pick marked %v as messaged", a.messaged)
	}
}

// The typed form with its argument and the pick of the same words are one line.
func TestAPickDrawsWhatTheTypedFormDraws(t *testing.T) {
	typed, _ := typeAndSubmit(channelRoom(t), "@thea /model claude-opus-5-6")
	picked, _ := pickedFrom(t, channelRoom(t), "@thea /model")
	if a, b := echoedRows(t, typed.(App), ""), echoedRows(t, picked, ""); strings.Join(a, "\n") != strings.Join(b, "\n") {
		t.Errorf("typed draws %q, picked draws %q", a, b)
	}
}

// A conversation's pane names its agent in its header, so its echo says no more.
func TestAPickInAConversationDrawsTheBareCommand(t *testing.T) {
	fresh(t)
	conn, _ := pipeClient(t)
	a := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(100, 30)
	m, _ := typeAndSubmit(a, SlashPrefix+modelCommand)
	got, _ := pressKey(m.(App), kmsg(tea.KeyEnter))
	view := stripANSI(got.View())
	if !strings.Contains(view, "/model claude-opus-5-6") || strings.Contains(view, "@alex /model") {
		t.Errorf("the conversation does not draw the bare command:\n%s", view)
	}
}
