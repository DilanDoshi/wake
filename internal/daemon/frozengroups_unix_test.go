//go:build unix

package daemon

import (
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// stateWithin waits for pid to be, or not to be, in the state the test wants: stopped (T) or running (alive, neither T
// nor a zombie). A signal's effect is not instant, and a process that died is not "not stopped".
func stateWithin(pid int, stopped bool) bool {
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		out, _ := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
		st := strings.TrimSpace(string(out))
		if stopped && strings.Contains(st, "T") || !stopped && st != "" && !strings.ContainsAny(st, "TZ") {
			return true
		}
	}
	return false
}

// aGroup is a sleeper that leads a group of its own and a second that joins it. Both are this test's fixtures, killed by
// their exact pids when it ends.
func aGroup(t *testing.T) (leader, member *exec.Cmd) {
	t.Helper()
	leader = exec.Command("sleep", "60")
	leaveProcessGroup(leader)
	if err := leader.Start(); err != nil {
		t.Fatalf("start the leader: %v", err)
	}
	member = exec.Command("sleep", "60")
	member.SysProcAttr = &syscall.SysProcAttr{Setpgid: true, Pgid: leader.Process.Pid}
	if err := member.Start(); err != nil {
		_ = leader.Process.Kill()
		_ = leader.Wait()
		t.Fatalf("start the member: %v", err)
	}
	t.Cleanup(func() {
		for _, c := range []*exec.Cmd{member, leader} {
			_ = syscall.Kill(c.Process.Pid, syscall.SIGKILL)
			_ = c.Wait()
		}
	})
	return leader, member
}

// What freeze stops, thaw lets go: the thaw of the grace's end is the only thing standing between a frozen agent and a
// stopped one nobody kills, and an agent the kill ends never shows it (a killed process reads as a zombie, not stopped).
func TestThawLetsGoWhatFreezeStopped(t *testing.T) {
	leader, member := aGroup(t)
	var held frozenGroups

	held.freeze(idAlpha, leader.Process.Pid)
	for _, c := range []*exec.Cmd{leader, member} {
		if !stateWithin(c.Process.Pid, true) {
			t.Fatalf("pid %d is not stopped after freeze", c.Process.Pid)
		}
	}
	held.thaw()

	for _, c := range []*exec.Cmd{leader, member} {
		if !stateWithin(c.Process.Pid, false) {
			t.Errorf("pid %d is not running after thaw: a frozen agent nobody thaws is worse than the leak the freeze closes", c.Process.Pid)
		}
	}
}

// An agent that ended on its own in the gap leaves its group's other members stopped; the thaw reaches them, since a
// group lives while any member does, and a park, which sweeps nothing, would otherwise keep them stopped.
func TestThawReachesWhatIsLeftOfAFrozenGroupWhoseLeaderEnded(t *testing.T) {
	leader, member := aGroup(t)
	var held frozenGroups
	held.freeze(idAlpha, leader.Process.Pid)
	if !stateWithin(member.Process.Pid, true) {
		t.Fatal("the member is not stopped after freeze")
	}
	_ = leader.Process.Kill()
	_ = leader.Wait()

	held.thaw()

	if !stateWithin(member.Process.Pid, false) {
		t.Error("the member of a group whose leader ended is not running after thaw")
	}
}

// A group its leader has left is not frozen, so there is nothing to thaw and nothing a dying daemon could leave stopped.
func TestFreezeRecordsNothingForAGroupItsLeaderHasLeft(t *testing.T) {
	leader, member := aGroup(t)
	_ = leader.Process.Kill()
	_ = leader.Wait()
	var held frozenGroups

	held.freeze(idAlpha, leader.Process.Pid)

	if len(held.pgids) != 0 || !stateWithin(member.Process.Pid, false) {
		t.Errorf("a leaderless group was frozen: recorded %v, member running %v", held.pgids, stateWithin(member.Process.Pid, false))
	}
}

// A refusal (a group id Wake must never signal) is said and not recorded, so the thaw never signals it either.
func TestFreezeSaysWhyItRefusedAndRecordsNothing(t *testing.T) {
	logs := captureLog(t)
	var held frozenGroups

	held.freeze(idAlpha, 1)

	if len(held.pgids) != 0 {
		t.Errorf("a refused freeze was recorded: %v", held.pgids)
	}
	if got := logs.String(); !strings.Contains(got, "could not be frozen") {
		t.Errorf("a refused freeze said nothing:\n%s", got)
	}
}
