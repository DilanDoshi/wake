package ui

// The sidebar says why a stopped agent stopped: a blocked agent's tool row opens
// with an amber `?`, and a finished agent that opened a pull request names it
// (owner's 2026-12-23 pick, option C of the status-line mockups). Working, idle
// and parked rows are drawn as they were.

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// sidebarRowWidth is the room inside a section's walls at the default sidebar.
const sidebarRowWidth = rosterWidth - dividerWidth - 2*boxInset

// turnStart is when the turn doneWith's agent finished began.
var turnStart = time.Unix(100, 0)

// doneWith is an agent whose last turn ended well and in which its tools printed these pull
// requests: the `✔` row. They arrive through withPRs, as a report's do.
func doneWith(prs ...rpc.PR) Agent {
	a := Agent{ID: "s1", Name: "sage", State: rpc.StateIdle, startedAt: turnStart, watchedStart: true, doneAt: turnStart.Add(time.Minute)}
	return a.withPRs(prs)
}

func otherPR(num int) rpc.PR { return rpc.PR{Repo: "acme/wake-landing", Num: num} }

// The mark is the whole change for an agent that already shows its tool: the row
// said what it wanted and not that it was waiting, which only the colour told.
func TestABlockedAgentsToolRowOpensWithAnAmberQuestionMark(t *testing.T) {
	forceTrueColour(t)
	a := Agent{ID: "s1", Name: "juno", State: rpc.StateBlocked, Tool: "Bash", ToolArg: "make ci"}

	rows := Roster{}.rows(a, nil, sidebarRowWidth)

	if len(rows) != 2 {
		t.Fatalf("a blocked agent with a tool draws %d rows, want its name and its tool: %q", len(rows), rows)
	}
	if got, want := stripANSI(rows[1]), "  ? Bash(make ci)"; got != want {
		t.Errorf("the blocked tool row reads %q, want %q", got, want)
	}
	if amber := strings.TrimSuffix(warnStyle.Render("?"), "\x1b[0m"); !strings.Contains(rows[1], amber) {
		t.Errorf("the ? is not amber: %q does not hold %q", rows[1], amber)
	}
	// The mark's own colour must not end the dim the tool is drawn in.
	if !strings.Contains(rows[1], HintStyle.Render("Bash")) || !strings.Contains(rows[1], HintStyle.Render("(make ci)")) {
		t.Errorf("the tool lost its dim after the mark: %q", rows[1])
	}
}

// Nothing but a blocked agent's row changes.
func TestOnlyABlockedAgentsToolRowCarriesTheMark(t *testing.T) {
	for name, a := range map[string]Agent{
		"working":  {ID: "s1", Name: "kira", State: rpc.StateWorking, Tool: "Edit", ToolArg: "internal/stamp/stamp.go"},
		"silent":   {ID: "s1", Name: "kira", State: rpc.StateSilent, Tool: "Edit", ToolArg: "stamp.go"},
		"idle":     {ID: "s1", Name: "kira", State: rpc.StateIdle, Tool: "Edit", ToolArg: "stamp.go"},
		"parked":   {ID: "s1", Name: "kira", State: rpc.StateParked, Tool: "Edit", ToolArg: "stamp.go"},
		"ended":    {ID: "s1", Name: "kira", State: rpc.StateEnded, Tool: "Edit", ToolArg: "stamp.go"},
		"orphaned": {ID: "s1", Name: "kira", State: rpc.StateOrphaned, Tool: "Edit", ToolArg: "stamp.go"},
	} {
		rows := Roster{}.rows(a, nil, sidebarRowWidth)
		if len(rows) != 2 || !strings.HasPrefix(stripANSI(rows[1]), "  ⏺ "+a.Tool+"(") {
			t.Errorf("%s: the tool row is %q, want the bullet it always had", name, rows)
		}
		if strings.Contains(strings.Join(rows, "\n"), "?") {
			t.Errorf("%s: a row that is not asking carries the mark: %q", name, rows)
		}
	}
}

