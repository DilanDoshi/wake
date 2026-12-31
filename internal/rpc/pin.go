package rpc

// A pinned note: one short line an agent keeps above the operator's message box
// until it is dismissed, and the fence both sides of the socket apply to it.
//
// Here rather than in internal/daemon for team.go's reason: the verb checks it so
// it can say a note was cut, the daemon checks it because nothing it is sent is
// trusted, and internal/ui draws what it returns.
//
// **A pin is agent-authored text in the operator's chrome**, the hazard
// FrameLabel's header names, so the fence is over the characters (a terminal acts
// on them) and the length (a pin is a note, not a message), and what a window
// draws around it - the flag, the agent's name, the dismiss mark - is Wake's own.

import (
	"errors"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/DilanDoshi/wake/internal/core"
)

// FramePin pins a note for the session it names: Text is the note, SessionID the
// agent that wrote it - an agent's `wake pin` says who it is by WAKE_SESSION_ID
// (core.AgentSessionEnv), and the socket has no caller auth, so the id is a claim
// every frame's is. Refused for an unknown, parked or ended session, for the
// manager and for a note with no words. The daemon fences Text with NormalizePin
// and answers with the pin in the next report (Status.Pins).
const FramePin = "pin" // client → daemon: pin a note for an agent

// FrameUnpin takes pins down: SessionID names the agent and Text one pin's id
// (ParsePinID), or nothing for every pin of that agent's. An agent's
// `wake pin --clear` sends it for itself and a window's dismissal for the pin it
// drew. A pin already gone is nothing to refuse - two windows dismissing at once
// both mean it - so a stale id is accepted and changes nothing.
const FrameUnpin = "unpin" // client → daemon: take an agent's pin, or all of them, down

const (
	// MaxPinRunes bounds a note, the cut mark included. By runes, never bytes.
	MaxPinRunes = 500

	// MaxPinsPerAgent is how many notes one agent holds: a fourth replaces the
	// oldest, so no agent can fill the bar.
	MaxPinsPerAgent = 3
)

// PinNeedsWords is why a pin with nothing in it is refused, and says what takes
// pins down, since an agent that meant to clear one is who sends it.
const PinNeedsWords = "a pin needs words; `wake pin --clear` takes yours down"

// pinCutMark ends a note NormalizePin cut.
const pinCutMark = "…"

// Pin is one pinned note. ID is the daemon's, rising for the life of the daemon,
// so a dismissal names the pin it drew and cannot take down a later one in its place.
type Pin struct {
	ID        uint64 `json:"id"`
	SessionID string `json:"session_id"`
	Text      string `json:"text"`
}

// NormalizePin fences a note: every character a terminal would act on becomes a
// space (core.Contained's class), runs of whitespace collapse to one space, the
// ends are trimmed, and a note over MaxPinRunes is cut to it with a cut mark,
// reported so the verb can say so. A note with no words is refused.
func NormalizePin(requested string) (text string, cut bool, err error) {
	text = strings.Join(strings.Fields(strings.Map(dropBidi, core.Contained(requested))), " ")
	if text == "" {
		return "", false, errors.New(PinNeedsWords)
	}
	if utf8.RuneCountInString(text) <= MaxPinRunes {
		return text, false, nil
	}
	runes := []rune(text)
	return strings.TrimRight(string(runes[:MaxPinRunes-1]), " ") + pinCutMark, true, nil
}

// dropBidi removes the characters that reorder the text around them (the marks and
// the embeddings and isolates): a terminal draws them as nothing, so a note could
// read as one thing and be another. Joiners are left: emoji are made of them.
func dropBidi(r rune) rune {
	if r == '\u200e' || r == '\u200f' || r >= '\u202a' && r <= '\u202e' || r >= '\u2066' && r <= '\u2069' {
		return -1
	}
	return r
}

// ParsePinID reads an unpin's Text: the id of one pin, or nothing for all of an
// agent's. Digits only, so a stray word is an error and never "all".
func ParsePinID(text string) (id uint64, all bool, err error) {
	if text == "" {
		return 0, true, nil
	}
	if strings.Trim(text, "0123456789") != "" {
		return 0, false, errors.New("a pin id is a number: " + strconv.Quote(text))
	}
	id, err = strconv.ParseUint(text, 10, 64)
	if err != nil || id == 0 {
		return 0, false, errors.New("a pin id is a positive number: " + strconv.Quote(text))
	}
	return id, false, nil
}
