package rpc

import (
	"bytes"
	"strings"
	"testing"
)

// A pin is one line an agent wrote, drawn in the operator's own chrome: every
// character a terminal would act on goes, whitespace collapses, and the length
// is bounded by runes so a cut never lands inside a character.
func TestNormalizePin(t *testing.T) {
	cases := []struct {
		name, in, want string
		cut            bool
	}{
		{"plain", "need the staging key", "need the staging key", false},
		{"trims and collapses", "  need \t the\n\nkey  ", "need the key", false},
		{"an escape sequence is no longer one", "ok\x1b[2Jdone", "ok [2Jdone", false},
		{"C1 and DEL and the Unicode line separators", "a\u009bb\x7fc\u2028d\u2029e", "a b c d e", false},
		{"bidi overrides go: they reorder the words around them", "a\u202eb\u2066c\u2069d\u200fe", "abcde", false},
		{"every bidi control goes", "a\u200eb\u200fc\u061cd\u202ae\u202bf\u202cg\u202dh\u2066i\u2067j\u2068k", "abcdefghijk", false},
		{"joiners stay: emoji are made of them", "x\U0001F468\u200d\U0001F469y", "x\U0001F468\u200d\U0001F469y", false},
		{"a cut never ends on a space", strings.Repeat("a", MaxPinRunes-2) + " bbbbbbbbbb", strings.Repeat("a", MaxPinRunes-2) + pinCutMark, true},
		{"the bound is in runes, not bytes", strings.Repeat("é", 300), strings.Repeat("é", 300), false},
		{"exactly the bound is not cut", strings.Repeat("a", MaxPinRunes), strings.Repeat("a", MaxPinRunes), false},
		{"one past the bound is cut, the cut included in the bound", strings.Repeat("a", MaxPinRunes+1), strings.Repeat("a", MaxPinRunes-1) + "…", true},
		{"a multi-byte rune is never split", strings.Repeat("é", MaxPinRunes+9), strings.Repeat("é", MaxPinRunes-1) + "…", true},
	}
	for _, c := range cases {
		got, cut, err := NormalizePin(c.in)
		if err != nil || got != c.want || cut != c.cut {
			t.Errorf("%s: NormalizePin(%.40q) = (%.40q, %v, %v), want (%.40q, %v, nil)", c.name, c.in, got, cut, err, c.want, c.cut)
		}
	}
}

func TestNormalizePinRefusesNothingToSay(t *testing.T) {
	for _, in := range []string{"", "   ", "\n\t", "\x1b\x07"} {
		if got, _, err := NormalizePin(in); err == nil {
			t.Errorf("NormalizePin(%q) = %q, want a refusal: a pin with no words is not a pin", in, got)
		} else if !strings.Contains(err.Error(), "--clear") {
			t.Errorf("NormalizePin(%q) says %q, want it to say what takes a pin down", in, err)
		}
	}
}

// An unpin names one pin by its id, or - with nothing - all of the agent's own.
func TestParsePinID(t *testing.T) {
	if id, all, err := ParsePinID(""); err != nil || !all || id != 0 {
		t.Errorf("ParsePinID(\"\") = (%d, %v, %v), want all of an agent's", id, all, err)
	}
	if id, all, err := ParsePinID("42"); err != nil || all || id != 42 {
		t.Errorf("ParsePinID(\"42\") = (%d, %v, %v), want pin 42", id, all, err)
	}
	for _, bad := range []string{"0", "-1", "4x", "all", " 7", "18446744073709551616"} {
		if _, _, err := ParsePinID(bad); err == nil {
			t.Errorf("ParsePinID(%q) was accepted", bad)
		}
	}
}

// The report carries the pins, and a Pin field that silently dropped would make
// every window draw a fleet with nothing pinned.
func TestStatusPinsRoundTripThroughTheWire(t *testing.T) {
	want := Frame{Kind: FrameStatusPush, Status: &Status{Running: true, Pins: []Pin{
		{ID: 7, SessionID: "s1", Text: "need the staging key"},
		{ID: 9, SessionID: "s2", Text: "blocked on review"},
	}}}
	var buf bytes.Buffer
	if err := WriteFrame(&buf, want); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}
	got := readOne(t, &buf)
	if got.Status == nil || len(got.Status.Pins) != 2 || got.Status.Pins[0] != want.Status.Pins[0] || got.Status.Pins[1] != want.Status.Pins[1] {
		t.Errorf("pins came back as %+v, want %+v", got.Status, want.Status.Pins)
	}
	var empty bytes.Buffer
	if err := WriteFrame(&empty, Frame{Kind: FrameStatusPush, Status: &Status{Running: true}}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(empty.String(), "pins") {
		t.Errorf("a report with nothing pinned names the field: %s", empty.String())
	}
}
