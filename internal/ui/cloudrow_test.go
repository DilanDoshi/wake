package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/rpc"
)

var cloudMarkStyles = []struct {
	name  string
	style cloudMarkStyle
}{{"after the name", cloudMarkAfter}, {"chip before the name", cloudMarkChip}, {"tool line", cloudMarkLine}}

// withCloudMark runs a test body with one candidate drawn, and puts the selector back.
func withCloudMark(t *testing.T, style cloudMarkStyle) {
	t.Helper()
	was := cloudMark
	cloudMark = style
	t.Cleanup(func() { cloudMark = was })
}

// cloudAgent is a cloud row as the fleet folds it.
func cloudAgent(t *testing.T, name, state string, c rpc.CloudStatus) Agent {
	t.Helper()
	a, ok := cloudFleet(t, cloudReport("c-"+name, name, state, c)).Agent("c-" + name)
	if !ok {
		t.Fatalf("no agent for %s", name)
	}
	return a
}

// cloudRowOf is what the roster draws for one agent at a width, ANSI stripped.
func cloudRowOf(a Agent, width int) []string {
	rows := Roster{}.rows(a, nil, width)
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = stripANSI(r)
	}
	return out
}

var cloudStates = []struct {
	name  string
	state string
	c     rpc.CloudStatus
	words string // what a row says of the state, in every style that says it
}{
	{"working", rpc.StateWorking, rpc.CloudStatus{StateKnown: true}, "working"},
	{"idle", rpc.StateIdle, rpc.CloudStatus{StateKnown: true}, "idle"},
	{"waiting", rpc.StateBlocked, rpc.CloudStatus{StateKnown: true, Waiting: true}, "waiting"},
	{"unknown", rpc.StateIdle, rpc.CloudStatus{}, "state unknown"},
}

// Every candidate marks a cloud row with the cloud, at the default width and a narrow one, and
// draws exactly the rows rowsFor promised.
func TestEveryCloudMarkDrawsWithinTheRowAndAsManyRowsAsPromised(t *testing.T) {
	forceColour(t)
	for _, m := range cloudMarkStyles {
		for _, s := range cloudStates {
			for _, width := range []int{19, 13} {
				t.Run(fmt.Sprintf("%s/%s/%d", m.name, s.name, width), func(t *testing.T) {
					withCloudMark(t, m.style)
					a := cloudAgent(t, "nora", s.state, s.c)
					rows := Roster{}.rows(a, nil, width)
					if len(rows) != rowsFor(a, nil) {
						t.Fatalf("drew %d rows, rowsFor said %d:\n%s", len(rows), rowsFor(a, nil), strings.Join(rows, "\n"))
					}
					plain := cloudRowOf(a, width)
					if !strings.Contains(strings.Join(plain, "\n"), "☁") {
						t.Errorf("no cloud on the row:\n%s", strings.Join(plain, "\n"))
					}
					for _, line := range rows {
						if w := lipgloss.Width(line); w > width {
							t.Errorf("a row is %d cells in a %d-cell room: %q", w, width, stripANSI(line))
						}
					}
				})
			}
		}
	}
}

// The state says what claude said, and a state claude did not say is never drawn as idle.
func TestACloudRowSaysItsStateAndNeverDrawsAnUnknownOneAsIdle(t *testing.T) {
	for _, m := range cloudMarkStyles {
		withCloudMark(t, m.style)
		unknown := cloudAgent(t, "nora", rpc.StateIdle, rpc.CloudStatus{})
		rows := cloudRowOf(unknown, 19)
		if !strings.HasPrefix(rows[0], unknownGlyph+" nora") && m.style != cloudMarkChip {
			t.Errorf("%s: an unknown state opens %q, want the unknown glyph %q", m.name, rows[0], unknownGlyph)
		}
		if got := strings.Join(rows, "\n"); !strings.Contains(got, "state unknown") || strings.Contains(got, "idle") || strings.Contains(got, glyphOf(rpc.StateIdle)) {
			t.Errorf("%s: an unknown state draws\n%s", m.name, got)
		}
	}
	withCloudMark(t, cloudMarkLine)
	for _, s := range cloudStates[:2] {
		if got := strings.Join(cloudRowOf(cloudAgent(t, "nora", s.state, s.c), 19), "\n"); !strings.Contains(got, s.words) {
			t.Errorf("%s row draws\n%s\nwant %q", s.name, got, s.words)
		}
	}
}

