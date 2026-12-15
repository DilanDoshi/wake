//go:build unix

package mcp

// Two spellings of one directory. claude tells a model its cwd as the real path
// while the daemon's Dir keeps the spelling `wake` was started under (/tmp, a
// symlinked ~/code), so a model's first, natural guess was refused on a string
// comparison. The bound is the same - a directory the fleet is already in - and
// is decided on where the path resolves to; what the daemon is asked to start
// in is always the fleet's own spelling, never the model's string.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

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
		{ID: managerOnlyID, Name: "manager", Dir: dir, State: rpc.StateIdle},
	}}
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
// symlink to it.
func TestASymlinkToAFleetDirectoryIsAcceptedAndSpawnsInTheFleetsSpelling(t *testing.T) {
	real := realDir(t, "harbor")
	link := linkTo(t, real)
	acts := &actions{}

	call(t, fakeFleet{status: inDir(real), acts: acts}, "spawn_agent", map[string]any{dirArg: link})

	if len(acts.spawned) != 1 || acts.spawned[0].dir != real {
		t.Fatalf("spawned %v, want exactly one in %q, the fleet's spelling, not the symlink the model wrote", acts.spawned, real)
	}
}

// A chain of symlinks resolves like one.
func TestAChainOfSymlinksToAFleetDirectoryIsAccepted(t *testing.T) {
	real := realDir(t, "harbor")
	acts := &actions{}

	call(t, fakeFleet{status: inDir(real), acts: acts}, "spawn_agent", map[string]any{dirArg: linkTo(t, linkTo(t, real))})

	if len(acts.spawned) != 1 || acts.spawned[0].dir != real {
		t.Errorf("spawned %v, want one in %q", acts.spawned, real)
	}
}

// What reaches nothing new stays refused. A symlink inside an allowed directory
// that points OUT of the set resolves to somewhere the fleet is not; a
// subdirectory is another place; and neither is accepted for being near one.
func TestAPathThatResolvesOutsideTheFleetsDirectoriesIsRefused(t *testing.T) {
	allowed, outside := realDir(t, "allowed"), realDir(t, "outside")
	escape := filepath.Join(allowed, "escape")
	if err := os.Symlink(outside, escape); err != nil {
		t.Fatal(err)
	}
	sub := filepath.Join(allowed, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}

	for name, dir := range map[string]string{
		"a symlink out of an allowed directory": escape,
		"the place it points to":                outside,
		"a subdirectory of an allowed one":      sub,
	} {
		acts := &actions{}
		if _, err := callErr(t, fakeFleet{status: inDir(allowed), acts: acts}, "spawn_agent", map[string]any{dirArg: dir}); err == nil || len(acts.spawned) != 0 {
			t.Errorf("%s (%s) was accepted (err %v, spawned %v): resolving symlinks must not widen what a spawn reaches", name, dir, err, acts.spawned)
		}
	}
}

// A path that does not resolve is itself, compared as written. Two distinct
// directories that do not exist are two places - they must not both "resolve" to
// the same nothing.
func TestAPathThatDoesNotResolveIsComparedAsWritten(t *testing.T) {
	acts := &actions{}
	f := fakeFleet{status: inDir("/repo/api"), acts: acts}

	call(t, f, "spawn_agent", map[string]any{dirArg: "/repo/api"})
	if len(acts.spawned) != 1 {
		t.Fatalf("a fleet directory that does not exist on this machine was refused as written (spawned %v)", acts.spawned)
	}
	for _, other := range []string{"/repo/web", "/repo/api/../api"} {
		if _, err := callErr(t, f, "spawn_agent", map[string]any{dirArg: other}); err == nil || len(acts.spawned) != 1 {
			t.Errorf("%q was accepted (err %v, spawned %v): a path that does not resolve is only itself", other, err, acts.spawned)
		}
	}
}

// A relative path is never resolved, whatever this process's working directory
// holds: the daemon refuses one, and a link in a directory a model cannot see
// must not make one match.
func TestARelativePathIsNeverResolvedIntoTheFleet(t *testing.T) {
	real := realDir(t, "harbor")
	here := t.TempDir()
	if err := os.Symlink(real, filepath.Join(here, "link")); err != nil {
		t.Fatal(err)
	}
	t.Chdir(here)
	acts := &actions{}

	if _, err := callErr(t, fakeFleet{status: inDir(real), acts: acts}, "spawn_agent", map[string]any{dirArg: "link"}); err == nil || len(acts.spawned) != 0 {
		t.Errorf("a relative symlink was accepted (err %v, spawned %v)", err, acts.spawned)
	}
}
