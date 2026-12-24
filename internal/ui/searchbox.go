package ui

// The search box: `/search [words]` opens a box over the composer, and the words typed in
// it are asked of the daemon once the typing pauses - every agent's current conversation,
// newest message first - and the newest messages that hold them stream back. A modal
// filter box in the jump picker's shape, read above App.key's switch. Its cursor is a
// hit's key, never a row, so an answer that grows cannot move ↵ onto another message.
// ↵ opens the cursored hit's agent as a click on its sidebar row does (openedBy), and
// lands on the message (searchland.go). Nothing runs while the box is closed.

import (
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// searchKeys is the key line the box draws in its lower edge, and the help carries.
	searchKeys = "↑↓ move · ↵ new pane · ⌃B below · ⌃D here · esc"

	noSearchTarget = "no agent to search yet. " + newVerb + " starts one"
	searchTooShort = "this pane is too short for the search box. Make the window taller"
	searchGone     = "that agent has left the fleet, so there is nothing to open"
	searchFailed   = "asking the daemon to search"

	// searchGoneName stands for an agent a hit names that is no longer on the roster.
	searchGoneName = "(left the fleet)"
)

// searchSettle is how long the typing must pause before a query is asked; a var only so
// tests can compress it.
var searchSettle = 250 * time.Millisecond

// searchSettledMsg is the pause after an edit having run: the query is asked if no key
// has come since, which is told by seq.
type searchSettledMsg struct{ seq uint64 }

// SearchBox is the open box. The zero value is closed.
type SearchBox struct {
	up    bool
	Pane  string // the pane it was opened over
	Query string
	Back  int // runes between the caret and the end of Query; zero is the end

	// Hits are the newest messages that hold Query, as the daemon's last snapshot has them.
	Hits       []rpc.SearchHit
	Cursor     string // the cursored hit's key; "" only while there are none
	Read, Of   int    // agents read of agents to read
	Capped     bool   // a cap left matches out
	Done       bool   // the read ran to its end
	Incomplete bool   // a gap lost frames, so the answer may be short
	Refused    bool   // the daemon does not know the frame: it is from before search

	Seq     uint64 // edits made: a pause is matched to the last one by it
	Waiting bool   // an edit is waiting on its pause
	Asked   string // the request the daemon is answering, "" when none is out
}

func (b SearchBox) Open() bool { return b.up }

// searchAsk is a frame waiting for Update's next drain: the query to ask, or - with no
// text - the end of the read the box had out.
type searchAsk struct{ text, id string }

// hitKey is what names a hit across snapshots: an agent and a record.
func hitKey(h rpc.SearchHit) string { return h.SessionID + ":" + h.MessageID }

// searchable says a query has a term the daemon would take.
func searchable(query string) bool {
	for _, w := range strings.Fields(query) {
		if utf8.RuneCountInString(w) >= rpc.SearchMinRunes {
			return true
		}
	}
	return false
}

// filterBoxUp says one of the two filter boxes holds the keys.
func (a App) filterBoxUp() bool { return a.jumpPicker.Open() || a.searchBox.Open() }

// search is `/search [words]`.
func (a App) search(arg string) (App, tea.Cmd) {
	return a.clearDraft().openSearch(typedQuery("", arg)), nil
}

// openSearch puts the box up over the pane that holds the keys, asking at once when it is
// opened with words. One menu at a time; the draft is left alone.
func (a App) openSearch(query string) App {
	switch {
	case len(a.fleet.OnRoster()) == 0:
		notice.Report("%s", noSearchTarget)
		return a
	case a.jumpRoom() < 1:
		notice.Report("%s", searchTooShort)
		return a
	}
	a = a.closePicker().closeRewind().closeJump().closeSearch().pageHome(a.focus)
	a.statusUI, a.usageUI = StatusView{}, UsageView{}
	a.searchBox = SearchBox{up: true, Pane: a.focus, Query: query}
	return a.askedSearch()
}

