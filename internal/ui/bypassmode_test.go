package ui

// Bypass permissions in the room: who can reach it, the confirm in front of it,
// and what it looks like once an agent is in it.
//
// Reachable only for an agent the operator opted in (rpc.SessionStatus
// .BypassAvailable), only through ⇧⇥ and a confirm whose cursor opens on never
// mind, and the label moves on claude's receipt like every other mode.

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// bypassRoom is the room with two idle agents, the roster cursor on one of them,
// and only that one opted in to bypass. optedIn says which.
func bypassRoom(t *testing.T, optedIn bool) (App, string) {
	t.Helper()
	a := newRoomApp(t).withSize(modeRoomWidth, 40).withRoster(
		rpc.SessionStatus{ID: "s1", Name: "kit", State: rpc.StateIdle, Dir: "/repos/one"},
		rpc.SessionStatus{ID: "s2", Name: "sam", State: rpc.StateIdle, Dir: "/repos/two"},
	)
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyShiftDown})
	picked, ok := a.pickedAgent()
	if !ok {
		t.Fatal("no agent is picked: this test would assert nothing")
	}
	return a.withBypass(picked.ID, optedIn), picked.ID
}

// withBypass re-reports the fleet with exactly one agent's opt-in set as asked.
func (a App) withBypass(id string, optedIn bool) App {
	st := rpc.Status{Running: true}
	for _, ag := range []rpc.SessionStatus{
		{ID: "s1", Name: "kit", State: rpc.StateIdle, Dir: "/repos/one"},
		{ID: "s2", Name: "sam", State: rpc.StateIdle, Dir: "/repos/two"},
	} {
		ag.BypassAvailable = optedIn && ag.ID == id
		st.Sessions = append(st.Sessions, ag)
	}
	return a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
}

// in moves the agent into a mode the way a receipt does.
func (a App) moved(id, mode string) App { return a.applyFrame(modeReceipt(id, mode)) }

// pressFrames presses one key and returns what it wrote. The commands an Update returns
// are run at once, a batch member too: a tick that would sleep is given a moment
// and abandoned, which costs nothing here and leaves the write it travelled with.
func pressFrames(t *testing.T, a App, k tea.KeyType) (App, []rpc.Frame) {
	t.Helper()
	next, cmd := pressKey(a, tea.KeyMsg{Type: k})
	runEveryCmd(cmd)
	return next, recorderOf(t, next).taken(t)
}

func runEveryCmd(cmd tea.Cmd) {
	var wg sync.WaitGroup
	var visit func(tea.Cmd)
	visit = func(c tea.Cmd) {
		if c == nil {
			return
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			v := reflect.ValueOf(c())
			if !v.IsValid() || v.Kind() != reflect.Slice {
				return
			}
			for i := range v.Len() {
				if inner, ok := v.Index(i).Interface().(tea.Cmd); ok {
					visit(inner)
				}
			}
		}()
	}
	visit(cmd)
	done := make(chan struct{})
	go func() { wg.Wait(); close(done) }()
	select {
	case <-done:
	case <-time.After(20 * time.Millisecond):
	}
}

func noticeText() string {
	n, _ := notice.Latest()
	return n.Text
}

func bypassFramesIn(frames []rpc.Frame) []rpc.Frame {
	return modeFramesIn(frames, core.PermissionModeBypass)
}

func TestBypassIsACyclePositionOnlyForAnAgentThatOptedIn(t *testing.T) {
	if got := nextModeFor(core.PermissionModePlan, false); got != core.PermissionModeAuto {
		t.Errorf("an ordinary agent in plan goes to %q, want auto: it never reaches bypass", got)
	}
	if got := nextModeFor(core.PermissionModePlan, true); got != core.PermissionModeBypass {
		t.Errorf("an opted-in agent in plan goes to %q, want bypass", got)
	}
	if got := nextModeFor(core.PermissionModeBypass, true); got != core.PermissionModeAuto {
		t.Errorf("bypass goes to %q, want auto", got)
	}
	// An agent somehow in bypass that did not opt in (a stale belief) rejoins the
	// cycle where every unlisted mode does, and is never walked further into it.
	if got := nextModeFor(core.PermissionModeBypass, false); got != core.PermissionModeDefault {
		t.Errorf("bypass for an agent that did not opt in goes to %q, want default", got)
	}
}

