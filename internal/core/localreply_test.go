package core

import (
	"bytes"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestIsModelReply(t *testing.T) {
	cases := map[string]bool{
		"Current model: Opus 5 (1M context) (effort: xhigh)\nUsage: /model <name>.": true,
		"Current model: Sonnet 5 (effort: medium)":                                  true,
		"  Current model: Fable 5 (effort: low)":                                    true,
		"Sure, the current model is opus":                                           false,
		"":                                                                          false,
	}
	for in, want := range cases {
		if got := IsModelReply(in); got != want {
			t.Errorf("IsModelReply(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestModelFromModelReply(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
		ok             bool
	}{
		// The recorded shape: a model name that itself carries a parenthesised
		// note, the effort clause, and a second usage line - all of which the
		// parse must strip off without eating the "(1M context)" the name owns.
		{"the recorded reply", "Current model: Opus 5 (1M context) (effort: xhigh)\nUsage: /model <name>.", "Opus 5 (1M context)", true},
		{"no note", "Current model: Sonnet 5 (effort: medium)", "Sonnet 5", true},
		{"leading space", "  Current model: Fable 5 (effort: low)", "Fable 5", true},
		{"not a model reply", "Sure, the current model is opus", "", false},
		// The live shape since 2.1.28x wraps the name in backticks, with the clause
		// or without it (bare-model-effort.jsonl, bare-model-no-effort.jsonl).
		{"the live reply", "Current model: `Opus 5.5 (1M context)` (effort: xhigh)\nUsage: /model <name>.", "Opus 5.5 (1M context)", true},
		{"the live reply, no effort", "Current model: `Opus 5.5 (default)`\nUsage: /model <name>.", "Opus 5.5 (default)", true},
		// Neither the backticks nor the clause: a line an agent wrote, not a probe's.
		{"a bare name with no clause", "Current model: is the phrase this agent chose to open with", "", false},
		{"an unterminated quote", "Current model: `Opus 5.5", "", false},
		{"a blank quoted name", "Current model: ` `", "", false},
		{"two quoted spans", "Current model: `a` and `b`", "", false},
		{"a quoted name, a level this build does not know", "Current model: `Opus 5.5` (effort: bogus)", "Opus 5.5", true},
		{"a bare name, a level this build does not know", "Current model: Opus 5.5 (effort: bogus)", "", false},
		{"the prefix and nothing else", "Current model:", "", false},
		{"empty", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := ModelFromModelReply(tc.in)
			if ok != tc.ok || got != tc.want {
				t.Errorf("ModelFromModelReply(%q) = (%q,%v), want (%q,%v)", tc.in, got, ok, tc.want, tc.ok)
			}
		})
	}
}

func TestEffortFromModelReply(t *testing.T) {
	lvl, ok := EffortFromModelReply("Current model: Opus 5 (1M context) (effort: xhigh)")
	if !ok || lvl != "xhigh" {
		t.Fatalf("got (%q,%v), want (\"xhigh\",true)", lvl, ok)
	}
	if _, ok := EffortFromModelReply("Current model: Opus 5"); ok {
		t.Error("a reply with no effort clause must not parse")
	}
	if _, ok := EffortFromModelReply("Current model: X (effort: bogus)"); ok {
		t.Error("an effort not in EffortCommands must not parse")
	}
}

// recordedResults is every result text a fixture carries, read through the
// decoder so the parse sees exactly what the daemon would.
func recordedResults(t *testing.T, path string) []string {
	t.Helper()
	var out []string
	for n, line := range fixtureLines(t, path) {
		evs, err := DecodeLine([]byte(line))
		if err != nil {
			t.Fatalf("%s line %d: %v", path, n, err)
		}
		for _, ev := range evs {
			if ev.Kind == KindTurnEnd {
				out = append(out, ev.Text)
			}
		}
	}
	return out
}

// The two recorded peers, in the order the listing printed them.
var recordedPeers = []Peer{
	{Name: "wf-beta", Dir: "/private/tmp/wake-rec/beta"},
	{Name: "wf-alpha", Dir: "/private/tmp/wake-rec/alpha"},
}

// renamedPeers is list-agents-bare-renamed.jsonl's: a spaced name never renamed,
// beside wf-alpha renamed to wf-delta after holding its name for a while.
var renamedPeers = []Peer{
	{Name: "wf beta", Dir: "/private/tmp/wake-rec/beta"},
	{Name: "wf-delta", Dir: "/private/tmp/wake-rec/alpha"},
}

// Every result the bare one-shot's recordings carry is read whole, the empty
// form and a renamed session's row included.
func TestEveryRecordedLocalReplyParses(t *testing.T) {
	for _, tc := range []struct {
		fixture string
		results [][]Peer
	}{
		{"../../testdata/stream/list-agents-bare.jsonl", [][]Peer{recordedPeers}},
		{"../../testdata/stream/list-agents-bare-empty.jsonl", [][]Peer{nil}},
		{"../../testdata/stream/list-agents-bare-renamed.jsonl", [][]Peer{renamedPeers}},
	} {
		results := recordedResults(t, tc.fixture)
		if len(results) != len(tc.results) {
			t.Fatalf("%s carries %d results, want %d", tc.fixture, len(results), len(tc.results))
		}
		for i, text := range results {
			peers, dropped, ok := PeersFromListAgents(text)
			if !ok || dropped != 0 || !reflect.DeepEqual(peers, tc.results[i]) {
				t.Errorf("%s result %d = (%+v, %d dropped, %v), want (%+v, 0 dropped, true)",
					tc.fixture, i, peers, dropped, ok, tc.results[i])
			}
		}
	}
}

// A session renamed after holding its name a while is listed with a column
// between its name and directory, `says it was <old> until <age> ago`. It is
// offered under its new name only: a name is never an alias.
func TestARenamedSessionIsListedUnderItsNewNameOnly(t *testing.T) {
	const dir = "/private/tmp/wake-rec/alpha"
	for name, row := range map[string]string{
		"the recorded row":            "  [idle]  ·  wf-delta  ·  says it was wf-alpha until 3s ago  ·  " + dir + "  ·  started 1m ago",
		"hours since":                 "  [busy]  ·  wf-delta  ·  says it was wf-alpha until 2h ago  ·  " + dir + "  ·  started 3d ago",
		"a former name holding until": "  [idle]  ·  wf-delta  ·  says it was wait until noon until 4m ago  ·  " + dir + "  ·  started 1h ago",
	} {
		t.Run(name, func(t *testing.T) {
			peers, dropped, ok := PeersFromListAgents("Other Claude sessions (1):\n" + row)
			want := []Peer{{Name: "wf-delta", Dir: dir}}
			if !ok || dropped != 0 || !reflect.DeepEqual(peers, want) {
				t.Errorf("PeersFromListAgents = (%+v, %d dropped, %v), want (%+v, 0 dropped, true)", peers, dropped, ok, want)
			}
		})
	}
}

// list-agents.jsonl is a live session's: its /rename reply is read as one, and
// its listings, opening with a self line the bare one-shot never prints, are
// refused whole.
func TestTheRecordedRenameParsesAndALiveListingIsRefused(t *testing.T) {
	results := recordedResults(t, "../../testdata/stream/list-agents.jsonl")
	if len(results) != 3 {
		t.Fatalf("list-agents.jsonl carries %d results, want a listing, the rename and a listing", len(results))
	}
	if got, ok := RenamedFromReply(results[1]); !ok || got != "wf-delta" {
		t.Errorf("RenamedFromReply(%q) = (%q, %v), want (\"wf-delta\", true)", results[1], got, ok)
	}
	for _, text := range results {
		if peers, _, ok := PeersFromListAgents(text); ok || peers != nil {
			t.Errorf("PeersFromListAgents(%q) = (%+v, %v), want (nil, false)", text, peers, ok)
		}
	}
}

const (
	betaRow  = "  [idle]  ·  wf-beta  ·  /private/tmp/wake-rec/beta  ·  started 19s ago"
	alphaRow = "  [idle]  ·  wf-alpha  ·  /private/tmp/wake-rec/alpha  ·  started 19s ago"
)

// others is the recorded Other-sessions section, both rows under its header.
const others = "Other Claude sessions (2):\n" + betaRow + "\n" + alphaRow

// Any other `<Title> (<n>):` section - the subagents and teammates Claude's
// docs name, which a bare one-shot has none of - is counted and skipped, as
// tolerance of CLI drift. Its rows are never parsed.
func TestOtherSectionsAreCountedAndSkipped(t *testing.T) {
	const subagents = "Subagents (1):\n  explorer (running, 2s)"
	for _, tc := range []struct {
		name, text string
		peers      []Peer
	}{
		{"a section before the peers", subagents + "\n\n" + others, recordedPeers},
		{"a section after the peers", others + "\n\n" + subagents, recordedPeers},
		{"sections back to back, ended by the next header", subagents +
			"\nTeammates (2):\n  a\n  b\n\n" + others, recordedPeers},
		{"a skipped section alone", subagents, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			peers, dropped, ok := PeersFromListAgents(tc.text)
			if !ok || dropped != 0 || !reflect.DeepEqual(peers, tc.peers) {
				t.Errorf("PeersFromListAgents = (%+v, %d dropped, %v), want (%+v, 0 dropped, true)", peers, dropped, ok, tc.peers)
			}
		})
	}
}

// A listing whose frame the parser was not shown is refused whole: no
// recognised header, a count that disagrees with the rows under it, or a line
// under it that does not open with a `[state]` column.
func TestAnUnrecognisedListingIsRefusedWhole(t *testing.T) {
	cases := map[string]string{
		"empty":                               "",
		"prose":                               "I can list the other sessions if you like.",
		"the model reply":                     "Current model: Opus 5 (effort: xhigh)",
		"the rename reply":                    "Session renamed to: wf-delta",
		"the count disagrees":                 "Other Claude sessions (3):\n" + betaRow + "\n" + alphaRow,
		"a count that is no number":           "Other Claude sessions (two):\n" + betaRow + "\n" + alphaRow,
		"a skipped section's count disagrees": "Subagents (2):\n  explorer\n\n" + others,
		"an unknown line after the sections":  others + "\n\nTip: message a session by its name.",
		"an unknown line inside a section":    "Other Claude sessions (2):\n" + betaRow + "\nand one more\n" + alphaRow,
		"a row under no header":               "Other Claude sessions (1):\n" + betaRow + "\n\n" + alphaRow,
		"rows parted from their header":       "Other Claude sessions (2):\n\n" + betaRow + "\n" + alphaRow,
		"a state unbracketed":                 "Other Claude sessions (1):\n  idle  ·  wf-beta  ·  /private/tmp/wake-rec/beta  ·  started 19s ago",
		"an empty state":                      "Other Claude sessions (1):\n  []  ·  wf-beta  ·  /private/tmp/wake-rec/beta  ·  started 19s ago",
		"the empty form with more before it":  others + "\n\nNo subagents, teammates or other Claude sessions.",
		"the empty form with more after it":   "No subagents, teammates or other Claude sessions.\n" + betaRow,
		"an indented line that is no row":     "Other Claude sessions (2):\n" + betaRow + "\n  and one more",
	}
	for name, text := range cases {
		t.Run(name, func(t *testing.T) {
			if peers, _, ok := PeersFromListAgents(text); ok || peers != nil {
				t.Errorf("PeersFromListAgents = (%+v, %v), want (nil, false)", peers, ok)
			}
		})
	}
}

// A row of a shape the parser was not shown, in a listing whose frame it was,
// is dropped and counted: the rows beside it are still offered, so the next
// column claude adds costs one session rather than the whole menu.
func TestAnUnrecognisedRowIsDroppedFromARecognisedListing(t *testing.T) {
	const dir = "  ·  /private/tmp/wake-rec/gamma  ·  started 19s ago"
	for name, row := range map[string]string{
		"a column missing":        "  [idle]  ·  wf-gamma  ·  started 19s ago",
		"a column more":           alphaRow + "  ·  remote",
		"a relative directory":    "  [idle]  ·  wf-gamma  ·  tmp/gamma  ·  started 19s ago",
		"a blank name":            "  [idle]  ·  " + dir,
		"an annotation not shown": "  [idle]  ·  wf-gamma  ·  says hello" + dir,
		"a renamed row with more": "  [idle]  ·  wf-gamma  ·  says it was wf-alpha until 3s ago" + dir + "  ·  remote",
		"a rename with no age":    "  [idle]  ·  wf-gamma  ·  says it was wf-alpha" + dir,
	} {
		t.Run(name, func(t *testing.T) {
			peers, dropped, ok := PeersFromListAgents("Other Claude sessions (2):\n" + betaRow + "\n" + row)
			want := []Peer{recordedPeers[0]}
			if !ok || dropped != 1 || !reflect.DeepEqual(peers, want) {
				t.Errorf("PeersFromListAgents = (%+v, %d dropped, %v), want (%+v, 1 dropped, true)", peers, dropped, ok, want)
			}
		})
	}
	peers, dropped, ok := PeersFromListAgents("Other Claude sessions (1):\n  [idle]  ·  wf-gamma  ·  started 19s ago")
	if !ok || dropped != 1 || peers != nil {
		t.Errorf("a listing of one unreadable row = (%+v, %d dropped, %v), want (nil, 1 dropped, true)", peers, dropped, ok)
	}
}

func TestRenamedFromReply(t *testing.T) {
	for _, tc := range []struct {
		name, in, want string
		ok             bool
	}{
		{"the recorded reply", "Session renamed to: wf-delta", "wf-delta", true},
		{"leading space", "  Session renamed to: wf-delta\n", "wf-delta", true},
		{"a second line", "Session renamed to: wf-delta\nnote", "wf-delta", true},
		{"no name", "Session renamed to: ", "", false},
		{"prose", "I renamed the session to wf-delta", "", false},
		{"empty", "", "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := RenamedFromReply(tc.in)
			if ok != tc.ok || got != tc.want {
				t.Errorf("RenamedFromReply(%q) = (%q,%v), want (%q,%v)", tc.in, got, ok, tc.want, tc.ok)
			}
		})
	}
}

