package core

import (
	"os"
	"slices"
	"testing"
)

// claude-trust.json is what claude 2.1.353 wrote for a few folders in a scratch
// HOME: a folder accepted, its subfolder recorded false (yet never asked), a git
// repository's root, a folder opened through a link (recorded by its target) and
// a home folder, never persisted as accepted.
func TestTheFoldersClaudeAcceptedAreReadOffItsConfig(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/config/claude-trust.json")
	if err != nil {
		t.Fatal(err)
	}

	got := DecodeTrustedDirs(raw)
	slices.Sort(got)

	want := []string{"/tmp/scratch/linktarget", "/tmp/scratch/plain", "/tmp/scratch/repo"}
	if !slices.Equal(got, want) {
		t.Errorf("DecodeTrustedDirs = %v, want %v", got, want)
	}
}

// A config that says nothing, or is half written, accepts no folder.
func TestAConfigThatCannotBeReadAcceptsNoFolder(t *testing.T) {
	for _, raw := range []string{
		"", "{", `{}`, `{"projects":null}`, `{"projects":[]}`,
		`{"projects":{"relative/dir":{"hasTrustDialogAccepted":true}}}`,
		`{"projects":{"/x":{"hasTrustDialogAccepted":"yes"}}}`,
	} {
		if got := DecodeTrustedDirs([]byte(raw)); len(got) != 0 {
			t.Errorf("DecodeTrustedDirs(%q) = %v, want none", raw, got)
		}
	}
}

// The account is read off the same file and does not depend on projects.
func TestAProjectsKeyOfAnotherShapeDoesNotCostTheAccount(t *testing.T) {
	raw := []byte(`{"oauthAccount":{"accountUuid":"a"},"projects":{"/x":"odd"}}`)

	if _, ok := DecodeAccount(raw); !ok {
		t.Error("an unexpected projects entry cost the signed-in account")
	}
}
