//go:build unix

package testtmp

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"testing"
)

func TestNewMakesAPrivateDirectoryNamedForItsOwner(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	first, err := New(Home)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	second, err := New(Home)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	owned := regexp.MustCompile(`^wakeh-` + strconv.Itoa(os.Getpid()) + `-[0-9]+$`)
	for _, dir := range []string{first, second} {
		if filepath.Dir(dir) != root || !owned.MatchString(filepath.Base(dir)) {
			t.Errorf("New made %s, want <TMPDIR>/wakeh-%d-<n>", dir, os.Getpid())
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() || info.Mode().Perm() != 0o700 {
			t.Errorf("%s: %v, %v, want a private directory", dir, info, err)
		}
	}
	if first == second {
		t.Errorf("two calls made one directory, %s", first)
	}
}

// A directory already wearing the next name - a run that died with this pid
// before - is not taken over: its contents are not ours.
func TestNewTakesTheNextNameWhenOneIsHeld(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	held := made(t, root, dirName(Socket, os.Getpid(), serial.Load()+1))
	dir, err := New(Socket)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	if dir == held {
		t.Fatalf("New returned the held directory %s", held)
	}
	if !exists(filepath.Join(held, "inner", "wake")) {
		t.Error("what the held directory held is gone")
	}
}

func TestAProcessIsAliveUntilItIsGone(t *testing.T) {
	if !pidAlive(os.Getpid()) {
		t.Error("this process reads as dead")
	}
	if pidAlive(exitedPid(t)) {
		t.Error("a process that has been waited for reads as alive")
	}
	// init or launchd: a process this user may not signal answers EPERM, and a
	// process that is there is alive.
	if !pidAlive(1) {
		t.Error("pid 1 reads as dead because it cannot be signalled")
	}
}

// exitedPid is the pid of a process this test started and waited for.
func exitedPid(t *testing.T) int {
	t.Helper()
	cmd := exec.Command("true")
	if err := cmd.Run(); err != nil {
		t.Fatalf("run true: %v", err)
	}
	return cmd.Process.Pid
}

// The real thing: a directory this process owns, one a running process owns and
// one a finished process left, each in the temp directory Reap reads.
func TestReapJudgesRealProcesses(t *testing.T) {
	root := t.TempDir()
	t.Setenv("TMPDIR", root)
	mine, err := New(Screen)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	sleeper := exec.Command("sleep", "60")
	if err := sleeper.Start(); err != nil {
		t.Fatalf("start sleep: %v", err)
	}
	t.Cleanup(func() {
		_ = sleeper.Process.Kill() // by its own pid, the one this test started
		_ = sleeper.Wait()
	})
	running := made(t, root, dirName(Screen, sleeper.Process.Pid, 1))
	finished := made(t, root, dirName(Screen, exitedPid(t), 1))

	removed, err := Reap()
	if err != nil {
		t.Fatalf("Reap: %v", err)
	}
	if !slices.Equal(removed, []string{finished}) {
		t.Errorf("Reap removed %v, want only %s", removed, finished)
	}
	for _, dir := range []string{mine, running} {
		if !exists(dir) {
			t.Errorf("Reap removed %s, which a running process owns", dir)
		}
	}
}