// The live /model replies the probe reads (2.1.288): the name in backticks,
// with the effort clause when the session has a level and without it when not.
func TestTheRecordedLiveModelRepliesParse(t *testing.T) {
	for _, tc := range []struct {
		fixture, model, effort string
	}{
		{"../../testdata/stream/bare-model-effort.jsonl", "Opus 5.5 (default)", EffortXHigh},
		{"../../testdata/stream/bare-model-no-effort.jsonl", "Opus 5.5 (default)", ""},
	} {
		results := recordedResults(t, tc.fixture)
		if len(results) != 1 {
			t.Fatalf("%s carries %d results, want the one reply", tc.fixture, len(results))
		}
		if model, ok := ModelFromModelReply(results[0]); !ok || model != tc.model {
			t.Errorf("%s: ModelFromModelReply = (%q, %v), want (%q, true)", tc.fixture, model, ok, tc.model)
		}
		if effort, ok := EffortFromModelReply(results[0]); effort != tc.effort || ok != (tc.effort != "") {
			t.Errorf("%s: EffortFromModelReply = (%q, %v), want %q", tc.fixture, effort, ok, tc.effort)
		}
	}
}

// On disk a /model reply is a system/local_command record, which the transcript
// decoder drops whole, so a probe's reply - with the effort clause or without it
// - never restores as anybody's speech (model-reply-*.jsonl).
func TestARecordedModelReplyOnDiskRestoresAsNothing(t *testing.T) {
	for _, fixture := range []string{
		"../../testdata/transcript/model-reply-effort.jsonl",
		"../../testdata/transcript/model-reply-no-effort.jsonl",
	} {
		lines := fixtureLines(t, fixture)
		if !slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, modelReplyPrefix) }) {
			t.Fatalf("%s holds no /model reply, so this asserts nothing", fixture)
		}
		for n, line := range lines {
			evs, err := DecodeTranscriptLine([]byte(line))
			if err != nil {
				t.Fatalf("%s:%d: %v", fixture, n+1, err)
			}
			if strings.Contains(line, modelReplyPrefix) && len(evs) != 0 {
				t.Errorf("%s:%d restored the probe's reply as %d events: %+v", fixture, n+1, len(evs), evs)
			}
			for _, ev := range evs {
				if strings.Contains(ev.Text, modelReplyPrefix) {
					t.Errorf("%s:%d restored the probe's reply as %s: %q", fixture, n+1, ev.Kind, ev.Text)
				}
			}
		}
	}
}

