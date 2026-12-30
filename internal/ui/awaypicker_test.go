package ui

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

var awayStart = time.Date(2026, 12, 24, 15, 0, 0, 0, time.UTC)

// awayApp is main chat with two agents, the reader last at the keys at awayStart
// and the window's clock held there.
func awayApp(t *testing.T) App {
	t.Helper()
	a := newRoomApp(t).withSize(160, 40).withAgents("alex", "bea")
	a.stamps = stampUTC
	holdClock(t, awayStart)
	a.presence = presence{}.typed(awayStart)
	return a
}

// absent is the window's clock moved on by d, with the reader still away from it.
func absent(t *testing.T, a App, d time.Duration) App {
	t.Helper()
	holdClock(t, awayStart.Add(d))
	return a
}

func awayRowsOf(a App) []string {
	return strings.Split(ansi.Strip(a.picker.View(100)), "\n")
}

func TestAwayWithNothingNewSaysSoAndOpensNothing(t *testing.T) {
	a := awayApp(t)
	a, _ = a.away("")
	if a.picker.Open() {
		t.Fatal("an away picker opened with no rule to be away since")
	}
}

func TestAwayListsOneRowPerAgentWithItsLastWordsAndTheTimeTheReaderLeft(t *testing.T) {
	a := absent(t, awayApp(t), awayAfter)
	a = said(a, "s1", "first thing alex said\nand a second row of it")
	a = said(a, "s2", "bea has news")
	a = said(a, "s1", "alex again, the last words")
	a, _ = a.away("")
	if !a.picker.Open() || a.picker.Word != awayCommand {
		t.Fatalf("picker = %+v", a.picker)
	}
	rows := strings.Join(awayRowsOf(a), "\n")
	for _, want := range []string{"while you were away · since 3:00pm · 3 lines · 2 agents", "alex", "alex again, the last words", "bea", "bea has news"} {
		if !strings.Contains(rows, want) {
			t.Errorf("the picker lacks %q:\n%s", want, rows)
		}
	}
	if strings.Contains(rows, "first thing alex said") {
		t.Errorf("an older line of alex's stands for alex:\n%s", rows)
	}
	if n := len(a.picker.Options); n != 2 {
		t.Errorf("%d rows, want one per agent", n)
	}
}

// Agents waiting on the reader come first: it is the one fact worth the picker.
func TestABlockedAgentIsTheFirstRowAndSaysItIsWaiting(t *testing.T) {
	a := absent(t, awayApp(t), awayAfter)
	a = said(a, "s1", "alex first")
	a = said(a, "s2", "bea second")
	a = reportStates(a, map[string]string{"s1": rpc.StateBlocked, "s2": rpc.StateIdle})
	a, _ = a.away("")
	first := ansi.Strip(a.picker.Options[0])
	if !strings.Contains(first, "alex") || !strings.Contains(first, awayBlockedWords) {
		t.Fatalf("first row = %q, want blocked alex waiting on the reader", first)
	}
}

func TestPeerMessagesCollapseIntoOneRow(t *testing.T) {
	a := absent(t, awayApp(t), awayAfter)
	a = said(a, "s1", "alex speaks")
	for range 3 {
		a = a.observe("s2", core.Event{Kind: core.KindCrossSession, SessionID: "s2", FromName: "alex", Text: "hello bea"})
	}
	a, _ = a.away("")
	var peers []string
	for _, o := range a.picker.Options {
		if strings.Contains(o, "peer message") {
			peers = append(peers, ansi.Strip(o))
		}
	}
	if len(peers) != 1 || !strings.Contains(peers[0], "3 peer messages") {
		t.Fatalf("peer rows = %q", peers)
	}
}

