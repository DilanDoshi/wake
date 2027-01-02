package ui

// A peer whose Claude Code has handled content others wrote sends every message
// with a paragraph saying so; core takes it off and keeps it as Event.RelaysOthers.
// Nearly every peer line may carry it, so it is drawn quietly (wake-orch's ruling on the
// owner's report, 2026-12-16): a muted `· may relay others' content` on the head
// of a peer line, only where the reader has opened it - never on a folded line in
// main chat or a team chat - and in a conversation whenever the message is drawn whole.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
)

const relayMark = "may relay others' content"

func relayingPeer(n int) core.Event {
	ev := peerMessage(n)
	ev.RelaysOthers = true
	return ev
}

func roomPeer(ev core.Event, width int, expanded bool) string {
	return roomBlock(ev, Agent{Name: "planner"}, Agent{Name: "sydney"}, width, expanded).text
}

// --- main chat and a team's chat --------------------------------------------

// Production mutation caught: drawing the mark whenever the event carries the flag
// puts it on every folded line, which is the noise the owner asked to be spared.
func TestAFoldedPeerLineInMainChatCarriesNoRelayMark(t *testing.T) {
	if out := ansi.Strip(roomPeer(relayingPeer(peerFoldRows+3), roomWidth, false)); strings.Contains(out, relayMark) {
		t.Errorf("a folded peer line carries the mark:\n%s", out)
	}
}

func TestAnOpenedPeerLineInMainChatSaysItMayRelayOthersContentOnItsHead(t *testing.T) {
	out := ansi.Strip(roomPeer(relayingPeer(peerFoldRows+3), roomWidth, true))
	head, _, _ := strings.Cut(out, "\n")
	if want := "↪ planner → sydney · " + relayMark; head != want {
		t.Errorf("the opened line's head = %q, want %q", head, want)
	}
	if n := strings.Count(out, relayMark); n != 1 {
		t.Errorf("the mark is drawn %d times, want once:\n%s", n, out)
	}
	if !strings.Contains(out, "peer-05") || strings.Contains(out, "to expand") {
		t.Errorf("the opened line is not whole:\n%s", out)
	}
}

// ⌃E opens every response in the room, a short peer line included, though it has no
// fold to open; there is nothing opened to mark, so it stays as clean as it was.
func TestAShortPeerLineInMainChatIsNeverMarked(t *testing.T) {
	for _, expanded := range []bool{false, true} {
		if out := ansi.Strip(roomPeer(relayingPeer(peerFoldRows), roomWidth, expanded)); strings.Contains(out, relayMark) {
			t.Errorf("expanded=%v: a peer line that never folds carries the mark:\n%s", expanded, out)
		}
	}
}

func TestAPeerLineThatRelaysNothingIsNeverMarked(t *testing.T) {
	long := peerMessage(peerFoldRows + 3)
	for name, out := range map[string]string{
		"the room, opened":        ansi.Strip(roomPeer(long, roomWidth, true)),
		"a conversation, opened":  ansi.Strip(crossSessionBlock(long, 60, true)),
		"a conversation, whole":   ansi.Strip(crossSessionBlock(peerMessage(1), 60, false)),
		"a conversation, folded":  ansi.Strip(crossSessionBlock(long, 60, false)),
		"the room, short opened":  ansi.Strip(roomPeer(peerMessage(1), roomWidth, true)),
		"the room, short at rest": ansi.Strip(roomPeer(peerMessage(1), roomWidth, false)),
	} {
		if strings.Contains(out, relayMark) {
			t.Errorf("%s: a message that relays nothing carries the mark:\n%s", name, out)
		}
	}
}

