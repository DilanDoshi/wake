package core

import (
	"io"
	"os"
	"path/filepath"
	"strconv"
	"testing"
)

// recordPID publishes pid at path whole or not at all: it is renamed into place,
// so a poller that finds the file never reads it between its create and its write.
func recordPID(path string, pid int) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, []byte(strconv.Itoa(pid)), 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// The pid replaces the file instead of being written into it: a descriptor
// opened on the old file still reads the old bytes, which os.WriteFile would not
// leave it (it truncates the file a poller may be reading).
func TestARecordedPIDReplacesTheFileInsteadOfWritingIntoIt(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pid")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	held, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = held.Close() })

	if err := recordPID(path, 4242); err != nil {
		t.Fatalf("record: %v", err)
	}

	if now, err := os.ReadFile(path); err != nil || string(now) != "4242" {
		t.Fatalf("the path holds %q (%v), want the pid", now, err)
	}
	if kept, err := io.ReadAll(held); err != nil || string(kept) != "old" {
		t.Errorf("a reader that had the file open read %q (%v), not the old bytes: the pid was written into the file, "+
			"so a poller could read it empty between the create and the write", kept, err)
	}
}
