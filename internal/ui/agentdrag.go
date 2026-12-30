package ui

// Pressing an agent's row in the sidebar and dragging it out onto the panes.
//
// A press arms the drag and takes no screen selection: that drag moves the agent
// now. Motion past dragSlop makes it live, and it is drawn at the pointer
// (agentdragdraw.go) with nothing laid out again until release - the divider
// drags' rule. A click, which never went live, opens the agent in a new column, or
// in place of the pane shown where the window fits one (openInNewPane); a Shift-click, where the terminal delivers one, opens an
// agent below the focused pane as ⌃B does. A team's header is a source too: a plain click picks the channel, a Shift- or
// Ctrl-click opens its chat in a new column as a click on a row does, and below is ⌃B's or a drop on a pane's lower half.
// A live drag drops where dropZoneFor says,
// and esc, any other key, a resize, a lost release or letting go back on the
// sidebar leaves everything as it was.

import (
	"regexp"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	// dragVerb and dragKeys are the help's row for the drag: the gesture and the
	// keys that end it.
	dragVerb = "drag an agent, or a team's header, from the sidebar (a header opens that team's chat)"
	dragKeys = "drop on a pane's lower half to open below it, anywhere else for a new column (in place of the pane shown, in a window that fits one) · esc cancels, and so does letting go on the sidebar. A Shift-click opens an agent below the focused pane; a Shift- or Ctrl-click on a team's header opens its chat in a new column"
)

// dragSlop is how many cells the pointer moves from the press before it is a
// drag and not a click with a shaky hand.
const dragSlop = 2

// zoneKind is what a drop does.
type zoneKind int

const (
	zoneNone   zoneKind = iota + 1 // the sidebar: letting go cancels; the zero value is no zone yet
	zoneColumn                     // a new column at the grid's right end, or the pane shown in a one-column window
	zoneBelow                      // under zone.pane, by Grid.OpenBelow's rules
	zoneFocus                      // the agent is on screen already: its pane takes the keys
)

// dropZone is where a release would land: its kind, and the pane it is about.
type dropZone struct {
	kind zoneKind
	pane string
}

// agentDrag is a sidebar agent row held down. The zero value is no drag.
type agentDrag struct {
	id, name string
	box      string // the box of the row pressed: an agent on several teams has a row in each
	x0, y0   int    // the press
	shifted  bool   // pressed with Shift: a click opens an agent below the focused pane
	ctrl     bool   // pressed with Ctrl: read on a header alone
	live     bool   // past the slop: drawn at the pointer, and a release drops
	x, y     int    // the pointer, while live
	zone     dropZone
	outline  []edit // the zone's outline, built when the zone changes
}

// dragSource is the agent row, or the team header, a press landed on, resolved at
// press: the roster re-ranks on every report, so a release must not open whoever
// slid under it. A header's drag is its team's chat (teamchat.go), so its id is that
// pane's; `all` is a channel and no team, and is no source.
func (a App) dragSource(y int) (agentDrag, bool) {
	spot, ok := a.clickedRow(y)
	switch {
	case !ok:
		return agentDrag{}, false
	case spot.header != "":
		if spot.header == core.BroadcastName {
			return agentDrag{}, false
		}
		return agentDrag{id: teamChatID(spot.header), name: channelLabel(spot.header)}, true
	case spot.dispatch != "" || spot.agent.ID == "":
		return agentDrag{}, false
	}
	return agentDrag{id: spot.agent.ID, name: spot.agent.Name, box: spot.agent.Box()}, true
}

// pressedBy is a left press: the row under it arms a drag, and the Shift and Ctrl held
// with it decide what a click does (dropped).
func (a App) pressedBy(m tea.MouseMsg) App {
	a = a.pressed(m.X, m.Y)
	armed := a.dragged.id != ""
	a.dragged.shifted, a.dragged.ctrl = armed && m.Shift, armed && m.Ctrl
	return a
}

// dragMouse is a release or a motion while an agent row is held. A release also
// ends a divider drag whose own release was lost, as every release did before.
func (a App) dragMouse(m tea.MouseMsg) App {
	if m.Action == tea.MouseActionRelease {
		return a.letGo().dropped(m.X, m.Y)
	}
	return a.dragMoved(m)
}

// dragMoved follows the pointer. It goes live once it has left the slop, then
// recomputes the zone and rebuilds the outline only when the zone changed.
func (a App) dragMoved(m tea.MouseMsg) App {
	if m.Button == tea.MouseButtonNone {
		a.dragged = agentDrag{} // a release that never arrived
		return a
	}
	d := a.dragged
	if !d.live && max(abs(m.X-d.x0), abs(m.Y-d.y0)) < dragSlop {
		return a
	}
	d.live, d.x, d.y = true, m.X, m.Y
	if zone := a.dropZoneFor(d.id, m.X, m.Y); zone != d.zone {
		d.zone, d.outline = zone, a.outlineOf(zone, d.id)
	}
	a.dragged = d
	return a
}

