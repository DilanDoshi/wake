package ui

// The shapes a cloud verb's words may take, checked here before a socket is dialled
// (the daemon checks them again): `/new --cloud`, `/cloud` and `wake new --cloud` all read
// them, so a path, an environment id and a title are fenced once. Exported for cmd/wake's.

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	// maxCloudPath bounds a path that reaches an argv: rpc's own bound for a directory.
	maxCloudPath = 4096

	// maxCloudTask bounds a new session's task, which becomes one message.
	maxCloudTask = 8192

	// cloudNone clears a setting; cloudOff turns saving off.
	cloudNone = "none"
	cloudOff  = "off"
)

var (
	// cloudEnvShape is a cloud environment's id, spelled as the daemon's own fence spells it
	// (daemon/cloudspawn.go's cloudEnvironmentID): one bounded token, since it goes onto claude's
	// command line. The two are held together by a test that reads that file.
	cloudEnvShape = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)
)

// ValidCloudPath is a path as the daemon wants it: absolute (a leading ~ is this
// machine's home, as /new's directory takes it), one line, bounded.
func ValidCloudPath(what, typed string) (string, error) {
	if typed == homePrefix || strings.HasPrefix(typed, homePrefix+string(filepath.Separator)) {
		home, err := core.HomeDir()
		if err != nil {
			return "", fmt.Errorf("%s: %w", noHomeDir, err)
		}
		typed = home + strings.TrimPrefix(typed, homePrefix)
	}
	switch {
	case typed == "":
		return "", fmt.Errorf("%s needs a path", what)
	case strings.IndexFunc(typed, unicode.IsControl) >= 0:
		return "", fmt.Errorf("%s cannot hold a control character", what)
	case len(typed) > maxCloudPath:
		return "", fmt.Errorf("%s is at most %d characters, got %d", what, maxCloudPath, len(typed))
	case !filepath.IsAbs(typed):
		return "", fmt.Errorf("%s must be an absolute path, got %q", what, typed)
	}
	return typed, nil
}

// ValidCloudEnv is an environment id, or why not.
func ValidCloudEnv(typed string) error {
	if !cloudEnvShape.MatchString(typed) {
		return fmt.Errorf("%q is not an environment id: a letter or digit, then letters, digits, dash and underscore, at most 64 in all", typed)
	}
	return nil
}

// ValidCloudTask is the words a new session starts on, or why not.
func ValidCloudTask(typed string) error {
	switch {
	case typed == "":
		return errors.New("a task needs words")
	case strings.IndexFunc(typed, unicode.IsControl) >= 0:
		return errors.New("a task cannot hold a control character")
	case len(typed) > maxCloudTask:
		return fmt.Errorf("a task is at most %d characters, got %d", maxCloudTask, len(typed))
	}
	return nil
}

// maxCloudTitle bounds the title an attached session is found by.
const maxCloudTitle = 100

// ValidCloudTitle is the title an attached session is listed under: one token, no control
// character, at most maxCloudTitle runes. The cloud listing finds a session by its title.
func ValidCloudTitle(typed string) error {
	switch {
	case typed == "":
		return errors.New("a title needs a word")
	case strings.IndexFunc(typed, unicode.IsSpace) >= 0:
		return fmt.Errorf("a title is one word, got %q", typed)
	case strings.IndexFunc(typed, unicode.IsControl) >= 0:
		return errors.New("a title cannot hold a control character")
	case utf8.RuneCountInString(typed) > maxCloudTitle:
		return fmt.Errorf("a title is at most %d characters, got %d", maxCloudTitle, utf8.RuneCountInString(typed))
	}
	return nil
}
