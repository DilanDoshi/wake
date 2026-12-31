package daemon

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A frozen group nobody kills is worse than the leak the freeze closes (BUG-123), so the rule is held by shape: the
// grace's end registers its thaw, deferred, before its first freeze, so no way out of the function - a failed listing, an
// agent that ended on its own, an ending that did not land, a panic - skips it; and nothing else in the tree freezes a
// group, so no path is left whose thaw this test does not read.
func TestEveryFreezeIsPrecededByADeferredThaw(t *testing.T) {
	body := functionBody(t, "shutdownstop.go", "endAfterGrace")
	thawAt, freezeAt := -1, -1
	for i, stmt := range body.List {
		text := stmtText(t, stmt)
		if thawAt < 0 && strings.HasPrefix(text, "defer ") && strings.Contains(text, ".thaw()") {
			thawAt = i
		}
		if freezeAt < 0 && strings.Contains(text, ".freeze(") {
			freezeAt = i
		}
	}
	if n := strings.Count(stmtText(t, body), ".thaw()"); n != 1 {
		t.Errorf("endAfterGrace thaws %d times, want only the deferred one: a thaw written ahead of the kill's landing gives the "+
			"agent back the window the freeze closed", n)
	}
	switch {
	case thawAt < 0 || freezeAt < 0:
		t.Fatalf("endAfterGrace has no top-level `defer ….thaw()` (at %d) or `….freeze(…)` (at %d), so this test asserts "+
			"nothing: the freeze moved out of it, in which case this test has to follow it, or it is gone:\n%s",
			thawAt, freezeAt, stmtText(t, body))
	case thawAt > freezeAt:
		t.Errorf("endAfterGrace freezes at statement %d and registers its deferred thaw at %d: a way out between them leaves "+
			"an agent's group stopped for good", freezeAt, thawAt)
	}

	// The kill is core's, on its own goroutine, so the thaw (deferred, so after everything here) must follow a wait for
	// each ending that itself follows the kill: a thaw ahead of the kill's landing gives the agent back the window the
	// freeze closed. The race cannot be driven from a test, so the order is pinned by shape.
	killAt, waitAt := -1, -1
	for i, stmt := range body.List {
		text := stmtText(t, stmt)
		if killAt < 0 && strings.Contains(text, ".endForShutdown(") {
			killAt = i
		}
		if killAt >= 0 && i > killAt && waitAt < 0 && strings.Contains(text, "<-a.gone") {
			waitAt = i
		}
	}
	if killAt < 0 || waitAt < 0 {
		t.Errorf("endAfterGrace has no kill (%d) followed by a wait on the endings (%d): the deferred thaw would run as the "+
			"kill is still landing", killAt, waitAt)
	}

	freezers := map[string]bool{}
	for _, root := range []string{"..", "../../cmd"} {
		err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return err
			}
			src, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			for _, call := range []string{"core.FreezeGroup(", ".freeze("} {
				if strings.Contains(string(src), call) {
					freezers[filepath.ToSlash(path)+" "+call] = true
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("read the tree: %v", err)
		}
	}
	want := map[string]bool{"../daemon/shutdownstop.go core.FreezeGroup(": true, "../daemon/shutdownstop.go .freeze(": true}
	for call := range freezers {
		if !want[call] {
			t.Errorf("%s: a second place freezes a group, and nothing here shows it thaws on every way out", call)
		}
	}
	for call := range want {
		if !freezers[call] {
			t.Errorf("%s is no longer where the freeze is: this test reads the wrong place", call)
		}
	}
}
