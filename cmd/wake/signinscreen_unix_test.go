//go:build unix

// "Not signed in" on a real screen: a claude that is not signed in gets the room
// all the same, with the one thing to do pinned under the notices, and the pin
// goes when a login lands. The unit tests hold the folds; this holds that the
// real binary asks, watches the real config file, and draws it.

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// signInRow is the pin, whole: what Dilan was shown.
const signInRow = "Claude Code is not signed in. Run claude auth login in a terminal, or /login"

// signedOutRoom starts bare `wake` with a claude that is not signed in, and its
// config directory.
func signedOutRoom(t *testing.T, cols int) (*screen, string) {
	t.Helper()
	withScriptedAgent(t, scriptSignedOut)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv(fakeSignedOutEnv, "1")
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	return startWake(t, cols, 30), config
}

// 80 columns, the narrowest window the pin is promised to fit whole (the
// sidebars are hidden there): the room is the normal room, a composer to type in,
// and the pin is on the reserved row under it.
func TestASignedOutClaudeGetsTheRoomWithTheWarningPinned(t *testing.T) {
	s, _ := signedOutRoom(t, 80)
	s.await(signInRow)
	s.await("group chat")
	s.settle()

	if at := s.rowOf(signInRow); at < s.rows-4 {
		t.Errorf("the pin is on row %d of %d, want it on the reserved row at the foot.\n%s", at, s.rows, s.dump())
	}
	// Typing still works: a warning blocks nothing.
	s.send("hello")
	s.await("hello")
}

// An absence is only worth asserting once the room has been told: the fake
// logs its answer, and the check is waited for before the screen is read. And
// with an agent that says nothing - the echo agent's greeting is a turn the API
// accepted, which lifts any pin at once and would hide a wrong one.
func TestASignedInClaudeGetsNoWarning(t *testing.T) {
	withScriptedAgent(t, scriptSignedOut)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	s := startWake(t, 100, 30)
	s.awaitManagerRow()
	awaitFakeAsked(t, config)
	s.settle()
	if text := s.text(); strings.Contains(text, "not signed in") {
		t.Fatalf("a signed-in machine was warned.\n%s", s.dump())
	}
}

// awaitFakeAsked waits for the fake claude to have answered `auth status`.
func awaitFakeAsked(t *testing.T, config string) {
	t.Helper()
	for deadline := time.Now().Add(screenTimeout); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		if _, err := os.Stat(filepath.Join(config, fakeAskedFile)); err == nil {
			return
		}
	}
	t.Fatal("the room never asked claude whether it is signed in")
}

// A login anywhere rewrites Claude's config file. The room is waiting on that
// file only because the pin stands, and lifts the pin on it - nobody types.
func TestALoginElsewhereLiftsThePinWithoutATypedKey(t *testing.T) {
	s, config := signedOutRoom(t, 100)
	s.await(signInRow)
	s.awaitManagerRow()

	// The fake claude is signed in from the marker on; the config file then names
	// the account, which is the change the watch hears.
	if err := os.WriteFile(filepath.Join(config, fakeSignedInMarker), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(config, ".claude.json"), []byte(`{"oauthAccount":{"accountUuid":"a1"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s.awaitGone(signInRow)
	// Gone, and not merely under a notice that will pass: no notice row at all.
	s.settle()
	for _, row := range s.lines() {
		if strings.HasPrefix(strings.TrimSpace(row), noticePrefixRow) {
			t.Fatalf("a notice is on screen where the pin was.\n%s", s.dump())
		}
	}
}

// noticePrefixRow is how the room's notice row begins: the reserved row's "! ".
const noticePrefixRow = "! "

// The first message a signed-out user sends fails "Not logged in", and the notice
// says what failed without the /reauth tail the 401 path ends in: /reauth
// restarts a session onto a login, the pin under it names the way in, and the pin
// is what the row returns to.
func TestTheFirstMessageSignedOutDoesNotSendYouToReauth(t *testing.T) {
	s, _ := signedOutRoom(t, 120)
	s.await(signInRow)
	s.awaitManagerRow()
	s.send("hello\r")
	s.await("Not logged in")
	if text := s.text(); strings.Contains(text, "/reauth") {
		t.Fatalf("a user who never signed in was sent to /reauth.\n%s", s.dump())
	}
}
