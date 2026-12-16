package termsetup

// What each terminal does with the clicks Wake reads, from its own docs and,
// where those are silent, its open source (docs/notes/decisions.md,
// 2026-12-15 holds each finding and its source). A status is what the docs and
// source say; `wake setup-terminal --check-clicks` shows what really arrives.
//
// Every click reaches a program only while it has mouse reporting on, which
// Wake does (cell-motion tracking, SGR encoding), and a modified click is the
// terminal's to keep: Shift above all, the usual key for its own selection.
// Ghostty alone lets a program ask for Shift back (XTSHIFTESCAPE, which Wake
// sends); no other terminal here implements it.

func arrives(note string) Click  { return Click{Status: ClickArrives, Note: note} }
func untested(note string) Click { return Click{Status: ClickUntested, Note: note} }
func cannot(note string) Click   { return Click{Status: ClickCannot, Note: note} }
func needs(note string, steps ...string) Click {
	return Click{Status: ClickNeedsSetting, Note: note, Steps: steps}
}

const (
	mouseOn     = "a program that turns mouse reporting on gets it, as Wake does"
	unknownNote = "Wake does not know this terminal, so nothing is known about this click"
)

var ghosttyClicks = map[ClickKind]Click{
	ClickPlain: arrives(mouseOn),
	ClickDrag:  arrives(mouseOn + "; seen in cmux: a drag with Ctrl held does not arrive as one, which Wake does not use"),
	ClickShift: arrives("Wake asks for it (XTSHIFTESCAPE); `mouse-shift-capture = never` would refuse it"),
	ClickCtrl:  arrives("Ghostty hands it to a program that has the mouse, not to its context menu"),
}

var kittyClicks = map[ClickKind]Click{
	ClickPlain: arrives("Kitty's own click actions apply only while no program has the mouse"),
	ClickDrag:  arrives("Kitty's own click actions apply only while no program has the mouse"),
	ClickShift: needs("Kitty keeps Shift-click for its own selection even while a program has the mouse",
		"Optional, and global: it takes Shift-drag selection away in every program that uses the mouse (vim, tmux, htop), not only in Wake.",
		"Add these two lines to kitty.conf, then reload it:",
		snippet("mouse_map shift+left press grabbed"),
		snippet("mouse_map shift+left click grabbed"),
		"They follow Kitty's docs (\"map it to nothing\") and have not been run against a real Kitty: if Shift-click still does not arrive, the check says so.",
	),
	ClickCtrl: arrives("Kitty's default mouse actions do not use a plain Ctrl-click"),
}

var alacrittyClicks = map[ClickKind]Click{
	ClickPlain: arrives(mouseOn),
	ClickDrag:  arrives(mouseOn),
	ClickShift: cannot("Alacritty keeps Shift-click for its own selection while a program has the mouse, and has no setting to change that"),
	ClickCtrl:  arrives("Alacritty reports Ctrl with the click"),
}

var iterm2Clicks = map[ClickKind]Click{
	ClickPlain: arrives("needs \"Report mouse clicks & drags\" ticked in the profile's Terminal tab"),
	ClickDrag:  arrives("needs \"Report mouse clicks & drags\" ticked in the profile's Terminal tab"),
	ClickShift: untested("iTerm2's docs name Option, not Shift, as the key that keeps a click for selection, so it should arrive"),
	ClickCtrl: needs("iTerm2 can open its context menu on a Ctrl-click instead of sending it",
		"Preferences (Cmd+,) -> Pointer -> General.",
		"Tick \"^-Click reported to apps, does not open menu\".",
	),
}

var appleTerminalClicks = map[ClickKind]Click{
	ClickPlain: arrives("seen in a probe; View -> Allow Mouse Reporting must stay ticked (it is for a new window)"),
	ClickDrag:  arrives("seen in the owner's click check (2026-12-15)"),
	ClickShift: arrives("seen in a probe, with Wake's XTSHIFTESCAPE sent"),
	ClickCtrl:  arrives("seen in a probe; Terminal sends a Ctrl-click's press twice, which the check counts once"),
}

var vscodeClicks = map[ClickKind]Click{
	ClickPlain: arrives("the integrated terminal sends the mouse to a program that turns mouse events on"),
	ClickDrag:  arrives("the integrated terminal sends the mouse to a program that turns mouse events on"),
	ClickShift: untested("arrives on macOS; on Windows and Linux VS Code keeps Shift-click for its own selection"),
	ClickCtrl:  untested("Ctrl/Cmd-click opens a link under the pointer; elsewhere it is not confirmed"),
}

var weztermClicks = map[ClickKind]Click{
	ClickPlain: arrives(mouseOn),
	ClickDrag:  arrives(mouseOn),
	ClickShift: needs("WezTerm keeps Shift-click for its own selection while a program has the mouse",
		"WezTerm's config is Lua, so Wake does not write it. Add this to wezterm.lua:",
		snippet(`config.bypass_mouse_reporting_modifiers = 'ALT'`),
		"Then Alt, not Shift, is the key that keeps a click for WezTerm's own selection.",
	),
	ClickCtrl: arrives("WezTerm's default mouse bindings do not use a plain Ctrl-click"),
}

var unknownClicks = map[ClickKind]Click{
	ClickPlain: untested(unknownNote),
	ClickDrag:  untested(unknownNote),
	ClickShift: untested(unknownNote),
	ClickCtrl:  untested(unknownNote),
}
