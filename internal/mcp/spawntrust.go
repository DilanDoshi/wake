package mcp

// Whether claude already trusts a folder, decided as claude 2.1.353 decides it
// (probed in a scratch HOME:
// docs/superpowers/notes/2026-12-19-folder-trust-findings.md). Wake runs agents
// headless and headless claude never asks, so a folder nobody accepted would run
// its own hooks and MCP servers unasked. In a repository only its root counts - a
// linked worktree's is its repository - so a clone inside a trusted folder asks
// again; outside one the folder or any parent below the home directory does.

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/DilanDoshi/wake/internal/core"
)

// claudeTrusts is whether claude's config records an acceptance that covers dir,
// a resolved absolute directory.
func claudeTrusts(dir, home string) bool {
	accepted := acceptedDirs()
	if root, ok := repoRoot(dir); ok {
		// A linked worktree is asked about as its repository, never as itself.
		if main := mainRepo(root); main != "" {
			return accepted.has(main)
		}
		return accepted.has(root)
	}
	// Up to the home directory and no further: claude never persists its trust.
	for cur := dir; !within(home, cur); cur = filepath.Dir(cur) {
		if accepted.has(cur) {
			return true
		}
	}
	return false
}

// accepted is the folders claude's config records, as the directories they are.
type accepted []os.FileInfo

// acceptedDirs drops an entry that is now, or passes through, a symlink: the
// acceptance was for the folder that stood there, not for what a link names. No
// config, or one that cannot be read, is no folder.
func acceptedDirs() accepted {
	path, err := core.ConfigFile()
	if err != nil {
		return nil
	}
	raw, ok := readRegular(path, configBytes)
	if !ok {
		return nil
	}
	var out accepted
	for _, key := range core.DecodeTrustedDirs(raw) {
		if real, err := filepath.EvalSymlinks(key); err != nil || real != key {
			continue
		}
		if info, err := os.Stat(key); err == nil && info.IsDir() {
			out = append(out, info)
		}
	}
	return out
}

func (a accepted) has(dir string) bool {
	info, err := os.Stat(dir)
	if dir == "" || err != nil {
		return false
	}
	for _, d := range a {
		if os.SameFile(d, info) {
			return true
		}
	}
	return false
}

// repoRoot is the nearest directory at or above dir holding a .git.
func repoRoot(dir string) (string, bool) {
	for {
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil {
			return dir, true
		}
		up := filepath.Dir(dir)
		if up == dir {
			return "", false
		}
		dir = up
	}
}

// mainRepo is what claude records for a linked worktree at root: its main
// repository's folder, or a bare repository's own. "" when git itself would not
// call root a worktree of it: .git names a record under the repository's
// worktrees/ whose own link names the .git in this very folder, so a written,
// linked or hard-linked .git claims nothing. Read as files, so no git runs in a
// folder nobody has trusted.
func mainRepo(root string) string {
	gitFile := filepath.Join(root, ".git")
	named, ok := linkIn(gitFile, root)
	gitdir, cut := strings.CutPrefix(named.raw, "gitdir: ")
	if !ok || !cut {
		return ""
	}
	record := absFrom(root, gitdir)
	common, okCommon := linkIn(filepath.Join(record, "commondir"), record)
	back, okBack := linkIn(filepath.Join(record, "gitdir"), record)
	if !okCommon || !okBack || !sameDir(filepath.Dir(back.path), root) || !sameDir(filepath.Dir(record), filepath.Join(common.path, "worktrees")) {
		return ""
	}
	switch {
	case filepath.Base(common.path) == ".git":
		return filepath.Dir(common.path)
	case isGitDir(common.path):
		return common.path
	}
	return ""
}

// isGitDir is whether dir holds what a git directory does, as a bare repository's
// does: a folder that only has a worktrees/ of its own is not one.
func isGitDir(dir string) bool {
	head, errHead := os.Stat(filepath.Join(dir, "HEAD"))
	objects, errObjects := os.Stat(filepath.Join(dir, "objects"))
	return errHead == nil && head.Mode().IsRegular() && errObjects == nil && objects.IsDir()
}

// link is what one of git's one-line link files holds, raw and as a path read from
// the directory it is relative to.
type link struct{ raw, path string }

func linkIn(file, from string) (link, bool) {
	raw, ok := readRegular(file, linkBytes)
	if !ok {
		return link{}, false
	}
	line := strings.TrimSpace(string(raw))
	return link{raw: line, path: absFrom(from, line)}, true
}

func absFrom(dir, path string) string {
	if filepath.IsAbs(path) {
		return filepath.Clean(path)
	}
	return filepath.Join(dir, path)
}

// The most read of a git link file, and of claude's config.
const (
	linkBytes   = 4 << 10
	configBytes = 64 << 20
)

// readRegular reads at most limit bytes of a regular file, and nothing from
// anything else. Opened without blocking and checked once open: a pipe swapped in
// would otherwise hold the manager's tools for ever.
func readRegular(path string, limit int64) ([]byte, bool) {
	f, err := os.OpenFile(path, os.O_RDONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()
	if info, err := f.Stat(); err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	raw, err := io.ReadAll(io.LimitReader(f, limit))
	return raw, err == nil
}
