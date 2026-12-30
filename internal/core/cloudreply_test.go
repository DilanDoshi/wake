package core

import (
	"os"
	"reflect"
	"testing"
)

// A /list-agents reply from a session with Remote Control on lists the account's
// cloud sessions beside the machine's own: `[state]  ·  title  ·  cloud`, no id
// and no directory (claude 2.1.358, live). The names are made up.
const cloudListing = "Other Claude sessions (5):\n" +
	"  [busy]  ·  kit  ·  /tmp/harbor/kit  ·  started 4h ago\n" +
	"  [running]  ·  nora  ·  cloud\n" +
	"  [waiting on a human]  ·  luca  ·  cloud\n" +
	"  [idle]  ·  maya  ·  cloud\n" +
	"  [idle]  ·  (unnamed session)  ·  cloud\n" +
	"\n" +
	"(session names and directories not chosen by a human are withheld on this connection)"

func TestCloudRowsAreReadOutOfAListingBesideTheMachinesOwn(t *testing.T) {
	got, ok := CloudRowsFromListAgents(cloudListing)
	want := []CloudRow{
		{Name: "nora", State: CloudRunning},
		{Name: "luca", State: CloudWaiting},
		{Name: "maya", State: CloudIdle},
	}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("CloudRowsFromListAgents = (%+v, %v), want (%+v, true)", got, ok, want)
	}
}

func TestACloudRowInAStateThisBuildDoesNotKnowIsKeptWithNoState(t *testing.T) {
	got, ok := CloudRowsFromListAgents("Other Claude sessions (1):\n  [archived]  ·  nora  ·  cloud")
	want := []CloudRow{{Name: "nora"}}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("got (%+v, %v), want (%+v, true)", got, ok, want)
	}
}

func TestAListingWithNoCloudRowsIsReadAsNone(t *testing.T) {
	for name, text := range map[string]string{
		"machine rows only": "Other Claude sessions (1):\n  [idle]  ·  kit  ·  /tmp/harbor/kit  ·  started 4h ago",
		"nobody else":       "No subagents, teammates or other Claude sessions",
	} {
		got, ok := CloudRowsFromListAgents(text)
		if !ok || len(got) != 0 {
			t.Errorf("%s: got (%+v, %v), want no rows and ok", name, got, ok)
		}
	}
}

func TestAReplyThatIsNoListingIsNotRead(t *testing.T) {
	for name, text := range map[string]string{
		"empty":      "",
		"some prose": "I could not list anything.",
	} {
		if got, ok := CloudRowsFromListAgents(text); ok || got != nil {
			t.Errorf("%s: got (%+v, %v), want (nil, false)", name, got, ok)
		}
	}
}

const cloudStartOutput = "Created cloud session: nora\n" +
	"View: https://claude.ai/code/session_01AbCdEf23?from=cli&m=0\n" +
	"Resume with: claude --teleport session_01AbCdEf23\n"

func TestAStartPrintsTheSessionItMade(t *testing.T) {
	got, err := CloudStartFromOutput(cloudStartOutput)
	want := CloudStart{Name: "nora", ID: "session_01AbCdEf23", URL: "https://claude.ai/code/session_01AbCdEf23?from=cli&m=0"}
	if err != nil || got != want {
		t.Fatalf("CloudStartFromOutput = (%+v, %v), want (%+v, nil)", got, err, want)
	}
}

func TestAStartThatPrintedNoSessionIsRefusedWithWhatItSaid(t *testing.T) {
	for name, text := range map[string]string{
		"nothing":        "",
		"an error":       "Error: not signed in",
		"no id":          "Created cloud session: nora\nView: https://claude.ai/code/\n",
		"another host":   "Created cloud session: nora\nView: https://example.com/code/session_01AbCd\nResume with: claude --teleport session_01AbCd\n",
		"a mangled id":   "Created cloud session: nora\nView: https://claude.ai/code/x\nResume with: claude --teleport session_/../x\n",
		"views disagree": "Created cloud session: nora\nView: https://claude.ai/code/session_01Other\nResume with: claude --teleport session_01AbCd\n",
	} {
		if got, err := CloudStartFromOutput(text); err == nil {
			t.Errorf("%s: got %+v, want a refusal", name, got)
		}
	}
}

func TestACloudLinkOrIDNamesASession(t *testing.T) {
	for in, want := range map[string]string{
		"session_01AbCdEf23":                                     "session_01AbCdEf23",
		"  session_01AbCdEf23  ":                                 "session_01AbCdEf23",
		"https://claude.ai/code/session_01AbCdEf23":              "session_01AbCdEf23",
		"https://claude.ai/code/session_01AbCdEf23?from=cli&m=0": "session_01AbCdEf23",
		"claude --teleport session_01AbCdEf23":                   "session_01AbCdEf23",
	} {
		if got, ok := CloudIDFromLink(in); !ok || got != want {
			t.Errorf("CloudIDFromLink(%q) = (%q, %v), want (%q, true)", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "nora", "session_", "session_a/b", "https://example.com/code/session_01AbCd", "http://claude.ai/code/session_01AbCd", "session_01AbCd session_02"} {
		if got, ok := CloudIDFromLink(bad); ok {
			t.Errorf("CloudIDFromLink(%q) = %q, want a refusal", bad, got)
		}
	}
}

func TestTheRecordedCloudListingIsRead(t *testing.T) {
	results := recordedResults(t, "../../testdata/stream/list-agents-cloud.jsonl")
	if len(results) != 1 {
		t.Fatalf("the fixture carries %d results, want 1", len(results))
	}
	got, ok := CloudRowsFromListAgents(results[0])
	want := []CloudRow{
		{Name: "nora", State: CloudRunning},
		{Name: "luca", State: CloudWaiting},
		{Name: "maya", State: CloudIdle},
	}
	if !ok || !reflect.DeepEqual(got, want) {
		t.Fatalf("recorded listing = (%+v, %v), want (%+v, true)", got, ok, want)
	}
}

func TestTheRecordedStartOutputIsRead(t *testing.T) {
	raw, err := os.ReadFile("../../testdata/cloud/start-output.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, err := CloudStartFromOutput(string(raw))
	if err != nil || got.ID != "session_01AbCdEf23" || got.Name != "nora" {
		t.Fatalf("recorded start = (%+v, %v)", got, err)
	}
}
