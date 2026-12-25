// The resolution both internal/daemon and internal/ui depend on. It lived in
// two places and had already drifted; these are the cases that separated them.

package gitref

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeHead(t *testing.T, dir, line string) {
	t.Helper()
	git := filepath.Join(dir, ".git")
	if err := os.MkdirAll(git, 0o755); err != nil {
		t.Fatalf("making .git: %v", err)
	}
	if err := os.WriteFile(filepath.Join(git, "HEAD"), []byte(line+"\n"), 0o644); err != nil {
		t.Fatalf("writing HEAD: %v", err)
	}
}

func TestGitBranchReadsHead(t *testing.T) {
	dir := t.TempDir()
	writeHead(t, dir, "ref: refs/heads/feat/claude-code-fidelity")

	if got, want := Of(dir).Name(), "feat/claude-code-fidelity"; got != want {
		t.Errorf("gitBranch = %q, want %q", got, want)
	}
}

// Most sessions run below the root, so the walk up is the ordinary path.
func TestGitBranchFindsTheRootFromASubdirectory(t *testing.T) {
	root := t.TempDir()
	writeHead(t, root, "ref: refs/heads/main")
	deep := filepath.Join(root, "internal", "ui")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}

	if got := Of(deep).Name(); got != "main" {
		t.Errorf("gitBranch from a subdirectory = %q, want main", got)
	}
}

