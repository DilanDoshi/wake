package daemon

import (
	"os"
	"strings"
	"testing"
)

// /search looks in what somebody wrote. A compaction's summary and a local command's output
// are records claude wrote that nobody typed (BUG-117): searching their words finds nothing,
// while the agent's own reply in the same transcript is found.
func TestSearchDoesNotFindARecordClaudeWroteThatNobodyTyped(t *testing.T) {
	for path, words := range map[string]string{
		"../../testdata/transcript/compaction-summary.jsonl":   "continued from a previous",
		"../../testdata/transcript/local-command-stdout.jsonl": "reconnected to demo",
	} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		content := string(data)
		if ids, _ := scanFile(t, content, "working on it before", 100, nil); len(ids) != 1 {
			t.Fatalf("%s: searching the agent's reply found %v, want one hit, so this asserts nothing", path, ids)
		}
		if ids, _ := scanFile(t, content, words, 100, nil); len(ids) != 0 {
			t.Errorf("%s: searching %q found %s, want nothing", path, words, strings.Join(ids, ", "))
		}
	}
}
