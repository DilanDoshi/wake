package main

import (
	"math/rand"
	"strings"
	"testing"
)

// An Escape keypress that shares a read with the mouse reports behind it is
// read by Bubble Tea as alt+esc and the runes of the report's tail, so it is
// moved behind them (BUG-98) - but only for reports whose order with the
// keypress means nothing: a drag's motion and the wheel. A press or a release
// must stay where the terminal sent it, or an Esc meant for one pane would
// land on whichever the click focused.

const (
	motionReport  = "\x1b[<32;61;6M" // left button held, moved
	motionNoBtn   = "\x1b[<35;7;9M"  // moved, no button
	pressReport   = "\x1b[<0;61;6M"
	releaseReport = "\x1b[<0;61;6m"
)

func TestEscLastMovesAnEscapeBehindTheMotionAndWheelReportsThatFollowIt(t *testing.T) {
	for _, tc := range []struct{ what, in, want string }{
		{"one Esc and a drag's motion", "\x1b" + motionReport, motionReport + "\x1b"},
		{"one Esc and the wheel", "\x1b" + wheelReport, wheelReport + "\x1b"},
		{"one Esc and motion with no button", "\x1b" + motionNoBtn, motionNoBtn + "\x1b"},
		{"Esc, then several reports", "\x1b" + motionReport + wheelReport + motionNoBtn, motionReport + wheelReport + motionNoBtn + "\x1b"},
		{"reports, then Esc, then reports", motionReport + "\x1b" + wheelReport, motionReport + wheelReport + "\x1b"},
		{"two fast escapes and a report stay two escapes", "\x1b\x1b" + motionReport, motionReport + "\x1b\x1b"},
		{"a press before the Esc stays before it", pressReport + "\x1b" + motionReport, pressReport + motionReport + "\x1b"},
	} {
		if got := string(escLast([]byte(tc.in))); got != tc.want {
			t.Errorf("%s: escLast(%q) = %q, want %q", tc.what, tc.in, got, tc.want)
		}
	}
}

func TestEscLastLeavesEverythingElseAlone(t *testing.T) {
	for _, tc := range []struct{ what, in string }{
		{"a lone Esc", "\x1b"},
		{"two escapes", "\x1b\x1b"},
		{"reports with no Esc", motionReport + wheelReport},
		{"an Esc behind its reports", motionReport + "\x1b"},
		{"an Esc and a press: the order is the click's", "\x1b" + pressReport},
		{"an Esc and a release", "\x1b" + releaseReport},
		{"an Esc and a motion, then a release", "\x1b" + motionReport + releaseReport},
		{"⌥↑ in its Esc+ form", "\x1b\x1b[A"},
		{"an arrow", "\x1b[A"},
		{"alt+a", "\x1ba"},
		{"an Esc and typed text", "\x1b" + motionReport + "abc"},
		{"typed text before the Esc", "abc\x1b" + motionReport},
		{"an Esc and a focus report", "\x1b" + motionReport + reportGained},
		{"two Escape runs, each before a report", "\x1b" + motionReport + "\x1b" + motionReport},
		{"a paste's marker", "\x1b[200~\x1b" + motionReport},
		{"an X10 report", "\x1b\x1b[M#!!"},
		{"a report cut short", "\x1b\x1b[<32;61"},
		{"nothing", ""},
	} {
		if got := string(escLast([]byte(tc.in))); got != tc.in {
			t.Errorf("%s: escLast(%q) = %q, want it untouched", tc.what, tc.in, got)
		}
	}
}

