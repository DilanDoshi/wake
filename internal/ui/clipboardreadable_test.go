package ui

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

// Whether ⌃V can ask this machine's clipboard for an image, decided without running a tool
// or reading the clipboard: the same tests the reader makes first (clipboardimage.go).
func TestTheClipboardIsReadableWhereTheReaderHasATool(t *testing.T) {
	has := func(tools ...string) func(string) (string, error) {
		return func(name string) (string, error) {
			for _, t := range tools {
				if t == name {
					return "/bin/" + name, nil
				}
			}
			return "", errors.New("not found")
		}
	}
	env := func(set ...string) func(string) string {
		return func(k string) string {
			for _, s := range set {
				if s == k {
					return "1"
				}
			}
			return ""
		}
	}
	for _, tc := range []struct {
		name string
		goos string
		env  func(string) string
		look func(string) (string, error)
		want bool
	}{
		{"a Mac with osascript", "darwin", env(), has("osascript"), true},
		{"a Mac without osascript", "darwin", env(), has(), false},
		{"Wayland with wl-paste", "linux", env("WAYLAND_DISPLAY"), has("wl-paste"), true},
		{"X with xclip", "linux", env("DISPLAY"), has("xclip"), true},
		{"both displays and only xclip (XWayland)", "linux", env("WAYLAND_DISPLAY", "DISPLAY"), has("xclip"), true},
		{"both displays and only wl-paste", "linux", env("WAYLAND_DISPLAY", "DISPLAY"), has("wl-paste"), true},
		{"Wayland with only xclip, and no X", "linux", env("WAYLAND_DISPLAY"), has("xclip"), false},
		{"a display and no tool", "linux", env("DISPLAY"), has(), false},
		{"a tool and no display", "linux", env(), has("wl-paste", "xclip"), false},
		{"another system", "windows", env("DISPLAY"), has("xclip", "osascript"), false},
	} {
		if got := clipboardImageReadable(tc.goos, tc.env, tc.look); got != tc.want {
			t.Errorf("%s: readable = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// The wrapper a person's machine goes through reads this process's PATH and environment, so a
// tool on the PATH is what makes it true; the table above holds the rules.
func TestTheRealCheckLooksAtThisMachinesPathAndEnvironment(t *testing.T) {
	tool, display := macClipboardTool, ""
	switch runtime.GOOS {
	case "darwin":
	case "linux":
		tool, display = "wl-paste", "WAYLAND_DISPLAY"
	default:
		t.Skip("the reader exists for a Mac and Linux only")
	}
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	if ClipboardImageReadable() {
		t.Fatal("readable with no clipboard tool on the PATH")
	}
	if err := os.WriteFile(filepath.Join(dir, tool), []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if display != "" {
		t.Setenv(display, "wake-test")
	}
	if !ClipboardImageReadable() {
		t.Errorf("not readable with %s on the PATH", tool)
	}
}
