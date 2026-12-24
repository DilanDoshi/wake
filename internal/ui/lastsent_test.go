package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

// chatter is a room where the reader spoke at the lines named, and maya in between:
// 30 lines, 20 rows tall, following the newest.
func chatter(t *testing.T, sentAt ...int) Room {
	t.Helper()
	r := ruleRoom(t).SetSize(70, 20)
	for i := range 30 {
		if slicesHas(sentAt, i) {
			r = r.Append(core.Event{Kind: core.KindUserText, Text: fmt.Sprintf("you said %02d", i)}, Agent{})
			continue
		}
		r = r.Append(ruleSaid(fmt.Sprintf("maya said %02d", i), "maya-id"), ruleMaya)
	}
	return r
}

func slicesHas(s []int, v int) bool {
	for _, x := range s {
		if x == v {
			return true
		}
	}
	return false
}

func shows(r Room, word string) bool {
	return strings.Contains(strings.Join(catchupRows(r), "\n"), word)
}

func TestHomeJumpsToTheLastMessageYouSentAndAgainToTheOneBefore(t *testing.T) {
	r := chatter(t, 4, 12, 20)
	if shows(r, "you said 20") {
		t.Fatal("setup: the last message you sent is already on screen")
	}
	r, why := r.sentJump()
	if why != "" || !shows(r, "you said 20") || shows(r, "you said 12") {
		t.Fatalf("first press (%q): wanted 20 and not 12:\n%s", why, strings.Join(catchupRows(r), "\n"))
	}
	r, _ = r.sentJump()
	if !shows(r, "you said 12") {
		t.Fatalf("second press did not step to 12:\n%s", strings.Join(catchupRows(r), "\n"))
	}
	r, _ = r.sentJump()
	if !shows(r, "you said 04") {
		t.Fatalf("third press did not step to 04:\n%s", strings.Join(catchupRows(r), "\n"))
	}
}

func TestPastTheFirstMessageYouSentItSaysSoAndStays(t *testing.T) {
	r := chatter(t, 4)
	r, _ = r.sentJump()
	scroll := r.tr.scroll
	r, why := r.sentJump()
	if why != sentOldest || r.tr.scroll != scroll {
		t.Fatalf("why = %q, scroll %d -> %d", why, scroll, r.tr.scroll)
	}
}

func TestACleanChatHasNothingOfYoursToJumpTo(t *testing.T) {
	r := chatter(t)
	scroll := r.tr.scroll
	r, why := r.sentJump()
	if why != sentNone || r.tr.scroll != scroll {
		t.Fatalf("why = %q, scroll moved %d -> %d", why, scroll, r.tr.scroll)
	}
}

// The second press steps on only from where the first left the reader: anywhere
// else it starts again at the newest.
func TestAReaderWhoMovedStartsAgainFromTheNewest(t *testing.T) {
	r := chatter(t, 4, 12, 20)
	r, _ = r.sentJump()
	r, _ = r.sentJump() // at 12
	r = r.ScrollUp(-3)  // the reader moves on by hand
	r, _ = r.sentJump()
	if !shows(r, "you said 20") {
		t.Fatalf("after moving by hand the key did not start again at the newest:\n%s", strings.Join(catchupRows(r), "\n"))
	}
}

// What the agents said, a notice and a listing the app echoed are not messages you sent.
func TestOnlyWhatYouTypedCounts(t *testing.T) {
	r := chatter(t, 4)
	r = r.Append(core.Event{Kind: core.KindUserText, Echoed: true, Text: "listing the app echoed"}, Agent{})
	r = r.Append(core.Event{Kind: core.KindUserText, Notice: core.NoticeTurnInterrupted, Text: "[Request interrupted by user]"}, ruleMaya)
	r, _ = r.sentJump()
	if !shows(r, "you said 04") {
		t.Fatalf("the jump did not go to the one message typed:\n%s", strings.Join(catchupRows(r), "\n"))
	}
}

