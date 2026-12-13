package daemon

import (
	"io"
	"os"
	"path/filepath"
	"testing"
)

// What a fake publishes for a test to poll replaces the file instead of writing
// into it, so no reader can find it between a create and a write. A descriptor
// opened on the old file still reads the old bytes if it was replaced, and the
// new ones if it was written into; os.WriteFile does the second.
func TestWhatAFakePublishesReplacesTheFileInsteadOfWritingIntoIt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		publish func(path string) error
	}{
		{"the fake daemon's pid", writeFakeDaemonPID},
		{"a tool's record", func(path string) error { writeToolRecord(path, "refused: use the other tool"); return nil }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "record")
			if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
				t.Fatal(err)
			}
			held, err := os.Open(path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { _ = held.Close() })

			if err := tc.publish(path); err != nil {
				t.Fatalf("publish: %v", err)
			}

			if now, err := os.ReadFile(path); err != nil || len(now) == 0 || string(now) == "old" {
				t.Fatalf("the path holds %q (%v) after publishing", now, err)
			}
			if kept, err := io.ReadAll(held); err != nil || string(kept) != "old" {
				t.Errorf("a reader that had the file open read %q (%v), not the old bytes: publishing wrote into the file, "+
					"so a poller could read it empty between the create and the write", kept, err)
			}
		})
	}
}
