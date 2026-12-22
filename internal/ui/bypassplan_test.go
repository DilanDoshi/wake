package ui

// Plan mode for an agent started allowing bypass asks nothing before most edits
// or commands (claude says so itself), so the step into it is behind the same
// confirm as the step into bypass (owner's 2026-12-22 ruling): same card, same
// rules, words true for plan. An agent that did not opt in steps into plan freely.

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// noAskSteps are the two steps that are confirmed for an agent that opted in.
var noAskSteps = []struct{ from, into string }{
	{core.PermissionModeAcceptEdits, core.PermissionModePlan},
	{core.PermissionModePlan, core.PermissionModeBypass},
}

// modeFramesIn is the frames that ask for this mode.
func modeFramesIn(frames []rpc.Frame, mode string) []rpc.Frame {
	var out []rpc.Frame
	for _, f := range frames {
		if f.Kind == rpc.FrameMode && f.Mode == mode {
			out = append(out, f)
		}
	}
	return out
}

func TestShiftTabIntoPlanOpensAConfirmForAnOptedInAgentAndWritesNothing(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModeAcceptEdits)

	a, frames := pressFrames(t, a, tea.KeyShiftTab)
	if len(frames) != 0 {
		t.Fatalf("⇧⇥ into plan wrote %+v before anybody confirmed", frames)
	}
	if !a.picker.Open() || a.picker.Mode != core.PermissionModePlan {
		t.Fatalf("⇧⇥ into plan opened no plan confirm: %+v", a.picker)
	}
	if a.picker.Cursor != 0 || a.picker.Options[0] != noAskNeverMind {
		t.Errorf("the confirm opens on %d (%v), want the cursor on %q", a.picker.Cursor, a.picker.Options, noAskNeverMind)
	}
	view := shown(a)
	for _, want := range []string{"plan mode", "won't ask before most edits or commands", noAskNeverMind} {
		if !strings.Contains(strings.ToLower(view), strings.ToLower(want)) {
			t.Errorf("the plan confirm does not say %q:\n%s", want, view)
		}
	}
	if strings.Contains(view, "Bypass all permission checks") {
		t.Errorf("the plan confirm wears the bypass confirm's words, which are untrue for plan:\n%s", view)
	}
	if got := a.modeOf(id); got != core.PermissionModeAcceptEdits {
		t.Errorf("the mode moved to %q while the confirm was open", got)
	}
}

// An agent that did not opt in is never asked: plan is one more position, as it
// has always been.
func TestAnAgentThatDidNotOptInStepsIntoPlanFreely(t *testing.T) {
	a, id := bypassRoom(t, false)
	a = a.moved(id, core.PermissionModeAcceptEdits)
	a, frames := pressFrames(t, a, tea.KeyShiftTab)
	if a.picker.Open() {
		t.Fatalf("a plan confirm opened for an agent that did not opt in: %+v", a.picker)
	}
	if got := modeFramesIn(frames, core.PermissionModePlan); len(got) != 1 || got[0].SessionID != id {
		t.Errorf("⇧⇥ into plan wrote %+v, want one plan frame for %s", frames, id)
	}
}