// A built-in local command leaves three records: the invocation, a caveat and its
// output. Only the invocation is a turn claude counts - declared behind it, a
// rewind to an earlier prompt is refused (2.1.288 to 2.1.347) - and a skill's call
// and a block of array content are not it.
func TestIsLocalCommandRecord(t *testing.T) {
	for _, tc := range []struct {
		name string
		line string
		want bool
	}{
		{"the invocation", `{"type":"user","uuid":"a","message":{"role":"user","content":"<command-name>/model</command-name>\n  <command-message>model</command-message>\n  <command-args></command-args>"}}`, true},
		{"the invocation with arguments", `{"type":"user","uuid":"a","message":{"role":"user","content":"<command-name>/rename</command-name>\n<command-message>rename</command-message>\n<command-args>ops</command-args>"}}`, true},
		{"its caveat", `{"type":"user","isMeta":true,"uuid":"a","message":{"role":"user","content":"<local-command-caveat>Caveat: x</local-command-caveat>"}}`, false},
		{"its caveat from before it was marked meta", `{"type":"user","uuid":"a","message":{"role":"user","content":"<local-command-caveat>Caveat: x</local-command-caveat>"}}`, false},
		{"its output", `{"type":"system","subtype":"local_command","uuid":"a","content":"<local-command-stdout>x</local-command-stdout>"}`, false},
		{"a skill's call", `{"type":"user","uuid":"a","message":{"role":"user","content":"<command-message>loop</command-message>\n<command-name>/loop</command-name>"}}`, false},
		{"a meta invocation", `{"type":"user","isMeta":true,"uuid":"a","message":{"role":"user","content":"<command-name>/model</command-name><command-message>m</command-message><command-args></command-args>"}}`, false},
		{"the same tags in a block", `{"type":"user","uuid":"a","message":{"role":"user","content":[{"type":"text","text":"<command-name>/model</command-name><command-args></command-args>"}]}}`, false},
		{"typed text", `{"type":"user","uuid":"a","message":{"role":"user","content":"hello"}}`, false},
		{"an assistant record", `{"type":"assistant","uuid":"a","message":{"role":"assistant","content":"<command-name>/model</command-name><command-args></command-args>"}}`, false},
		{"not JSON", `<command-name>/model</command-name></command-args>`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := IsLocalCommandRecord([]byte(tc.line)); got != tc.want {
				t.Errorf("IsLocalCommandRecord = %v, want %v", got, tc.want)
			}
		})
	}
}

// The envelopes fixture is hand-written (the older shape: the command, then its
// meta caveat); the 2.1.347 skeleton is recorded (the caveat, the command, then the
// output as a system record).
func TestIsLocalCommandRecordOverTheFixtures(t *testing.T) {
	for _, tc := range []struct {
		file string
		want int // invocations found, whatever else the file holds
	}{
		{"local-command-envelopes", 1},
		{"rewind-hop-localcommand-2.1.347", 1},
		{"rewind-hop-localcommand-2.1.310", 1},
	} {
		t.Run(tc.file, func(t *testing.T) {
			found := 0
			for _, l := range readLines(t, "testdata/transcript/"+tc.file+".jsonl") {
				got := IsLocalCommandRecord(l)
				if got {
					found++
				}
				if got != bytes.Contains(l, []byte(`"content":"<command-name>`)) {
					t.Errorf("IsLocalCommandRecord = %v for %.100s", got, l)
				}
			}
			if found != tc.want {
				t.Errorf("found %d invocations, want %d", found, tc.want)
			}
		})
	}
}
