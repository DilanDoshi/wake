//go:build unix

package upgrade

import (
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/creack/pty"
)

// installScript is the one-line installer, run the way `curl ... | sh` runs it.
var installScript = filepath.Join("..", "..", "scripts", "install.sh")

// scriptPrompt is how long a test waits for the installer to ask a question.
const scriptPrompt = 10 * time.Second

// installEnv is a machine with no claude, no wake and a zsh login, pointed at
// a fake release host.
func installEnv(t *testing.T, rel Releases) (env []string, home, dir string) {
	t.Helper()
	home = t.TempDir()
	dir = filepath.Join(home, ".local", "bin")
	return []string{
		"HOME=" + home, "SHELL=/bin/zsh", "PATH=/usr/bin:/bin:/usr/sbin:/sbin",
		"WAKE_RELEASES=" + rel.Base, "WAKE_INSTALL_DIR=" + dir,
	}, home, dir
}

// runDetached runs the installer with no controlling terminal, which is what
// a CI box or a piped, non-interactive shell gives it: nothing may prompt.
func runDetached(t *testing.T, env []string) (string, error) {
	t.Helper()
	return runDetachedUnder(t, env, "sh")
}

// runDetachedUnder is runDetached under a named shell, the first word being the
// program and the rest its flags.
func runDetachedUnder(t *testing.T, env []string, shell ...string) (string, error) {
	t.Helper()
	cmd := exec.Command(shell[0], append(shell[1:], installScript)...)
	cmd.Env = env
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func TestInstallScriptInstallsTheLatestBuildAndSaysWhatIsMissing(t *testing.T) {
	env, home, dir := installEnv(t, serve(t, release(t, []byte("new build"))))
	out, err := runDetached(t, env)
	if err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	if got, err := os.ReadFile(filepath.Join(dir, binaryName)); err != nil || string(got) != "new build" {
		t.Errorf("installed %q, %v", got, err)
	}
	for _, want := range []string{"9.9.9", `export PATH="` + dir + `:$PATH"`, ".zshrc", "code.claude.com"} {
		if !strings.Contains(out, want) {
			t.Errorf("output does not say %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(home, ".zshrc")); !os.IsNotExist(err) {
		t.Errorf("a run with nobody to ask edited ~/.zshrc (stat: %v)", err)
	}
}

// A shell that cannot open /dev/tty must not end the script: POSIX makes a
// failed redirection on a special builtin fatal to a non-interactive shell, so
// the tty probe has to be a command that is not one. dash is /bin/sh on Debian
// and Ubuntu (WSL's default distro), and the POSIX-mode bash is how /bin/sh runs
// it on macOS; a shell that is not installed is skipped.
func TestInstallScriptFinishesUnderEveryPOSIXShellWithNoTerminal(t *testing.T) {
	shells := [][]string{{"sh"}, {"dash"}, {"bash", "--posix"}}
	for _, shell := range shells {
		if _, err := exec.LookPath(shell[0]); err != nil {
			t.Logf("%s is not installed here", shell[0])
			continue
		}
		t.Run(strings.Join(shell, " "), func(t *testing.T) {
			env, _, _ := installEnv(t, serve(t, release(t, []byte("new build"))))
			out, err := runDetachedUnder(t, env, shell...)
			if err != nil {
				t.Fatalf("install.sh: %v\n%s", err, out)
			}
			if !strings.Contains(out, "Run wake inside a project") {
				t.Errorf("install.sh stopped before its last line:\n%s", out)
			}
		})
	}
}

func TestInstallScriptRefusesAMismatchedArchive(t *testing.T) {
	r := release(t, []byte("new build"))
	r.archive = tarball(t, binaryName, []byte("tampered"))
	env, _, dir := installEnv(t, serve(t, r))
	out, err := runDetached(t, env)
	if err == nil || !strings.Contains(out, "checksum") {
		t.Fatalf("install.sh = %v, want a checksum refusal:\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, binaryName)); !os.IsNotExist(err) {
		t.Errorf("a refused archive was installed (stat: %v)", err)
	}
}

// Asked at a terminal, the installer adds the directory to the shell's rc
// file - once: a second install finds the line and does not ask again.
func TestInstallScriptAddsTheDirectoryToPathWhenAskedAtATerminal(t *testing.T) {
	env, home, dir := installEnv(t, serve(t, release(t, []byte("new build"))))
	rc := filepath.Join(home, ".zshrc")
	line := `export PATH="` + dir + `:$PATH"`

	out := runAtTerminal(t, env, "y\n")
	if got, _ := os.ReadFile(rc); strings.Count(string(got), line) != 1 {
		t.Fatalf("~/.zshrc = %q after answering yes:\n%s", got, out)
	}
	out = runAtTerminal(t, env, "")
	if got, _ := os.ReadFile(rc); strings.Count(string(got), line) != 1 {
		t.Errorf("a second install added the line again: %q\n%s", got, out)
	}
	if strings.Contains(out, "[Y/n]") {
		t.Errorf("a second install asked again:\n%s", out)
	}
}

func runAtTerminal(t *testing.T, env []string, answer string) string {
	t.Helper()
	cmd := exec.Command("sh", installScript)
	cmd.Env = env
	ptmx, err := pty.Start(cmd)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = ptmx.Close() }()
	out := &lockedBuffer{}
	done := make(chan struct{})
	go func() { _, _ = io.Copy(out, ptmx); close(done) }()
	if answer != "" {
		deadline := time.Now().Add(scriptPrompt)
		for !strings.Contains(out.String(), "[Y/n]") && time.Now().Before(deadline) {
			time.Sleep(10 * time.Millisecond)
		}
		if _, err := ptmx.Write([]byte(answer)); err != nil {
			t.Fatal(err)
		}
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out.String())
	}
	_ = ptmx.Close()
	<-done
	return out.String()
}

// lockedBuffer is written by the pty copy and read by the test waiting on it.
type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// The binary is staged in the install directory itself, so the last step is a
// rename on one filesystem and never a copy over a binary somebody may be
// running. A logging mv first on PATH shows where every move starts from.
func TestInstallScriptStagesBesideTheInstallNotInTmp(t *testing.T) {
	env, _, dir := installEnv(t, serve(t, release(t, []byte("new build"))))
	shims, log := t.TempDir(), filepath.Join(t.TempDir(), "mv.log")
	shim := "#!/bin/sh\nprintf '%s\\n' \"$*\" >> \"$MV_LOG\"\nexec /bin/mv \"$@\"\n"
	if err := os.WriteFile(filepath.Join(shims, "mv"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, kv := range env {
		if strings.HasPrefix(kv, "PATH=") {
			env[i] = "PATH=" + shims + ":" + strings.TrimPrefix(kv, "PATH=")
		}
	}
	out, err := runDetached(t, append(env, "MV_LOG="+log))
	if err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	moves, err := os.ReadFile(log)
	if err != nil || len(moves) == 0 {
		t.Fatalf("no move was made: %v", err)
	}
	for _, m := range strings.Split(strings.TrimSpace(string(moves)), "\n") {
		if !strings.Contains(m, " "+dir+"/.wake-install") {
			t.Errorf("a move starts outside %s: %q", dir, m)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, ".wake-install*")); len(left) != 0 {
		t.Errorf("staging left behind: %v", left)
	}
}

// Each shell is pointed at the file it reads: a login bash on macOS reads
// ~/.bash_profile, and fish reads neither that nor a Bourne export line.
func TestInstallScriptNamesTheStartupFileEachShellReads(t *testing.T) {
	bashrc := ".bashrc"
	if runtime.GOOS == "darwin" {
		bashrc = ".bash_profile"
	}
	for shell, want := range map[string]string{"/bin/bash": bashrc, "/opt/homebrew/bin/fish": "fish_add_path"} {
		env, home, _ := installEnv(t, serve(t, release(t, []byte("new build"))))
		env = append(env, "SHELL="+shell)
		out, err := runDetached(t, env)
		if err != nil {
			t.Fatalf("%s: install.sh: %v\n%s", shell, err, out)
		}
		if !strings.Contains(out, want) {
			t.Errorf("%s: output does not name %q:\n%s", shell, want, out)
		}
		if _, err := os.Stat(filepath.Join(home, ".profile")); !os.IsNotExist(err) {
			t.Errorf("%s: install.sh wrote ~/.profile", shell)
		}
	}
}

// withClaude is the machine with a claude on its PATH that answers
// `claude auth status --json` with out and exits with status, and anything else
// with status 2 - a claude of any age that is not this one.
func withClaude(t *testing.T, env []string, out string, status int) []string {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n" +
		"[ \"$*\" = \"auth status --json\" ] || exit 2\n" +
		"cat <<'WAKE_FAKE_END'\n" + out + "\nWAKE_FAKE_END\n" +
		"exit " + string(rune('0'+status)) + "\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	return append(env, "PATH="+dir+":/usr/bin:/bin:/usr/sbin:/sbin") // the later PATH wins
}

// A claude that is installed and not signed in is the one a new user meets next:
// the installer says so, as it says a missing claude, because the first `wake`
// would otherwise open a room whose manager answers every message "Not logged
// in".
func TestInstallScriptSaysWhenClaudeIsInstalledButNotSignedIn(t *testing.T) {
	env, _, _ := installEnv(t, serve(t, release(t, []byte("new build"))))
	for name, out := range map[string]string{
		"pretty printed, as claude prints it": "{\n  \"loggedIn\": false,\n  \"authMethod\": \"none\"\n}",
		"compact":                             `{"loggedIn":false,"authMethod":"none"}`,
	} {
		got, err := runDetached(t, withClaude(t, env, out, 1))
		if err != nil {
			t.Fatalf("%s: install.sh: %v\n%s", name, err, got)
		}
		for _, want := range []string{"installed but not signed in", "claude auth login"} {
			if !strings.Contains(got, want) {
				t.Errorf("%s: output does not say %q:\n%s", name, want, got)
			}
		}
		if strings.Contains(got, "is not on your PATH yet") {
			t.Errorf("%s: it called an installed claude missing:\n%s", name, got)
		}
	}
}

// Anything but a claude that says it is signed out is silent: signed in by any
// method, one too old to know `auth`, and output that is not its answer. The
// installer never tells somebody to sign in on a guess.
func TestInstallScriptIsSilentAboutSignInUnlessClaudeSaysSignedOut(t *testing.T) {
	env, _, _ := installEnv(t, serve(t, release(t, []byte("new build"))))
	for name, c := range map[string]struct {
		out    string
		status int
	}{
		"signed in":          {`{"loggedIn": true, "authMethod": "claude.ai"}`, 0},
		"signed in by a key": {`{"loggedIn": true, "authMethod": "api_key"}`, 0},
		"too old for auth":   {"error: unknown command 'auth'", 1},
		"another object":     {`{"type": "system"}`, 0},
		"nothing":            {"", 0},
	} {
		got, err := runDetached(t, withClaude(t, env, c.out, c.status))
		if err != nil {
			t.Fatalf("%s: install.sh: %v\n%s", name, err, got)
		}
		if strings.Contains(got, "not signed in") || strings.Contains(got, "claude auth login") {
			t.Errorf("%s: it told somebody to sign in:\n%s", name, got)
		}
	}
	// And a machine with no claude says only that.
	got, err := runDetached(t, env)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "not signed in") {
		t.Errorf("a machine with no claude was told it is not signed in:\n%s", got)
	}
}

// Under `curl ... | sh` the script's own stdin is the pipe it is being read from,
// and a child that reads it would eat the rest of the script. claude is given
// none.
func TestInstallScriptGivesClaudeNoStdin(t *testing.T) {
	env, home, _ := installEnv(t, serve(t, release(t, []byte("new build"))))
	seen := filepath.Join(home, "claude-stdin")
	dir := t.TempDir()
	script := "#!/bin/sh\ncat > '" + seen + "'\necho '{\"loggedIn\": true}'\n"
	if err := os.WriteFile(filepath.Join(dir, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("sh", installScript)
	cmd.Env = append(env, "PATH="+dir+":/usr/bin:/bin:/usr/sbin:/sbin")
	cmd.Stdin = strings.NewReader("the rest of the script\n")
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("install.sh: %v\n%s", err, out)
	}
	if got, err := os.ReadFile(seen); err != nil || len(got) != 0 {
		t.Errorf("claude was handed stdin %q (read error %v), want none", got, err)
	}
}
