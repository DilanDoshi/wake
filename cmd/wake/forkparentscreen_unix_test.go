//go:build unix

package main

// BUG-119 on the real binary: a fork's header names its parent in a window that
// attached after the parent was /cleared, parked and woken onto its new
// conversation. The daemon holds the fork's ParentID as the id it was cut from
// and the wake files the parent under another, so the report must name the parent
// where it is now (internal/daemon's forkparent.go).

import (
	"regexp"
	"testing"
)

// forkedFromLine reads the fork's name off its header, `@kit  forked from @alex`.
var forkedFromLine = regexp.MustCompile(`@([A-Za-z][A-Za-z0-9-]*)\s+forked from @alex`)

// afterTheWake is alex forked, then /cleared, parked and woken in a first window, and the name
// its fork was given. The fork is cut first: it names the conversation it was cut from in its
// command line, and a parent whose conversation a live process names is not woken (resumeSafe),
// so the fork has to name the conversation alex leaves.
func afterTheWake(t *testing.T) (first *screen, fork string) {
	t.Helper()
	withScriptedAgent(t, scriptClears)
	t.Setenv("WAKE_SOCKET", tempSocket(t))
	t.Setenv("WAKE_PROJECTS", t.TempDir())
	t.Setenv(fakeTranscriptEnv, "1")

	first = startWake(t, 160, 44, cmdNew, "alex")
	first.await("ready")
	first.send("/fork\r")
	first.await("forked from @alex")
	m := forkedFromLine.FindStringSubmatch(first.text())
	if m == nil {
		t.Fatalf("the fork's header names no parent:\n%s", first.dump())
	}
	fork = m[1]
	first.send("\x06alex\r") // ⌃F, jump to alex
	first.send("/clear\r")
	first.await(clearedMarker)
	first.send("\x17") // ⌃W, the DM goes
	first.send("/park @alex\r")
	first.await("@alex is parked")
	first.send("/resume alex\r")
	first.await("@alex has been resumed.")
	first.settle()
	return first, fork
}

func TestAWindowAttachedAfterAWakeStillNamesTheForksParent(t *testing.T) {
	_, fork := afterTheWake(t)

	second := startWake(t, 160, 44, cmdAttach, fork)
	second.await("forked from @alex")
	t.Logf("SCREENSHOT a window attached after the wake:\n%s", second.dump())
}
