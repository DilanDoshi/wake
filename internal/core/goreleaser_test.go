package core

import (
	"path/filepath"
	"regexp"
	"testing"
)

// goreleaserFile builds the binaries a release publishes.
const goreleaserFile = ".goreleaser.yaml"

// trimpathFlag is a `flags:` list that carries -trimpath, which keeps the building
// machine's absolute paths (the releaser's home directory, GOROOT, the module cache and
// the profile named in -pgo=) out of the binary's symbol tables and build settings.
var trimpathFlag = regexp.MustCompile(`(?m)^[ \t]+flags:[ \t]*\n(?:[ \t]+- .*\n)*?[ \t]+- -trimpath[ \t]*$`)

// A release published without it carried 755 /Users/<name>/ strings (v0.1.23), and this
// repository is public. A build's flags are not in the file's schema for any other check
// to see, so the file is read for the one flag.
func TestReleaseBuildsUseTrimpath(t *testing.T) {
	body := readSource(t, filepath.Join(repoRoot, goreleaserFile))
	if !trimpathFlag.Match(body) {
		t.Errorf("%s has no `flags: - -trimpath` under builds: a published binary would name the "+
			"home directory of whoever ran `goreleaser release`", goreleaserFile)
	}
}

// The check above must be able to fail: each of these is a file it has to refuse.
func TestTheTrimpathCheckRefusesAFileWithout(t *testing.T) {
	for name, yaml := range map[string]string{
		"no flags":      "builds:\n  - id: wake\n    ldflags:\n      - -s -w\n",
		"another flag":  "builds:\n  - id: wake\n    flags:\n      - -race\n    ldflags:\n      - -s -w\n",
		"in a comment":  "builds:\n  - id: wake\n    # flags:\n    #   - -trimpath\n",
		"under ldflags": "builds:\n  - id: wake\n    ldflags:\n      - -trimpath\n",
		"a longer flag": "builds:\n  - id: wake\n    flags:\n      - -trimpath-not\n",
	} {
		if trimpathFlag.MatchString(yaml) {
			t.Errorf("%s: %q was accepted", name, yaml)
		}
	}
	for name, yaml := range map[string]string{
		"alone":      "builds:\n  - id: wake\n    flags:\n      - -trimpath\n    ldflags:\n      - -s -w\n",
		"beside one": "builds:\n  - id: wake\n    flags:\n      - -v\n      - -trimpath\n",
	} {
		if !trimpathFlag.MatchString(yaml) {
			t.Errorf("%s: %q was refused", name, yaml)
		}
	}
}
