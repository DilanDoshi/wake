package daemon

// BUG-95: $CLAUDE_CONFIG_DIR moves claude's whole directory, transcripts
// included (Claude Code's environment-variable docs: session history lives under
// $CLAUDE_CONFIG_DIR/projects), and a relative HOME is resolved against the
// working directory once, through core.HomeDir.

import (
	"os"
	"path/filepath"
	"testing"
)

// underConfigDir points claude's directory at a tree this test owns, with the
// suite's WAKE_PROJECTS override cleared, and returns its projects directory.
func underConfigDir(t *testing.T) string {
	t.Helper()
	config := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", config)
	t.Setenv("WAKE_PROJECTS", "")
	return filepath.Join(config, "projects")
}

func TestProjectsDirFollowsTheConfigDirClaudeIsToldOf(t *testing.T) {
	want := underConfigDir(t)
	if got := ProjectsDir(); got != want {
		t.Errorf("ProjectsDir() = %q under CLAUDE_CONFIG_DIR, want %q", got, want)
	}
}

func TestWakeProjectsStillBeatsTheConfigDir(t *testing.T) {
	underConfigDir(t)
	own := t.TempDir()
	t.Setenv("WAKE_PROJECTS", own)
	if got := ProjectsDir(); got != own {
		t.Errorf("ProjectsDir() = %q with WAKE_PROJECTS set, want %q", got, own)
	}
}

// A relative HOME is the working directory's, as core.HomeDir spells it, not
// whatever directory the next reader happens to stand in.
func TestProjectsDirUnderARelativeHomeIsAbsolute(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", "h")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("WAKE_PROJECTS", "")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(wd, "h", ".claude", "projects")
	if got := ProjectsDir(); got != want {
		t.Errorf("ProjectsDir() under HOME=h = %q, want %q", got, want)
	}
}

func TestAWokenPaneReadsItsTranscriptFromTheConfigDir(t *testing.T) {
	projects := underConfigDir(t)
	dir := filepath.Join(projects, "-Users-someone-repo")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	lines := userLine("run the tests") + "\n" + assistantLine("the tests pass") + "\n"
	if err := os.WriteFile(filepath.Join(dir, histID+".jsonl"), []byte(lines), 0o600); err != nil {
		t.Fatal(err)
	}

	events, err := History(histID)
	if err != nil || len(events) != 2 {
		t.Fatalf("History under CLAUDE_CONFIG_DIR = %d events, %v; want the 2 turns claude wrote there", len(events), err)
	}
}

func TestDiscoveryListsTheSessionsUnderTheConfigDir(t *testing.T) {
	projects := underConfigDir(t)
	real := t.TempDir()
	writeTranscript(t, projects, slugOf(real), idAlpha, real)

	sessions, err := Discoverable()
	if err != nil {
		t.Fatalf("Discoverable: %v", err)
	}
	found(t, sessions, idAlpha)
}

func TestAParkedSessionWhoseTranscriptIsUnderTheConfigDirIsOfferedBack(t *testing.T) {
	projects := underConfigDir(t)
	writeTranscript(t, projects, "-Users-someone-repo", idAlpha, "/tmp/repo")

	got := parkedStatuses([]parkedRecord{{ID: idAlpha, Name: "alex", Dir: "/tmp/repo"}}, newTranscriptIndex())
	if len(got) != 1 || got[0].ID != idAlpha {
		t.Fatalf("parkedStatuses = %+v, want %s: a ⌃Q'd fleet under CLAUDE_CONFIG_DIR must come back", got, idAlpha)
	}
}

func TestAnImportFindsItsSourceUnderTheConfigDir(t *testing.T) {
	projects := underConfigDir(t)
	real := t.TempDir()
	writeTranscript(t, projects, slugOf(real), idAlpha, real)

	if _, ok, err := discoverID(ProjectsDir(), idAlpha); err != nil || !ok {
		t.Fatalf("discoverID(ProjectsDir(), %s) = %v, %v; want the session claude wrote under CLAUDE_CONFIG_DIR", idAlpha, ok, err)
	}
}

// The workflows directory and the session registry already followed the
// variable; under a relative HOME they must read the home the rest reads.
func TestUserWorkflowDirUnderARelativeHomeIsAbsolute(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", "h")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(wd, "h", ".claude", "workflows")
	if got := userWorkflowDir(); got != want {
		t.Errorf("userWorkflowDir() under HOME=h = %q, want %q", got, want)
	}
}