// claudeCycles is the fixture: shift+tab observed in an interactive claude, once
// with the allow flag and once without.
type claudeCycles struct {
	Version string `json:"claude_code_version"`
	Cycles  map[string]struct {
		Conditions map[string]bool   `json:"conditions"`
		Next       map[string]string `json:"next"`
	} `json:"cycles"`
}

// Both of Wake's cycles are held to the observation, not to a list somebody
// typed twice: ⇧⇥ is the one key Wake and Claude Code agree on.
func TestBothCyclesAreClaudeCodesOwnCycles(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("testdata", "claude-mode-cycle.json"))
	if err != nil {
		t.Fatalf("read the observed cycles: %v", err)
	}
	var rec claudeCycles
	if err := json.Unmarshal(raw, &rec); err != nil {
		t.Fatalf("decode the observed cycles: %v", err)
	}
	tested := 0
	for name, want := range map[string]bool{"bypass_not_available": false, "bypass_available": true} {
		cycle, ok := rec.Cycles[name]
		if !ok {
			t.Fatalf("the fixture has no %q cycle", name)
		}
		if cycle.Conditions["isBypassPermissionsModeAvailable"] != want {
			t.Fatalf("%s was observed with bypass available = %v, want %v", name, !want, want)
		}
		if !cycle.Conditions["canCycleToAuto"] {
			t.Fatalf("%s was observed with auto unavailable, and auto is the mode every Wake session spawns in", name)
		}
		for mode, next := range cycle.Next {
			if got := nextModeFor(mode, want); got != next {
				t.Errorf("%s: nextModeFor(%q) = %q; claude %s cycles it to %q", name, mode, got, rec.Version, next)
			}
			tested++
		}
	}
	if tested == 0 {
		t.Fatal("the fixture names no mode, so this test compared nothing")
	}
}

func TestTheCycleForAnOptedInAgentIsClosedAndEveryPositionIsAcceptedByTheCLI(t *testing.T) {
	seen, mode := map[string]bool{}, spawnedMode
	for range bypassCycle {
		mode = nextModeFor(mode, true)
		if seen[mode] {
			t.Fatalf("the cycle repeats %q before visiting every position", mode)
		}
		seen[mode] = true
	}
	if mode != spawnedMode || len(seen) != len(bypassCycle) {
		t.Errorf("the cycle ended on %q after %d positions, want it closed back to %q over %d", mode, len(seen), spawnedMode, len(bypassCycle))
	}
	if !slices.Contains(bypassCycle, core.PermissionModeBypass) {
		t.Error("the opted-in cycle has no bypass position")
	}
	if slices.Contains(modeCycle, core.PermissionModeBypass) {
		t.Error("the ordinary cycle holds bypass: an agent that did not opt in could be walked into it")
	}
}

func TestShiftTabIntoBypassOpensAConfirmAndWritesNothing(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModePlan)

	a, frames := pressFrames(t, a, tea.KeyShiftTab)
	if len(frames) != 0 {
		t.Fatalf("⇧⇥ into bypass wrote %+v before anybody confirmed", frames)
	}
	if !a.picker.Open() || a.picker.Word != noAskCommand {
		t.Fatal("⇧⇥ into bypass opened no confirm")
	}
	if a.picker.Cursor != 0 || a.picker.Options[0] != noAskNeverMind {
		t.Errorf("the confirm opens on %d (%v), want the cursor on %q", a.picker.Cursor, a.picker.Options, noAskNeverMind)
	}
	if got := a.modeOf(id); got != core.PermissionModePlan {
		t.Errorf("the mode moved to %q while the confirm was open", got)
	}
	view := shown(a)
	for _, want := range []string{"Bypass all permission checks for @kit", noAskNeverMind, noAskWords[core.PermissionModeBypass].option} {
		if !strings.Contains(view, want) && !strings.Contains(view, strings.ToLower(want)) {
			t.Errorf("the confirm does not say %q:\n%s", want, view)
		}
	}
}

