package main

import (
	"os"
	"path/filepath"
	"testing"
)

// The setting is kept across a restart, and anything that is not a kept setting -
// no file, a broken one - opens on the default: times on, in the machine's zone.
func TestAKeptTimestampSettingSurvivesARestartAndAnythingElseReadsAsTheDefault(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", timestampsFile)
	if on, zone := loadTimestamps(path); !on || zone != "" {
		t.Errorf("no file read as on=%v zone=%q, want on in the machine's zone", on, zone)
	}
	if err := keepTimestamps(path, false, "PT"); err != nil {
		t.Fatal(err)
	}
	if on, zone := loadTimestamps(path); on || zone != "PT" {
		t.Errorf("a kept off in PT read back as on=%v zone=%q", on, zone)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if perm := info.Mode().Perm(); perm != stateFilePerm {
		t.Errorf("the file is %v, want %v", perm, os.FileMode(stateFilePerm))
	}
	if err := os.WriteFile(path, []byte("{not json"), stateFilePerm); err != nil {
		t.Fatal(err)
	}
	if on, zone := loadTimestamps(path); !on || zone != "" {
		t.Errorf("a broken file read as on=%v zone=%q, want the default", on, zone)
	}
}

// A file with no switch in it - one somebody wrote by hand with only a zone -
// leaves the times on, which is the default a missing switch means.
func TestAKeptZoneWithNoSwitchLeavesTheTimesOn(t *testing.T) {
	path := filepath.Join(t.TempDir(), timestampsFile)
	if err := os.WriteFile(path, []byte(`{"zone":"ET"}`), stateFilePerm); err != nil {
		t.Fatal(err)
	}
	if on, zone := loadTimestamps(path); !on || zone != "ET" {
		t.Errorf("read as on=%v zone=%q, want on in ET", on, zone)
	}
}

// The file is the machine's, under ~/.wake, unless WAKE_TIMESTAMPS_FILE names
// another - which is how this suite and a film take keep off the owner's own.
func TestTheKeptTimestampsAreTheMachinesUnlessTheEnvironmentNamesAnother(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	if got, err := timestampsPath(map[string]string{}); err != nil || got != filepath.Join(home, ".wake", timestampsFile) {
		t.Errorf("with no override the setting is kept at %q (%v), want ~/.wake/%s", got, err, timestampsFile)
	}
	other := filepath.Join(t.TempDir(), "mine.json")
	if got, err := timestampsPath(map[string]string{timestampsFileEnv: other}); err != nil || got != other {
		t.Errorf("%s=%s kept it at %q (%v)", timestampsFileEnv, other, got, err)
	}
}

// A window opens on what the file keeps, and a choice it makes lands in the file.
func TestAWindowOpensOnTheKeptTimestampsAndKeepsItsChoice(t *testing.T) {
	path := filepath.Join(t.TempDir(), timestampsFile)
	if err := keepTimestamps(path, false, "CT"); err != nil {
		t.Fatal(err)
	}
	ts := timestampsFor(map[string]string{timestampsFileEnv: path})
	if ts.On || ts.Zone != "CT" || ts.Save == nil {
		t.Fatalf("the window opens with %+v, want off in CT and a way to keep a choice", ts)
	}
	if err := ts.Save(true, "ET"); err != nil {
		t.Fatal(err)
	}
	if on, zone := loadTimestamps(path); !on || zone != "ET" {
		t.Errorf("the choice kept on=%v zone=%q, want on in ET", on, zone)
	}
}

// With no way to find the machine's state directory the window still opens, on
// the default, and says nothing was kept when asked to keep.
func TestAWindowThatCannotFindTheStateDirectoryStillOpens(t *testing.T) {
	t.Setenv("HOME", "")
	ts := timestampsFor(map[string]string{})
	if !ts.On || ts.Zone != "" || ts.Save == nil {
		t.Fatalf("opens with %+v, want the default and a Save that reports", ts)
	}
	if err := ts.Save(false, "PT"); err == nil {
		t.Error("a Save with nowhere to keep it reported no error")
	}
}
