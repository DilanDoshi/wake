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

// The newest message you sent is usually in the last screenful, so the jump clamps to the
// bottom; moving away by hand and coming back to the same offset must not make the next
// Home skip it.
func TestHomeAfterEndStartsAtTheNewestMessageNotTheOneBefore(t *testing.T) {
	r := chatter(t, 4, 12, 28)
	r, _ = r.sentJump() // 28, clamped to the bottom
	r = r.ScrollUp(15)
	r = r.JumpToLatest() // End: the same scroll as the jump left
	r, _ = r.sentJump()
	if !shows(r, "you said 28") {
		t.Fatalf("Home after End skipped the newest message you sent:\n%s", strings.Join(catchupRows(r), "\n"))
	}
}

func TestAWheelBackAndBeforeHomeStartsAtTheNewestMessageToo(t *testing.T) {
	r := chatter(t, 4, 12, 20)
	r, _ = r.sentJump()
	r, _ = r.sentJump() // at 12
	r = r.ScrollUp(2).ScrollUp(-2)
	r, _ = r.sentJump()
	if !shows(r, "you said 20") {
		t.Fatalf("a scroll by hand did not reset the jump:\n%s", strings.Join(catchupRows(r), "\n"))
	}
}

// A `!cmd` row is the one echo you typed; a whitespace-only line is nothing you sent.
func TestABangYouTypedCountsAsSentAndBlankTextDoesNot(t *testing.T) {
	for name, tc := range map[string]struct {
		ev   core.Event
		want bool
	}{
		"typed text":       {core.Event{Kind: core.KindUserText, Text: "hello"}, true},
		"a bang row":       {core.Event{Kind: core.KindUserText, Echoed: true, Shell: true, Text: "ls"}, true},
		"an echo":          {core.Event{Kind: core.KindUserText, Echoed: true, Text: "a listing"}, false},
		"an interrupt":     {core.Event{Kind: core.KindUserText, Notice: core.NoticeTurnInterrupted, Text: "x"}, false},
		"a subagent":       {core.Event{Kind: core.KindUserText, Text: "do it", Subagent: &core.Subagent{}}, false},
		"only whitespace":  {core.Event{Kind: core.KindUserText, Text: "  \n"}, false},
		"an agent's words": {core.Event{Kind: core.KindAssistantText, Text: "hi"}, false},
	} {
		if got := isSent(tc.ev); got != tc.want {
			t.Errorf("isSent(%s) = %v, want %v", name, got, tc.want)
		}
	}
}

// A message you sent that this chat does not draw is not one to jump to: the jump skips it
// and lands on the last one the chat does draw.
func TestAMessageTheChatHidesIsNotJumpedTo(t *testing.T) {
	r := ruleRoom(t).SetSize(70, 20)
	for i := range 10 {
		r = r.Append(ruleSaid(fmt.Sprintf("maya said %02d", i), "maya-id"), ruleMaya)
	}
	r = r.Append(core.Event{Kind: core.KindUserText, Text: "a message the chat draws"}, Agent{})
	for i := 10; i < 30; i++ {
		r = r.Append(ruleSaid(fmt.Sprintf("maya said %02d", i), "maya-id"), ruleMaya)
	}
	r = r.WithFocus(ruleMaya.ID, "maya")
	r = r.appendUser(core.Event{Kind: core.KindUserText, Text: "to quinn, hidden from maya's thread"}, ruleQuin.ID, "")
	if shows(r, "a message the chat draws") {
		t.Fatal("setup: the message to land on is already on screen")
	}
	r, _ = r.sentJump()
	if !shows(r, "a message the chat draws") {
		t.Fatalf("the jump did not land on the last message the chat draws:\n%s", strings.Join(catchupRows(r), "\n"))
	}
}

// End straight after a jump that clamped to the bottom leaves the reader exactly where the
// jump put them: the cursor must still be forgotten, or the next Home skips the newest message.
func TestEndRightAfterAClampedJumpForgetsIt(t *testing.T) {
	r := chatter(t, 4, 12, 28)
	r, _ = r.sentJump() // 28: in the last screenful, so the scroll is the bottom
	r = r.JumpToLatest()
	r, _ = r.sentJump()
	if !shows(r, "you said 28") {
		t.Fatalf("Home after End did not go back to the newest message:\n%s", strings.Join(catchupRows(r), "\n"))
	}
}

// A /clear forgets the jump along with the lines it pointed at.
func TestClearingTheChatForgetsTheJump(t *testing.T) {
	r := chatter(t, 4, 12)
	r, _ = r.sentJump()
	if r.catchup.sent == (sentCursor{}) {
		t.Fatal("setup: no cursor")
	}
	if r.cleared(clock()).catchup.sent != (sentCursor{}) {
		t.Fatal("the cursor survived a /clear")
	}
}

// A whitespace draft is a draft: Home and End are the caret's, not the jumps.
func TestADraftOfASpaceKeepsHomeAndEnd(t *testing.T) {
	for _, k := range []tea.KeyType{tea.KeyHome, tea.KeyEnd} {
		a := awayApp(t).withDraft(" ")
		if _, _, handled := a.key(tea.KeyMsg{Type: k}); handled {
			t.Errorf("%v was taken over a draft of a space", k)
		}
	}
}

// With a menu open Home and End are not Wake's: the menu closes on any key it does not read.
func TestHomeAndEndLeaveAnOpenPickerToItsOwnClosing(t *testing.T) {
	a := awayApp(t)
	a.picker = Picker{Word: effortCommand, Options: []string{"low", "high"}}
	for _, k := range []tea.KeyType{tea.KeyHome, tea.KeyEnd} {
		if _, _, handled := a.key(tea.KeyMsg{Type: k}); handled {
			t.Errorf("%v scrolled the pane under an open picker", k)
		}
	}
}

// A subagent's own view is not the conversation: Home there moves nothing and says nothing.
func TestHomeInASubagentsViewDoesNothing(t *testing.T) {
	d := NewDM("s1", "alex").SetSize(60, 12)
	for i := range 20 {
		d = d.Append(core.Event{Kind: core.KindUserText, SessionID: "s1", Text: fmt.Sprintf("prompt %02d", i)})
	}
	d.viewing = "task-1"
	scroll := d.tr.scroll
	if next, why := d.sentJump(); why != "" || next.tr.scroll != scroll || next.sent != (sentCursor{}) {
		t.Fatalf("why=%q scroll %d -> %d cursor %+v", why, scroll, next.tr.scroll, next.sent)
	}
}
