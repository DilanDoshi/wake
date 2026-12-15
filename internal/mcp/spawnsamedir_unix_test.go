//go:build unix

package mcp

// Two spellings of one directory. claude tells a model its cwd as the real path
// while the daemon's Dir keeps the spelling `wake` was started under (/tmp, a
// symlinked ~/code, a typed `cd` in the wrong case), so a model's first, natural
// guess was refused on a string comparison. The bound is the same - a directory
// the fleet is already in - and is decided on which directory a path names; what
// the daemon is asked to start in is always the fleet's own spelling, never the
// model's string.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// realDir is a directory with symlinks resolved, so a test never depends on the
// temp dir itself being one (macOS's is).
func realDir(t *testing.T, name string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return real
}

func linkTo(t *testing.T, target string) string {
	t.Helper()
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return link
}

func inDir(dir string) rpc.Status {
	return rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: managerOnlyID, Name: core.ManagerName, Dir: dir, State: rpc.StateIdle},
	}}
}

// spawnsIn is the one place the daemon is asked to start when dir is requested of
// a fleet in fleetDir, or "" when the request is refused.
func spawnsIn(t *testing.T, fleetDir, dir string) string {
	t.Helper()
	acts := &actions{}
	_, err := callErr(t, fakeFleet{status: inDir(fleetDir), acts: acts}, "spawn_agent", map[string]any{dirArg: dir})
	if err != nil || len(acts.spawned) != 1 {
		return ""
	}
	return acts.spawned[0].dir
}

// The fleet's spelling is the symlink and the model wrote the real path (the
// macOS /tmp case): accepted, and the daemon is asked to start in the fleet's.
func TestTheRealSpellingOfAFleetDirectoryThatIsASymlinkIsAccepted(t *testing.T) {
	real := realDir(t, "harbor")
	link := linkTo(t, real)
	acts := &actions{}

	got := call(t, fakeFleet{status: inDir(link), acts: acts}, "spawn_agent", map[string]any{dirArg: real})

	if len(acts.spawned) != 1 || acts.spawned[0].dir != link {
		t.Fatalf("spawned %v, want exactly one in the fleet's own spelling %q: the daemon must never be handed the model's string", acts.spawned, link)
	}
	if !strings.Contains(got, link) {
		t.Errorf("spawn_agent answered %q, want it to name %q, where the agent runs", got, link)
	}
}

// And the other way round: the fleet holds the real path, the model wrote a
// symlink to it. A chain of symlinks, a symlink in the middle of the path, a
// trailing slash and a `.` component are all the same directory.
func TestAnotherSpellingOfAFleetDirectoryIsAcceptedAndSpawnsInTheFleetsSpelling(t *testing.T) {
	real := realDir(t, "harbor")
	parent := filepath.Dir(real)
	sub := filepath.Join(real, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct{ fleet, asked string }{
		"a symlink to it":             {real, linkTo(t, real)},
		"a chain of symlinks":         {real, linkTo(t, linkTo(t, real))},
		"a symlink in the middle":     {sub, filepath.Join(linkTo(t, real), "sub")},
		"a trailing slash":            {real, real + "/"},
		"a dot component":             {real, parent + "/./" + filepath.Base(real)},
		"a dot-dot after a directory": {real, real + "/sub/.."},
	} {
		if got := spawnsIn(t, c.fleet, c.asked); got != c.fleet {
			t.Errorf("%s: asked for %q of a fleet in %q, the daemon was asked to start in %q, want the fleet's spelling", name, c.asked, c.fleet, got)
		}
	}
}

// Spellings the filesystem itself folds - case, and Unicode normalisation on
// APFS - name one directory too. A shell's typed `cd` keeps the case typed while
// claude reports the case on disk. Skipped where the filesystem tells them
// apart, which is how the test knows there is one directory to find.
func TestACaseOrNormalisationSpellingOfAFleetDirectoryIsAccepted(t *testing.T) {
	real := realDir(t, "Harbor-é")
	for name, other := range map[string]string{
		"case":          filepath.Join(filepath.Dir(real), strings.ToLower(filepath.Base(real))),
		"normalisation": filepath.Join(filepath.Dir(real), decomposed(filepath.Base(real))),
	} {
		if _, err := os.Stat(other); err != nil {
			t.Logf("%s: this filesystem tells %q from %q, nothing to match", name, other, real)
			continue
		}
		if got := spawnsIn(t, real, other); got != real {
			t.Errorf("%s: %q names the fleet's directory %q and the daemon was asked to start in %q", name, other, real, got)
		}
	}
}

// decomposed is s with its é taken apart (NFD); the standard library has no
// normaliser and the one letter the test uses is enough.
func decomposed(s string) string { return strings.ReplaceAll(s, "é", "e\u0301") }

// What reaches nothing new stays refused: a symlink inside an allowed directory
// that points OUT of the set, the place it points to, a subdirectory, the parent,
// a sibling, a `..` out of a link, and a directory that merely has the same name.
func TestAPathThatNamesAnotherDirectoryIsRefused(t *testing.T) {
	allowed, outside := realDir(t, "allowed"), realDir(t, "outside")
	escape := filepath.Join(allowed, "escape")
	if err := os.Symlink(outside, escape); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(allowed, "sub")
	sibling := filepath.Join(filepath.Dir(allowed), "sibling")
	namesake := filepath.Join(filepath.Dir(outside), "allowed")
	for _, d := range []string{sub, sibling, namesake} {
		if err := os.Mkdir(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	for name, dir := range map[string]string{
		"a symlink out of an allowed directory": escape,
		"the place it points to":                outside,
		"a subdirectory of an allowed one":      sub,
		"the parent of an allowed one":          filepath.Dir(allowed),
		"a sibling":                             sibling,
		"a namesake elsewhere":                  namesake,
		"a dot-dot out of a link":               linkTo(t, allowed) + "/..",
	} {
		if got := spawnsIn(t, allowed, dir); got != "" {
			t.Errorf("%s (%s) was accepted and the daemon was asked to start in %q: naming another directory must not widen what a spawn reaches", name, dir, got)
		}
	}
}

// A path that does not exist is itself, compared as written. Two distinct
// directories that do not exist are two places - they must not both match.
func TestAPathThatDoesNotExistIsComparedAsWritten(t *testing.T) {
	root := t.TempDir()
	api := filepath.Join(root, "missing", "api")
	web := filepath.Join(root, "missing", "web")
	acts := &actions{}
	f := fakeFleet{status: inDir(api), acts: acts}

	call(t, f, "spawn_agent", map[string]any{dirArg: api})
	if len(acts.spawned) != 1 {
		t.Fatalf("a fleet directory that does not exist on this machine was refused as written (spawned %v)", acts.spawned)
	}
	for _, other := range []string{t.TempDir(), web, api + "/", api + "/../api"} {
		if _, err := callErr(t, f, "spawn_agent", map[string]any{dirArg: other}); err == nil || len(acts.spawned) != 1 {
			t.Errorf("%q was accepted (err %v, spawned %v): a path that does not exist is only itself", other, err, acts.spawned)
		}
	}
}

// A relative path is never matched by what it names, whatever this process's
// working directory holds: the daemon refuses one, and a link in a directory a
// model cannot see must not make one match.
func TestARelativePathIsNeverMatchedIntoTheFleet(t *testing.T) {
	real := realDir(t, "harbor")
	here := t.TempDir()
	if err := os.Symlink(real, filepath.Join(here, "link")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(here)

	if got := spawnsIn(t, real, "link"); got != "" {
		t.Errorf("a relative symlink was accepted and the daemon was asked to start in %q", got)
	}
}