func TestNeverMindAndEscCancelTheConfirmWithoutAFrame(t *testing.T) {
	for _, tc := range []struct {
		name string
		keys []tea.KeyType
	}{
		{"enter on never mind", []tea.KeyType{tea.KeyEnter}},
		{"esc", []tea.KeyType{tea.KeyEsc}},
		{"down then up then enter", []tea.KeyType{tea.KeyDown, tea.KeyUp, tea.KeyEnter}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, id := bypassRoom(t, true)
			a = a.moved(id, core.PermissionModePlan)
			a, _ = pressFrames(t, a, tea.KeyShiftTab)
			for _, k := range tc.keys {
				var frames []rpc.Frame
				a, frames = pressFrames(t, a, k)
				if len(frames) != 0 {
					t.Fatalf("%v wrote %+v", k, frames)
				}
			}
			if a.picker.Open() {
				t.Error("the confirm stayed open")
			}
			if got := a.modeOf(id); got != core.PermissionModePlan {
				t.Errorf("the mode is %q after cancelling, want plan", got)
			}
		})
	}
}

func TestConfirmingSendsBypassToTheHeldAgentAndTheLabelWaitsForTheReceipt(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModePlan)
	a, _ = pressFrames(t, a, tea.KeyShiftTab)
	a, _ = pressFrames(t, a, tea.KeyDown)
	if a.picker.Cursor != 1 {
		t.Fatalf("↓ left the cursor on %d", a.picker.Cursor)
	}
	a, frames := pressFrames(t, a, tea.KeyEnter)
	sent := bypassFramesIn(frames)
	if len(sent) != 1 || sent[0].SessionID != id {
		t.Fatalf("confirming wrote %+v, want one bypass frame for %s", frames, id)
	}
	if got := a.modeOf(id); got != core.PermissionModePlan {
		t.Errorf("the label moved to %q on the keystroke; it moves on the receipt", got)
	}
	a = a.moved(id, core.PermissionModeBypass)
	if got := a.modeOf(id); got != core.PermissionModeBypass {
		t.Errorf("after the receipt the label is %q, want bypass", got)
	}
}

// An agent that did not opt in is never walked into bypass, however the key is
// pressed.
func TestAnAgentThatDidNotOptInIsNeverAskedForBypass(t *testing.T) {
	a, id := bypassRoom(t, false)
	mode := spawnedMode
	for range 12 {
		var frames []rpc.Frame
		a, frames = pressFrames(t, a, tea.KeyShiftTab)
		if a.picker.Open() {
			t.Fatalf("⇧⇥ opened a bypass confirm for an agent that did not opt in (from %q)", mode)
		}
		for _, f := range frames {
			if f.Kind != rpc.FrameMode {
				continue
			}
			if f.Mode == core.PermissionModeBypass {
				t.Fatalf("⇧⇥ asked an agent that did not opt in for bypass")
			}
			mode = f.Mode
			a = a.moved(id, mode)
		}
	}
}