// A finished agent whose turn printed a pull request of its own repository says so under its name.
func TestAFinishedAgentWithAPullRequestNamesItUnderItsName(t *testing.T) {
	forceTrueColour(t)
	a := doneWith(ownPR(320))

	rows := Roster{}.rows(a, nil, sidebarRowWidth)

	if len(rows) != 2 {
		t.Fatalf("a finished agent with a PR draws %d rows, want its name and the PR: %q", len(rows), rows)
	}
	if got, want := stripANSI(rows[1]), "  ↗ PR #320"; got != want {
		t.Errorf("the PR row reads %q, want %q", got, want)
	}
	if !strings.Contains(rows[1], HintStyle.Render("↗ PR #320")) {
		t.Errorf("the PR row is not dim: %q", rows[1])
	}
	if got := rowsFor(a, nil); got != 2 {
		t.Errorf("rowsFor says %d, the row is drawn: the window would be sized a row short", got)
	}
}

// The row names the last own-repository PR the turn's tools printed (prs keeps first-seen order), not the
// highest and not another repository's: a later `gh pr view 12` moves it.
func TestTheLastOwnPullRequestOfTheTurnIsTheOneNamed(t *testing.T) {
	for _, c := range []struct {
		prs  []rpc.PR
		want string
	}{
		{[]rpc.PR{ownPR(12), ownPR(320)}, "  ↗ PR #320"},
		{[]rpc.PR{ownPR(320), ownPR(12)}, "  ↗ PR #12"},
		{[]rpc.PR{ownPR(320), otherPR(5)}, "  ↗ PR #320"},
	} {
		rows := Roster{}.rows(doneWith(c.prs...), nil, sidebarRowWidth)
		if len(rows) != 2 {
			t.Fatalf("a finished agent with PRs %v draws %d rows, want its name and one PR: %q", c.prs, len(rows), rows)
		}
		if got := stripANSI(rows[1]); got != c.want {
			t.Errorf("with PRs %v the row reads %q, want %q", c.prs, got, c.want)
		}
	}
}

// Only a finished turn names a PR, and only one of this repository's that this turn printed: a PR of another
// repository is not the agent's result, and one an earlier turn printed is not this turn's news.
func TestOnlyAFinishedTurnNamesAPullRequest(t *testing.T) {
	finished := doneWith(ownPR(320))
	with := func(edit func(*Agent)) Agent { a := finished; edit(&a); return a }

	// An earlier turn's PR: it arrived under the turn that began at turnStart, and the agent has since
	// begun another and finished it.
	earlier := doneWith(ownPR(320))
	earlier.startedAt, earlier.doneAt = turnStart.Add(time.Hour), turnStart.Add(2*time.Hour)

	for name, c := range map[string]struct {
		agent Agent
		subs  []Task
	}{
		"idle, never watched finish":      {with(func(a *Agent) { a.doneAt = time.Time{} }), nil},
		"working again":                   {with(func(a *Agent) { a.State = rpc.StateWorking }), nil},
		"parked":                          {with(func(a *Agent) { a.State = rpc.StateParked }), nil},
		"the API failed the turn":         {with(func(a *Agent) { a.failed = true }), nil},
		"a subagent still runs":           {finished, []Task{running("t1", "Explore", 0)}},
		"opened none":                     {doneWith(), nil},
		"another repository's":            {doneWith(otherPR(17)), nil},
		"an earlier turn's, this one not": {earlier, nil},
	} {
		rows := Roster{}.rows(c.agent, c.subs, sidebarRowWidth)
		if strings.Contains(strings.Join(rows, "\n"), "↗") {
			t.Errorf("%s: a PR is named: %q", name, rows)
		}
		if got, want := len(rows), rowsFor(c.agent, c.subs); got != want {
			t.Errorf("%s: %d rows drawn, rowsFor promises %d", name, got, want)
		}
	}
}

// A goal or a loop already owns the line under a name; the PR does not take it.
func TestAGoalKeepsTheLineAFinishedAgentsPullRequestWouldTake(t *testing.T) {
	a := doneWith(ownPR(320))
	a.goal = GoalState{Active: true, Condition: "all tests pass"}

	rows := Roster{}.rows(a, nil, sidebarRowWidth)

	if len(rows) != 2 || !strings.Contains(stripANSI(rows[1]), goalGlyph) || strings.Contains(rows[1], "PR") {
		t.Errorf("the goal's line is not what is drawn: %q", rows)
	}
}

// --- the question a blocked agent is putting ----------------------------------

// askingCards is the cards of an agent putting one question, as the fold hands
// them to the room.
func askingCards(id, text string) Cards { return Cards{}.Add(id, questionEvent("r-"+id, text)) }

