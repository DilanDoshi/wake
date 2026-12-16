package daemon

// The tip a rewind declares is the newest turn claude counts. A built-in local
// command (/model, /rename, /effort, /context) leaves a user record that claude
// counts too: declared behind one, a rewind is refused as an "unseen later
// turn" (2.1.347, probed logged out at no cost, for each of those four), and
// Wake's own /model probe lands after the first turn of every agent.

import (
	"os"
	"strings"
	"testing"
)

const (
	probeCommandUUID = "9f87a6d6-a93c-4ace-ad8f-813edea35c39" // the /model probe's user record
	firstPromptUUID  = "702d44e1-47fb-42bb-b859-2056fe52ef68"
	thirdPromptUUID  = "982753d7-cde8-4a3c-bc18-ab4d7dad9ca7"
)

// recordedLines is a recorded transcript's lines, cut after the first one
// holding cutAfter (all of them for "").
func recordedLines(t *testing.T, name, cutAfter string) []string {
	t.Helper()
	data, err := os.ReadFile("../../testdata/transcript/" + name + ".jsonl")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	for i, l := range lines {
		if cutAfter != "" && strings.Contains(l, cutAfter) {
			return lines[:i+1]
		}
	}
	if cutAfter != "" {
		t.Fatalf("no line of %s holds %q", name, cutAfter)
	}
	return lines
}

func TestTheTipIsTheLocalCommandThatFollowsTheNewestPrompt(t *testing.T) {
	const fixture = "rewind-hop-localcommand-2.1.347"
	for name, tc := range map[string]struct {
		cutAfter string
		prompts  int
		tip      string
	}{
		// one, then the /model probe: no rewind has happened.
		"a probe after the only turn": {`"type":"system","subtype":"local_command"`, 1, probeCommandUUID},
		// one, probe, two, three, then a rewind to two with nothing sent since.
		"right after a rewind": {`"rewound":true`, 1, probeCommandUUID},
		// the probe is before the newest prompt, which is the tip.
		"a probe before the newest prompt": {`"text":"reply with the word three`, 3, thirdPromptUUID},
	} {
		t.Run(name, func(t *testing.T) {
			plantTranscript(t, idGamma, recordedLines(t, fixture, tc.cutAfter)...)
			targets, tip, err := RewindTargets(idGamma)
			if err != nil {
				t.Fatalf("RewindTargets: %v", err)
			}
			if len(targets) != tc.prompts {
				t.Errorf("%d prompts offered, want %d: %+v", len(targets), tc.prompts, targets)
			}
			if tip != tc.tip {
				t.Errorf("the tip is %s, want %s: claude counts a local command's record as its newest turn, and refuses a rewind that declares an earlier one", tip, tc.tip)
			}
		})
	}
}

// A local command on a branch a rewind dropped is not a turn claude counts.
func TestTheTipIgnoresALocalCommandOnTheBranchARewindDropped(t *testing.T) {
	const command = `<command-name>/model</command-name><command-message>model</command-message><command-args></command-args>`
	plantTranscript(t, idGamma,
		`{"type":"user","uuid":"u1","parentUuid":null,"isSidechain":false,"message":{"role":"user","content":[{"type":"text","text":"one"}]}}`,
		`{"type":"assistant","uuid":"a1","parentUuid":"u1","isSidechain":false,"message":{"role":"assistant","content":[{"type":"text","text":"answer"}]}}`,
		`{"type":"user","uuid":"u2","parentUuid":"a1","isSidechain":false,"message":{"role":"user","content":[{"type":"text","text":"two"}]}}`,
		`{"type":"user","uuid":"cmd","parentUuid":"u2","isSidechain":false,"message":{"role":"user","content":"`+command+`"}}`,
		`{"type":"last-prompt","lastPrompt":"x","leafUuid":"a1","explicit":true,"rewound":true,"cutUuid":"u2"}`,
	)
	targets, tip, err := RewindTargets(idGamma)
	if err != nil || len(targets) != 1 || tip != "u1" {
		t.Errorf("targets %+v, tip %q, err %v: want one target and the tip u1, the command having been rewound away", targets, tip, err)
	}
}
