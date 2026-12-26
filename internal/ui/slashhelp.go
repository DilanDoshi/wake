package ui

// What each command Wake owns does, one line apiece, for /wake-help.
//
// Keyed by the same word constants slash.go's maps are, and held to them in both
// directions by TestEveryCommandWakeOwnsHasExactlyOneHelpLine: a command with no
// line here, or a line for a command that is gone, is a build failure. Which
// commands exist, who they take and where they work is read off those maps, not
// written here - this file holds only the argument sketch and the sentence.

import (
	"strings"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// helpRoomOnly and helpBareOnly tag the two kinds of command that work in less
	// than every form: roomCommands is the room's alone, bareOnlyCommands is Wake's
	// only without an argument and reaches the agent with one.
	helpRoomOnly = "main chat or a team chat only"
	helpBareOnly = "bare only; with an argument it reaches the agent"
)

// commandHelpLine is one command's argument sketch and what it does.
type commandHelpLine struct{ args, what string }

var commandHelp = map[string]commandHelpLine{
	resumeCommand:          {"[<name>|<team>|" + resumeAll + "]", "bring a parked session, or a team's parked ones, back; bare opens a picker: ⇥ ticks a row, ⌃A every row shown, ↵ brings them back"},
	newCommand:             {"[<name>] [" + dirKeyword + " <dir>] [flags]", "start an agent without leaving this chat (in a team chat it joins that team); flags: " + strings.Join(newFlagNames(), " ")},
	nameCommand:            {"<new-name>", "rename a session"},
	taskCommand:            {"<what it is on>", "set the label beside a session's name"},
	colorCommand:           {"<colour>", "an identity hue (" + strings.Join(rpc.ColorNames, " ") + "), or " + rpc.ColorNone + " to clear"},
	teamCommand:            {"<name>|" + rpc.TeamLeave + " <name>|" + rpc.TeamNone, "put a session on a team - it can be on several, and " + agentPrefix + "<name> then reaches them all - " + rpc.TeamLeave + " <name> leaves one, " + rpc.TeamNone + " leaves every one"},
	quitCommand:            {"", "end one session and what it started, and drop its row - its transcript stays for /resume - or every live one of a team after a confirm"},
	parkCommand:            {"", "park one session, as ⌃C does, or every live one of a team; " + resumeVerb + " brings them back"},
	pauseCommand:           {"", "stop a turn, as esc does - one session's, or every mid-turn one of a team, leaving any waiting on you; queued messages stay"},
	adoptCommand:           {"[<id> ...]", "adopt a claude session this machine already has; bare lists them in main chat"},
	mcpCommand:             {"", "an agent's MCP servers: status, sign in, reconnect, turn on or off, tools"},
	managerCommand:         {"", "the switch: start the manager, wake a parked one, or park a running one"},
	managerStopCommand:     {"", "end the manager for good; a fresh " + managerVerb + " starts a new one"},
	boardCommand:           {"", "the fleet as one row per agent; ⇥ tiles it into a live wall"},
	loginCommand:           {"", "the auth panel: sign in, or check whether this machine is"},
	groupchatFilterCommand: {"[on|off]", "whether a lone " + agentPrefix + "name narrows main chat and team chats by default; bare reports"},
	groupchatFoldCommand:   {"[on|off]", "whether long replies, peer messages and command output fold in main chat and team chats; bare flips it"},
	reauthCommand:          {"", "recover sessions an expired shared login knocked out"},
	workflowsCommand:       {"", "a Workflow run's phases and agents: filter, stop, relaunch or save one"},
	statusCommand:          {"", "an agent's own facts: state, ids, model, context, effort, team, builds, and what this window holds; read-only"},
	prsCommand:             {"", "the fleet's pull requests with what GitHub says of each, asked once when it opens; ↵ opens the agent, o the browser, r asks again, d dismisses one; a merge made on GitHub shows at the next /prs or r, never before"},
	usageCommand:           {"", "the plan's limits and each agent's turns, tokens and context, with tokens by model; @who lists that agent's models; read-only"},
	wakeNameCommand:        {"[<name>]", "rename this fleet; bare says its name"},
	wakeHelpCommand:        {"[<filter>]", "every key and command Wake has, narrowed as you type"},
	jumpCommand:            {"[<filter>]", "find an agent by a few letters of its name and open it in a new pane; ⌃F is the same"},
	searchCommand:          {"[<words>]", "find words in any agent's conversation, newest first, and open the message in a new pane; every word must be in one message"},
	chatCommand:            {"<team|none>", "open that team's group chat in a new column, or none for the agents with no team; a plain line typed in it goes to the whole group"},
	forkCommand:            {"", "branch a conversation: a new agent with its history so far, as `wake fork` does; bare is the one with the keys, or in main chat the one the sidebar has picked"},
	pingCommand:            {"[on|off]", "a ping when an agent starts waiting on you while this window is in the background (at most one a minute), or, aimed at an agent, when its turn ends, even with this window in front; bare says its state"},
	timestampsCommand:      {"[on|off|<zone>]", "the time on each message head, in this window; a zone (PT, MT, CT, ET, UTC, local, or an IANA name) sets the clock and turns it on; the setting is kept for this machine"},
	friendsCommand:         {"[" + strings.Join(friendOptions(), "|") + "]", "the friend on the usage bar; bare opens a picker that previews in the corner"},
	sinceCommand:           {"", "jump to the \"you left off here\" rule, where the lines that came while you were away begin, and again to come back to the newest line (" + helpRoomOnly + ")"},
	sentCommand:            {"", "jump to the last message you sent in this pane - main chat, a team chat or a conversation - and again to the one before; Home does the same on an empty box"},
	awayCommand:            {"", "what happened while you were away: a row per agent with the first line of its last message, blocked ones first; offered on its own when the window comes back after " + awayAfter.String() + " out; l goes to the rule (" + helpRoomOnly + ")"},
	clearCommand:           {"", "empty main chat in this window (a team chat empties itself); no agent is touched"},
	effortCommand:          {"", "pick a reasoning level in a box you can filter"},
	modelCommand:           {"", "pick a model by version in a box you can filter, or type an id"},
}

// newFlagNames are the spawn flags /new takes, read off the table its parser
// reads, so a flag added there reaches the help.
func newFlagNames() []string {
	names := make([]string, len(newFlagTable))
	for i, f := range newFlagTable {
		names[i] = f.name
	}
	return names
}

// commandRows is every command as a help row: the verb and its argument sketch,
// with [@who] in front for the commands a mention can aim, and the sentence with
// the tag for a command that does not work in every form.
func commandRows() []helpRow {
	rows := make([]helpRow, 0, len(commandHelp))
	for _, word := range wakeWords() {
		line := commandHelp[word]
		lead, what := configureVerb(word), line.what
		args := line.args
		if _, aimed := roomTargetCommands[word]; aimed {
			args = strings.TrimSpace("[" + agentPrefix + "who] " + args)
		}
		if args != "" {
			lead += " " + args
		}
		if _, only := roomCommands[word]; only {
			what += " (" + helpRoomOnly + ")"
		}
		if _, bare := bareOnlyCommands[word]; bare {
			what += " (" + helpBareOnly + ")"
		}
		rows = append(rows, helpRow{lead: lead, text: what})
	}
	return rows
}
