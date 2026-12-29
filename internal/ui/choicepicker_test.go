package ui

// The /model and /effort menus: the jump box's frame over the composer, a filter
// line, one row per model by version or per effort word, the agent's own ticked,
// and whatever is typed as a last row for a model nobody listed.

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// modelMenuApp is the room with the sidebar drawn and three agents, each at a model and
// a level of its own: s1 maya, s2 quinn, s3 rhea.
func modelMenuApp(t testing.TB, w, h int) App {
	t.Helper()
	fresh(t)
	st := rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "maya", State: rpc.StateIdle, Model: "claude-opus-5-5", ConfirmedModel: "Opus 5.5", Effort: "xhigh"},
		{ID: "s2", Name: "quinn", State: rpc.StateIdle, Model: "claude-sonnet-5-6", ConfirmedModel: "Sonnet 5.6 (default)", Effort: "medium"},
		{ID: "s3", Name: "rhea", State: rpc.StateIdle, Model: "claude-haiku-5-5", Effort: "low"},
	}}
	a := NewRoomApp(&recorder{}, Stream{}, nil).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st}).withSize(w, h)
	a.layout.ShowRoster = true
	return a.resizePanes()
}

// modelMenuWith is the fleet as one report now says it, the sidebar still drawn.
func modelMenuWith(a App, sessions ...rpc.SessionStatus) App {
	return a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Sessions: sessions}}).resizePanes()
}

// modelMenuOpened is /<word> typed in the conversation of the agent id.
func modelMenuOpened(t testing.TB, a App, id, word string) App {
	t.Helper()
	m, _ := typeAndSubmit(clickAgent(t, a, id), SlashPrefix+word)
	got := m.(App)
	if !got.picker.Open() || got.picker.Word != word {
		t.Fatalf("/%s did not open its menu in %s's pane", word, id)
	}
	return got
}

func modelMenuTyped(a App, s string) App { return jumpTyped(a, s) }

func modelMenuRows(a App) []string { return strings.Split(stripANSI(a.View()), "\n") }

// menuBoxRows is the frame from the menu's head down, the sidebar cut off: the banner
// above it names models too.
func menuBoxRows(t testing.TB, a App, word string) []string {
	t.Helper()
	rows := jumpPanes(a)
	at := rowHaving(rows, "choose "+word)
	if at < 0 {
		t.Fatalf("the menu has no head:\n%s", strings.Join(rows, "\n"))
	}
	return rows[at:]
}

// modelMenuOptions is what ↵ would send for each visible row, top to bottom.
func modelMenuOptions(a App) []string { return slices.Clone(a.picker.Options) }

func TestTheModelMenuListsEveryModelByVersionThenTheTwoAliases(t *testing.T) {
	a := modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", modelCommand)
	rows := menuBoxRows(t, a, modelCommand)
	want := []string{"Opus 5.6", "Opus 5.5", "Sonnet 5.6", "Sonnet 5.5", "Haiku 5.5", "Fable 5.2", "default", "opusplan"}
	at := -1
	for _, label := range want {
		i := rowHaving(rows, label)
		if i <= at {
			t.Fatalf("%q is on row %d, want it after row %d:\n%s", label, i, at, strings.Join(rows, "\n"))
		}
		at = i
	}
	for _, id := range core.ModelChoices {
		if rowHaving(rows, id) < 0 {
			t.Errorf("the menu never shows the id %q it sends", id)
		}
	}
	for _, gone := range []string{"sonnet[1m]", "type one…", "current:"} {
		if rowHaving(rows, gone) >= 0 {
			t.Errorf("the menu still draws %q", gone)
		}
	}
	if rowHaving(jumpPanes(a), "choose model · @maya · 8 of 8") < 0 || rowHaving(rows, "↵ choose") < 0 {
		t.Errorf("the box's head and key line are missing:\n%s", strings.Join(rows, "\n"))
	}
}

func TestTheEffortMenuListsTheSevenWordsInClaudesOrder(t *testing.T) {
	a := modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", effortCommand)
	rows := menuBoxRows(t, a, effortCommand)
	at := -1
	for _, level := range core.EffortCommands {
		i := rowHaving(rows, level)
		if i <= at {
			t.Fatalf("%q is on row %d, want it after row %d:\n%s", level, i, at, strings.Join(rows, "\n"))
		}
		at = i
	}
	if rowHaving(jumpPanes(a), "choose effort · @maya · 7 of 7") < 0 {
		t.Errorf("the head is missing:\n%s", strings.Join(rows, "\n"))
	}
}