// The adversarial walk: over random sequences of the keys an operator can press
// and of what the fleet can do meanwhile (a report moving the agent between
// states and taking its opt-in away, an ask landing), a frame for a mode that
// asks nothing - bypass, and plan for an agent that opted in - is written only by
// ↵ on an open confirm for that mode with the cursor on its row, only for the
// agent that confirm names; and a frame for bypass is never written for an agent
// that did not opt in.
func TestNoKeySequenceReachesBypassWithoutTheConfirmOrTheOptIn(t *testing.T) {
	// The three keys of the journey are listed three times, so a walk reaches the
	// confirm often enough to say something about what it does.
	keys := []tea.KeyType{
		tea.KeyShiftTab, tea.KeyShiftTab, tea.KeyShiftTab, tea.KeyEnter, tea.KeyEnter, tea.KeyEnter, tea.KeyDown, tea.KeyDown, tea.KeyDown,
		tea.KeyUp, tea.KeyEsc, tea.KeyTab, tea.KeyShiftDown, tea.KeyShiftUp,
	}
	const fleetMoves = 5
	rng := rand.New(rand.NewSource(20261222))
	for _, optedIn := range []bool{true, false} {
		reached := map[string]int{}
		for run := range 160 {
			a, id := bypassRoom(t, optedIn)
			// Begin one step before each confirm, or at the start: all three are walks.
			switch run % 3 {
			case 0:
				a = a.moved(id, core.PermissionModePlan)
			case 1:
				a = a.moved(id, core.PermissionModeAcceptEdits)
			}
			var trace []string
			for step := range 14 {
				if n := rng.Intn(len(keys) + fleetMoves); n >= len(keys) {
					trace = append(trace, fmt.Sprintf("fleet%d", n-len(keys)))
					switch n - len(keys) {
					case 0:
						a = a.reported(id, "", rpc.StateParked, optedIn)
					case 1:
						a = a.reported(id, core.PermissionModePlan, rpc.StateIdle, optedIn)
					case 2:
						a = a.withBypass(id, false)
					case 3:
						a = a.withBypass(id, optedIn)
					default:
						a = a.applyFrame(askFrame(id, "req-walk"))
					}
					continue
				}
				k := keys[rng.Intn(len(keys))]
				trace = append(trace, k.String())
				held, heldMode := "", ""
				if a.picker.Open() && a.picker.Word == noAskCommand && len(a.picker.Targets) == 1 {
					held, heldMode = a.picker.Targets[0], a.picker.Mode
				}
				confirming := held != "" && a.picker.Cursor == 1 && k == tea.KeyEnter
				// What the fleet says now, not what the walk began with: a report in
				// the middle can take the opt-in away, and plan is then a free step.
				before := a.fleet
				var frames []rpc.Frame
				a, frames = pressFrames(t, a, k)
				for _, f := range frames {
					ag, _ := before.Agent(f.SessionID) // the agent the frame is for, as the fleet said before the key
					asksNothing := f.Mode == core.PermissionModeBypass || (ag.BypassAvailable && f.Mode == core.PermissionModePlan)
					if f.Kind != rpc.FrameMode || !asksNothing {
						continue
					}
					reached[f.Mode]++
					switch {
					case !ag.BypassAvailable:
						t.Fatalf("run %d step %d: an agent that did not opt in was asked for bypass", run, step)
					case !confirming:
						t.Fatalf("run %d step %d: ↵ wrote %s with no confirm on its row (run began in mode #%d; %v)", run, step, f.Mode, run%3, trace)
					case f.SessionID != held || f.Mode != heldMode:
						t.Fatalf("run %d step %d: the confirm names %s for %s and the frame was %s for %s", run, step, heldMode, held, f.Mode, f.SessionID)
					}
				}
			}
		}
		if optedIn && (reached[core.PermissionModeBypass] < 3 || reached[core.PermissionModePlan] < 3) {
			t.Fatalf("walks confirmed %v: too few of each for this test to say anything about the keys that can", reached)
		}
	}
}

func TestTheStatusBarSaysBypassInWarningColour(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0) // termenv.TrueColor, so the hues render apart
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })

	ag := Agent{Cwd: "/repos/one"}
	bypass := statusBar(ag, core.PermissionModeBypass, 120, 1)
	if !strings.Contains(stripANSI(bypass), "permissions: bypass") {
		t.Fatalf("the bar does not say `permissions: bypass`: %q", stripANSI(bypass))
	}
	if strings.Contains(stripANSI(bypass), "bypassPermissions") {
		t.Errorf("the bar spells the mode the way claude does: %q", stripANSI(bypass))
	}
	if !strings.Contains(bypass, warnStyle.Render("permissions: bypass")) {
		t.Errorf("the segment is not drawn in the warning style: %q", bypass)
	}
	if auto := statusBar(ag, core.PermissionModeAuto, 120, 1); strings.Contains(auto, warnStyle.Render("permissions: auto")) {
		t.Errorf("an ordinary mode is drawn in the warning style: %q", auto)
	}
	if want := "permissions: auto"; !strings.Contains(stripANSI(statusBar(ag, core.PermissionModeAuto, 120, 1)), want) {
		t.Errorf("an ordinary mode no longer reads %q", want)
	}
}

