package ui

// The filesystem half of `@`, and the three bounds that make it affordable on a
// keystroke.
//
// **It is not on the goroutine that draws.** pathScanMax bounds how many
// entries a read may take and nothing bounds how long it may take: a hard NFS
// mount, a cloud-sync placeholder and a stalled sshfs all park in the syscall,
// and Bubble Tea has one Update goroutine that renders *and* answers keys - so
// a read there is a window that stops drawing and stops taking the keys that
// would quit it. It is a tea.Cmd, exactly as a bang is, and the answer arrives
// as a message tagged with the directory it was of so a read that outlived its
// draft is dropped rather than drawn.
//
// **One read at a time, and one read per directory.** A directory that never
// answers must cost one goroutine rather than one per character typed into it,
// so nothing is dispatched while a read is out - which means one stalled mount
// leaves the path half silent until it answers, the names and the commands
// still being offered meanwhile. And a read is a *listing*, held on the menu
// and narrowed per keystroke, so typing a path costs one read rather than one
// per character - until a listing is cut, which is read again for what is typed
// (below). The listing is dropped when the menu closes, so a menu opened again is
// a directory read again.
//
// **A listing steps; the index searches.** This file lists one directory, for
// a draft that is walking them - a bare `@`, a path ending in a separator or
// starting with `/`, `~` or `.` - and ⇥ on a directory steps into it. Other
// typed text is ranked over the project's files and directories
// (completionindex.go): one bounded git per menu opening, off this goroutine,
// rather than a recursive scan per character typed, which is what "cheap to
// leave open" prices at thirty. That reverses the old "one directory, never a
// walk" (owner's 2026-09-27 ruling); a directory git does not answer for still
// gets the listing.
//
// **Bounded by entries.** os.ReadDir sorts the whole listing - unbounded work
// in a directory nobody bounded, and node_modules is the ordinary case - while
// File.ReadDir(n) stops after n. A bigger directory is completed from the first
// pathScanMax entries and the menu says it is cut - and **a cut listing is read
// again for what is typed** (BUG-97): the prefix narrows the read itself, taking
// the first pathScanMax names that begin with it, so `@node_modules/react` is
// offered whatever its place in the directory's order. A listing that was not
// cut answers every longer prefix, so typing on costs no further read; the work
// of one read is the directory's size, none of it held, off the draw goroutine
// (about 0.2 s for 100,000 entries and no match) - and, reads being one at a
// time, a slow one holds up the read for wherever the draft has moved on to.
//
// Paths resolve against the target session's Dir, because that is where the
// agent resolves the reference. `@../` reaches outside it: that is what the
// operator typed, on their own machine, and the read is a listing. A session
// Wake knows no directory for offers no paths at all, rather than references
// the agent cannot resolve.

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	// pathScanMax is how many directory entries one read may take.
	pathScanMax = 512

	// dotPrefix marks the entries a bare `@` leaves out. At a repository root
	// the alternative is a menu that opens on .git.
	dotPrefix = "."
)

// pathEntry is one directory entry as a value the model can hold. fs.DirEntry
// is an interface over a read that has finished, and what the menu needs of it
// is two fields.
type pathEntry struct {
	name  string
	isDir bool
}

// pathMenu is the `@` half of one menu: the directory it offers from, the
// listing it has, and the read that is out.
type pathMenu struct {
	// want is the directory this menu offers from, absolute. Empty is a menu
	// with no path half at all - a `/command`, or a session Wake knows no
	// directory for.
	want string

	// typed is the directory part as it was typed, which is how an offer is
	// spelled, and base is the prefix being matched inside it.
	typed, base string

	// dir is what entries is a listing of, and entries is that listing:
	// bounded, and read for a prefix (filter, below); what is typed past that
	// prefix and the dotfile rule are a scan of a slice and belong to the
	// keystroke rather than to the read.
	dir     string
	entries []pathEntry
	cut     bool // the read stopped at pathScanMax: the directory holds more

	// filter is the lower-cased prefix entries was read for: the names that
	// begin with it, up to pathScanMax, and every one of them when cut is false.
	filter string

	// out is the directory a read is on a goroutine for, empty for none.
	out string

	// query is the typed text when it searches rather than steps, and root the
	// directory the search is over: the session's own.
	query, root string

	// index is root's git answer - nil until it lands, and dropped by carrying
	// when the menu closes - and indexing the directory a git is out for.
	index    *fileIndex
	indexing string

	// rank is a search's ranked rows and the key they were ranked for.
	rank rankCache
}

