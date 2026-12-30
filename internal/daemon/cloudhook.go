package daemon

// The one place a cloud row's frames are answered. dispatch asks first; a frame
// that is a cloud row's, or a cloud verb, never reaches the code that looks for a
// process. What a cloud agent can do is served here (send, stop, rename, colour,
// team, history through history.go, bring home) and everything that needs a process
// of Wake's is refused with a sentence that names the agent and the verb.

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// timeNow is time.Now, a var so tests can hold the clock.
var timeNow = time.Now

// cloudRefusals are the verbs a cloud agent has no process for, and what to do
// instead. A frame kind absent here and not served is refused with no advice.
var cloudRefusals = map[string]struct{ verb, advice string }{
	rpc.FramePark:          {"be parked", "it runs in Claude's cloud and keeps running; /quit forgets it here"},
	rpc.FrameWake:          {"be woken", "it is never parked"},
	rpc.FrameInterrupt:     {"be interrupted", "there is no direct stop for a cloud agent: open it in the Claude app"},
	rpc.FrameKill:          {"be killed", "there is no process of Wake's to kill: open it in the Claude app to stop it"},
	rpc.FrameMode:          {"change its permission mode", "a cloud agent's mode is chosen when it starts"},
	rpc.FrameAllow:         {"be allowed anything from here", "its questions are answered in the Claude app"},
	rpc.FrameDeny:          {"be denied anything from here", "its questions are answered in the Claude app"},
	rpc.FrameAnswer:        {"be answered from here", "its questions are answered in the Claude app"},
	rpc.FrameRecall:        {"take a message back", "a message it has been handed cannot be recalled"},
	rpc.FrameRewind:        {"rewind", "bring it home with /home and rewind the copy"},
	rpc.FrameRewindFiles:   {"rewind its files", "bring it home with /home and rewind the copy"},
	rpc.FrameRewindBoth:    {"rewind", "bring it home with /home and rewind the copy"},
	rpc.FrameRewindPreview: {"rewind", "bring it home with /home and rewind the copy"},
	rpc.FrameRewindTargets: {"rewind", "bring it home with /home and rewind the copy"},
	rpc.FrameStopRun:       {"stop a workflow", "workflows run in the cloud; stop them in the Claude app"},
	rpc.FrameMCPList:       {"show its MCP servers", "they belong to its cloud session"},
	rpc.FrameMCPReconnect:  {"reconnect an MCP server", "they belong to its cloud session"},
	rpc.FrameMCPEnable:     {"switch an MCP server", "they belong to its cloud session"},
	rpc.FrameMCPDisable:    {"switch an MCP server", "they belong to its cloud session"},
	rpc.FrameMCPSignIn:     {"sign in to an MCP server", "they belong to its cloud session"},
	rpc.FrameMCPCallback:   {"sign in to an MCP server", "they belong to its cloud session"},
	rpc.FrameMCPSignOut:    {"sign out of an MCP server", "they belong to its cloud session"},
	rpc.FrameWorkflows:     {"list workflows", "they run in the cloud"},
	rpc.FrameWorkflowAgent: {"show a workflow's agent", "they run in the cloud"},
	rpc.FrameSubagent:      {"show a subagent", "they run in the cloud"},
	rpc.FrameSaveWorkflow:  {"save a workflow", "they run in the cloud"},
	rpc.FrameLabel:         {"be relabelled", "its label is the directory it was started from"},
}

// route is dispatch behind the cloud hook: a cloud verb, or a frame addressed to a
// cloud row, is answered here and never reaches the code that looks for a process.
func (s *server) route(ctx context.Context, c *client, f rpc.Frame) {
	if !s.dispatchCloud(c, f) {
		s.dispatch(ctx, c, f)
	}
}

// dispatchCloud answers a frame that is a cloud verb or addressed to a cloud row,
// and reports whether it did. Everything else is dispatch's.
func (s *server) dispatchCloud(c *client, f rpc.Frame) bool {
	switch f.Kind {
	case rpc.FrameSpawn:
		if f.Cloud == nil {
			return false
		}
		s.cloudSpawn(c, f)
		return true
	case rpc.FrameFork:
		if f.ParentID != "" && s.holdsCloud(f.ParentID) {
			c.enqueue(errorFrame(f.SessionID, s.cloudName(f.ParentID)+" is a cloud agent: it cannot be forked from here. /home brings it home as a local agent, which can be"))
			return true
		}
		return false
	case rpc.FrameCloudConfig:
		s.cloudConfig(c, f)
		return true
	case rpc.FrameCloudWatch:
		if s.holdsCloud(f.SessionID) {
			s.cloud().noteWatched(f.SessionID, timeNow())
			s.cloudKick()
		}
		return true
	case rpc.FrameCloudHome:
		s.cloudHome(c, f)
		return true
	}
	if f.SessionID == "" || !s.holdsCloud(f.SessionID) {
		return false
	}
	switch f.Kind {
	case rpc.FrameHistory:
		s.cloud().noteWatched(f.SessionID, timeNow())
		s.cloudKick()
		return false // history.go reads the conversation's copy
	case rpc.FrameRoomHistory, rpc.FrameCommandNotes:
		// Main chat's restore is no one reading the conversation; and a cloud session has no
		// commands to list, which the ordinary answer for a session with none already says.
		return false
	case rpc.FrameSend:
		s.cloudSend(c, f)
	case rpc.FrameStop:
		s.cloudForget(c, f.SessionID)
	case rpc.FrameRename, rpc.FrameColor, rpc.FrameTeam, rpc.FrameTeamLeave:
		s.cloudMeta(c, f)
	default:
		c.enqueue(errorFrame(f.SessionID, s.cloudRefusal(f)))
	}
	return true
}

// cloudName is a row's name for a sentence.
func (s *server) cloudName(id string) string {
	if a, ok := s.cloud().get(id); ok {
		return a.Name
	}
	return id
}

// cloudRefusal is the sentence for a verb a cloud agent has no process for.
func (s *server) cloudRefusal(f rpc.Frame) string {
	a, _ := s.cloud().get(f.SessionID)
	r, known := cloudRefusals[f.Kind]
	if !known {
		return fmt.Sprintf("%s is a cloud agent: %q is not something Wake can do to one", a.Name, f.Kind)
	}
	msg := fmt.Sprintf("%s is a cloud agent: it cannot %s from here", a.Name, r.verb)
	if r.advice != "" {
		msg += " (" + r.advice
		if a.URL != "" && strings.HasSuffix(r.advice, "Claude app") {
			msg += ": " + a.URL
		}
		msg += ")"
	}
	return msg
}
