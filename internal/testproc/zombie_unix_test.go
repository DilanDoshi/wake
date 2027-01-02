//go:build unix

package testproc

import (
	"errors"
	"os/exec"
	"syscall"
	"testing"
)

func ownGroup(c *exec.Cmd) { c.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// The group it makes holds one zombie, which macOS answers EPERM, and reaping it - once, however often it is called -
// takes the group away. Where the OS signals zombies it says so instead, and the test has nothing to ask.
func TestZombieGroupLeavesOnlyAZombieInAGroupItLeads(t *testing.T) {
	cmd, reap, err := ZombieGroup(ownGroup)
	if errors.Is(err, ErrSignalsZombies) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatalf("ZombieGroup: %v", err)
	}
	t.Cleanup(reap)
	pgid := cmd.Process.Pid

	if got := syscall.Kill(-pgid, 0); !errors.Is(got, syscall.EPERM) {
		t.Errorf("the group answers %v, want EPERM: it is not a group of only zombies", got)
	}
	if cmd.ProcessState != nil {
		t.Error("the zombie was reaped before reap was called")
	}
	reap()
	reap()
	if cmd.ProcessState == nil {
		t.Error("reap did not reap the zombie")
	}
	if got := syscall.Kill(-pgid, 0); !errors.Is(got, syscall.ESRCH) {
		t.Errorf("after reap the group answers %v, want ESRCH: it is gone", got)
	}
}

// A command that cannot start is an error to fail the test with, not a reason to skip it.
func TestZombieGroupReportsACommandThatCannotStart(t *testing.T) {
	cmd, reap, err := ZombieGroup(func(c *exec.Cmd) { c.Path = "/nonexistent/testproc-fixture" })
	if err == nil || errors.Is(err, ErrSignalsZombies) {
		t.Fatalf("ZombieGroup of a command that cannot start = %v, want its start error", err)
	}
	if cmd != nil || reap != nil {
		t.Errorf("a start that failed returned a command (%v) or a reap (%v)", cmd != nil, reap != nil)
	}
}

// Where no group answers EPERM - here, a command left in its parent's group, which is no group of its own - it says
// so after a second, and has reaped the command it started: nothing is left for the caller to clean up.
func TestZombieGroupSaysSoWhereNoGroupAnswersEPERM(t *testing.T) {
	var started *exec.Cmd
	cmd, reap, err := ZombieGroup(func(c *exec.Cmd) { started = c })
	if !errors.Is(err, ErrSignalsZombies) {
		t.Fatalf("ZombieGroup of a command in no group of its own = %v, want ErrSignalsZombies", err)
	}
	if cmd != nil || reap != nil {
		t.Errorf("the answer carried a command (%v) or a reap (%v)", cmd != nil, reap != nil)
	}
	if started == nil || started.ProcessState == nil {
		t.Error("the command ZombieGroup started was left unreaped")
	}
}
