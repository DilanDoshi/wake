//go:build unix && pgorecord

package main

// `make pgo`'s recording: the real binary, a scripted fleet (fakeagentpgo_test.go) and
// a session's mix of work - agents streaming, tool runs, a draft typed and cleared,
// main chat scrolled, conversations opened, typed in and closed - while the window
// and the daemon write the CPU profiles pgorecord_unix.go asks them for, which this
// merges into WAKE_PGO_OUT. WAKE_PGO_SECONDS is how long they are recorded for.
//
// Run through `make pgo`, which builds with the tag.

import (
	"bytes"
	"compress/gzip"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

const (
	pgoDefaultSeconds = 90
	pgoStreamers      = 4
	pgoToolers        = 2
	pgoIdlers         = 4
	pgoChecklister    = "tk01"
	// pgoReply is a sentence of the streamed answer: main chat showing it after the
	// run is the proof that the fleet worked and its answers reached the screen.
	pgoReply = "The retry path now backs off"
	// pgoWheelX and pgoWheelY are a cell inside main chat's pane.
	pgoWheelX, pgoWheelY = 70, 20
	pgoKeyEvery          = 35 * time.Millisecond
	// pgoBeat is what a key or a message gets to take effect; pgoWatch is how long a
	// working conversation is watched.
	pgoBeat  = 400 * time.Millisecond
	pgoWatch = 1500 * time.Millisecond
	// pgoFlushWithin is how long a stopped profile has to reach its file.
	pgoFlushWithin = 30 * time.Second
)

// pgoDaemonPID is the daemon this test's binary started: the one command line that
// is the built binary and `daemon`.
func pgoDaemonPID(t *testing.T, bin string) int {
	t.Helper()
	out, err := exec.Command("ps", "-Ao", "pid=,command=").Output()
	if err != nil {
		t.Fatalf("ps: %v", err)
	}
	for _, ln := range strings.Split(string(out), "\n") {
		f := strings.Fields(ln)
		if len(f) < 3 || f[1] != bin || f[2] != "daemon" {
			continue
		}
		pid, err := strconv.Atoi(f[0])
		if err != nil || pid <= 0 {
			t.Fatalf("ps named the daemon %q, which is no pid", f[0])
		}
		return pid
	}
	t.Fatalf("no daemon of %s found", bin)
	return 0
}

// pgoType types a draft a key at a time, as a hand does.
func pgoType(s *screen, words string) {
	for _, r := range words {
		s.send(string(r))
		time.Sleep(pgoKeyEvery)
	}
}

// pgoWheel scrolls main chat by n notches.
func pgoWheel(s *screen, up bool, n int) {
	button := 65
	if up {
		button = 64
	}
	for i := 0; i < n; i++ {
		s.send(fmt.Sprintf("\x1b[<%d;%d;%dM", button, pgoWheelX, pgoWheelY))
		time.Sleep(60 * time.Millisecond)
	}
}

// pgoFleet names the fleet: the agents that stream, the ones that run tools, and all of
// them with the checklist keeper and the idlers (a name's prefix is its part in fakeagentpgo_test.go).
func pgoFleet() (streamers, toolers, names []string) {
	for i := 1; i <= pgoStreamers; i++ {
		streamers = append(streamers, fmt.Sprintf("st%02d", i))
	}
	for i := 1; i <= pgoToolers; i++ {
		toolers = append(toolers, fmt.Sprintf("tl%02d", i))
	}
	names = slices.Concat(streamers, toolers, []string{pgoChecklister})
	for i := 1; i <= pgoIdlers; i++ {
		names = append(names, fmt.Sprintf("id%02d", i))
	}
	return streamers, toolers, names
}

// pgoSpawn starts each named agent from main chat and comes back to it.
func pgoSpawn(s *screen, names []string) {
	for _, name := range names {
		s.send("/new " + name + "\r")
		s.await("> @" + name)
		s.send("\x1b")
		s.settle()
		s.send("\x17") // ⌃W
		s.await("main chat")
		s.settle()
	}
}

// pgoConversation opens name's conversation through ⌃F, speaks in it, scrolls it, types
// a draft and clears it, and closes it.
func pgoConversation(s *screen, name string) {
	s.send("\x06") // ⌃F
	s.await("jump to agent")
	pgoType(s, name)
	time.Sleep(pgoBeat)
	s.send("\r")
	time.Sleep(pgoBeat)
	s.send("go\r")
	time.Sleep(pgoWatch)
	pgoType(s, "and the tests?")
	s.send("\x1b[5~") // PgUp
	time.Sleep(pgoBeat)
	s.send("\x1b[6~") // PgDn
	time.Sleep(pgoWatch)
	s.send("\x1b\x1b")
	time.Sleep(pgoBeat)
	s.send("\x17") // ⌃W
	time.Sleep(pgoBeat)
}

// pgoRound is one pass of the mix: messages out to the working agents, a draft typed
// and cleared with main chat scrolled, then two conversations through.
func pgoRound(s *screen, working []string, drafted string, opened []string) {
	for _, name := range working {
		s.send("@" + name + " go\r")
		time.Sleep(pgoBeat)
	}
	pgoType(s, "@"+drafted+" please summarise the retry path")
	pgoWheel(s, true, 6)
	pgoWheel(s, false, 6)
	s.send("\x1b\x1b")
	time.Sleep(pgoBeat)
	for _, name := range opened {
		pgoConversation(s, name)
	}
}

// pgoAwaitProfile waits for a stopped profile to reach its file: pprof writes nothing
// until the profile is stopped.
func pgoAwaitProfile(t *testing.T, path string) {
	t.Helper()
	for end := time.Now().Add(pgoFlushWithin); time.Now().Before(end); time.Sleep(100 * time.Millisecond) {
		if fi, err := os.Stat(path); err == nil && fi.Size() > 0 {
			return
		}
	}
	t.Fatalf("no profile at %s within %v of stopping it", path, pgoFlushWithin)
}

// pgoStop ends each process's profile and returns the files they land in, after a
// process that could not record has had its say.
func pgoStop(t *testing.T, dir string, pids []int) []string {
	t.Helper()
	for _, pid := range pids {
		if err := syscall.Kill(pid, syscall.SIGUSR2); err != nil {
			t.Fatalf("stop the profile of %d: %v", pid, err)
		}
	}
	var profiles []string
	for _, pid := range pids {
		path := filepath.Join(dir, pgoProfileFile(pid))
		pgoAwaitProfile(t, path)
		profiles = append(profiles, path)
	}
	if b, err := os.ReadFile(filepath.Join(dir, pgoErrorsFile)); err == nil {
		t.Fatalf("a process could not record its profile:\n%s", b)
	}
	return profiles
}

// pgoNamesWake is whether a gzipped profile holds a function of Wake's own: a window that
// drew nothing, or a binary that never ran, merges to a profile of the runtime alone.
func pgoNamesWake(gz []byte) bool {
	zr, err := gzip.NewReader(bytes.NewReader(gz))
	if err != nil {
		return false
	}
	raw, err := io.ReadAll(zr)
	return err == nil && bytes.Contains(raw, []byte("github.com/DilanDoshi/wake/"))
}

// pgoMerge writes the merged profile beside its destination and moves it into place,
// so a failed merge leaves the committed profile as it was.
func pgoMerge(t *testing.T, profiles []string, out string) {
	t.Helper()
	merged, err := exec.Command("go", append([]string{"tool", "pprof", "-proto"}, profiles...)...).Output()
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			t.Fatalf("merge the profiles: %v\n%s", err, ee.Stderr)
		}
		t.Fatalf("merge the profiles: %v", err)
	}
	if !pgoNamesWake(merged) {
		t.Fatalf("the merged profile names none of Wake's functions, so %s is left as it was", out)
	}
	if err := os.WriteFile(out+".new", merged, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(out+".new", out); err != nil {
		_ = os.Remove(out + ".new")
		t.Fatal(err)
	}
	t.Logf("wrote %s: %d bytes", out, len(merged))
}

