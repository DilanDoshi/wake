package daemon

// A turn claude starts itself ends a broadcast's turn in the main chat's restore (BUG-118),
// and that marker must not move the rewind tip: nothing shows claude counts a task notification,
// an isMeta wakeup, a hand-back or a peer's message as a turn when it checks a rewind's last-seen message, and
// declaring a record it does not count is untried. A non-meta wakeup is the one it was seen to count.

import (
	"os"
	"strings"
	"testing"
)

func plantFixture(t *testing.T, id, name string) []string {
	t.Helper()
	raw, err := os.ReadFile("../../testdata/transcript/" + name + ".jsonl")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	plantTranscript(t, id, lines...)
	return lines
}

func TestARewindKeepsThePromptAsTheTipBehindATurnClaudeStartedItself(t *testing.T) {
	for _, tc := range []struct{ name, fixture, prompt string }{
		{"a task notification", "broadcast-then-task-notification", "d1000001-0000-4000-8000-000000000001"},
		{"an isMeta scheduled wakeup", "broadcast-then-scheduled-wakeup", "d2000001-0000-4000-8000-000000000001"},
		{"a peer's message", "broadcast-then-peer-message", "d3000001-0000-4000-8000-000000000001"},
		{"a subagent's hand-back", "broadcast-then-subagent-handback", "d4000001-0000-4000-8000-000000000001"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			plantFixture(t, idGamma, tc.fixture)
			targets, tip, err := RewindTargets(idGamma)
			if err != nil {
				t.Fatalf("RewindTargets: %v", err)
			}
			if len(targets) != 1 || targets[0].UUID != tc.prompt {
				t.Errorf("the picker offers %+v, want only the operator's own prompt %s: %s is no prompt", targets, tc.prompt, tc.name)
			}
			if tip != tc.prompt {
				t.Errorf("the tip is %q, want the prompt %s: %s is a turn claude is not known to count, and the room's restore ending a turn at it moves nothing here", tip, tc.prompt, tc.name)
			}
		})
	}
}

// The same wakeup written without isMeta (a loop's, 2.1.329) is a turn claude was seen to count.
func TestARewindDeclaresANonMetaWakeupAsTheTip(t *testing.T) {
	lines := plantFixture(t, idGamma, "broadcast-then-scheduled-wakeup")
	lines[2] = strings.Replace(lines[2], `"isMeta":true,`, ``, 1)
	plantTranscript(t, idGamma, lines...)
	targets, tip, err := RewindTargets(idGamma)
	if err != nil {
		t.Fatalf("RewindTargets: %v", err)
	}
	const wakeup = "d2000003-0000-4000-8000-000000000003"
	if len(targets) != 1 || tip != wakeup {
		t.Errorf("targets %+v, tip %q: want the one prompt and the wakeup %s as the tip", targets, tip, wakeup)
	}
}