func TestEnterOpensTheAgentAndEscapeClosesTheMenu(t *testing.T) {
	a := absent(t, awayApp(t), awayAfter)
	a = said(a, "s1", "alex speaks")
	a, _ = a.away("")
	opened, _ := pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	if opened.picker.Open() || !opened.grid.Has("s1") {
		t.Fatalf("↵ left the picker open (%v) or did not open alex (grid has: %v)", opened.picker.Open(), opened.grid.Has("s1"))
	}
	closed, _ := pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	if closed.picker.Open() {
		t.Fatal("esc left the picker open")
	}
}

func TestLTakesTheReaderToTheRule(t *testing.T) {
	a := absent(t, awayApp(t), awayAfter)
	for i := range 20 {
		a = said(a, "s1", strings.Repeat("filler ", 3)+string(rune('a'+i)))
	}
	a, _ = a.away("")
	jumped, _ := pressKey(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}})
	if jumped.picker.Open() {
		t.Fatal("l left the picker open")
	}
	if jumped.room.tr.atBottom() {
		t.Fatal("l did not move the reader off the newest line")
	}
	if jumped.composer().Value() != "" {
		t.Fatalf("the l was typed into the draft: %q", jumped.composer().Value())
	}
}

// What opens it on a refocus: the window was out for as long as it takes to be away.
func TestARefocusAfterALongBlurOffersWhatHappened(t *testing.T) {
	a := awayApp(t)
	holdClock(t, awayStart.Add(time.Minute))
	m, _ := a.Update(tea.BlurMsg{})
	a = m.(App)
	holdClock(t, awayStart.Add(2*time.Minute))
	a = said(a, "s1", "alex while the window was away")
	holdClock(t, awayStart.Add(time.Minute+awayAfter))
	m, _ = a.Update(tea.FocusMsg{})
	a = m.(App)
	if !a.picker.Open() || a.picker.Word != awayCommand {
		t.Fatalf("no away picker on a refocus after %v", awayAfter)
	}
}

func TestAShortBlurOffersNothing(t *testing.T) {
	a := awayApp(t)
	holdClock(t, awayStart.Add(time.Minute))
	m, _ := a.Update(tea.BlurMsg{})
	a = said(m.(App), "s1", "alex speaks")
	holdClock(t, awayStart.Add(time.Minute+awayAfter-time.Second))
	m, _ = a.Update(tea.FocusMsg{})
	if m.(App).picker.Open() {
		t.Fatal("a refocus a second short of the threshold opened the picker")
	}
}

func TestARefocusWithNothingNewOffersNothing(t *testing.T) {
	a := awayApp(t)
	holdClock(t, awayStart.Add(time.Minute))
	m, _ := a.Update(tea.BlurMsg{})
	holdClock(t, awayStart.Add(time.Minute+awayAfter))
	m, _ = m.(App).Update(tea.FocusMsg{})
	if m.(App).picker.Open() {
		t.Fatal("an away picker over nothing")
	}
}

// The offer never costs the reader what they were doing.
func TestARefocusOffersNothingOverADraft(t *testing.T) {
	a := awayApp(t).withDraft("half a thought")
	holdClock(t, awayStart.Add(time.Minute))
	m, _ := a.Update(tea.BlurMsg{})
	a = said(m.(App), "s1", "alex speaks")
	holdClock(t, awayStart.Add(time.Minute+awayAfter))
	m, _ = a.Update(tea.FocusMsg{})
	got := m.(App)
	if got.picker.Open() || got.composer().Value() != "half a thought" {
		t.Fatalf("picker open %v, draft %q", got.picker.Open(), got.composer().Value())
	}
}

func TestARefocusOffersNothingWhileAConversationHoldsTheKeys(t *testing.T) {
	a := awayApp(t)
	a = a.WithOpenDM("s1", "alex")
	holdClock(t, awayStart.Add(time.Minute))
	m, _ := a.Update(tea.BlurMsg{})
	a = said(m.(App), "s2", "bea speaks")
	holdClock(t, awayStart.Add(time.Minute+awayAfter))
	m, _ = a.Update(tea.FocusMsg{})
	if m.(App).picker.Open() {
		t.Fatal("the picker opened over a pane it was not built for")
	}
}

