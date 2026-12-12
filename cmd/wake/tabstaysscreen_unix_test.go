//go:build unix

// ⇥ completes a `/` or `@` word and is nothing anywhere else; ⇧← and ⇧→ are the
// only keys that move between panes (owner's 2026-12-12 ask). Driven on the real
// binary with two panes drawn, because an in-process test hands the composer the
// key directly and never sees what the terminal's bytes become.

package main

import (
	"strings"
	"testing"
	"unicode/utf8"
)

// rowAndColOf is the screen column where text starts on the first row holding it, and
// the row; -1 for both when it is not drawn.
func rowAndColOf(s *screen, text string) (row, col int) {
	for y, line := range s.lines() {
		if at := strings.Index(line, text); at >= 0 {
			return y, utf8.RuneCountInString(line[:at])
		}
	}
	return -1, -1
}

const (
	shiftLeft  = "\x1b[1;2D"
	shiftRight = "\x1b[1;2C"
)

// With the room and a conversation side by side, ⇥ leaves the keys in the pane
// that has them and the draft as typed - no tab in it - and ⇧← and ⇧→ move them.
func TestTabStaysInItsPaneWhileShiftArrowsMove(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 200, 40)
	s.await("ready")
	s.await("group chat") // the room is drawn beside the conversation

	// In the conversation: ⇥ x3 between the halves of one word.
	s.send("one")
	s.await("one")
	s.send("\t\t\t")
	s.settle()
	s.send("two")
	s.await("onetwo")
	_, convCol := rowAndColOf(s, "onetwo")

	// ⇧← takes the keys to the room, on the left; the conversation's draft stays.
	s.send(shiftLeft)
	s.settle()
	s.send("three")
	s.await("three")
	_, roomCol := rowAndColOf(s, "three")
	if roomCol < 0 || roomCol >= convCol {
		t.Fatalf("the room's draft starts at column %d and the conversation's at %d: ⇧← did not put the keys in the pane on the left.\n%s",
			roomCol, convCol, s.dump())
	}
	if row, _ := rowAndColOf(s, "onetwo"); row < 0 {
		t.Fatalf("the conversation's draft left the screen when the keys moved.\n%s", s.dump())
	}

	// In the room: ⇥ again changes nothing, and neither does it type. An odd number
	// of presses, so a pane walk cannot look like a round trip.
	s.send("\t\t\t")
	s.settle()
	s.send("five")
	s.await("threefive")

	// ⇧→ gives the keys back to the conversation, where the draft went on.
	s.send(shiftRight)
	s.settle()
	s.send("four")
	s.await("onetwofour")
	if row, _ := rowAndColOf(s, "threefive"); row < 0 {
		t.Fatalf("the room's draft changed while the keys were in the conversation.\n%s", s.dump())
	}
}

// With nothing open beside the room ⇥ used to say so in the notice row. It says
// nothing now, and the draft is as typed.
func TestTabAloneInTheRoomSaysNothingAndTypesNothing(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")
	s.send("\x17") // ⌃W: the room alone
	s.await("group chat")

	s.send("room\t\tonly")
	s.await("roomonly")
	// What ⇥ said before ("nothing is open beside the room") and what a pane move
	// with nowhere to go says.
	for _, said := range []string{"nothing is open beside the room", "no pane that way"} {
		if strings.Contains(s.text(), said) {
			t.Errorf("⇥ reported %q: it says nothing.\n%s", said, s.dump())
		}
	}
}
