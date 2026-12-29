package ui

// A session's `/` menu: the commands and skills it advertises, then Wake's own,
// each with what it does in a second column (completiondesc.go draws it).
//
// **The words come from two places and Wake's win.** Wake's own commands say their
// menu line (slashhelp.go), which is also what a word both claude and Wake answer
// says - Wake's handler answers it. Everything else says what claude said of it on
// its initialize handshake, which only the daemon sees, so the window asks for a
// session's once, the first time a `/` menu opens for it, and keeps the answer
// (noteBook). A reply rebuilds the menu, so its rows gain their words once known
// and the menu never waits for them.

import (
	"cmp"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const notesFailed = "asking for a session's command descriptions"

// noteBook is the words each session gave its commands, by session id then by command
// name. Replaced, never written into, so App copies may share it. A session is present once
// it answered with words: an empty answer says nothing (the daemon may not have held the
// session yet), so the next opening asks again. refused is a daemon that does not know the
// frame, which is asked no more.
type noteBook struct {
	byID    map[string]map[string]string
	refused bool
}

func (b noteBook) has(id string) bool { _, ok := b.byID[id]; return ok }

// with is b with id's answer, and no entry for a session the fleet no longer holds, so the
// book cannot outlive the sessions it describes. An answer with no words changes nothing.
func (b noteBook) with(id string, notes []core.CommandNote, held func(string) bool) noteBook {
	if len(notes) == 0 {
		return b
	}
	next := make(map[string]map[string]string, len(b.byID)+1)
	for k, v := range b.byID {
		if held(k) {
			next[k] = v
		}
	}
	words := make(map[string]string, len(notes))
	for _, n := range notes {
		words[n.Name] = n.Text
	}
	next[id] = words
	b.byID = next
	return b
}

// commandMenu is the session's advertised commands and skills, and then Wake's
// own verbs.
//
// **The session's come first**, owner's 2026-08-28 override of the old "Wake
// first" ordering. An operator's skills ride in `slash_commands` - the list that
// is what `/` actually invokes - beside their `.claude/commands`
// (docs/superpowers/notes/2026-08-28-skills-in-slash-commands-findings.md), so
// Wake's twelve verbs filling the bound first was a bare `/` that never showed
// the operator's own Claude Code skills: they sat in the "N more" overflow,
// reachable only by typing past Wake's set. The session's come first so a bare
// slash surfaces them; Wake's verbs follow, so a bare `/` shows them on screen
// only while the session advertises fewer than the window's rows - past that they
// are a scroll away, and narrowing the draft (`/re`) drops the advertised commands
// that do not share the prefix, so a verb returns once fewer than a menu's worth
// still match.
// This is what the lone-`@name` branch below has always done for the agent it
// addresses - now the rule for every path. Duplicates are dropped in this order
// too - `/effort`, `/model` and `/mcp` are words claude advertises and Wake
// claims, and two identical rows is a menu the operator cannot choose between.
func (a App) commandMenu(draft, head, word string) completion {
	typed := strings.ToLower(configureVerb(word))
	matched := make([]string, 0, completionRows+1)
	texts := make(map[string]string, completionRows)
	seen := make(map[string]bool, completionRows)
	add := func(name, text string) {
		verb := configureVerb(name)
		if seen[verb] || !strings.HasPrefix(strings.ToLower(verb), typed) {
			return
		}
		seen[verb] = true
		matched = append(matched, verb)
		if text != "" {
			texts[verb] = text
		}
	}
	// A command right behind a resolved lone `@name` in the room is one the menu
	// completes for that agent, not Wake: addressedAgent reads the direct route, so
	// `@iris /command` completes iris's the way a configure command stays with iris
	// even in open mode. Wake's own fleet verbs are not iris's, and there are as
	// many of them as the bound - leaving them in pushes the agent's own, an
	// operator's custom skills, below the fold. That is the whole complaint.
	agent, aimed := a.mentionedAlone(head)
	if !aimed {
		agent = a.completionAgent()
	}
	known := a.completion.notes.byID[agent.ID]
	wakes := func(name string) string { // Wake's line, where Wake answers the word
		if answeredHere(name, a.inRoom(), aimed) {
			return menuLine(name)
		}
		return ""
	}
	for name := range agent.advertised.words() {
		add(name, cmp.Or(wakes(name), known[name]))
	}
	if !aimed {
		for _, name := range wakeWords() {
			add(name, wakes(name))
		}
	}
	return completion{pane: a.focus, draft: draft, head: head, names: matched,
		desc: descMenu{on: true, agent: agent.ID, texts: texts}}
}

// askingNotes writes the one FrameCommandNotes an opening owes: a session's `/` menu
// whose words are not known and not already asked for. Only scanning calls it, so
// only a keystroke asks, as askingPeers does.
func (a App) askingNotes() (App, tea.Cmd) {
	d := a.completion.desc
	if !d.on || d.agent == "" || d.asked || a.completion.notes.refused || a.completion.notes.has(d.agent) {
		return a, nil
	}
	a.completion.desc.asked = true
	return a, a.write(notesFailed, rpc.Frame{Kind: rpc.FrameCommandNotes, SessionID: d.agent})
}

// commandNotesArrived folds the daemon's answer, which goes only to the window that
// asked, and rebuilds the menu so its rows gain their words.
func (a App) commandNotesArrived(f rpc.Frame) App {
	a.completion.notes = a.completion.notes.with(f.SessionID, f.CommandNotes, func(id string) bool {
		_, ok := a.fleet.Agent(id)
		return ok
	})
	return a.recompleted()
}

// commandNotesRefused is a daemon from before this frame saying so: it is asked no more,
// and says nothing - the stale-daemon cue already tells the operator why a menu is plain.
func (a App) commandNotesRefused(f rpc.Frame) (App, bool) {
	if f.Text != rpc.UnknownKind(rpc.FrameCommandNotes) {
		return a, false
	}
	a.completion.notes.refused = true
	return a, true
}
