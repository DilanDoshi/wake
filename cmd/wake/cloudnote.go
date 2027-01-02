package main

import (
	"fmt"
	"strings"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// Cloud agents run on Claude's cloud, which Wake cannot stop: a quit or a stop ends
// everything else and these keep running, and using the plan, until they are
// stopped and archived in the Claude app. So the words that end a fleet name them.

// cloudAgents are the cloud rows of a report, by name.
func cloudAgents(st rpc.Status) []rpc.SessionStatus {
	var out []rpc.SessionStatus
	for _, s := range st.Sessions {
		if s.Cloud != nil {
			out = append(out, s)
		}
	}
	return out
}

// withCloudNote is what `wake stop` says, and what it does to the cloud agents named.
func withCloudNote(line string, st rpc.Status) string {
	cloud := cloudAgents(st)
	if len(cloud) == 0 {
		return line
	}
	names := make([]string, len(cloud))
	for i, s := range cloud {
		names[i] = s.Name
	}
	noun := "cloud agents"
	if len(cloud) == 1 {
		noun = "cloud agent"
	}
	return fmt.Sprintf("%s Forgetting %d %s, which keep%s running in Claude's cloud and using your plan until stopped and archived in the Claude app: %s.",
		line, len(cloud), noun, keepsWord(len(cloud)), strings.Join(names, ", "))
}

// cloudLine is a status row's cloud part: its Claude id, and what is not known or needs you.
func cloudLine(c *rpc.CloudStatus) string {
	line := "  cloud " + c.ID
	switch {
	case c.Waiting:
		line += " (waiting on you in the Claude app)"
	case !c.StateKnown:
		line += " (state unknown)"
	}
	return line
}

func keepsWord(n int) string {
	if n == 1 {
		return "s"
	}
	return ""
}