// askedSearch sends the box's query to the daemon if it is one, under a request of its own.
func (a App) askedSearch() App {
	if !searchable(a.searchBox.Query) {
		return a
	}
	a.searchReqs++
	a.searchBox.Waiting, a.searchBox.Asked = false, "search-"+strconv.FormatUint(a.searchReqs, 10)
	a.searchAsk = &searchAsk{text: a.searchBox.Query, id: a.searchBox.Asked}
	return a
}

// closeSearch takes the box down and ends the read it had out.
func (a App) closeSearch() App {
	if !a.searchBox.Open() {
		return a
	}
	a = a.endRead()
	a.searchBox = SearchBox{}
	return a
}

// endRead stops the daemon reading for a query nobody is waiting on any more.
func (a App) endRead() App {
	if a.searchBox.Asked != "" {
		a.searchAsk = &searchAsk{}
		a.searchBox.Asked = ""
	}
	return a
}

// takeSearchAsk writes what the box queued, once per Update, as takeHistoryAsks does.
func (a App) takeSearchAsk() (App, tea.Cmd) {
	ask := a.searchAsk
	if ask == nil {
		return a, nil
	}
	a.searchAsk = nil
	return a, a.write(searchFailed, rpc.Frame{Kind: rpc.FrameSearch, Text: ask.text, RequestID: ask.id})
}

// searchKey drives the box: typing and the edit keys (queryedit.go) work the query, ↑↓ walk the
// hits, ↵ ⌃B and ⌃D open the cursored one, esc closes it. ⌃C closes it and parks nobody:
// the habit that cancels a search must not park an agent. Every other key is swallowed.
func (a App) searchKey(m tea.KeyMsg) (App, tea.Cmd, bool) {
	if !a.searchBox.Open() {
		return a, nil, false
	}
	if m.Type == tea.KeyCtrlC {
		return a.closeSearch(), nil, true
	}
	if a.focus != a.searchBox.Pane || a.jumpRoom() < 1 {
		// withFocus closes the first; a resize can leave no room for the box. Handled,
		// because a key a surface declines is one whose App its caller throws away.
		return a.closeSearch(), nil, true
	}
	if a.boxAway(a.focus) {
		return a.pageHome(a.focus), nil, true // the wheel moved a card's page off the box
	}
	switch m.Type {
	case tea.KeyEsc: // alt+esc, two fast escapes, is one close
		return a.closeSearch(), nil, true
	case tea.KeyUp:
		return a.moveSearch(-1), nil, true
	case tea.KeyDown:
		return a.moveSearch(1), nil, true
	case tea.KeyEnter:
		return a.openFound(App.openInNewPane), nil, true
	case tea.KeyCtrlB:
		return a.openFound(App.openBelow), nil, true
	case tea.KeyCtrlD:
		return a.openFound(App.openDMWith), nil, true
	case tea.KeyBackspace, tea.KeySpace, tea.KeyRunes, tea.KeyLeft, tea.KeyRight, tea.KeyHome, tea.KeyEnd,
		tea.KeyDelete, tea.KeyCtrlH, tea.KeyCtrlU, tea.KeyCtrlK:
		next, cmd := a.editSearch(m)
		return next, cmd, true
	}
	return a, nil, true
}

// editSearch is one key at the query's caret. A changed query drops the hits of the one
// before - ↵ must not open a message that no longer matches - and waits for the typing to
// pause before asking; one cut below a term ends the read at once.
func (a App) editSearch(m tea.KeyMsg) (App, tea.Cmd) {
	query, back := editedQuery(a.searchBox.Query, a.searchBox.Back, m)
	changed := query != a.searchBox.Query
	a.searchBox.Query, a.searchBox.Back = query, back
	if !changed {
		return a, nil
	}
	a.searchSeq++
	seq := a.searchSeq
	a = a.endRead()
	a.searchBox = SearchBox{up: true, Pane: a.searchBox.Pane, Query: query, Back: back, Seq: seq, Waiting: searchable(query)}
	if !a.searchBox.Waiting {
		return a, nil
	}
	return a, tea.Tick(searchSettle, func(time.Time) tea.Msg { return searchSettledMsg{seq: seq} })
}

