package core

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// The `/` menu's second column is what claude says each command does. An initialize
// receipt carries it per command: the short menu line when there is one, else the
// description. Nothing else of the entry is read (no hint, no ending).
func TestAnInitializeReceiptCarriesEachCommandsMenuText(t *testing.T) {
	payload := `{"commands":[
		{"name":"alpha","description":"Long form of alpha","argumentHint":"[x]","menuDescription":"Short alpha"},
		{"name":"beta","description":"Only beta","argumentHint":""},
		{"name":"gamma","description":"","argumentHint":""},
		{"name":"delta","description":"Delta text","descriptionEnding":" (user)","source":"user"},
		{"name":"","description":"nameless"}]}`
	evs, err := DecodeLine([]byte(handshakeReply(payload)))
	if err != nil || len(evs) != 1 || evs[0].Session == nil {
		t.Fatalf("the receipt decoded to %v (%v)", evs, err)
	}
	s := evs[0].Session
	wantNames := []string{"alpha", "beta", "gamma", "delta"}
	if !slices.Equal(s.SlashCommands, wantNames) {
		t.Errorf("SlashCommands = %v, want %v", s.SlashCommands, wantNames)
	}
	want := []CommandNote{{"alpha", "Short alpha"}, {"beta", "Only beta"}, {"delta", "Delta text"}}
	if !slices.Equal(s.CommandNotes, want) {
		t.Errorf("CommandNotes = %v, want %v", s.CommandNotes, want)
	}
}

// A menu line is one line however claude wrote it, and a bound on what one command
// may cost the daemon's memory and a window's cache: more than a menu's two rows can
// show is never kept.
func TestACommandNoteIsOneBoundedLine(t *testing.T) {
	long := "word " + strings.Repeat("é", 2*CommandNoteMax)
	payload := `{"commands":[{"name":"a","description":"two\n  lines\tof   text"},{"name":"b","description":"` + long + `"}]}`
	evs, err := DecodeLine([]byte(handshakeReply(payload)))
	if err != nil || len(evs) != 1 || evs[0].Session == nil {
		t.Fatalf("the receipt decoded to %v (%v)", evs, err)
	}
	notes := evs[0].Session.CommandNotes
	if len(notes) != 2 {
		t.Fatalf("CommandNotes = %v, want two", notes)
	}
	if notes[0].Text != "two lines of text" {
		t.Errorf("whitespace was not folded into single spaces: %q", notes[0].Text)
	}
	if got := utf8.RuneCountInString(notes[1].Text); got != CommandNoteMax {
		t.Errorf("a %d-rune description kept %d runes, want %d", utf8.RuneCountInString(long), got, CommandNoteMax)
	}
	if !utf8.ValidString(notes[1].Text) {
		t.Error("the cut split a rune")
	}
}

// A commands payload this build cannot read costs the notes and never the receipt.
func TestAnUnreadableCommandsPayloadCostsNoReceipt(t *testing.T) {
	for _, payload := range []string{`{"commands":"nope"}`, `{"commands":[1,2]}`, `{"commands":[{"name":1}]}`} {
		evs, err := DecodeLine([]byte(handshakeReply(payload)))
		if err != nil || len(evs) != 1 || evs[0].Kind != KindControlReceipt {
			t.Errorf("%s: the receipt did not survive: %v (%v)", payload, evs, err)
			continue
		}
		if s := evs[0].Session; s != nil && len(s.CommandNotes) != 0 {
			t.Errorf("%s: invented notes %v", payload, s.CommandNotes)
		}
	}
}

// The recorded handshake (2.1.358, scrubbed to made-up wording) carries both shapes
// a menu is drawn from: a command with a short menu line, which wins, and one with
// only a description. menuDescription is Claude's word and this is the corpus line
// that shows it.
func TestTheRecordedHandshakeCarriesBothMenuTexts(t *testing.T) {
	var found *SessionFacts
	for _, ev := range decodeFixture(t, "../../testdata/stream/initialize-command-notes-2-1-358.jsonl") {
		if ev.Kind == KindControlReceipt && ev.Session != nil {
			found = ev.Session
		}
	}
	if found == nil {
		t.Fatal("the fixture decoded to no receipt with facts")
	}
	if len(found.CommandNotes) != len(found.SlashCommands) {
		t.Fatalf("%d commands but %d notes: every recorded command has words", len(found.SlashCommands), len(found.CommandNotes))
	}
	byName := map[string]string{}
	for _, n := range found.CommandNotes {
		byName[n.Name] = n.Text
	}
	if got := byName["loop"]; !strings.HasPrefix(got, "Made-up menu line") {
		t.Errorf("/loop has a menu line and a description; the note is %q, want the menu line", got)
	}
	if got := byName["compact"]; !strings.HasPrefix(got, "Made-up description") {
		t.Errorf("/compact has only a description; the note is %q", got)
	}
}

// One row's text in a shape this build does not expect costs that row's words and never
// the list: the names are what a fresh agent's menu is made of before its first turn.
func TestAnUnexpectedTextCostsItsRowAndNotTheNames(t *testing.T) {
	for _, payload := range []string{
		`{"commands":[{"name":"a","description":{"x":1}},{"name":"b","description":"fine"}]}`,
		`{"commands":[{"name":"a","menuDescription":["x"]},{"name":"b","description":"fine"}]}`,
		`{"commands":[{"name":"a","description":7},{"name":"b","description":"fine"}]}`,
	} {
		evs, err := DecodeLine([]byte(handshakeReply(payload)))
		if err != nil || len(evs) != 1 || evs[0].Session == nil {
			t.Errorf("%s: decoded to %v (%v)", payload, evs, err)
			continue
		}
		s := evs[0].Session
		if !slices.Equal(s.SlashCommands, []string{"a", "b"}) {
			t.Errorf("%s: names = %v, want both", payload, s.SlashCommands)
		}
		if !slices.Equal(s.CommandNotes, []CommandNote{{"b", "fine"}}) {
			t.Errorf("%s: notes = %v, want only b's", payload, s.CommandNotes)
		}
	}
}
