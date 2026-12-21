package main

// The /usage recording replayed as if it were taken now. Its resets are absolute
// times, and the daemon lapses a window whose reset has passed (daemon.weeksAt):
// replayed as recorded, the screen test's 32% went on 2026-12-21 at 13:00 PST,
// the reset the recording named, and every `make ci` failed after it.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

var (
	// recordedAtPattern is the recording's own clock: the first timestamp in it.
	recordedAtPattern = regexp.MustCompile(`"timestamp":"([^"]+)"`)
	// resetsAtPattern is one window's reset in the structured report.
	resetsAtPattern = regexp.MustCompile(`"resets_at":"([^"]+)"`)
)

// shiftedResets is recording with every reset moved by how far now is from the
// recording's own clock, whole seconds: each window keeps the offset it had when
// it was recorded, so one that was open then is open at now, whatever now is.
func shiftedResets(recording []byte, now time.Time) ([]byte, error) {
	m := recordedAtPattern.FindSubmatch(recording)
	if m == nil {
		return nil, errors.New("the recording carries no timestamp to measure its resets from")
	}
	recorded, err := time.Parse(time.RFC3339, string(m[1]))
	if err != nil {
		return nil, fmt.Errorf("the recording's timestamp: %w", err)
	}
	shift := now.Sub(recorded).Truncate(time.Second)
	var bad error
	out := resetsAtPattern.ReplaceAllFunc(recording, func(field []byte) []byte {
		reset, err := time.Parse(time.RFC3339, string(resetsAtPattern.FindSubmatch(field)[1]))
		if err != nil {
			bad = errors.Join(bad, fmt.Errorf("a reset in the recording: %w", err))
			return field
		}
		return []byte(`"resets_at":"` + reset.Add(shift).UTC().Format("2006-01-02T15:04:05+00:00") + `"`)
	})
	return out, bad
}

func usageRecording(t *testing.T) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "stream", usageReplyFixture))
	if err != nil {
		t.Fatalf("read the recording: %v", err)
	}
	return b
}

// Replayed at any date, each window the recording names is open, at the offset
// from its own clock it had when it was taken, and says what it said.
func TestAReplayedUsageRecordingKeepsEachWindowOpenAtItsRecordedOffset(t *testing.T) {
	recording := usageRecording(t)
	was, ok := core.PlanFromOutput(recording)
	if !ok || was.Session == nil || was.Week == nil || len(was.Models) != 1 {
		t.Fatalf("the recording reads as %+v, %v: this test needs its session, week and a model's week", was, ok)
	}
	m := recordedAtPattern.FindSubmatch(recording)
	recorded, err := time.Parse(time.RFC3339, string(m[1]))
	if err != nil {
		t.Fatalf("the recording's timestamp: %v", err)
	}
	longAfter := recorded.Add(400 * 24 * time.Hour)
	if !was.Week.Resets.Before(longAfter) {
		t.Fatalf("the recording's week resets %s, not before %s: the check below would not tell a replay as recorded from a shifted one", was.Week.Resets, longAfter)
	}

	windows := func(p core.PlanReading) []core.PlanWindow {
		return []core.PlanWindow{*p.Session, *p.Week, p.Models[0].PlanWindow}
	}
	for _, now := range []time.Time{recorded, recorded.Add(3 * time.Hour), longAfter, time.Date(2040, 1, 1, 0, 0, 0, 0, time.UTC)} {
		shifted, err := shiftedResets(recording, now)
		if err != nil {
			t.Fatalf("replayed at %s: %v", now, err)
		}
		got, ok := core.PlanFromOutput(shifted)
		if !ok || got.Session == nil || got.Week == nil || len(got.Models) != 1 {
			t.Fatalf("replayed at %s the recording reads as %+v, %v", now, got, ok)
		}
		for i, w := range windows(got) {
			before := windows(was)[i]
			want := now.Add(before.Resets.Sub(recorded))
			if d := w.Resets.Sub(want).Abs(); d > time.Second {
				t.Errorf("replayed at %s window %d resets %s, want %s (its recorded offset from now)", now, i, w.Resets, want)
			}
			if !w.Resets.After(now) {
				t.Errorf("replayed at %s window %d has already reset (%s)", now, i, w.Resets)
			}
			if w.Percent != before.Percent {
				t.Errorf("replayed at %s window %d says %d%%, recorded %d%%", now, i, w.Percent, before.Percent)
			}
		}
	}
}

// A replay never passes a recording it cannot measure as if it were shifted.
func TestAUsageReplayRefusesARecordingItCannotShift(t *testing.T) {
	recording := string(usageRecording(t))
	for name, bad := range map[string]string{
		"no timestamp":        recordedAtPattern.ReplaceAllString(recording, `"stamp":"x"`),
		"a timestamp no date": recordedAtPattern.ReplaceAllString(recording, `"timestamp":"yesterday"`),
		"a reset no date":     resetsAtPattern.ReplaceAllString(recording, `"resets_at":"soon"`),
	} {
		if strings.Count(bad, "yesterday")+strings.Count(bad, "soon")+strings.Count(bad, `"stamp":"x"`) == 0 {
			t.Fatalf("%s: the replacement matched nothing, so the case tests nothing", name)
		}
		if out, err := shiftedResets([]byte(bad), time.Now()); err == nil {
			t.Errorf("%s: replayed without complaint:\n%s", name, out)
		}
	}
}
