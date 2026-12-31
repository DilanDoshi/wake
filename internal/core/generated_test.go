package core

import (
	"strings"
	"testing"
)

// A compaction's summary and a local command's output are user records claude
// wrote that nobody typed (BUG-103). The airlock marks them, so a view that reads
// a user turn as the operator's can leave them out.

const (
	compactionSummaryFixture = "../../testdata/transcript/compaction-summary.jsonl"
	localCommandOutFixture   = "../../testdata/transcript/local-command-stdout.jsonl"
)

// generatedTexts is the text of every event a transcript fixture marks Generated,
// and how many events it decoded in all.
func generatedTexts(t *testing.T, path string) (texts []string, total int) {
	t.Helper()
	for i, line := range fixtureLines(t, path) {
		evs, err := DecodeTranscriptLine([]byte(line))
		if err != nil {
			t.Fatalf("%s:%d: %v", path, i+1, err)
		}
		for _, ev := range evs {
			total++
			if ev.Generated {
				texts = append(texts, ev.Text)
			}
		}
	}
	return texts, total
}

func TestACompactionSummaryRecordIsGenerated(t *testing.T) {
	got, total := generatedTexts(t, compactionSummaryFixture)
	if len(got) != 1 || !strings.HasPrefix(got[0], "This session is being continued") {
		t.Fatalf("%s: Generated events = %q, want only the summary", compactionSummaryFixture, got)
	}
	if total != 4 {
		t.Errorf("%s decoded %d events, want 4 (the turn, the reply, the summary, the reply)", compactionSummaryFixture, total)
	}
}

func TestALocalCommandsOutputRecordIsGenerated(t *testing.T) {
	got, total := generatedTexts(t, localCommandOutFixture)
	if len(got) != 1 || got[0] != "Reconnected to demo." {
		t.Fatalf("%s: Generated events = %q, want only the command's output, unwrapped", localCommandOutFixture, got)
	}
	// The caveat and the invocation are plumbing core already drops.
	if total != 4 {
		t.Errorf("%s decoded %d events, want 4 (the turn, the reply, the output, the reply)", localCommandOutFixture, total)
	}
}

// The stream carries the same envelope (compaction.jsonl:36) and reads it alike.
func TestALocalCommandsOutputFrameOnTheStreamIsGenerated(t *testing.T) {
	line, n := findFixtureLine(t, "compaction.jsonl", `<local-command-stdout>Compacted `)
	if ev := onlyEvent(t, line, n); !ev.Generated {
		t.Errorf("compaction.jsonl:%d is a local command's output and is not Generated", n)
	}
}

// Anyone can type these words, so only claude's own record carries the mark: the
// summary's flag on a user record, the envelope as the whole of a string.
func TestWhatIsTypedIsNeverGenerated(t *testing.T) {
	for name, line := range map[string]string{
		"a typed turn quoting the summary": `{"type":"user","message":{"role":"user","content":"This session is being continued from a previous conversation that ran out of context."}}`,
		"an envelope inside a typed turn":  `{"type":"user","message":{"role":"user","content":"look: <local-command-stdout>Compacted </local-command-stdout> why?"}}`,
		"an envelope in a content block":   `{"type":"user","message":{"role":"user","content":[{"type":"text","text":"<local-command-stdout>Compacted </local-command-stdout>"}]}}`,
		"an envelope in an agent's words":  `{"type":"assistant","message":{"role":"assistant","content":"<local-command-stdout>Compacted </local-command-stdout>"}}`,
		"the flag switched off":            `{"type":"user","isCompactSummary":false,"message":{"role":"user","content":"typed"}}`,
		"the flag on an agent's record":    `{"type":"assistant","isCompactSummary":true,"message":{"role":"assistant","content":"typed"}}`,
		"only a closing tag":               `{"type":"user","message":{"role":"user","content":"why?</local-command-stdout>"}}`,
		"only an opening tag":              `{"type":"user","message":{"role":"user","content":"<local-command-stdout>why?"}}`,
		"words after an envelope":          `{"type":"user","message":{"role":"user","content":"<local-command-stdout>a</local-command-stdout> why?"}}`,
		"words before an envelope":         `{"type":"user","message":{"role":"user","content":"why? <local-command-stdout>a</local-command-stdout>"}}`,
	} {
		evs, err := DecodeTranscriptLine([]byte(line))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(evs) == 0 {
			t.Fatalf("%s decoded to nothing, so the case asserts nothing", name)
		}
		for _, ev := range evs {
			if ev.Generated {
				t.Errorf("%s is marked Generated: %+v", name, ev)
			}
		}
	}
}

// The envelope is the whole string, whatever space surrounds it, as the strip reads it.
func TestAnEnvelopeWrappedInSpaceIsStillGenerated(t *testing.T) {
	evs, err := DecodeTranscriptLine([]byte(`{"type":"user","message":{"role":"user","content":"\n <local-command-stdout>Compacted </local-command-stdout>\n"}}`))
	if err != nil || len(evs) != 1 || !evs[0].Generated || evs[0].Text != "Compacted" {
		t.Errorf("decoded %+v (err %v), want one Generated event reading Compacted", evs, err)
	}
}

// Two envelopes in one string are not one envelope: it is left as typed, not unwrapped to the
// middle and marked.
func TestTwoEnvelopesInOneStringAreLeftAlone(t *testing.T) {
	const typed = "<local-command-stdout>a</local-command-stdout> and <local-command-stdout>b</local-command-stdout>"
	evs, err := DecodeTranscriptLine([]byte(`{"type":"user","message":{"role":"user","content":"` + typed + `"}}`))
	if err != nil || len(evs) != 1 || evs[0].Generated || evs[0].Text != typed {
		t.Errorf("decoded %+v (err %v), want one unmarked event with the text as typed", evs, err)
	}
}

// A summary written inside a turn claude started itself is that turn's start in the restore
// (claudesTurn), and keeps being: marking it Generated would drop a signal that the turn
// is not the broadcast's. The wakeup record before it is the turn's first marker (BUG-118).
func TestASummaryInAScheduledTurnStaysTheStartOfThatTurn(t *testing.T) {
	const path = "../../testdata/transcript/compaction-summary-scheduled.jsonl"
	var started, generated int
	for i, line := range fixtureLines(t, path) {
		evs, err := DecodeTranscriptLine([]byte(line))
		if err != nil {
			t.Fatalf("%s:%d: %v", path, i+1, err)
		}
		for _, ev := range evs {
			if ev.MessageStarted() {
				started++
			}
			if ev.Generated {
				generated++
			}
		}
	}
	if started != 2 || generated != 0 {
		t.Errorf("%s: %d started markers and %d Generated events, want the wakeup's and the summary's and nothing Generated", path, started, generated)
	}
}