// questionEvent is one question ask, as the fold hands it to the room.
func questionEvent(requestID, text string) core.Event {
	return core.Event{
		Kind: core.KindPermissionRequest, RequestID: requestID, Ask: core.AskChoice,
		Tool: &core.ToolCall{Name: "AskUserQuestion", Ask: &core.AskDetail{Questions: []core.Question{{Text: text}}}},
	}
}

const bindQuestion = "Bind the dev server to port 8080 or 9090?"

// firstQuestionOf is what a blocked row reads of an agent's oldest card.
func firstQuestionOf(cs Cards, id string) string {
	c, _ := cs.For(id)
	return c.firstQuestion
}

func TestWordCutEndsOnAWholeWord(t *testing.T) {
	for _, c := range []struct {
		in   string
		room int
		want string
	}{
		{"Which port?", 15, "Which port?"},
		{"123456789012345", 15, "123456789012345"},
		{bindQuestion, 15, "Bind the dev…"},
		{"Which plans may --rate-limit change from the CLI?", 15, "Which plans…"},
		{"Supercalifragilisticexpialidocious yes", 15, "Supercalifragi…"},
		{"你好世界你好世界", 7, "你好世…"},
		{"a   spaced    out line", 12, "a spaced…"},
		{"anything", 0, ""},
	} {
		if got := wordCut(c.in, c.room); got != c.want {
			t.Errorf("wordCut(%q, %d) = %q, want %q", c.in, c.room, got, c.want)
		}
	}
}

// Whatever it is handed, a cut is never wider than the room it was given.
func TestWordCutNeverExceedsItsRoom(t *testing.T) {
	for _, in := range []string{bindQuestion, "Supercalifragilisticexpialidocious yes", "你好世界 你好世界 你好世界", "a b c d e f g h", "x"} {
		for room := 1; room <= 30; room++ {
			if got := wordCut(in, room); ansi.StringWidth(got) > room {
				t.Errorf("wordCut(%q, %d) = %q, %d cells wide", in, room, got, ansi.StringWidth(got))
			}
		}
	}
}

func TestACardKeepsTheFirstQuestionItPutsAndOnlyThat(t *testing.T) {
	cs := askingCards("s1", bindQuestion)
	cs = cs.Add("s3", ask("r3", "Bash", "make ci"))
	cs = cs.Reconcile(&rpc.Status{Sessions: []rpc.SessionStatus{
		{ID: "s1", RequestIDs: []string{"r-s1"}, State: rpc.StateBlocked},
		{ID: "s3", RequestIDs: []string{"r3"}, State: rpc.StateBlocked},
		{ID: "s4", RequestIDs: []string{"r4"}, State: rpc.StateBlocked, Tool: "Write"},
	}})

	for id, want := range map[string]string{
		"s1": bindQuestion, // the question
		"s2": "",           // no card at all
		"s3": "",           // a permission puts no question
		"s4": "",           // a card known only from a report has no payload to read
	} {
		if got := firstQuestionOf(cs, id); got != want {
			t.Errorf("the question of %s's card is %q, want %q", id, got, want)
		}
	}
}

// A blocked row reads the agent's oldest card, as its pane does (Cards.For).
func TestABlockedRowReadsTheAgentsOldestCard(t *testing.T) {
	a := Agent{ID: "s1", Name: "lena", State: rpc.StateBlocked, Tool: "AskUserQuestion"}
	row := func(cs Cards) string { return stripANSI(Roster{}.WithAsks(cs).rows(a, nil, sidebarRowWidth)[1]) }

	permissionFirst := Cards{}.Add("s1", ask("r1", "Bash", "make ci")).Add("s1", questionEvent("r2", bindQuestion))
	if got, want := row(permissionFirst), "  ? Bash(make ci)"; got != want {
		t.Errorf("a permission is the oldest card: the row reads %q, want %q", got, want)
	}
	questionFirst := Cards{}.Add("s1", questionEvent("r2", bindQuestion)).Add("s1", ask("r1", "Bash", "make ci"))
	if got, want := row(questionFirst), "  ? Bind the dev…"; got != want {
		t.Errorf("the question is the oldest card: the row reads %q, want %q", got, want)
	}
}

