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
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// cloudWatchFailed names the write that could not happen, for the notice row.
const cloudWatchFailed = "telling the daemon which cloud conversation is on screen"

// anyCloud reports whether the fleet holds a cloud row, a scan of a map, so a
// window with none pays nothing per message.
func (f Fleet) anyCloud() bool {
	for _, a := range f.agents {
		if a.IsCloud() {
			return true
		}
	}
	return false
}

// dueCloudWatch is the seam's half: the watch frames this message owes, in one write.
func (a App) dueCloudWatch(msg tea.Msg) (App, tea.Cmd) {
	if a.windowBlurred || (!a.fleet.anyCloud() && len(a.cloudWatched) == 0) {
		return a, nil
	}
	_, beat := msg.(heartbeatMsg)
	now := clock()
	held := map[string]time.Time{}
	var frames []rpc.Frame
	for _, id := range a.drawnIDs() {
		if !a.isCloud(id) {
			continue
		}
		last, told := a.cloudWatched[id]
		if !told || beat && now.Sub(last) >= rpc.CloudWatchEvery {
			frames, last = append(frames, rpc.Frame{Kind: rpc.FrameCloudWatch, SessionID: id}), now
		}
		held[id] = last
	}
	if !maps.Equal(held, a.cloudWatched) {
		a.cloudWatched = held
	}
	return a, a.write(cloudWatchFailed, frames...)
}
