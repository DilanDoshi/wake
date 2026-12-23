package daemon

// A page of a conversation read back off disk: the events before a record, so a
// reader at the top of what it holds can ask for what came earlier. The pages
// are History's own read - the same tree walk, the same bounds - taken to a
// cursor, and these tests hold them to tiling a conversation exactly.

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// chainLines is n single-event records, each the child of the one before, named
// rec-0 .. rec-(n-1) and saying text(i).
func chainLines(n int, text func(i int) string) []string {
	lines := make([]string, 0, n)
	parent := ""
	for i := range n {
		kind := "user"
		if i%2 == 1 {
			kind = "assistant"
		}
		id := "rec-" + strconv.Itoa(i)
		lines = append(lines, recordLine(kind, id, parent, text(i)))
		parent = id
	}
	return lines
}

func plainText(i int) string { return "turn " + strconv.Itoa(i) }

// toolResultsLine is one user record that decodes to three events: the shape of a
// parallel tool call's results, and the case a cursor must not split.
func toolResultsLine(id, parent string) string {
	p := `null`
	if parent != "" {
		p = `"` + parent + `"`
	}
	return `{"type":"user","uuid":"` + id + `","parentUuid":` + p + `,"isSidechain":false,"timestamp":"2026-09-29T10:00:00Z","message":{"role":"user","content":[` +
		`{"type":"tool_result","tool_use_id":"t1","content":"first result"},` +
		`{"type":"tool_result","tool_use_id":"t2","content":"second result"},` +
		`{"type":"tool_result","tool_use_id":"t3","content":"third result"}]}}`
}

func pageTexts(p historyPage) []string {
	out := make([]string, 0, len(p.events))
	for _, ev := range p.events {
		out = append(out, ev.Text)
	}
	return out
}

func mustPage(t *testing.T, path, before string) historyPage {
	t.Helper()
	p, err := historyAt(path, histID, -1, before, false)
	if err != nil {
		t.Fatalf("historyAt before %q: %v", before, err)
	}
	return p
}

// pagesBack reads a conversation the way the pane will: the newest page, then the
// page before the oldest record held, until there is no more. Newest page first.
func pagesBack(t *testing.T, path string) []historyPage {
	t.Helper()
	var pages []historyPage
	before := ""
	for range 1000 {
		p := mustPage(t, path, before)
		pages = append(pages, p)
		if !p.more {
			return pages
		}
		if len(p.events) == 0 || p.events[0].MessageID == "" {
			t.Fatalf("a page that says there is more must name the record to page before: %+v", p)
		}
		before = p.events[0].MessageID
	}
	t.Fatal("paging back never reached the start")
	return nil
}

func TestAPageBeforeARecordHoldsOnlyWhatPrecedesIt(t *testing.T) {
	path := plantTranscript(t, histID, chainLines(10, plainText)...)

	got := pageTexts(mustPage(t, path, "rec-7"))

	want := []string{"turn 0", "turn 1", "turn 2", "turn 3", "turn 4", "turn 5", "turn 6"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Errorf("the page before rec-7 is %q, want %q: the cursor's own record is the reader's already", got, want)
	}
}

func TestAPageBeforeTheFirstRecordIsEmptyWithNothingMore(t *testing.T) {
	path := plantTranscript(t, histID, chainLines(5, plainText)...)

	p := mustPage(t, path, "rec-0")

	if len(p.events) != 0 || p.more {
		t.Errorf("the page before the first record is %+v, want empty with no more", p)
	}
}

func TestAPageBeforeARecordTheConversationLacksIsEmpty(t *testing.T) {
	path := plantTranscript(t, histID, chainLines(5, plainText)...)

	p := mustPage(t, path, "rec-from-another-conversation")

	if len(p.events) != 0 || p.more {
		t.Errorf("a cursor the file does not hold gave %+v: it is not this conversation's (a /clear), and paging must end rather than hand back its tail again", p)
	}
}

func TestTheNewestPageSaysThereIsMoreOnlyWhenOlderEventsRemain(t *testing.T) {
	short := plantTranscript(t, histID, chainLines(historyEvents, plainText)...)
	if p := mustPage(t, short, ""); p.more || len(p.events) != historyEvents {
		t.Errorf("a conversation of exactly %d events gave %d with more=%v, want all of it and none more", historyEvents, len(p.events), p.more)
	}

	long := plantTranscript(t, histID, chainLines(historyEvents+1, plainText)...)
	if p := mustPage(t, long, ""); !p.more || len(p.events) != historyEvents {
		t.Errorf("a conversation of %d events gave %d with more=%v, want the bound and more", historyEvents+1, len(p.events), p.more)
	}
}

