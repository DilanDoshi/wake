// Package testtmp makes the scratch directories a test binary keeps in the
// temp directory, so that a binary killed before its own cleanup ran leaves
// nothing the next one cannot clear.
//
// A package timeout, a ctrl-C and a SIGKILL skip every t.Cleanup and the line
// after m.Run, and each left its directories for good (a built wake binary is
// 30 MB). A directory here is named for its process, <kind>-<pid>-<n>, and Reap,
// called in a TestMain before its first New, removes the ones whose process is
// gone. One whose owner still runs is never touched: gates run side by side in
// parallel worktrees. A reused pid keeps a dead run's directory a while longer,
// and a name with no readable owner is never taken: both err toward leaving it.
// A pid is read in this machine's own namespace, so containers sharing one temp
// directory would misread each other's owners.
//
// A name is never wider than Widest(kind), which is what a unix socket path
// under the directory (103 bytes at most) is budgeted against; New refuses a
// wider one rather than hand a test a path the kernel will not bind.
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
	Daemon = "wk"          // internal/daemon's roots: a socket and a scratch HOME's state under it
)

var kinds = []string{Screen, Config, Socket, Home, Repo, Env, Daemon}

// The widest pid and serial a name may carry, in digits, which Widest budgets.
//
// maxPidDigits is an ASSUMPTION, written from memory of the kernel's documented
// limits and not measured on every platform: Linux's pid_max tops out at 2^22
// (4194304, seven digits) and macOS stops at 99999. Seven covers both, and New
// fails loudly on a pid wider than that, so a wrong assumption is an error in a
// test run and never a socket path past the limit. The pid of the run in hand is
// not used: a budget that depends on the draw passes on one machine and fails on
// the next. maxSerialDigits is a million directories of one kind in one process.
const (
	maxPidDigits    = 7
	maxSerialDigits = 6
)

// Widest is the longest name New makes of a kind, in bytes.
func Widest(kind string) int { return len(kind) + 1 + maxPidDigits + 1 + maxSerialDigits }

// serials number this process's directories, one count per kind. Not a random
// suffix: the name stays short, which a unix socket path (103 bytes) needs of a
// scratch HOME. A kind that makes hundreds in a run (Daemon) is held to
// maxSerialDigits by New.
var serials = func() map[string]*atomic.Uint64 {
	counts := make(map[string]*atomic.Uint64, len(kinds))
	for _, kind := range kinds {
		counts[kind] = new(atomic.Uint64)
	}
	return counts
}()

func dirName(kind string, pid int, n uint64) string {
	return fmt.Sprintf("%s-%d-%d", kind, pid, n)
}

// newTries bounds how many names New tries before it gives up.
const newTries = 100

// New makes a private directory of the kind under the temp directory, named for
// this process. A name already taken (by a run that died with this pid before) is
// left as it is and the next one made. A name wider than Widest(kind) is an error.
func New(kind string) (string, error) { return newFor(kind, os.Getpid()) }

func newFor(kind string, pid int) (string, error) {
	if !slices.Contains(kinds, kind) {
		return "", fmt.Errorf("testtmp: %q is not a kind Reap reads back (%s)", kind, strings.Join(kinds, ", "))
	}
	for range newTries {
		n := serials[kind].Add(1)
		if p, d := len(strconv.Itoa(pid)), len(strconv.FormatUint(n, 10)); p > maxPidDigits || d > maxSerialDigits {
			return "", fmt.Errorf("testtmp: pid %d and serial %d make a %s name wider than the %d bytes a socket path under it is "+
				"budgeted for (at most %d pid digits and %d serial digits)", pid, n, kind, Widest(kind), maxPidDigits, maxSerialDigits)
		}
		name := dirName(kind, pid, n)
		dir := filepath.Join(os.TempDir(), name)
		err := os.Mkdir(dir, 0o700)
		switch {
		case err == nil:
			return dir, nil
		case !errors.Is(err, fs.ErrExist):
			return "", err
		}
	}
	return "", fmt.Errorf("testtmp: no free %s name under %s after %d tries", kind, os.TempDir(), newTries)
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
