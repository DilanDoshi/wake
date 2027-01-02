package ui

// The bar's App half: the window's memory of it (which pins the operator opened,
// which it has already told main chat of), what a report does to that, `/unpin`,
// the click on a pin, and the strip's count for a pane too short to draw one.
//
// Nothing here is written anywhere: a pin is the daemon's, in its memory, and
// what this window remembers - an opened pin, a line drawn - goes with the window.

import (
	"strconv"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	unpinUsage   = "/unpin takes no argument but all: bare dismisses the newest pin this pane shows, `/unpin all` every one"
	unpinNothing = "no pin here to dismiss"
	unpinFailed  = "dismissing a pin"
	unpinOne     = "dismissed %s's pin"
	unpinMany    = "dismissed %d pins"

	pinnedLead = pinGlyph + " "
	pinnedSep  = " pinned: "
)

// noticePinned is the line main chat and a team's chat draw when an agent pins a
// note. UI-only, like noticeTakenBack: drawn live, never restored from a transcript.
const noticePinned core.Notice = "pinned"

// pinState is what this window remembers about the bar.
type pinState struct {
	open  map[uint64]bool // the pins the operator opened whole, until they go
	seen  map[uint64]bool // the pins this window has already drawn a line for
	based bool            // the first report has set what "already" means
	held  pinTarget       // the pin a press is on, until its release says what it was
}

// pinTarget is what a press landed on: which pin, whether on its dismissal, the cell
// it was pressed in and whether the press moved the keys to this pane.
type pinTarget struct {
	id        uint64
	agent     string
	dismiss   bool
	x, y      int
	refocused bool
}

// pinnedBy is the agents with a note pinned, for the roster's flag: nil - and no work -
// while nothing is. Not a field on Agent: an Agent is held twice by every line main chat
// retains, and a word more of it is two on each (TestRoomBeforeMetadataAllocationStays...).
func (f Fleet) pinnedBy() map[string]bool {
	if len(f.pins) == 0 {
		return nil
	}
	out := make(map[string]bool, len(f.pins))
	for _, p := range f.pins {
		out[p.SessionID] = true
	}
	return out
}

// foldPins is what a report does to the window's own memory: a pin that is gone
// is no longer open or seen, and one this window has not seen is told to the chats
// once - except in the first report, which is the baseline: a window that attaches
// to a fleet with pins in it is not told of them as if they were new.
func (a App) foldPins(st *rpc.Status) App {
	if len(st.Pins) == 0 && len(a.pins.seen) == 0 && len(a.pins.open) == 0 {
		a.pins.based = true
		return a
	}
	next := pinState{based: true, held: a.pins.held, open: map[uint64]bool{}, seen: make(map[uint64]bool, len(st.Pins))}
	for _, p := range st.Pins {
		next.seen[p.ID] = true
		if a.pins.open[p.ID] {
			next.open[p.ID] = true
		}
		if a.pins.based && !a.pins.seen[p.ID] {
			a = a.pinnedLine(p)
		}
	}
	a.pins = next
	return a
}

// pinnedLine tells every chat that would draw the agent's words that it pinned.
func (a App) pinnedLine(p rpc.Pin) App {
	agent, known := a.fleet.Agent(p.SessionID)
	if !known {
		return a
	}
	ev := core.Event{Kind: core.KindSystem, SessionID: p.SessionID, Notice: noticePinned, Text: p.Text}
	return a.eachRoom(func(r Room) Room { return r.Append(ev, agent) })
}

// pinnedText is that line: one row, the note cut to the pane.
func pinnedText(ev core.Event, a Agent, width int) string {
	return mutedLine(ansi.Truncate(pinnedLead+a.Name+pinnedSep+strings.Join(strings.Fields(oneLine(ev.Text)), " "), width, ellipsis), width)
}

// unpin is /unpin: bare, the newest pin the focused pane shows; `all`, every one it
// shows. Fleet-wide, since the daemon holds the pin: one FrameUnpin each.
func (a App) unpin(arg string) (App, tea.Cmd) {
	a = a.clearDraft()
	all := false
	switch strings.ToLower(strings.TrimSpace(arg)) {
	case "":
	case "all":
		all = true
	default:
		notice.Report("%s", unpinUsage)
		return a, nil
	}
	views := a.pinsFor(a.focus).views
	if len(views) == 0 {
		notice.Report("%s", unpinNothing)
		return a, nil
	}
	if !all {
		views = views[len(views)-1:]
	}
	frames := make([]rpc.Frame, len(views))
	for i, v := range views {
		frames[i] = rpc.Frame{Kind: rpc.FrameUnpin, SessionID: v.agent, Text: strconv.FormatUint(v.id, 10)}
	}
	if len(views) == 1 {
		notice.Report(unpinOne, views[0].name)
	} else {
		notice.Report(unpinMany, len(views))
	}
	return a, a.write(unpinFailed, frames...)
}

// pinMarked is the strip's way of saying a pin exists in a pane too short to draw
// the bar: ` · ⚑ 2 pinned` at the end of the row, which a full strip leaves alone.
func (a App) pinMarked(row string) string {
	if len(a.fleet.pins) == 0 {
		return row
	}
	if _, h, ok := a.paneSize(a.focus); !ok || pinBudget(h) > 0 {
		return row
	}
	n := len(a.pinsFor(a.focus).views)
	if n == 0 {
		return row
	}
	mark := HintStyle.Render(" · " + pinGlyph + " " + strconv.Itoa(n) + " pinned")
	body := strings.TrimRight(row, " ")
	if pad := a.layout.Width - ansi.StringWidth(body) - ansi.StringWidth(mark); pad >= 0 {
		return body + mark + strings.Repeat(" ", pad)
	}
	return row
}