func TestOnlyTheAgentInBypassWearsTheMarkerOnItsRosterRow(t *testing.T) {
	a, id := bypassRoom(t, true)
	if strings.Contains(shown(a), bypassGlyph) {
		t.Fatalf("a marker is drawn before any agent is in bypass:\n%s", shown(a))
	}
	a = a.moved(id, core.PermissionModeBypass)
	if n := strings.Count(shown(a), bypassGlyph); n != 1 {
		t.Errorf("%d markers are drawn with one agent in bypass, want exactly one:\n%s", n, shown(a))
	}
	a = a.moved(id, core.PermissionModeAuto)
	if strings.Contains(shown(a), bypassGlyph) {
		t.Error("the marker stays after the agent left bypass")
	}
}

func TestTheBoardTileWearsTheMarkerWhileInBypass(t *testing.T) {
	a, id := bypassRoom(t, true)
	ag, _ := a.fleet.Agent(id)
	if strings.Contains(stripANSI(a.tile(ag, 40, 8, markNone)), bypassGlyph) {
		t.Fatal("a tile wears the marker before the agent is in bypass")
	}
	a = a.moved(id, core.PermissionModeBypass)
	if !strings.Contains(stripANSI(a.tile(ag, 40, 8, markNone)), bypassGlyph) {
		t.Errorf("the tile does not wear the marker:\n%s", stripANSI(a.tile(ag, 40, 8, markNone)))
	}
}

// A woken process is a new one and a mode does not survive it, so an agent that
// was in bypass comes back in auto and the existing notice says so, in words
// that name auto.
func TestAWokenAgentThatWasInBypassSaysItCameBackInAuto(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModeBypass)
	notice.Reset()
	a = a.modeReverted(id, "kit")
	if got := a.modeOf(id); got != spawnedMode {
		t.Errorf("the woken agent is believed to be in %q, want %q", got, spawnedMode)
	}
	if text := noticeText(); !strings.Contains(text, "auto") {
		t.Errorf("the notice %q does not say the agent came back in auto", text)
	}
}

// claude's refusal reaches the operator in claude's own words.
func TestARefusedBypassIsReportedInClaudesWords(t *testing.T) {
	a, id := bypassRoom(t, true)
	notice.Reset()
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameEvent, SessionID: id, Event: &core.Event{
		Kind: core.KindControlReceipt, RequestID: "r1", Text: "error",
		Control: &core.ControlResult{
			Error:       "Cannot set permission mode to bypassPermissions because the session was not launched with --dangerously-skip-permissions",
			RefusalCode: "bypass_not_launched",
		},
	}})
	text := noticeText()
	if !strings.Contains(text, "was not launched with") {
		t.Errorf("the notice %q does not carry claude's reason", text)
	}
	if !strings.Contains(text, "(bypass_not_launched)") {
		t.Errorf("the notice %q does not carry claude's own code beside its words", text)
	}
	if got := a.modeOf(id); got == core.PermissionModeBypass {
		t.Error("a refusal moved the label into bypass")
	}
}

// reported is one fleet report naming a mode for the agent.
func (a App) reported(id, mode, state string, optedIn bool) App {
	return a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "kit", State: rpc.StateIdle, Dir: "/repos/one"},
		{ID: "s2", Name: "sam", State: rpc.StateIdle, Dir: "/repos/two"},
	}}}).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: id, Name: map[string]string{"s1": "kit", "s2": "sam"}[id], State: state, PermissionMode: mode, BypassAvailable: optedIn},
	}}})
}