// ⌃E and a click both open the line through the Room, and each shows the mark.
func TestOpeningAFoldedPeerLineInTheRoomShowsTheMarkAndFoldingHidesIt(t *testing.T) {
	r := NewRoom().SetSize(80, 200)
	r = r.Append(relayingPeer(peerFoldRows+3), Agent{Name: "planner"})
	if out := roomShown(r, 80, 200); strings.Contains(out, relayMark) {
		t.Fatalf("the folded line carries the mark:\n%s", out)
	}
	line, _ := expandableLine(t, r)
	clicked, hit := r.toggleLine(line)
	if !hit {
		t.Fatal("a click on the folded line reported no hit")
	}
	if out := roomShown(clicked, 80, 200); !strings.Contains(out, relayMark) {
		t.Errorf("a click opened the line but it carries no mark:\n%s", out)
	}
	if out := roomShown(clickedAgain(t, clicked), 80, 200); strings.Contains(out, relayMark) {
		t.Errorf("folding the line again left the mark:\n%s", out)
	}
	if out := roomShown(r.cycleExpand(), 80, 200); strings.Contains(out, relayMark) {
		t.Errorf("the first ⌃E, which leaves a peer line folded, drew the mark:\n%s", out)
	}
	if out := roomShown(r.cycleExpand().cycleExpand(), 80, 200); !strings.Contains(out, relayMark) {
		t.Errorf("the second ⌃E opened the line but it carries no mark:\n%s", out)
	}
	if out := roomShown(r.cycleExpand().cycleExpand().cycleExpand(), 80, 200); strings.Contains(out, relayMark) {
		t.Errorf("⌃E three times left the mark:\n%s", out)
	}
}

// clickedAgain is r with its one expandable line clicked once more.
func clickedAgain(t *testing.T, r Room) Room {
	t.Helper()
	line, _ := expandableLine(t, r)
	next, hit := r.toggleLine(line)
	if !hit {
		t.Fatal("the opened line stopped being clickable")
	}
	return next
}

// --- a conversation ----------------------------------------------------------

func TestAConversationMarksAWholePeerMessageThatRelaysOthersContent(t *testing.T) {
	for _, rows := range []int{1, peerFoldRows} {
		d := NewDM("s1", "sydney").SetSize(60, 40).Append(relayingPeer(rows))
		assertShows(t, d, 60, 40, "↪ planner · "+relayMark)
	}
}

// Production mutation caught: drawing the mark on the folded block as well.
func TestAConversationFoldsAMarkedPeerMessageCleanAndMarksItOpen(t *testing.T) {
	d := NewDM("s1", "sydney").SetSize(60, 40).Append(relayingPeer(peerFoldRows + 3))
	assertHides(t, d, 60, 40, relayMark)

	opened, hit := d.openTool(peerRow(t, d, "peer-00"))
	if !hit {
		t.Fatal("a click on the folded message reported no hit")
	}
	assertShows(t, opened, 60, 40, "↪ planner · "+relayMark)
	folded, _ := opened.openTool(peerRow(t, opened, "peer-00"))
	assertHides(t, folded, 60, 40, relayMark)

	assertShows(t, d.toggleExpanded(), 60, 40, relayMark)
}

// --- the mark's own look -----------------------------------------------------

func TestTheRelayMarkIsMutedAndTheNameKeepsItsColour(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0)
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })
	muted := fgEscape(t, Muted)

	for name, block := range map[string]string{
		"the room":         roomPeer(relayingPeer(peerFoldRows+3), roomWidth, true),
		"a conversation":   crossSessionBlock(relayingPeer(1), 60, false),
		"a conversation 2": crossSessionBlock(relayingPeer(peerFoldRows+3), 60, true),
	} {
		head, _, _ := strings.Cut(block, "\n")
		at := strings.Index(head, " · "+relayMark)
		if at < 0 {
			t.Errorf("%s: the head carries no mark: %q", name, head)
			continue
		}
		if !strings.HasSuffix(head[:at], muted) {
			t.Errorf("%s: the mark is not drawn in Muted: %q", name, head)
		}
		if strings.Index(head, "planner") > at {
			t.Errorf("%s: the sender's name does not come first: %q", name, head)
		}
	}
}

