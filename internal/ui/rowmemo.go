package ui

// A roster item's drawn rows are kept while what they read is the same, so the tick that moves
// one working agent's glyph does not draw the fleet's other rows again. Drawing is a pure
// function of the key; **the glyph is the one place a row reads the clock** and is read once,
// before the lookup, so a working row still steps. A row with a dispatch or a question is not
// kept (it reads the tasks and the cards).

import (
	"fmt"
	"slices"

	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// rowMemoGeneration is a generation's rows: one per agent, a working agent's once for each glyph
// it shows, an idle one's once. An agent on several teams is a row in each box, which costs hit
// rate only.
var rowMemoGeneration = rpc.MaxAgentsCeiling * (len(heartbeatFrames) + 1)

// rowLinesKey is everything a kept item's drawing reads, all of it comparable: a field added to
// Agent or Roster that is not is a compile error here.
type rowLinesKey struct {
	item    rosterItem
	roster  Roster // less the three pointers the draw hands it anew every time
	width   int
	glyph   string // the heartbeat, or the retry mark
	bypass  bool   // the agent is believed in bypass: its row wears the marker
	pinned  bool   // the agent has a note pinned: its row wears the flag
	dark    bool   // the terminal's background, which resolves every adaptive colour
	profile int
}

var rowLinesMemo = newMemoTable[rowLinesKey, []string](rowMemoGeneration)

// rowLinesKeyOf is the key an item is kept under. How long an agent has been quiet moves with
// every report and no row draws it (TestARosterRowDoesNotDrawHowLongAnAgentHasBeenQuiet).
func rowLinesKeyOf(r Roster, item rosterItem, width int, glyph string) rowLinesKey {
	key := rowLinesKey{item: item, roster: r, width: width, glyph: glyph,
		dark: lipgloss.HasDarkBackground(), profile: int(lipgloss.ColorProfile())}
	key.roster.retrying, key.roster.modes, key.roster.asks, key.roster.pinned = nil, nil, nil, nil
	key.bypass = r.bypassing(item.agent.ID) && markable(item.agent.State)
	key.pinned = r.pinning(item.agent.ID)
	key.item.agent.QuietMS = 0
	return key
}

// rowLines is what an item draws: the kept rows while its key is the same, else drawn.
func (r Roster) rowLines(item rosterItem, subs subsOf, width int) []string {
	hasSubs := len(subsFor(subs, item.agent.ID)) > 0
	glyph := r.rowGlyphOf(item.agent, hasSubs)
	if hasSubs || item.agent.State == rpc.StateBlocked {
		return r.drawnRowLinesAt(item, subs, width, glyph)
	}
	key := rowLinesKeyOf(r, item, width, glyph)
	if kept, ok := rowLinesMemo.get(key); ok {
		if verifyMemo {
			if drawn := r.drawnRowLinesAt(item, subs, width, glyph); !slices.Equal(kept, drawn) {
				panic(fmt.Sprintf("a kept roster row is stale for %q:\nkept  %q\ndrawn %q", item.agent.Name, kept, drawn))
			}
		}
		return slices.Clone(kept)
	}
	lines := r.drawnRowLinesAt(item, subs, width, glyph)
	rowLinesMemo.put(key, slices.Clone(lines))
	return lines
}
