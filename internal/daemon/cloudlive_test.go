//go:build live

package daemon

// The real thing: a cloud session started, listed, written to, copied down and
// brought home through the operator's own claude, on the operator's plan. Not a
// gate and not run by `make ci`: `make live`'s lane, and only with
// WAKE_LIVE_CLOUD_DIR naming a clean checkout of a GitHub repository.
//
// It starts ONE cloud session and prints its id: the run ends by asking nothing
// of it, so the session is archived by hand afterwards (a Claude app, or a helper
// cloud session) - it is left running on purpose, because Wake has no verb that
// stops one.

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

func TestLiveCloudRoundTrip(t *testing.T) {
	dir := os.Getenv("WAKE_LIVE_CLOUD_DIR")
	if dir == "" {
		t.Skip("WAKE_LIVE_CLOUD_DIR names no clean checkout of a GitHub repository")
	}
	s := newServer(filepath.Join(t.TempDir(), "s"))
	runner := newClaudeCloud(s)
	t.Cleanup(runner.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Minute)
	defer cancel()

	name := "wake-live-" + strings.ToLower(core.CloudHelperName[len(core.CloudHelperName)-5:]) + time.Now().Format("150405")
	start, err := runner.Start(ctx, dir, core.CloudStartConfig{
		Name:    name,
		Message: firstMessage("", "Reply with exactly the word ready and do nothing else: make no commit and open no pull request."),
	})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Logf("started cloud session %s (%s): ARCHIVE IT", start.ID, start.URL)

	var state core.CloudState
	for deadline := time.Now().Add(90 * time.Second); time.Now().Before(deadline); time.Sleep(3 * time.Second) {
		rows, err := runner.Rows(ctx)
		if err != nil {
			t.Fatalf("Rows: %v", err)
		}
		for _, r := range rows {
			if r.Name == name {
				state = r.State
			}
		}
		if state == core.CloudIdle {
			break
		}
	}
	if state != core.CloudIdle {
		t.Fatalf("the session never listed as idle: last state %q", state)
	}

	if err := runner.Send(ctx, start.ID, "Now reply with exactly the word done."); err != nil {
		t.Fatalf("Send: %v", err)
	}
	copyTo := filepath.Join(t.TempDir(), "copy.jsonl")
	for deadline := time.Now().Add(120 * time.Second); time.Now().Before(deadline); time.Sleep(6 * time.Second) {
		if err := runner.Copy(ctx, start.ID, copyTo); err != nil {
			t.Fatalf("Copy: %v", err)
		}
		raw, _ := os.ReadFile(copyTo)
		if strings.Contains(string(raw), "done") {
			return
		}
	}
	t.Fatal("the conversation never held the answer")
}
