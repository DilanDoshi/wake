package core

import (
	"strings"
	"testing"
)

// HoldsSession answers "is this command line a claude writing session X", which is not the question
// SessionArgvMarkers answers ("does it name X"): a fork reads the id after --resume and writes the
// one after --session-id (BUG-121).

// idWritten is the id the process a Config builds writes, read off the switch's own three arms:
// a fork writes its new id, a resume the one it resumes and a spawn its own.
func idWritten(cfg Config) string {
	switch {
	case cfg.ForkFrom != "":
		return cfg.SessionID
	case cfg.ResumeFrom != "":
		return cfg.ResumeFrom
	default:
		return cfg.SessionID
	}
}

// Derived from the producer, over the whole input space of identityArgs: for every argv it builds,
// the process holds exactly the id it writes and no other id it names. A fourth arm added to the
// switch is walked here the day it is added.
func TestAProcessHoldsExactlyTheIdItsArgvWrites(t *testing.T) {
	checked := 0
	for _, from := range identityDomain() {
		for _, res := range identityDomain() {
			for _, id := range identityDomain() {
				for _, dec := range decorations() { // with the other flags set, the identity block is no longer last
					cfg := dec.apply(Config{ForkFrom: from.spelling, ResumeFrom: res.spelling, SessionID: id.spelling})
					args, err := NewSession(cfg).buildArgs()
					if err != nil {
						continue
					}
					command := "claude " + strings.Join(args, " ")
					for _, named := range []string{cfg.ForkFrom, cfg.ResumeFrom, cfg.SessionID} {
						if named == "" {
							continue
						}
						want := named == idWritten(cfg)
						if got := HoldsSession(command, named); got != want {
							t.Errorf("%s: HoldsSession(%q, %q) = %v, want %v: that argv writes %q", dec.name, command, named, got, want, idWritten(cfg))
						}
						checked++
					}
				}
			}
		}
	}
	if checked == 0 {
		t.Fatal("no argv was walked, so every verdict above holds over nothing")
	}
}

// The shapes a person or another tool types, where the verdict is the point: the one adjacent pair
// Wake builds reads a fork; every other spelling keeps the answer a refusal gives.
func TestHoldsSessionOverSpelledCommandLines(t *testing.T) {
	const x, y = "a11a0000-0000-4000-8000-ce47fcd9a11a", "b22b0000-0000-4000-8000-ce47fcd9b22b"
	for _, tc := range []struct {
		name, command, id string
		want              bool
	}{
		{"a fork reads its parent", "claude --resume " + x + " --fork-session --session-id " + y, x, false},
		{"a fork writes its own id", "claude --resume " + x + " --fork-session --session-id " + y, y, true},
		{"a fork with no id of its own writes a fresh one", "claude --resume " + x + " --fork-session", x, false},
		{"a fork the flags after it do not change", "claude --resume " + x + " --fork-session --model opus --name kit", x, false},
		{"a flag that only starts with --fork-session", "claude --resume " + x + " --fork-session-x", x, true},
		{"a plain resume", "claude --resume " + x, x, true},
		{"a plain resume with flags after it", "claude --resume " + x + " --model opus", x, true},
		{"a flag between --resume and --fork-session", "claude --resume " + x + " --model opus --fork-session", x, true},
		{"--fork-session first", "claude --fork-session --resume " + x, x, true},
		{"a fork beside a plain resume of the same id", "claude --resume " + x + " --fork-session --resume " + x, x, true},
		{"a plain resume beside a fork", "claude --resume " + x + " && claude --resume " + x + " --fork-session", x, true},
		{"a fork onto the id it names (identityArgs refuses it; the line still holds it)", "claude --resume " + x + " --fork-session --session-id " + x, x, true},
		{"a client naming the id with no flag", "wake attach " + x, x, false},
		{"an unrelated process", "sleep 30", x, false},
		{"no id", "claude --resume " + x, "", false},
	} {
		if got := HoldsSession(tc.command, tc.id); got != tc.want {
			t.Errorf("%s: HoldsSession(%q, %q) = %v, want %v", tc.name, tc.command, tc.id, got, tc.want)
		}
	}
}
