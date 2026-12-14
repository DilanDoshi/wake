package main

import (
	"fmt"
	"os"
	"path/filepath"
)

// `claude auth status --json`, as the fake claude answers it. Signed in unless a
// test sets fakeSignedOutEnv, and then signed in once the marker file is in
// CLAUDE_CONFIG_DIR - the way a login elsewhere lands, with the config file
// rewritten beside it.
const (
	fakeSignedOutEnv   = "WAKE_E2E_FAKE_SIGNED_OUT"
	fakeSignedInMarker = "fake-signed-in"
)

// fakeAskedFile is where each answer is logged, once it has been printed, so a
// test can wait until the room has been told before it asserts on what the room
// drew - an absence is only an assertion once the answer was on its way.
const fakeAskedFile = "fake-auth-asked"

func fakeClaudeAuth() int {
	dir := os.Getenv("CLAUDE_CONFIG_DIR")
	signedIn := os.Getenv(fakeSignedOutEnv) == ""
	if _, err := os.Stat(filepath.Join(dir, fakeSignedInMarker)); err == nil {
		signedIn = true
	}
	status := 1
	if signedIn {
		status = 0
		fmt.Println(`{"loggedIn": true, "authMethod": "claude.ai"}`)
	} else {
		fmt.Println(`{"loggedIn": false, "authMethod": "none"}`)
	}
	if dir != "" {
		_ = os.WriteFile(filepath.Join(dir, fakeAskedFile), []byte("asked\n"), 0o600)
	}
	return status
}