// Both confirms, one rule set: cancelling changes nothing, confirming writes the
// one frame for the agent the confirm names, the label waits for the receipt, and
// ⌥↵ is never a confirm.
func TestBothConfirmsCancelConfirmAndRefuseAltEnterAlike(t *testing.T) {
	for _, step := range noAskSteps {
		t.Run(step.into, func(t *testing.T) {
			open := func() (App, string) {
				a, id := bypassRoom(t, true)
				a = a.moved(id, step.from)
				a, frames := pressFrames(t, a, tea.KeyShiftTab)
				if len(frames) != 0 || !a.picker.Open() || a.picker.Mode != step.into {
					t.Fatalf("⇧⇥ from %s did not open the %s confirm without a frame: %+v %+v", step.from, step.into, frames, a.picker)
				}
				return a, id
			}

			for _, keys := range [][]tea.KeyType{{tea.KeyEnter}, {tea.KeyEsc}, {tea.KeyDown, tea.KeyUp, tea.KeyEnter}} {
				a, id := open()
				for _, k := range keys {
					var frames []rpc.Frame
					a, frames = pressFrames(t, a, k)
					if len(frames) != 0 {
						t.Fatalf("%v wrote %+v", k, frames)
					}
				}
				if a.picker.Open() || a.modeOf(id) != step.from {
					t.Errorf("cancelling left the picker open=%v and the mode %q", a.picker.Open(), a.modeOf(id))
				}
			}

			a, id := open()
			next, cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyDown})
			next, cmd = pressKey(next, tea.KeyMsg{Type: tea.KeyEnter, Alt: true})
			runEveryCmd(cmd)
			if got := modeFramesIn(recorderOf(t, next).taken(t), step.into); len(got) != 0 {
				t.Errorf("⌥↵ confirmed the %s step: %+v", step.into, got)
			}
			if next.picker.Open() {
				t.Errorf("⌥↵ left the %s confirm open", step.into)
			}

			a, id = open()
			a, _ = pressFrames(t, a, tea.KeyDown)
			a, frames := pressFrames(t, a, tea.KeyEnter)
			if got := modeFramesIn(frames, step.into); len(got) != 1 || got[0].SessionID != id {
				t.Fatalf("confirming wrote %+v, want one %s frame for %s", frames, step.into, id)
			}
			if got := a.modeOf(id); got != step.from {
				t.Errorf("the label moved to %q on the keystroke; it moves on the receipt", got)
			}
			if got := a.moved(id, step.into).modeOf(id); got != step.into {
				t.Errorf("after the receipt the label is %q", got)
			}
		})
	}
}

// The plan confirm closes for every reason the bypass confirm does, and asks
// again at ↵.
func TestThePlanConfirmGoesStaleLikeTheBypassConfirm(t *testing.T) {
	for _, tc := range []struct {
		name    string
		state   string
		optedIn bool
	}{
		{"parked", rpc.StateParked, true},
		{"ended", rpc.StateEnded, true},
		{"stopped on an ask", rpc.StateBlocked, true},
		{"no longer opted in", rpc.StateIdle, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, id := bypassRoom(t, true)
			a = a.confirmNoAsk(id, core.PermissionModePlan)
			if !a.noAskStale().picker.Open() {
				t.Fatal("a healthy plan confirm was closed")
			}
			a.fleet = a.fleet.WithStatus(&rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
				{ID: id, Name: "kit", State: tc.state, BypassAvailable: tc.optedIn},
			}})
			if a.noAskStale().picker.Open() {
				t.Errorf("a plan confirm for an agent that is %s stays open", tc.name)
			}
			// And at the door, with the confirm still open.
			p := Picker{Word: noAskCommand, Mode: core.PermissionModePlan, Targets: []string{id}, Names: []string{"kit"}, Options: []string{noAskNeverMind, "Plan mode"}, Cursor: 1}
			_, cmd := a.noAskChosen(p)
			runEveryCmd(cmd)
			if got := modeFramesIn(recorderOf(t, a).taken(t), core.PermissionModePlan); len(got) != 0 {
				t.Errorf("a plan confirm for an agent that is %s wrote %+v", tc.name, got)
			}
		})
	}
}

// The door writes only a mode that asks nothing for this agent: a confirm built
// for any other mode writes nothing, whatever built it.
func TestTheConfirmDoorWritesOnlyAModeThatAsksNothing(t *testing.T) {
	a, id := bypassRoom(t, true)
	for _, mode := range []string{core.PermissionModeAuto, core.PermissionModeDefault, core.PermissionModeAcceptEdits, core.PermissionModeDontAsk, ""} {
		p := Picker{Word: noAskCommand, Mode: mode, Targets: []string{id}, Names: []string{"kit"}, Options: []string{noAskNeverMind, "x"}, Cursor: 1}
		_, cmd := a.noAskChosen(p)
		runEveryCmd(cmd)
		if got := recorderOf(t, a).taken(t); len(got) != 0 {
			t.Errorf("a confirm for %q wrote %+v", mode, got)
		}
	}
}