// A worktree's .git is a file pointing at its own git dir - which is the case
// Wake itself is being built in, so getting it wrong reports the main
// checkout's branch for every session in a worktree.
func TestGitBranchFollowsAWorktreeFile(t *testing.T) {
	realGit := filepath.Join(t.TempDir(), "worktrees", "fidelity")
	if err := os.MkdirAll(realGit, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(realGit, "HEAD"), []byte("ref: refs/heads/side-branch\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	tree := t.TempDir()
	if err := os.WriteFile(filepath.Join(tree, ".git"), []byte("gitdir: "+realGit+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := Of(tree).Name(); got != "side-branch" {
		t.Errorf("gitBranch in a worktree = %q, want side-branch", got)
	}
}

// A detached head has no branch, and saying so is more useful than saying
// nothing: it is the state where "which branch" has no answer.
func TestGitBranchNamesADetachedHeadByItsCommit(t *testing.T) {
	dir := t.TempDir()
	writeHead(t, dir, "9f2a1c4e8b7d6a5f4e3d2c1b0a9f8e7d6c5b4a39")

	if got, want := Of(dir).Name(), "9f2a1c4"; got != want {
		t.Errorf("gitBranch on a detached head = %q, want %q", got, want)
	}
}

func TestGitBranchIsEmptyOutsideAWorkTree(t *testing.T) {
	for _, dir := range []string{t.TempDir(), "", filepath.Join(t.TempDir(), "does-not-exist")} {
		if got := Of(dir); got != (Ref{}) {
			t.Errorf("directory %q reported %+v, want no ref at all", dir, got)
		}
	}
}

// The memo must not outlive the answer. Checking out another branch changes
// HEAD, and a bar still naming the old one is worse than one naming none.
func TestGitBranchNoticesACheckout(t *testing.T) {
	dir := t.TempDir()
	writeHead(t, dir, "ref: refs/heads/before")
	if got := Of(dir).Name(); got != "before" {
		t.Fatalf("first read = %q, want before", got)
	}

	writeHead(t, dir, "ref: refs/heads/after")
	if got := Of(dir).Name(); got != "after" {
		t.Errorf("after a checkout gitBranch still says %q, want after", got)
	}
}

// The case that separated the two implementations this package replaced, and
// the one Wake itself runs in: `git worktree add --relative-paths` writes a
// pointer relative to the worktree, and resolving it against the wrong base
// reports the *enclosing* repository's branch for every worktree of a repo.
func TestARelativeWorktreePointerResolvesAgainstTheWorktree(t *testing.T) {
	root := t.TempDir()
	real := filepath.Join(root, ".git", "worktrees", "side")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(real, "HEAD"), []byte("ref: refs/heads/side-branch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tree := filepath.Join(root, "tree")
	if err := os.MkdirAll(tree, 0o755); err != nil {
		t.Fatal(err)
	}
	// Relative, and with no space after the colon - both shapes git writes.
	if err := os.WriteFile(filepath.Join(tree, ".git"), []byte("gitdir:../.git/worktrees/side\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if got := Of(tree).Name(); got != "side-branch" {
		t.Errorf("a relative worktree pointer resolved to %q, want side-branch", got)
	}
}

// Nothing read here is trusted: these are files in a directory an agent can
// write to. A HEAD that is enormous must not be read whole, and a path that
// never reaches a root must not walk forever.
func TestAnUntrustedHeadIsBounded(t *testing.T) {
	dir := t.TempDir()
	git := filepath.Join(dir, ".git")
	if err := os.MkdirAll(git, 0o755); err != nil {
		t.Fatal(err)
	}
	huge := "ref: refs/heads/" + strings.Repeat("z", 10*maxHeadBytes)
	if err := os.WriteFile(filepath.Join(git, "HEAD"), []byte(huge), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := len(Of(dir).Branch); got > maxHeadBytes {
		t.Errorf("read %d bytes of branch name, want at most %d", got, maxHeadBytes)
	}
}

func TestTheWalkIsCapped(t *testing.T) {
	// Deeper than the cap, with no .git anywhere: the answer is no ref, and
	// getting there must not cost an unbounded number of stats.
	deep := t.TempDir()
	for range maxRepoDepth + 5 {
		deep = filepath.Join(deep, "d")
	}
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Skipf("cannot build a path that deep here: %v", err)
	}
	if got := Of(deep); got != (Ref{}) {
		t.Errorf("a path with no repository reported %+v", got)
	}
}

// --- Origin: the repository a directory's `origin` remote names ------------------

func writeConfig(t *testing.T, gitDir, text string) {
	t.Helper()
	if err := os.MkdirAll(gitDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(gitDir, "config"), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func originConfig(url string) string {
	return "[core]\n\trepositoryformatversion = 0\n[remote \"origin\"]\n\turl = " + url + "\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n"
}

// The forms a remote is written in, and what each names.
func TestOriginNamesTheRepositoryEveryRemoteFormPointsAt(t *testing.T) {
	for _, c := range []struct{ url, want string }{
		{"https://github.com/acme/widgets.git", "acme/widgets"},
		{"https://github.com/acme/widgets", "acme/widgets"},
		{"https://github.com/acme/widgets/", "acme/widgets"},
		{"git@github.com:acme/widgets.git", "acme/widgets"},
		{"git@github.com:acme/widgets", "acme/widgets"},
		{"ssh://git@github.com/acme/widgets.git", "acme/widgets"},
		{"ssh://git@github.com:22/acme/widgets.git", "acme/widgets"},
		{"git://github.com/acme/widgets.git", "acme/widgets"},
		{"https://x-access-token:s3cret@github.com/acme/widgets.git", "acme/widgets"}, // the token is never the answer
		{"https://GitHub.com/Acme/Widgets.git", "Acme/Widgets"},                       // the host is case-blind, the name is kept as written
		{"https://github.com/acme/wake.landing_x", "acme/wake.landing_x"},
		{"git@github.com:123/repo.git", "123/repo"},
		// Not a GitHub repository, or not one named whole.
		{"https://gitlab.com/acme/widgets.git", ""},
		{"git@github.com.evil.example:acme/widgets.git", ""},
		{"https://github.com/acme", ""},
		{"https://github.com/acme/widgets/extra.git", ""},
		{"/srv/git/widgets.git", ""},
		{"", ""},
		// A name GitHub cannot hold is none: it reaches the status bar, and an escape is not a name.
		{"https://github.com/ac\x1b[2Jme/widgets.git", ""},
		{"https://github.com/acme/wid\x1bgets.git", ""},
		{"https://github.com/acme/wid gets.git", ""},
	} {
		dir := t.TempDir()
		writeConfig(t, filepath.Join(dir, ".git"), originConfig(c.url))
		if got := Origin(dir); got != c.want {
			t.Errorf("Origin with url %q = %q, want %q", c.url, got, c.want)
		}
	}
}

// Only `origin` is the repository's own; another remote is somebody else's.
func TestOriginIsTheOriginRemoteAndNoOtherKey(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, filepath.Join(dir, ".git"), "[remote \"upstream\"]\n\turl = https://github.com/up/stream.git\n"+
		"[remote \"origin\"]\n\tpushurl = https://github.com/push/only.git\n\turl = https://github.com/acme/widgets.git\n")
	if got, want := Origin(dir), "acme/widgets"; got != want {
		t.Errorf("Origin = %q, want %q: a pushurl or another remote was read", got, want)
	}

	onlyUpstream := t.TempDir()
	writeConfig(t, filepath.Join(onlyUpstream, ".git"), "[remote \"upstream\"]\n\turl = https://github.com/up/stream.git\n")
	if got := Origin(onlyUpstream); got != "" {
		t.Errorf("a repository with no origin answered %q", got)
	}
}

func TestOriginIsEmptyWhereThereIsNoRepositoryOrNoConfig(t *testing.T) {
	if got := Origin(t.TempDir()); got != "" {
		t.Errorf("a directory in no repository answered %q", got)
	}
	if got := Origin(""); got != "" {
		t.Errorf("no directory answered %q", got)
	}
	bare := t.TempDir()
	writeHead(t, bare, "ref: refs/heads/main") // a .git with a HEAD and no config
	if got := Origin(bare); got != "" {
		t.Errorf("a repository with no config answered %q", got)
	}
}

// Most sessions run below the root.
func TestOriginFindsTheRootFromASubdirectory(t *testing.T) {
	root := t.TempDir()
	writeConfig(t, filepath.Join(root, ".git"), originConfig("git@github.com:acme/widgets.git"))
	deep := filepath.Join(root, "internal", "ui")
	if err := os.MkdirAll(deep, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := Origin(deep), "acme/widgets"; got != want {
		t.Errorf("Origin from a subdirectory = %q, want %q", got, want)
	}
}

// A linked worktree keeps its own git dir and shares the main one's config through `commondir`:
// the case Wake is developed in, and every session started with --worktree.
func TestOriginFollowsAWorktreeToTheCommonConfig(t *testing.T) {
	common := filepath.Join(t.TempDir(), "main", ".git")
	writeConfig(t, common, originConfig("https://github.com/acme/widgets.git"))
	linked := filepath.Join(common, "worktrees", "feature")
	if err := os.MkdirAll(linked, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(linked, "commondir"), []byte("../..\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	tree := t.TempDir()
	if err := os.WriteFile(filepath.Join(tree, ".git"), []byte("gitdir: "+linked+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := Origin(tree), "acme/widgets"; got != want {
		t.Errorf("Origin in a linked worktree = %q, want %q", got, want)
	}

	// An absolute commondir is read as it is.
	if err := os.WriteFile(filepath.Join(linked, "commondir"), []byte(common+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, want := Origin(tree), "acme/widgets"; got != want {
		t.Errorf("Origin with an absolute commondir = %q, want %q", got, want)
	}
}

// A config is a file Wake did not write, in a directory an agent can write to: the read is bounded, and the
// remote is still found past a config longer than a HEAD's one line.
func TestOriginReadsALongConfigButNotAnUnboundedOne(t *testing.T) {
	long := t.TempDir()
	writeConfig(t, filepath.Join(long, ".git"), strings.Repeat("[branch \"b\"]\n\tremote = origin\n\tmerge = refs/heads/b\n", 150)+originConfig("git@github.com:acme/widgets.git"))
	if got, want := Origin(long), "acme/widgets"; got != want {
		t.Errorf("Origin past 6 KiB of branches = %q, want %q", got, want)
	}

	huge := t.TempDir()
	writeConfig(t, filepath.Join(huge, ".git"), strings.Repeat("# padding padding padding padding\n", 4096)+originConfig("git@github.com:acme/widgets.git"))
	if got := Origin(huge); got != "" {
		t.Errorf("Origin read past its bound and answered %q", got)
	}
}

// A read that stops at its bound can stop inside the url: the half line is dropped, since `.../acme/wid`
// is a valid name for a different repository.
func TestOriginDropsALineTheBoundCut(t *testing.T) {
	const header = "[remote \"origin\"]\n"
	const urlLine = "\turl = https://github.com/acme/widgets.git\n"
	cutAfter := len("\turl = https://github.com/acme/wid") // the bound lands here
	pad := 64<<10 - len(header) - cutAfter                 // 64 KiB, spelled out: the bound is what this pins

	dir := t.TempDir()
	writeConfig(t, filepath.Join(dir, ".git"), strings.Repeat("#", pad-1)+"\n"+header+urlLine)
	if got := Origin(dir); got != "" {
		t.Errorf("Origin answered %q from a url the bound cut in two", got)
	}
}

// --- what a hostile or odd config and remote must not do ------------------------------

// The remote forms that name GitHub through an alias or its port-443 host, and the lines git allows around a url.
func TestOriginReadsTheOtherWaysAConfigNamesGitHub(t *testing.T) {
	for _, c := range []struct{ name, config, want string }{
		{"an ssh host alias", originConfig("git@github.com-work:acme/widgets.git"), "acme/widgets"},
		{"github's port 443 host", originConfig("ssh://git@ssh.github.com:443/acme/widgets.git"), "acme/widgets"},
		{"an owner with an underscore", originConfig("https://github.com/handle_corp/widgets.git"), "handle_corp/widgets"},
		{"a trailing comment", "[remote \"origin\"]\n\turl = https://github.com/acme/widgets.git # the main one\n", "acme/widgets"},
		{"a trailing semicolon comment", "[remote \"origin\"]\n\turl = https://github.com/acme/widgets.git ; the main one\n", "acme/widgets"},
		{"a quoted value", "[remote \"origin\"]\n\turl = \"https://github.com/acme/widgets.git\"\n", "acme/widgets"},
		{"the key in capitals and no spaces", "[remote \"origin\"]\n\tURL=https://github.com/acme/widgets.git\n", "acme/widgets"},
		{"a spaced header", "[ remote  \"origin\" ]\n\turl = https://github.com/acme/widgets.git\n", "acme/widgets"},
		{"the key on the header's own line", "[remote \"origin\"] url = https://github.com/acme/widgets.git\n", "acme/widgets"},
		{"windows line endings", "[remote \"origin\"]\r\n\turl = https://github.com/acme/widgets.git\r\n", "acme/widgets"},
		{"no newline at the end", "[remote \"origin\"]\n\turl = https://github.com/acme/widgets.git", "acme/widgets"},
		// What it must not read.
		{"a subsection is case-sensitive", "[remote \"Origin\"]\n\turl = https://github.com/acme/widgets.git\n", ""},
		{"an empty url", "[remote \"origin\"]\n\turl =\n", ""},
		{"a later remote's url, after an origin with none", "[remote \"origin\"]\n\tfetch = +refs/heads/*:refs/remotes/origin/*\n[remote \"upstream\"]\n\turl = https://github.com/up/stream.git\n", ""},
		{"a host that ends in github.com", originConfig("https://notgithub.com/acme/widgets.git"), ""},
		{"a userinfo that carries a path", originConfig("https://evil.example/x@github.com/acme/widgets.git"), ""},
		{"an alias with a dot in it", originConfig("git@github.com-work.evil.example:acme/widgets.git"), ""},
		{"a repository of dots", originConfig("https://github.com/acme/.."), ""},
		{"an owner past GitHub's 39", originConfig("https://github.com/" + strings.Repeat("a", 40) + "/widgets.git"), ""},
		{"a repository past GitHub's 100", originConfig("https://github.com/acme/" + strings.Repeat("w", 101) + ".git"), ""},
	} {
		dir := t.TempDir()
		writeConfig(t, filepath.Join(dir, ".git"), c.config)
		if got := Origin(dir); got != c.want {
			t.Errorf("%s: Origin = %q, want %q", c.name, got, c.want)
		}
	}
}

// A config of 64 KiB with no line break in it: the cut cannot fall back to a line end, so nothing is read.
func TestOriginOfAConfigWithNoLineBreakInItsFirstBoundIsNone(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, filepath.Join(dir, ".git"), strings.Repeat("x", 70_000))
	if got := Origin(dir); got != "" {
		t.Errorf("Origin = %q", got)
	}
}

// The read stops at 64 KiB, however the constant is written: an origin past it is not read.
func TestOriginReadsNoMoreThan64KiB(t *testing.T) {
	dir := t.TempDir()
	writeConfig(t, filepath.Join(dir, ".git"), strings.Repeat("#\n", 33_000)+originConfig("git@github.com:acme/widgets.git"))
	if got := Origin(dir); got != "" {
		t.Errorf("an origin 66,000 bytes in was read: %q", got)
	}
	inside := t.TempDir()
	writeConfig(t, filepath.Join(inside, ".git"), strings.Repeat("#\n", 31_000)+originConfig("git@github.com:acme/widgets.git"))
	if got := Origin(inside); got != "acme/widgets" {
		t.Errorf("an origin 62,000 bytes in was not read: %q", got)
	}
}
