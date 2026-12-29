package main

// The agent behind `make pgo`'s recording (pgorecord_unix_test.go): a working fleet's
// turns as the real binary meets them. The name picks the part - `st` streams a
// markdown answer a few characters at a time, `tl` reads, runs and edits through tool
// calls, `tk` keeps a checklist, anything else answers and idles.

import (
	"fmt"
	"strings"
	"time"
)

const scriptPGOMix = "pgomix"

// pgoPieceEvery is the pause between a streamed answer's pieces, and pgoPieceBytes how
// much each carries: a few tokens at the pace claude streams them.
const (
	pgoPieceEvery = 30 * time.Millisecond
	pgoPieceBytes = 12
)

// pgoAnswer is what a streamer says: a heading, prose, a list, a table and a code fence.
const pgoAnswer = "## What changed\n\n" +
	"The retry path now backs off before it asks again, and `Dial` gives up after three tries.\n\n" +
	"- the handler reads the deadline once\n- the daemon reports the cause, not the symptom\n- each test names the case it covers\n\n" +
	"| file | change |\n|---|---|\n| `internal/daemon/dial.go` | backoff added |\n| `internal/daemon/dial_test.go` | table of cases |\n\n" +
	"```go\nfunc Dial(ctx context.Context) (net.Conn, error) {\n\tfor try := 0; try < 3; try++ {\n" +
	"\t\tif c, err := dialOnce(ctx); err == nil {\n\t\t\treturn c, nil\n\t\t}\n\t\ttime.Sleep(backoff(try))\n\t}\n" +
	"\treturn nil, errGaveUp\n}\n```\n\n" +
	"Run `go test ./internal/daemon` to see it pass; the second case is the one that failed before.\n"

// pgoToolRun is one tool call and what it returned, in the order a real turn has them.
type pgoToolRun struct{ name, input, output string }

var pgoToolRuns = []pgoToolRun{
	{"Read", `{"file_path":"/tmp/harbor/dial.go"}`,
		"     1\tpackage harbor\n     2\t\n     3\tfunc Dial(ctx context.Context) (net.Conn, error) {\n     4\t\treturn dialOnce(ctx)\n     5\t}\n"},
	{"Bash", `{"command":"go test ./internal/daemon","description":"run the daemon tests"}`,
		"--- FAIL: TestDialRetries (0.01s)\n    dial_test.go:41: got 1 try, want 3\nFAIL\nFAIL\tharbor/internal/daemon\t0.412s\n"},
	{"Edit", `{"file_path":"/tmp/harbor/dial.go","old_string":"\treturn dialOnce(ctx)\n","new_string":"\tfor try := 0; try < 3; try++ {\n\t\tif c, err := dialOnce(ctx); err == nil {\n\t\t\treturn c, nil\n\t\t}\n\t}\n\treturn nil, errGaveUp\n"}`,
		"The file /tmp/harbor/dial.go has been updated."},
	{"Bash", `{"command":"go test ./internal/daemon","description":"run the daemon tests again"}`,
		"ok  \tharbor/internal/daemon\t0.388s\n"},
}

// sayDelta is one streamed piece of the open text block.
func sayDelta(sid, piece string) {
	fmt.Printf(`{"type":"stream_event","session_id":%q,"parent_tool_use_id":null,"event":{"type":"content_block_delta","index":0,`+
		`"delta":{"type":"text_delta","text":%q}}}`+"\n", sid, piece)
}

// sayToolResult answers the tool call id.
func sayToolResult(sid, id, output string) {
	fmt.Printf(`{"type":"user","session_id":%q,"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":%q,"content":%q}]}}`+"\n",
		sid, id, output)
}

func fakeAgentPGOMix(sid, name string) int {
	sayText(sid, "ready")
	sayResult(sid)
	turn := 0
	for line := range agentStdin() {
		if requestID, ok := interruptOf(line); ok {
			sayReceipt(requestID)
			continue
		}
		if _, ok := userTextOf(line); !ok {
			continue
		}
		turn++
		switch {
		case strings.HasPrefix(name, "st"):
			for rest := pgoAnswer; rest != ""; {
				n := min(pgoPieceBytes, len(rest))
				sayDelta(sid, rest[:n])
				rest = rest[n:]
				time.Sleep(pgoPieceEvery)
			}
			sayText(sid, pgoAnswer)
		case strings.HasPrefix(name, "tl"):
			sayText(sid, "Looking at the dial path first.")
			for i, run := range pgoToolRuns {
				id := fmt.Sprintf("toolu_pgo_%d_%d", turn, i)
				saySidebarToolUse(sid, id, run.name, run.input)
				time.Sleep(200 * time.Millisecond)
				sayToolResult(sid, id, run.output)
			}
			sayText(sid, "Fixed: `Dial` now retries three times and the tests pass.")
		case strings.HasPrefix(name, "tk"):
			sayTodos(sid)
			sayText(sid, "Working through the list.")
		default:
			sayText(sid, "heard")
		}
		sayResult(sid)
	}
	return 0
}
