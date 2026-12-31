package ui

// A compaction's summary and a local command's output are records claude wrote
// that nobody typed (BUG-117). On disk neither carries Echoed, so a reopened
// conversation has to read the airlock's Generated mark to draw them as the
// transcript's and to leave them out of what ↑ recalls.

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

var generatedFixtures = []string{
	"../../testdata/transcript/compaction-summary.jsonl",
	"../../testdata/transcript/local-command-stdout.jsonl",
}

// A restored one is drawn as the live stream draws it - under the transcript's label,
// not as the operator's own `› you` block; the one turn the operator typed keeps its label.
func TestAGeneratedRecordIsDrawnAsTheTranscriptsNotAsYou(t *testing.T) {
	for _, path := range generatedFixtures {
		d := NewDM("s1", "alex").SetSize(80, 40)
		for _, ev := range transcriptEvents(t, path, "s1") {
			d = d.Append(ev)
		}
		out := visible(d, 80, 40)
		if got := strings.Count(out, userLabel); got != 1 {
			t.Errorf("%s: %d blocks are headed %q, want only the turn the operator typed:\n%s", path, got, userLabel, out)
		}
		if got := strings.Count(out, echoedLabel); got != 1 {
			t.Errorf("%s: %d blocks are headed %q, want the generated record's:\n%s", path, got, echoedLabel, out)
		}
	}
}

// ↑ walks what the operator typed: a generated record in it would be put in the draft, and
// ↵ would send it back to the model as something the operator said.
func TestAGeneratedRecordIsNotInThePromptHistory(t *testing.T) {
	for _, path := range generatedFixtures {
		got := promptsIn(transcriptEvents(t, path, "s1"))
		if len(got) != 1 || got[0] != "carry on" {
			t.Errorf("%s: the prompt history is %q, want only the turn the operator typed", path, got)
		}
	}
}

// The room's fold reads the same predicate: a generated record is never a line it draws.
func TestAGeneratedUserRecordIsNotTypedByHand(t *testing.T) {
	if typedByHand(core.Event{Kind: core.KindUserText, Text: "Compacted", Generated: true}) {
		t.Error("a generated record is typed by hand")
	}
}
