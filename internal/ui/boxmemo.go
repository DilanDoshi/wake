package ui

// A composer's bordered box is kept while what it reads is the same: it is drawn at every tick,
// blink and arriving token, and the ordinary draft draws the same box each time. **Only a draft
// of one row is kept**: the text area scrolls a taller or wrapped draft by an offset it does not
// give out, so no key can name what is drawn. A pane draws a box at the width it laid its composer
// out at (`Room`/`DM.laidOut`), which is what makes a one-row draft's offset zero.

import (
	"fmt"

	"github.com/charmbracelet/bubbles/cursor"
	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// boxMemoGeneration is a generation's boxes: a pane at most per agent, each box with its caret
// lit and dark, and as many again for the draft being typed.
const boxMemoGeneration = 4 * rpc.MaxAgentsCeiling

// boxKey is everything a kept box's drawing reads (TestEveryFieldAComposerAndItsTextAreaHolds...).
type boxKey struct {
	width, height                   int
	value, title, color             string
	placeholder, prompt             string
	info                            textarea.LineInfo
	blink                           bool
	cursorMode                      cursor.Mode
	focused, blurred, windowBlurred bool
	dark                            bool
	profile                         int
}

var boxMemo = newMemoTable[boxKey, string](boxMemoGeneration)

// boxKeyOf is the key a box is kept under, and false for a draft that is not kept.
func boxKeyOf(c Composer, width int) (boxKey, bool) {
	if c.ta.LineCount() != 1 {
		return boxKey{}, false
	}
	info := c.ta.LineInfo()
	if info.Height != 1 {
		return boxKey{}, false
	}
	return boxKey{
		width: width, height: c.ta.Height(),
		value: c.ta.Value(), title: c.title, color: c.color,
		placeholder: c.ta.Placeholder, prompt: c.ta.Prompt,
		info: info, blink: c.ta.Cursor.Blink, cursorMode: c.ta.Cursor.Mode(),
		focused: c.ta.Focused(), blurred: c.blurred, windowBlurred: c.windowBlurred,
		dark: lipgloss.HasDarkBackground(), profile: int(lipgloss.ColorProfile()),
	}, true
}

// box is the composer's bordered input: the kept one while its key is the same, else drawn.
func (c Composer) box(width int) string {
	key, kept := boxKeyOf(c, width)
	if !kept {
		return c.paintBox(width)
	}
	if out, ok := boxMemo.get(key); ok {
		if verifyMemo {
			if drawn := c.paintBox(width); drawn != out {
				panic(fmt.Sprintf("a kept composer box is stale for %q:\nkept  %q\ndrawn %q", key.value, out, drawn))
			}
		}
		return out
	}
	out := c.paintBox(width)
	boxMemo.put(key, out)
	return out
}
