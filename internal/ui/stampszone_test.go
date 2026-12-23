package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// One clock for the window: the zone /timestamps sets is the clock the done line,
// a loop's next fire, the usage bar and /usage read, not only the times on heads.
var (
	zoneNoon   = time.Date(2026, 12, 23, 23, 9, 0, 0, time.UTC) // 3:09pm in Los Angeles
	zonePT, _  = parseZone("PT")
	zoneStyleP = stampStyle{on: true, zone: zonePT}
)

func TestTheUsageBarReadsTheWindowsZone(t *testing.T) {
	stampClock(t, zoneNoon)
	u := &rpc.SessionUsage{Resets: zoneNoon}
	for _, c := range []struct {
		zone *time.Location
		want string
	}{{zonePT.location(), "session · ↻ 3:09pm"}, {time.UTC, "session · ↻ 11:09pm"}} {
		rows := usageRows(u, 40, c.zone)
		if got := strings.TrimRight(ansi.Strip(rows[2]), " "); got != c.want {
			t.Errorf("caption = %q, want %q", got, c.want)
		}
	}
}

func TestTheUsageMenuReadsTheWindowsZone(t *testing.T) {
	stampClock(t, zoneNoon)
	u := rpc.SessionUsage{Resets: zoneNoon}
	if got := resetText(u, false, zonePT.location()); got != "resets 3:09pm" {
		t.Errorf("session reset = %q", got)
	}
	if got := resetText(u, true, zonePT.location()); got != "resets Wed 3:09pm" {
		t.Errorf("weekly reset = %q", got)
	}
	if got := clockText(zoneNoon, zonePT.location()); got != "3:09pm" {
		t.Errorf("clockText = %q", got)
	}
}

func TestADoneLineReadsTheWindowsZone(t *testing.T) {
	stampClock(t, zoneNoon)
	idle := Agent{State: rpc.StateIdle, startedAt: zoneNoon.Add(-time.Minute), doneAt: zoneNoon, turnDur: time.Minute}
	d := NewDM("s1", "maya").SetSize(60, 20)
	d.Agent = idle
	for _, c := range []struct {
		style stampStyle
		want  string
	}{
		{zoneStyleP, "done 3:09 PM"},
		{stampUTC, "done 11:09 PM"},
		{stampStyle{on: false, zone: zonePT}, "done 3:09 PM"}, // off hides the heads' times, not the clock
	} {
		if got := ansi.Strip(d.withStamps(c.style).heartbeat()); !strings.Contains(got, c.want) {
			t.Errorf("done line = %q, want %q", got, c.want)
		}
	}
}

func TestALoopsNextFireReadsTheWindowsZone(t *testing.T) {
	stampClock(t, zoneNoon)
	waiting := Agent{State: rpc.StateIdle, loop: LoopState{Active: true, SelfPaced: true, Iter: 2, NextFire: zoneNoon.Add(time.Hour)}}
	d := NewDM("s1", "maya").SetSize(70, 20)
	d.Agent = waiting
	if got := ansi.Strip(d.withStamps(zoneStyleP).heartbeat()); !strings.Contains(got, "next 4:09 PM") {
		t.Errorf("loop line = %q, want next 4:09 PM", got)
	}
}

// Changing the zone redraws the sidebar's usage rows, which are drawn once per
// report and not per frame.
func TestChangingTheZoneRedrawsTheUsageBar(t *testing.T) {
	stampClock(t, zoneNoon)
	a := newRoomApp(t).withSize(200, 40)
	a.daemon.usage = &rpc.SessionUsage{Resets: zoneNoon}
	a = a.WithTimestamps(Timestamps{On: true, Zone: "UTC"})
	if got := ansi.Strip(strings.Join(a.daemon.rows, "\n")); !strings.Contains(got, "↻ 11:09pm") {
		t.Fatalf("usage rows = %q, want 11:09pm in UTC", got)
	}
	a, _ = a.timestamps("PT")
	if got := ansi.Strip(strings.Join(a.daemon.rows, "\n")); !strings.Contains(got, "↻ 3:09pm") {
		t.Fatalf("after /timestamps PT the usage rows = %q, want 3:09pm", got)
	}
}

// The /usage menu's rows and its source line read the window's clock too, and a
// lapsed window's caption does.
func TestThePlanRowsAndTheirSourceReadTheWindowsZone(t *testing.T) {
	stampClock(t, zoneNoon)
	a := newRoomApp(t).withSize(200, 40).WithTimestamps(Timestamps{On: true, Zone: "PT"})
	u := rpc.SessionUsage{Resets: zoneNoon}
	if got := ansi.Strip(strings.Join(a.planRow("session", &u, false, 80), "\n")); !strings.Contains(got, "resets 3:09pm") {
		t.Errorf("plan row = %q, want resets 3:09pm", got)
	}
	a.usageUI.heard = true
	a.usageUI.report.Plan.ReadAt = zoneNoon
	if got := a.usageSource(); !strings.Contains(got, "read 3:09pm") {
		t.Errorf("usage source = %q, want read 3:09pm", got)
	}
	a.usageUI.report.Plan.Checking = true
	if got := a.usageSource(); !strings.Contains(got, "last read 3:09pm") {
		t.Errorf("usage source while checking = %q, want last read 3:09pm", got)
	}
	lapsed := usageRows(&rpc.SessionUsage{Resets: zoneNoon, Lapsed: true}, 40, zonePT.location())
	if got := strings.TrimRight(ansi.Strip(lapsed[2]), " "); got != "session · reset 3:09pm" {
		t.Errorf("lapsed caption = %q", got)
	}
}
