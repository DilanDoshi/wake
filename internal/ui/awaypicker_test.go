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
