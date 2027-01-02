package ui

// The picker, from the outside: what opens one, what it is aimed at, and what
// it sends.

import (
	"slices"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// The reported case: a bare command at an agent draws the menu claude cannot
// draw headless, rather than sending a line whose only reply is a usage string.
func TestABareCommandDrawsTheMenuInsteadOfSendingIt(t *testing.T) {
	for word := range bareOnlyCommands {
		t.Run(word, func(t *testing.T) {
			fresh(t)
			conn, sent := pipeClient(t)
			a := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(160, 30)

			m, cmd := typeAndSubmit(a, SlashPrefix+word)
			got := m.(App)
			if !got.picker.Open() {
				t.Fatalf("/%s did not open a picker", word)
			}
			if got.picker.Word != word {
				t.Errorf("the picker answers %q, want %q", got.picker.Word, word)
			}
			if len(got.picker.Options) == 0 {
				t.Errorf("/%s opened a picker with nothing to choose", word)
			}
			// And nothing went to the agent: the whole point is that the bare
			// form never reaches it.
			if cmd != nil {
				go func() { _ = runCmdQuietly(cmd) }()
				select {
				case f := <-sent:
					t.Errorf("/%s wrote %+v; the bare form is Wake's and must not reach the agent", word, f)
				default:
				}
			}
		})
	}
}

// The fence, stated as behaviour: a draft with an argument is a message and
// reaches the agent byte for byte, exactly as it did before this layer existed.
func TestACommandWithAnArgumentIsNotTakenAtAll(t *testing.T) {
	for _, text := range []string{
		SlashPrefix + effortCommand + " " + core.EffortMax,
		SlashPrefix + effortCommand + " " + core.EffortUltracode,
		SlashPrefix + modelCommand + " opus",
		SlashPrefix + effortCommand + " nonsense",
	} {
		t.Run(text, func(t *testing.T) {
			fresh(t)
			conn, sent := pipeClient(t)
			a := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(160, 30)

			m, cmd := typeAndSubmit(a, text)
			if m.(App).picker.Open() {
				t.Fatalf("%q opened a picker; only the bare form is Wake's", text)
			}
			go func() { _ = runCmdQuietly(cmd) }()
			f := awaitFrame(t, sent)
			if f.Kind != rpc.FrameSend || f.Text != text {
				t.Errorf("submitting %q wrote %+v, want a FrameSend carrying it unchanged", text, f)
			}
		})
	}
}

// Confirming builds the command and sends it as ordinary text - the same line a
// person types, down the path daemon.noteEffort already watches.
func TestConfirmingSendsTheChosenCommandAsOrdinaryText(t *testing.T) {
	fresh(t)
	conn, sent := pipeClient(t)
	a := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(160, 30)

	m, _ := typeAndSubmit(a, SlashPrefix+effortCommand)
	got := m.(App)
	// Down two rows, so the choice is not whatever happened to be first.
	got, _ = pressKey(got, tea.KeyMsg{Type: tea.KeyDown})
	got, _ = pressKey(got, tea.KeyMsg{Type: tea.KeyDown})
	want := SlashPrefix + effortCommand + " " + got.picker.Options[got.picker.Cursor]

	after, cmd := pressKey(got, tea.KeyMsg{Type: tea.KeyEnter})
	if after.picker.Open() {
		t.Error("the picker is still up after a choice was confirmed")
	}
	go func() { _ = runCmdQuietly(cmd) }()
	f := awaitFrame(t, sent)
	if f.Kind != rpc.FrameSend || f.Text != want {
		t.Errorf("confirming wrote %+v, want a FrameSend carrying %q", f, want)
	}
}

// Escape takes it down and sends nothing.
func TestEscapeClosesThePickerAndSendsNothing(t *testing.T) {
	fresh(t)
	conn, sent := pipeClient(t)
	a := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(160, 30)

	m, _ := typeAndSubmit(a, SlashPrefix+modelCommand)
	after, cmd := pressKey(m.(App), tea.KeyMsg{Type: tea.KeyEsc})
	if after.picker.Open() {
		t.Fatal("esc left the picker up")
	}
	if cmd != nil {
		go func() { _ = runCmdQuietly(cmd) }()
	}
	select {
	case f := <-sent:
		t.Errorf("esc wrote %+v; cancelling sends nothing", f)
	default:
	}
}

// The direct regression for the finding that made Picker its own type.
//
// Cards.Reconcile rebuilds the open set from every fleet report and drops what
// is absent; a picker has no request id and is in no report, so a picker held
// there would be deleted by the next status push - which lands whenever any of
// thirty agents changes state.
func TestAPickerSurvivesAStatusPush(t *testing.T) {
	fresh(t)
	conn, _ := pipeClient(t)
	a := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(160, 30)

	m, _ := typeAndSubmit(a, SlashPrefix+effortCommand)
	got := m.(App)
	if !got.picker.Open() {
		t.Fatal("no picker to push against")
	}
	got = got.withAgents("alex", "sydney")
	if !got.picker.Open() {
		t.Fatal("a status push deleted the picker. It is not a Card for exactly this reason - " +
			"Cards.Reconcile drops what the fleet report does not name, and a picker is in no report")
	}
}

// A second picker replaces the first rather than stacking: it is somebody
// changing their mind, not a second question. (The /model and /effort menus are
// search boxes that hold every key, so the second is opened by a Wake path, not typed.)
func TestASecondPickerReplacesTheFirst(t *testing.T) {
	fresh(t)
	conn, _ := pipeClient(t)
	a := dmApp(conn, Stream{}, "s1", "alex").withAgents("alex").withSize(160, 30)

	a = a.openPicker(effortCommand, []string{"s1"}).openPicker(modelCommand, []string{"s1"})
	if got := a.picker.Word; got != modelCommand {
		t.Errorf("the picker answers %q after a second one, want %q", got, modelCommand)
	}
}

// Several targets have no single current value, so nothing is claimed: a
// broadcast /effort configures many sessions that may each be at a different
// level, and a menu naming one of them would be naming the wrong one for the rest.
func TestTheMenuClaimsNoCurrentAcrossSeveralTargets(t *testing.T) {
	fresh(t)
	conn, _ := pipeClient(t)
	a := dmApp(conn, Stream{}, "s1", "alex").withSize(160, 30)
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "alex", State: rpc.StateIdle, Effort: "xhigh"},
		{ID: "s2", Name: "sydney", State: rpc.StateIdle, Effort: "low"},
	}}})
	a = a.openPicker(effortCommand, []string{"s1", "s2"})
	if a.picker.Current != "" {
		t.Errorf("a two-target effort menu claimed a current level %q", a.picker.Current)
	}
}