func TestAMissedFocusReportIsNotARefocus(t *testing.T) {
	a := awayApp(t)
	holdClock(t, awayStart.Add(time.Minute))
	m, _ := a.Update(tea.BlurMsg{})
	a = said(m.(App), "s1", "alex speaks")
	holdClock(t, awayStart.Add(time.Minute+awayAfter))
	m, _ = a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}})
	if m.(App).picker.Open() {
		t.Fatal("a typed key opened the picker; it must be the focus report alone")
	}
}

// absentBlurred is a window blurred at the first minute and refocused offer-length after,
// with alex speaking while it was out: everything an offer needs, ready for one more
// condition to be broken.
func absentBlurred(t *testing.T, break_ func(App) App) App {
	t.Helper()
	a := awayApp(t)
	holdClock(t, awayStart.Add(time.Minute))
	m, _ := a.Update(tea.BlurMsg{})
	a = said(m.(App), "s1", "alex speaks while the window is out")
	a = break_(a)
	holdClock(t, awayStart.Add(time.Minute+awayAfter))
	m, _ = a.Update(tea.FocusMsg{})
	return m.(App)
}

// Anything drawn over the pane, or holding the keys, keeps the offer from opening over it.
func TestTheRefocusOfferNeverOpensOverWhatHoldsTheKeys(t *testing.T) {
	for name, hold := range map[string]func(App) App{
		"a picker":       func(a App) App { a.picker = Picker{Word: effortCommand, Options: []string{"low"}}; return a },
		"the jump box":   func(a App) App { a.jumpPicker.up = true; return a },
		"the resume":     func(a App) App { a.resumePicker.Rows = []resumeRow{{}}; return a },
		"a rewind":       func(a App) App { a.rewind.Session = "s1"; return a },
		"the workflows":  func(a App) App { a.workflow.view.Up = true; return a },
		"the help":       func(a App) App { a.help.view.Up = true; return a },
		"the mcp menu":   func(a App) App { a.mcpUI.menu.Session = "s1"; return a },
		"the status":     func(a App) App { a.statusUI.Session = "s1"; return a },
		"the usage":      func(a App) App { a.usageUI.Up = true; return a },
		"the prs":        func(a App) App { a.prsUI.Up = true; return a },
		"the search box": func(a App) App { a.searchBox.up = true; return a },
		"the board":      func(a App) App { a.board.Up = true; return a },
		"the search":     func(a App) App { a.sideSearch.Focus = true; return a.withSize(160, 40) },
		"a space typed":  func(a App) App { return a.withDraft(" ") },
	} {
		t.Run(name, func(t *testing.T) {
			got := absentBlurred(t, hold)
			if got.picker.Word == awayCommand {
				t.Fatalf("the away picker opened over %s", name)
			}
		})
	}
	if got := absentBlurred(t, func(a App) App { return a }); got.picker.Word != awayCommand {
		t.Fatal("control: with nothing in the way the offer should open")
	}
}

// The newest rule must belong to this absence: one from an earlier absence, read and
// acknowledged, is not news.
func TestARefocusAfterABlurWithNothingNewDoesNotOfferAnEarlierAbsence(t *testing.T) {
	a := absentBlurred(t, func(a App) App { return a }) // the first absence: a rule, an offer
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyEsc})
	holdClock(t, awayStart.Add(time.Hour))
	m, _ := a.Update(tea.BlurMsg{})
	holdClock(t, awayStart.Add(time.Hour+awayAfter))
	m, _ = m.(App).Update(tea.FocusMsg{})
	if m.(App).picker.Open() {
		t.Fatal("a second blur with no new line offered the first absence again")
	}
}

