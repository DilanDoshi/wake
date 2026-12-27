package core

import (
	"bytes"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// profileFile is the profile the Go toolchain applies to the wake binary (-pgo=auto).
const profileFile = "cmd/wake/default.pgo"

// A profile is a gzipped protobuf, which TestTheCorpusNamesNobodysHomeDirectory skips
// as not text. It names the functions of the recorded binary and the path it ran from,
// and this repository is public, so it is read here with the same rules.
func TestTheCommittedProfileNamesNobodysMachine(t *testing.T) {
	f, err := os.Open(filepath.Join(repoRoot, profileFile))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	zr, err := gzip.NewReader(f)
	if err != nil {
		t.Fatalf("%s is not a gzipped profile: %v", profileFile, err)
	}
	raw, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("reading %s: %v", profileFile, err)
	}
	// A floor and a name, for the failure a leak check cannot see: an empty or foreign
	// file has nothing to leak.
	if !bytes.Contains(raw, []byte("github.com/DilanDoshi/wake/")) {
		t.Fatalf("%s names none of Wake's functions, so it is not a profile of Wake", profileFile)
	}
	if name, where, found := firstRealHome(string(raw)); found {
		t.Errorf("%s names a real home directory (%s, owner %q): record it with `make pgo`, "+
			"which builds with -trimpath", profileFile, where, name)
	}
	if bytes.Contains(raw, []byte("/var/folders")) {
		t.Errorf("%s names this machine's temporary directory: record it with `make pgo`, "+
			"which points TMPDIR at /tmp", profileFile)
	}
}
