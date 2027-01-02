package ui

// What the UI says before a keystroke does something local to a cloud agent.
//
// A cloud agent has no process here, so park, interrupt, a permission mode, a
// rewind, a fork and the MCP menu have nothing to act on. The daemon refuses each
// frame with a sentence, but a refusal that arrives after the keystroke is a
// surprise where a local check is free, so every site that acts on a selected or
// focused agent asks cloudRefusal first and says this instead. One helper, one
// table: a site that skips it still gets the daemon's sentence, never a silent
// local effect.

import (
	"fmt"

	"github.com/DilanDoshi/wake/internal/notice"
)

// cloudAction is a local-only verb a cloud agent cannot be given.
type cloudAction int

const (
	cloudPark cloudAction = iota
	cloudInterrupt
	cloudMode
	cloudFork
	cloudMCP
	cloudBang
	cloudWorkflows
)

// cloudRefusals is what each verb cannot do to a cloud agent, and where to go for it.
var cloudRefusals = map[cloudAction]string{
	cloudPark:      "cannot be parked from here; it keeps running in the Claude app (" + appVerb + " opens it, " + quitVerb + " drops its row)",
	cloudInterrupt: "cannot be interrupted from here; open it in the Claude app (" + appVerb + ")",
	cloudMode:      "has no permission mode to change from here; open it in the Claude app (" + appVerb + ")",
	cloudFork:      "cannot be forked from here; " + homeVerb + " brings it here as a local agent, which can be",
	cloudMCP:       "has no MCP servers to list from here; open it in the Claude app (" + appVerb + ")",
	cloudBang:      "cannot run a !command: it has no directory on this machine; open it in the Claude app (" + appVerb + ")",
	cloudWorkflows: "has no workflows to list from here; open it in the Claude app (" + appVerb + ")",
}

// cloudRefusal is the sentence for doing verb to this agent, or "" for a local one.
func cloudRefusal(agent Agent, verb cloudAction) string {
	if !agent.IsCloud() {
		return ""
	}
	return fmt.Sprintf("%s%s is a cloud agent and %s", agentPrefix, agent.Name, cloudRefusals[verb])
}

// cloudRefused says that sentence as a notice and reports whether it did: the
// caller returns without writing anything.
func (a App) cloudRefused(id string, verb cloudAction) bool {
	agent, ok := a.fleet.Agent(id)
	if !ok {
		return false
	}
	if said := cloudRefusal(agent, verb); said != "" {
		notice.Report("%s", said)
		return true
	}
	return false
}

// isCloud is whether the session with this id is a cloud agent.
func (a App) isCloud(id string) bool {
	agent, ok := a.fleet.Agent(id)
	return ok && agent.IsCloud()
}
