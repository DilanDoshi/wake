//go:build unix

package core

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/testproc"
)

// zombieGroup is testproc.ZombieGroup for this package: a group whose only member is a zombie, reaped by reap, once.
func zombieGroup(t *testing.T) (cmd *exec.Cmd, reap func()) {
	t.Helper()
	cmd, reap, err := testproc.ZombieGroup(setProcessGroup)
	if errors.Is(err, testproc.ErrSignalsZombies) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatalf("start the fixture: %v", err)
	}
	t.Cleanup(reap)
	return cmd, reap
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
