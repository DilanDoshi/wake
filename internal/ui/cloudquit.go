package ui

// What ⌃Q says of the cloud agents. It parks the agents that run here; a cloud
// agent runs on Claude's machines and has no process to park, so it goes on
// running, and using the plan, after Wake closes. They are never counted as
// parked or carried forward, and the words name them, since a quit that said
// nothing would be read as having stopped them.

import (
	"strings"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// cloudRunning is the names of the cloud agents a ⌃Q now would leave running, in
// the roster's order. An ended row is gone from the roster's point of view.
func (a App) cloudRunning() []string {
	var names []string
	for _, agent := range a.fleet.Agents() {
		if agent.IsCloud() && agent.State != rpc.StateEnded {
			names = append(names, agent.Name)
		}
	}
	return names
}

// CloudRunningWords is that sentence, " 2 cloud agents keep running, using your plan:
// nora, luca.", or nothing when there are none. It is a sentence of its own, put after
// WayBack's, so the interrupt that sentence may name cannot read as about them. Exported
// for cmd/wake's exit line.
func CloudRunningWords(names []string) string {
	if len(names) == 0 {
		return ""
	}
	verb := "keep"
	if len(names) == 1 {
		verb = "keeps"
	}
	return " " + plural(len(names), "cloud agent") + " " + verb + " running, using your plan: " + strings.Join(names, ", ") + "."
}

// withCloudFirst puts the cloud sentence first on the notice row, which cuts what does not fit and
// whose way back is long; the exit line, printed whole, puts the same sentence after its way back
// (cmd/wake's parkAllLine). Either way the interrupt the way back names cannot read as about them.
func withCloudFirst(notice string, names []string) string {
	cloud := strings.TrimSpace(CloudRunningWords(names))
	if cloud == "" {
		return notice
	}
	return cloud + " " + upperFirst(notice)
}
