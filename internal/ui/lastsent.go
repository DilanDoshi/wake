package ui

// Jumping to what you sent, and to the newest line: Home and End on an empty box,
// and /sent. In main chat, a team's chat and a conversation alike.
//
// Home goes to the last message the operator sent in the pane in front of them and,
// pressed again from where it left them, to the one before - how you find your own
// last instruction in a pane the fleet has since talked over. End is the way back to
// the newest line, the banner's click without the mouse. Both take a key only an
// empty box has no use for: with a draft they are the caret's (line start and end),
// as ←→ are, so claiming them costs the box nothing.
//
// Where the jump left the reader is remembered (sentCursor), per pane and in memory,
// and trusted only while the reader is still there: any other move starts again at
// the newest message.

import (
	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

const (
	sentNone   = "you have not sent anything in this pane yet"
	sentOldest = "that is the first message you sent in this pane"
)

// sentCursor is the message a jump went to (a line id in a chat, an event number in
// a conversation) and the scroll it left the reader at.
type sentCursor struct {
	at, scroll int
	set        bool
}

// isSent is whether an event is something the operator typed and sent here: not an
// echo the app wrote (a `!cmd` row is the one echo they typed), not Claude's own
// interrupt notice, not a subagent's prompt.
func isSent(ev core.Event) bool {
	return ev.Kind == core.KindUserText && (!ev.Echoed || ev.Shell) && ev.Notice == "" && ev.Subagent == nil && !blank(ev.Text)
}

// sentContextRows is how many rows above a message a jump to it leaves in view.
const sentContextRows = 1

// sentTarget is the message a jump goes to among those the pane holds, oldest first:
// the one before the cursor when the reader is still where it left them, else the
// newest. -1 and the reason when there is none.
func sentTarget(held []int, c sentCursor, scroll int) (int, string) {
	if len(held) == 0 {
		return -1, sentNone
	}
	at := len(held) - 1
	if c.set && c.scroll == scroll {
		for i, id := range held {
			if id == c.at {
				at = i - 1
			}
		}
	}
	if at < 0 {
		return -1, sentOldest
	}
	return at, ""
}

// sentJump moves the chat to the last message its reader sent, or the one before
// the one a jump just went to; a reason when there is nowhere to go.
func (r Room) sentJump() (Room, string) {
	var ids, rows []int
	at := r.tr.lines.first() + r.bannerRows()
	for _, l := range r.said.slice(r.said.first(), r.said.len()) {
		if l.rows > 0 && isSent(l.ev) {
			ids, rows = append(ids, int(l.id)), append(rows, at)
		}
		at += l.rows
	}
	i, why := sentTarget(ids, r.catchup.sent, r.tr.scroll)
	if why != "" {
		return r, why
	}
	r.tr.scroll = min(max(rows[i]-sentContextRows, r.tr.first()), r.tr.bottom())
	r.catchup.sent = sentCursor{at: ids[i], scroll: r.tr.scroll, set: true}
	return r, ""
}

// sentJump is the same for a conversation, by the events it holds.
func (d DM) sentJump() (DM, string) {
	if d.viewing != "" {
		return d, "" // a subagent's own view is not the conversation: nothing here is yours
	}
	var held []int
	for i := d.events.first(); i < d.events.len(); i++ {
		if isSent(d.events.at(i)) {
			held = append(held, i)
		}
	}
	i, why := sentTarget(held, d.sent, d.tr.scroll)
	if why != "" {
		return d, why
	}
	d = d.scrolledToEvent(held[i], -sentContextRows)
	d.sent = sentCursor{at: held[i], scroll: d.tr.scroll, set: true}
	return d, ""
}

// jumpSent is Home and /sent: the focused pane's last sent message, then the one before.
func (a App) jumpSent() App {
	why := ""
	switch {
	case a.inRoom():
		var next Room
		next, why = a.roomAt(a.focus).sentJump()
		a = a.withRoomIn(a.focus, next)
	case a.dms[a.focus] != nil:
		var next DM
		next, why = a.dm().sentJump()
		a = a.withDM(a.focus, next).windowScrolled(a.focus, false)
	}
	if why != "" {
		notice.Report("%s", why)
	}
	return a
}

// sent is /sent.
func (a App) sent(string) (App, tea.Cmd) {
	return a.clearDraft().jumpSent(), nil
}

// emptyBoxJump is Home and End when the focused box holds nothing: the jumps above.
// false for a draft, which keeps both as the caret's.
func (a App) emptyBoxJump(m tea.KeyMsg) (App, bool) {
	if a.composer().Value() != "" || a.picker.Open() { // a draft's caret keys; an open menu closes on any key but its own
		return a, false
	}
	if m.Type == tea.KeyHome {
		return a.jumpSent(), true
	}
	return a.toNewest(a.focus), true
}
