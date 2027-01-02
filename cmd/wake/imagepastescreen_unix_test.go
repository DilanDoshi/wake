//go:build unix

package main

// ⌃V on a real screen: the binary reads the clipboard through the tools on its PATH (fakes, never the machine's
// own), a clipboard image becomes an [Image #1] chip, words on it are pasted as text, a reader that cannot run
// says so, and a terminal that sends both its own path paste and the key attaches the image once.
// internal/ui holds the rules; this is the whole path through the real binary.

import (
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	ctrlV   = "\x16"
	chipOne = "[Image #1]"
	chipTwo = "[Image #2]"
)

func startForClipboard(t *testing.T) (*screen, *fakeClipboard) {
	t.Helper()
	withScriptedAgent(t, "")
	clip := withFakeClipboard(t)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	s := startWakeInAConversation(t, 100, 30)
	s.await("ready")
	s.settle()
	return s, clip
}

func TestCtrlVAttachesTheClipboardsImage(t *testing.T) {
	s, clip := startForClipboard(t)
	clip.holdsAnImage()

	s.send("look at " + ctrlV)
	rows := s.awaitFrame("the chip in the draft", func(rows []string) bool {
		return strings.Contains(strings.Join(rows, "\n"), chipOne)
	})
	t.Logf("SCREENSHOT ⌃V attaches the clipboard's image as a chip:\n%s", strings.Join(rows, "\n"))
	if got := clip.asked(); got != 1 {
		t.Errorf("a clipboard tool was run %d times for one ⌃V, want 1", got)
	}
}

func TestCtrlVPastesTextWhenTheClipboardHoldsNoImage(t *testing.T) {
	s, clip := startForClipboard(t)
	clip.holdsText("pasted from the clipboard")

	s.send(ctrlV)
	rows := s.awaitFrame("the clipboard's words in the draft", func(rows []string) bool {
		return strings.Contains(strings.Join(rows, "\n"), "pasted from the clipboard")
	})
	if strings.Contains(strings.Join(rows, "\n"), "[Image") {
		t.Errorf("a text clipboard left a chip:\n%s", s.dump())
	}
}

func TestCtrlVSaysSoWhenTheClipboardCannotBeRead(t *testing.T) {
	s, clip := startForClipboard(t)
	clip.cannotBeRead()
	clip.holdsText("words still paste")

	s.send(ctrlV)
	rows := s.awaitFrame("the notice and the words", func(rows []string) bool {
		text := strings.Join(rows, "\n")
		return strings.Contains(text, "image paste:") && strings.Contains(text, "words still paste")
	})
	t.Logf("SCREENSHOT a clipboard that cannot be read says why, and its words still paste:\n%s", strings.Join(rows, "\n"))
	if strings.Contains(strings.Join(rows, "\n"), "[Image") {
		t.Errorf("a failed read left a chip:\n%s", s.dump())
	}
}

// cmux turns a copied image into a file and pastes its path. If a terminal sends ⌃V as well, the image is
// still attached once, whichever reaches the box first.
func TestATerminalsPathPasteAndCtrlVAttachTheImageOnce(t *testing.T) {
	s, clip := startForClipboard(t)
	clip.holdsAnImage()
	raw, err := base64.StdEncoding.DecodeString(fakeClipPNG)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "Screenshot 1.png")
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}

	s.send(pasteBegin + strings.ReplaceAll(path, " ", `\ `) + pasteClose + ctrlV)
	s.awaitFrame("the one chip", func(rows []string) bool {
		return strings.Contains(strings.Join(rows, "\n"), chipOne)
	})
	s.settle()
	rows := s.lines()
	t.Logf("SCREENSHOT a path paste and ⌃V together attach the image once:\n%s", strings.Join(rows, "\n"))
	if strings.Contains(strings.Join(rows, "\n"), chipTwo) {
		t.Errorf("the image was attached twice:\n%s", s.dump())
	}
}
