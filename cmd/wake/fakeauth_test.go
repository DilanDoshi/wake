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

func fakeClaudeAuth() int {
	signedIn := os.Getenv(fakeSignedOutEnv) == ""
	if _, err := os.Stat(filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), fakeSignedInMarker)); err == nil {
		signedIn = true
	}
	if signedIn {
		fmt.Println(`{"loggedIn": true, "authMethod": "claude.ai"}`)
		return 0
	}
	fmt.Println(`{"loggedIn": false, "authMethod": "none"}`)
	return 1
}