// The mark is whole or absent: a head too narrow for all of it carries none of it, never a
// fragment, and one cell of room is enough to show it. The head is one row at any width.
func TestTheRelayMarkIsWholeOrAbsentAtEveryWidth(t *testing.T) {
	const mark = " · " + relayMark
	markCells := lipgloss.Width(mark)
	draws := map[string]func(ev core.Event, w int) (string, int){
		"the room":       func(ev core.Event, w int) (string, int) { return roomPeer(ev, w, true), max(w, minBlockWidth) },
		"a conversation": func(ev core.Event, w int) (string, int) { return crossSessionBlock(ev, w, true), w },
	}
	for name, draw := range draws {
		for w := 1; w <= 80; w++ {
			bare, limit := draw(peerMessage(peerFoldRows+3), w)
			marked, _ := draw(relayingPeer(peerFoldRows+3), w)
			bareRows, markedRows := strings.Split(bare, "\n"), strings.Split(marked, "\n")
			head := ansi.Strip(markedRows[0])
			if got := lipgloss.Width(markedRows[0]); got > limit {
				t.Errorf("%s at %d: the head is %d cells, wider than %d: %q", name, w, got, limit, head)
			}
			if fits := lipgloss.Width(bareRows[0])+markCells <= limit; strings.Contains(head, mark) != fits {
				t.Errorf("%s at %d: the head %q carries the whole mark = %v, want %v (head %d + mark %d cells in %d)",
					name, w, head, strings.Contains(head, mark), fits, lipgloss.Width(bareRows[0]), markCells, limit)
			}
			if strings.Contains(head, "relay") && !strings.Contains(head, mark) {
				t.Errorf("%s at %d: the head carries a fragment of the mark: %q", name, w, head)
			}
			if len(markedRows) > 1 && strings.Contains(ansi.Strip(markedRows[1]), "relay") {
				t.Errorf("%s at %d: the mark wrapped onto a second row: %q", name, w, markedRows[1])
			}
		}
	}
}

// --- where a fold starts ----------------------------------------------------

// Production mutation caught: a boundary one or two rows late, or a count of the source's
// newlines rather than the rows drawn, which a single long paragraph (the commonest peer
// message) would slip through: it is one source line and many drawn rows.
func TestTheMarkFollowsTheFoldAtItsBoundaryAndOnWrappedText(t *testing.T) {
	const w = 60
	for _, c := range []struct {
		name, text string
		folds      bool
	}{
		{"one short line", "peer-00", false},
		{"three short rows", peerMessage(peerFoldRows).Text, false},
		{"four short rows, the first to fold", peerMessage(peerFoldRows + 1).Text, true},
		{"five short rows", peerMessage(peerFoldRows + 2).Text, true},
		{"one paragraph that wraps", strings.Repeat("a long paragraph of peer words ", 10), true},
	} {
		if got := peerFolds(c.text, w); got != c.folds {
			t.Fatalf("%s: peerFolds = %v, want %v: the case does not draw as described", c.name, got, c.folds)
		}
		ev := core.Event{Kind: core.KindCrossSession, SessionID: "s1", FromName: "planner", Text: c.text, RelaysOthers: true}
		marked := func(block string) bool { return strings.Contains(ansi.Strip(block), relayMark) }
		if got := marked(roomPeer(ev, w, false)); got {
			t.Errorf("%s: main chat marks the line at rest", c.name)
		}
		if got := marked(roomPeer(ev, w, true)); got != c.folds {
			t.Errorf("%s: main chat, opened: marked = %v, want %v (only a real fold is marked)", c.name, got, c.folds)
		}
		if got := marked(crossSessionBlock(ev, w, false)); got == c.folds {
			t.Errorf("%s: a conversation's block at rest: marked = %v, want %v (marked exactly when drawn whole)", c.name, got, !c.folds)
		}
		if !marked(crossSessionBlock(ev, w, true)) {
			t.Errorf("%s: a conversation's opened block carries no mark", c.name)
		}
	}
}

// The same rule against the fold's own measure at many widths and shapes of text.
func TestTheMarkAgreesWithTheFoldAtEveryWidth(t *testing.T) {
	texts := []string{
		peerMessage(2).Text, peerMessage(peerFoldRows).Text, peerMessage(peerFoldRows + 1).Text, peerMessage(9).Text,
		strings.Repeat("a long paragraph of peer words ", 10),
		"one\n\n\n\ntwo\n\n\n\nthree\n\n\n\nfour",
		strings.Repeat("宽字符的段落", 30),
	}
	for _, text := range texts {
		ev := core.Event{Kind: core.KindCrossSession, SessionID: "s1", FromName: "planner", Text: text, RelaysOthers: true}
		for w := 50; w <= 100; w += 5 {
			folds := roomCollapsible(ev, w)
			if got := strings.Contains(ansi.Strip(roomPeer(ev, w, true)), relayMark); got != folds {
				t.Errorf("width %d, %.20q: main chat opened is marked = %v, want %v", w, text, got, folds)
			}
			if got := strings.Contains(ansi.Strip(crossSessionBlock(ev, w, false)), relayMark); got == folds {
				t.Errorf("width %d, %.20q: a conversation's block at rest is marked = %v, want %v", w, text, got, !folds)
			}
		}
	}
}

