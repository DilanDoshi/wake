package ui

// The /model and /effort menus: the jump box's frame (querybox.go) over the
// composer, a filter line, and one row per model by version or per effort word,
// the one the agent is on ticked and under the cursor. ↵ sends `/model <id>` or
// `/effort <level>` as the text it is, and the daemon's probe confirms it.
//
// The list is a sample of one binary's models (core.ModelChoices), so whatever is
// typed is also the last row, sent as typed: a model shipped tomorrow, or one of
// claude's aliases, is one ↵ away with no release. Effort is a closed set, so its
// menu has no such row.

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	// pickerKeys is the key line the box draws in its lower edge, and the help carries.
	pickerKeys = "↑↓ move · ↵ choose · esc"

	choiceLabelCol = 12
	choiceTick     = "✔"
	choiceNoMatch  = "no %s matches %q - ⌫ to widen"
	choiceHint     = "type to filter"
	choiceHintID   = "type to filter, or an id to send as typed"
	typedRowLabel  = "as typed"

	// defaultNote is claude's own mark on the name of a session on the default alias.
	defaultNote = " (default)"

	// opusPlanName is what claude calls a session on opusplan: no version, its own words
	// (model-switch-2-1-358.jsonl), which is also what the menu says beside the row.
	opusPlanName = "Opus in plan mode, else Sonnet"
)

// choiceRow is one line of a menu: what it is called, the id ↵ sends, and a few words
// beside it. Named is what claude's /model reply calls the row when that is not Label.
type choiceRow struct {
	Label, ID, Detail, Named string
	typed                    bool
}

// menuAliases is what the model menu says beside each alias that names no version.
var menuAliases = map[string]choiceRow{
	core.ModelDefault:  {Detail: "your configured model"},
	core.ModelOpusPlan: {Detail: opusPlanName, Named: opusPlanName},
}

// effortNotes is a few words per level, Wake's own.
var effortNotes = map[string]string{
	core.EffortLow:       "fastest, lightest thinking",
	core.EffortMedium:    "balanced",
	core.EffortHigh:      "careful, more thinking",
	core.EffortXHigh:     "deeper than high",
	core.EffortMax:       "deepest, most tokens",
	core.EffortAuto:      "the model's own default",
	core.EffortUltracode: "dynamic workflows on every task",
}

// choiceRowsOf is the whole list a word's menu offers, nil for a word with none.
func choiceRowsOf(word string) []choiceRow {
	switch word {
	case modelCommand:
		rows := make([]choiceRow, 0, len(core.ModelChoices)+len(core.ModelMenuAliases))
		for _, id := range core.ModelChoices {
			rows = append(rows, choiceRow{Label: modelName(id, 0), ID: id, Detail: id})
		}
		for _, alias := range core.ModelMenuAliases {
			row := menuAliases[alias]
			row.Label, row.ID = alias, alias
			rows = append(rows, row)
		}
		return rows
	case effortCommand:
		rows := make([]choiceRow, len(core.EffortCommands))
		for i, level := range core.EffortCommands {
			rows[i] = choiceRow{Label: level, ID: level, Detail: effortNotes[level]}
		}
		return rows
	}
	return nil
}

// choice is whether this picker is a /model or /effort menu.
func (p Picker) choice() bool { return p.rows != nil }

// currentModelRow is the id of the row an agent is on: the probe's name where it has
// read one back, since that follows a runtime /model and the init id does not until
// the next turn, else the init id's. A name carrying claude's "(default)" is the
// default row, whichever model it resolves to; "" is no row.
func currentModelRow(ag Agent, rows []choiceRow) string {
	name := cmp.Or(ag.ConfirmedModel, modelName(ag.Model, 0))
	name = strings.TrimSuffix(name, longContextNote)
	if base, isDefault := strings.CutSuffix(name, defaultNote); isDefault && base != "" {
		return core.ModelDefault
	}
	for _, r := range rows {
		if r.Label == name || (r.Named != "" && r.Named == name) {
			return r.ID
		}
	}
	return ""
}

// choiceClass is how well query finds a row by its label or its id.
func choiceClass(query string, r choiceRow) (int, bool) {
	best, found := 3, false
	for _, name := range []string{r.Label, r.ID} {
		if class, ok := findClass(query, name); ok && class < best {
			best, found = class, true
		}
	}
	return best, found
}

// visible is the rows the query leaves, the better matches first, and for /model the
// query itself as a last row.
func (p Picker) visible() []choiceRow {
	type hit struct {
		row   choiceRow
		class int
	}
	hits := make([]hit, 0, len(p.rows))
	for _, r := range p.rows {
		if class, ok := choiceClass(p.Query, r); ok {
			hits = append(hits, hit{r, class})
		}
	}
	slices.SortStableFunc(hits, func(x, y hit) int { return x.class - y.class })
	out := make([]choiceRow, 0, len(hits)+1)
	for _, h := range hits {
		out = append(out, h.row)
	}
	if typed := strings.TrimSpace(p.Query); p.Word == modelCommand && typed != "" {
		out = append(out, choiceRow{Label: typedRowLabel, ID: typed, Detail: configureVerb(modelCommand) + " " + typed, typed: true})
	}
	return out
}

// matched is how many of found the query matched: the typed row is no match.
func matched(found []choiceRow) int {
	if n := len(found); n > 0 && found[n-1].typed {
		return n - 1
	}
	return len(found)
}

