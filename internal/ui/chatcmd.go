package ui

// /chat <team>: a team's group chat, opened in a new column as the roster's team
// header opens it (teamchat.go).

import (
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
)

// chatCommand opens a team's chat. No recorded slash_commands carries the word, so it
// is claimed on the corpus rule, as `new` and `login` are.
const chatCommand = "chat"
const chatVerb = SlashPrefix + chatCommand // for resumeVerb's reason

// chatUsage is what /chat says when it is given no team, or more than one word.
const chatUsage = chatVerb + " <team> opens that team's group chat in a new column"

// openChatMsg is /chat's open, handed back to Update: the command table is read
// while the package initializes, and opening a pane lays out the window, which
// reads that table (completionRows) - an initialization cycle if done here.
type openChatMsg struct{ team string }

// openChat is /chat: the team named, with the @ or without it, in a new column - or
// in place of the pane shown where the window carries one column, as a click on
// an agent opens one. A team already open is only focused.
func (a App) openChat(arg string) (App, tea.Cmd) {
	team := strings.ToLower(strings.TrimPrefix(arg, agentPrefix))
	if team == "" || strings.ContainsAny(team, " \t") {
		notice.Report("%s", chatUsage)
		return a, nil
	}
	return a.clearDraft(), func() tea.Msg { return openChatMsg{team} }
}
