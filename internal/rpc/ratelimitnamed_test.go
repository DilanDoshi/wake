package rpc

import (
	"bytes"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// The window a warning names reaches every window over the socket's own framing:
// the strip's line is built on the far side, so a field the wire drops makes it
// the bare head with no figure.
func TestANamedWindowSurvivesTheSocketsFraming(t *testing.T) {
	used := 0.78
	resets := time.Unix(1791360000, 0)
	for name, named := range map[string]core.NamedWindow{
		"whole":               {Which: core.LimitWeek, Used: &used, Resets: resets, Warned: true},
		"no figure, no reset": {Which: core.LimitSession, Warned: true},
		"a figure of zero":    {Used: new(float64)},
	} {
		sent := Frame{Kind: FrameEvent, SessionID: "s1", Event: &core.Event{
			Kind: core.KindRateLimit, Notice: core.NoticeRateLimited,
			SessionUsage: &core.SessionUsage{Named: &named},
		}}
		var wire bytes.Buffer
		if err := WriteFrame(&wire, sent); err != nil {
			t.Fatalf("%s: WriteFrame: %v", name, err)
		}
		frames, errs := ReadFrames(&wire)
		got, ok := <-frames
		if !ok {
			t.Fatalf("%s: no frame came back: %v", name, <-errs)
		}
		back := got.Event.SessionUsage.Named
		if back == nil || back.Which != named.Which || back.Warned != named.Warned || !back.Resets.Equal(named.Resets) || (back.Used == nil) != (named.Used == nil) ||
			(named.Used != nil && *back.Used != *named.Used) {
			t.Errorf("%s: sent %+v, got %+v", name, named, back)
		}
	}
}