// pathScanMsg is one finished read: a directory's listing, or with index set a
// git's answer for it. It names the directory it was of, which is what tells a
// menu's own answer from one it has stopped waiting for.
type pathScanMsg struct {
	dir     string
	filter  string // the prefix the read kept: see pathMenu.filter
	entries []pathEntry
	cut     bool // the directory held more than the read took
	index   *fileIndex
}

// pathMenuFor is which directory a mention offers from and what it matches
// there. Pure - the read is scanning's.
func (a App) pathMenuFor(typed string) pathMenu {
	root := a.completionAgent().Cwd
	if root == "" {
		return pathMenu{}
	}
	dir, base := filepath.Split(typed)
	p := pathMenu{want: filepath.Join(root, dir), typed: dir, base: base, root: root}
	if !a.inRoom() { // only a conversation searches; a group chat lists
		p.query = searchQuery(typed)
	}
	return p
}

// rows is the path half of the menu as it is kept now, how many more it has than
// it returns, and whether the listing was cut at the read's bound: a search's
// ranking, or the listing - where it steps, or where git is silent
// (pathMenu.lists). A listing that has nothing to offer a search leaves the
// ranking standing: a head naming no directory at the root is still a search
// through deeper ones.
func (p pathMenu) rows() (rows []string, rest int, cut bool) {
	if !p.lists() {
		return p.rank.rows, p.rank.rest, false // ranked by bounded; see reranked
	}
	if listed := p.listed(); len(listed) > 0 || !p.searching() {
		return listed, 0, p.cut
	}
	return p.rank.rows, p.rank.rest, false
}

// listed is the listing this menu asked for, narrowed to what has been typed
// since it arrived. Nothing at all until the read has answered for this
// directory, which is what a menu over a stalled mount offers - the names, and
// no paths.
func (p pathMenu) listed() []string {
	if p.want == "" || p.want != p.dir {
		return nil
	}
	lower := strings.ToLower(p.base)
	out := make([]string, 0, len(p.entries))
	for _, e := range p.entries {
		if !strings.HasPrefix(strings.ToLower(e.name), lower) {
			continue
		}
		if strings.HasPrefix(e.name, dotPrefix) && !strings.HasPrefix(p.base, dotPrefix) {
			continue
		}
		name := e.name
		if e.isDir {
			// A separator rather than a space, so ⇥ on a directory steps into
			// it. See acceptCompletion.
			name += string(os.PathSeparator)
		}
		out = append(out, agentPrefix+p.typed+name)
	}
	slices.Sort(out)
	return out
}

// carrying is what a rebuilt menu keeps from the one it replaces: the read and
// the git that are out, the listing when the new menu offers from the same
// directory, the index while it searches the same one, and the rank while it
// ranks that index - reranked decides whether the query moved.
//
// The read and the git are carried whatever the new menu is, because the
// goroutine exists whether or not anything still wants its answer - dropping it
// here is what would let a second one start beside it.
func (p pathMenu) carrying(prev pathMenu) pathMenu {
	p.out, p.indexing = prev.out, prev.indexing
	if p.want != "" && p.want == prev.dir {
		p.dir, p.entries, p.cut, p.filter = prev.dir, prev.entries, prev.cut, prev.filter
	}
	if prev.index != nil && prev.index.dir == p.root {
		p.index = prev.index
	}
	if prev.rank.index == p.index {
		p.rank = prev.rank
	}
	return p
}

// scanning is what a keystroke owes the menu it rebuilt: the git and the
// directory read it needs, an opening's one FramePeers (completionpeers.go) and a `/` menu's one FrameCommandNotes (completioncommands.go).
// The keystroke path is its only caller, which is what keeps them all off a
// fleet report.
func (a App) scanning() (App, tea.Cmd) {
	a, scan := a.scanningPaths()
	a, ask := a.askingPeers()
	a, notes := a.askingNotes()
	return a, tea.Batch(scan, ask, notes)
}

