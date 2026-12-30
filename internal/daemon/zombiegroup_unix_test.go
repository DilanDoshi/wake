//go:build unix

package daemon

import (
	"errors"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// A one-shot whose group holds only zombies is swept, not reported (BUG-122): macOS answers EPERM for such a group
// until its zombies are reaped, and the sweep used to log "could not be swept" about a group with nothing left in it.
func TestEndGroupDoesNotReportAGroupOfOnlyZombiesThatAreReapedAMomentLater(t *testing.T) {
	logs := captureLog(t)
	cmd := exec.Command("true")
	leaveProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the fixture: %v", err)
	}
	var once sync.Once
	reap := func() { once.Do(func() { _ = cmd.Wait() }) }
	t.Cleanup(reap)
	signalsZombies := true
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if errors.Is(syscall.Kill(-cmd.Process.Pid, 0), syscall.EPERM) {
			signalsZombies = false
			break
		}
	}
	if signalsZombies {
		t.Skip("this OS signals a group of zombies, so there is no EPERM to wait out")
	}

	time.AfterFunc(30*time.Millisecond, reap)
	endGroup(cmd)

	if got := logs.String(); strings.Contains(got, "could not be swept") {
		t.Errorf("a group of zombies reaped 30ms later was reported:\n%s", got)
	}
}
