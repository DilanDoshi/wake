//go:build unix

package main

// The status bar names a pull request by its repository, on a real screen: the session's own as `#412`, another
// repository's as `wake-landing#17`. It said `PR #17, #412` for both, and the owner read another project's #16 and
// #17 as this session's. internal/ui holds the segment (prs_test.go) and internal/daemon the scrape; this is the
// binary reading the origin remote off a real directory and drawing what the agent's tool printed.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/testtmp"
)

// repoDirWithOrigin is a directory in a repository whose origin is url, with a branch.
func repoDirWithOrigin(t *testing.T, url string) string {
	t.Helper()
	// A short path: the bar's first row is the directory, and t.TempDir's carries the test's name.
	dir, err := testtmp.New(testtmp.Repo)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	git := filepath.Join(dir, ".git")
	if err := os.MkdirAll(git, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{
		"HEAD":   "ref: refs/heads/main\n",
		"config": "[remote \"origin\"]\n\turl = " + url + "\n",
	} {
		if err := os.WriteFile(filepath.Join(git, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func TestTheStatusBarNamesAnotherRepositorysPullRequestByItsRepository(t *testing.T) {
	withScriptedAgent(t, scriptPRs)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	dir := repoDirWithOrigin(t, "git@github.com:"+prOwnRepo+".git")

	s := startWakeIn(t, dir, 130, 30, cmdNew)
	s.await("ready")
	s.send(sayPRs + "\r")

	want := "PR wake-landing#17, #412"
	rows := s.awaitFrame("the PR segment", func(rows []string) bool { return strings.Contains(strings.Join(rows, "\n"), want) })
	t.Logf("SCREENSHOT the status bar names a pull request by its repository:\n%s", strings.Join(rows, "\n"))
	if text := strings.Join(rows, "\n"); strings.Contains(text, "PR #17") {
		t.Errorf("another repository's #17 is drawn as this session's.\n%s", s.dump())
	}
}