// scanningPaths starts the git an opening owes and the read this menu needs, if
// it needs one - a search needs none until git is silent - and none is out.
func (a App) scanningPaths() (App, tea.Cmd) {
	a, index := a.indexingPaths()
	p := a.completion.paths
	if p.want == "" || p.answers() || p.out != "" || !p.lists() {
		return a, index
	}
	filter := strings.ToLower(p.base)
	a.completion.paths.out = p.want
	return a, tea.Batch(index, scanPaths(p.want, filter))
}

// answers reports whether the listing held already answers what is typed: it is
// of this directory and either whole for a prefix the typed one extends, or
// cut but for the very prefix typed - a read of that again would return the
// same names.
func (p pathMenu) answers() bool {
	if p.want != p.dir {
		return false
	}
	typed := strings.ToLower(p.base)
	return strings.HasPrefix(typed, p.filter) && (!p.cut || typed == p.filter)
}

// scanPaths reads one directory off the draw goroutine. The read is separated
// from the tea.Cmd the way bangRun is, so a test can run it synchronously.
func scanPaths(dir, filter string) tea.Cmd {
	return func() tea.Msg {
		entries, cut := readDirBounded(dir, filter)
		return pathScanMsg{dir: dir, filter: filter, entries: entries, cut: cut}
	}
}

// pathsScanned folds a finished read into the menu that asked for it, and asks
// for another when the draft moved to a different directory while it read.
func (a App) pathsScanned(m pathScanMsg) (App, tea.Cmd) {
	if m.index != nil {
		return a.pathsIndexed(m.index)
	}
	if m.dir != a.completion.paths.out {
		// A read nothing is waiting on: the keys moved to another pane, or the
		// menu was rebuilt for another directory before this answered.
		return a, nil
	}
	a.completion.paths.out = ""
	a.completion.paths.dir, a.completion.paths.entries, a.completion.paths.cut = m.dir, m.entries, m.cut
	a.completion.paths.filter = m.filter
	a.completion = a.completion.bounded()
	a = a.windowed()
	return a.scanningPaths() // an answer is not a keystroke, so it never asks
}

// readDirBounded reads the entries of one directory whose lower-cased names
// begin with prefix, at most pathScanMax of them, and says whether there were
// more: it takes one past the bound to know, so a directory of exactly
// pathScanMax is whole. With no prefix that is its first pathScanMax entries; with
// one it goes on through the directory, a batch at a time and holding none of
// what it passes, until it has them or the directory ends.
//
// **A failure is not reported**, and that is a ruling rather than a swallow: on
// most keystrokes of a path being typed the directory named does not exist yet,
// so a notice row here would be one line per character. The consequence of
// being wrong is an empty menu, which is what a menu with nothing to offer
// looks like anyway - and it is recorded as a listing either way, so a path
// that names nothing is read once rather than once per character.
func readDirBounded(dir, prefix string) (entries []pathEntry, cut bool) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, false
	}
	defer func() { _ = f.Close() }()

	var out []pathEntry
	for {
		read, err := f.ReadDir(pathScanMax + 1)
		// io.EOF is the directory's end, or an empty directory - ReadDir(n)
		// reports it when there was nothing left to read.
		if err != nil && !errors.Is(err, io.EOF) {
			return nil, false
		}
		for _, e := range read {
			// A filename is external bytes too, and this is the third producer of
			// them that reaches the frame through neither the airlock nor bangRun.
			// An agent writes files, so a name carrying an escape sequence is a
			// delivery route rather than a curiosity. docs/notes/bugs.md BUG-9.
			name := core.Contained(e.Name())
			if prefix != "" && !strings.HasPrefix(strings.ToLower(name), prefix) {
				continue
			}
			if len(out) == pathScanMax {
				return out, true
			}
			out = append(out, pathEntry{name: name, isDir: e.IsDir()})
		}
		if err != nil {
			return out, false
		}
	}
}
