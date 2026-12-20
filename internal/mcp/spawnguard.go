package mcp

// Where spawn_agent may start an agent in a directory the fleet has no agent in
// (owner's 2026-12-19 rulings): any existing directory named by an absolute path,
// that is not the operator's home, a hidden folder of it, / or a system
// directory, and that claude already trusts (spawntrust.go). newDir is that whole
// check. A directory the fleet already has never comes here: the operator chose
// it (spawndirs.go).
//
// Every comparison is os.SameFile on a resolved path and its parents, so a
// symlink, a case the filesystem folds or a macOS firmlink names what it names.

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// systemDirs are macOS's and Linux's; one this machine lacks matches nothing.
// /tmp is under /private on macOS and is let through before these are asked.
var systemDirs = []string{
	"/System", "/Library", "/Applications", "/private", "/usr", "/bin", "/sbin",
	"/etc", "/var", "/dev", "/opt", "/boot", "/lib", "/lib32", "/lib64", "/libx32",
	"/proc", "/sys", "/run", "/root", "/snap",
}

// scratchDir is the one exception under the system directories.
const scratchDir = "/tmp"

// newDir is where the daemon is asked to start an agent in a directory the fleet
// has none in, or why not. It is the resolved path, so a link this looked at
// cannot be pointed somewhere else before claude starts.
func newDir(asked string) (string, error) {
	real, err := existingDir(asked)
	if err != nil {
		return "", err
	}
	refused := func(why string) error { return fmt.Errorf("%s %s", oneLine(asked, dirBytes), why) }
	home, err := operatorHomeDir()
	if err != nil {
		return "", refused("cannot be checked against the operator's home directory, which this process cannot find")
	}
	if why := guarded(real, home); why != "" {
		return "", refused(why)
	}
	if !claudeTrusts(real, home) {
		return "", &untrustedError{dir: real}
	}
	return real, nil
}

// untrustedError is its own type because its line is the whole refusal: the
// operator is the one who can act on it, and the fleet's directories would not.
type untrustedError struct{ dir string }

func (e *untrustedError) Error() string {
	return "open claude in " + oneLine(e.dir, dirBytes) + " once to trust it, or start the agent yourself"
}

// existingDir is asked resolved, when it names a directory that exists and is
// written in full. Wake makes none.
func existingDir(asked string) (string, error) {
	refused := func(why string) error { return fmt.Errorf("%s %s", oneLine(asked, dirBytes), why) }
	if strings.HasPrefix(asked, "~") {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", refused("starts with ~, which is not expanded here: write the whole path")
		}
		return "", refused("starts with ~, and ~ is not expanded here: write the whole path (the operator's home directory is " + oneLine(home, dirBytes) + ")")
	}
	if !filepath.IsAbs(asked) {
		return "", refused("is not an absolute path")
	}
	info, err := os.Stat(asked)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return "", refused("does not exist, and Wake makes no directory: name one that does")
	case err != nil:
		var at *fs.PathError
		if errors.As(err, &at) {
			err = at.Err
		}
		return "", refused("cannot be opened: " + err.Error())
	case !info.IsDir():
		return "", refused("is a file, not a directory")
	}
	real, err := filepath.EvalSymlinks(asked)
	if err != nil {
		return "", refused("cannot be resolved: " + err.Error())
	}
	return real, nil
}

// operatorHomeDir is $HOME resolved, which every guard compares against: one that
// is unset, relative or missing is an error, so nothing new is started.
func operatorHomeDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(home) {
		return "", fmt.Errorf("HOME %q is not absolute", home)
	}
	return filepath.EvalSymlinks(home)
}

// guarded says why real is a directory a manager never starts an agent in, or ""
// when it may.
func guarded(real, home string) string {
	switch {
	case sameDir(real, string(filepath.Separator)):
		return "is the filesystem root"
	case sameDir(real, home):
		return "is the operator's home directory itself: name a project inside it"
	case within(home, real):
		return "holds the operator's home directory"
	case inHidden(real, home):
		return "is inside a hidden folder of the operator's home directory (such as ~/.ssh or ~/.claude)"
	case within(real, home) && !isSystem(home):
		return ""
	case within(real, scratchDir):
		return ""
	}
	for _, sys := range systemDirs {
		if within(real, sys) {
			return "is inside a system directory (" + sys + ")"
		}
	}
	return ""
}

// isSystem is whether dir is / or a system directory itself: a home that is one
// exempts nothing under it.
func isSystem(dir string) bool {
	if sameDir(dir, string(filepath.Separator)) {
		return true
	}
	for _, sys := range systemDirs {
		if sameDir(dir, sys) {
			return true
		}
	}
	return false
}

// inHidden is whether real is inside a hidden folder directly under home, as the
// folder it is: ~/.config is its target wherever that is. A hidden link to home or
// above it is no folder of its own. A home that cannot be listed hides nothing
// knowably, so it counts.
func inHidden(real, home string) bool {
	entries, err := os.ReadDir(home)
	if err != nil {
		return true
	}
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".") {
			continue
		}
		hidden := filepath.Join(home, e.Name())
		if info, err := os.Stat(hidden); err != nil || !info.IsDir() || within(home, hidden) {
			continue
		}
		if within(real, hidden) {
			return true
		}
	}
	return false
}

// within is whether p is dir or inside it, p resolved: each of p's parents is
// compared as the directory it is.
func within(p, dir string) bool {
	want, err := os.Stat(dir)
	if err != nil {
		return false
	}
	for {
		if have, err := os.Stat(p); err == nil && os.SameFile(want, have) {
			return true
		}
		up := filepath.Dir(p)
		if up == p {
			return false
		}
		p = up
	}
}

// sameDir is whether a and b name one directory.
func sameDir(a, b string) bool {
	x, errA := os.Stat(a)
	y, errB := os.Stat(b)
	return errA == nil && errB == nil && os.SameFile(x, y)
}