// Every word Wake claims has something to offer, held as a bijection so the two
// cannot drift.
func TestEveryBareOnlyCommandHasOptions(t *testing.T) {
	if len(bareOnlyCommands) != bareOnlyCommandCount {
		t.Fatalf("Wake claims %d bare commands and the count says %d: one added without looking at the "+
			"recording rule is a word taken from claude on an assertion",
			len(bareOnlyCommands), bareOnlyCommandCount)
	}
	for word := range bareOnlyCommands {
		if len(choiceRowsOf(word)) == 0 {
			t.Errorf("%q is claimed and offers nothing, so it opens an empty menu", word)
		}
	}
}

// The options are core's own, not a second list beside them, and the model menu has
// no row for a typed id until one is typed.
func TestThePickerOffersTheVocabularyCoreHolds(t *testing.T) {
	ids := func(word string) []string {
		var out []string
		for _, r := range choiceRowsOf(word) {
			out = append(out, r.ID)
		}
		return out
	}
	if got := ids(effortCommand); !slices.Equal(got, core.EffortCommands) {
		t.Errorf("the effort picker offers %v, want %v", got, core.EffortCommands)
	}
	want := append(slices.Clone(core.ModelChoices), core.ModelMenuAliases...)
	if got := ids(modelCommand); !slices.Equal(got, want) {
		t.Errorf("the model picker offers %v, want %v", got, want)
	}
}

// Every alias the menu lists has a note and every effort word has one: a row with
// nothing beside it is a row somebody forgot.
func TestEveryMenuRowHasWordsBesideIt(t *testing.T) {
	for _, alias := range core.ModelMenuAliases {
		if menuAliases[alias].Detail == "" {
			t.Errorf("the menu alias %q has no note", alias)
		}
	}
	for _, level := range core.EffortCommands {
		if effortNotes[level] == "" {
			t.Errorf("the effort word %q has no note", level)
		}
	}
}

func contains(items []string, want string) bool {
	for _, item := range items {
		if item == want {
			return true
		}
	}
	return false
}

// A menu keeps the bare arrows and hands back the ⌥ ones, as a question card does: ⌥↑ and ⌥↓ are prompt
// history (the legend says so), not a menu's cursor, and the menu goes, so a recalled draft does not hand its
// ↵ to it (BUG-10's residue, BUG-114).
func TestAnAltArrowIsPromptHistoryNotAMenusCursor(t *testing.T) {
	for _, menu := range []struct {
		name string
		open func(App) App
	}{
		{"/friends", func(a App) App { a, _ = a.friends(""); return a }},
		{"a team's quit confirm", func(a App) App {
			a, _ = a.confirmTeamQuit("web", []core.Addressee{{ID: "s1", Name: "alex"}})
			return a
		}},
		{"a bypass confirm", func(a App) App { return a.confirmNoAsk("s1", core.PermissionModeBypass) }},
	} {
		for _, tc := range []struct {
			key  string
			t    tea.KeyType
			want string
		}{{"⌥↑", tea.KeyUp, "the second thing"}, {"⌥↓", tea.KeyDown, ""}} {
			a := menu.open(spokenApp(t, "the first thing", "the second thing")).movePicker(1)
			if !a.picker.Open() || a.picker.Cursor != 1 {
				t.Fatalf("setup: %s is %+v", menu.name, a.picker)
			}

			got, _ := pressKey(a, alt(tc.t))

			if got.picker.Open() || got.composer().Value() != tc.want {
				t.Errorf("%s over %s left it open (%v, cursor %d) and %q in the draft, want it gone and %q (history) there",
					tc.key, menu.name, got.picker.Open(), got.picker.Cursor, got.composer().Value(), tc.want)
			}
		}
		// The bare arrow is still the menu's own.
		a := menu.open(spokenApp(t, "the first thing"))
		if got, _ := pressKey(a, tea.KeyMsg{Type: tea.KeyDown}); !got.picker.Open() || got.picker.Cursor != 1 {
			t.Errorf("↓ over %s left %+v, want the menu up with its cursor moved", menu.name, got.picker)
		}
	}
}

// The away picker is one of the menus a picker serves, and gives the ⌥ arrows back too.
func TestAnAltArrowOverTheAwayPickerIsHistoryToo(t *testing.T) {
	a := said(absent(t, awayApp(t), awayAfter), "s1", "alex has news")
	a, _ = a.away("")
	if !a.picker.Open() || a.picker.Word != awayCommand {
		t.Fatalf("setup: the away picker is %+v", a.picker)
	}
	for _, key := range []tea.KeyType{tea.KeyUp, tea.KeyDown} {
		if got, _ := pressKey(a, alt(key)); got.picker.Open() {
			t.Errorf("%v over the away picker left it open: it is prompt history", key)
		}
	}
}