func TestRecordPGOProfile(t *testing.T) {
	out := os.Getenv("WAKE_PGO_OUT")
	if out == "" {
		t.Skip("not a check: `make pgo` records a profile with it")
	}
	dir := t.TempDir()
	t.Setenv(pgoDirEnv, dir)
	span := pgoDefaultSeconds
	if v, err := strconv.Atoi(os.Getenv("WAKE_PGO_SECONDS")); err == nil && v > 0 {
		span = v
	}
	withScriptedAgent(t, scriptPGOMix)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 200, 50)
	s.await("ready")
	s.send("\x17") // ⌃W to main chat
	s.await("main chat")
	streamers, toolers, names := pgoFleet()
	pgoSpawn(s, names)

	pids := []int{s.cmd.Process.Pid, pgoDaemonPID(t, wakeBinary(t))}
	for _, pid := range pids {
		if err := syscall.Kill(pid, syscall.SIGUSR1); err != nil {
			t.Fatalf("start the profile of %d: %v", pid, err)
		}
	}
	drafted := streamers[len(streamers)-1]
	working := slices.Concat(streamers[:len(streamers)-1], toolers[:1], []string{pgoChecklister})
	for end := time.Now().Add(time.Duration(span) * time.Second); time.Now().Before(end); {
		pgoRound(s, working, drafted, []string{streamers[0], toolers[0]})
	}
	if !strings.Contains(s.text(), pgoReply) {
		t.Errorf("no streamed answer reached main chat, so the fleet did not do its work:\n%s", s.dump())
	}
	profiles := pgoStop(t, dir, pids)
	if t.Failed() {
		t.Fatal("not writing a profile of a run that went wrong")
	}
	pgoMerge(t, profiles, out)
}
