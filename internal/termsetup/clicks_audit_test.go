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
		{"reporting off, spelled f", "mouse-reporting = f\n", "mouse-reporting", 1},
		{"reporting off, spelled F", "mouse-reporting = F\n", "mouse-reporting", 1},
		{"reporting off, spelled 0", "mouse-reporting = 0\n", "mouse-reporting", 1},
		{"reporting on, spelled t", "mouse-reporting = t\n", "", 0},
		{"reporting on, spelled 1", "mouse-reporting = 1\n", "", 0},
		{"a bare key is true", "mouse-reporting\n", "", 0},
		{"an empty value resets to the default", "mouse-reporting = false\nmouse-reporting =\n", "", 0},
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

// ghosttyEnv is a scratch HOME and config home, as detection reads them.
func ghosttyEnv(t *testing.T) map[string]string {
	t.Helper()
	home := t.TempDir()
	return map[string]string{"HOME": home, "XDG_CONFIG_HOME": filepath.Join(home, ".config")}
}

func writeAt(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestClickWarningsReadsTheTerminalsOwnConfig(t *testing.T) {
	env := ghosttyEnv(t)
	writeAt(t, filepath.Join(env["XDG_CONFIG_HOME"], "ghostty", "config"), "mouse-reporting = false\n")
	got, err := ClickWarnings(Ghostty, env)
	if err != nil || len(got) != 1 {
		t.Fatalf("ClickWarnings = %q, %v, want one warning", got, err)
	}
}

// Ghostty loads config.ghostty and config under XDG, then - on macOS - the same two
// names under Application Support, and a later file overrides an earlier one
// (ghostty.org/docs/config). The audit reads them in that order, last wins.
func TestTheAuditReadsEveryFileGhosttyLoadsInItsOrder(t *testing.T) {
	appSupport := func(env map[string]string, name string) string {
		return filepath.Join(env["HOME"], "Library", "Application Support", "com.mitchellh.ghostty", name)
	}
	xdg := func(env map[string]string, name string) string {
		return filepath.Join(env["XDG_CONFIG_HOME"], "ghostty", name)
	}
	for _, tc := range []struct {
		name  string
		files func(env map[string]string) map[string]string
		want  int
	}{
		{"config.ghostty alone", func(e map[string]string) map[string]string {
			return map[string]string{xdg(e, "config.ghostty"): "mouse-reporting = false\n"}
		}, 1},
		{"Application Support alone", func(e map[string]string) map[string]string {
			return map[string]string{appSupport(e, "config"): "mouse-reporting = false\n"}
		}, 1},
		{"Application Support turns it back on", func(e map[string]string) map[string]string {
			return map[string]string{xdg(e, "config"): "mouse-reporting = false\n", appSupport(e, "config"): "mouse-reporting = true\n"}
		}, 0},
		{"Application Support turns it off", func(e map[string]string) map[string]string {
			return map[string]string{xdg(e, "config"): "mouse-reporting = true\n", appSupport(e, "config.ghostty"): "mouse-reporting = false\n"}
		}, 1},
		{"config after config.ghostty", func(e map[string]string) map[string]string {
			return map[string]string{xdg(e, "config.ghostty"): "mouse-reporting = false\n", xdg(e, "config"): "mouse-reporting = true\n"}
		}, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := ghosttyEnv(t)
			for path, content := range tc.files(env) {
				writeAt(t, path, content)
			}
			got, err := ClickWarnings(Ghostty, env)
			if err != nil || len(got) != tc.want {
				t.Errorf("ClickWarnings = %q, %v, want %d warnings", got, err, tc.want)
			}
		})
	}
}

func TestClickWarningsIsQuietWithoutAConfigOrAnAudit(t *testing.T) {
	env := ghosttyEnv(t)
	for _, e := range every {
		got, err := ClickWarnings(e, env)
		if err != nil || len(got) != 0 {
			t.Errorf("%v with no config: %q, %v", e, got, err)
		}
	}
}

// The audit only reads. Whatever it finds, the config is byte-for-byte what it was.
func TestClickWarningsNeverWrites(t *testing.T) {
	env := ghosttyEnv(t)
	path := filepath.Join(env["XDG_CONFIG_HOME"], "ghostty", "config")
	const config = "mouse-shift-capture = never\n"
	writeAt(t, path, config)
	if _, err := ClickWarnings(Ghostty, env); err != nil {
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
