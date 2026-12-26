package main

// A stand-in for `gh pr view <url> --json …` and for the machine's browser opener, the test binary run under those
// names (withFakeGh, TestMain): the daemon the pty tests start runs `gh` off PATH and the menu's `o` runs `open` or
// `xdg-open`, and neither may reach GitHub or open a browser on the machine running the suite.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const (
	fakeGhDirEnv   = "WAKE_FAKE_GH_DIR"
	fakeOpenLogEnv = "WAKE_FAKE_OPEN_LOG"
)

// ghAnswerFile is where the fake looks for a PR's canned JSON: <owner>_<repo>_<n>.json.
func ghAnswerFile(dir, repo string, num int) string {
	return filepath.Join(dir, strings.ReplaceAll(strings.ToLower(repo), "/", "_")+"_"+strconv.Itoa(num)+".json")
}

func runFakeGh() int {
	dir := os.Getenv(fakeGhDirEnv)
	args := os.Args[1:]
	if len(args) < 3 || args[0] != "pr" || args[1] != "view" {
		fmt.Fprintln(os.Stderr, "fake gh: unsupported")
		return 2
	}
	logLine(filepath.Join(dir, "calls.log"), args[2])
	if _, err := os.Stat(filepath.Join(dir, "signedout")); err == nil {
		fmt.Fprintln(os.Stderr, "To get started with GitHub CLI, please run:  gh auth login")
		return 4
	}
	parts := strings.Split(strings.TrimPrefix(args[2], "https://github.com/"), "/")
	if len(parts) != 4 || parts[2] != "pull" {
		fmt.Fprintln(os.Stderr, "fake gh: not a pull request address")
		return 2
	}
	num, _ := strconv.Atoi(parts[3])
	body, err := os.ReadFile(ghAnswerFile(dir, parts[0]+"/"+parts[1], num))
	if err != nil {
		fmt.Fprintf(os.Stderr, "GraphQL: Could not resolve to a PullRequest with the number of %d.\n", num)
		return 1
	}
	fmt.Print(string(body))
	return 0
}

// runFakeOpen records the address it was asked to open and opens nothing.
func runFakeOpen() int {
	if len(os.Args) > 1 {
		logLine(os.Getenv(fakeOpenLogEnv), os.Args[1])
	}
	return 0
}

func logLine(path, line string) {
	if path == "" {
		return
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = fmt.Fprintln(f, line)
}

// fakeGhDir is the directory the fake gh answers from, and the log of what it was asked.
type fakeGhDir struct {
	t   *testing.T
	dir string
	log string // what the fake `open` was asked to open
}

// withFakeGh puts a gh and a browser opener on PATH that are the test binary, and returns where their answers live.
// Call it after withScriptedAgent: the daemon the pty tests start inherits this process's PATH.
func withFakeGh(t *testing.T) *fakeGhDir {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("locate the test binary: %v", err)
	}
	bin := t.TempDir()
	for _, name := range []string{"gh", "open", "xdg-open"} {
		if err := os.Symlink(exe, filepath.Join(bin, name)); err != nil {
			t.Fatalf("symlink fake %s: %v", name, err)
		}
	}
	g := &fakeGhDir{t: t, dir: t.TempDir(), log: filepath.Join(t.TempDir(), "opened.log")}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	t.Setenv(fakeGhDirEnv, g.dir)
	t.Setenv(fakeOpenLogEnv, g.log)
	return g
}

// answer cans a PR's JSON; calling it again changes what the next ask is told.
func (g *fakeGhDir) answer(repo string, num int, body string) {
	g.t.Helper()
	if err := os.WriteFile(ghAnswerFile(g.dir, repo, num), []byte(body), 0o600); err != nil {
		g.t.Fatal(err)
	}
}

func (g *fakeGhDir) read(name string) string {
	raw, _ := os.ReadFile(filepath.Join(g.dir, name))
	return string(raw)
}

// asked is how many times gh was run for this address.
func (g *fakeGhDir) asked(url string) int {
	return strings.Count(g.read("calls.log"), url+"\n")
}

// opened is the addresses the fake opener was given.
func (g *fakeGhDir) opened() string {
	raw, _ := os.ReadFile(g.log)
	return string(raw)
}

// ghJSON is gh's answer for an open pull request.
func ghJSON(title, review, mergeState string, conclusions ...string) string {
	var checks []string
	for _, c := range conclusions {
		checks = append(checks, fmt.Sprintf(`{"__typename":"CheckRun","name":"build","status":"COMPLETED","conclusion":%q}`, c))
	}
	return fmt.Sprintf(`{"state":"OPEN","isDraft":false,"title":%q,"reviewDecision":%q,"mergeable":"MERGEABLE","mergeStateStatus":%q,"statusCheckRollup":[%s]}`,
		title, review, mergeState, strings.Join(checks, ","))
}
