//go:build unix

// The room is always the main chat, on a real screen: the composer's top edge
// says `main chat`, a team picked by its header adds `/ backend`, a lone @name
// adds `› @w1`, and a team's own chat beside it keeps `group chat · backend`.
// internal/ui holds each form in process; this is what a person reads.

package main

import (
	"strings"
	"testing"
)

func TestTheRoomIsTheMainChatWhateverIsPickedOrNarrowed(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 200, 40)
	teamedFleet(t, s)
	s.settle()

	// Nothing filtered: the room's own name, and never the team chats' word.
	s.await("main chat ─╮")
	if strings.Contains(s.text(), "group chat") {
		t.Fatalf("the unfiltered room says group chat.\n%s", s.dump())
	}
	t.Logf("SCREENSHOT nothing filtered:\n%s", s.dump())

	// A click on backend's header picks it: the room says it is still main chat.
	s.click(s.cols-3, s.rowOf("─ backend ─"))
	s.await("main chat / backend ─╮")
	t.Logf("SCREENSHOT backend picked:\n%s", s.dump())

	// A lone @name narrows within the channel and the title says so.
	s.send("@w1 ")
	s.await("main chat / backend › @w1 ─╮")
	t.Logf("SCREENSHOT backend picked and narrowed:\n%s", s.dump())
	s.send("\x1b") // esc clears the draft: back to the channel
	s.await("main chat / backend ─╮")

	// all is main chat on its own again.
	s.click(s.cols-3, s.allRow())
	s.await("main chat ─╮")
	s.awaitGone("main chat / backend")

	// A lone @name under all narrows the room but never renames it.
	s.send("@w1 ")
	s.await("main chat › @w1 ─╮")
	s.send("\x1b")
	s.await("main chat ─╮")
}

// A team's own chat is a group chat beside the main one, and the room beside it
// keeps its name whatever the chat is called.
func TestATeamChatBesideMainChatKeepsItsOwnName(t *testing.T) {
	withScriptedAgent(t, "")
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 200, 40)
	teamedFleet(t, s)
	s.settle()

	s.send("/chat backend\r")
	s.await("group chat · backend ─╮")
	frame := strings.Join(s.settle(), "\n")
	if !strings.Contains(frame, "main chat ─╮") {
		t.Errorf("the room beside the team chat lost its name.\n%s", s.dump())
	}
	if strings.Contains(frame, "group chat ─") {
		t.Errorf("a pane is titled with the bare words group chat.\n%s", s.dump())
	}
	t.Logf("SCREENSHOT main chat beside a team chat:\n%s", s.dump())
}