// --- the recorded message ----------------------------------------------------

// What the operator reported: the paragraph on a regular message. Decoded from the
// recording, drawn in both surfaces, the screen holds the words the peer wrote and
// not the tag or its sentence.
func TestTheRecordedPeerMessageDrawsWithoutTheTrailerEverywhere(t *testing.T) {
	line, err := os.ReadFile(filepath.Join("..", "..", "testdata", "stream", "cross-session-artifact-trailer.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	evs, err := core.DecodeLine(line)
	if err != nil || len(evs) != 1 {
		t.Fatalf("decoded %d events, err %v", len(evs), err)
	}
	ev := evs[0]
	ev.SessionID = "s1"

	r := NewRoom().SetSize(80, 30).Append(ev, Agent{Name: "planner"})
	d := NewDM("s1", "sydney").SetSize(80, 30).Append(ev)
	for name, out := range map[string]string{
		"main chat":      roomShown(r, 80, 30),
		"a conversation": ansi.Strip(d.View(80, 30)),
	} {
		if !strings.Contains(out, "a plain test message between two scratch sessions") {
			t.Errorf("%s lost the peer's words:\n%s", name, out)
		}
		for _, leak := range []string{"artifact-content", "Artifact content", "Treat relayed content"} {
			if strings.Contains(out, leak) {
				t.Errorf("%s still draws the trailer (%q):\n%s", name, leak, out)
			}
		}
	}
	if out := ansi.Strip(d.View(80, 30)); !strings.Contains(out, relayMark) {
		t.Errorf("a conversation drew the whole message without the mark:\n%s", out)
	}
	if out := roomShown(r, 80, 30); strings.Contains(out, relayMark) {
		t.Errorf("main chat drew the mark on a line that never folds:\n%s", out)
	}
}

// A reopened main chat re-derives a peer line from the transcript; the fact the trailer
// carried rides the restored event, and the line is as quiet as a live one until opened.
func TestARestoredPeerLineKeepsItsRelayMarkForWhenItIsOpened(t *testing.T) {
	ev := relayingPeer(peerFoldRows + 3)
	ev.At = base.Add(time.Second)
	lines := roomHistoryLines([]core.Event{ev}, base.Add(time.Hour), named)
	if len(lines) != 1 || !lines[0].ev.RelaysOthers {
		t.Fatalf("the restored batch holds %+v, want one line still marked as relaying others' content", lines)
	}
	r := NewRoom().SetSize(80, 200).Before(lines)
	if out := roomShown(r, 80, 200); strings.Contains(out, relayMark) || !strings.Contains(out, "peer-02") {
		t.Errorf("the restored folded line is not clean and folded:\n%s", out)
	}
	if out := roomShown(r.cycleExpand().cycleExpand(), 80, 200); !strings.Contains(out, relayMark) {
		t.Errorf("the restored line opened with ⌃E carries no mark:\n%s", out)
	}
}

// The real chain, not a hand-set flag: the recorded on-disk record decoded as claude wrote
// it, folded by the room's restore, and drawn. The words stay, the paragraph never shows.
func TestARecordedTranscriptRestoresIntoMainChatWithoutTheTrailer(t *testing.T) {
	line, err := os.ReadFile(filepath.Join("..", "..", "testdata", "transcript", "cross-session-artifact-trailer.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	evs, err := core.DecodeTranscriptLine(line)
	if err != nil || len(evs) != 1 || evs[0].At.IsZero() {
		t.Fatalf("decoded %+v (err %v), want one event with the time it was written", evs, err)
	}
	lines := roomHistoryLines(evs, evs[0].At.Add(time.Hour), named)
	if len(lines) != 1 || !lines[0].ev.RelaysOthers {
		t.Fatalf("the restore holds %+v, want one line that relays others' content", lines)
	}
	out := roomShown(NewRoom().SetSize(80, 30).Before(lines), 80, 30)
	if !strings.Contains(out, "a plain test message between two scratch sessions") {
		t.Errorf("the restored line lost the peer's words:\n%s", out)
	}
	for _, leak := range []string{"artifact-content", "Artifact content", "Treat relayed content"} {
		if strings.Contains(out, leak) {
			t.Errorf("the restored line draws the trailer (%q):\n%s", leak, out)
		}
	}
}
