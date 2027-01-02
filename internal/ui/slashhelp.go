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
	"unicode"
	"unicode/utf8"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// helpRoomOnly and helpBareOnly tag the two kinds of command that work in less
	// than every form: roomCommands is the room's alone, bareOnlyCommands is Wake's
	// only without an argument and reaches the agent with one.
	helpRoomOnly = "main chat or a team chat only"
	helpBareOnly = "bare only; with an argument it reaches the agent"
)

// commandHelpLine is one command's argument sketch, what it does, and the short line
// its `/` menu row says (menuLine).
type commandHelpLine struct{ args, what, menu string }

const (
	// menuAsHelp stands for a command whose help line already reads as a menu line,
	// so the menu says the help line (capitalised, cut to its rows) and the sentence
	// is written once.
	menuAsHelp = "(the help line)"

	// menuLineMax is the longest a hand-written menu line is: it must fit a menu's
	// two rows in a narrow pane, which a help line need not.
	menuLineMax = 80
)

// menuLine is the line a Wake command's `/` menu row says, and nothing for a word
// Wake does not answer. It is Wake's for every word it answers, claude's own words
// for the same word included.
func menuLine(word string) string {
	line, ok := commandHelp[word]
	switch {
	case !ok:
		return ""
	case line.menu == menuAsHelp:
		return upperFirst(line.what)
	}
	return line.menu
}

// upperFirst is s with its first letter capital, as claude's own descriptions begin.
func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

