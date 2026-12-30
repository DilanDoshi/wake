//go:build unix

package daemon

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// cloudFakeClaude puts a `claude` first on PATH that runs body.
func cloudFakeClaude(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte("#!/bin/sh\n"+body+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func startRunner(t *testing.T) *claudeCloud {
	t.Helper()
	s := newServer(filepath.Join(t.TempDir(), "s"))
	t.Cleanup(func() { s.stopLife() })
	return newClaudeCloud(s)
}

// A start is the one command claude only runs under a terminal: with its output
// piped it refuses (as the real one does), and under the pty it prints its three
// lines, colour codes and carriage returns included.
func TestAStartRunsClaudeUnderATerminalAndReadsTheSessionItPrints(t *testing.T) {
	cloudFakeClaude(t, `
if [ -t 1 ]; then
  printf '\033[32mCreated cloud session: %s\033[0m\r\n' "$4"
  printf 'View: https://claude.ai/code/session_01Pty?from=cli&m=0\r\n'
  printf 'Resume with: claude --teleport session_01Pty\r\n'
else
  echo "Error: --cloud requires an interactive terminal" >&2; exit 1
fi`)
	got, err := startRunner(t).Start(context.Background(), t.TempDir(), core.CloudStartConfig{Message: "m", Name: "nora"})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	if got.ID != "session_01Pty" || got.Name != "nora" || got.URL != "https://claude.ai/code/session_01Pty?from=cli&m=0" {
		t.Fatalf("Start = %+v", got)
	}
}

// The two first-time questions are the operator's: the command is left waiting on
// them, ended at its bound, and the refusal says what to do and what claude said.
func TestAStartWaitingOnAQuestionIsEndedAndNeverAnswered(t *testing.T) {
	old := cloudStartDeadline
	cloudStartDeadline = 700 * time.Millisecond
	t.Cleanup(func() { cloudStartDeadline = old })
	answered := filepath.Join(t.TempDir(), "answered")
	cloudFakeClaude(t, `
printf 'Upload this repository to Anthropic?\r\n'
read answer && echo "$answer" > `+answered+`
echo should not get here`)
	dir := t.TempDir()
	_, err := startRunner(t).Start(context.Background(), dir, core.CloudStartConfig{Message: "m", Name: "nora"})
	if err == nil {
		t.Fatal("a start that was left asking a question succeeded")
	}
	for _, want := range []string{"asking a question only you may answer", "Run `claude --cloud` once in " + dir, "Upload this repository to Anthropic?"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error = %q, want it to say %q", err, want)
		}
	}
	if _, statErr := os.Stat(answered); statErr == nil {
		t.Fatal("Wake typed an answer to the question")
	}
}

// What claude printed that is no session is said back, not guessed at.
func TestAStartThatPrintsNoSessionSaysWhatItPrinted(t *testing.T) {
	cloudFakeClaude(t, `echo "Error: not signed in"; exit 1`)
	_, err := startRunner(t).Start(context.Background(), t.TempDir(), core.CloudStartConfig{Message: "m", Name: "nora"})
	if err == nil || !strings.Contains(err.Error(), "not signed in") {
		t.Fatalf("err = %v, want claude's own words", err)
	}
}

// A session cloned from GitHub is copied down only from a checkout of its repository
// (verified 2.1.358): asked from an empty folder, claude names the one it wants, and
// Wake makes it a bare folder with that origin, never touching the user's own checkout.
func TestACopyOfASessionClonedFromGitHubIsRetriedInAFolderOfItsRepository(t *testing.T) {
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	local := "7a4f01be-1237-4ce3-99c4-55c0b34a0941"
	cloudFakeClaude(t, `
if git remote get-url origin 2>/dev/null | grep -q "acme/web"; then
  mkdir -p "`+projects+`/p"
  printf '{"type":"user","uuid":"u1","message":{"role":"user","content":"hello"}}\n' > "`+projects+`/p/`+local+`.jsonl"
  printf '{"type":"system","subtype":"init","session_id":"`+local+`","cwd":"/x","model":"m"}\n'
else
  echo "Run claude --teleport session_X from a checkout of acme/web." >&2
  exit 1
fi`)
	r := startRunner(t)
	dst := filepath.Join(t.TempDir(), "copy.jsonl")
	needs, err := r.Copy(context.Background(), "session_X", "", dst)
	if err != nil || needs != "acme/web" {
		t.Fatalf("Copy = (%q, %v), want it retried in acme/web's folder", needs, err)
	}
	raw, err := os.ReadFile(dst)
	if err != nil || !strings.Contains(string(raw), "hello") {
		t.Fatalf("the copy was not kept: %q, %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(projects, "p", local+".jsonl")); err == nil {
		t.Fatal("claude's own copy of the conversation was left where the operator's own transcripts are")
	}
	folder := filepath.Join(r.workRoot(), "read", "acme__web")
	out, err := exec.Command("git", "-C", folder, "remote", "get-url", "origin").Output()
	if err != nil || strings.TrimSpace(string(out)) != "https://github.com/acme/web" {
		t.Fatalf("the reading folder's origin = %q, %v", out, err)
	}
	// A checkout as git reads one, with nothing in it to be dirty.
	if out, err := exec.Command("git", "-C", folder, "status", "--porcelain").CombinedOutput(); err != nil || len(strings.TrimSpace(string(out))) != 0 {
		t.Fatalf("git status of the reading folder = %q, %v: it must read as a clean checkout", out, err)
	}
}

func TestACopyAsksForNoRepositoryThatIsNoRepositoryName(t *testing.T) {
	r := startRunner(t)
	if _, err := r.Copy(context.Background(), "session_X", "../escape", filepath.Join(t.TempDir(), "c")); err == nil {
		t.Fatal("a path went where a repository name belongs")
	}
}