// refiltered is the picker with Options and the cursor read off the filter, the
// cursor on row cursor or the last one.
func (p Picker) refiltered(cursor int) Picker {
	rows := p.visible()
	p.Options = make([]string, len(rows))
	for i, r := range rows {
		p.Options[i] = r.ID
	}
	p.Cursor = clamp(cursor, 0, max(len(rows)-1, 0))
	return p
}

// choiceKey drives the menu: typing and the edit keys (queryedit.go) work the
// filter, ↑↓ walk the rows, ↵ sends the cursored one, esc closes it and ⌃C closes it
// and parks the agent in front of you - above every guard, so its first press stays
// visible for the ⌃C⌃C kill switch (resumePickerKey's reasoning). It is a search box
// as the jump box is, and read above the card for its reason: every other key is
// swallowed, since one pressed to mend a typo must not move the keys to another pane
// under it, and a letter typed to filter must not arm the permission ask behind it.
func (a App) choiceKey(m tea.KeyMsg) (App, tea.Cmd, bool) {
	if !a.picker.Open() || !a.picker.choice() {
		return a, nil, false
	}
	if m.Type == tea.KeyCtrlC {
		model, cmd, _ := a.closePicker().park()
		return model.(App), cmd, true
	}
	if a.boxRoom() < 1 {
		// A resize can leave no room for the box: handled, because a key a surface
		// declines is one whose App its caller throws away.
		return a.closePicker(), nil, true
	}
	if a.boxAway(a.focus) {
		// The wheel moved a card's page off the box: this key only brings it back.
		return a.pageHome(a.focus), nil, true
	}
	switch m.Type {
	case tea.KeyEsc: // alt+esc, two fast escapes, is one close
		return a.closePicker(), nil, true
	case tea.KeyUp:
		return a.movePicker(-1), nil, true
	case tea.KeyDown:
		return a.movePicker(1), nil, true
	case tea.KeyEnter:
		if len(a.picker.Options) == 0 {
			return a, nil, true
		}
		next, cmd := a.confirmPicker()
		return next, cmd, true
	}
	if editsQuery(m.Type) {
		return a.editPicker(m), nil, true
	}
	return a, nil, true
}

// editPicker is one key at the filter's caret. The cursor homes on the best match
// only when the text changed: a caret that moves leaves the row it was on.
func (a App) editPicker(m tea.KeyMsg) App {
	p := a.picker
	query, back := editedQuery(p.Query, p.Back, m)
	changed := query != p.Query
	p.Query, p.Back = query, back
	if changed {
		p = p.refiltered(0)
	}
	a.picker = p
	return a
}

// choiceTarget is who the menu configures: one name, or a count.
func (p Picker) choiceTarget() string {
	switch len(p.Names) {
	case 0:
		return ""
	case 1:
		return agentPrefix + p.Names[0]
	}
	return fmt.Sprintf("%d agents", len(p.Names))
}

// choiceView draws the menu in the jump box's frame. Its height is the list's, never
// the matches', for the jump box's reason.
func (p Picker) choiceView(width int) string {
	room := p.room
	if room == 0 {
		room = jumpRows + jumpChrome
	}
	found := p.visible()
	size := querySize(room, len(p.rows))
	if size < 1 {
		row := detailRow(fmt.Sprintf(choiceNoMatch, p.Word, p.Query), width)
		if len(found) > 0 {
			row = p.choiceRowDraw(found[clamp(p.Cursor, 0, len(found)-1)], true, width)
		}
		return queryCompact(p.Query, matched(found), len(p.rows), row, width, room)
	}
	inner := queryInner(width)
	var listed []string
	if len(found) == 0 {
		listed = append(listed, detailRow(fmt.Sprintf(choiceNoMatch, p.Word, p.Query), inner))
	}
	from, to := windowAround(p.Cursor, len(found), size)
	for i := from; i < to; i++ {
		listed = append(listed, p.choiceRowDraw(found[i], i == p.Cursor, inner))
	}
	head := joinedWords(" · ", "choose "+p.Word, p.choiceTarget(), fmt.Sprintf("%d of %d", matched(found), len(p.rows)))
	foot := joinedWords(" · ", countWords(from, len(found)-to), pickerKeys)
	hint := choiceHint
	if p.Word == modelCommand {
		hint = choiceHintID
	}
	return queryBox(width, head, foot, queryFilter(p.Query, p.Back, hint, inner), listed, size)
}

// choiceRowDraw is one row: the cursor, a tick if the agent is on it, its label in
// the accent under the cursor, and the words beside it.
func (p Picker) choiceRowDraw(r choiceRow, cursored bool, width int) string {
	lead := cardUnchosen
	if cursored {
		lead = cardCursor
	}
	tick := "  "
	if p.Current != "" && !r.typed && r.ID == p.Current {
		tick = AccentStyle.Render(choiceTick) + " "
	}
	style := TextStyle
	if cursored {
		style = AccentStyle
	}
	label := ansi.Truncate(r.Label, choiceLabelCol, ellipsis)
	pad := strings.Repeat(" ", max(choiceLabelCol-ansi.StringWidth(label), 0))
	room := max(width-ansi.StringWidth(lead)-ansi.StringWidth(tick)-choiceLabelCol-1, 0)
	return ansi.Truncate(lead+tick+style.Render(label)+pad+" "+HintStyle.Render(ansi.Truncate(r.Detail, room, ellipsis)), width, ellipsis)
}
