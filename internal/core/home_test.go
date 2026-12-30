package core

import (
	"os"
	"path/filepath"
	"testing"
)

// BUG-70: HOME=h is the working directory's h, spelled as Getwd spells it.
func TestHomeDirResolvesARelativeHome(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", "h")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if got, err := HomeDir(); err != nil || got != filepath.Join(wd, "h") {
		t.Errorf("HomeDir under HOME=h = %q (%v), want %q", got, err, filepath.Join(wd, "h"))
	}
}

// BUG-95: claude's config file is read through the same absolute home.
func TestConfigFileUnderARelativeHomeIsAbsolute(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", "h")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(wd, "h", ".claude.json")
	if got, err := ConfigFile(); err != nil || got != want {
		t.Errorf("ConfigFile() under HOME=h = %q (%v), want %q", got, err, want)
	}
}

// BUG-95: claude's directory is $CLAUDE_CONFIG_DIR when set, else .claude under
// the absolute home.
func TestClaudeConfigDirFollowsTheVariableElseTheHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", dir)
	if got, err := ClaudeConfigDir(); err != nil || got != dir {
		t.Errorf("ClaudeConfigDir() = %q (%v) under CLAUDE_CONFIG_DIR, want %q", got, err, dir)
	}

	home := t.TempDir()
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	t.Setenv("HOME", home)
	if got, err := ClaudeConfigDir(); err != nil || got != filepath.Join(home, ".claude") {
		t.Errorf("ClaudeConfigDir() = %q (%v) with no variable, want %q", got, err, filepath.Join(home, ".claude"))
	}
}

func TestClaudeConfigDirUnderARelativeHomeIsAbsolute(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("HOME", "h")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(wd, "h", ".claude")
	if got, err := ClaudeConfigDir(); err != nil || got != want {
		t.Errorf("ClaudeConfigDir() under HOME=h = %q (%v), want %q", got, err, want)
	}
}

func TestClaudesDirectoryAndConfigFileAreUnknownWithNoHomeAndNoVariable(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("CLAUDE_CONFIG_DIR", "")
	if got, err := ClaudeConfigDir(); err == nil {
		t.Errorf("ClaudeConfigDir() = %q with no home, want an error", got)
	}
	if got, err := ConfigFile(); err == nil {
		t.Errorf("ConfigFile() = %q with no home, want an error", got)
	}
}