// A window with no belief about an agent takes the daemon's, and a window with
// one keeps its own: a report built before a receipt can arrive after it.
func TestAReportFillsAMissingModeBeliefAndNeverReplacesOne(t *testing.T) {
	a, id := bypassRoom(t, true)
	if got := a.modeOf(id); got != spawnedMode {
		t.Fatalf("a fresh window believes %q", got)
	}
	a = a.reported(id, core.PermissionModeBypass, rpc.StateIdle, true)
	if got := a.modeOf(id); got != core.PermissionModeBypass {
		t.Errorf("a window with no belief reads %q from a report naming bypass", got)
	}
	if !strings.Contains(shown(a), bypassGlyph) {
		t.Errorf("the marker is not drawn from a reported mode:\n%s", shown(a))
	}

	a = a.moved(id, core.PermissionModeAuto) // a receipt: the freshest thing this window has heard
	a = a.reported(id, core.PermissionModeBypass, rpc.StateIdle, true)
	if got := a.modeOf(id); got != core.PermissionModeAuto {
		t.Errorf("a report replaced the receipt's belief with %q", got)
	}
}

// The beliefs a gap drops are refilled by the next report, so a window that lost
// frames does not read auto for an agent in bypass until its next turn.
func TestAGapDoesNotLeaveABypassAgentReadingAuto(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModeBypass).forgotModes()
	if a.inBypass(id) {
		t.Fatal("the gap kept the belief, so this test proves nothing about the refill")
	}
	a = a.reported(id, core.PermissionModeBypass, rpc.StateIdle, true)
	if !a.inBypass(id) || !strings.Contains(shown(a), bypassGlyph) {
		t.Errorf("after the gap the next report did not restore bypass:\n%s", shown(a))
	}
}

// A parked agent has no process, so its row wears no marker, though this window
// keeps what it believed: the notice a wake says ("came back in auto") is built on
// it.
func TestAParkedAgentsRowWearsNoBypassMarker(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModeBypass)
	if !strings.Contains(shown(a), bypassGlyph) {
		t.Fatal("no marker before the park")
	}
	a = a.reported(id, "", rpc.StateParked, true)
	if strings.Contains(shown(a), bypassGlyph) {
		t.Errorf("a parked agent's row wears the marker:\n%s", shown(a))
	}
	if !a.inBypass(id) {
		t.Error("the belief went with the park, so the wake has nothing to say it came back from")
	}
}

// A parked or ended agent has no process, and the one a wake starts is in auto, so
// its bar names no mode: `permissions: bypass` beside it claimed a mode it will not
// have (BUG-93). The belief stays - the wake's notice is built on it, above.
func TestAParkedOrEndedAgentsBarNamesNoMode(t *testing.T) {
	for _, state := range []string{rpc.StateParked, rpc.StateEnded} {
		bar := stripANSI(statusBar(Agent{Cwd: "/repos/one", State: state}, core.PermissionModeBypass, 120, 1))
		if strings.Contains(bar, "permissions") {
			t.Errorf("the bar of a %s agent names a mode: %q", state, bar)
		}
		if !strings.Contains(bar, "/repos/one") {
			t.Errorf("the bar of a %s agent lost its other facts: %q", state, bar)
		}
	}
	if bar := stripANSI(statusBar(Agent{Cwd: "/repos/one", State: rpc.StateIdle}, core.PermissionModeBypass, 120, 1)); !strings.Contains(bar, "permissions: bypass") {
		t.Errorf("the bar of a live agent no longer names its mode: %q", bar)
	}
}

// Under a colour profile the warning style renders even an empty segment as escape codes,
// so a mode that asks nothing (bypass; plan for an agent that opted in) left a separator and
// a coloured nothing at the end of a parked agent's bar.
func TestAParkedAgentsBarLeavesNoEmptyModeSegmentUnderColour(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0) // termenv.TrueColor, as TestTheStatusBarSaysBypassInWarningColour does
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })

	for _, mode := range []string{core.PermissionModeBypass, core.PermissionModePlan} {
		bar := statusBar(Agent{Cwd: "/repos/one", State: rpc.StateParked, BypassAvailable: true}, mode, 120, 1)
		if plain := stripANSI(bar); plain != "/repos/one" {
			t.Errorf("a parked agent believed to be in %s draws %q, want its path alone", mode, plain)
		}
		if strings.Contains(bar, warnStyle.Render("")) {
			t.Errorf("a parked agent believed to be in %s draws an empty warning-coloured segment: %q", mode, bar)
		}
	}
}

