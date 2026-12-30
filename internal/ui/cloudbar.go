package ui

// What a cloud agent's conversation says about itself: its bar and banner name the
// cloud and how stale the conversation on screen can be, and a session asking its
// operator something pins one line saying where to answer it. A cloud agent has no
// model, context or permission mode here, so none of those segments is drawn.

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"
)

const (
	cloudJustNow = "read just now"
	cloudNotRead = "not read yet"

	// cloudAgeStep is how coarsely the age is told in seconds: the bar is drawn per change, and
	// an age to the second would be a change per second.
	cloudAgeStep = 5

	// cloudWaitingPin is the one row a waiting cloud agent's conversation holds above its box.
	cloudWaitingPin = "waiting on you: open it in the Claude app (" + appVerb + ")"

	// cloudWaitingShort is the same where the pane cannot hold it, so the command is never cut.
	cloudWaitingShort = "waiting on you: " + appVerb + " opens it"
)

// cloudNow is the clock the bar's age reads. A var so a test can hold it.
var cloudNow = time.Now

// cloudReadWords is how long ago the conversation on screen was copied down, in
// steps, or "" for a local agent.
func cloudReadWords(a Agent) string {
	if a.cloud == nil {
		return ""
	}
	if a.cloud.readAt == 0 {
		return cloudNotRead
	}
	ago := cloudNow().Sub(time.UnixMilli(a.cloud.readAt))
	switch {
	case ago < cloudAgeStep*time.Second:
		return cloudJustNow
	case ago < time.Minute:
		return fmt.Sprintf("read %ds ago", int(ago.Seconds())/cloudAgeStep*cloudAgeStep)
	case ago < time.Hour:
		return fmt.Sprintf("read %dm ago", int(ago.Minutes()))
	case ago < 24*time.Hour:
		return fmt.Sprintf("read %dh ago", int(ago.Hours()))
	}
	return fmt.Sprintf("read %dd ago", int(ago.Hours())/24)
}

// cloudBar is the bar of a cloud agent's conversation: the cloud, what it runs on,
// how stale the page is, a state claude did not say, and where this machine started
// it. Packed like the local bar's rows, the first facts first.
func cloudBar(a Agent, width, rows int) string {
	segs := []string{cloudGlyph + " cloud"}
	if a.cloud.repo != "" {
		segs = append(segs, a.cloud.repo)
	}
	segs = append(segs, cloudReadWords(a))
	if a.cloudUnknown() {
		segs = append(segs, cloudStateUnknown)
	}
	if dir := shortPath(a.Cwd); dir != "" {
		segs = append(segs, dir)
	}
	var out []string
	for rest := segs; len(out) < rows && len(rest) > 0; {
		row, more := takeRow(rest, width)
		out, rest = append(out, ansi.Truncate(oneRow(row), width, ellipsis)), more
	}
	return HintStyle.Render(strings.Join(out, "\n"))
}

// cloudPinRows is the row a waiting cloud agent's conversation pins, 0 for any other
// and for a pane too short to spare it (queuedPinMinPane's floor, held by the same test).
func (d DM) cloudPinRows() int {
	if d.Agent.cloudWaiting() && d.height >= queuedPinMinPane {
		return 1
	}
	return 0
}

// cloudPin is that row, drawn.
func (d DM) cloudPin(width int) string {
	if d.cloudPinRows() == 0 {
		return ""
	}
	words := cloudWaitingPin
	if ansi.StringWidth(words) > width {
		words = cloudWaitingShort
	}
	return warnStyle.Render(ansi.Truncate(words, max(width, 1), ellipsis))
}

// cloudStatusRows are what /status adds under a cloud agent's name and id: where it runs and when the page
// was read, and the team and label any agent has. No model, context, mode or MCP: it has none here.
func (a App) cloudStatusRows(agent Agent, v StatusView) [][2]string {
	c := agent.cloud
	return [][2]string{
		{"Cloud session", c.id},
		{"Address", c.url},
		{"Repository", c.repo},
		{"Conversation", cloudReadWords(agent)},
		{"Brought home", c.home},
		{"Directory", shortPath(v.Cwd)},
		{"Team", strings.Join(agent.TeamList(), ", ")},
		{"Label", agent.Label},
		{"Wake", a.wakeBuilds()},
	}
}
