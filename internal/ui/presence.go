package ui

// Whether the reader is at the window: the one fact "you left off here"
// (roomrule.go) and the away picker (awaypicker.go) ask. Judged when a line
// arrives or a focus report does - never on a timer - from two moments the window
// holds in memory and never writes: the last key or click, and the blur.

import (
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// awayAfter is how long with no key or click makes the reader away; a blurred
// window is away at once. WAKE_AWAY_AFTER shortens it for a take or a test
// (App.WithAwayAfter).
const awayAfter = 3 * time.Minute

// presence is when the reader last touched the window, when it lost focus and when
// it got it back. The zero value is a window nobody has touched yet, which is never
// away.
type presence struct{ lastInput, blurredAt, refocusedAt time.Time }

// typed is a key or a click at now: the reader is here, whatever a missed focus
// report said (App.Update's rule for a typed key).
func (p presence) typed(now time.Time) presence {
	p.lastInput, p.blurredAt = now, time.Time{}
	return p
}

// blurred is the window losing focus at now; the first report stands.
func (p presence) blurred(now time.Time) presence {
	if p.blurredAt.IsZero() {
		p.blurredAt = now
	}
	return p
}

// refocused is the window regaining focus: the idle count starts again from now.
// It is no input - what a key or click has seen is read off lastInput alone.
func (p presence) refocused(now time.Time) presence {
	p.blurredAt, p.refocusedAt = time.Time{}, now
	return p
}

// left is when the reader left and whether they are away at now: the blur, else
// the last input once after has passed since it.
func (p presence) left(now time.Time, after time.Duration) (time.Time, bool) {
	if !p.blurredAt.IsZero() {
		return p.blurredAt, true
	}
	since := p.lastInput
	if p.refocusedAt.After(since) {
		since = p.refocusedAt
	}
	if !since.IsZero() && now.Sub(since) >= after {
		return since, true
	}
	return time.Time{}, false
}

// noticed folds a message into where the reader is: a key or a click is them being
// here, a focus report is the window's. The window's own first message starts the
// idle count, so a window nobody has touched is not away from its opening.
func (a App) noticed(msg tea.Msg) App {
	now := clock()
	switch msg.(type) {
	case tea.KeyMsg, tea.MouseMsg:
		a.presence = a.presence.typed(now)
	case tea.BlurMsg:
		a.presence = a.presence.blurred(now)
	case tea.FocusMsg:
		a.presence = a.presence.refocused(now)
	}
	if a.presence.lastInput.IsZero() {
		a.presence.lastInput = now
	}
	return a
}

// WithAwayAfter sets how long with no key or click makes the reader away; 0 keeps
// awayAfter. cmd/wake reads WAKE_AWAY_AFTER for it.
func (a App) WithAwayAfter(d time.Duration) App {
	a.awayAfter = d
	return a
}
