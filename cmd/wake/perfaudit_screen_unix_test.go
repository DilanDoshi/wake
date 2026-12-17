//go:build unix

package main

// The audit's real-binary measurement (docs/notes/perf-audit-2026-12.md): the window
// process of a fleet of scripted agents, CPU read off `ps` over a fixed span, in three
// states - nobody working, every agent mid-turn with nothing streaming, and the same
// with conversations open. The agents are the test binary's own fake claude, so no
// model runs; the scratch socket and HOME are the harness's.
//
// Skipped unless WAKE_AUDIT is set. The agent count is WAKE_AUDIT_AGENTS (default 36).
//
// Run: WAKE_AUDIT=1 go test ./cmd/wake -run TestAuditRealWindow -v -count=1 -timeout 30m

import (
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// auditSpan is how long each phase is read, WAKE_AUDIT_SPAN seconds (default 10).
var auditSpan = func() time.Duration {
	if v, err := strconv.Atoi(os.Getenv("WAKE_AUDIT_SPAN")); err == nil && v > 0 {
		return time.Duration(v) * time.Second
	}
	return 10 * time.Second
}()

// auditPS is the process's CPU seconds and RSS in MB, off ps.
func auditPS(t *testing.T, pid int) (cpu, rssMB float64) {
	t.Helper()
	out, err := exec.Command("ps", "-o", "time=,rss=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		t.Fatalf("ps %d: %v", pid, err)
	}
	f := strings.Fields(string(out))
	if len(f) != 2 {
		t.Fatalf("ps %d answered %q", pid, out)
	}
	for _, part := range strings.Split(f[0], ":") {
		v, err := strconv.ParseFloat(part, 64)
		if err != nil {
			t.Fatalf("ps time %q: %v", f[0], err)
		}
		cpu = cpu*60 + v
	}
	kb, _ := strconv.ParseFloat(f[1], 64)
	return cpu, kb / 1024
}

func auditLoadAverage() string {
	out, err := exec.Command("sysctl", "-n", "vm.loadavg").Output()
	if err != nil {
		return "?"
	}
	return strings.Trim(strings.TrimSpace(string(out)), "{} ")
}

func auditMeasure(t *testing.T, s *screen, phase string) {
	t.Helper()
	pid := s.cmd.Process.Pid
	cpu0, _ := auditPS(t, pid)
	start := time.Now()
	// Optionally a CPU profile of this scratch window (never an owner's process): the
	// window must have been built with cmd/wake/auditprofile_unix.go.
	profiling := os.Getenv("WAKE_AUDIT_CPUPROFILE") != ""
	if profiling {
		_ = syscall.Kill(pid, syscall.SIGUSR1)
	}
	time.Sleep(auditSpan)
	if profiling {
		_ = syscall.Kill(pid, syscall.SIGUSR2)
		time.Sleep(500 * time.Millisecond)
	}
	cpu1, rss := auditPS(t, pid)
	pct := 100 * (cpu1 - cpu0) / time.Since(start).Seconds()
	t.Logf("AUDIT phase=%-28s window cpu=%5.2f%% rss=%6.1fMB load=[%s]", phase, pct, rss, auditLoadAverage())
}

// auditSidebarRow is the row a name is drawn on in the sidebar's columns.
func auditSidebarRow(s *screen, name string) int {
	for y, ln := range s.lines() {
		r := []rune(ln)
		if len(r) > s.cols-30 && strings.Contains(string(r[s.cols-30:]), name) {
			return y
		}
	}
	return -1
}

func TestAuditRealWindow(t *testing.T) {
	if os.Getenv("WAKE_AUDIT") == "" {
		t.Skip("audit measurement: set WAKE_AUDIT=1")
	}
	agents := 36
	if v, err := strconv.Atoi(os.Getenv("WAKE_AUDIT_AGENTS")); err == nil && v > 0 {
		agents = v
	}
	withScriptedAgent(t, scriptInterruptible)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 220, 50)
	s.await("ready")
	s.send("\x17") // ⌃W to the room
	s.await("main chat")
	var names []string
	for i := 1; i < agents; i++ {
		name := fmt.Sprintf("w%02d", i)
		names = append(names, name)
		s.send("/new " + name + "\r")
		s.await("> @" + name)
		s.send("\x1b")
		s.settle()
		s.send("\x17")
		s.await("main chat")
		s.settle()
	}
	t.Logf("AUDIT spawned %d agents; the window is pid %d", agents, s.cmd.Process.Pid)

	auditMeasure(t, s, "idle")

	s.send("@all go\r")
	time.Sleep(5 * time.Second)
	for _, ln := range s.settle() {
		if strings.Contains(ln, "working") {
			t.Logf("AUDIT strip: %s", strings.TrimSpace(ln))
			break
		}
	}
	auditMeasure(t, s, "all working, main chat only")

	for _, name := range names[:2] {
		y := auditSidebarRow(s, name)
		if y < 0 {
			t.Fatalf("no sidebar row for %s.\n%s", name, s.dump())
		}
		s.click(s.cols-3, y)
		s.await("@" + name)
	}
	s.settle()
	auditMeasure(t, s, "all working, 2 conversations")
}