// Each confirm says its own mode's words on both rows, and none of the other's:
// the plan confirm's hint is not bypass's, whose deny-rules list is untrue of plan.
func TestEachConfirmSaysItsOwnModesWordsOnBothRows(t *testing.T) {
	for _, step := range noAskSteps {
		t.Run(step.into, func(t *testing.T) {
			a, id := bypassRoom(t, true)
			a = a.moved(id, step.from)
			a, _ = pressFrames(t, a, tea.KeyShiftTab)
			words, other := noAskWords[step.into], noAskWords[otherNoAskMode(step.into)]

			if view := shown(a); !strings.Contains(view, "Nothing changes") {
				t.Errorf("the first row's hint is not drawn:\n%s", view)
			}
			a, _ = pressFrames(t, a, tea.KeyDown)
			view := strings.Join(strings.Fields(shown(a)), " ")
			for _, want := range []string{words.option, words.hint} {
				if !strings.Contains(view, want) {
					t.Errorf("the %s confirm with the cursor on its row does not say %q:\n%s", step.into, want, view)
				}
			}
			for _, notWant := range []string{other.option, other.hint} {
				if strings.Contains(view, notWant) {
					t.Errorf("the %s confirm says the %s confirm's %q", step.into, otherNoAskMode(step.into), notWant)
				}
			}
		})
	}
}

func otherNoAskMode(mode string) string {
	if mode == core.PermissionModePlan {
		return core.PermissionModeBypass
	}
	return core.PermissionModePlan
}

// Every mode that asks nothing for an opted-in agent has words, so a confirm for
// it is never drawn empty.
func TestEveryModeThatAsksNothingHasConfirmWords(t *testing.T) {
	covered := 0
	for _, mode := range bypassCycle {
		if !wontAsk(Agent{BypassAvailable: true}, mode) {
			continue
		}
		covered++
		w, ok := noAskWords[mode]
		if !ok || w.title == "" || w.ask == "" || w.shortAsk == "" || w.option == "" || w.hint == "" {
			t.Errorf("%s asks nothing for an opted-in agent and its confirm words are %+v", mode, w)
		}
	}
	if covered != 2 {
		t.Fatalf("%d modes ask nothing for an opted-in agent, want plan and bypass: the confirm's words and this guard move together", covered)
	}
}

// The card is the same height whichever row the cursor is on, at every width and
// every room: a ↓ that changed its form would move the composer under it.
func TestTheConfirmDrawsTheSameHeightWhereverTheCursorIs(t *testing.T) {
	checked := 0
	for _, mode := range []string{core.PermissionModePlan, core.PermissionModeBypass} {
		for _, w := range []int{40, 66, 94} {
			p := Picker{Word: noAskCommand, Mode: mode, Targets: []string{"s1"}, Names: []string{"kit"}, Options: []string{noAskNeverMind, noAskWords[mode].option}}
			for room := 1; room <= 24; room++ {
				p.room = room
				p.Cursor = 0
				first := lipgloss.Height(p.View(w))
				p.Cursor = 1
				if second := lipgloss.Height(p.View(w)); first != second {
					t.Errorf("%s, width %d, room %d: %d rows at never mind, %d at the second row", mode, w, room, first, second)
				}
				checked++
			}
		}
	}
	if checked == 0 {
		t.Error("checked nothing")
	}
}

// Through the pane, not only the card: the room the pane has is what picks the
// form, so wherever the card can be made to fit the pane it is, and the key line
// stays on screen.
func TestAShortPaneDrawsTheConfirmWithinTheRoomThePaneHas(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModePlan)
	a, _ = pressFrames(t, a, tea.KeyShiftTab)
	whole := lipgloss.Height(a.picker.View(60))
	tightest := lipgloss.Height(func() string { p := a.picker; p.room = 1; return p.View(60) }())
	squeezed := 0
	for h := 6; h <= 40; h++ {
		room := a.menuRoom(a.focus, 60, h)
		if room < tightest || room >= whole {
			continue // nothing to choose between: it fits whole, or cannot fit at all
		}
		squeezed++
		out := a.pickerView(60, h, a.focus)
		if got := lipgloss.Height(out); got > room {
			t.Errorf("height %d: the confirm is %d rows in a menu room of %d:\n%s", h, got, room, stripANSI(out))
		}
		if !strings.Contains(stripANSI(out), "esc cancel") {
			t.Errorf("height %d: the key line was cut:\n%s", h, stripANSI(out))
		}
	}
	if squeezed == 0 {
		t.Fatalf("no pane height puts the room between the tightest card (%d rows) and the whole one (%d): this proved nothing about the pane", tightest, whole)
	}
}