// escLast runs on every read the pipe makes, so it is held to its own beside
// the other invariants over reads built from what a terminal sends. A read made
// of mouse reports and Escape keypresses comes out with the same bytes, a press
// or a release where it was and only the keypresses moved, to the end; any
// other read comes out byte for byte, and nothing it is given is written to.
//
// Mutation check: treating a press or release as free to pass fails the last
// property; letting separate runs of Escape merge fails the shape.
func TestEscLastOnlyEverMovesAnEscapeBehindOrderFreeReports(t *testing.T) {
	free := []string{motionReport, wheelReport, motionNoBtn, "\x1b[<64;1;1M", "\x1b[<34;120;45M"}
	fixed := []string{pressReport, releaseReport, "\x1b[<2;7;9M", "\x1b[<0;120;45m"}
	others := []string{"a", "\r", "\x1b[A", "\x1bO", "\x1b[200~", "\x1b[M#!!", reportGained, "\x1b[<x"}
	pick := func(rng *rand.Rand, from []string) string { return from[rng.Intn(len(from))] }

	rng := rand.New(rand.NewSource(2))
	for range 50000 {
		var read strings.Builder
		for range 1 + rng.Intn(8) {
			switch n := rng.Intn(100); {
			case n < 40:
				read.WriteString(pick(rng, free))
			case n < 55:
				read.WriteString(pick(rng, fixed))
			case n < 85:
				read.WriteString("\x1b")
			default:
				read.WriteString(pick(rng, others))
			}
		}
		in := read.String()
		given := []byte(in)

		out := string(escLast(given))

		if string(given) != in {
			t.Fatalf("escLast wrote to its input: %q became %q", in, given)
		}
		if again := string(escLast([]byte(out))); again != out {
			t.Fatalf("escLast is not idempotent on %q: %q then %q", in, out, again)
		}
		if len(out) != len(in) || strings.Count(out, "\x1b") != strings.Count(in, "\x1b") {
			t.Fatalf("escLast(%q) = %q: bytes were gained or lost", in, out)
		}
		if out != in {
			// Only the shape it is for: Escape keypresses in one run and reports
			// order does not matter to behind them, nothing else...
			free := strings.NewReplacer(motionReport, "", wheelReport, "", motionNoBtn, "", "\x1b[<64;1;1M", "", "\x1b[<34;120;45M", "")
			stripped := free.Replace(in)
			for _, f := range fixed {
				stripped = strings.ReplaceAll(stripped, f, "")
			}
			if strings.Trim(stripped, "\x1b") != "" {
				t.Fatalf("escLast moved something in %q that is not Escape and mouse reports: %q", in, out)
			}
			if !strings.HasSuffix(out, strings.Repeat("\x1b", len(stripped))) {
				t.Fatalf("escLast(%q) = %q: the keypresses are not last", in, out)
			}
			// ...and no press or release moved: each sits where it did, inside
			// what the read has in common with its result.
			common := 0
			for common < len(in) && in[common] == out[common] {
				common++
			}
			for _, f := range fixed {
				for from := 0; ; {
					i := strings.Index(in[from:], f)
					if i < 0 {
						break
					}
					if from+i+len(f) > common {
						t.Fatalf("escLast(%q) = %q: the report %q moved", in, out, f)
					}
					from += i + 1
				}
			}
		}
	}
}

// Which button numbers say a report means the same wherever it sits. The release
// and overflow checks are for input no terminal sends (a release carries no motion
// or wheel bit; a button number past 255 is not one), and a table pins them.
func TestOrderFreeIsOnlyMotionAndTheWheel(t *testing.T) {
	for _, tc := range []struct {
		report string
		want   bool
	}{
		{"\x1b[<32;1;1M", true},   // left button dragged
		{"\x1b[<35;1;1M", true},   // moved, no button
		{"\x1b[<64;1;1M", true},   // wheel up
		{"\x1b[<65;1;1M", true},   // wheel down
		{"\x1b[<0;1;1M", false},   // left press
		{"\x1b[<2;1;1M", false},   // right press
		{"\x1b[<0;1;1m", false},   // release
		{"\x1b[<32;1;1m", false},  // a release is never free, whatever its bits
		{"\x1b[<288;1;1M", false}, // past 255 is not a button, though 288 has the motion bit
		{"\x1b[<99999999999;1;1M", false},
	} {
		if got := orderFree([]byte(tc.report)); got != tc.want {
			t.Errorf("orderFree(%q) = %v, want %v", tc.report, got, tc.want)
		}
	}
}
