//go:build unix

package main

// BUG-121 on the real binary: a parked agent is resumed while a fork cut from it is running. The
// fork's command line names its parent's conversation after --resume for as long as it runs, and a
// fork only reads it, so the wake must not be refused for it (internal/daemon's resumeSafe).

import (
	"regexp"
	"testing"
)

// aliveLine reads one running session off `wake status`: its name, an idle state, then whatever the
// line says after it.
func aliveLine(name string) *regexp.Regexp {
	return regexp.MustCompile(`(?m)^\s*` + name + `\s+<> \S+\s+idle\b.*$`)
}

func TestAParkedParentIsResumedWhileItsForkRuns(t *testing.T) {
	withScriptedAgent(t, scriptClears)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv("WAKE_PROJECTS", t.TempDir())
	t.Setenv(fakeTranscriptEnv, "1")

	w := startWake(t, 160, 44, cmdNew, "alex")
	w.await("ready")
	w.send("/fork\r")
	w.await("forked from @alex")
	forkName := forkedFromLine.FindStringSubmatch(w.text())
	if forkName == nil {
		t.Fatalf("the fork's header names no parent:\n%s", w.dump())
	}
	w.send("/park @alex\r")
	w.await("@alex is parked")
	w.send("/resume alex\r")
	w.await("@alex has been resumed.")
	w.settle()

	status := startWake(t, 160, 44, cmdStatus)
	status.await("sessions running")
	if !aliveLine("alex").MatchString(status.text()) {
		t.Errorf("alex is not running after its wake:\n%s", status.dump())
	}
	if line := aliveLine(forkName[1]).FindString(status.text()); line == "" {
		t.Errorf("the fork @%s is not running after its parent's wake:\n%s", forkName[1], status.dump())
	}
}
