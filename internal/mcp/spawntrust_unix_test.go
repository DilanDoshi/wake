//go:build unix

package mcp

// A directory the fleet has no agent in must be one claude already trusts, as
// claude 2.1.353 decides it (probed in a scratch HOME, see
// docs/superpowers/notes/2026-12-19-folder-trust-findings.md): headless claude
// never asks, so an untrusted folder would run its own hooks and MCP servers
// unasked. Each test here is one of those observed rules.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"testing"
	"time"
)

// trustFolders plants, under home, the config claude writes when the operator
// accepts the dialog for each dir.
func trustFolders(t *testing.T, home string, dirs ...string) {
	t.Helper()
	writeConfig(t, filepath.Join(home, ".claude.json"), dirs...)
}

func writeConfig(t *testing.T, path string, dirs ...string) {
	t.Helper()
	projects := map[string]any{}
	for _, d := range dirs {
		real, err := filepath.EvalSymlinks(d)
		if err != nil {
			t.Fatal(err)
		}
		projects[real] = map[string]any{"hasTrustDialogAccepted": true}
	}
	raw, err := json.Marshal(map[string]any{"projects": projects})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o600); err != nil {
		t.Fatal(err)
	}
}

func mkdirs(t *testing.T, dirs ...string) {
	t.Helper()
	for _, d := range dirs {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

func gitAt(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@invalid"}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v: %s", args, dir, err, out)
	}
}

func wantAllowed(t *testing.T, dir string) {
	t.Helper()
	if at, err := spawnsNew(t, t.TempDir(), dir); err != nil || at != dir {
		t.Errorf("spawn_agent(%q) = %q, %v, want it started there", dir, at, err)
	}
}

func wantUntrusted(t *testing.T, dir string) {
	t.Helper()
	at, err := spawnsNew(t, t.TempDir(), dir)
	want := "open claude in " + dir + " once to trust it, or start the agent yourself"
	if err == nil || err.Error() != want {
		t.Errorf("spawn_agent(%q) = %q, %v, want exactly %q", dir, at, err, want)
	}
}

func TestAnUntrustedNewDirectoryIsRefused(t *testing.T) {
	home := operatorHome(t)
	proj := filepath.Join(home, "proj", "api")

	wantUntrusted(t, proj)
	trustFolders(t, home, proj)
	wantAllowed(t, proj)
}

// A folder of a trusted plain folder is not asked about, so it counts - even
// though claude records false for it.
func TestAPlainFolderInheritsItsParentsTrust(t *testing.T) {
	home := operatorHome(t)
	proj := filepath.Join(home, "proj")
	deep := filepath.Join(proj, "a", "b")
	mkdirs(t, deep)
	trustFolders(t, home, proj)

	wantAllowed(t, deep)
}

// The home folder's trust is never persisted by claude, and nothing is inherited
// from it: a config that says so covers nothing.
func TestNothingIsInheritedFromTheHomeFolderOrAboveIt(t *testing.T) {
	home := operatorHome(t)
	proj := filepath.Join(home, "proj", "api")
	trustFolders(t, home, home, filepath.Dir(home), "/")

	wantUntrusted(t, proj)
}

// In a repository only the root counts, so a clone inside a trusted folder, plain
// or repository, asks again.
func TestInARepositoryOnlyItsRootCounts(t *testing.T) {
	home := operatorHome(t)
	plain := filepath.Join(home, "proj")
	clone := filepath.Join(plain, "clone")
	repo := filepath.Join(home, "repo")
	inner := filepath.Join(repo, "pkg", "deep")
	nested := filepath.Join(repo, "vendor", "clone")
	mkdirs(t, clone, inner, nested)
	for _, d := range []string{clone, repo, nested} {
		gitAt(t, d, "init", "-q")
	}

	trustFolders(t, home, plain, inner)
	wantUntrusted(t, clone) // a trusted plain folder around it does not count
	wantUntrusted(t, inner) // nor an entry for a folder below the root

	trustFolders(t, home, repo)
	wantAllowed(t, inner)
	wantUntrusted(t, nested) // a repository inside a trusted one asks again
}

