package ui

// The closed sets the slash layer reads besides `commands`: the room's own
// commands, the commands an `@who` can aim, the ones a team may be aimed with,
// and the claude words Wake claims only bare. Words only - cutting the leading
// slash off a draft, and the `commands` map, stay in slash.go, which
// TestNothingButTheRouterKnowsWhatASlashMeans holds to that one file.

import (
	tea "github.com/charmbracelet/bubbletea"
)

// roomCommands are Wake's in the room alone, asked by roomCommand.
var roomCommands = map[string]func(App, string) (App, tea.Cmd){clearCommand: App.clearRoom}

// roomTargetCommands are the Wake commands that take an `@who` and so can be
// aimed by a room mention: `@thea /color green` means `/color @thea green`.
// name, task and colour read displayTarget for the value beside the target; quit,
// park, pause, mcp and workflows take the target alone - `@thea /quit` ends thea. `/effort`
// and `/model` are the room's other addressed path (configure, a picker over the
// bare form); every other Wake verb takes no `@who`, and claude's own commands
// must pass through to the agent untouched. So the set is closed and a subset of
// commands, held to both by slashguard_test.go for the reason the passthrough
// itself is guarded.
var roomTargetCommands = map[string]struct{}{
	nameCommand:      {},
	taskCommand:      {},
	colorCommand:     {},
	teamCommand:      {},
	quitCommand:      {},
	parkCommand:      {},
	pauseCommand:     {},
	mcpCommand:       {},
	workflowsCommand: {},
	statusCommand:    {},
	forkCommand:      {},
	usageCommand:     {},
	prsCommand:       {},
	pingCommand:      {},
}

// teamTargetCommands are the roomTargetCommands whose `@who` may be a team, so
// `@backend /park` folds into `/park @backend` as `@thea /quit` folds into
// `/quit @thea`; every other one refuses a team (decisions.md, 2026-11-09, 2026-12-19).
var teamTargetCommands = map[string]struct{}{parkCommand: {}, pauseCommand: {}, quitCommand: {}}

// bareOnlyCommands are the words Wake claims in their bare form and in no
// other, mapped to the recording that earned each one.
var bareOnlyCommands = map[string]string{
	effortCommand: "bare-effort.jsonl",
	modelCommand:  "bare-model.jsonl",
}

// bareOnlyCommandCount holds that map to its size, for wakeCommandCount's
// reason and one sharper: every entry is a claim on a word claude owns, so one
// cannot be added without the recording rule being looked at.
const bareOnlyCommandCount = 2
