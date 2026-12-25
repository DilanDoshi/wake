package ui

// The rate-limit warning is a timed pop-up above the composer, not a line in
// the scrollback.
//
// Claude emits a rate_limit_event once per process on the first turn that hits
// the API, then whenever a figure moves; a warning or exhausted status
// (core.NoticeRateLimited) is the one worth surfacing, and it is a fact about
// *now* - "you are close to your usage limit" - not a thing that happened in
// the conversation. So it goes to the notice row internal/notice already owns
// and clears itself after the linger every notice gets (noticelinger.go),
// rather than standing forever in the transcript like a failure does.

import (
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// The two heads of the line: claude's warning, and any other status past it,
// which no recording has (deferred.md) and so is told as the limit.
const (
	rateLimitApproaching = "usage limit approaching"
	rateLimitReached     = "usage limit reached"
)

// rateLimited is the whole of what a rate-limit event does now. A warning pops
// the timed notice; a benign heartbeat pops nothing. Either way the event never
// reaches the room, a DM or the fleet - it is a fact about quota, not
// conversation content, so observe routes it here instead of appending it.
func (a App) rateLimited(ev core.Event) App {
	if ev.Notice != core.NoticeRateLimited {
		return a
	}
	notice.Report("%s", rateLimitText(ev.SessionUsage, a.stamps.zone.location()))
	return a
}

// rateLimitText is the line: the head, then the window the verdict names, how
// full it is and when it resets, each only when the event carried it. Claude's
// status word is never printed; core reads it into Warned. A window core has no
// name for gets no name, and the weekday on its reset, which no window's reset
// is wrong for. The reset reads in the window's zone, as every time does.
func rateLimitText(u *core.SessionUsage, loc *time.Location) string {
	if u == nil || u.Named == nil {
		return rateLimitApproaching
	}
	n := u.Named
	head := rateLimitApproaching
	if !n.Warned {
		head = rateLimitReached
	}
	parts := []string{head}
	figure := windowWord(n.Which)
	if n.Used != nil {
		figure = strings.TrimSpace(figure + " " + strconv.Itoa(int(math.Round(*n.Used*100))) + "% used")
	}
	if figure != "" {
		parts = append(parts, figure)
	}
	if !n.Resets.IsZero() {
		parts = append(parts, resetText(rpc.SessionUsage{Resets: n.Resets}, n.Which != core.LimitSession, loc))
	}
	return strings.Join(parts, metaSep)
}

// windowWord is what the line calls a window: the bar's "session", and the
// owner's "weekly" for the week.
func windowWord(w core.LimitWindow) string {
	switch w {
	case core.LimitSession:
		return "session"
	case core.LimitWeek:
		return "weekly"
	}
	return ""
}
