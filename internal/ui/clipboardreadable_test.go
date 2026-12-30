package ui

import (
	"errors"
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
