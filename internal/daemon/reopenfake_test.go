package daemon

// The fake agent a reopen is tested against: busy until interrupted, silent when
// resumed (a headless claude says nothing until its first line) and logging every
// turn it is sent to a file, so "nothing is sent to an idle agent" and "exactly
// one continue" are asked of the process itself. A probe through the agent would
// be a turn of its own, and its answer would end the very stop it is looking at.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// reopenScript selects fakeReopen in runFakeClaude's switch.
const reopenScript = "reopen"

// reopenLogEnv names the file fakeReopen appends one word per turn to.
const reopenLogEnv = "WAKE_FAKE_REOPEN_LOG"

// What a turn is logged as: any ordinary message, a "continue", and one that
// carries the reopen mark.
const (
	loggedTurn      = "turn"
	loggedContinue  = "continue"
	loggedReopening = "continue+reopened"
)

// fakeReopen answers fakeBusyPrompt with a turn it holds open until an
// interrupt, and says nothing at all when resumed. A control request is
// answered with a bare success and the daemon's `/model` probe is no turn.
func fakeReopen(sid string, resumed bool) int {
	if !resumed {
		emitText(sid, "ready")
		emitResult(sid)
	}
	busy := false
	for line := range stdinLines() {
		switch {
		case strings.Contains(line, `"subtype":"interrupt"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":{"still_queued":[]}}}`+"\n", controlRequestID(line))
			if busy {
				busy = false
				emitText(sid, "interrupted")
				emitResult(sid)
			}
		case strings.Contains(line, `"type":"control_request"`):
			fmt.Printf(`{"type":"control_response","response":{"subtype":"success","request_id":%q}}`+"\n", controlRequestID(line))
		case strings.Contains(line, `"text":"/model"`): // the daemon's probe, not a turn
			emitLocalReply(sid, "Set model to claude-opus-5")
		case strings.Contains(line, fakeBusyPrompt):
			logReopenTurn(loggedTurn)
			busy = true
			emitText(sid, "working")
		case strings.Contains(line, `"text":"continue"`):
			kind := loggedContinue
			if lineReopened(line) {
				kind = loggedReopening
			}
			logReopenTurn(kind)
			emitText(sid, "continuing")
			emitResult(sid)
		default:
			logReopenTurn(loggedTurn)
			emitText(sid, "echo: "+line)
			emitResult(sid)
		}
	}
	return 0
}

func logReopenTurn(kind string) {
	path := os.Getenv(reopenLogEnv)
	if path == "" {
		return
	}
	if f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600); err == nil {
		_, _ = f.WriteString(kind + "\n")
		_ = f.Close()
	}
}

// lineReopened reports whether a stdin line carries the reopen mark.
func lineReopened(line string) bool {
	var f struct {
		UUID string `json:"uuid"`
	}
	if json.Unmarshal([]byte(line), &f) != nil {
		return false
	}
	_, flags, ok := rpc.MessageOf(f.UUID)
	return ok && flags&rpc.MessageResumed != 0 && flags&rpc.MessageReopened != 0
}

// reopenLog points the fake at a fresh log and returns its path. Called again
// after the fleet was left, it leaves the second daemon's agents a log of their
// own, so what the first fleet was sent is not read as the second's.
func reopenLog(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "turns")
	t.Setenv(reopenLogEnv, path)
	return path
}

// turnsLogged is what the fakes were sent, in order.
func turnsLogged(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return slices.DeleteFunc(strings.Split(string(data), "\n"), func(s string) bool { return s == "" })
}

// bookedLeft is each record's mark in the park book a daemon left, by id.
func bookedLeft(t *testing.T, socket string) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, rec := range loadParkBook(parkBookPath(socket)) {
		out[rec.ID] = rec.Left
	}
	return out
}
