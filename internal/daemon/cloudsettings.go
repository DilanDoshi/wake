package daemon

// The machine's cloud settings, in ~/.wake/cloud-settings.json: which file's text opens
// every cloud agent's first message, and where conversations are saved. Beside
// friends.json and timestamps.json, the machine's and not a fleet's, and read at
// each use because the file is small and a hand edit should count at once.
//
// The paths are the operator's own and stay on this machine: nothing here is
// ever sent anywhere but, for the instructions, to the cloud session as its first
// message - which is what they are for.

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	cloudSettingsName = "cloud-settings.json"
	// cloudSettingsFileEnv names another file, for tests and for a machine that keeps
	// its state elsewhere, as WAKE_TIMESTAMPS_FILE does.
	cloudSettingsFileEnv = "WAKE_CLOUD_FILE"
	// cloudInstructionsMax bounds the file whose text rides in a first message: a
	// brief is a few KB, and a limit keeps a wrong path from sending a book.
	cloudInstructionsMax = 64 << 10
)

// cloudSettings is the file's content.
type cloudSettings struct {
	Instructions string            `json:"instructions,omitempty"`
	Teams        map[string]string `json:"teams,omitempty"`
	SaveDir      string            `json:"save_dir,omitempty"`
}

// cloudSettingsFile is the file and what was last read of it, so a report that asks for the
// settings (every one does) reads the file again only when it has changed.
type cloudSettingsFile struct {
	path string
	mu   *sync.Mutex
	last *cloudSettingsRead
}

type cloudSettingsRead struct {
	at   time.Time
	size int64
	c    cloudSettings
	err  error
}

func newCloudSettingsFile(path string) cloudSettingsFile {
	return cloudSettingsFile{path: path, mu: &sync.Mutex{}, last: &cloudSettingsRead{}}
}

// cloudSettingsPath is where the settings live.
func cloudSettingsPath() string {
	if p := os.Getenv(cloudSettingsFileEnv); p != "" {
		return p
	}
	root, err := StateRoot()
	if err != nil {
		return ""
	}
	return filepath.Join(root, cloudSettingsName)
}

// load reads the settings; a missing file is none, and an unreadable one is none too, said
// once per change of the file.
func (f cloudSettingsFile) load() cloudSettings {
	c, _ := f.read()
	return c
}

// read is the settings and, for a file that exists and cannot be read, why.
func (f cloudSettingsFile) read() (cloudSettings, error) {
	var none cloudSettings
	if f.path == "" {
		return none, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	info, err := os.Stat(f.path)
	if err != nil {
		f.last.at, f.last.size = time.Time{}, 0
		return none, nil
	}
	if f.last.at.Equal(info.ModTime()) && f.last.size == info.Size() {
		return f.last.c, f.last.err
	}
	c, err := readCloudSettings(f.path)
	*f.last = cloudSettingsRead{at: info.ModTime(), size: info.Size(), c: c, err: err}
	if err != nil {
		logf("wake: cloud settings %s are unreadable and are ignored: %v", f.path, err)
	}
	return c, err
}

func readCloudSettings(path string) (cloudSettings, error) {
	var c cloudSettings
	data, err := os.ReadFile(path)
	if err != nil {
		return cloudSettings{}, err
	}
	if err := json.Unmarshal(data, &c); err != nil {
		return cloudSettings{}, err
	}
	return c, nil
}

// set changes one setting and writes the file. The fences are the same as the
// spawn's: an absolute path, one token without control characters.
func (f cloudSettingsFile) set(setting, team, value string) error {
	if f.path == "" {
		return errors.New("this machine has no home directory to keep cloud settings in")
	}
	value = strings.TrimSpace(value)
	if value != "" {
		if err := validCloudPath(value); err != nil {
			return err
		}
	}
	// A file that exists and cannot be read is never overwritten: it may be a hand edit with a typo.
	c, err := f.read()
	if err != nil {
		return fmt.Errorf("%s cannot be read (%v): fix or remove it, and the setting will be kept", f.path, err)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	switch setting {
	case rpc.CloudSettingInstructions:
		if team == "" {
			c.Instructions = value
			break
		}
		t, err := rpc.NormalizeTeam(team)
		if err != nil || t == "" {
			return fmt.Errorf("%q names no team", team)
		}
		c.Teams = withTeamFile(c.Teams, t, value)
	case rpc.CloudSettingSaveDir:
		c.SaveDir = value
	default:
		return fmt.Errorf("%q is no cloud setting", setting)
	}
	data, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return WriteFileAtomically(f.path, "cloud settings", data, cloudBookPerm)
}

// withTeamFile is the per-team map with one entry set, or removed for "".
func withTeamFile(teams map[string]string, team, path string) map[string]string {
	out := make(map[string]string, len(teams)+1)
	for k, v := range teams {
		out[k] = v
	}
	if path == "" {
		delete(out, team)
	} else {
		out[team] = path
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// validCloudPath is the shape of a path a setting or a spawn may name: absolute,
// bounded, and free of control characters, so it is one printable line.
func validCloudPath(p string) error {
	const most = 512
	switch {
	case !filepath.IsAbs(p):
		return fmt.Errorf("%q is not an absolute path", p)
	case len(p) > most:
		return fmt.Errorf("a path is at most %d bytes", most)
	case !utf8.ValidString(p) || strings.ContainsFunc(p, func(r rune) bool { return r < ' ' || r == 0x7f }):
		return errors.New("a path has no control characters")
	}
	return nil
}

// instructionsFor is the instructions file this agent's teams are given: the first
// of its teams that has one, else the default, or "".
func (c cloudSettings) instructionsFor(teams []string) string {
	for _, t := range teams {
		if p := c.Teams[t]; p != "" {
			return p
		}
	}
	return c.Instructions
}

// report is the settings as the report carries them, nil when there are none.
func (c cloudSettings) report() *rpc.CloudSettings {
	if c.Instructions == "" && len(c.Teams) == 0 && c.SaveDir == "" {
		return nil
	}
	return &rpc.CloudSettings{Instructions: c.Instructions, Teams: copyMap(c.Teams), SaveDir: c.SaveDir}
}

func copyMap(m map[string]string) map[string]string {
	if len(m) == 0 {
		return nil
	}
	out := make(map[string]string, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// readInstructions is the file's text, refused if it is missing, not text or past
// the bound: a start that cannot give its agent its rules must not start one.
func readInstructions(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", fmt.Errorf("the instructions file %s cannot be read: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, cloudInstructionsMax+1))
	switch {
	case err != nil:
		return "", fmt.Errorf("the instructions file %s cannot be read: %w", path, err)
	case len(data) > cloudInstructionsMax:
		return "", fmt.Errorf("the instructions file %s is over %d KB", path, cloudInstructionsMax>>10)
	case !utf8.Valid(data):
		return "", fmt.Errorf("the instructions file %s is not text", path)
	}
	return string(data), nil
}