func TestANarrowedChatJumpsOnlyAmongLinesItDraws(t *testing.T) {
	r := chatter(t, 4, 12, 20)
	r = r.WithFocus(ruleQuin.ID, "quinn") // nothing of quinn's: only the lines you typed to nobody stay? they are the operator's own
	r, why := r.sentJump()
	if why == "" && !shows(r, "you said") {
		t.Fatalf("jumped, but not to one of your lines:\n%s", strings.Join(catchupRows(r), "\n"))
	}
}

func TestADraftKeepsHomeAndEndForTheCaretAndAnEmptyBoxTakesThem(t *testing.T) {
	for _, k := range []tea.KeyType{tea.KeyHome, tea.KeyEnd} {
		a := awayApp(t).withDraft("a draft")
		if _, _, handled := a.key(tea.KeyMsg{Type: k}); handled {
			t.Errorf("%v took the key over a draft", k)
		}
		a = awayApp(t)
		if _, _, handled := a.key(tea.KeyMsg{Type: k}); !handled {
			t.Errorf("%v did nothing on an empty box", k)
		}
	}
}

func TestEndOnAnEmptyBoxReturnsMainChatToTheNewestLine(t *testing.T) {
	a := awayApp(t).withSize(120, 24)
	for i := range 40 {
		a = said(a, "s1", fmt.Sprintf("line %02d", i))
	}
	a.room = a.room.ScrollUp(15)
	if a.room.tr.atBottom() {
		t.Fatal("setup: not scrolled back")
	}
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEnd})
	if !a.room.tr.atBottom() {
		t.Fatal("End left main chat scrolled back")
	}
}

func TestEndInAConversationReturnsItToTheNewestLine(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	d := *a.dms["s1"]
	for i := range 30 {
		d = d.Append(core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: fmt.Sprintf("message-%02d", i)})
	}
	a = a.withDM("s1", d.ScrollUp(8))
	a = a.refocus("s1")
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEnd})
	if !a.dms["s1"].tr.atBottom() {
		t.Fatal("End left the conversation scrolled back")
	}
}

func TestHomeInAConversationJumpsToTheLastThingYouSentThere(t *testing.T) {
	a := splitApp(t, 200, 40, 4)
	d := *a.dms["s1"]
	for i := range 40 {
		d = d.Append(core.Event{Kind: core.KindUserText, SessionID: "s1", Text: fmt.Sprintf("my prompt %02d", i)})
		for j := range 20 {
			d = d.Append(core.Event{Kind: core.KindAssistantText, SessionID: "s1", Text: fmt.Sprintf("answer %02d.%02d", i, j)})
		}
	}
	a = a.withDM("s1", d)
	a = a.refocus("s1")
	pane := func() string {
		col := a.columnOf("s1")
		return ansi.Strip(a.dmPane("s1", a.regions().Cols[col], a.paneHeight()))
	}
	if out := pane(); !strings.Contains(out, "answer 39.19") || strings.Contains(out, "my prompt 39") {
		t.Fatalf("setup: the pane should open on the newest answers:\n%s", out)
	}
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyHome})
	if out := pane(); !strings.Contains(out, "my prompt 39") || strings.Contains(out, "my prompt 38") {
		t.Fatalf("first Home:\n%s", out)
	}
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyHome})
	if out := pane(); !strings.Contains(out, "my prompt 38") {
		t.Fatalf("second Home did not step to the prompt before:\n%s", out)
	}
}

func TestSentIsTheCommandForTheSameJumpInEveryPane(t *testing.T) {
	a := awayApp(t).withSize(120, 24)
	for i := range 30 {
		a = said(a, "s1", fmt.Sprintf("line %02d", i))
	}
	a = a.withDraft("/sent")
	m, _ := a.Update(tea.KeyMsg{Type: tea.KeyEnter})
	a = m.(App)
	if got := notice.Count(sentNone); got != 1 {
		t.Fatalf("/sent with nothing sent said %d times that there was none", got)
	}
	if a.composer().Value() != "" {
		t.Fatalf("the draft was not cleared: %q", a.composer().Value())
	}
}
