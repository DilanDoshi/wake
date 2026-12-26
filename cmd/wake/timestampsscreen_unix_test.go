//go:build unix

package main

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var (
	// turnStamp is your turn's head in a conversation, `› you · 2:14pm`.
	turnStamp = regexp.MustCompile(`› you · (\d{1,2}:\d\d[ap]m)`)
	// headStamp is an agent's head in main chat, `maya <> api · 2:14pm`.
	headStamp = regexp.MustCompile(`<> \S+ · (\d{1,2}:\d\d[ap]m)`)
)

// stampIn is the time a pattern's one capture group reads on a screen's rows.
func stampIn(rows []string, re *regexp.Regexp) (time.Time, bool) {
	for _, row := range rows {
		if m := re.FindStringSubmatch(row); m != nil {
			at, err := time.Parse("3:04pm", m[1])
			return at, err == nil
		}
	}
	return time.Time{}, false
}

// On a real screen: a message you send makes your turn's head in the
// conversation and the agent's head in main chat wear the time; /timestamps off
// takes them away and says so; /timestamps PT brings them back in Los Angeles,
// the same instant seven or eight hours behind UTC; and the machine keeps the
// last choice for the next window.
func TestTimesOnAHeadFollowTheCommandAndTheChoiceIsKept(t *testing.T) {
	withScriptedAgent(t, "")
	kept := filepath.Join(t.TempDir(), timestampsFile)
	if err := keepTimestamps(kept, true, "UTC"); err != nil {
		t.Fatal(err)
	}
	t.Setenv(timestampsFileEnv, kept)
	t.Setenv("WAKE_SOCKET", tempSocket(t))

	s := startWakeInAConversation(t, 160, 40)
	s.await("ready")
	s.send("hello\r")
	var utc, head time.Time
	s.awaitFrame("your turn and the agent's head wearing the time", func(rows []string) bool {
		var turn, agent bool
		utc, turn = stampIn(rows, turnStamp)
		head, agent = stampIn(rows, headStamp)
		return turn && agent
	})
	const day = 24 * time.Hour
	if gap := (head.Sub(utc)%day + day) % day; gap > time.Minute && day-gap > time.Minute { // across midnight 11:59pm and 12:00am are a minute apart
		t.Fatalf("main chat's head reads %s and the conversation's %s", head.Format("3:04pm"), utc.Format("3:04pm"))
	}

	s.send("/timestamps off\r")
	s.await("timestamps off")
	s.awaitFrame("no head wearing a time", func(rows []string) bool {
		screen := strings.Join(rows, "\n")
		return !turnStamp.MatchString(screen) && !headStamp.MatchString(screen)
	})

	s.send("/timestamps PT\r")
	s.await("timestamps on · PT")
	var pt time.Time
	s.awaitFrame("your turn wearing the time again", func(rows []string) bool {
		var ok bool
		pt, ok = stampIn(rows, turnStamp)
		return ok
	})
	behind := (utc.Sub(pt)%(24*time.Hour) + 24*time.Hour) % (24 * time.Hour)
	if behind != 7*time.Hour && behind != 8*time.Hour {
		t.Fatalf("PT reads %s for the instant UTC reads %s: %v behind, want 7 or 8 hours", pt.Format("3:04pm"), utc.Format("3:04pm"), behind)
	}

	deadline := time.Now().Add(testTimeout)
	for time.Now().Before(deadline) {
		if on, zone := loadTimestamps(kept); on && zone == "PT" {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	on, zone := loadTimestamps(kept)
	t.Fatalf("the machine kept on=%v zone=%q, want on in PT", on, zone)
}