// The tightest form is the short question: where the question would take rows
// the keys need, it shortens, and the options and key line stay.
func TestTheTightestConfirmShortensTheQuestionAndKeepsTheKeys(t *testing.T) {
	p := Picker{Word: noAskCommand, Mode: core.PermissionModePlan, Targets: []string{"s1"}, Names: []string{"kit"},
		Options: []string{noAskNeverMind, noAskWords[core.PermissionModePlan].option}}
	const width = 40
	slotless, tight := lipgloss.Height(p.noAskCard(width, 1)), lipgloss.Height(p.noAskCard(width, 2))
	if tight >= slotless {
		t.Fatalf("the short question (%d rows) is no shorter than the long one (%d) at width %d: this proved nothing", tight, slotless, width)
	}
	p.room = tight
	card := stripANSI(p.View(width))
	if lipgloss.Height(card) != tight {
		t.Errorf("room %d drew %d rows, want the tightest form:\n%s", tight, lipgloss.Height(card), card)
	}
	for _, want := range []string{noAskNeverMind, "Plan mode", "esc cancel", "Plan mode won't ask"} {
		if !strings.Contains(card, want) {
			t.Errorf("the tightest card lost %q:\n%s", want, card)
		}
	}
}

// The title names the mode and the agent, so the card says which of the two
// confirms it is before anything below it is read.
func TestEachConfirmsTitleNamesItsModeAndTheAgent(t *testing.T) {
	for _, step := range noAskSteps {
		a, id := bypassRoom(t, true)
		a = a.moved(id, step.from)
		a, _ = pressFrames(t, a, tea.KeyShiftTab)
		// Spelled here, not read off the table the card is drawn from: a table that said
		// the wrong mode would otherwise agree with itself.
		want := map[string]string{core.PermissionModePlan: "plan ", core.PermissionModeBypass: "bypass "}[step.into] + agentPrefix + a.agentName(id)
		if view := shown(a); !strings.Contains(view, want) {
			t.Errorf("the %s confirm's title %q is not drawn:\n%s", step.into, want, view)
		}
	}
}

// An ask that has reached this window but not yet its report still stops the
// confirm: the card, not only the report, says the agent is stopped.
func TestAnAskThatHasNotYetReachedTheReportStopsTheConfirm(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModeAcceptEdits)
	a = a.applyFrame(askFrame(id, "req-early"))
	next, frames := pressFrames(t, a, tea.KeyShiftTab)
	if next.picker.Open() || len(frames) != 0 {
		t.Errorf("⇧⇥ opened a confirm (%v) or wrote %+v for an agent a card says is stopped", next.picker.Open(), frames)
	}
	if got := noticeText(); !strings.Contains(got, "permission request") {
		t.Errorf("the refusal reads %q, want it to name the ask", got)
	}
	// And the door, with a confirm that was open already.
	p := Picker{Word: noAskCommand, Mode: core.PermissionModePlan, Targets: []string{id}, Names: []string{"kit"}, Options: []string{noAskNeverMind, "Plan mode"}, Cursor: 1}
	_, cmd := a.noAskChosen(p)
	runEveryCmd(cmd)
	if got := modeFramesIn(recorderOf(t, a).taken(t), core.PermissionModePlan); len(got) != 0 {
		t.Errorf("a confirm for an agent a card says is stopped wrote %+v", got)
	}
}

// Another agent's ask does not close this agent's confirm.
func TestAnotherAgentsAskLeavesTheConfirmOpen(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModePlan)
	a, _ = pressFrames(t, a, tea.KeyShiftTab)
	other := "s2"
	if id == "s2" {
		other = "s1"
	}
	a = a.applyFrame(askFrame(other, "req-elsewhere"))
	if !a.picker.Open() {
		t.Error("an ask from another agent closed the confirm")
	}
}