// The same through the fleet: the tile on the board draws the agent's own bar from
// the window's belief, which a park leaves standing.
func TestAParkedAgentsTileBarNamesNoMode(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModeBypass)
	ag, _ := a.fleet.Agent(id)
	if !strings.Contains(stripANSI(a.tile(ag, 70, 8, markNone)), "permissions: bypass") {
		t.Fatalf("the live tile does not name bypass, so this test would assert nothing:\n%s", stripANSI(a.tile(ag, 70, 8, markNone)))
	}
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: id, Name: ag.Name, State: rpc.StateParked, Dir: "/repos/one", BypassAvailable: true},
	}}})
	ag, _ = a.fleet.Agent(id)
	if ag.State != rpc.StateParked || ag.Cwd == "" {
		t.Fatalf("the report left the agent as %q in %q, so this test would assert nothing", ag.State, ag.Cwd)
	}
	if tile := stripANSI(a.tile(ag, 70, 8, markNone)); strings.Contains(tile, "permissions") {
		t.Errorf("the tile of a parked agent names a mode:\n%s", tile)
	}
}

// plan mode in a session started allowing bypass does not ask before most edits
// or commands (claude says so itself), so the bar says so for as long as it holds,
// in the warning colour, and says nothing of the kind for an agent that did not opt in.
func TestThePlanBarOfAnOptedInAgentSaysItWillNotAsk(t *testing.T) {
	prev := lipgloss.ColorProfile()
	lipgloss.SetColorProfile(0)
	t.Cleanup(func() { lipgloss.SetColorProfile(prev) })

	optedIn := statusBar(Agent{Cwd: "/repos/one", BypassAvailable: true}, core.PermissionModePlan, 160, 1)
	if !strings.Contains(stripANSI(optedIn), "permissions: plan (won't ask)") {
		t.Errorf("the opted-in agent's plan bar does not say it won't ask: %q", stripANSI(optedIn))
	}
	if !strings.Contains(optedIn, warnStyle.Render("permissions: plan (won't ask)")) {
		t.Errorf("the plan segment is not in the warning style: %q", optedIn)
	}
	ordinary := statusBar(Agent{Cwd: "/repos/one"}, core.PermissionModePlan, 160, 1)
	if strings.Contains(stripANSI(ordinary), "won't ask") || strings.Contains(ordinary, warnStyle.Render("permissions: plan")) {
		t.Errorf("an agent that did not opt in is warned about plan: %q", ordinary)
	}
}

// What the confirm names is what it moves, and it does not outlive what made it
// safe: a report that took the opt-in away, parked or ended the agent, or an ask
// that stopped it, closes it - so a cursor left on Bypass is never drawn again
// after a card has been answered.
func TestAConfirmIsClosedByAnythingThatMakesItStale(t *testing.T) {
	for _, tc := range []struct {
		name  string
		stale func(App, string) App
	}{
		{"the opt-in left the report", func(a App, id string) App { return a.withBypass(id, false) }},
		{"the agent parked", func(a App, id string) App { return a.reported(id, "", rpc.StateParked, true) }},
		{"the agent ended", func(a App, id string) App { return a.reported(id, "", rpc.StateEnded, true) }},
		{"the agent is stopped on an ask", func(a App, id string) App { return a.reported(id, core.PermissionModePlan, rpc.StateBlocked, true) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, id := bypassRoom(t, true)
			a = a.moved(id, core.PermissionModePlan)
			a, _ = pressFrames(t, a, tea.KeyShiftTab)
			a, _ = pressFrames(t, a, tea.KeyDown)
			a = tc.stale(a, id)
			if a.picker.Open() {
				t.Fatalf("the confirm is still open, cursor %d, after %s", a.picker.Cursor, tc.name)
			}
		})
	}
}