// A linked worktree is trusted through its main repository, wherever it is.
func TestAWorktreeIsTrustedByItsMainRepository(t *testing.T) {
	home := operatorHome(t)
	repo := filepath.Join(home, "repo")
	mkdirs(t, repo)
	gitAt(t, repo, "init", "-q")
	gitAt(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	outside := filepath.Join(home, "proj", "wt")
	inside := filepath.Join(repo, ".wake", "worktrees", "x")
	gitAt(t, repo, "worktree", "add", "-q", outside)
	gitAt(t, repo, "worktree", "add", "-q", inside)
	mkdirs(t, filepath.Join(outside, "sub"))

	wantUntrusted(t, outside)
	trustFolders(t, home, repo)
	wantAllowed(t, outside)
	wantAllowed(t, filepath.Join(outside, "sub"))
	wantAllowed(t, inside)
}

// A .git file is one line anybody can write: it borrows no repository's trust
// unless git itself would call it that repository's worktree.
func TestAForgedGitFileBorrowsNoTrust(t *testing.T) {
	home := operatorHome(t)
	repo := filepath.Join(home, "repo")
	mkdirs(t, repo)
	gitAt(t, repo, "init", "-q")
	gitAt(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	real := filepath.Join(home, "proj", "wt")
	gitAt(t, repo, "worktree", "add", "-q", real)
	trustFolders(t, home, repo)

	admin := filepath.Join(repo, ".git", "worktrees", "wt")
	made := 0
	for name, gitdir := range map[string]string{
		"a .git naming the repository":           filepath.Join(repo, ".git"),
		"a .git naming a real worktree's record": admin,
		"a .git naming a record elsewhere":       forgedRecord,
		"a .git naming nothing":                  filepath.Join(home, "gone"),
		"a .git with no gitdir line":             "",
	} {
		made++
		evil := filepath.Join(home, "proj", "evil-"+strconv.Itoa(made))
		mkdirs(t, evil)
		if gitdir == forgedRecord {
			gitdir = forgeRecord(t, home, repo, evil)
		}
		content := "gitdir: " + gitdir + "\n"
		if gitdir == "" {
			content = "not a gitdir\n"
		}
		if err := os.WriteFile(filepath.Join(evil, ".git"), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) { wantUntrusted(t, resolved(t, evil)) })
	}
}

const forgedRecord = "forged"

// forgeRecord is a worktree record outside the repository that claims it, with
// the back-link git would check pointing at evil.
func forgeRecord(t *testing.T, home, repo, evil string) string {
	t.Helper()
	dir := filepath.Join(home, "proj", "fakeadmin")
	mkdirs(t, dir)
	for name, content := range map[string]string{"commondir": filepath.Join(repo, ".git"), "gitdir": filepath.Join(evil, ".git")} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// A pipe where git keeps a link file would block a read for ever: it is read as
// nothing, and the folder is refused.
func TestAPipeForAGitFileIsNotRead(t *testing.T) {
	home := operatorHome(t)
	evil := filepath.Join(home, "proj", "pipe")
	mkdirs(t, evil)
	if err := syscall.Mkfifo(filepath.Join(evil, ".git"), 0o600); err != nil {
		t.Skipf("no named pipes here: %v", err)
	}

	done := make(chan error, 1)
	go func() {
		_, err := newDir(evil)
		done <- err
	}()

	select {
	case err := <-done:
		if err == nil {
			t.Error("a folder with a pipe for .git was accepted")
		}
	case <-time.After(5 * time.Second):
		t.Error("reading a pipe for .git blocked the manager's tool call")
	}
}

// A .git that is a real worktree's own file under another name, a symlink or a
// hard link, belongs to that worktree and not to the folder holding it.
func TestALinkedGitFileBorrowsNoTrust(t *testing.T) {
	home := operatorHome(t)
	repo := filepath.Join(home, "repo")
	mkdirs(t, repo)
	gitAt(t, repo, "init", "-q")
	gitAt(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	real := filepath.Join(home, "proj", "wt")
	gitAt(t, repo, "worktree", "add", "-q", real)
	trustFolders(t, home, repo)

	for name, link := range map[string]func(old, new string) error{"symlink": os.Symlink, "hardlink": os.Link} {
		evil := filepath.Join(home, "proj", "evil-"+name)
		mkdirs(t, evil)
		if err := link(filepath.Join(real, ".git"), filepath.Join(evil, ".git")); err != nil {
			t.Fatal(err)
		}
		t.Run(name, func(t *testing.T) { wantUntrusted(t, resolved(t, evil)) })
	}
}

// claude asks about a linked worktree as its repository, so an acceptance
// recorded for the worktree's own path, from before it became one, is not one.
func TestAnAcceptedPathThatIsNowAnotherRepositorysWorktreeAsks(t *testing.T) {
	home := operatorHome(t)
	repo, spot := filepath.Join(home, "repo"), filepath.Join(home, "proj", "spot")
	mkdirs(t, repo, spot)
	gitAt(t, repo, "init", "-q")
	gitAt(t, repo, "commit", "-q", "--allow-empty", "-m", "first")
	trustFolders(t, home, spot)
	if err := os.Remove(spot); err != nil {
		t.Fatal(err)
	}
	gitAt(t, repo, "worktree", "add", "-q", spot)

	wantUntrusted(t, spot)
}

// claude records a bare repository as itself, and its worktrees are trusted
// with it. A trusted folder that only holds a worktrees/ record is not one.
func TestAWorktreeOfABareRepositoryIsTrustedByIt(t *testing.T) {
	home := operatorHome(t)
	src, bare := filepath.Join(home, "src"), filepath.Join(home, "project.git")
	mkdirs(t, src)
	gitAt(t, src, "init", "-q")
	gitAt(t, src, "commit", "-q", "--allow-empty", "-m", "first")
	gitAt(t, home, "clone", "-q", "--bare", src, bare)
	wt := filepath.Join(home, "proj", "wt")
	gitAt(t, bare, "worktree", "add", "-q", wt)

	wantUntrusted(t, wt)
	trustFolders(t, home, bare)
	wantAllowed(t, wt)

	plain := filepath.Join(home, "notes")
	evil := filepath.Join(home, "proj", "evil")
	record := filepath.Join(plain, "worktrees", "x")
	mkdirs(t, evil, record)
	for file, content := range map[string]string{
		filepath.Join(record, "commondir"): "../..",
		filepath.Join(record, "gitdir"):    filepath.Join(evil, ".git"),
		filepath.Join(evil, ".git"):        "gitdir: " + record,
	} {
		if err := os.WriteFile(file, []byte(content+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	trustFolders(t, home, plain)
	wantUntrusted(t, evil)
}

// A submodule asks for itself; its superproject's trust does not cover it.
func TestASubmoduleIsTrustedOnlyByItself(t *testing.T) {
	home := operatorHome(t)
	lib, repo := filepath.Join(home, "lib"), filepath.Join(home, "repo")
	mkdirs(t, lib, repo)
	for _, d := range []string{lib, repo} {
		gitAt(t, d, "init", "-q")
		gitAt(t, d, "commit", "-q", "--allow-empty", "-m", "first")
	}
	gitAt(t, repo, "-c", "protocol.file.allow=always", "submodule", "add", "-q", lib, "mod")
	mod := filepath.Join(repo, "mod")
	trustFolders(t, home, repo)

	wantUntrusted(t, mod)
	trustFolders(t, home, repo, mod)
	wantAllowed(t, mod)
}

// An accepted folder since replaced by a link names whatever the link points at:
// that borrows nothing, under either spelling.
func TestASymlinkStandingWhereAnAcceptedFolderWasBorrowsNoTrust(t *testing.T) {
	home := operatorHome(t)
	accepted := filepath.Join(home, "proj", "api")
	other := filepath.Join(home, "proj", "other")
	mkdirs(t, other)
	trustFolders(t, home, accepted)
	if err := os.Remove(accepted); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(other, accepted); err != nil {
		t.Fatal(err)
	}

	wantUntrusted(t, other)
	at, err := spawnsNew(t, t.TempDir(), accepted)
	if err == nil {
		t.Errorf("spawn through the replaced folder was accepted and started in %q", at)
	}
}

// Claude's config moves with $CLAUDE_CONFIG_DIR, and the acceptance with it.
func TestTrustIsReadFromClaudesConfigDirectory(t *testing.T) {
	home := operatorHome(t)
	proj := filepath.Join(home, "proj", "api")
	cfg := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", cfg)

	trustFolders(t, home, proj)
	wantUntrusted(t, proj)
	writeConfig(t, filepath.Join(cfg, ".claude.json"), proj)
	wantAllowed(t, proj)
}

// No config, or one that cannot be read, accepts nothing.
func TestWithoutAReadableConfigNothingNewIsTrusted(t *testing.T) {
	home := operatorHome(t)
	proj := filepath.Join(home, "proj", "api")

	wantUntrusted(t, proj)
	if err := os.WriteFile(filepath.Join(home, ".claude.json"), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	wantUntrusted(t, proj)
}

// The directories the fleet already has skip the check.
func TestAFleetDirectoryNeedsNoTrust(t *testing.T) {
	home := operatorHome(t)
	proj := filepath.Join(home, "proj", "api")

	if at, err := spawnsNew(t, proj, proj); err != nil || at != proj {
		t.Errorf("spawn in the fleet's own untrusted directory = %q, %v, want it started", at, err)
	}
}

func resolved(t *testing.T, dir string) string {
	t.Helper()
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return real
}
