// The one-time first-run offer: on a machine that has not been told, say once,
// ever, that `wake setup-terminal` sets up the terminal's keys and checks its clicks.

package main

import (
	"os"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/termsetup"
)

// promptTerminalSetupOnceFormat points at the verb rather than applying
// anything itself - the same "offer, never act" line every other first-run
// notice in this package already draws (managerStarted, newFleetLine).
const promptTerminalSetupOnceFormat = "%s: run `wake setup-terminal` to set up keys and check clicks " +
	"(Ctrl+J works; paste an image with Ctrl+V). One-time notice."

// promptTerminalSetupOnceNoPasteFormat is the same where Wake cannot read an image off the
// clipboard, so Ctrl+V would only paste text.
const promptTerminalSetupOnceNoPasteFormat = "%s: run `wake setup-terminal` to set up keys and check clicks " +
	"(Ctrl+J already works). One-time notice."

// promptTerminalSetupOnce offers the terminal-setup fix through the room's own
// reserved notice row - `internal/notice`, the one-line surface every other
// transient message in this build already uses - so this adds no chrome, no
// key and no geometry change of its own.
//
// It runs once, ever, per machine: `termsetup.PromptSeen` gates it and
// `MarkPromptSeen` closes the gate before the notice is shown, not after -
// on the theory that a machine which cannot durably remember it made the
// offer should not make it, and should try again next launch instead. The
// reverse order would risk the opposite failure: a marker write that fails
// after the notice already fired makes this the notice that shows on every
// `wake` from then on, which is the one thing "once, ever" rules out. A
// marker that cannot be written leaves the gate open to retry next launch -
// cheaper than a silent "this will never offer the fix" failure mode, and
// nothing here is worth a second line competing for notice's single slot with
// the offer itself.
//
// Called from converseModel, the one place a Bubble Tea program is
// constructed - so it fires exactly once whether the operator typed bare
// `wake`, `wake new`, `wake attach` or `wake fork`, and never for `wake
// manager`, which opens no TUI at all.
//
// **It fires for every terminal** (owner's 2026-12-15 ruling): a click can be
// wrong in a terminal whose keys are already set up, and in one no key setup can
// reach (Terminal.app, Alacritty, an unknown one), which is where it matters
// most. So it asks nothing of the terminal's config: a machine that has not
// been told is told, once.
func promptTerminalSetupOnce() {
	env := termsetup.EnvMap(os.Environ())
	configHome := termsetup.ConfigHome(env)
	if termsetup.PromptSeen(configHome) {
		return
	}
	if err := termsetup.MarkPromptSeen(configHome); err != nil {
		return
	}
	format := promptTerminalSetupOnceNoPasteFormat
	if clipboardImageReadable() {
		format = promptTerminalSetupOnceFormat
	}
	notice.Report(format, termsetup.Detect(env))
}