// The property the pane relies on: the pages, oldest to newest, are the whole
// conversation once each - no event twice at a seam, none lost at one.
func TestPagesBackTileTheConversationExactly(t *testing.T) {
	n := 2*historyEvents + 37
	path := plantTranscript(t, histID, chainLines(n, plainText)...)

	pages := pagesBack(t, path)

	if len(pages) != 3 {
		t.Errorf("%d events read in %d pages, want 3", n, len(pages))
	}
	var got []string
	for i := len(pages) - 1; i >= 0; i-- {
		got = append(got, pageTexts(pages[i])...)
	}
	if len(got) != n {
		t.Fatalf("the pages hold %d events, want %d", len(got), n)
	}
	for i, text := range got {
		if text != plainText(i) {
			t.Fatalf("event %d across the pages is %q, want %q: a seam repeated or lost one", i, text, plainText(i))
		}
	}
}

// A record that decodes to several events is one record: a page never ends in the
// middle of it, because the next page's cursor is a record and would skip the rest.
func TestAPageNeverSplitsARecordThatDecodesToSeveralEvents(t *testing.T) {
	// The record's events straddle the bound: its second and third events are the
	// oldest two a plain tail of historyEvents would keep.
	var lines []string
	lines = append(lines, chainLines(5, plainText)...)
	lines = append(lines, toolResultsLine("multi", "rec-4"))
	parent := "multi"
	for i := range historyEvents - 2 {
		id := "after-" + strconv.Itoa(i)
		lines = append(lines, recordLine("assistant", id, parent, "after "+strconv.Itoa(i)))
		parent = id
	}
	path := plantTranscript(t, histID, lines...)

	pages := pagesBack(t, path)

	var got []string
	for i := len(pages) - 1; i >= 0; i-- {
		got = append(got, pageTexts(pages[i])...)
	}
	if want := 5 + 3 + historyEvents - 2; len(got) != want {
		t.Fatalf("the pages hold %d events, want %d: a split record lost its first event to a cursor that skips it whole", len(got), want)
	}
	if got[5] != "first result" || got[6] != "second result" || got[7] != "third result" {
		t.Errorf("the record's events read %q, want its three results in order", got[5:8])
	}
}

func TestAPageIsBoundedInBytesAsTheNewestPageIs(t *testing.T) {
	big := strings.Repeat("x", 900<<10)
	path := plantTranscript(t, histID, chainLines(12, func(i int) string { return big + strconv.Itoa(i) })...)

	pages := pagesBack(t, path)

	total := 0
	for _, p := range pages {
		bytes := 0
		for _, ev := range p.events {
			bytes += len(ev.Text)
		}
		if bytes > historyBytes+len(big)+8 {
			t.Errorf("a page holds %d bytes, want the %d bound: a frame past the wire's cap ends the connection", bytes, historyBytes)
		}
		total += len(p.events)
	}
	if total != 12 {
		t.Errorf("the pages hold %d events, want all 12", total)
	}
}

func TestAPageBeforeFollowsTheLiveBranchOfARewoundConversation(t *testing.T) {
	// rec-0 .. rec-3, a rewind to rec-1, then the replacement turns.
	lines := chainLines(4, plainText)
	lines = append(lines,
		`{"type":"last-prompt","rewound":true,"leafUuid":"rec-1"}`,
		recordLine("user", "new-2", "rec-1", "replacement two"),
		recordLine("assistant", "new-3", "new-2", "replacement three"),
	)
	path := plantTranscript(t, histID, lines...)

	got := pageTexts(mustPage(t, path, "new-3"))

	if want := "turn 0|turn 1|replacement two"; strings.Join(got, "|") != want {
		t.Errorf("the page before new-3 is %q, want %q: the rewound turns are not the conversation", got, want)
	}
}

