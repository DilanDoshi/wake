package ui

// Only one menu is ever open over a pane: every opener, run over every other menu, leaves its own
// alone (BUG-112). The openers closed each other by hand-kept lists, and /search's left /prs out; they now
// call closeMenus, and a menu added to the App without a row here fails the guard below.

import (
	"maps"
	"reflect"
	"slices"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// oneMenu is a menu drawn over the composer: the App field that holds it, how it is opened and how it is told
// to be open.
type oneMenu struct {
	name   string
	field  string
	open   func(App) App
	up     func(App) bool
	yields bool // a late arrival (a reply, a listing): it gives way to a menu already up rather than taking its place
}

func oneMenus() []oneMenu {
	picker := func(a App) bool { return a.picker.Open() }
	return []oneMenu{
		{"/status", "statusUI", func(a App) App { a, _ = a.status(""); return a }, func(a App) bool { return a.statusUI.Open() }, false},
		{"/usage", "usageUI", func(a App) App { a, _ = a.usage(""); return a }, func(a App) bool { return a.usageUI.Up }, false},
		{"/prs", "prsUI", func(a App) App { a, _ = a.prs(""); return a }, func(a App) bool { return a.prsUI.Up }, false},
		{"/friends", "picker", func(a App) App { a, _ = a.friends(""); return a }, picker, false},
		{"/model", "picker", func(a App) App { return a.openPicker(modelCommand, []string{a.focus}) }, picker, false},
		{"a team's quit confirm", "picker", func(a App) App {
			a, _ = a.confirmTeamQuit("web", []core.Addressee{{ID: a.focus, Name: "pay-ledger"}})
			return a
		}, picker, false},
		{"a bypass confirm", "picker", func(a App) App { return a.confirmNoAsk(a.focus, core.PermissionModeBypass) }, picker, false},
		{"rewind", "rewind", func(a App) App {
			return a.rewindTargetsArrived(rpc.Frame{Kind: rpc.FrameRewindTargetsReply, SessionID: a.focus,
				RewindTargets: []rpc.RewindTarget{{UUID: "u1", Text: "first prompt"}}})
		}, func(a App) bool { return a.rewind.Open() }, true},
		{"/resume", "resumePicker", func(a App) App { return a.openResume(twoRows(), 0) }, func(a App) bool { return a.resumePicker.Open() }, false},
		{"/mcp", "mcpUI.menu", func(a App) App { a, _ = a.mcp(""); return a }, func(a App) bool { return a.mcpUI.menu.Open() }, false},
		{"/jump", "jumpPicker", func(a App) App { return a.openJump("") }, func(a App) bool { return a.jumpPicker.Open() }, false},
		{"/search", "searchBox", func(a App) App { return a.openSearch("") }, func(a App) bool { return a.searchBox.Open() }, false},
	}
}

// menusUp names the menus that read as open, one per field: the pickers share a slot, so are one menu.
func menusUp(a App) []string {
	var up []string
	for _, m := range oneMenus() {
		if m.up(a) && !contains(up, m.field) {
			up = append(up, m.field)
		}
	}
	return up
}

func TestOnlyOneMenuIsEverOpenWhicheverOpensOverWhichever(t *testing.T) {
	base := clickAgent(t, blueFleet(t, 200, 40), "s1") // pay-ledger, idle: a conversation every menu can open on
	for _, first := range oneMenus() {
		opened := first.open(base)
		if got := menusUp(opened); len(got) != 1 || got[0] != first.field {
			t.Fatalf("setup: %s opens %v over a bare pane, want its field %s alone", first.name, got, first.field)
		}
		for _, then := range oneMenus() {
			got := menusUp(then.open(opened))
			switch {
			case len(got) > 1:
				t.Errorf("%s opened over %s leaves %v up, want one menu", then.name, first.name, got)
			case len(got) == 1 && got[0] != then.field && !then.yields:
				t.Errorf("%s opened over %s leaves %v up, want its own %s", then.name, first.name, got, then.field)
			case len(got) == 0 && !then.yields:
				t.Errorf("%s opened over %s and nothing is up", then.name, first.name)
			}
		}
	}
}

// A view of the pane (/workflows, /wake-help) covers the composer's menus too: esc on it would uncover one still open.
func TestAViewOfThePaneClosesEveryMenuItWouldCover(t *testing.T) {
	base := clickAgent(t, blueFleet(t, 200, 40), "s1")
	for _, m := range oneMenus() {
		opened := m.open(base)
		if got := opened.openWorkflow(opened.focus, "t1"); !got.workflow.view.Open() || got.menuOpen() {
			t.Errorf("a workflow view over %s: view up %v, menus up %v", m.name, got.workflow.view.Open(), menusUp(got))
		}
		if got, _ := opened.openHelp(""); !got.help.view.Open() || got.menuOpen() {
			t.Errorf("the help view over %s: view up %v, menus up %v", m.name, got.help.view.Open(), menusUp(got))
		}
	}
}

// The away picker is a picker over the composer too: it opens over no other menu in main chat.
func TestTheAwayPickerOpensOverNoOtherMenu(t *testing.T) {
	base := said(absent(t, awayApp(t), awayAfter), "s1", "alex has news")
	for _, m := range oneMenus() {
		opened := m.open(base)
		if !m.up(opened) {
			continue // a menu that cannot open in main chat is no menu to open over
		}
		got, ok := opened.awayPicker()
		if !ok || got.picker.Word != awayCommand || len(menusUp(got)) != 1 {
			t.Errorf("the away picker over %s: opened %v, menus up %v", m.name, ok, menusUp(got))
		}
	}
}

// closeMenus takes down whatever menuOpen says is up: the two lists are one.
func TestCloseMenusClosesEveryMenuMenuOpenCounts(t *testing.T) {
	base := clickAgent(t, blueFleet(t, 200, 40), "s1")
	if base.menuOpen() {
		t.Fatal("setup: a bare pane reads as having a menu open")
	}
	for _, m := range oneMenus() {
		opened := m.open(base)
		if !opened.menuOpen() {
			t.Errorf("%s is up and menuOpen does not say so", m.name)
		}
		if closed := opened.closeMenus(); closed.menuOpen() || len(menusUp(closed)) != 0 {
			t.Errorf("closeMenus left %v up after %s", menusUp(closed), m.name)
		}
	}
}

// Every App field, or field of one, that reads as a menu over the composer - one with an Open() bool method or an Up flag - is a
// row above, or is named below with why it is not one. A new menu with no row would be one nothing closes.
func TestEveryMenuFieldOfTheAppIsHeldToTheOneMenuRule(t *testing.T) {
	notOverTheComposer := map[string]string{
		"board":         "takes the frame whole and closes on any key it does not claim (board.go), as the sidebar's search bar does",
		"workflow.view": "a view of the pane's own, closed by its own openers (workflowview.go), not drawn over the composer",
		"help.view":     "a view of the pane's own, like /workflows' (help.go)",
	}
	known := map[string]bool{}
	for _, m := range oneMenus() {
		known[m.field] = true
	}
	found := map[string]bool{}
	app := reflect.TypeOf(App{})
	for i := range app.NumField() {
		f := app.Field(i)
		if hasOpenOrUp(f.Type) {
			found[f.Name] = true
			continue
		}
		if f.Type.Kind() != reflect.Struct {
			continue
		}
		for j := range f.Type.NumField() { // one level down: mcpState.menu, workflowState.view, helpState.view
			if hasOpenOrUp(f.Type.Field(j).Type) {
				found[f.Name+"."+f.Type.Field(j).Name] = true
			}
		}
	}
	for path := range found {
		if _, named := notOverTheComposer[path]; !known[path] && !named {
			t.Errorf("App.%s reads as open or up and is in no row of oneMenus, nor named as no menu: nothing closes it when another opens", path)
		}
	}
	for _, path := range slices.Concat(slices.Collect(maps.Keys(notOverTheComposer)), slices.Collect(maps.Keys(known))) {
		if !found[path] {
			t.Errorf("%s is named here and is not an App field that reads as open or up", path)
		}
	}
}

// hasOpenOrUp is whether a field's type answers Open() bool or holds an Up bool.
func hasOpenOrUp(t reflect.Type) bool {
	if m, ok := t.MethodByName("Open"); ok && m.Type.NumIn() == 1 && m.Type.NumOut() == 1 && m.Type.Out(0).Kind() == reflect.Bool {
		return true
	}
	if t.Kind() != reflect.Struct {
		return false
	}
	f, ok := t.FieldByName("Up")
	return ok && f.Type.Kind() == reflect.Bool
}
