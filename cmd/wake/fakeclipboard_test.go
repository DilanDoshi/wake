package main

// A stand-in for the machine's clipboard tools - osascript and pbpaste on a Mac, wl-paste, xclip and xsel on
// Linux - the test binary run under those names (withFakeClipboard, TestMain). ⌃V runs one of them off PATH to
// read an image, and the composer's own text paste runs another, so a pty test that presses it must never reach
// the machine's real clipboard: not to read what the operator copied, and not to write it.

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

const fakeClipDirEnv = "WAKE_FAKE_CLIP_DIR"

// fakeClipTools are the names the fake answers to.
var fakeClipTools = []string{"osascript", "pbpaste", "wl-paste", "xclip", "xsel"}

// fakeClipPNG is a 1x1 PNG, base64: what the fake clipboard holds when a test gives it an image.
const fakeClipPNG = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAAC0lEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg=="

// runFakeClipboard answers as tool. What it holds is two files in the fake's directory: image, raw PNG bytes,
// and text; a file named fail makes the Mac's osascript exit 1 with a message on stderr.
func runFakeClipboard(tool string) int {
	dir := os.Getenv(fakeClipDirEnv)
	logLine(filepath.Join(dir, "calls.log"), tool)
	image, imageErr := os.ReadFile(filepath.Join(dir, "image"))
	text, _ := os.ReadFile(filepath.Join(dir, "text"))
	args := os.Args[1:]
	switch tool {
	case "osascript":
		if _, err := os.Stat(filepath.Join(dir, "fail")); err == nil {
			fmt.Fprintln(os.Stderr, "fake osascript: not allowed to run")
			return 1
		}
		if imageErr != nil {
			fmt.Println("none")
			return 0
		}
		fmt.Println("public.png " + base64.StdEncoding.EncodeToString(image))
	case "pbpaste":
		fmt.Print(string(text))
	case "wl-paste":
		return fakeTypedPaste(args, "--list-types", "--type", image, imageErr, text)
	case "xclip":
		if slices.Contains(args, "TARGETS") || slices.Contains(args, "image/png") {
			return fakeTypedPaste(args, "TARGETS", "image/png", image, imageErr, text)
		}
		return fakeTextTool(args, "-o", "-out", text)
	case "xsel":
		return fakeTextTool(args, "--output", "-o", text)
	}
	return 0
}

// fakeTypedPaste is a tool that lists the clipboard's types and then hands over one's bytes.
func fakeTypedPaste(args []string, list, get string, image []byte, imageErr error, text []byte) int {
	switch {
	case slices.Contains(args, list):
		fmt.Println("text/plain")
		if imageErr == nil {
			fmt.Println("image/png")
		}
	case slices.Contains(args, get):
		if imageErr != nil {
			return 1
		}
		_, _ = os.Stdout.Write(image)
	default:
		fmt.Print(string(text))
	}
	return 0
}

// fakeTextTool prints the text when asked for output, and swallows what a copy writes.
func fakeTextTool(args []string, out1, out2 string, text []byte) int {
	if slices.Contains(args, out1) || slices.Contains(args, out2) {
		fmt.Print(string(text))
		return 0
	}
	_, _ = io.Copy(io.Discard, os.Stdin)
	return 0
}

// fakeClipboard is the directory the fake tools answer from.
type fakeClipboard struct {
	t   *testing.T
	dir string
}

// withFakeClipboard puts the clipboard tools on PATH as the test binary, holding nothing, and picks the
// Wayland reader on a Linux machine. Call it after withScriptedAgent: the binary inherits this process's PATH.
func withFakeClipboard(t *testing.T) *fakeClipboard {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("locate the test binary: %v", err)
	}
	bin := t.TempDir()
	for _, name := range fakeClipTools {
		if err := os.Symlink(exe, filepath.Join(bin, name)); err != nil {
			t.Fatalf("symlink fake %s: %v", name, err)
		}
	}
	c := &fakeClipboard{t: t, dir: t.TempDir()}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(fakeClipDirEnv, c.dir)
	if runtime.GOOS == "linux" {
		t.Setenv("WAYLAND_DISPLAY", "wake-test")
		t.Setenv("DISPLAY", "")
	}
	return c
}

func (c *fakeClipboard) write(name string, data []byte) {
	c.t.Helper()
	if err := os.WriteFile(filepath.Join(c.dir, name), data, 0o600); err != nil {
		c.t.Fatal(err)
	}
}

// holdsAnImage puts the 1x1 PNG on the fake clipboard.
func (c *fakeClipboard) holdsAnImage() {
	c.t.Helper()
	raw, err := base64.StdEncoding.DecodeString(fakeClipPNG)
	if err != nil {
		c.t.Fatal(err)
	}
	c.write("image", raw)
}

// holdsText puts words on it, and no image.
func (c *fakeClipboard) holdsText(words string) {
	c.t.Helper()
	_ = os.Remove(filepath.Join(c.dir, "image"))
	c.write("text", []byte(words))
}

// cannotBeRead makes the machine's image reader unusable: a Mac's osascript fails, and on Linux the session has
// no display, so there is nothing to ask.
func (c *fakeClipboard) cannotBeRead() {
	c.t.Helper()
	if runtime.GOOS == "darwin" {
		c.write("fail", nil)
		return
	}
	c.t.Setenv("WAYLAND_DISPLAY", "")
	c.t.Setenv("DISPLAY", "")
}

// asked is how many times a clipboard tool was run.
func (c *fakeClipboard) asked() int {
	raw, _ := os.ReadFile(filepath.Join(c.dir, "calls.log"))
	return strings.Count(string(raw), "\n")
}
