package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// The warning line says which window claude is warning about, how full it is and
// when it resets, and never claude's own status word.

// warningFrame is a rate-limit event as core hands it up: the status word still
// on Text, the window it names on the usage carrier (nil for none).
func warningFrame(sessionID string, named *core.NamedWindow) rpc.Frame {
	ev := &core.Event{Kind: core.KindRateLimit, SessionID: sessionID, Text: "allowed_warning", Notice: core.NoticeRateLimited}
	if named != nil {
		ev.SessionUsage = &core.SessionUsage{Named: named}
	}
	return rpc.Frame{Kind: rpc.FrameEvent, SessionID: sessionID, Event: ev}
}

// warningNotice is what the strip says once the event has arrived.
func warningNotice(t *testing.T, named *core.NamedWindow) string {
	t.Helper()
	a := sizedApp(t, nil, nil, "s1")
	a.Update(frameMsg{Frame: warningFrame("s1", named)})
	n, ok := notice.Latest()
	if !ok {
		t.Fatal("the event popped no notice")
	}
	return n.Text
}

func share(f float64) *float64 { return &f }

func TestTheWarningLineNamesTheWindowHowFullItIsAndWhenItResets(t *testing.T) {
	// A Wednesday at midnight, and a clock time: the week names its day, the
	// five-hour session does not.
	week := time.Date(2026, 12, 23, 0, 0, 0, 0, time.Local)
	session := time.Date(2026, 12, 22, 15, 40, 0, 0, time.Local)
	for _, c := range []struct {
		name  string
		named *core.NamedWindow
		want  string
	}{
		{"the week", &core.NamedWindow{Which: core.LimitWeek, Used: share(0.8), Resets: week, Warned: true},
			"usage limit approaching · weekly 80% used · resets Wed 12am"},
		{"the session", &core.NamedWindow{Which: core.LimitSession, Used: share(0.9), Resets: session, Warned: true},
			"usage limit approaching · session 90% used · resets 3:40pm"},
		{"a figure rounds to the nearest percent, as the bar's does", &core.NamedWindow{Which: core.LimitWeek, Used: share(0.786), Resets: week, Warned: true},
			"usage limit approaching · weekly 79% used · resets Wed 12am"},
		{"a window with no name still says its figure and reset, with the day", &core.NamedWindow{Used: share(0.5), Resets: week, Warned: true},
			"usage limit approaching · 50% used · resets Wed 12am"},
		{"a reset that is not named is left out", &core.NamedWindow{Which: core.LimitWeek, Used: share(0.8), Warned: true},
			"usage limit approaching · weekly 80% used"},
		{"a figure that is not named is left out", &core.NamedWindow{Which: core.LimitWeek, Resets: week, Warned: true},
			"usage limit approaching · weekly · resets Wed 12am"},
		{"a window that names nothing is the bare warning", &core.NamedWindow{Warned: true},
			"usage limit approaching"},
		{"past the warning is the limit", &core.NamedWindow{Which: core.LimitWeek, Used: share(1), Resets: week},
			"usage limit reached · weekly 100% used · resets Wed 12am"},
		{"an event with no window at all, from an older daemon", nil,
			"usage limit approaching"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := warningNotice(t, c.named)
			if got != c.want {
				t.Errorf("notice = %q, want %q", got, c.want)
			}
			if strings.Contains(got, "allowed_warning") {
				t.Errorf("claude's status word reached the screen: %q", got)
			}
		})
	}
}

// At the default width the strip draws the whole line, prefix and all.
func TestTheStripDrawsTheWholeWarningLine(t *testing.T) {
	a := sizedApp(t, nil, nil, "s1")
	week := time.Date(2026, 12, 23, 0, 0, 0, 0, time.Local)
	m, _ := a.Update(frameMsg{Frame: warningFrame("s1", &core.NamedWindow{Which: core.LimitWeek, Used: share(0.78), Resets: week, Warned: true})})
	const want = "! usage limit approaching · weekly 78% used · resets Wed 12am"
	if got := stripANSI(m.(App).noticeLine()); got != want {
		t.Errorf("strip = %q, want %q", got, want)
	}
}