// A message claude took up mid-turn is written as an attachment under its own
// uuid and read back under the one Wake stamped; the reader holds the stamped one.
func TestAPageBeforeAnAbsorbedMessageIsFoundByTheUUIDItIsHeldUnder(t *testing.T) {
	lines := chainLines(3, plainText)
	lines = append(lines,
		`{"type":"attachment","uuid":"att-1","parentUuid":"rec-2","isSidechain":false,"attachment":{"type":"queued_command","source_uuid":"stamped-1","prompt":[{"type":"text","text":"typed mid turn"}],"commandMode":"prompt"}}`,
		recordLine("assistant", "rec-4", "att-1", "carried on"),
	)
	path := plantTranscript(t, histID, lines...)
	full := mustPage(t, path, "")
	var held string
	for _, ev := range full.events {
		if ev.Absorbed {
			held = ev.MessageID
		}
	}
	if held != "stamped-1" {
		t.Fatalf("the absorbed event is held under %q, want the stamp: the fixture no longer reads as one", held)
	}

	got := pageTexts(mustPage(t, path, held))

	if want := "turn 0|turn 1|turn 2"; strings.Join(got, "|") != want {
		t.Errorf("the page before the absorbed message is %q, want %q", got, want)
	}
}

func TestHistoryBeforeStaysOnEveryEventItReturnsSessionStamped(t *testing.T) {
	path := plantTranscript(t, histID, chainLines(6, plainText)...)

	for _, ev := range mustPage(t, path, "rec-4").events {
		if ev.SessionID != histID || ev.Raw != nil {
			t.Errorf("a paged event is %+v, want the session stamped and no raw line, as History hands back", ev)
		}
	}
}

func historyReply(c *testClient, id, before string) rpc.Frame {
	c.t.Helper()
	c.send(rpc.Frame{Kind: rpc.FrameHistory, SessionID: id, MessageID: before})
	return c.await("the history reply for "+id, func(f rpc.Frame) bool {
		return f.Kind == rpc.FrameHistoryReply && f.SessionID == id
	})
}

// The cursor rides in the frame's MessageID and More on the reply, so a client
// can walk a conversation back page by page over the socket.
func TestTheDaemonPagesAHistoryFrameBeforeTheRecordItNames(t *testing.T) {
	fakeClaudeOnPath(t, "")
	dir := projectsDir(t)
	d := startDaemon(t)
	c := attach(t, d.socket)
	n := historyEvents + 50
	writeTranscriptLines(t, dir, histID, chainLines(n, plainText)...)

	newest := historyReply(c, histID, "")
	if len(newest.Events) != historyEvents || !newest.More {
		t.Fatalf("the newest page holds %d events with more=%v, want %d and more", len(newest.Events), newest.More, historyEvents)
	}
	cursor := newest.Events[0].MessageID
	older := historyReply(c, histID, cursor)

	if older.RequestID != cursor || newest.RequestID != "" {
		t.Errorf("the replies carry request ids %q and %q, want the cursor %q echoed on the page and none on the newest: the window matches a page to its ask by it", older.RequestID, newest.RequestID, cursor)
	}
	if len(older.Events) != 50 || older.More {
		t.Errorf("the page before it holds %d events with more=%v, want the remaining 50 and no more", len(older.Events), older.More)
	}
	if older.Events[0].Text != plainText(0) || older.Events[49].Text != plainText(49) {
		t.Errorf("the older page runs %q to %q, want turn 0 to turn 49", older.Events[0].Text, older.Events[49].Text)
	}
}

// A fork whose own transcript is not written yet reads its source's, as it stood
// at the fork: a page before a record in it stops there as well, never reading
// the turns the parent has taken since.
func TestAPageOfAForkBeforeItsFirstTurnReadsOnlyTheSourceAsItWasForked(t *testing.T) {
	dir := projectsDir(t)
	source := "eeeeeeee-7777-4777-8777-777777777777"
	writeTranscriptLines(t, dir, source, chainLines(4, plainText)...)
	s := newServer(filepath.Join(t.TempDir(), "s"))
	s.agents[idGamma] = &agent{id: idGamma, name: "juno", forkFrom: source, forkBytes: transcriptSize(source)}
	// The parent goes on after the fork.
	writeTranscriptLines(t, dir, source, append(chainLines(4, plainText), recordLine("user", "rec-4", "rec-3", "after the fork"))...)

	page, err := s.history(idGamma, true, "rec-3", false)
	if err != nil {
		t.Fatalf("history: %v", err)
	}
	if got, want := strings.Join(pageTexts(page), "|"), "turn 0|turn 1|turn 2"; got != want {
		t.Errorf("a fork's page before rec-3 is %q, want %q", got, want)
	}
	stale, _ := s.history(idGamma, true, "rec-4", false)
	if len(stale.events) != 0 || stale.more {
		t.Errorf("a page before a record the fork never inherited is %+v, want none: the snapshot ends at the fork", stale)
	}
}
