//go:build unix

package core

import (
	"errors"
	"os"
	"os/exec"
	"sync"
	"syscall"
	"testing"
	"time"
)

// zombieGroup starts a command that leads a group of its own, lets it exit and leaves it unreaped: a group whose only
// member is a zombie, which macOS answers EPERM and Linux answers as it would any member (the test skips there).
// reap is how a test reaps it, once, and the cleanup waits for that or does it.
func zombieGroup(t *testing.T) (cmd *exec.Cmd, reap func()) {
	t.Helper()
	cmd = exec.Command("true")
	setProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the fixture: %v", err)
	}
	var once sync.Once
	reap = func() { once.Do(func() { _ = cmd.Wait() }) }
	t.Cleanup(reap)
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if err := syscall.Kill(-cmd.Process.Pid, 0); errors.Is(err, syscall.EPERM) {
			return cmd, reap
		}
	}
	t.Skip("this OS signals a group of zombies, so there is no EPERM to wait out")
	return nil, nil
}

// A group whose members have all exited is gone once its zombies are reaped (BUG-113, BUG-122): macOS answers EPERM
// until then, and every sweep that reports an error for it - the agent's own group at retire, a one-shot's, the
// world's - would say "could not be swept" about a group with nothing left to signal.
func TestKillGroupIsGoneOnceTheZombiesInItAreReaped(t *testing.T) {
	cmd, reap := zombieGroup(t)
	time.AfterFunc(30*time.Millisecond, reap)
	if err := KillGroup(cmd.Process.Pid); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("a group whose zombies were reaped 30ms later reads %v, want os.ErrProcessDone", err)
	}
}

// A member that stays unsignalable is still reported: the wait is for zombies to go, not a way to swallow EPERM
// (it also means a member Wake may not signal, such as a leftover `sudo cmd &`).
func TestKillGroupStillReportsAGroupThatStaysUnsignalable(t *testing.T) {
	cmd, _ := zombieGroup(t)
	start := time.Now()
	err := KillGroup(cmd.Process.Pid)
	if !errors.Is(err, syscall.EPERM) {
		t.Errorf("a group that never clears reads %v, want EPERM kept", err)
	}
	if took := time.Since(start); took < groupZombieWait || took > time.Second {
		t.Errorf("the wait took %v, want at least the bound (%v) and under a second: a bang is waited on by a person, a sweep by a shutdown", took, groupZombieWait)
	}
}
