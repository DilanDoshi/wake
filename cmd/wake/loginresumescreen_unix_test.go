//go:build unix

package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// On a real screen, in main chat: a login to another account is not resumed until
// the new login reads, the line says "resuming" while the "continue" is on its way,
// the daemon's word and its real next try when the process was still on the old
// login, and "resumed" only once the agent has answered (the owner's 2026-12-21
// report: main chat had said "resumed" 75 s before anything worked).
func TestMainChatTellsALoginsResumeAsItGoes(t *testing.T) {
	withScriptedAgent(t, scriptLoginLag)
	t.Setenv(fakeSignedOutEnv, "1")
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	signInAs(t, dir, limitedAccount)

	s := startWakeInAConversation(t, 160, 40)
	s.await("ready")
	name := s.agentName()
	s.send("ship it\r")
	s.await("Wake resumes it")
	s.send("\x17") // ⌃W: main chat
	s.await("main chat")

	signInAs(t, dir, "acct-new") // the config names the new account; its login cannot be read yet
	time.Sleep(time.Second)
	if strings.Contains(s.text(), "↻") {
		t.Errorf("main chat told a resume before the new login read:\n%s", s.dump())
	}

	if err := os.WriteFile(filepath.Join(dir, fakeSignedInMarker), nil, 0o600); err != nil { // the login reads
		t.Fatal(err)
	}
	s.await("↻ resuming " + name + " after the usage limit…")
	s.await("↻ " + name + ": the new login isn't ready yet - trying again in 15s")
	if strings.Contains(s.text(), "resumed after") {
		t.Errorf("main chat said resumed over a login that was not ready:\n%s", s.dump())
	}
	s.await("↻ resuming " + name + " after the usage limit… ×2")
	s.await("↻ " + name + " resumed after the usage limit ×2")
	if n := strings.Count(s.text(), "after the usage limit"); n != 1 {
		t.Errorf("main chat drew %d resume lines for one agent, want one:\n%s", n, s.dump())
	}
}
