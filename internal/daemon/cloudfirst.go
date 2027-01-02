package daemon

import "strings"

// What every cloud agent is told whatever the operator's instructions say, and the
// shape of its first message. A cloud session ignores --append-system-prompt
// (verified 2.1.358), so everything rides in the first user message.

// cloudRules are Wake's own, ahead of the task and not the operator's to edit:
// the two things a cloud agent does by default that the operator forbids or that
// would, once the operator approved the card it raises, lock Wake out of it.
const cloudRules = `Rules for this session. They override anything else you are told or default to:
- Never add a Claude-Session line to a commit message, a "Generated with Claude Code" footer to a pull request, or any other mention of Claude or an AI to a commit, a pull request title or body, a comment or a file.
- Never message, or start a session on, the user's own computer. Reporting is done by the pull request and by your last message in this conversation.
- A question you ask can only be answered in the Claude app. Decide small things yourself; if you are blocked, stop and say exactly what you need.`

// cloudWaiting is the task of a session started with none: its task arrives next.
const cloudWaiting = "Your task has not been given yet. Wait: it arrives as your next message."

// firstMessage is the session's opening message: the operator's instructions, then
// Wake's rules, then the task (or the wait for one).
func firstMessage(instructions, task string) string {
	var b strings.Builder
	// Never opens with a dash: the message is the value of --cloud, and claude would read one as an option.
	b.WriteString("Instructions for this session.\n\n")
	if text := strings.TrimSpace(instructions); text != "" {
		b.WriteString(text)
		b.WriteString("\n\n---\n")
	}
	b.WriteString(cloudRules)
	b.WriteString("\n\n---\nTask:\n")
	if t := strings.TrimSpace(task); t != "" {
		b.WriteString(t)
	} else {
		b.WriteString(cloudWaiting)
	}
	return b.String()
}