// A session asking its operator something is a blocked row that says where to answer it.
func TestAWaitingCloudRowSaysWhereToAnswer(t *testing.T) {
	for _, m := range cloudMarkStyles {
		withCloudMark(t, m.style)
		a := cloudAgent(t, "nora", rpc.StateBlocked, rpc.CloudStatus{StateKnown: true, Waiting: true})
		if got := strings.Join(cloudRowOf(a, 40), "\n"); !strings.Contains(got, "waiting in the Claude app") {
			t.Errorf("%s at 40 columns: %q", m.name, got)
		}
		if got := strings.Join(cloudRowOf(a, 19), "\n"); !strings.Contains(got, "waiting in app") {
			t.Errorf("%s at the row's 19 columns: %q", m.name, got)
		}
	}
}

// A local agent is drawn as it was, and a cloud row's own tool line (history copied down brings
// tool calls) never takes the place of the cloud's.
func TestACloudRowShowsNoToolLine(t *testing.T) {
	withCloudMark(t, cloudMarkLine)
	a := cloudAgent(t, "nora", rpc.StateWorking, rpc.CloudStatus{StateKnown: true})
	a.Tool, a.ToolArg = "Bash", "go test"
	if got := strings.Join(cloudRowOf(a, 19), "\n"); strings.Contains(got, "Bash") || !strings.Contains(got, "cloud · working") {
		t.Errorf("a cloud row draws\n%s", got)
	}
}

// The selector is an input to a row, so a kept row of another candidate is never served.
func TestACloudRowsKeptDrawingFollowsTheSelector(t *testing.T) {
	t.Cleanup(emptyMemos())
	forceColour(t)
	a := cloudAgent(t, "nora", rpc.StateIdle, rpc.CloudStatus{StateKnown: true})
	draw := func(style cloudMarkStyle) string {
		withCloudMark(t, style)
		return strings.Join(Roster{}.rowLines(rosterItem{agent: a}, noSubsOf, memoRowWidth), "\n")
	}
	if line, after := draw(cloudMarkLine), draw(cloudMarkAfter); line == after {
		t.Errorf("two candidates drew one row: %q", stripANSI(after))
	}
}

// The strip counts a state claude did not say as its own, and never as idle or done.
func TestTheStripCountsAnUnknownCloudStateApart(t *testing.T) {
	a := cloudAgent(t, "nora", rpc.StateIdle, rpc.CloudStatus{})
	b := cloudAgent(t, "luca", rpc.StateIdle, rpc.CloudStatus{StateKnown: true})
	got := stripANSI(awarenessStrip([]Agent{a, b}, noSubsOf, "", 80))
	if !strings.Contains(got, "1 idle") || !strings.Contains(got, "1 unknown") {
		t.Errorf("the strip reads %q, want one idle and one unknown", got)
	}
}

// A cloud agent waiting on its operator is a stop like any agent's: counted as needing you, and
// the place ⌃X goes to.
func TestAWaitingCloudAgentNeedsYouInTheStripAndForCtrlX(t *testing.T) {
	a := cloudRoom(t) // luca waits; nora works; sydney, thea and the others are local
	got := stripANSI(awarenessStrip(a.fleet.Agents(), noSubsOf, "", 120))
	if !strings.Contains(got, "1 need you") {
		t.Errorf("the strip reads %q, want luca counted as needing you", got)
	}
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlX})
	if a.focus != "c2" {
		t.Errorf("⌃X went to %q, want luca (c2), the one agent waiting", a.focus)
	}
}
