package ui

import (
	"os"
	"os/exec"
	"runtime"
)

// ClipboardImageReadable is whether ⌃V can ask this machine's clipboard for an image:
// osascript on a Mac, a Linux session with wl-paste or xclip and the display it serves.
// It runs nothing and reads nothing, so `wake setup-terminal --check-paste` can say what
// a ⌃V that arrives is worth here.
func ClipboardImageReadable() bool {
	return clipboardImageReadable(runtime.GOOS, os.Getenv, exec.LookPath)
}

func clipboardImageReadable(goos string, env func(string) string, look func(string) (string, error)) bool {
	switch goos {
	case "darwin":
		_, err := look(macClipboardTool)
		return err == nil
	case "linux":
		_, err := linuxClipboardReader(env, look)
		return err == nil
	}
	return false
}
