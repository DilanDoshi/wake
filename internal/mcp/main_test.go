package mcp

// No test here reads the operator's own Claude config: spawn_agent reads it for
// a directory new to the fleet, so HOME is a scratch one for the whole package.

import (
	"errors"
	"fmt"
	"os"
	"testing"
)

func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "wake-mcp-home-")
	if err != nil {
		fmt.Fprintln(os.Stderr, "scratch HOME:", err)
		os.Exit(1)
	}
	if err := errors.Join(os.Setenv("HOME", home), os.Unsetenv("CLAUDE_CONFIG_DIR")); err != nil {
		fmt.Fprintln(os.Stderr, "scratch HOME:", err)
		os.Exit(1)
	}
	code := m.Run()
	_ = os.RemoveAll(home)
	os.Exit(code)
}
