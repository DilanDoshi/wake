package ui

// Telling the daemon which cloud conversation is on screen. A cloud agent's
// conversation is copied down by the daemon, and it copies while a window is
// reading it, so a window says so when a pane draws the conversation and then
// every rpc.CloudWatchEvery; the daemon lets a row go unwatched for longer than
// that, so one lost frame costs nothing.
//
// The repeat rides the heartbeat that already ticks while any agent works: no
// timer of its own, and none of this runs for a conversation no pane draws or in
// a window the terminal says is blurred. Opening is any message that finds a
// drawn cloud conversation the daemon was not yet told of, whichever way it was
// opened; letting one go forgets it, so the next open tells again.

import (
	"maps"
	"slices"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// cloudWatchFailed names the write that could not happen, for the notice row.
const cloudWatchFailed = "telling the daemon which cloud conversation is on screen"

// dueCloudWatch is the seam's half: the watch frames this message owes, in one write. It reads the
// panes the seam already measured (drawn), looks each up without copying its agent, and allocates
// only when a pane is to be told of or has been let go: a window with cloud rows on the roster and
// none on screen pays a lookup per drawn pane and nothing else.
func (a App) dueCloudWatch(msg tea.Msg, drawn []string) (App, tea.Cmd) {
	if a.windowBlurred {
		return a, nil
	}
	_, beat := msg.(heartbeatMsg)
	now := clock()
	var frames []rpc.Frame
	for _, id := range drawn {
		if !a.fleet.agents[id].IsCloud() {
			continue
		}
		if last, told := a.cloudWatched[id]; !told || beat && now.Sub(last) >= rpc.CloudWatchEvery {
			frames = append(frames, rpc.Frame{Kind: rpc.FrameCloudWatch, SessionID: id})
		}
	}
	var gone []string
	for id := range a.cloudWatched {
		if !slices.Contains(drawn, id) {
			gone = append(gone, id)
		}
	}
	if len(frames) == 0 && len(gone) == 0 {
		return a, nil
	}
	told := maps.Clone(a.cloudWatched)
	if told == nil {
		told = map[string]time.Time{}
	}
	for _, f := range frames {
		told[f.SessionID] = now
	}
	for _, id := range gone {
		delete(told, id)
	}
	a.cloudWatched = told
	return a, a.write(cloudWatchFailed, frames...)
}
