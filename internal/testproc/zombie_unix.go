//go:build unix

// Package testproc makes the process states a test needs on purpose, so the three packages that sweep process groups
// (core, daemon, ui) test them against one maker rather than three copies.
package testproc

import (
	"errors"
	"os/exec"
	"sync"
	"syscall"
	"time"
)

// ErrSignalsZombies is ZombieGroup's answer on an OS that signals a group of zombies as it would any member: Linux
// does, so there is no EPERM to wait out there, and a test that needs one skips.
var ErrSignalsZombies = errors.New("this OS signals a group of zombies, so there is no EPERM to wait out")

// ZombieGroup starts a command that leads a group of its own (setGroup puts it there), lets it exit and leaves it
// unreaped: a group whose only member is a zombie, which macOS answers EPERM. reap reaps it, once; whoever calls
// ZombieGroup owes a call to it (a test's cleanup), or the zombie outlives the test.
func ZombieGroup(setGroup func(*exec.Cmd)) (cmd *exec.Cmd, reap func(), err error) {
	cmd = exec.Command("true")
	setGroup(cmd)
	if err := cmd.Start(); err != nil {
		return nil, nil, err
	}
	var once sync.Once
	reap = func() { once.Do(func() { _ = cmd.Wait() }) }
	for deadline := time.Now().Add(time.Second); time.Now().Before(deadline); time.Sleep(time.Millisecond) {
		if errors.Is(syscall.Kill(-cmd.Process.Pid, 0), syscall.EPERM) {
			return cmd, reap, nil
		}
	}
	reap()
	return nil, nil, ErrSignalsZombies
}
