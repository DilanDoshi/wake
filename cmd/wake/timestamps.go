package main

// The times on messages, from this side: the setting the machine keeps in
// ~/.wake/timestamps.json beside friends.json - on or off, and the zone the clock
// is read in - and how a choice made in a window is kept. The UI draws it and asks
// for a choice to be kept; see internal/ui/stampscmd.go.

import (
	"path/filepath"

	"github.com/DilanDoshi/wake/internal/daemon"
	"github.com/DilanDoshi/wake/internal/ui"
)

const (
	timestampsFile = "timestamps.json"
	// timestampsFileEnv keeps the setting somewhere else - a test, a demo take.
	timestampsFileEnv = "WAKE_TIMESTAMPS_FILE"
)

// keptTimestamps is the file's two fields. On is a pointer so a file that names
// only a zone leaves the times on, which is what a missing switch means.
type keptTimestamps struct {
	On   *bool  `json:"on,omitempty"`
	Zone string `json:"zone,omitempty"`
}

// timestampsFor is the setting a window opens with. Read once, here: a choice made
// in another window reaches this one at its next start.
func timestampsFor(env map[string]string) ui.Timestamps {
	path, err := timestampsPath(env)
	if err != nil {
		return ui.Timestamps{On: true, Save: func(bool, string) error { return err }}
	}
	on, zone := loadTimestamps(path)
	return ui.Timestamps{On: on, Zone: zone, Save: func(on bool, zone string) error { return keepTimestamps(path, on, zone) }}
}

func timestampsPath(env map[string]string) (string, error) {
	if p := env[timestampsFileEnv]; p != "" {
		return p, nil
	}
	root, err := daemon.StateRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, timestampsFile), nil
}

// loadTimestamps is the kept setting, or the default - on, in the machine's zone
// ("") - for no file or one that cannot be read, which the UI opens on.
func loadTimestamps(path string) (on bool, zone string) {
	var kept keptTimestamps
	if !readState(path, &kept) {
		return true, ""
	}
	return kept.On == nil || *kept.On, kept.Zone
}

func keepTimestamps(path string, on bool, zone string) error {
	return keepState(path, "the kept timestamps", keptTimestamps{On: &on, Zone: zone})
}
