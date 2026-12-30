// Package testtmp makes the scratch directories a test binary keeps in the
// machine's temp directory, so that a binary killed before its own cleanup ran
// leaves nothing the next one cannot clear.
//
// A package timeout, a ⌃C and a SIGKILL skip every t.Cleanup and the line after
// m.Run, so each of them left its directories behind for good - a built wake
// binary is 30 MB. A directory here is named for the process that made it,
// <kind>-<pid>-<n>, and Reap, called once at the start of a binary's TestMain,
// removes the ones whose process is gone. One whose owner still runs is never
// touched: gates run side by side in parallel worktrees, each with its own.
//
// A reused pid keeps a dead run's directory until that process is gone too, and
// a directory with no readable owner (the names os.MkdirTemp made before) is
// never taken: both err toward leaving it.
package testtmp

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
)

// The kinds of directory a test makes. A closed set, so Reap reads back exactly
// the names New makes and a kind nobody listed is refused where it is asked for.
const (
	Screen = "wake-screen" // the wake binary the pty tests drive
	Config = "waketconfig" // an XDG_CONFIG_HOME
	Socket = "waket"       // a directory for one unix socket
	Home   = "wakeh"       // a scratch HOME
	Repo   = "wakepr"      // a directory holding a repository's .git
	Env    = "wakew"       // a root a test points WAKE_SOCKET into
)

var kinds = []string{Screen, Config, Socket, Home, Repo, Env}

// serial numbers this process's directories. Not a random suffix: the name stays
// short, which a unix socket path (103 bytes) needs of a scratch HOME.
var serial atomic.Uint64

func dirName(kind string, pid int, n uint64) string {
	return fmt.Sprintf("%s-%d-%d", kind, pid, n)
}

// New makes a private directory of the kind under the temp directory, named for
// this process. A name already taken (by a run that died with this pid before) is
// left as it is and the next one made.
func New(kind string) (string, error) {
	if !slices.Contains(kinds, kind) {
		return "", fmt.Errorf("testtmp: %q is not a kind Reap reads back (%s)", kind, strings.Join(kinds, ", "))
	}
	for {
		dir := filepath.Join(os.TempDir(), dirName(kind, os.Getpid(), serial.Add(1)))
		err := os.Mkdir(dir, 0o700)
		switch {
		case err == nil:
			return dir, nil
		case !errors.Is(err, fs.ErrExist):
			return "", err
		}
	}
}

// Reap removes the directories in the temp directory that a test binary which
// has since exited made, and returns their paths.
func Reap() ([]string, error) { return reap(os.TempDir(), pidAlive) }

func reap(root string, alive func(pid int) bool) ([]string, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	owned := ownedName()
	var removed []string
	var failed []error
	for _, e := range entries {
		m := owned.FindStringSubmatch(e.Name())
		if m == nil || !e.IsDir() {
			continue
		}
		if pid, err := strconv.Atoi(m[1]); err != nil || pid < 1 || alive(pid) {
			continue
		}
		path := filepath.Join(root, e.Name())
		if err := os.RemoveAll(path); err != nil {
			failed = append(failed, err)
			continue
		}
		removed = append(removed, path)
	}
	return removed, errors.Join(failed...)
}

// ownedName matches a name New makes, capturing its owner's pid.
func ownedName() *regexp.Regexp {
	quoted := make([]string, len(kinds))
	for i, kind := range kinds {
		quoted[i] = regexp.QuoteMeta(kind)
	}
	return regexp.MustCompile(`^(?:` + strings.Join(quoted, "|") + `)-([0-9]+)-[0-9]+$`)
}
