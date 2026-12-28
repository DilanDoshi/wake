//go:build unix

// /ping on a real screen: the bytes a window writes to its terminal. The real
// binary runs in a pty, a terminal that reports its focus (the DECSET 1004
// reports are written the way a terminal sends them) and agents that ask for a
// permission. internal/ui holds the rules in process; this is what reaches the tty.

package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/hinshun/vt10x"
)

// oscSequence is any operating-system command: a title, a clipboard write and a
// notification all end in a BEL, which is the one thing a bell must not be mistaken for.
var oscSequence = regexp.MustCompile("\x1b\\][^\x07\x1b]*(\x07|\x1b\\\\)")

// notification is an OSC 9: what a terminal that shows one is written.
var notification = regexp.MustCompile("\x1b\\]9;([^\x07\x1b]*)\x07")

// notifications are the texts of every OSC 9 the binary has written.
func (s *screen) notifications() []string {
	var out []string
	for _, m := range notification.FindAllStringSubmatch(s.raw.String(), -1) {
		out = append(out, m[1])
	}
	return out
}

// bells is how many bells the binary has rung, outside any sequence.
func (s *screen) bells() int {
	return strings.Count(oscSequence.ReplaceAllString(s.raw.String(), ""), "\a")
}

// awaitNotifications waits for the binary to have written n notifications, then
// for the screen to settle and checks no more came with it.
func (s *screen) awaitNotifications(n int) []string {
	s.t.Helper()
	for deadline := time.Now().Add(screenTimeout); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if len(s.notifications()) >= n {
			break
		}
	}
	s.settle()
	got := s.notifications()
	if len(got) != n {
		s.t.Fatalf("the binary wrote %d notifications %q, want %d.\n%s", len(got), got, n, s.dump())
	}
	return got
}

// awaitBells is awaitNotifications for a terminal that shows none.
func (s *screen) awaitBells(n int) {
	s.t.Helper()
	for deadline := time.Now().Add(screenTimeout); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if s.bells() >= n {
			break
		}
	}
	s.settle()
	if got := s.bells(); got != n {
		s.t.Fatalf("the binary rang %d bells, want %d.\n%s", got, n, s.dump())
	}
}

// pingFleet is main chat with agents in it, and the colour the query box's top edge
// is drawn in while the window has the keyboard.
type pingFleet struct {
	*screen
	accent vt10x.Color
}

// boxBorder is the colour of the query box's top edge: the accent while the window
// has the keyboard, plain once it reports being away.
func (s *screen) boxBorder() vt10x.Color {
	s.t.Helper()
	for row, line := range s.lines() {
		if at := strings.Index(line, "╭"); at >= 0 && strings.Contains(line, "main chat") {
			s.term.Lock()
			defer s.term.Unlock()
			return s.term.Cell(utf8.RuneCountInString(line[:at]), row).FG
		}
	}
	s.t.Fatalf("no query box under main chat.\n%s", s.dump())
	return 0
}

// awaitBox waits for the query box to be drawn in the accent (the window has the
// keyboard) or plain (it does not).
func (s *pingFleet) awaitBox(accented bool) {
	s.t.Helper()
	for deadline := time.Now().Add(screenTimeout); (s.boxBorder() == s.accent) != accented; time.Sleep(20 * time.Millisecond) {
		if time.Now().After(deadline) {
			s.t.Fatalf("the query box never went accented=%v.\n%s", accented, s.dump())
		}
	}
}

// leaveAfter sends a line and reports the window lost once it has had the line,
// each waited for on the screen, and only then lets the fake agent ask (gate). The
// line is a key, which says the window has the keyboard, so the report has to come
// after it, and the ask after the report; a sleep orders none of them.
func (s *pingFleet) leaveAfter(line string) {
	s.t.Helper()
	_ = os.Remove(askGate(s.t))
	s.send(line + "\r")
	s.awaitBox(true)
	s.send(reportLost)
	s.awaitBox(false)
	if err := os.WriteFile(askGate(s.t), nil, 0o600); err != nil {
		s.t.Fatal(err)
	}
}

// askGate is the file the fake agent's late ask waits for.
func askGate(t *testing.T) string { return os.Getenv(askGateEnv) }

// startPingFleet is main chat with the agents named, each a fresh agent.
func startPingFleet(t *testing.T, names ...string) *pingFleet {
	t.Helper()
	withScriptedAgent(t, scriptPauses)
	t.Setenv(pauseLogEnv, filepath.Join(t.TempDir(), "pause.log"))
	t.Setenv(askGateEnv, filepath.Join(t.TempDir(), "ask.gate"))
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, 130, 36)
	s.await("ready")
	s.send("\x17") // ⌃W: close the opened pane, main chat focused
	s.await("main chat")
	for _, n := range names {
		s.send("/new " + n + "\r")
		s.await("@" + n + " started")
		s.await("> @" + n)
		s.send("\x1b")
		s.settle()
	}
	return &pingFleet{screen: s, accent: s.boxBorder()}
}

func TestAPingIsOneNotificationAndAskSecondsLaterRingsNothingWhileTheWindowIsAway(t *testing.T) {
	asTerminal(t, "TERM_PROGRAM=ghostty")
	s := startPingFleet(t, "w1", "w2", "w3")

	// An ask the window sees while it has the keyboard rings nothing.
	s.send("@w1 ask now\r")
	s.await("1 need you")
	s.settle()
	if got := s.notifications(); len(got) != 0 {
		t.Fatalf("a window with the keyboard was written %q", got)
	}

	// An agent that starts waiting while the window is away rings once, naming it.
	s.leaveAfter("@w2 late ask")
	s.await("2 need you")
	if got := s.awaitNotifications(1); got[0] != "wake: w2 and 1 more need you" {
		t.Errorf("the first ask while away was written %q, want %q", got[0], "wake: w2 and 1 more need you")
	}

	// Another seconds later is inside the cooldown, so it rings nothing. (That one a
	// cooldown later rings is pinned with a clock in internal/ui, not waited for here.)
	s.leaveAfter("@w3 late ask")
	s.await("3 need you")
	s.awaitNotifications(1)
}

// A terminal that shows no notification is rung, and /ping @who rings once when
// that agent's turn ends - from a window that has the keyboard, which is how a
// terminal that reports no focus is ever pinged.
func TestAPingIsABellOnATerminalThatShowsNoNotificationAndAnArmedAgentRingsWhenItsTurnEnds(t *testing.T) {
	s := startPingFleet(t, "w1", "w2")

	s.leaveAfter("@w1 late ask")
	s.await("1 need you")
	s.awaitBells(1)
	if got := s.notifications(); len(got) != 0 {
		t.Errorf("a terminal wake cannot tell was written notifications %q", got)
	}

	s.send("@w2 hold the line\r")
	s.await("hold the line")
	// The echo of the line is not the window knowing the agent is in a turn: /ping @w2
	// is refused until the report says so, and the strip is the window's own count.
	s.await("1 working")
	s.send("/ping @w2\r")
	s.await("one ping when @w2's turn ends")
	s.settle()
	if got := s.bells(); got != 1 {
		t.Fatalf("arming rang %d bells in all, want the one the ask rang", got)
	}
	s.send("/pause @w2\r")
	s.awaitBells(2)
}