// dropped ends the drag on release: a click opens, a live drag lands where the
// pointer let go.
func (a App) dropped(x, y int) App {
	d := a.dragged
	a.dragged = agentDrag{}
	team, chat := teamChatTeam(d.id)
	if _, ok := a.fleet.Agent(d.id); !ok && !chat {
		return a // it ended between press and release; opening it would focus nothing
	}
	zone := a.dropZoneFor(d.id, x, y)
	switch {
	case chat && !d.live && !d.shifted && !d.ctrl:
		return a.selectChannel(team) // a plain click on a header still picks the room's channel
	case !d.live && d.shifted && !chat && !a.grid.Has(d.id):
		// An agent's Shift-click is below. A header's Shift- or Ctrl-click falls to a new column.
		a = a.openBelow(d.id, d.name)
	case d.live && zone.kind == zoneBelow:
		a = a.withFocus(zone.pane).openBelow(d.id, d.name)
	case !d.live || zone.kind != zoneNone: // a click, a new column (or the shown pane), an open agent's pane
		a = a.openInNewPane(d.id, d.name)
	default:
		return a // back on the sidebar
	}
	if chat || !a.grid.Has(d.id) {
		return a // refused: nothing opened, so the cursor stays where it was; a chat set its own
	}
	return a.selectOpened(d.id, d.box)
}

// selectOpened puts the sidebar's cursor on an agent just put on screen and shows
// what its pane draws: a click's drop and the jump picker's ↵ both end here. Both
// fields together, always: an opened agent must not keep the previous agent's dispatch.
func (a App) selectOpened(id, box string) App {
	a.roster.Selected, a.roster.Box, a.roster.SelectedTask = id, a.boxOf(id, box), ""
	return a.viewingPicked(id)
}

// strayReport is what an Esc leaves behind when the pump reads it and the next
// mouse report in one go: Bubble Tea decodes `\x1b\x1b[<32;61;6M` as alt+esc and
// the runes `[<32;61;6M`, which would land in the composer. A drag in flight is
// exactly when reports are arriving, so the Esc that ends one can bring a report
// with it. The pump already moves an Esc behind the motion and wheel reports it
// shares a read with (cmd/wake's escLast), so what can still reach here is a press
// or a release, whose order with the Esc is not the pump's to change, or a read
// with more in it than that (escLast leaves those whole).
var strayReport = regexp.MustCompile(`^\[<\d+;\d+;\d+[Mm]$`)

// dragKey is a key arriving with a drag armed: any key ends it, and esc is only
// that - it must not also interrupt the pane that holds the keys. An esc read as
// alt+esc drops the mouse report that came with it (see strayReport).
func (a App) dragKey(m tea.KeyMsg) (App, bool) {
	if a.afterDragEsc {
		a.afterDragEsc = false
		if m.Type == tea.KeyRunes && strayReport.MatchString(string(m.Runes)) {
			return a, true
		}
	}
	if a.dragged.id == "" {
		return a, false
	}
	a.dragged = agentDrag{}
	a.afterDragEsc = m.Type == tea.KeyEsc && m.Alt
	return a, m.Type == tea.KeyEsc
}

// dropZoneFor is what a release at a cell would do with an agent. Over the
// sidebar's rows it is nothing; an agent already on screen is focused wherever
// else it is dropped; the bottom half of a pane that can split opens below it;
// everything else is a new column (the pane shown, in a window that fits one), as
// a click is.
func (a App) dropZoneFor(id string, x, y int) dropZone {
	r := a.regions()
	region, col := a.layout.Hit(r, x)
	switch {
	case region == RegionRoster:
		return dropZone{kind: zoneNone}
	case a.grid.Has(id):
		return dropZone{kind: zoneFocus, pane: id}
	case region != RegionPane || y >= a.paneHeight():
		return dropZone{kind: zoneColumn}
	}
	pane, top, height, ok := a.paneAt(col, y)
	if _, bottom := a.layout.SplitRowsIn(col, a.paneHeight()); !ok || bottom == 0 || y < top+height/2 {
		return dropZone{kind: zoneColumn}
	}
	if _, below := a.grid.CanOpenBelow(pane); !below {
		return dropZone{kind: zoneColumn}
	}
	return dropZone{kind: zoneBelow, pane: pane}
}

func abs(n int) int { return max(n, -n) }
