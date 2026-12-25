package ui

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
)

func mustZone(t *testing.T, name string) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(name)
	if err != nil {
		t.Fatalf("load %s: %v", name, err)
	}
	return loc
}

// A stamp is the time of day in the chosen zone, with the weekday when the
// message is not from today and the date once the weekday would be ambiguous.
func TestStampTimeIsTheClockInTheChosenZone(t *testing.T) {
	la := mustZone(t, "America/Los_Angeles")
	now := time.Date(2026, 12, 23, 15, 0, 0, 0, la) // a Wednesday
	cases := []struct {
		name string
		at   time.Time
		loc  *time.Location
		want string
	}{
		{"today", time.Date(2026, 12, 23, 14, 14, 0, 0, la), la, "2:14pm"},
		{"the same instant read in utc", time.Date(2026, 12, 23, 14, 14, 0, 0, la), time.UTC, "10:14pm"},
		{"yesterday", time.Date(2026, 12, 22, 21, 2, 0, 0, la), la, "Tue 9:02pm"},
		{"six days ago", time.Date(2026, 12, 17, 9, 5, 0, 0, la), la, "Thu 9:05am"},
		{"a week ago is a date, not a weekday", time.Date(2026, 12, 16, 21, 2, 0, 0, la), la, "Dec 16 9:02pm"},
		{"a past year names the year", time.Date(2025, 3, 4, 8, 30, 0, 0, la), la, "Mar 4 2025 8:30am"},
		{"midnight reads as 12am", time.Date(2026, 12, 23, 0, 0, 0, 0, la), la, "12:00am"},
		{"noon reads as 12pm", time.Date(2026, 12, 23, 12, 0, 0, 0, la), la, "12:00pm"},
		{"a clock set ahead is a date", time.Date(2026, 12, 25, 10, 0, 0, 0, la), la, "Dec 25 10:00am"},
	}
	for _, c := range cases {
		if got := stampTime(c.at, now, c.loc); got != c.want {
			t.Errorf("%s: stampTime = %q, want %q", c.name, got, c.want)
		}
	}
}

// "Today" is the zone's today: 3am UTC on the 24th is still the evening of the 23rd in Los Angeles.
func TestStampTodayIsDecidedInTheZone(t *testing.T) {
	la := mustZone(t, "America/Los_Angeles")
	now := time.Date(2026, 12, 24, 3, 30, 0, 0, time.UTC) // 7:30pm on the 23rd in LA
	at := time.Date(2026, 12, 24, 2, 0, 0, 0, time.UTC)   // 6:00pm on the 23rd in LA
	if got := stampTime(at, now, la); got != "6:00pm" {
		t.Fatalf("stampTime = %q, want %q (same day in the zone)", got, "6:00pm")
	}
	if got := stampTime(at, now, time.UTC); got != "2:00am" {
		t.Fatalf("stampTime = %q, want %q (same day in utc)", got, "2:00am")
	}
}

func TestParseZone(t *testing.T) {
	la, ny := mustZone(t, "America/Los_Angeles"), mustZone(t, "America/New_York")
	cases := []struct {
		arg   string
		label string
		loc   *time.Location
	}{
		{"PST", "PT", la}, {"pdt", "PT", la}, {"Pt", "PT", la},
		{"MST", "MT", mustZone(t, "America/Denver")}, {"mdt", "MT", mustZone(t, "America/Denver")}, {"mt", "MT", mustZone(t, "America/Denver")},
		{"CST", "CT", mustZone(t, "America/Chicago")}, {"CDT", "CT", mustZone(t, "America/Chicago")}, {"ct", "CT", mustZone(t, "America/Chicago")},
		{"EST", "ET", ny}, {"edt", "ET", ny}, {"ET", "ET", ny},
		{"utc", "UTC", time.UTC}, {"UTC", "UTC", time.UTC}, {"gmt", "GMT", time.UTC},
		{"local", "local", time.Local}, {"LOCAL", "local", time.Local},
		{"Europe/London", "Europe/London", mustZone(t, "Europe/London")},
		{"europe/london", "Europe/London", mustZone(t, "Europe/London")},
		{"America/Argentina/Buenos_Aires", "America/Argentina/Buenos_Aires", mustZone(t, "America/Argentina/Buenos_Aires")},
		{"  et  ", "ET", ny},
	}
	for _, c := range cases {
		got, ok := parseZone(c.arg)
		if !ok {
			t.Errorf("parseZone(%q) refused", c.arg)
			continue
		}
		if got.label != c.label {
			t.Errorf("parseZone(%q).label = %q, want %q", c.arg, got.label, c.label)
		}
		if got.loc.String() != c.loc.String() {
			t.Errorf("parseZone(%q).loc = %v, want %v", c.arg, got.loc, c.loc)
		}
	}
}

func TestParseZoneRefuses(t *testing.T) {
	for _, arg := range []string{"", "   ", "nowhere", "Mars/Olympus", "../etc/passwd", "/etc/localtime", "PST EST", "on off", "Local/../UTC"} {
		if got, ok := parseZone(arg); ok {
			t.Errorf("parseZone(%q) = %+v, want it refused", arg, got)
		}
	}
}

