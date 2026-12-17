package ui

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
)

// toolsOnPath is a PATH that holds exactly the named tools.
func toolsOnPath(names ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, n := range names {
			if n == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", exec.ErrNotFound
	}
}

func envFrom(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

func TestTheMachinesOwnClipboardToolIsPickedByPlatformAndSession(t *testing.T) {
	tmux := []string{"tmux", "load-buffer", "-w", "-"}
	wl := []string{"wl-copy", "--type", "text/plain"}
	xclip := []string{"xclip", "-selection", "clipboard"}
	xsel := []string{"xsel", "--clipboard", "--input"}
	for _, c := range []struct {
		name string
		goos string
		env  map[string]string
		path []string
		want [][]string
	}{
		{"macOS has pbcopy", "darwin", nil, nil, [][]string{{"pbcopy"}}},
		{"macOS under tmux fills tmux's buffer first", "darwin", map[string]string{"TMUX": "/t,1,0"}, nil, [][]string{tmux, {"pbcopy"}}},
		{"Wayland uses wl-copy", "linux", map[string]string{"WAYLAND_DISPLAY": "wayland-0"}, []string{"wl-copy"}, [][]string{wl}},
		{"Wayland without wl-copy falls to X11's xclip", "linux",
			map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}, []string{"xclip"}, [][]string{xclip}},
		{"WSLg sets both: wl-copy wins over xclip", "linux",
			map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"}, []string{"xclip", "wl-copy"}, [][]string{wl}},
		{"X11 uses xclip", "linux", map[string]string{"DISPLAY": ":0"}, []string{"xclip", "xsel"}, [][]string{xclip}},
		{"X11 falls back to xsel", "linux", map[string]string{"DISPLAY": ":0"}, []string{"xsel"}, [][]string{xsel}},
		{"X11 with neither tool has none", "linux", map[string]string{"DISPLAY": ":0"}, nil, nil},
		{"a tool with no display is not run (ssh, a console)", "linux", nil, []string{"wl-copy", "xclip"}, nil},
		{"Linux under tmux still fills tmux's buffer", "linux", map[string]string{"TMUX": "/t,1,0"}, nil, [][]string{tmux}},
		{"Linux under tmux and Wayland does both", "linux",
			map[string]string{"TMUX": "/t,1,0", "WAYLAND_DISPLAY": "wayland-0"}, []string{"wl-copy"}, [][]string{tmux, wl}},
		{"Windows has no tool here, whatever else is installed", "windows",
			map[string]string{"DISPLAY": ":0", "WAYLAND_DISPLAY": "wayland-0"}, []string{"clip.exe", "wl-copy", "xclip"}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := nativeCommands(c.goos, envFrom(c.env), toolsOnPath(c.path...)); !reflect.DeepEqual(got, c.want) {
				t.Errorf("nativeCommands(%s) = %v, want %v", c.goos, got, c.want)
			}
		})
	}
}

// The tool the platform picks is fed the text, whole, on stdin.
func TestNativeCopyFeedsTheChosenToolItsText(t *testing.T) {
	var tool string
	switch runtime.GOOS {
	case "darwin":
		tool = "pbcopy"
		t.Setenv("TMUX", "")
	case "linux":
		tool = "xclip"
		t.Setenv("TMUX", "")
		t.Setenv("WAYLAND_DISPLAY", "")
		t.Setenv("DISPLAY", ":0")
	default:
		t.Skipf("no native clipboard tool for %s", runtime.GOOS)
	}
	cat, err := exec.LookPath("cat")
	if err != nil {
		t.Skip("no cat to stand in for the tool")
	}
	dir := t.TempDir()
	out := filepath.Join(dir, "clip")
	script := "#!/bin/sh\n" + cat + " > '" + out + "'\n"
	if err := os.WriteFile(filepath.Join(dir, tool), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)

	if err := nativeCopy("héllo\nworld"); err != nil {
		t.Fatalf("nativeCopy: %v", err)
	}
	if got, err := os.ReadFile(out); err != nil || string(got) != "héllo\nworld" {
		t.Errorf("the tool read %q, %v; want the text whole", got, err)
	}
}

// With no tool to run there is nothing to fail: OSC 52 still carries the copy.
func TestNativeCopyWithNoToolIsNotAnError(t *testing.T) {
	if runtime.GOOS == "darwin" {
		t.Skip("macOS always names pbcopy, which a PATH without it fails")
	}
	t.Setenv("PATH", t.TempDir())
	t.Setenv("TMUX", "")
	t.Setenv("WAYLAND_DISPLAY", "")
	t.Setenv("DISPLAY", "")
	if err := nativeCopy("x"); err != nil {
		t.Errorf("nativeCopy with no clipboard tool = %v, want nil", err)
	}
}