var commandHelp = map[string]commandHelpLine{
	resumeCommand:          {"[<name>|<team>|" + resumeAll + "]", "bring a parked session, or a team's parked ones, back; bare opens a picker: ⇥ ticks a row, ⌃A every row shown, ↵ brings them back", "Bring a parked session or a team's parked ones back; bare opens a picker"},
	newCommand:             {"[<name>] [" + dirKeyword + " <dir>] [flags]", "start an agent without leaving this chat (in a team chat it joins that team); flags: " + strings.Join(newFlagNames(), " ") + "; a flag's value is one word, so a path with a space goes through `wake new`", "Start an agent without leaving this chat; takes spawn flags"},
	nameCommand:            {"<new-name>", "rename a session", menuAsHelp},
	taskCommand:            {"<what it is on>", "set the label beside a session's name", "Set the label beside a session's name"},
	colorCommand:           {"<colour>", "an identity hue (" + strings.Join(rpc.ColorNames, " ") + "), or " + rpc.ColorNone + " to clear", "Give a session an identity colour, or clear it"},
	teamCommand:            {"<name>|" + rpc.TeamLeave + " <name>|" + rpc.TeamNone, "put a session on a team - it can be on several, and " + agentPrefix + "<name> then reaches them all - " + rpc.TeamLeave + " <name> leaves one, " + rpc.TeamNone + " leaves every one", "Put a session on a team, take it off one, or off all"},
	quitCommand:            {"", "end one session and what it started, and drop its row - its transcript stays for /resume - or every live one of a team after a confirm", "End a session and what it started; its transcript stays"},
	parkCommand:            {"", "park one session, as ⌃C does, or every live one of a team; " + resumeVerb + " brings them back", "Park a session, or a team's live ones; /resume brings them back"},
	pauseCommand:           {"", "stop a turn, as esc does - one session's, or every mid-turn one of a team, leaving any waiting on you; queued messages stay", "Stop a turn as esc does, for one session or a team"},
	adoptCommand:           {"[<id> ...]", "adopt a claude session this machine already has; bare lists them in main chat", "Adopt a claude session this machine already has"},
	mcpCommand:             {"", "an agent's MCP servers: status, sign in, reconnect, turn on or off, tools", "An agent's MCP servers: status, sign in, reconnect, tools"},
	managerCommand:         {"", "the switch: start the manager, wake a parked one, or park a running one", "Start the manager, wake a parked one, or park a running one"},
	managerStopCommand:     {"", "end the manager for good; a fresh " + managerVerb + " starts a new one", "End the manager for good"},
	boardCommand:           {"", "the fleet as one row per agent; ⇥ tiles it into a live wall", "The fleet as one row per agent"},
	loginCommand:           {"", "the auth panel: sign in, or check whether this machine is", "Sign in, or check whether this machine is"},
	groupchatFilterCommand: {"[on|off]", "whether a lone " + agentPrefix + "name narrows main chat and team chats by default; bare reports", "Whether a lone @name narrows main chat and team chats"},
	groupchatFoldCommand:   {"[on|off]", "whether long replies, peer messages and command output fold in main chat and team chats; bare flips it", "Whether long replies fold in main chat and team chats"},
	reauthCommand:          {"", "recover sessions an expired shared login knocked out", "Recover sessions an expired shared login knocked out"},
	workflowsCommand:       {"", "a Workflow run's phases and agents: filter, stop, relaunch or save one", "A Workflow run's phases and agents: filter, stop, relaunch, save"},
	statusCommand:          {"", "an agent's own facts: state, ids, model, context, effort, team, builds, and what this window holds; read-only", "An agent's own facts: state, model, context, team and builds"},
	prsCommand:             {"", "the fleet's pull requests with what GitHub says of each, asked once when it opens; ↵ opens the agent, o the browser, r asks again, d dismisses one; a merge made on GitHub shows at the next /prs or r, never before", "The fleet's pull requests and what GitHub says of each"},
	usageCommand:           {"", "the plan's limits and each agent's turns, tokens and context, with tokens by model; @who lists that agent's models; read-only", "Plan limits, and each agent's turns, tokens and context"},
	wakeNameCommand:        {"[<name>]", "rename this fleet; bare says its name", "Rename this fleet; bare says its name"},
	wakeHelpCommand:        {"[<filter>]", "every key and command Wake has, narrowed as you type", "Every key and command Wake has, narrowed as you type"},
	jumpCommand:            {"[<filter>]", "find an agent by a few letters of its name and open it in a new pane; ⌃F is the same", "Find an agent by a few letters of its name and open it"},
	searchCommand:          {"[<words>]", "find words in any agent's conversation, newest first, and open the message in a new pane; every word must be in one message", "Find words in any agent's conversation, newest first"},
	chatCommand:            {"<team|none>", "open that team's group chat in a new column, or none for the agents with no team; a plain line typed in it goes to the whole group", "Open a team's group chat in a new column"},
	forkCommand:            {"", "branch a conversation: a new agent with its history so far, as `wake fork` does; bare is the one with the keys, or in main chat the one the sidebar has picked", "Branch a conversation into a new agent with its history"},
	pingCommand:            {"[on|off]", "a ping when an agent starts waiting on you while this window is in the background (at most one a minute), or, aimed at an agent, when its turn ends, even with this window in front; bare says its state", "Ping when an agent waits on you; aimed at one, when its turn ends"},
	timestampsCommand:      {"[on|off|<zone>]", "the time on each message head, in this window; a zone (PT, MT, CT, ET, UTC, local, or an IANA name) sets the clock and turns it on; the setting is kept for this machine", "Show the time on each message head, in a zone if you name one"},
	friendsCommand:         {"[" + strings.Join(friendOptions(), "|") + "]", "the friend on the usage bar; bare opens a picker that previews in the corner", "Pick the friend on the usage bar"},
	sinceCommand:           {"", "jump to the \"you left off here\" rule, where the lines that came while you were away begin, and again to come back to the newest line (" + helpRoomOnly + ")", "Jump to where you left off in a chat, and back to the newest line"},
	sentCommand:            {"", "jump to the last message you sent in this pane - main chat, a team chat or a conversation - and again to the one before; Home does the same on an empty box", "Jump to the last message you sent, and the one before"},
	unpinCommand:           {"[all]", "dismiss the newest pin this pane shows, or every one with `all`; the pin goes for every window, since the daemon holds it", "Dismiss the newest pin here, or all of them"},
	awayCommand:            {"", "what happened while you were away: a row per agent with the first line of its last message, blocked ones first; offered on its own when the window comes back after " + awayAfter.String() + " out; l goes to the rule (" + helpRoomOnly + ")", "What happened in a chat while you were away, blocked agents first"},
	appCommand:             {"", "open a cloud agent in the Claude app, where its waiting questions are answered; bare is the conversation you are in or, in main chat, the roster's pick", "Open a cloud agent in the Claude app"},
	homeCommand:            {"", "bring a cloud agent home: its conversation is copied down and resumed here as a local agent in a clean checkout of its repository; the cloud session keeps running", "Bring a cloud agent home as a local agent"},
	cloudCommand:           {"[instructions <path>|none [--team <team>]|save <dir>|off]", "the machine's cloud settings: bare shows them; instructions is the file whose text opens every cloud agent's first message, one per team with --team; save is where each cloud agent's conversation is copied when it goes idle", "Show or set the cloud agent settings"},
	clearCommand:           {"", "empty main chat in this window (a team chat empties itself); no agent is touched", "Empty this chat in this window; no agent is touched"},
	effortCommand:          {"", "pick a reasoning level in a box you can filter", "Pick a reasoning level in a box you can filter"},
	modelCommand:           {"", "pick a model by version in a box you can filter, or type an id", "Pick a model by version, or type an id"},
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