// What the confirm sent is remembered until the receipt: a second ⇧⇥ in the round
// trip cycles on from it rather than back onto it.
func TestAConfirmedStepIsRememberedUntilItsReceipt(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModeAcceptEdits)
	a, _ = pressFrames(t, a, tea.KeyShiftTab)
	a, _ = pressFrames(t, a, tea.KeyDown)
	a, frames := pressFrames(t, a, tea.KeyEnter)
	if len(modeFramesIn(frames, core.PermissionModePlan)) != 1 {
		t.Fatalf("the plan confirm wrote %+v", frames)
	}
	a, frames = pressFrames(t, a, tea.KeyShiftTab)
	if len(frames) != 0 || !a.picker.Open() || a.picker.Mode != core.PermissionModeBypass {
		t.Errorf("a second ⇧⇥ before the receipt opened %+v (frames %+v), want the bypass confirm: plan was already asked for", a.picker, frames)
	}
}

// A mode request the daemon refuses is not remembered as asked for: the next ⇧⇥
// asks for the same step again.
func TestARefusedModeRequestIsForgottenNotCycledPast(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModeAcceptEdits)
	a, _ = pressFrames(t, a, tea.KeyShiftTab)
	a, _ = pressFrames(t, a, tea.KeyDown)
	a, _ = pressFrames(t, a, tea.KeyEnter)
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameError, SessionID: id, Text: "this session is stopped on a permission request"})
	a, _ = pressFrames(t, a, tea.KeyShiftTab)
	if !a.picker.Open() || a.picker.Mode != core.PermissionModePlan {
		t.Errorf("after the daemon refused plan the next ⇧⇥ opened %+v, want the plan confirm again", a.picker)
	}
}

// Both notices the door can say are drawn, and name the mode the confirm was for.
func TestTheConfirmDoorSaysWhyItWroteNothing(t *testing.T) {
	a, id := bypassRoom(t, true)
	p := Picker{Word: noAskCommand, Mode: core.PermissionModePlan, Targets: []string{id}, Names: []string{"kit"}, Options: []string{noAskNeverMind, "Plan mode"}, Cursor: 1}

	gone := a
	gone.fleet = gone.fleet.WithStatus(&rpc.Status{Running: true, Sessions: []rpc.SessionStatus{{ID: id, Name: "kit", State: rpc.StateParked, BypassAvailable: true}}})
	notice.Reset()
	gone.noAskChosen(p)
	if got := noticeText(); !strings.Contains(got, "Plan mode") || !strings.Contains(got, "can no longer be moved") {
		t.Errorf("the notice for an agent that is gone reads %q", got)
	}

	blocked := a
	blocked.fleet = blocked.fleet.WithStatus(&rpc.Status{Running: true, Sessions: []rpc.SessionStatus{{ID: id, Name: "kit", State: rpc.StateBlocked, BypassAvailable: true}}})
	notice.Reset()
	blocked.noAskChosen(p)
	if got := noticeText(); !strings.Contains(got, "permission request") {
		t.Errorf("the notice for an agent stopped on an ask reads %q", got)
	}
}

// What the help and the legend say of ⇧⇥ and the manager's report says of the mode
// is pinned, not only derived: a reader of either is told about the confirms.
func TestTheWordsThatDescribeTheConfirmsArePinned(t *testing.T) {
	var shiftTab string
	for _, e := range legendEntries {
		if e.glyph == "⇧⇥" {
			shiftTab = e.help
		}
	}
	for _, want := range []string{"--bypass-permissions", "plan", "bypass", "confirm"} {
		if !strings.Contains(shiftTab, want) {
			t.Errorf("the ⇧⇥ help line %q does not say %q", shiftTab, want)
		}
	}
	var rows strings.Builder
	for _, s := range helpSurfaces() {
		if strings.Contains(s.name, "plan and bypass confirm") {
			rows.WriteString(s.keys + " ")
		}
	}
	if !strings.Contains(rows.String(), "↵ choose") || !strings.Contains(rows.String(), "esc cancel") {
		t.Errorf("the help rows for the confirm read %q", rows.String())
	}
}
