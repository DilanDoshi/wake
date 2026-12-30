//go:build unix

package core

import (
	"errors"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// stoppedWithin waits for the OS to say whether pid is stopped (state T): a signal's effect is not instant.
func stoppedWithin(pid int, want bool) bool {
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
		if strings.Contains(string(out), "T") == want {
			return true
		}
	}
	return false
}

// leadAGroup starts a sleeper that leads a group of its own. Its cleanup kills that group, by the pid this test
// started and no other.
func leadAGroup(t *testing.T) *exec.Cmd {
	t.Helper()
	cmd := exec.Command("sleep", "60")
	setProcessGroup(cmd)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start the fixture: %v", err)
	}
	t.Cleanup(func() {
		_ = KillGroup(cmd.Process.Pid)
		_ = cmd.Wait()
	})
	return cmd
}

// A frozen group is stopped, and a thawed one runs (BUG-123).
func TestFreezeGroupStopsAGroupAndThawGroupLetsItGo(t *testing.T) {
	cmd := leadAGroup(t)
	pid := cmd.Process.Pid

	if err := FreezeGroup(pid); err != nil {
		t.Fatalf("FreezeGroup: %v", err)
	}
	if !stoppedWithin(pid, true) {
		t.Fatal("the group's member is not stopped after FreezeGroup")
	}
	if err := ThawGroup(pid); err != nil {
		t.Fatalf("ThawGroup: %v", err)
	}
	if !stoppedWithin(pid, false) {
		t.Error("the group's member is still stopped after ThawGroup: a frozen agent nobody thaws is worse than the leak the freeze closes")
	}
}

// SIGKILL still ends a stopped group, which is what the grace's end does next.
func TestAFrozenGroupIsStillEndedByKillGroup(t *testing.T) {
	cmd := leadAGroup(t)
	if err := FreezeGroup(cmd.Process.Pid); err != nil {
		t.Fatalf("FreezeGroup: %v", err)
	}
	if err := KillGroup(cmd.Process.Pid); err != nil {
		t.Fatalf("KillGroup of a frozen group: %v", err)
	}
	if err := cmd.Wait(); err == nil || !strings.Contains(err.Error(), "killed") {
		t.Errorf("a frozen group's member ended with %v, want it killed", err)
	}
}

// A group lives while any member does, so a thaw reaches what is left of one whose leader has gone: the agent that
// ended on its own in the gap, with a child still in its group.
func TestThawGroupReachesWhatIsLeftOfAGroupWhoseLeaderIsGone(t *testing.T) {
	leader := leadAGroup(t)
	pgid := leader.Process.Pid
	member := exec.Command("sleep", "60")
	member.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: pgid}
	if err := member.Start(); err != nil {
		t.Fatalf("start the member: %v", err)
	}
	t.Cleanup(func() {
		_ = syscall.Kill(member.Process.Pid, syscall.SIGKILL)
		_ = member.Wait()
	})

	if err := FreezeGroup(pgid); err != nil {
		t.Fatalf("FreezeGroup: %v", err)
	}
	if !stoppedWithin(member.Process.Pid, true) {
		t.Fatal("the member is not stopped after FreezeGroup")
	}
	_ = leader.Process.Kill() // the leader goes; the group does not
	_ = leader.Wait()

	if err := ThawGroup(pgid); err != nil {
		t.Fatalf("ThawGroup of a group whose leader is gone: %v", err)
	}
	if !stoppedWithin(member.Process.Pid, false) {
		t.Error("the member of a group whose leader ended is still stopped after ThawGroup")
	}
}

// Both take KillGroup's refusals: 0 is the caller's own group to kill(2), a negative id is no group, 1 is init's, and
// Wake's own would stop the daemon, its terminal job and every session.
func TestFreezeGroupAndThawGroupRefuseWhatKillGroupRefuses(t *testing.T) {
	for _, pgid := range []int{0, 1, -7, syscall.Getpgrp()} {
		for name, signal := range map[string]func(int) error{"FreezeGroup": FreezeGroup, "ThawGroup": ThawGroup} {
			if err := signal(pgid); err == nil || errors.Is(err, os.ErrProcessDone) {
				t.Errorf("%s(%d) = %v, want a refusal", name, pgid, err)
			}
		}
	}
}

// An empty group is nothing to freeze, not a failure, and a group only zombies are left of (macOS answers EPERM
// for it) reads the same way.
func TestFreezeGroupOfAnEmptyOrZombieGroupSaysThereIsNothingToFreeze(t *testing.T) {
	gone := exec.Command("true")
	setProcessGroup(gone)
	if err := gone.Run(); err != nil {
		t.Fatalf("run the fixture: %v", err)
	}
	if err := FreezeGroup(gone.Process.Pid); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("FreezeGroup of a group that is gone = %v, want os.ErrProcessDone", err)
	}

	cmd, _ := zombieGroup(t)
	if err := FreezeGroup(cmd.Process.Pid); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("FreezeGroup of a group of only zombies = %v, want os.ErrProcessDone: EPERM is nothing frozen, not a failure", err)
	}
}
