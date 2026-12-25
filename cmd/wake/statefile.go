package main

// The machine's small state files under ~/.wake - friends.json, timestamps.json:
// one reader and one writer, so each file's own code is only what is in it.

import (
	"encoding/json"
	"os"
	"path/filepath"

	"github.com/DilanDoshi/wake/internal/daemon"
)

const (
	stateDirPerm  = 0o700
	stateFilePerm = 0o600
)

// readState decodes the JSON file at path into v, and says whether it could: no
// file, or one that does not parse, is false and the caller opens on its default.
func readState(path string, v any) bool {
	b, err := os.ReadFile(path)
	return err == nil && json.Unmarshal(b, v) == nil
}

// keepState writes v as JSON at path, whole or not at all: another window may be
// opening on it right now. what names the file for the error.
func keepState(path, what string, v any) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), stateDirPerm); err != nil {
		return err
	}
	return daemon.WriteFileAtomically(path, what, b, stateFilePerm)
}