// searchSettled asks the query if the pause that ended is the one after the last key.
func (a App) searchSettled(m searchSettledMsg) App {
	if !a.searchBox.Open() || !a.searchBox.Waiting || m.seq != a.searchBox.Seq {
		return a
	}
	return a.askedSearch()
}

// searchArrived folds a snapshot into the box that asked for it. A reply to an earlier
// query, or to a box since closed, is nobody's.
func (a App) searchArrived(f rpc.Frame) App {
	b := a.searchBox
	if !b.Open() || f.Search == nil || f.RequestID == "" || f.RequestID != b.Asked {
		return a
	}
	b.Hits, b.Capped, b.Read, b.Of, b.Done = f.Search.Hits, f.Search.Capped, f.Search.Read, f.Search.Of, f.Search.Done
	b.Cursor = pinnedHit(b.Hits, b.Cursor)
	a.searchBox = b
	return a
}

// searchGapped ends a read a gap lost frames of: the snapshot after the gap may never come,
// so the box stops saying it is reading and says it may be short.
func (a App) searchGapped() App {
	if b := a.searchBox; b.Open() && b.Asked != "" && !b.Done {
		a.searchBox.Done, a.searchBox.Incomplete = true, true
	}
	return a
}

// searchRefused ends a box whose daemon answered its ask with an error that names no session: one
// from before search does not know the frame, and would leave the box reading for ever. An error
// after a snapshot has come is some other matter, and leaves the read alone.
func (a App) searchRefused(f rpc.Frame) App {
	b := a.searchBox
	if !b.Open() || f.SessionID != "" || f.Dropped > 0 || b.Asked == "" || b.Done || b.Of > 0 {
		return a
	}
	a.searchBox.Done, a.searchBox.Refused = true, true
	return a
}

// pinnedHit is the cursor after a snapshot: where it was if that hit is still there, else
// the first hit, and "" for none.
func pinnedHit(hits []rpc.SearchHit, cursor string) string {
	if len(hits) == 0 {
		return ""
	}
	for _, h := range hits {
		if hitKey(h) == cursor {
			return cursor
		}
	}
	return hitKey(hits[0])
}

// hitIndex is where the cursor's hit stands among the hits, the first row when it is not there.
func (b SearchBox) hitIndex() int {
	for i, h := range b.Hits {
		if hitKey(h) == b.Cursor {
			return i
		}
	}
	return 0
}

// moveSearch walks the hits without wrapping: a cursor that wraps makes the ends of a list
// indistinguishable at a glance.
func (a App) moveSearch(by int) App {
	if len(a.searchBox.Hits) == 0 {
		return a
	}
	i := clamp(a.searchBox.hitIndex()+by, 0, len(a.searchBox.Hits)-1)
	a.searchBox.Cursor = hitKey(a.searchBox.Hits[i])
	return a
}

// openFound opens the cursored hit's agent where place says, closes the box and selects the
// agent as a click does. A refused placement leaves the box up, so the keystroke costs nothing.
func (a App) openFound(place func(App, string, string) App) App {
	if len(a.searchBox.Hits) == 0 {
		return a
	}
	h := a.searchBox.Hits[a.searchBox.hitIndex()]
	ag, ok := a.fleet.Agent(h.SessionID)
	if !ok {
		notice.Report("%s", searchGone)
		return a
	}
	held := a.dms[ag.ID] != nil
	next, opened := a.openedBy(place, ag)
	if !opened {
		return a
	}
	return next.landedOn(ag.ID, h.MessageID, held).closeSearch().selectOpened(ag.ID, "")
}