// The agent's own row is ticked and under the cursor, read off the confirmed name
// where there is one and the init id where there is not; a name carrying
// "(default)" is the default row, whatever model it resolves to.
func TestTheModelMenuOpensOnAndTicksTheModelTheAgentIsOn(t *testing.T) {
	for _, tc := range []struct{ name, confirmed, id, want string }{
		{"confirmed name", "Opus 5.5", "claude-opus-5-5", "claude-opus-5-5"},
		{"the confirmed name beats a stale init id", "Sonnet 5.5", "claude-opus-5-5", "claude-sonnet-5-5"},
		{"init id alone", "", "claude-sonnet-5-6", "claude-sonnet-5-6"},
		{"init id with a window suffix", "", "claude-sonnet-5-6[1m]", "claude-sonnet-5-6"},
		{"the long-context note", "Opus 5.5 (1M context)", "", "claude-opus-5-5"},
		{"on the default alias", "Opus 5.5 (default)", "claude-opus-5-5", core.ModelDefault},
		{"on opusplan", "Opus in plan mode, else Sonnet", "", core.ModelOpusPlan},
		{"a model the menu does not list", "Some Future Model 9", "claude-future-9", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := modelMenuApp(t, 140, 44)
			a = modelMenuWith(a, rpc.SessionStatus{ID: "s1", Name: "maya", State: rpc.StateIdle, Model: tc.id, ConfirmedModel: tc.confirmed})
			m, _ := typeAndSubmit(clickAgent(t, a, "s1"), SlashPrefix+modelCommand)
			got := m.(App)
			if got.picker.Current != tc.want {
				t.Errorf("the current row is %q, want %q", got.picker.Current, tc.want)
			}
			ticks := strings.Count(stripANSI(got.picker.View(120)), "✔")
			switch {
			case tc.want == "" && ticks != 0, tc.want != "" && ticks != 1:
				t.Errorf("%d rows are ticked for current %q", ticks, tc.want)
			case tc.want != "" && got.picker.Options[got.picker.Cursor] != tc.want:
				t.Errorf("the cursor opened on %q, want the current %q", got.picker.Options[got.picker.Cursor], tc.want)
			case tc.want == "" && got.picker.Cursor != 0:
				t.Errorf("the cursor opened on row %d with no current row", got.picker.Cursor)
			}
		})
	}
}

func TestTheEffortMenuOpensOnAndTicksTheAgentsLevelAutoIncluded(t *testing.T) {
	for _, level := range core.EffortCommands {
		a := modelMenuApp(t, 140, 44)
		a = modelMenuWith(a, rpc.SessionStatus{ID: "s1", Name: "maya", State: rpc.StateIdle, Effort: level})
		m, _ := typeAndSubmit(clickAgent(t, a, "s1"), SlashPrefix+effortCommand)
		got := m.(App)
		if got.picker.Options[got.picker.Cursor] != level || got.picker.Current != level {
			t.Errorf("at %q the menu opened on %q (current %q)", level, got.picker.Options[got.picker.Cursor], got.picker.Current)
		}
		if ticks := strings.Count(stripANSI(got.picker.View(120)), "✔"); ticks != 1 {
			t.Errorf("at %q %d rows are ticked", level, ticks)
		}
	}
}

func TestSeveralTargetsClaimNoCurrentAndTheHeadCountsThem(t *testing.T) {
	a := modelMenuApp(t, 140, 44).openPicker(modelCommand, []string{"s1", "s2"})
	if a.picker.Current != "" || strings.Contains(stripANSI(a.picker.View(120)), "✔") {
		t.Errorf("a two-target menu ticked a row (current %q)", a.picker.Current)
	}
	if v := stripANSI(a.picker.View(120)); !strings.Contains(v, "choose model · 2 agents · 8 of 8") {
		t.Errorf("the head does not count the agents:\n%s", v)
	}
}

