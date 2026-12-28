//go:build unix

package main

// The terminal's focus reports (DECSET 1004, asked for by tea.WithReportFocus)
// through the kill switch's pipe: whole, never as keys, never in the way of the
// emergency exit.

import (
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/charmbracelet/x/term"
	"github.com/creack/pty"
)

const (
	reportGained = "\x1b[I"
	reportLost   = "\x1b[O"
	wheelReport  = "\x1b[<65;10;10M"
	clickReports = "\x1b[<0;10;10M\x1b[<0;10;10m" // a press and its release
)

// Bubble Tea v1.3.10 decodes a focus report only as all that is left of a read, so
// one sharing a read with what follows was dropped - and a click that focuses a
// window sends its report and its press together. focusLast puts the report at the
// end of such a read, and of several the last is the state. Anything else sharing
// a read is left alone: a paste, an Escape keypress and Shift+Up (ESC [ O A) are not
// ours to reorder.
//
// Mutation check: returning chunk unchanged fails every moved case; moving a report
// whatever shares its read fails the left-alone ones.
func TestFocusLastMovesTheReportBehindMouseReportsAndNothingElse(t *testing.T) {
	paste := "\x1b[200~abc\x1b[201~"
	for name, tc := range map[string]struct{ in, want string }{
		"none":                           {"abc", "abc"},
		"a mouse report":                 {wheelReport, wheelReport},
		"alone":                          {reportLost, reportLost},
		"already last":                   {wheelReport + reportGained, wheelReport + reportGained},
		"first":                          {reportLost + wheelReport, wheelReport + reportLost},
		"middle":                         {wheelReport + reportGained + wheelReport, wheelReport + wheelReport + reportGained},
		"the last of two":                {reportLost + wheelReport + reportGained, wheelReport + reportGained},
		"the last of two, lost":          {reportGained + wheelReport + reportLost, wheelReport + reportLost},
		"two with nothing between":       {reportLost + reportGained, reportGained},
		"the click that focused it":      {reportGained + clickReports, clickReports + reportGained},
		"typing is left alone":           {"a" + reportGained + "b", "a" + reportGained + "b"},
		"a paste is left alone":          {reportGained + paste, reportGained + paste},
		"an escape is left alone":        {reportLost + "\x1b", reportLost + "\x1b"},
		"Shift+Up is left alone":         {"\x1b[OA", "\x1b[OA"},
		"Shift+Up behind a mouse report": {wheelReport + "\x1b[OB", wheelReport + "\x1b[OB"},
		"urxvt Ctrl+Up is left alone":    {"\x1b[Oa", "\x1b[Oa"},
		"an unfinished mouse report":     {reportLost + "\x1b[<65;1", reportLost + "\x1b[<65;1"},
		"an X10 mouse report":            {reportGained + "\x1b[M#!!", reportGained + "\x1b[M#!!"},
		"not quite a mouse report":       {reportGained + "\x1b[<x", reportGained + "\x1b[<x"},
		"a report each side of a click":  {reportLost + clickReports + reportGained, clickReports + reportGained},
		"an unfinished CSI":              {"a\x1b[", "a\x1b["},
	} {
		t.Run(name, func(t *testing.T) {
			if got := string(focusLast([]byte(tc.in))); got != tc.want {
				t.Errorf("focusLast(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// What a real Bubble Tea decodes off the pipe: a report beside a click's mouse
// reports arrives as a report, and the neighbours as they were. With typed text
// beside it the report is dropped, as it always was, and nothing it leaves is typed.
//
// Mutation check: aligning reads without focusLast fails every mouse neighbour,
// by stalling for the report that never decodes.
func TestAFocusReportReachesBubbleTeaWhateverSharesItsRead(t *testing.T) {
	for name, tc := range map[string]struct {
		input                string
		focus, blur, mice    int
		keys                 string
		wantReports, wantKey int
	}{
		"lost alone":                  {input: reportLost, blur: 1, wantReports: 1},
		"gained alone":                {input: reportGained, focus: 1, wantReports: 1},
		"lost, then a wheel":          {input: reportLost + wheelReport, blur: 1, mice: 1, wantReports: 1},
		"a wheel, then lost":          {input: wheelReport + reportLost, blur: 1, mice: 1, wantReports: 1},
		"gained, then two wheels":     {input: reportGained + wheelReport + wheelReport, focus: 1, mice: 2, wantReports: 1},
		"gained between wheels":       {input: wheelReport + reportGained + wheelReport, focus: 1, mice: 2, wantReports: 1},
		"gained, then its click":      {input: reportGained + clickReports, focus: 1, mice: 2, wantReports: 1},
		"typing around a loss":        {input: "x" + reportLost + "y", keys: "xy", wantKey: 2}, // left alone: dropped as before, nothing typed
		"lost and gained again":       {input: reportLost + reportGained, focus: 1, wantReports: 1},
		"gained and lost again":       {input: reportGained + reportLost, blur: 1, wantReports: 1},
		"a loss behind a wheel flood": {input: strings.Repeat(wheelReport, 40) + reportLost, blur: 1, mice: 40, wantReports: 1},
	} {
		t.Run(name, func(t *testing.T) {
			got := decodeThroughThePipe(t, tc.input, func(d decodedModel) bool {
				return d.focus+d.blur >= tc.wantReports && d.mice >= tc.mice && len(d.keys) >= tc.wantKey
			})
			if got.focus != tc.focus || got.blur != tc.blur || got.mice != tc.mice || strings.Join(got.keys, "") != tc.keys {
				t.Errorf("decoded focus=%d blur=%d mice=%d keys=%q, want focus=%d blur=%d mice=%d keys=%q",
					got.focus, got.blur, got.mice, got.keys, tc.focus, tc.blur, tc.mice, tc.keys)
			}
		})
	}
}

// Shift+Up in the DECCKM form shares three bytes with a focus report, and a paste
// can follow one in a read. Both arrive as what they are, with focusLast in the way.
//
// Mutation check: a focusLast that moved any report fails both: the arrow arrives
// as the rune A, the paste with the report typed into it.
func TestAKeyOrAPasteBesideAReportPrefixIsNotMangled(t *testing.T) {
	got := decodeThroughThePipe(t, "\x1b[OA", func(d decodedModel) bool { return len(d.keys) >= 1 })
	if strings.Join(got.keys, ",") != "shift+up" || got.blur != 0 {
		t.Errorf("ESC [ O A decoded as keys %q and %d blurs, want shift+up alone", got.keys, got.blur)
	}

	body := strings.Repeat("a", 400) // past one read, so the paste's end marker comes in a later one
	got = decodeThroughThePipe(t, reportGained+"\x1b[200~"+body+"\x1b[201~", func(d decodedModel) bool { return len(d.keys) >= 1 })
	if want := "[" + body + "]"; strings.Join(got.keys, "") != want {
		t.Errorf("a paste behind a focus report decoded as %q, want it whole", got.keys)
	}
}

// A focus report is the terminal's, not the operator's: it neither completes the
// ⌃C⌃C pair nor breaks one. The wedged window this exists for may be one the
// operator has just clicked back into, and what that sends is a report.
//
// Mutation check: counting a report as a keystroke fails the second case.
func TestAFocusReportNeitherStartsNorStopsTheEmergencyExit(t *testing.T) {
	now := time.Now()
	for name, tc := range map[string][]string{
		"before the pair": {reportGained, "\x03\x03"},
		"between the two": {"\x03", reportLost, "\x03"},
		"inside one read": {"\x03" + reportGained + "\x03"},
		"after the first": {"\x03" + reportGained, "\x03"},
		"either side":     {reportLost + "\x03" + reportGained + "\x03" + reportLost},
	} {
		t.Run(name, func(t *testing.T) {
			var k killTrigger
			fired := false
			for _, read := range tc {
				k, fired = k.saw([]byte(read), now)
			}
			if !fired {
				t.Errorf("reads %q did not fire the emergency exit", tc)
			}
		})
	}
	// And the control: anything that is input still disarms.
	var k killTrigger
	k, _ = k.saw([]byte("\x03"), now)
	if _, fired := k.saw([]byte(wheelReport+"\x03"), now); fired {
		t.Error("a mouse report between two ⌃C stopped disarming them")
	}
	if _, fired := k.saw([]byte("\x1b[OA\x03"), now); fired {
		t.Error("Shift+Up between two ⌃C was taken for a focus report")
	}
}

// The pump hands a report to Bubble Tea whole, and the emergency exit still fires
// behind one - on the real pump, over a real pty, as Bubble Tea is handed it.
//
// Mutation check: a pump that held the report (alignedCut treating its final
// byte as unfinished) fails the first wait; one that dropped it, the second.
func TestTheKillSwitchPassesFocusReportsThroughAndStillFires(t *testing.T) {
	r := newKillSwitchRig(t)
	for _, report := range []string{reportLost, reportGained} {
		r.type_(t, report)
		r.awaitForwarded(t, report)
	}

	r.type_(t, reportLost+"\x03"+reportGained+"\x03")
	deadline := time.Now().Add(testTimeout)
	for r.exits.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if r.exits.Load() != 1 {
		t.Fatalf("⌃C, a focus report and ⌃C fired the emergency exit %d times, want 1", r.exits.Load())
	}
}

// killSwitchRig is a kill switch reading a real pty in raw mode, the way armKillSwitch leaves one, with what
// it forwards to Bubble Tea collected.
type killSwitchRig struct {
	ptmx, tty *os.File
	k         *killSwitch
	forwarded chan string
	exits     *atomic.Int32
}

func newKillSwitchRig(t *testing.T) killSwitchRig {
	t.Helper()
	ptmx, tty, err := pty.Open()
	if err != nil {
		t.Fatalf("open a pty: %v", err)
	}
	cooked, err := term.MakeRaw(tty.Fd())
	if err != nil {
		t.Fatalf("raw mode: %v", err)
	}
	pipe, feed, err := os.Pipe()
	if err != nil {
		t.Fatalf("input pipe: %v", err)
	}
	r := killSwitchRig{ptmx: ptmx, tty: tty, forwarded: make(chan string, 64), exits: &atomic.Int32{}}
	r.k = newKillSwitch(tty, tty, cooked, pipe, feed)
	r.k.exit = func() { r.exits.Add(1) }
	go r.k.pump()
	go r.k.forward()
	go func() {
		buf := make([]byte, 256)
		for {
			n, err := pipe.Read(buf)
			if n > 0 {
				r.forwarded <- string(buf[:n])
			}
			if err != nil {
				return
			}
		}
	}()
	// The master closes first: that ends the pump's read, and the pipe's reader after it.
	t.Cleanup(func() {
		_ = ptmx.Close()
		_ = tty.Close()
		_ = pipe.Close()
	})
	return r
}

func (r killSwitchRig) type_(t *testing.T, s string) {
	t.Helper()
	if _, err := r.ptmx.Write([]byte(s)); err != nil {
		t.Fatalf("typing %q: %v", s, err)
	}
}

func (r killSwitchRig) awaitForwarded(t *testing.T, want string) {
	t.Helper()
	deadline := time.After(testTimeout)
	got := ""
	for !strings.Contains(got, want) {
		select {
		case s := <-r.forwarded:
			got += s
		case <-deadline:
			t.Fatalf("Bubble Tea never received %q (got %q)", want, got)
		}
	}
}
