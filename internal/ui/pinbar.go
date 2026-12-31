package ui

// The pinned message bar: the notes agents pinned (`wake pin`), kept above a chat's
// box until somebody dismisses them.
//
// **What a pane shows is a scope, decided by the same predicate that decides which
// lines it draws.** A conversation shows its own agent's pins; main chat and a
// team's chat ask Room.admits whether it would draw that agent's prose, so a team
// chat shows its members', a channel (`main chat / backend`) narrows to that team's
// and a lone `@name` to that agent's, exactly as they narrow lines.
//
// **Stacked newest last**, nearest the box: the newest pin is a box of up to
// pinBoxRows lines of its text, the older ones one-row strips (at most
// pinMaxStrips, the rest `+N more`). A click opens a cut pin whole, in place.
//
// **A pane too short for the bar draws none** (pinMinPane, queuedPinMinPane's
// floor: its layout is at its floor already and a frame one row too tall scrolls
// the alt screen), and the awareness strip says `⚑ N pinned` instead, so a pin is
// never invisible.
//
// **Per frame, a scan and no layout.** A report with no pins leaves every pane's set
// empty with no scan at all. With pins, a draw asks each pin whether the pane shows it
// (a microsecond or so each: measured at about 100 µs for ninety, far more than a
// fleet pins) and builds the key; the rows themselves are laid out once for what the
// pane shows, at its width, and kept (pinMemo, the row and box memos' shape and the
// same verifyMemo check), so a heartbeat frame lays nothing out.

import (
	"fmt"
	"hash/maphash"
	"reflect"
	"strconv"

	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	pinGlyph       = "⚑"
	pinDismissMark = "✕"

	pinMinPane     = queuedPinMinPane // a shorter pane draws no bar
	pinBoxRows     = 3                // the lines of a note a closed box shows
	pinMaxStrips   = 3                // older pins drawn as strips; the rest fold to `+N more`
	pinBudgetShare = 3                // a pane gives the bar up to a third of its rows
	pinBudgetMin   = 3                // the least that draws a bar: a one-line box
	pinBudgetMax   = 14
	pinStripMark   = 3 // a strip's dismissal: its last three cells, the mark and a cell either side
	pinBoxMark     = 4 // a box's: the mark, its margin, the corner and the space before it

	pinMemoGeneration = 4 * rpc.MaxAgentsCeiling
)

// pinBudget is how many rows a pane h rows tall gives the bar: none under the floor.
func pinBudget(h int) int {
	if h < pinMinPane {
		return 0
	}
	return min(pinBudgetMax, max(pinBudgetMin, h/pinBudgetShare))
}

// pinView is one pin as a pane shows it.
type pinView struct {
	id    uint64
	agent string // the session id that pinned it, which a dismissal names
	name  string
	color string
	text  string
	open  bool // the operator opened it whole
}

// pinSet is the pins one pane shows, oldest first, and sig, which names what is
// drawn - the memo's key for it.
type pinSet struct {
	views []pinView
	sig   string
}

func (s *pinSet) empty() bool { return s == nil || len(s.views) == 0 }

// pinPart is one pin's rows in a block, or the `+N more` row (id 0).
type pinPart struct {
	id             uint64
	agent          string
	box, cut, open bool
	rows           []string
}

// canOpen is whether a click on the pin does anything: it is cut, or open and
// folds back.
func (p pinPart) canOpen() bool { return p.id != 0 && (p.cut || p.open) }

// pinBlock is a pane's bar laid out: the parts top to bottom, and their rows.
type pinBlock struct {
	parts []pinPart
	rows  []string
}

type pinKey struct {
	sig           string
	width, budget int
	dark          bool
	profile       int
}

var pinMemo = newMemoTable[pinKey, pinBlock](pinMemoGeneration)

// pinSeed hashes a note into the key: an id names a pin for one daemon's life, and
// the text is what the rows are drawn from, so the key carries it.
var pinSeed = maphash.MakeSeed()

// block is the set laid out for a pane width by height, in the rows the pane has
// spare once its other chrome (and a card or menu's own rows) is counted - never in
// more than pinBudget gives that height. Kept while neither the set, the rows nor the
// colours changed.
func (s *pinSet) block(width, height, spare int) pinBlock {
	budget := min(pinBudget(height), spare)
	if s.empty() || budget < pinBudgetMin {
		return pinBlock{}
	}
	width = max(width, minComposerWidth)
	key := pinKey{s.sig, width, budget, lipgloss.HasDarkBackground(), int(lipgloss.ColorProfile())}
	if kept, ok := pinMemo.get(key); ok {
		if verifyMemo {
			if drawn := layoutPins(s.views, width, budget); !reflect.DeepEqual(drawn, kept) {
				panic(fmt.Sprintf("a kept pin block is stale for %q:\nkept  %q\ndrawn %q", s.sig, kept.rows, drawn.rows))
			}
		}
		return kept
	}
	laid := layoutPins(s.views, width, budget)
	pinMemo.put(key, laid)
	return laid
}

// pinsFor is the pins pane id shows. With nothing pinned it returns at once.
func (a App) pinsFor(id string) pinSet {
	if len(a.fleet.pins) == 0 {
		return pinSet{}
	}
	room, chat := Room{}, a.isRoom(id)
	if chat {
		room = a.roomAt(id)
	}
	var set pinSet
	var sig []byte
	for _, p := range a.fleet.pins {
		if chat && !room.admits(roomLine{ev: core.Event{Kind: core.KindAssistantText, SessionID: p.SessionID}}) || !chat && p.SessionID != id {
			continue
		}
		agent, known := a.fleet.Agent(p.SessionID)
		if !known {
			continue
		}
		v := pinView{id: p.ID, agent: p.SessionID, name: agent.Name, color: agent.Color, text: p.Text, open: a.pins.open[p.ID]}
		set.views = append(set.views, v)
		sig = strconv.AppendUint(sig, v.id, 10)
		sig = append(sig, '|')
		sig = append(sig, v.agent...)
		sig = append(sig, '|')
		sig = append(sig, v.name...)
		sig = append(sig, '|')
		sig = append(sig, v.color...)
		sig = append(sig, '|')
		sig = strconv.AppendBool(sig, v.open)
		sig = append(sig, '|')
		sig = strconv.AppendUint(sig, maphash.String(pinSeed, v.text), 16)
		sig = append(sig, ';')
	}
	set.sig = string(sig)
	return set
}
