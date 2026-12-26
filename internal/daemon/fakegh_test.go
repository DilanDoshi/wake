package daemon

// A stand-in for `gh pr view <url> --json …`, the test binary run under that name (shadowOnPath, TestMain),
// answering from a directory of canned files named by WAKE_FAKE_GH_DIR. Nothing here reaches GitHub.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const fakeGhDirEnv = "WAKE_FAKE_GH_DIR"

// ghFileBase is the files a PR's canned answer lives in: <owner>_<repo>_<n>.<ext>.
func ghFileBase(dir string, pr rpc.PR) string {
	return filepath.Join(dir, strings.ReplaceAll(strings.ToLower(pr.Repo), "/", "_")+"_"+strconv.Itoa(pr.Num))
}

func runFakeGh() int {
	dir := os.Getenv(fakeGhDirEnv)
	args := os.Args[1:]
	logCall(dir, "argv "+strings.Join(args, " "))
	if len(args) < 3 || args[0] != "pr" || args[1] != "view" {
		fmt.Fprintln(os.Stderr, "fake gh: unsupported")
		return 2
	}
	if _, err := os.Stat(filepath.Join(dir, "signedout")); err == nil {
		fmt.Fprintln(os.Stderr, "To get started with GitHub CLI, please run:  gh auth login")
		return 4
	}
	rest := strings.TrimPrefix(args[2], "https://github.com/")
	parts := strings.Split(rest, "/")
	if len(parts) != 4 || parts[2] != "pull" {
		fmt.Fprintln(os.Stderr, "fake gh: not a pull request address: "+args[2])
		return 2
	}
	n, _ := strconv.Atoi(parts[3])
	base := ghFileBase(dir, rpc.PR{Repo: parts[0] + "/" + parts[1], Num: n})
	key := filepath.Base(base)

	logCall(dir, "start "+key)
	_ = os.WriteFile(base+".pid", []byte(strconv.Itoa(os.Getpid())), 0o600)
	if _, err := os.Stat(base + ".child"); err == nil { // a grandchild in the same group, as a credential helper would be
		child := exec.Command("sleep", "30")
		if err := child.Start(); err == nil {
			_ = os.WriteFile(base+".childpid", []byte(strconv.Itoa(child.Process.Pid)), 0o600)
		}
	}
	if ms, err := os.ReadFile(base + ".delay"); err == nil {
		d, _ := strconv.Atoi(strings.TrimSpace(string(ms)))
		time.Sleep(time.Duration(d) * time.Millisecond)
	}
	logCall(dir, "end "+key)

	if _, err := os.Stat(base + ".big"); err == nil { // more than any answer is, on both streams
		chunk := strings.Repeat("x", 64<<10)
		for range 2 * (prOutputMax >> 16) {
			fmt.Print(chunk)
			fmt.Fprint(os.Stderr, chunk)
		}
		return 0
	}
	if msg, err := os.ReadFile(base + ".stderr"); err == nil {
		fmt.Fprint(os.Stderr, string(msg))
		code := 1
		if c, err := os.ReadFile(base + ".exit"); err == nil {
			code, _ = strconv.Atoi(strings.TrimSpace(string(c)))
		}
		return code
	}
	body, err := os.ReadFile(base + ".json")
	if err != nil {
		fmt.Fprintf(os.Stderr, "GraphQL: Could not resolve to a PullRequest with the number of %d.\n", n)
		return 1
	}
	fmt.Print(string(body))
	return 0
}

func logCall(dir, line string) {
	f, err := os.OpenFile(filepath.Join(dir, "calls.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer func() { _ = f.Close() }()
	_, _ = fmt.Fprintln(f, line)
}

// ghDir is a fake gh on PATH, answering from a directory the test fills.
type ghDir struct {
	t   *testing.T
	dir string
}

func fakeGh(t *testing.T) *ghDir {
	t.Helper()
	shadowOnPath(t, "gh")
	d := &ghDir{t: t, dir: t.TempDir()}
	t.Setenv(fakeGhDirEnv, d.dir)
	return d
}

func (g *ghDir) write(pr rpc.PR, ext, body string) {
	g.t.Helper()
	if err := os.WriteFile(ghFileBase(g.dir, pr)+"."+ext, []byte(body), 0o600); err != nil {
		g.t.Fatal(err)
	}
}

// answer cans a pull request's answer. delayMS holds it back, and 0 answers at once.
func (g *ghDir) answer(pr rpc.PR, body string, delayMS int) {
	g.write(pr, "json", body)
	if delayMS > 0 {
		g.write(pr, "delay", strconv.Itoa(delayMS))
	}
}

// fail makes gh exit with code and the words on stderr for this PR.
func (g *ghDir) fail(pr rpc.PR, code int, stderr string) {
	g.write(pr, "stderr", stderr)
	g.write(pr, "exit", strconv.Itoa(code))
}

func (g *ghDir) signedOut() {
	g.t.Helper()
	if err := os.WriteFile(filepath.Join(g.dir, "signedout"), nil, 0o600); err != nil {
		g.t.Fatal(err)
	}
}

// calls is every line the fake logged, in order.
func (g *ghDir) calls() []string {
	raw, _ := os.ReadFile(filepath.Join(g.dir, "calls.log"))
	return strings.Split(strings.TrimSpace(string(raw)), "\n")
}

// started is how many times gh was run for pr.
func (g *ghDir) started(pr rpc.PR) int {
	n := 0
	for _, l := range g.calls() {
		if l == "start "+filepath.Base(ghFileBase("", pr)) {
			n++
		}
	}
	return n
}

// asked is how many times gh was run for pr, however far the run got: a signed-out gh logs its argv and stops.
func (g *ghDir) asked(pr rpc.PR) int {
	n := 0
	for _, l := range g.calls() {
		if strings.HasPrefix(l, "argv ") && strings.Contains(l, " "+pr.URL()+" ") {
			n++
		}
	}
	return n
}

// maxConcurrent is the most gh processes the log shows running at one moment.
func (g *ghDir) maxConcurrent() int {
	running, most := 0, 0
	for _, l := range g.calls() {
		switch {
		case strings.HasPrefix(l, "start "):
			running++
			most = max(most, running)
		case strings.HasPrefix(l, "end "):
			running--
		}
	}
	return most
}

// pid is the process id the fake wrote for pr, or 0 before it has run.
func (g *ghDir) pid(pr rpc.PR, ext string) int {
	raw, err := os.ReadFile(ghFileBase(g.dir, pr) + "." + ext)
	if err != nil {
		return 0
	}
	n, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	return n
}