// pinMarkReach is how many of a pin's last cells dismiss it: the mark and a cell
// of slack either side, never the note beside it.
func pinMarkReach(p pinPart) int {
	if p.box {
		return pinBoxMark
	}
	return pinStripMark
}

// pinHitAt is the pin under a press, if any: below is the row under the pane's
// transcript (0 is the first row of its chrome) and x the column in the pane.
func (a App) pinHitAt(id string, below, x int) (pinTarget, bool) {
	w, h, ok := a.paneSize(id)
	if !ok || len(a.fleet.pins) == 0 {
		return pinTarget{}, false
	}
	block, offset := a.pinPlace(id, w, h)
	row := below - offset
	for _, p := range block.parts {
		if row < 0 || row >= len(p.rows) {
			row -= len(p.rows)
			continue
		}
		switch {
		case p.id == 0:
		case row == 0 && x >= w-pinMarkReach(p):
			return pinTarget{id: p.id, agent: p.agent, dismiss: true}, true
		case p.canOpen():
			return pinTarget{id: p.id, agent: p.agent}, true
		}
		return pinTarget{}, false
	}
	return pinTarget{}, false
}

// pinReleased is the release of a press on a pin: its dismissal, or its fold. It
// acts only if the button came up in the cell it went down in - letting go
// somewhere else cancels, as it does for any button - and a click that moved the
// keys to this pane only focuses it for the fold, as a tool result's does.
func (a App) pinReleased(x, y int) (App, tea.Cmd) {
	hit := a.pins.held
	a.pins.held = pinTarget{}
	switch {
	case x != hit.x || y != hit.y:
		return a, nil
	case hit.dismiss && a.clicks.n > 1:
		// The second click of a run: the first one's pin has gone and the strips below it
		// have moved up under the pointer, so this one would take down a pin nobody aimed at.
		return a, nil
	case hit.dismiss:
		return a, a.write(unpinFailed, rpc.Frame{Kind: rpc.FrameUnpin, SessionID: hit.agent, Text: strconv.FormatUint(hit.id, 10)})
	case hit.refocused:
		return a, nil
	}
	open := make(map[uint64]bool, len(a.pins.open)+1)
	for id := range a.pins.open {
		open[id] = true
	}
	if open[hit.id] {
		delete(open, hit.id)
	} else {
		open[hit.id] = true
	}
	a.pins.open = open
	return a, nil
}

// WithPinned is the agents with a note pinned, for the draw.
func (r Roster) WithPinned(pinned map[string]bool) Roster {
	if pinned != nil {
		r.pinned = &pinned
	}
	return r
}

// pinning is whether id has a note pinned, off the set the draw gave.
func (r Roster) pinning(id string) bool { return r.pinned != nil && (*r.pinned)[id] }

// WithPins is the bar this pane draws, for the draw only.
func (r Room) WithPins(s pinSet) Room {
	r.pins = keepPins(s)
	return r
}

// WithPins is the bar this conversation draws, for the draw only.
func (d DM) WithPins(s pinSet) DM {
	d.pins = keepPins(s)
	return d
}

// keepPins is the set a pane holds for the draw: nothing at all when nothing is pinned.
func keepPins(s pinSet) *pinSet {
	if s.empty() {
		return nil
	}
	return &s
}

// pinBlock is the bar this chat draws. Its rows are what its other chrome leaves
// and a card or menu does not need, so the bar yields to a growing draft and to a
// menu, and never makes the pane taller than it was given.
func (r Room) pinBlock() pinBlock {
	if r.pins.empty() {
		return pinBlock{}
	}
	room := r.height - r.composer.drawnRows(r.width) - r.aboveComposerExtra() - minTranscriptHeight
	return r.pins.block(r.width, r.height, room-menuNeeds(r.menu, room))
}

// pinBlockAt is the conversation's, for a box of the given rows: a conversation
// measures its chrome at the box height it is asking about (menuRoomAt).
func (d DM) pinBlockAt(box int) pinBlock {
	if d.pins.empty() {
		return pinBlock{}
	}
	room := d.height - (box + d.beatBarRows() + d.checklistRows() + d.queuedRows() + d.cloudPinRows()) - minTranscriptHeight
	return d.pins.block(d.width, d.height, room-menuNeeds(d.menu, room))
}

func (d DM) pinBlock() pinBlock { return d.pinBlockAt(d.composerRows()) }

// menuNeeds is the rows a card or menu takes of the room the chrome leaves.
func menuNeeds(menu string, room int) int {
	if menu == "" {
		return 0
	}
	return min(lipgloss.Height(menu), max(room, 0))
}

// pinOffset is how many rows sit between the transcript and the bar: the working
// line with its gap, and the gap above the box. The mouse reads it, so a press is
// resolved against the rows the pane drew.
func (r Room) pinOffset() int {
	n := 0
	if r.beat != "" {
		n += 1 + beatGap
	}
	if r.menu == "" {
		n += composerGap
	}
	return n
}

// pinOffset is the conversation's, which also has the task board above the bar.
func (d DM) pinOffset() int { return d.beatBarRows() - barRows(d.bar) + d.checklistRows() }

// pinPlace is a pane's bar as it was drawn - laid out the way transcriptRows lays
// the pane out, so a press is read against the rows on screen - and the rows
// between its transcript and its first row.
func (a App) pinPlace(id string, w, h int) (pinBlock, int) {
	menu := a.menuBlock(id, w, h)
	if a.isRoom(id) {
		r := a.roomFor(id).WithMenu(menu).SetSize(w, h)
		return r.pinBlock(), r.pinOffset()
	}
	d := a.sizedDM(id, menu, w, h)
	return d.pinBlock(), d.pinOffset()
}
