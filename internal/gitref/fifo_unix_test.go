//go:build unix

package gitref

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

// A file in a directory an agent can write to may be a FIFO, and opening one with no writer blocks for good:
// the daemon asks for an origin under the agent's own lock, so one stalled ask would stall every report.
func TestAFifoWhereAConfigOrAHeadShouldBeIsNotOpened(t *testing.T) {
	for _, name := range []string{"config", "HEAD", "commondir"} {
		dir := t.TempDir()
		git := filepath.Join(dir, ".git")
		writeConfig(t, git, originConfig("git@github.com:acme/widgets.git"))
		writeHead(t, dir, "ref: refs/heads/main")
		if err := os.Remove(filepath.Join(git, name)); err != nil && !os.IsNotExist(err) { // commondir is a linked worktree's, and this is not one
			t.Fatal(err)
		}
		if err := syscall.Mkfifo(filepath.Join(git, name), 0o644); err != nil {
			t.Fatal(err)
		}

		done := make(chan struct{})
		go func() {
			Origin(dir)
			Of(dir)
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("a FIFO named %s blocked the read", name)
		}
	}
}
