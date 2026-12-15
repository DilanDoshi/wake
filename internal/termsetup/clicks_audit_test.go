package termsetup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGhosttyAuditWarnsOnlyOnTheSettingsThatRefuseClicks(t *testing.T) {
	for _, tc := range []struct {
		name    string
		config  string
		want    string // a word the one warning must carry; "" = none
		wantNum int
	}{
		{"empty", "", "", 0},
		{"shift capture never", "mouse-shift-capture = never\n", "mouse-shift-capture", 1},
		{"shift capture false", "mouse-shift-capture = false\n", "", 0},
		{"shift capture true", "mouse-shift-capture = true\n", "", 0},
		{"shift capture always", "mouse-shift-capture = always\n", "", 0},
		{"reporting off", "mouse-reporting = false\n", "mouse-reporting", 1},
		{"reporting on", "mouse-reporting = true\n", "", 0},
		{"no spaces around the equals", "mouse-shift-capture=never\n", "mouse-shift-capture", 1},
		{"a quoted value", "mouse-shift-capture = \"never\"\n", "mouse-shift-capture", 1},
		{"a commented line", "# mouse-shift-capture = never\n", "", 0},
		{"the last assignment wins, refusing", "mouse-shift-capture = false\nmouse-shift-capture = never\n", "mouse-shift-capture", 1},
		{"the last assignment wins, allowing", "mouse-shift-capture = never\nmouse-shift-capture = false\n", "", 0},
		{"reporting turned back on", "mouse-reporting = false\nmouse-reporting = true\n", "", 0},
		{"both refusing", "mouse-reporting = false\nmouse-shift-capture = never\n", "mouse-reporting", 2},
		{"a similar key is not the key", "mouse-shift-capture-x = never\nmouse-reporting-x = false\n", "", 0},
		{"a windows line ending", "mouse-reporting = false\r\n", "mouse-reporting", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := ghosttyClickWarnings([]byte(tc.config))
			if len(got) != tc.wantNum {
				t.Fatalf("warnings = %q, want %d", got, tc.wantNum)
			}
			if tc.want != "" && !strings.Contains(strings.Join(got, "\n"), tc.want) {
				t.Errorf("warnings %q do not name %q", got, tc.want)
			}
		})
	}
}

// A warning says what to do, not only what is wrong, since nothing here
// edits the user's line.
func TestAGhosttyWarningNamesTheFix(t *testing.T) {
	for _, config := range []string{"mouse-shift-capture = never\n", "mouse-reporting = false\n"} {
		w := strings.Join(ghosttyClickWarnings([]byte(config)), "\n")
		if !strings.Contains(w, "remove") && !strings.Contains(w, "Remove") {
			t.Errorf("the warning for %q does not say to remove or change the line: %s", config, w)
		}
	}
}

func TestClickWarningsReadsTheTerminalsOwnConfig(t *testing.T) {
	home := t.TempDir()
	path := InfoFor(Ghostty).ConfigPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("mouse-reporting = false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ClickWarnings(Ghostty, home)
	if err != nil || len(got) != 1 {
		t.Fatalf("ClickWarnings = %q, %v, want one warning", got, err)
	}
}

func TestClickWarningsIsQuietWithoutAConfigOrAnAudit(t *testing.T) {
	home := t.TempDir()
	for _, e := range every {
		got, err := ClickWarnings(e, home)
		if err != nil || len(got) != 0 {
			t.Errorf("%v with no config: %q, %v", e, got, err)
		}
	}
}

// The audit only reads. Whatever it finds, the config is byte-for-byte what it was.
func TestClickWarningsNeverWrites(t *testing.T) {
	home := t.TempDir()
	path := InfoFor(Ghostty).ConfigPath(home)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	const config = "mouse-shift-capture = never\n"
	if err := os.WriteFile(path, []byte(config), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ClickWarnings(Ghostty, home); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != config {
		t.Errorf("the audit changed the config: %q", got)
	}
	entries, _ := os.ReadDir(filepath.Dir(path))
	if len(entries) != 1 {
		t.Errorf("the audit left files beside the config: %v", entries)
	}
}