// Only the away picker reads l; any other picker closes on it and the l is typed.
func TestLIsOnlyTheAwayPickersKey(t *testing.T) {
	a := awayApp(t)
	a.picker = Picker{Word: effortCommand, Options: []string{"low", "high"}}
	if _, took := a.awayKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'l'}}); took {
		t.Fatal("l was taken while the /effort picker was open")
	}
	a = absent(t, awayApp(t), awayAfter)
	a = said(a, "s1", "alex speaks")
	b, _ := a.away("")
	for name, k := range map[string]tea.KeyMsg{
		"alt+l":   {Type: tea.KeyRunes, Runes: []rune{'l'}, Alt: true},
		"a paste": {Type: tea.KeyRunes, Runes: []rune{'l'}, Paste: true},
		"L":       {Type: tea.KeyRunes, Runes: []rune{'L'}},
	} {
		if _, took := b.awayKey(k); took {
			t.Errorf("%s was taken as the away picker's l", name)
		}
	}
}

// A shorter window for a take: WithAwayAfter moves the offer's floor as it moves the rule's.
func TestTheOfferFollowsTheWaitTheWindowWasGiven(t *testing.T) {
	a := awayApp(t).WithAwayAfter(10 * time.Second)
	holdClock(t, awayStart.Add(time.Minute))
	m, _ := a.Update(tea.BlurMsg{})
	a = said(m.(App), "s1", "alex speaks")
	holdClock(t, awayStart.Add(time.Minute+11*time.Second))
	m, _ = a.Update(tea.FocusMsg{})
	if !m.(App).picker.Open() {
		t.Fatal("no offer after a blur longer than the wait the window was given")
	}
}

// A refocus with no blur before it (a window that has not lost focus, or one that sent no
// report) is no absence to offer anything for.
func TestAFocusReportWithNoBlurBeforeItOffersNothing(t *testing.T) {
	a := absent(t, awayApp(t), awayAfter)
	a = said(a, "s1", "alex speaks") // a rule, earned by idleness
	m, _ := a.Update(tea.FocusMsg{})
	if m.(App).picker.Open() {
		t.Fatal("a focus report with no blur offered the picker")
	}
}

// What lies under a rule but names no agent has nothing to put in the box.
func TestAwayWithOnlyAgentlessLinesOpensNothing(t *testing.T) {
	a := absent(t, awayApp(t), awayAfter)
	a = a.eachRoom(func(r Room) Room {
		return r.Append(core.Event{Kind: core.KindSystem, Text: "a notice with no speaker"}, Agent{})
	})
	if a.room.catchup.rules == nil {
		t.Skip("setup: the notice earned no rule")
	}
	if _, ok := a.awayPicker(); ok {
		t.Fatal("an empty box was offered")
	}
}

// A reply that opens with a list reads as its first item: the row is `name · words`, and a
// bullet in front of the words is the list's mark, not what the agent said (BUG-110).
func TestAReplyOpeningWithAListMarkIsReadWithoutTheMark(t *testing.T) {
	for _, tc := range []struct{ reply, want string }{
		{"- 41 tests pass\n- 2 are skipped", "41 tests pass"},
		{"* 41 tests pass", "41 tests pass"},
		{"+ 41 tests pass", "41 tests pass"},
		{"• 41 tests pass", "41 tests pass"},
		{"1. 41 tests pass\n2. none fail", "41 tests pass"},
		{"3) 41 tests pass", "41 tests pass"},
		{"  - 41 tests pass", "41 tests pass"},
		{"41 tests pass", "41 tests pass"},
		{"-41 is a number", "-41 is a number"},
		{"-\n41 tests pass", "41 tests pass"},
		{"- \n\n  \n* 41 tests pass", "41 tests pass"},
		{"  \n41 tests pass\n- more", "41 tests pass"},
	} {
		a := absent(t, awayApp(t), awayAfter)
		a = said(a, "s1", tc.reply)
		a, _ = a.away("")
		if !a.picker.Open() {
			t.Fatalf("%q: no picker", tc.reply)
		}
		got := ansi.Strip(a.picker.Options[0])
		if !strings.HasSuffix(got, awayNameSep+tc.want) {
			t.Errorf("a reply %q reads %q, want it to end in %q", tc.reply, got, awayNameSep+tc.want)
		}
	}
}
