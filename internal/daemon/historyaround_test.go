package daemon

// A page that holds a record and what follows it: where a search result opens.
// The page is History's own read taken to the record plus a few messages, so a
// reader landing on a match from the middle of a long transcript has the
// conversation around it and not only what came before.

import (
	"strconv"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func mustAround(t *testing.T, path, record string) historyPage {
	t.Helper()
	p, err := historyAt(path, histID, -1, record, true)
	if err != nil {
		t.Fatalf("historyAt around %q: %v", record, err)
	}
	return p
}

func TestAnAroundPageEndsAFewMessagesAfterTheRecord(t *testing.T) {
	path := plantTranscript(t, histID, chainLines(100, plainText)...)

	p := mustAround(t, path, "rec-30")

	got := pageTexts(p)
	if first, last := got[0], got[len(got)-1]; first != plainText(0) || last != plainText(30+historyAroundProse) {
		t.Errorf("the page runs %q to %q, want turn 0 to %q: the record and %d messages after it", first, last, plainText(30+historyAroundProse), historyAroundProse)
	}
	if !p.behind {
		t.Error("a page that stops before the transcript's end must say it is behind it")
	}
	if !strings.Contains(strings.Join(got, "|"), plainText(30)) {
		t.Error("the page does not hold the record it was asked around")
	}
}

func TestAnAroundPageCountsOnlyMessagesNotToolResults(t *testing.T) {
	lines := chainLines(31, plainText) // rec-0 .. rec-30
	parent := "rec-30"
	for i := range 40 { // forty tool-result records, three events each, none of them a message
		id := "tool-" + strconv.Itoa(i)
		lines = append(lines, toolResultsLine(id, parent))
		parent = id
	}
	for i := range 60 {
		id := "after-" + strconv.Itoa(i)
		kind := "assistant"
		if i%2 == 0 {
			kind = "user"
		}
		lines = append(lines, recordLine(kind, id, parent, "after "+strconv.Itoa(i)))
		parent = id
	}
	path := plantTranscript(t, histID, lines...)

	got := pageTexts(mustAround(t, path, "rec-30"))

	for i := range historyAroundProse {
		if !strings.Contains(strings.Join(got, "|"), "after "+strconv.Itoa(i)) {
			t.Fatalf("the page lacks message %d after the record: tool results are not messages and must not use the allowance up", i)
		}
	}
}

func TestAnAroundPageNearTheEndReachesItAndIsNotBehind(t *testing.T) {
	path := plantTranscript(t, histID, chainLines(100, plainText)...)

	p := mustAround(t, path, "rec-95")

	if got := pageTexts(p); got[len(got)-1] != plainText(99) || p.behind {
		t.Errorf("the page ends at %q with behind=%v, want the transcript's last message and not behind", got[len(got)-1], p.behind)
	}
}

func TestAnAroundPageOfARewoundRecordIsTheNewestPageAndLacksIt(t *testing.T) {
	lines := chainLines(4, plainText)
	lines = append(lines,
		`{"type":"last-prompt","rewound":true,"leafUuid":"rec-1"}`,
		recordLine("user", "new-2", "rec-1", "replacement two"),
	)
	path := plantTranscript(t, histID, lines...)

	p := mustAround(t, path, "rec-3")

	if got := strings.Join(pageTexts(p), "|"); strings.Contains(got, plainText(3)) || p.behind {
		t.Errorf("the page is %q behind=%v: a record on a rewound branch is not in the conversation, so the page is its newest and says so by lacking it", got, p.behind)
	}
}

func TestTheDaemonAnswersAnAroundAskAndEchoesItsCursor(t *testing.T) {
	fakeClaudeOnPath(t, "")
	dir := projectsDir(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	writeTranscriptLines(t, dir, histID, chainLines(100, plainText)...)

	c.send(rpc.Frame{Kind: rpc.FrameHistory, SessionID: histID, MessageID: "rec-30", RequestID: "rec-30", Around: true})
	f := c.await("the around reply", func(f rpc.Frame) bool { return f.Kind == rpc.FrameHistoryReply && f.SessionID == histID })

	if f.RequestID != "rec-30" || !f.Behind || f.Events[len(f.Events)-1].Text != plainText(30+historyAroundProse) {
		t.Errorf("the reply is request %q behind=%v ending %q, want the cursor echoed, behind, and %q last", f.RequestID, f.Behind, f.Events[len(f.Events)-1].Text, plainText(30+historyAroundProse))
	}
}

// Twenty messages can take more than the ring's 400 events when an agent works with tools: the
// page then ends before its record would be pushed out of it, so the record is always on it.
func TestAnAroundPageNeverLosesItsRecordToTheRing(t *testing.T) {
	lines := chainLines(31, plainText) // rec-0 .. rec-30
	parent := "rec-30"
	for i := range 160 { // 480 events of tool results between the record and the messages after it
		id := "tool-" + strconv.Itoa(i)
		lines = append(lines, toolResultsLine(id, parent))
		parent = id
	}
	for i := range 5 {
		id := "after-" + strconv.Itoa(i)
		lines = append(lines, recordLine("assistant", id, parent, "after "+strconv.Itoa(i)))
		parent = id
	}
	path := plantTranscript(t, histID, lines...)

	p := mustAround(t, path, "rec-30")

	if !strings.Contains(strings.Join(pageTexts(p), "|"), plainText(30)) {
		t.Error("the page does not hold the record it was asked around: the ring pushed it out, and the reader is told it was rewound away")
	}
	if !p.behind {
		t.Error("a page cut short of the transcript's end must say it is behind it")
	}
}