// What a permission row names is the tool the ask is about. The agent's own Tool is
// its latest call, which a second call in the same message or a subagent's ask moves.
func TestAPermissionRowNamesTheToolTheCardAsksAbout(t *testing.T) {
	a := Agent{ID: "s1", Name: "juno", State: rpc.StateBlocked, Tool: "Read", ToolArg: "foo.go"}

	asked := Roster{}.WithAsks(Cards{}.Add("s1", ask("r1", "Bash", "make ci"))).rows(a, nil, sidebarRowWidth)
	if got, want := stripANSI(asked[1]), "  ? Bash(make ci)"; got != want {
		t.Errorf("the row reads %q, want the card's tool %q", got, want)
	}
	// A card that names no tool (an interactive ask carries none) leaves the agent's.
	bare := Roster{}.WithAsks(Cards{}.Add("s1", ask("r1", "", ""))).rows(a, nil, sidebarRowWidth)
	if got, want := stripANSI(bare[1]), "  ? Read(foo.go)"; got != want {
		t.Errorf("a card with no tool: the row reads %q, want the agent's %q", got, want)
	}
}

// A question of only blanks says nothing, so the row keeps the tool rather than a bare mark.
func TestAQuestionOfOnlyBlanksFallsBackToTheTool(t *testing.T) {
	a := Agent{ID: "s1", Name: "lena", State: rpc.StateBlocked, Tool: "AskUserQuestion"}

	rows := Roster{}.WithAsks(askingCards("s1", " \n\t ")).rows(a, nil, sidebarRowWidth)

	if got, want := stripANSI(rows[1]), "  ? AskUserQuestion"; got != want {
		t.Errorf("the row reads %q, want %q", got, want)
	}
}

// What a model wrote goes through oneLine like every other string drawn from one.
func TestAQuestionWithControlCharactersIsOneCleanLine(t *testing.T) {
	got := firstQuestionOf(askingCards("s1", "first\nsecond\x1b[31m  red"), "s1")
	// The escape and the break are spaces, and a run of spaces is one: flattened when the card is built.
	if want := "first second [31m red"; got != want {
		t.Errorf("the card's question is %q, want %q", got, want)
	}
}

func TestAPendingQuestionTakesTheBlockedRowsToolCall(t *testing.T) {
	forceTrueColour(t)
	a := Agent{ID: "s1", Name: "lena", State: rpc.StateBlocked, Tool: "AskUserQuestion"}

	rows := Roster{}.WithAsks(askingCards("s1", bindQuestion)).rows(a, nil, sidebarRowWidth)

	if len(rows) != 2 {
		t.Fatalf("a blocked agent with a question draws %d rows, want its name and its question: %q", len(rows), rows)
	}
	if got, want := stripANSI(rows[1]), "  ? Bind the dev…"; got != want {
		t.Errorf("the question row reads %q, want %q", got, want)
	}
	if amber := strings.TrimSuffix(warnStyle.Render("?"), "\x1b[0m"); !strings.Contains(rows[1], amber) {
		t.Errorf("the ? is not amber: %q", rows[1])
	}
	if !strings.Contains(rows[1], HintStyle.Render("Bind the dev…")) {
		t.Errorf("the question is not drawn dim: %q", rows[1])
	}
}

// Only a blocked row asks: a question card beside a working agent changes nothing.
func TestAQuestionOnlyFillsABlockedRow(t *testing.T) {
	a := Agent{ID: "s1", Name: "kira", State: rpc.StateWorking, Tool: "Edit", ToolArg: "stamp.go"}

	rows := Roster{}.WithAsks(askingCards("s1", bindQuestion)).rows(a, nil, sidebarRowWidth)

	if got, want := stripANSI(rows[1]), "  ⏺ Edit(stamp.go)"; got != want {
		t.Errorf("a working agent's row reads %q, want %q", got, want)
	}
}

// A permission puts no question, so the row says the tool it asks to run.
func TestABlockedAgentWithAPermissionCardKeepsItsToolOnTheRow(t *testing.T) {
	a := Agent{ID: "s1", Name: "juno", State: rpc.StateBlocked, Tool: "Bash", ToolArg: "make ci"}

	rows := Roster{}.WithAsks(Cards{}.Add("s1", ask("r1", "Bash", "make ci"))).rows(a, nil, sidebarRowWidth)

	if got, want := stripANSI(rows[1]), "  ? Bash(make ci)"; got != want {
		t.Errorf("the row reads %q, want %q", got, want)
	}
}