// The zone is a name for one of the zones the time package knows, so a
// daylight-saving date reads the right offset: 9pm UTC is 1pm in Los Angeles in
// December and 2pm in July.
func TestDaylightSavingFollowsTheDate(t *testing.T) {
	pt, _ := parseZone("PST")
	winter := stampTime(time.Date(2026, 12, 23, 21, 0, 0, 0, time.UTC), time.Date(2026, 12, 23, 23, 0, 0, 0, time.UTC), pt.location())
	summer := stampTime(time.Date(2026, 7, 23, 21, 0, 0, 0, time.UTC), time.Date(2026, 7, 23, 23, 0, 0, 0, time.UTC), pt.location())
	if winter != "1:00pm" || summer != "2:00pm" {
		t.Fatalf("PST read as %q in winter and %q in summer, want 1:00pm and 2:00pm", winter, summer)
	}
}

func TestWithStampAppendsMutedTimeToTheFirstRowOnly(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0) // termenv.TrueColor: the stamp has colour to show
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
	got := withStamp("maya <> api\n  Noted.", "2:14pm", 40)
	rows := strings.Split(ansi.Strip(got), "\n")
	if len(rows) != 2 || rows[0] != "maya <> api · 2:14pm" || rows[1] != "  Noted." {
		t.Fatalf("withStamp = %q", ansi.Strip(got))
	}
	if !strings.Contains(strings.SplitN(got, "\n", 2)[0], "\x1b[") {
		t.Fatalf("the head lost its colour or the stamp has none: %q", got)
	}
}

// The head is never cut for a stamp: a stamp that does not fit is not drawn.
func TestWithStampDropsWhenItDoesNotFit(t *testing.T) {
	const head = "manager-s1 <> api" // 17 cells; the stamp is 3 + 6
	for width, fits := range map[int]bool{24: false, 25: false, 26: true, 40: true} {
		got := ansi.Strip(withStamp(head, "2:14pm", width))
		if fits && got != head+" · 2:14pm" {
			t.Errorf("width %d: %q, want the stamp drawn", width, got)
		}
		if !fits && got != head {
			t.Errorf("width %d: %q, want the head alone", width, got)
		}
	}
	if got := withStamp("maya <> api", "", 40); got != "maya <> api" {
		t.Fatalf("an empty stamp changed the head: %q", got)
	}
}

func TestStampStyleIsOffUntilTurnedOn(t *testing.T) {
	var zero stampStyle
	at := time.Date(2026, 12, 23, 14, 14, 0, 0, time.UTC)
	if zero.text(at) != "" {
		t.Fatalf("the zero value drew a stamp: %q", zero.text(at))
	}
	on := stampStyle{on: true, zone: zoneChoice{label: "UTC", loc: time.UTC}}
	clock = func() time.Time { return at.Add(time.Hour) }
	t.Cleanup(func() { clock = time.Now })
	if got := on.text(at); got != "2:14pm" {
		t.Fatalf("on.text = %q, want 2:14pm", got)
	}
	if got := on.text(time.Time{}); got != "" {
		t.Fatalf("an event with no time drew %q", got)
	}
}

// A head is never cut for its time, whatever it is made of: colour codes take no
// cells and a wide rune takes two, so the room the stamp needs is the head's cells.
func TestWithStampMeasuresCellsNotBytesOrRunes(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0) // termenv.TrueColor: the head carries colour codes
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
	for name, head := range map[string]string{
		"plain":          "manager-s1 <> api",
		"wide runes":     "日本語エージェント <> api",
		"an emoji":       "🦊 maya <> api",
		"coloured":       AccentStyle.Render("manager-s1 <> api"),
		"coloured, wide": AccentStyle.Render("日本語エージェント <> api"),
	} {
		cells := ansi.StringWidth(head)
		if got := ansi.Strip(withStamp(head, "2:14pm", cells+9)); got != ansi.Strip(head)+" · 2:14pm" {
			t.Errorf("%s: with exactly the cells it needs the head reads %q", name, got)
		}
		if got := withStamp(head, "2:14pm", cells+8); got != head {
			t.Errorf("%s: one cell short the head changed to %q, want it whole and unstamped", name, ansi.Strip(got))
		}
	}
}

// A calendar day is not twenty-four hours: the morning after the night the clocks
// went forward is a day on, though only twenty-two hours and a bit have passed.
func TestADayIsACalendarDayAcrossAClockChange(t *testing.T) {
	la := mustZone(t, "America/Los_Angeles")
	for _, c := range []struct {
		name    string
		at, now time.Time
		want    string
	}{
		{"after the night the clocks went forward", time.Date(2026, 3, 8, 0, 45, 0, 0, la), time.Date(2026, 3, 9, 0, 30, 0, 0, la), "Sun 12:45am"},
		{"after the night the clocks went back", time.Date(2026, 11, 1, 0, 45, 0, 0, la), time.Date(2026, 11, 2, 0, 30, 0, 0, la), "Sun 12:45am"},
		{"inside the repeated hour", time.Date(2026, 11, 1, 1, 30, 0, 0, la), time.Date(2026, 11, 1, 1, 10, 0, 0, la).Add(time.Hour), "1:30am"},
	} {
		if got := stampTime(c.at, c.now, la); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// stampClock holds the window's clock at at, and sets the machine's own zone to one
// no test uses (+9:30), so a time read in the window's zone cannot be mistaken for
// one read in the machine's, whatever machine this runs on.
func stampClock(t *testing.T, at time.Time) {
	t.Helper()
	holdClock(t, at)
	prev := time.Local
	time.Local = time.FixedZone("test-machine", 9*3600+1800)
	t.Cleanup(func() { time.Local = prev })
}
