package testtmp

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// made makes a directory under root holding a file, so a removal has to take
// what is inside it too.
func made(t *testing.T, root, name string) string {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Join(dir, "inner"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "inner", "wake"), []byte("binary"), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func TestReapRemovesWhatADeadOwnerLeftAndKeepsWhatALiveOneHolds(t *testing.T) {
	root := t.TempDir()
	dead := made(t, root, dirName(Screen, 4242, 1))
	live := made(t, root, dirName(Socket, 4343, 7))
	removed, err := reap(root, func(pid int) bool { return pid == 4343 })
	if err != nil {
		t.Fatalf("reap: %v", err)
	}
	if !slices.Equal(removed, []string{dead}) {
		t.Errorf("removed %v, want only %v", removed, dead)
	}
	if exists(dead) {
		t.Error("a dead owner's directory is still there")
	}
	if !exists(live) {
		t.Error("a live owner's directory was removed: a parallel run lost its scratch space")
	}
}

// Every kind is read back, the hyphenated one included.
func TestReapReadsBackEveryKindNewMakes(t *testing.T) {
	root := t.TempDir()
	for _, kind := range kinds {
		dir := made(t, root, dirName(kind, 4242, 3))
		if removed, err := reap(root, func(int) bool { return false }); err != nil || !slices.Contains(removed, dir) {
			t.Errorf("%s: reap removed %v, %v, want it among them", kind, removed, err)
		}
	}
}

// Only a name New could have made is read as an owner's. The owner here is dead
// for every name, so what keeps each one is its shape alone, and the reaper
// never so much as asks the process table about one it does not own.
func TestReapLeavesWhatIsNotItsToTake(t *testing.T) {
	root := t.TempDir()
	var kept []string
	for _, name := range []string{
		"wakeh-4242",                   // no serial
		"wakeh-4242-",                  // an empty serial
		"wakeh-abc-1",                  // an owner that is no pid
		"wakeh-4242-1x",                // trailing words
		"wakeh-4242-1-2",               // a longer name
		"xwakeh-4242-1",                // not at the start
		"other-4242-1",                 // not a kind New makes
		"wake-4242-1",                  // a kind's start is not a kind
		"wakeh-0-1",                    // pid 0 is a process group, never an owner
		"wakeh-99999999999999999999-1", // past any pid
		"waket1542680717",              // what os.MkdirTemp made before: no owner is readable
		"wake-screen1198970312",        // likewise
		"wake-mcp-home-3261336168",     // likewise
		"go-build4242-1",
	} {
		kept = append(kept, made(t, root, name))
	}
	asked := false
	removed, err := reap(root, func(int) bool { asked = true; return false })
	if err != nil {
		t.Fatalf("reap: %v", err)
	}
	if len(removed) != 0 {
		t.Errorf("removed %v from names it does not own", removed)
	}
	if asked {
		t.Error("the process table was asked about a name that is no owner's")
	}
	for _, dir := range kept {
		if !exists(dir) {
			t.Errorf("%s was removed: its name is not one New makes", filepath.Base(dir))
		}
	}
}

// A file or a link wearing an owner's name is not a directory New made, and a
// link's target is somebody else's.
func TestReapTakesOnlyDirectories(t *testing.T) {
	root := t.TempDir()
	elsewhere := made(t, t.TempDir(), "target")
	file := filepath.Join(root, dirName(Home, 4242, 1))
	link := filepath.Join(root, dirName(Home, 4242, 2))
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(elsewhere, link); err != nil {
		t.Fatal(err)
	}
	removed, err := reap(root, func(int) bool { return false })
	if err != nil {
		t.Fatalf("reap: %v", err)
	}
	if len(removed) != 0 {
		t.Errorf("removed %v", removed)
	}
	for _, path := range []string{file, link, filepath.Join(elsewhere, "inner", "wake")} {
		if !exists(path) {
			t.Errorf("%s was removed", path)
		}
	}
}

func TestReapSaysWhenItCannotReadTheTempDir(t *testing.T) {
	removed, err := reap(filepath.Join(t.TempDir(), "missing"), func(int) bool { return false })
	if err == nil || len(removed) != 0 {
		t.Errorf("reap of a missing root = %v, %v, want an error and nothing removed", removed, err)
	}
}

// A name is no longer than os.MkdirTemp's was - the kind and up to ten digits -
// for a macOS pid and the first thousand directories of a kind, so a unix
// socket a test binds under one (limited to 103 bytes, and a scratch HOME holds
// a fleet's inside it) fits where it fitted.
func TestANameIsNoLongerThanTheRandomOneItReplaced(t *testing.T) {
	const macPidMax, mkdirTempDigits = 99999, 10
	for _, kind := range kinds {
		if name := dirName(kind, macPidMax, 999); len(name) > len(kind)+mkdirTempDigits {
			t.Errorf("%q is %d bytes, more than the %d os.MkdirTemp made", name, len(name), len(kind)+mkdirTempDigits)
		}
	}
}

func TestNewRefusesAKindTheReaperDoesNotKnow(t *testing.T) {
	t.Setenv("TMPDIR", t.TempDir())
	for _, kind := range []string{"", "other", "wake", Home + "-1", "../" + Home} {
		if dir, err := New(kind); err == nil {
			t.Errorf("New(%q) made %s: Reap would never take it back", kind, dir)
		}
	}
}

// A kind counts its own directories: the scratch HOMEs, the ones with a socket
// deep inside, keep short names however many socket directories the run made.
func TestEachKindCountsItsOwnDirectories(t *testing.T) {
	before := serials[Socket].Load()
	t.Setenv("TMPDIR", t.TempDir())
	for range 3 {
		if _, err := New(Home); err != nil {
			t.Fatalf("New: %v", err)
		}
	}
	if after := serials[Socket].Load(); after != before {
		t.Errorf("making three %s directories moved %s's count from %d to %d", Home, Socket, before, after)
	}
}