// rowsFor cannot see a card, so a row that depended on one would be counted wrong:
// the question changes what a blocked agent's tool row says, never whether there is one.
func TestABlockedRowWithNoToolDrawsNoSecondLine(t *testing.T) {
	a := Agent{ID: "s1", Name: "lena", State: rpc.StateBlocked}

	rows := Roster{}.WithAsks(askingCards("s1", bindQuestion)).rows(a, nil, sidebarRowWidth)

	if len(rows) != 1 {
		t.Errorf("a blocked agent with no tool draws %d rows, want the one rowsFor counts: %q", len(rows), rows)
	}
}

func TestAQuestionRowFitsEveryWidthWithOrWithoutTheLookup(t *testing.T) {
	a := Agent{ID: "s1", Name: "lena", State: rpc.StateBlocked, Tool: "AskUserQuestion"}

	// A model's words: a line break and U+2028 inside, and wide runes.
	for _, q := range []string{bindQuestion, "first line\nsecond\u2028third", "你好世界你好世界你好世界"} {
		asking := Roster{}.WithAsks(askingCards("s1", q))
		for width := 1; width <= rosterWidth; width++ {
			for name, r := range map[string]Roster{"with": asking, "without": {}} {
				rows := r.rows(a, nil, width)
				if len(rows) != rowsFor(a, nil) {
					t.Errorf("%q at width %d, %s the lookup: %d rows drawn, rowsFor promises %d", q, width, name, len(rows), rowsFor(a, nil))
				}
				if strings.ContainsAny(strings.Join(rows, ""), "\n\u2028") {
					t.Errorf("%q at width %d, %s the lookup: a line break reaches the rows: %q", q, width, name, rows)
				}
				// rows cuts every line at the end, so it would hide an over-wide row: ask the row itself,
				// wherever the room can hold the mark and a character.
				if room := width - toolIndent; room > ansi.StringWidth(askMark) {
					if got := ansi.StringWidth(r.toolRow(a, width)); got > room {
						t.Errorf("%q at width %d, %s the lookup: the row is %d cells in a room of %d", q, width, name, got, room)
					}
				}
			}
		}
	}
}

// The lookup is wired where the sidebar is drawn: a blocked agent's question
// reaches the real frame, not only a Roster built by hand.
func TestTheSidebarShowsWhatABlockedAgentAsks(t *testing.T) {
	ev := *questionAsk(t)
	question := ev.Tool.Ask.Questions[0].Text
	a := newRoomApp(t).withSize(220, 40)
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, Sessions: []rpc.SessionStatus{{
		ID: "s1", Name: "john", State: rpc.StateBlocked, Tool: "AskUserQuestion", RequestIDs: []string{ev.RequestID},
	}}}})
	a.cards = a.cards.Add("s1", ev)

	frame := frameOf(a)

	want := "? " + wordCut(collapseWhitespaceOneLine(question), sidebarRowWidth-toolIndent-ansi.StringWidth(askMark))
	if !strings.Contains(frame, want) {
		t.Errorf("the sidebar does not say %q:\n%s", want, frame)
	}
}

// docs/notes/bugs.md BUG-50's class guard (controlchars_test.go) plants each hostile class on a
// surface and reads the frame; its surfaces must draw the planted text whole, which a cut sidebar
// row cannot, so the sidebar's question has its own, over the same classes.
func TestTheSidebarsQuestionDrawsNoControlCharacterItWasHanded(t *testing.T) {
	forceTrueColour(t) // Wake's own styling is in the frame the guard reads
	a := Agent{ID: "s1", Name: "lena", State: rpc.StateBlocked, Tool: "AskUserQuestion"}

	for _, class := range hostileClasses {
		view := Roster{}.WithAsks(askingCards("s1", "«"+class+"»")).View([]Agent{a}, nil, rosterWidth, 6)
		if !strings.Contains(stripANSI(view), "? «") {
			t.Fatalf("%q: the sidebar draws no question, so this asserts nothing:\n%s", class, stripANSI(view))
		}
		if err := frameHoldsNoControlCharacter(view); err != nil {
			t.Errorf("%q reaches the terminal through the sidebar: %v", class, err)
		}
	}
}
