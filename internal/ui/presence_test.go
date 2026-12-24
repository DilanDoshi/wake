package ui

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"
)

var presenceAt = time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)

func TestAReaderAtTheKeysIsNotAway(t *testing.T) {
	p := presence{}.typed(presenceAt)
	if _, away := p.left(presenceAt.Add(awayAfter-time.Second), awayAfter); away {
		t.Fatal("away a second short of the threshold")
	}
}

func TestThreeMinutesWithNoInputIsAwayFromTheLastInput(t *testing.T) {
	p := presence{}.typed(presenceAt)
	left, away := p.left(presenceAt.Add(awayAfter), awayAfter)
	if !away || !left.Equal(presenceAt) {
		t.Fatalf("left, away = %v, %v; want the last input %v", left, away, presenceAt)
	}
}

func TestABlurredWindowIsAwayFromTheBlurAtOnce(t *testing.T) {
	p := presence{}.typed(presenceAt).blurred(presenceAt.Add(time.Minute))
	left, away := p.left(presenceAt.Add(time.Minute+time.Second), awayAfter)
	if !away || !left.Equal(presenceAt.Add(time.Minute)) {
		t.Fatalf("left, away = %v, %v; want the blur's own time", left, away)
	}
}

func TestAnInputHealsAMissedFocusReport(t *testing.T) {
	p := presence{}.blurred(presenceAt).typed(presenceAt.Add(time.Second))
	if _, away := p.left(presenceAt.Add(2*time.Second), awayAfter); away {
		t.Fatal("still away after a key")
	}
}

// A window that never heard from the reader has no moment to measure from, so it
// is not away: a test's, a board tile's and a window's first frame.
func TestAWindowThatHasHadNoInputYetIsNotAway(t *testing.T) {
	if _, away := (presence{}).left(presenceAt.Add(time.Hour), awayAfter); away {
		t.Fatal("a zero presence is away")
	}
}

// A refocus restarts the idle count: without it a long blur leaves the last input
// hours old and the very next line would read as another absence.
func TestRefocusingRestartsTheIdleCount(t *testing.T) {
	p := presence{}.typed(presenceAt).blurred(presenceAt.Add(time.Minute)).refocused(presenceAt.Add(10 * time.Minute))
	if _, away := p.left(presenceAt.Add(10*time.Minute+time.Second), awayAfter); away {
		t.Fatal("away a second after refocusing")
	}
}

func TestABlurNeedsOnlyTheFirstReport(t *testing.T) {
	p := presence{}.blurred(presenceAt).blurred(presenceAt.Add(time.Minute))
	if !p.blurredAt.Equal(presenceAt) {
		t.Fatalf("a second blur report moved the moment to %v", p.blurredAt)
	}
}

// Getting the window back is not a key: a rule drawn while the reader was out is
// still unseen when they return, so the pointer row stays until they type.
func TestRefocusingIsNoInput(t *testing.T) {
	p := presence{}.typed(presenceAt).blurred(presenceAt.Add(time.Minute)).refocused(presenceAt.Add(2 * time.Minute))
	if !p.lastInput.Equal(presenceAt) {
		t.Fatalf("lastInput = %v after a refocus, want the last key's %v", p.lastInput, presenceAt)
	}
}

func notedAt(t *testing.T, a App, at time.Time, msg tea.Msg) App {
	t.Helper()
	holdClock(t, at)
	return a.noticed(msg)
}

// A key press or a click is the reader being here; a wheel notch, a drag or a paste is the
// reader being busy with the window - which the terminal delivers over a window without
// focus - so it neither clears a blur nor acknowledges a rule drawn while they were out.
func TestOnlyAKeyOrAClickIsInputAndAWheelOrAPasteIsOnlyActivity(t *testing.T) {
	for name, tc := range map[string]struct {
		msg   tea.Msg
		typed bool
	}{
		"a key":     {tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}}, true},
		"a click":   {tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonLeft}, true},
		"a paste":   {tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}, Paste: true}, false},
		"a wheel":   {tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelUp}, false},
		"a drag":    {tea.MouseMsg{Action: tea.MouseActionMotion, Button: tea.MouseButtonLeft}, false},
		"a release": {tea.MouseMsg{Action: tea.MouseActionRelease, Button: tea.MouseButtonLeft}, false},
	} {
		t.Run(name, func(t *testing.T) {
			a := App{presence: presence{}.typed(presenceAt).blurred(presenceAt.Add(time.Second))}
			a = notedAt(t, a, presenceAt.Add(time.Minute), tc.msg)
			gotTyped := a.presence.lastInput.Equal(presenceAt.Add(time.Minute))
			healed := a.presence.blurredAt.IsZero()
			if gotTyped != tc.typed || healed != tc.typed {
				t.Fatalf("typed=%v healed-the-blur=%v, want both %v", gotTyped, healed, tc.typed)
			}
			if got := a.presence.touchedAt.Equal(presenceAt.Add(time.Minute)); got == tc.typed && !tc.typed {
				t.Fatalf("activity not recorded")
			}
		})
	}
}

// Activity keeps the reader from being idle, so a long read with the wheel is not an absence.
func TestAWheelKeepsTheReaderFromBeingIdle(t *testing.T) {
	p := presence{}.typed(presenceAt).touched(presenceAt.Add(awayAfter - time.Second))
	if _, away := p.left(presenceAt.Add(awayAfter+time.Second), awayAfter); away {
		t.Fatal("a reader turning the wheel a second ago is away")
	}
}

// The window's first message starts the idle count; a window nobody touched is not away from its opening.
func TestTheFirstMessageSeedsTheIdleCount(t *testing.T) {
	a := notedAt(t, App{}, presenceAt, tea.WindowSizeMsg{Width: 80, Height: 24})
	if !a.presence.lastInput.Equal(presenceAt) {
		t.Fatalf("lastInput = %v after the first message, want %v", a.presence.lastInput, presenceAt)
	}
}

// What the pointer row reads is what the App last heard: a key after the rule was drawn ends it,
// through the pane's own draw.
func TestAKeyAfterTheRuleEndsThePointerThroughTheAppsDraw(t *testing.T) {
	a := awayApp(t).withSize(160, 24)
	a = absent(t, a, awayAfter)
	for i := range 30 {
		a = said(a, "s1", fmt.Sprintf("line %02d", i))
	}
	draw := func() string { return ansi.Strip(a.roomPane("", 120, 20)) }
	if !strings.Contains(draw(), "/since jumps there") {
		t.Fatalf("setup: no pointer row:\n%s", draw())
	}
	holdClock(t, awayStart.Add(awayAfter+time.Second))
	a = a.noticed(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if strings.Contains(draw(), "/since jumps there") {
		t.Fatalf("the pointer outlived a key:\n%s", draw())
	}
}
