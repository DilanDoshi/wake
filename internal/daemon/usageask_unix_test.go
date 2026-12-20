//go:build unix

package daemon

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// Anything a one-shot started that outlives it - a hook holding its stdout -
// is ended with it, not left running under launchd.
func TestAUsageOneShotsChildDoesNotOutliveIt(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "child")
	t.Setenv(fakeChildPIDEnv, pidFile)
	spenders(t, usageModeChild)
	d := startDaemon(t)
	c := attach(t, d.socket)
	c.spawn(idAlpha, "sydney")
	turn(c, idAlpha, "hello")
	usageReplies(c)

	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the one-shot started no child, so this asserts nothing: %v", err)
	}
	pid, err := strconv.Atoi(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	for start := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return
		}
		if time.Since(start) > 5*time.Second {
			_ = syscall.Kill(pid, syscall.SIGKILL)
			t.Fatalf("the one-shot's child %d outlived it", pid)
		}
	}
}