func TestAnAskThatArrivesClosesTheConfirmItInterrupted(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModePlan)
	a, _ = pressFrames(t, a, tea.KeyShiftTab)
	a, _ = pressFrames(t, a, tea.KeyDown)
	a = a.applyFrame(askFrame(id, "req-1"))
	if a.picker.Open() {
		t.Error("the confirm survived an ask in its agent's pane and would be drawn again, cursor on Bypass, once the card is answered")
	}
}

// ⌥↵ is a newline wherever the composer is, never a confirm.
func TestAltEnterDoesNotConfirmTheBypass(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModePlan)
	a, _ = pressFrames(t, a, tea.KeyShiftTab)
	a, _ = pressFrames(t, a, tea.KeyDown)
	next, cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyEnter, Alt: true})
	runEveryCmd(cmd)
	if got := bypassFramesIn(recorderOf(t, next).taken(t)); len(got) != 0 {
		t.Errorf("⌥↵ confirmed the bypass: %+v", got)
	}
}

// noAskChosen asks again at the door about every way the agent can have become
// one it must not move, independently of the report that closes a stale confirm:
// here the fleet changes under a confirm that is still open.
func TestAConfirmAtTheDoorRefusesAnAgentThatChangedUnderIt(t *testing.T) {
	for _, tc := range []struct {
		name    string
		state   string
		optedIn bool
	}{
		{"ended", rpc.StateEnded, true},
		{"parked", rpc.StateParked, true},
		{"stopped on an ask", rpc.StateBlocked, true},
		{"no longer opted in", rpc.StateIdle, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, id := bypassRoom(t, true)
			p := Picker{Word: noAskCommand, Mode: core.PermissionModeBypass, Targets: []string{id}, Names: []string{"kit"}, Options: []string{noAskNeverMind, noAskWords[core.PermissionModeBypass].option}, Cursor: 1}
			a.picker = p
			a.fleet = a.fleet.WithStatus(&rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
				{ID: id, Name: "kit", State: tc.state, BypassAvailable: tc.optedIn},
			}})
			_, cmd := a.noAskChosen(p)
			runEveryCmd(cmd)
			if got := bypassFramesIn(recorderOf(t, a).taken(t)); len(got) != 0 {
				t.Errorf("a confirm for an agent that is %s wrote %+v", tc.name, got)
			}
		})
	}
}

// The confirm moves the agent it names whatever the roster cursor does after it
// opened: nothing re-resolves the target at ↵.
func TestTheConfirmMovesTheAgentItNamesNotTheOneThePickIsOnNow(t *testing.T) {
	a, id := bypassRoom(t, true)
	a = a.moved(id, core.PermissionModePlan)
	a, _ = pressFrames(t, a, tea.KeyShiftTab)
	a, _ = pressFrames(t, a, tea.KeyDown)
	other := "s2"
	if id == "s2" {
		other = "s1"
	}
	a.roster.Selected = other
	a, frames := pressFrames(t, a, tea.KeyEnter)
	sent := bypassFramesIn(frames)
	if len(sent) != 1 || sent[0].SessionID != id {
		t.Errorf("the confirm opened for %s wrote %+v after the pick moved to %s", id, frames, other)
	}
}

// noAskStale on its own, one clause at a time: the report path above is also
// closed by other things that move when an agent parks or stops, so it cannot
// say which clause did the work.
func TestEachWayAConfirmGoesStaleClosesItOnItsOwn(t *testing.T) {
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
			a = a.confirmNoAsk(id, core.PermissionModeBypass)
			if got := a.noAskStale(); !got.picker.Open() {
				t.Fatal("a confirm for a healthy opted-in agent was closed")
			}
			a.fleet = a.fleet.WithStatus(&rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
				{ID: id, Name: "kit", State: tc.state, BypassAvailable: tc.optedIn},
			}})
			if a.noAskStale().picker.Open() {
				t.Errorf("a confirm for an agent that is %s stays open", tc.name)
			}
		})
	}
}