func TestTypingFiltersByLabelAndId(t *testing.T) {
	for _, tc := range []struct {
		word, typed string
		want        []string
	}{
		{modelCommand, "son", []string{"claude-sonnet-5-6", "claude-sonnet-5-5", "son"}},
		{modelCommand, "opus5.5", []string{"claude-opus-5-5", "opus5.5"}},
		{modelCommand, "SONNET 5.6", []string{"claude-sonnet-5-6", "SONNET 5.6"}},
		{modelCommand, "haiku", []string{"claude-haiku-5-5", "haiku"}},
		{modelCommand, "plan", []string{core.ModelOpusPlan, "plan"}},
		{modelCommand, "claude-opus-5-7", []string{"claude-opus-5-7"}},
		{effortCommand, "x", []string{"xhigh", "max"}},
		{effortCommand, "ul", []string{"ultracode"}},
		{effortCommand, "zzz", nil},
	} {
		t.Run(tc.word+" "+tc.typed, func(t *testing.T) {
			a := modelMenuTyped(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", tc.word), tc.typed)
			if got := modelMenuOptions(a); !slices.Equal(got, tc.want) {
				t.Errorf("typing %q leaves %v, want %v", tc.typed, got, tc.want)
			}
			if a.picker.Cursor != 0 {
				t.Errorf("typing left the cursor on row %d, want the best match", a.picker.Cursor)
			}
		})
	}
}

// What was typed is never ticked, even when it is the id the agent is on: that
// would be the same model twice.
func TestTheTypedRowIsNeverTicked(t *testing.T) {
	a := modelMenuTyped(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", modelCommand), "claude-opus-5-5")
	if ticks := strings.Count(stripANSI(a.picker.View(120)), "✔"); ticks != 1 {
		t.Errorf("%d rows are ticked, want the one listed row:\n%s", ticks, stripANSI(a.picker.View(120)))
	}
}

func TestBackspaceWidensTheFilterAndAnEmptyOneHasNoTypedRow(t *testing.T) {
	a := modelMenuTyped(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", modelCommand), "so")
	narrow := len(a.picker.Options)
	a, _ = pressKey(a, kmsg(tea.KeyBackspace))
	a, _ = pressKey(a, kmsg(tea.KeyBackspace))
	if len(a.picker.Options) != 8 {
		t.Errorf("an emptied filter lists %d rows (%d narrowed), want the 8 models and aliases with no typed row: %v", len(a.picker.Options), narrow, a.picker.Options)
	}
}

// The filter line edits as the jump box's does: the same keys, the same rules.
func TestTheFilterLineTakesTheJumpBoxsEditKeys(t *testing.T) {
	a := modelMenuTyped(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", modelCommand), "ab")
	a, _ = pressKey(a, kmsg(tea.KeyLeft))
	a = modelMenuTyped(a, "x")
	if a.picker.Query != "axb" || a.picker.Back != 1 {
		t.Errorf("a caret moved left then a typed letter gave %q with the caret %d from the end, want %q and 1", a.picker.Query, a.picker.Back, "axb")
	}
	a, _ = pressKey(a, kmsg(tea.KeyCtrlU))
	if a.picker.Query != "b" {
		t.Errorf("⌃U left %q, want what is right of the caret", a.picker.Query)
	}
}

func TestEnterSendsTheRowsIdAsOrdinaryText(t *testing.T) {
	for _, tc := range []struct {
		word  string
		downs int
		want  string
	}{
		{modelCommand, 2, "/model claude-sonnet-5-5"}, // from the current row, Opus 5.5
		{effortCommand, 1, "/effort max"},             // from the current row, xhigh
	} {
		a := modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", tc.word)
		for range tc.downs {
			a, _ = pressKey(a, kmsg(tea.KeyDown))
		}
		got, cmd := pressKey(a, kmsg(tea.KeyEnter))
		if got.picker.Open() {
			t.Errorf("%s: the menu is still up after ↵", tc.word)
		}
		f := sentFrame(t, got, cmd)
		if f.Kind != rpc.FrameSend || f.SessionID != "s1" || f.Text != tc.want {
			t.Errorf("%s: ↵ wrote %+v, want a send of %q to s1", tc.word, f, tc.want)
		}
	}
}

// What was sent is echoed in the conversation, as a typed line is: a level changed
// with nothing in the transcript is a session whose configuration has no history.
// A conversation alone in the window, so main chat is not on screen to show it instead.
func TestEnterEchoesWhatItSentInTheConversation(t *testing.T) {
	fresh(t)
	conn, sent := pipeClient(t)
	a := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(100, 30)
	m, _ := typeAndSubmit(a, SlashPrefix+modelCommand)
	got, cmd := pressKey(m.(App), kmsg(tea.KeyEnter))
	go func() { _ = runCmdQuietly(cmd) }()
	if f := awaitFrame(t, sent); f.Text != "/model claude-opus-5-6" {
		t.Fatalf("↵ wrote %q, want the first row's id", f.Text)
	}
	if view := stripANSI(got.View()); !strings.Contains(view, "/model claude-opus-5-6") {
		t.Errorf("the conversation does not show what was sent:\n%s", view)
	}
}

func TestEnterOnTheTypedRowSendsWhatWasTyped(t *testing.T) {
	a := modelMenuTyped(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", modelCommand), "claude-opus-5-7")
	got, cmd := pressKey(a, kmsg(tea.KeyEnter))
	if f := sentFrame(t, got, cmd); f.Text != "/model claude-opus-5-7" {
		t.Errorf("↵ on the typed row wrote %q, want %q", f.Text, "/model claude-opus-5-7")
	}
}

func TestEnterWithNothingMatchingKeepsTheMenuUpAndSendsNothing(t *testing.T) {
	a := modelMenuTyped(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", effortCommand), "zzz")
	got, cmd := pressKey(a, kmsg(tea.KeyEnter))
	if !got.picker.Open() {
		t.Error("↵ closed a menu with no row under the cursor")
	}
	if cmd != nil {
		if frames := recorderOf(t, got).taken(t); len(frames) != 0 {
			t.Errorf("↵ with no match wrote %+v", frames)
		}
	}
	if v := strings.Join(modelMenuRows(got), "\n"); !strings.Contains(v, `no effort matches "zzz"`) {
		t.Errorf("the box does not say nothing matches:\n%s", v)
	}
}

func TestEscClosesAndSendsNothingAndCtrlCParksTheAgentInFront(t *testing.T) {
	a := modelMenuOpened(t, modelMenuApp(t, 140, 44), "s2", modelCommand)
	if got, _ := pressKey(a, kmsg(tea.KeyEsc)); got.picker.Open() {
		t.Error("esc left the menu up")
	}
	got, cmd := pressKey(a, kmsg(tea.KeyCtrlC))
	if got.picker.Open() {
		t.Error("⌃C left the menu up")
	}
	if f := sentFrame(t, got, cmd); f.Kind != rpc.FramePark || f.SessionID != "s2" {
		t.Errorf("⌃C wrote %s for %q, want a park of s2", f.Kind, f.SessionID)
	}
}

// It is a search box: a key it does not own is swallowed, never typed into the
// composer and never moving the keys to another pane under it.
func TestEveryOtherKeyIsSwallowedWhileTheMenuIsUp(t *testing.T) {
	a := modelMenuTyped(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s2", effortCommand), "h")
	for _, k := range []tea.KeyMsg{kmsg(tea.KeyTab), kmsg(tea.KeyShiftTab), kmsg(tea.KeyCtrlY), kmsg(tea.KeyCtrlW), kmsg(tea.KeyCtrlQ), kmsg(tea.KeyCtrlF)} {
		next, _ := pressKey(a, k)
		if !next.picker.Open() || next.focus != "s2" {
			t.Errorf("%v closed the menu or moved the keys to %q", k.Type, next.focus)
		}
		if v := next.composer().Value(); v != "" {
			t.Errorf("%v reached the composer: %q", k.Type, v)
		}
	}
}

// Its height is the list's, not the matches': typing moves nothing above or below it.
func TestTheBoxKeepsItsHeightAsTheFilterNarrows(t *testing.T) {
	for _, word := range []string{modelCommand, effortCommand} {
		a := modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", word)
		height := func(a App) int { return lipgloss.Height(a.picker.View(100)) }
		full := height(a)
		for _, typed := range []string{"s", "so", "son", "zzz"} {
			a = modelMenuTyped(a, typed[len(typed)-1:])
			if h := height(a); h != full {
				t.Errorf("%s: after %q the box is %d rows, want the %d it opened with", word, typed, h, full)
			}
		}
	}
}

// The box never pushes the frame past the window, the row ↵ sends is drawn at
// every size, and a pane with no row for it refuses to open it.
func TestTheMenuFitsEverySizeAndAlwaysDrawsTheCursorsRow(t *testing.T) {
	compact, refused := 0, 0
	for _, word := range []string{modelCommand, effortCommand} {
		for _, w := range []int{70, 100, 140, 200} {
			for h := 6; h <= 46; h++ {
				base := modelMenuApp(t, w, h)
				a := base.openPicker(word, []string{"s1"})
				if base.paneRoom() < 1 {
					refused++
					if a.picker.Open() {
						t.Fatalf("%s %dx%d: the menu opened in a pane with no row for it", word, w, h)
					}
					continue
				}
				if base.paneRoom() < jumpChrome+1 {
					compact++
				}
				a = modelMenuTyped(a, map[string]string{modelCommand: "s", effortCommand: "e"}[word]) // both leave several rows
				for step := range 3 {
					if got := lipgloss.Height(a.View()); got > h {
						t.Fatalf("%s %dx%d: the frame is %d rows tall", word, w, h, got)
					}
					rows := jumpPanes(a)
					row := a.picker.visible()[a.picker.Cursor]
					if base.boxRoom() == 1 {
						// The row alone: it is the one right over the composer, not a name the
						// banner above happens to share.
						c := -1
						for i, r := range rows {
							if strings.Contains(r, "╭") {
								c = i
							}
						}
						if c < 1 || !strings.Contains(rows[c-1], row.Label) {
							t.Fatalf("%s %dx%d: the row over the composer is not the cursor's %q:\n%s", word, w, h, row.Label, strings.Join(rows, "\n"))
						}
					}
					top := max(rowHaving(rows, "⌕"), 0) // the banner above names models too
					rows = rows[top:]
					if rowHaving(rows, row.Label) < 0 {
						t.Fatalf("%s %dx%d at row %d: the cursor's row %q is not drawn:\n%s", word, w, h, step, row.Label, strings.Join(rows, "\n"))
					}
					if base.paneRoom() >= jumpChrome+1 && rowHaving(rows, "↑↓") < 0 {
						t.Fatalf("%s %dx%d: the box's foot is clipped:\n%s", word, w, h, strings.Join(rows, "\n"))
					}
					a, _ = pressKey(a, kmsg(tea.KeyDown))
				}
			}
		}
	}
	if compact == 0 || refused == 0 {
		t.Errorf("the sweep met %d compact and %d refused sizes: both paths must be exercised", compact, refused)
	}
}

func TestAResizeThatLeavesNoRoomClosesTheMenu(t *testing.T) {
	a := modelMenuOpened(t, modelMenuApp(t, 140, 40), "s1", modelCommand)
	a = a.withSize(140, 7).resizePanes()
	a, _ = pressKey(a, kmsg(tea.KeyDown))
	if a.picker.Open() {
		t.Error("the menu is still up in a pane with no row for it")
	}
}

// Held to the recording: every id offered is one a real claude switched to, under
// the name the status bar draws for it.
func TestEveryModelChoiceIsOneTheRecordingSwitchedTo(t *testing.T) {
	recorded := recordedModelSwitches(t)
	for _, id := range core.ModelChoices {
		name, ok := recorded[id]
		if !ok {
			t.Errorf("%s was never switched to in the recording", id)
			continue
		}
		if got := modelName(id, 0); got != name {
			t.Errorf("the status bar draws %s as %q; claude says %q", id, got, name)
		}
	}
}

// recordedModelSwitches pairs each "Set model to `Name`" reply with the id the next
// init frame reports (an init opens every command, so it shows the model the
// previous one set).
func recordedModelSwitches(t *testing.T) map[string]string {
	t.Helper()
	body, err := os.ReadFile("../../testdata/stream/model-switch-2-1-358.jsonl")
	if err != nil {
		t.Fatalf("read the recording: %v", err)
	}
	type frame struct {
		Type, Subtype, Model string
		Message              struct{ Content []struct{ Text string } }
	}
	var frames []frame
	for _, line := range strings.Split(strings.TrimSpace(string(body)), "\n") {
		var f frame
		if err := json.Unmarshal([]byte(line), &f); err != nil {
			t.Fatalf("decode a recorded frame: %v", err)
		}
		frames = append(frames, f)
	}
	out := map[string]string{}
	for i, f := range frames {
		if f.Type != "assistant" || len(f.Message.Content) == 0 {
			continue
		}
		rest, ok := strings.CutPrefix(f.Message.Content[0].Text, "Set model to `")
		name, _, found := strings.Cut(rest, "`")
		if !ok || !found {
			continue
		}
		for _, next := range frames[i+1:] {
			if next.Type == "system" && next.Subtype == "init" {
				// The first reply to an id names it; the alias replies after it
				// (default, opusplan) resolve to ids already seen.
				if _, seen := out[next.Model]; !seen {
					out[next.Model] = name
				}
				break
			}
		}
	}
	return out
}

// `@who /model` in main chat aims the menu at that agent: the head names it, its own
// row is ticked, and what ↵ sends goes to it and is echoed in main chat.
func TestTheMenuCanBeAimedFromMainChat(t *testing.T) {
	a := modelMenuApp(t, 140, 44)
	m, _ := typeAndSubmit(a, "@quinn "+SlashPrefix+modelCommand)
	got := m.(App)
	if !got.picker.Open() || !slices.Equal(got.picker.Targets, []string{"s2"}) {
		t.Fatalf("the menu is not aimed at quinn: open %v, targets %v", got.picker.Open(), got.picker.Targets)
	}
	if got.picker.Current != core.ModelDefault {
		t.Errorf("quinn is on the default alias (%q) and the menu ticks %q", "Sonnet 5.6 (default)", got.picker.Current)
	}
	if rowHaving(jumpPanes(got), "choose model · @quinn · 8 of 8") < 0 {
		t.Errorf("the head does not name quinn:\n%s", strings.Join(jumpPanes(got), "\n"))
	}
	got, _ = pressKey(got, kmsg(tea.KeyUp)) // from default to Fable 5.2
	after, cmd := pressKey(got, kmsg(tea.KeyEnter))
	if f := sentFrame(t, after, cmd); f.SessionID != "s2" || f.Text != "/model claude-fable-5-2" {
		t.Errorf("↵ wrote %q to %q, want /model claude-fable-5-2 to s2", f.Text, f.SessionID)
	}
	if rowHaving(modelMenuRows(after), "@quinn /model claude-fable-5-2") < 0 {
		t.Errorf("main chat does not show what was sent:\n%s", strings.Join(modelMenuRows(after), "\n"))
	}
}

// A permission ask that lands while the box is up is the pane's to answer only once
// the box is gone: its letters are the box's (the resume picker's rule, and the
// reason it is read above the card), so `a` types and ↵ chooses a model.
func TestTheModelMenuOverACardDoesNotSettleIt(t *testing.T) {
	a := blockedPane(t).openPicker(modelCommand, []string{"s2"})
	if !a.picker.Open() {
		t.Fatal("the menu did not open over the pane that holds a card")
	}
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'a'}})
	if a.picker.Query != "a" {
		t.Fatalf("the box did not take %q (query %q): the card took it to arm the permission", "a", a.picker.Query)
	}
	next, cmd := pressKey(a, kmsg(tea.KeyEnter))
	f := sentFrame(t, next, cmd)
	if f.Kind == rpc.FrameAllow || f.Kind == rpc.FrameDeny {
		t.Fatalf("↵ over the box settled the permission card (%s)", f.Kind)
	}
	if f.Kind != rpc.FrameSend || !strings.HasPrefix(f.Text, "/model ") {
		t.Errorf("↵ wrote %s %q, want a /model send", f.Kind, f.Text)
	}
}

// The box is drawn under the card, with the rows the card leaves; a pane the card
// leaves no row refuses it, and one a card shrinks to nothing closes it - the jump
// box's rules.
func TestTheMenuUnderACardFitsEverySize(t *testing.T) {
	opened, refused := 0, 0
	for _, w := range []int{100, 200} {
		for h := 8; h <= 40; h++ {
			base := blockedPane(t).withSize(w, h)
			a := base.openPicker(modelCommand, []string{"s2"})
			room := base.boxRoom()
			if (room >= 1) != a.picker.Open() {
				t.Fatalf("%dx%d: %d rows left by the card but the menu is open: %v", w, h, room, a.picker.Open())
			}
			if room < 1 {
				refused++
				continue
			}
			opened++
			if got := lipgloss.Height(a.View()); got > h {
				t.Fatalf("%dx%d: the frame is %d rows tall", w, h, got)
			}
			if room >= jumpChrome+1 && rowHaving(modelMenuRows(a), "─ choose") < 0 {
				t.Fatalf("%dx%d: the box is not drawn under the card:\n%s", w, h, strings.Join(modelMenuRows(a), "\n"))
			}
			if rowHaving(modelMenuRows(a), "⚠ sydney") < 0 {
				t.Fatalf("%dx%d: the card is gone:\n%s", w, h, strings.Join(modelMenuRows(a), "\n"))
			}
		}
	}
	if opened == 0 || refused == 0 {
		t.Errorf("the sweep opened the menu %d times and refused it %d: both must happen", opened, refused)
	}
}

// What was typed is trimmed: a trailing space is not part of the model's name.
func TestTheTypedRowIsTrimmed(t *testing.T) {
	a := modelMenuTyped(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", modelCommand), "claude-opus-5-7 ")
	got, cmd := pressKey(a, kmsg(tea.KeyEnter))
	if f := sentFrame(t, got, cmd); f.Text != "/model claude-opus-5-7" {
		t.Errorf("↵ wrote %q, want the id without its trailing space", f.Text)
	}
	b := modelMenuTyped(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", modelCommand), "x")
	b, _ = pressKey(b, kmsg(tea.KeyBackspace))
	b = modelMenuTyped(b, " ")
	if len(b.picker.Options) != 8 {
		t.Errorf("a filter of nothing but a space left %v, want the 8 rows and no typed row", b.picker.Options)
	}
}

// A label wider than its column is cut; the ones the menus offer fit it whole.
func TestEveryMenuLabelFitsItsColumn(t *testing.T) {
	for _, word := range []string{modelCommand, effortCommand} {
		for _, r := range choiceRowsOf(word) {
			if w := lipgloss.Width(r.Label); w > choiceLabelCol {
				t.Errorf("%s's label %q is %d cells in a %d-cell column", word, r.Label, w, choiceLabelCol)
			}
		}
	}
}

// The names claude gives a session on opusplan and on the default alias are the ones the
// tick reads: the bare /model replies after each, in the recording.
func TestTheNamesTheTickReadsAreTheOnesClaudeReplied(t *testing.T) {
	body, err := os.ReadFile("../../testdata/stream/model-switch-2-1-358.jsonl")
	if err != nil {
		t.Fatalf("read the recording: %v", err)
	}
	if !strings.Contains(string(body), "Current model: `"+opusPlanName+"`") {
		t.Errorf("the recording has no bare /model reply naming opusplan %q", opusPlanName)
	}
	if !regexp.MustCompile("Current model: `[^`]+" + regexp.QuoteMeta(defaultNote) + "`").Match(body) {
		t.Errorf("the recording has no bare /model reply carrying %q", defaultNote)
	}
}

// The head counts what matches, of the list: the typed row is no match, so it cannot
// push the count past the total ("9 of 8").
func TestTheHeadCountsMatchesNotTheTypedRow(t *testing.T) {
	a := modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", modelCommand)
	for typed, want := range map[string]string{"a": "choose model · @maya · 8 of 8", "son": "choose model · @maya · 2 of 8", "zzz": "choose model · @maya · 0 of 8"} {
		got := modelMenuTyped(a, typed)
		if view := stripANSI(got.picker.View(120)); !strings.Contains(view, want) {
			t.Errorf("typing %q: the head is not %q:\n%s", typed, want, view)
		}
	}
}

// An agent that has told Wake nothing yet (a fresh spawn before its init) is on no row:
// an empty name must not match a row that has none of its own.
func TestAnAgentWithNoModelYetTicksNothing(t *testing.T) {
	a := clickAgent(t, jumpApp(t, 140, 44, jumpSpec{name: "maya"}), "s1")
	m, _ := typeAndSubmit(a, SlashPrefix+modelCommand)
	got := m.(App)
	if !got.picker.Open() || got.picker.Current != "" || strings.Contains(stripANSI(got.picker.View(120)), "✔") {
		t.Errorf("a menu for an agent whose model is unknown ticks %q", got.picker.Current)
	}
}

// ⌃C parks even in a pane the box has no room in: its first press must visibly do
// something (resumePickerKey's reasoning), before any check that closes the box.
func TestCtrlCParksEvenWhenTheWindowLeftNoRoom(t *testing.T) {
	a := modelMenuOpened(t, modelMenuApp(t, 140, 40), "s1", modelCommand)
	a = a.withSize(140, 7).resizePanes()
	if a.boxRoom() >= 1 {
		t.Fatal("the window still has room for the box")
	}
	got, cmd := pressKey(a, kmsg(tea.KeyCtrlC))
	if f := sentFrame(t, got, cmd); f.Kind != rpc.FramePark || f.SessionID != "s1" {
		t.Errorf("⌃C wrote %s for %q, want a park of s1", f.Kind, f.SessionID)
	}
}

// Every key the jump box's filter line edits with edits this one's, not only ⌃U.
func TestTheFilterLineTakesEveryEditKey(t *testing.T) {
	for _, tc := range []struct {
		name  string
		keys  []tea.KeyType
		query string
		back  int
	}{
		{"Home", []tea.KeyType{tea.KeyHome}, "abc", 3},
		{"End after Home", []tea.KeyType{tea.KeyHome, tea.KeyEnd}, "abc", 0},
		{"Delete right of the caret", []tea.KeyType{tea.KeyLeft, tea.KeyLeft, tea.KeyDelete}, "ac", 1},
		{"⌃H as backspace", []tea.KeyType{tea.KeyCtrlH}, "ab", 0},
		{"⌃K to the end", []tea.KeyType{tea.KeyLeft, tea.KeyLeft, tea.KeyCtrlK}, "a", 0},
		{"→ back to the end", []tea.KeyType{tea.KeyLeft, tea.KeyRight}, "abc", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := modelMenuTyped(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", modelCommand), "abc")
			for _, k := range tc.keys {
				a, _ = pressKey(a, kmsg(k))
			}
			if a.picker.Query != tc.query || a.picker.Back != tc.back {
				t.Errorf("got %q with the caret %d from the end, want %q and %d", a.picker.Query, a.picker.Back, tc.query, tc.back)
			}
		})
	}
}

// A box with fewer rows than the list says how many lie either side of its window.
func TestTheKeyLineCountsWhatTheWindowHides(t *testing.T) {
	a := modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", effortCommand)
	p := a.picker
	p.room = jumpChrome + 3 // three rows of seven
	p.Cursor = 0
	if v := stripANSI(p.View(100)); !strings.Contains(v, "+4 below") || strings.Contains(v, "above") {
		t.Errorf("at the top the foot should say +4 below only:\n%s", v)
	}
	p.Cursor = 3
	if v := stripANSI(p.View(100)); !strings.Contains(v, "+2 above · +2 below") {
		t.Errorf("in the middle the foot should say +2 above · +2 below:\n%s", v)
	}
	p.Cursor = 6
	if v := stripANSI(p.View(100)); !strings.Contains(v, "+4 above") || strings.Contains(v, "below") {
		t.Errorf("at the end the foot should say +4 above only:\n%s", v)
	}
}

// Each menu says what its filter line takes: /model alone takes an id nobody listed.
func TestTheFilterLineHintSaysWhatItTakes(t *testing.T) {
	const idHint = "or an id to send as typed"
	if v := stripANSI(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", modelCommand).picker.View(100)); !strings.Contains(v, idHint) {
		t.Errorf("the /model box does not say it takes an id:\n%s", v)
	}
	v := stripANSI(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", effortCommand).picker.View(100))
	if !strings.Contains(v, choiceHint) || strings.Contains(v, idHint) {
		t.Errorf("the /effort box's hint is wrong (it has no typed row):\n%s", v)
	}
}

// A row found by its label and again by its id counts as the better of the two: `opus`
// finds Opus 5.6 by its label's start and its id's middle, and opusplan by both starts,
// so the versions - listed first - stay ahead of it.
func TestARowRanksByItsBestMatch(t *testing.T) {
	a := modelMenuTyped(modelMenuOpened(t, modelMenuApp(t, 140, 44), "s1", modelCommand), "opus")
	if want := []string{"claude-opus-5-6", "claude-opus-5-5", core.ModelOpusPlan, "opus"}; !slices.Equal(modelMenuOptions(a), want) {
		t.Errorf("typing opus leaves %v, want %v", modelMenuOptions(a), want)
	}
}

// The two-row form: the query and count over the row ↵ sends.
func TestTheTwoRowFormShowsTheCountOverTheRow(t *testing.T) {
	for h := 6; h <= 20; h++ {
		base := modelMenuApp(t, 100, h)
		if base.boxRoom() != 2 {
			continue
		}
		a := modelMenuTyped(base.openPicker(modelCommand, []string{"s1"}), "son")
		rows := jumpPanes(a)
		c := -1
		for i, r := range rows {
			if strings.Contains(r, "╭") {
				c = i
			}
		}
		if c < 2 || !strings.Contains(rows[c-2], "⌕ son · 2 of 8") || !strings.Contains(rows[c-1], "Sonnet 5.6") {
			t.Fatalf("height %d (room 2): not the count over the row:\n%s", h, strings.Join(rows, "\n"))
		}
		return
	}
	t.Fatal("no height leaves the box exactly two rows")
}

// What was sent marks the turn as sent from this pane, so its answer is the pane's.
func TestEnterMarksTheTurnAsSentFromTheConversation(t *testing.T) {
	fresh(t)
	conn, sent := pipeClient(t)
	a := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(100, 30)
	m, _ := typeAndSubmit(a, SlashPrefix+effortCommand)
	got, cmd := pressKey(m.(App), kmsg(tea.KeyEnter))
	go func() { _ = runCmdQuietly(cmd) }()
	awaitFrame(t, sent)
	if !got.fleet.inDM("s1") {
		t.Error("the turn is not marked as sent from alex's conversation")
	}
}
