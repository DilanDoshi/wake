//go:build unix

package daemon

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// processStopped asks the OS whether pid is stopped (state T) rather than inferring it from anything Wake holds.
// A process that is gone is not stopped.
func processStopped(pid int) bool {
	out, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(pid)).Output()
	return err == nil && strings.Contains(string(out), "T")
}

// parentPidOf is pid's parent, or 0 when pid is gone.
func parentPidOf(pid int) int {
	out, err := exec.Command("ps", "-o", "ppid=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return 0
	}
	ppid, _ := strconv.Atoi(strings.TrimSpace(string(out)))
	return ppid
}

// pidWritten reads a pid the fake wrote, if it has.
func pidWritten(path string) (int, bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	return pid, err == nil
}

// graceFleet is lateGroupFleet with a gate: the fake ignores the interrupt and the stop, and starts its shell only
// once the test opens gate. hold is told each listing's number as it starts and returns what runs after its snapshot.
func graceFleet(t *testing.T, hold func(n int32, pidfile, gate string) func()) (d *testDaemon, c *testClient, pidfile string) {
	t.Helper()
	dir := t.TempDir()
	pidfile, gate := filepath.Join(dir, "pids"), filepath.Join(dir, "gate")
	t.Setenv(fakePidfileEnv, pidfile)
	t.Setenv(fakeLateGateEnv, gate)
	t.Setenv(fakeHoldEnv, "1")
	t.Setenv(fakeLateEnv, fakeLateOnInterrupt)
	t.Setenv(fakeIgnoreInterruptEnv, "1")
	fakeClaudeOnPath(t, "shellgroup")
	shortQuitGrace(t, 2*time.Second)

	var listings atomic.Int32
	begin := func() func() { return hold(listings.Add(1), pidfile, gate) }
	listingHold.Store(&begin)
	t.Cleanup(func() { listingHold.Store(nil) })

	d = startDaemon(t)
	c = attach(t, d.socket)
	c.spawn(idAlpha, "alex")
	c.awaitEvent(idAlpha, "ready")
	return d, c, pidfile
}

// The grace's end lists the world once more and then kills the agent's group (endAfterGrace). A group the agent
// starts between that listing and the kill is nobody's child afterwards, so nothing ever finds it (BUG-123).
// The fake starts its shell only once the test opens a gate, and the test opens it from inside that listing, after its
// snapshot is taken and before the daemon goes on to the kill, so no order rests on how long anything takes.
// The agent was frozen before the listing, so it cannot act on the gate: no shell starts, and nothing is left running.
func TestAGroupStartedAfterTheGracesLastListingIsStillEnded(t *testing.T) {
	for _, q := range []struct{ name, kind string }{{"wake stop", rpc.FrameQuit}, {"ctrl-q", rpc.FrameParkAll}} {
		t.Run(q.name, func(t *testing.T) {
			d, c, pidfile := graceFleet(t, func(n int32, pidfile, gate string) func() {
				if n != 2 { // the first is shutdown's, before any stop; the second is the grace's end
					return nil
				}
				return func() {
					own, _ := pidWritten(pidfile + ".own")
					agent := parentPidOf(own)
					if err := os.WriteFile(gate, nil, 0o600); err != nil {
						t.Errorf("open the gate: %v", err)
						return
					}
					// Either the shell started (nothing froze the agent) or the agent is stopped: whichever the
					// daemon did, the daemon goes on to its kill only once the gate's outcome is settled.
					for deadline := time.Now().Add(testTimeout); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
						if _, started := pidWritten(pidfile + ".gc"); started || processStopped(agent) {
							return
						}
					}
					t.Errorf("the gate opened and the agent neither started its shell nor stopped")
				}
			})

			c.send(rpc.Frame{Kind: q.kind})
			d.waitForExit(t)

			own, _ := pidWritten(pidfile + ".own")
			if own <= 1 {
				t.Fatalf("the fake recorded no child of its own (%d), so there is nothing to read and a kill of it would be a kill of a group", own)
			}
			left := leftovers{shell: own, shellChild: own, own: own}
			if pid, ok := pidWritten(pidfile); ok {
				left.shell = pid
				t.Errorf("the agent started a shell (pid %d) after the grace's last listing: it was not frozen, so it ran on", pid)
			}
			if pid, ok := pidWritten(pidfile + ".gc"); ok {
				left.shellChild = pid
			}
			t.Cleanup(func() {
				for _, pid := range left.all() {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			})
			left.wantGone(t, q.name+" of an agent that started a group after the grace's last listing")
		})
	}
}

// A group the grace froze is not left stopped (BUG-123): when endAfterGrace is done, and before the daemon's last
// sweep takes its own look, nothing the agent started is in state T. The kill is normally what ends the group, which
// would hide a thaw that never came, so the sweep's listing is where this looks - the first thing after endAfterGrace
// that reads the world - and the mutation that skips the kill is what shows the thaw is doing the work.
func TestNothingTheGraceFrozeIsStillStoppedWhenItsEndingIsDone(t *testing.T) {
	for _, q := range []struct{ name, kind string }{{"wake stop", rpc.FrameQuit}, {"ctrl-q", rpc.FrameParkAll}} {
		t.Run(q.name, func(t *testing.T) {
			var own, agent int
			swept := false
			d, c, _ := graceFleet(t, func(n int32, pidfile, _ string) func() {
				switch n {
				case 2: // the grace's end: the agent is frozen by now, and the group is as the kill will find it
					own, _ = pidWritten(pidfile + ".own")
					agent = parentPidOf(own)
				case 3: // the sweep at the daemon's exit: the first look after endAfterGrace returned
					swept = true
					for _, pid := range []int{own, agent} {
						if processStopped(pid) {
							t.Errorf("pid %d is still stopped when endAfterGrace is done: a frozen group nobody killed and nobody thawed", pid)
						}
					}
				}
				return nil
			})

			c.send(rpc.Frame{Kind: q.kind})
			d.waitForExit(t)

			if own <= 1 || agent <= 1 || !swept {
				t.Fatalf("the grace's end listed (own %d, agent %d) and the daemon's last sweep listed (%v): without all three this proves nothing", own, agent, swept)
			}
			t.Cleanup(func() {
				_ = syscall.Kill(own, syscall.SIGKILL) // the fixtures this test started, by their exact pids
				_ = syscall.Kill(agent, syscall.SIGKILL)
			})
			leftovers{shell: own, shellChild: agent, own: own}.wantGone(t, q.name+" of an agent frozen at the grace's end")
		})
	}
}
