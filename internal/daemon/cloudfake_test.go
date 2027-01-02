package daemon

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/google/uuid"
)

// fakeCloud is the cloudRunner a test puts in the daemon's place: what the cloud
// lists, what a copy-down holds and what was asked of it, with no claude and no
// network.
type fakeCloud struct {
	mu        sync.Mutex
	rows      []core.CloudRow
	rowsErr   error
	sent      []string
	sendErr   error
	started   []core.CloudStartConfig
	startErr  error
	nextID    string
	copies    [][]string // each copy-down's transcript lines, in order; the last repeats
	copied    int
	copyErr   error
	homeID    string
	closed    int
	copyDirs  []string
	copyRepos []string // the repository each copy-down was asked in
	needsRepo string   // the repository claude says the session is of
}

func installFakeCloud(t *testing.T) *fakeCloud {
	t.Helper()
	f := &fakeCloud{nextID: "session_01Fake"}
	old := newCloudRunner
	newCloudRunner = func(*server) cloudRunner { return f }
	oldPoll, oldRead, oldRetry := cloudPollEvery, cloudReadEvery, cloudRetryAfter
	cloudPollEvery, cloudReadEvery, cloudRetryAfter = 30*time.Millisecond, 30*time.Millisecond, 100*time.Millisecond
	t.Setenv(cloudSettingsFileEnv, filepath.Join(t.TempDir(), "cloud.json"))
	t.Cleanup(func() {
		newCloudRunner, cloudPollEvery, cloudReadEvery, cloudRetryAfter = old, oldPoll, oldRead, oldRetry
	})
	return f
}

func (f *fakeCloud) setRows(rows ...core.CloudRow) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rows, f.rowsErr = rows, nil
}

func (f *fakeCloud) Rows(context.Context) ([]core.CloudRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]core.CloudRow(nil), f.rows...), f.rowsErr
}

func (f *fakeCloud) Start(_ context.Context, dir string, cfg core.CloudStartConfig) (core.CloudStart, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.started = append(f.started, cfg)
	if f.startErr != nil {
		return core.CloudStart{}, f.startErr
	}
	return core.CloudStart{Name: cfg.Name, ID: f.nextID, URL: "https://claude.ai/code/" + f.nextID}, nil
}

func (f *fakeCloud) Send(_ context.Context, id, text string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.sendErr != nil {
		return f.sendErr
	}
	f.sent = append(f.sent, id+": "+text)
	return nil
}

func (f *fakeCloud) Copy(_ context.Context, _, repo, dst string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copyRepos = append(f.copyRepos, repo)
	if f.copyErr != nil {
		return "", f.copyErr
	}
	if len(f.copies) == 0 {
		return "", errors.New("nothing to copy")
	}
	i := min(f.copied, len(f.copies)-1)
	f.copied++
	if f.needsRepo != "" {
		repo = f.needsRepo
	}
	return repo, os.WriteFile(dst, []byte(strings.Join(f.copies[i], "\n")+"\n"), 0o600)
}

func (f *fakeCloud) CopyHome(_ context.Context, _, dir string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.copyDirs = append(f.copyDirs, dir)
	return f.homeID, f.copyErr
}

func (f *fakeCloud) Close() { f.mu.Lock(); f.closed++; f.mu.Unlock() }

func (f *fakeCloud) sentTexts() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.sent...)
}

// transcriptLines is a recorded copy-down's lines.
func transcriptLines(t *testing.T, name string) []string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "transcript", name))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
}

// assistantLine is one more record at the end of a copy: a new uuid and some words.
func cloudAssistantLine(words string) string {
	id := uuid.NewString()
	return `{"parentUuid":null,"isSidechain":false,"type":"assistant","uuid":"` + id + `","timestamp":"2026-12-30T01:00:00.000Z","message":{"role":"assistant","model":"claude-sonnet-5-5","content":[{"type":"text","text":"` + words + `"}]}}`
}
