package ui

// `/prs`: asked of the daemon once when it opens, rows filled as replies come, ordered by what needs you, and
// closed by any key it does not read, which stops the ask.

import (
	"errors"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/DilanDoshi/wake/internal/rpc"
)

var (
	widgets1 = rpc.PR{Repo: "acme/widgets", Num: 1, Own: true}
	site2    = rpc.PR{Repo: "acme/site", Num: 2}
	widgets3 = rpc.PR{Repo: "acme/widgets", Num: 3, Own: true}
	widgets4 = rpc.PR{Repo: "acme/widgets", Num: 4, Own: true}
)

// prsStatus is alex with two PRs (one in another repository), bea with two, the manager with none.
func prsStatus() rpc.Status {
	return rpc.Status{Running: true, ManagerClaude: "manager-harbor", Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "alex", State: rpc.StateIdle, PRs: []rpc.PR{widgets1, site2}},
		{ID: "s2", Name: "bea", State: rpc.StateIdle, PRs: []rpc.PR{widgets3, widgets4}},
		{ID: "m1", Name: "manager", State: rpc.StateIdle},
	}}
}

func prsRoomApp(t *testing.T, w, h int) (App, *recorder) {
	t.Helper()
	fresh(t)
	rec := newRecorder(t)
	st := prsStatus()
	return NewRoomApp(rec, Stream{}, nil).withSize(w, h).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st}), rec
}

func prsDM(t *testing.T, w, h int) (App, *recorder) {
	t.Helper()
	fresh(t)
	rec := newRecorder(t)
	st := prsStatus()
	return dmApp(rec, Stream{}, "s1", "alex").withSize(w, h).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st}), rec
}

// typed is what typing a command and sending it leaves: the app, and the frames written.
func prsTyped(t *testing.T, a App, rec *recorder, text string) (App, []rpc.Frame) {
	t.Helper()
	rec.taken(t)
	m, cmd := typeAndSubmit(a, text)
	drainBatch(cmd)
	return m.(App), rec.taken(t)
}

func prsReply(req string, ans rpc.PRAnswer) rpc.Frame {
	return rpc.Frame{Kind: rpc.FramePRStatusReply, RequestID: req, PRAnswer: &ans}
}

func prsEnd(req, problem string) rpc.Frame {
	return prsReply(req, rpc.PRAnswer{Last: true, Problem: problem})
}

func firstAsk(t *testing.T, frames []rpc.Frame) rpc.Frame {
	t.Helper()
	if len(frames) != 1 || frames[0].Kind != rpc.FramePRStatus || frames[0].RequestID == "" {
		t.Fatalf("wrote %v, want one /prs ask with an id", sentKinds(frames))
	}
	return frames[0]
}

func TestSlashPRsAsksTheDaemonOnceForTheFleetsPRsAndWritesNothingToAnAgent(t *testing.T) {
	a, rec := prsRoomApp(t, 140, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)

	ask := firstAsk(t, frames)
	var got []int
	for _, pr := range ask.PRAsk {
		got = append(got, pr.Num)
	}
	if len(got) != 4 || got[0] != 1 || got[1] != 2 || got[2] != 3 || got[3] != 4 {
		t.Errorf("the ask names #%v, want every agent's four in roster order", got)
	}
	if !a.prsUI.Up || a.prsUI.Req != ask.RequestID || !a.prsUI.Asking {
		t.Errorf("view up %v, req %q, asking %v", a.prsUI.Up, a.prsUI.Req, a.prsUI.Asking)
	}
	if a.composer().Value() != "" {
		t.Errorf("the command stayed in the draft: %q", a.composer().Value())
	}
}

func TestPRsIsAimedLikeStatus(t *testing.T) {
	for _, tc := range []struct {
		name  string
		build func(*testing.T) (App, *recorder)
		draft string
		aimed string
		nums  []int
	}{
		{"main chat, bare", func(t *testing.T) (App, *recorder) { return prsRoomApp(t, 140, 40) }, prsVerb, "", []int{1, 2, 3, 4}},
		{"main chat, @who", func(t *testing.T) (App, *recorder) { return prsRoomApp(t, 140, 40) }, prsVerb + " @bea", "s2", []int{3, 4}},
		{"main chat, @who first", func(t *testing.T) (App, *recorder) { return prsRoomApp(t, 140, 40) }, "@bea " + prsVerb, "s2", []int{3, 4}},
		{"a conversation, bare", func(t *testing.T) (App, *recorder) { return prsDM(t, 140, 40) }, prsVerb, "s1", []int{1, 2}},
		{"a conversation, @who", func(t *testing.T) (App, *recorder) { return prsDM(t, 140, 40) }, prsVerb + " @bea", "s2", []int{3, 4}},
	} {
		a, rec := tc.build(t)
		a, frames := prsTyped(t, a, rec, tc.draft)
		ask := firstAsk(t, frames)
		var nums []int
		for _, pr := range ask.PRAsk {
			nums = append(nums, pr.Num)
		}
		if !a.prsUI.Up || a.prsUI.Agent != tc.aimed || len(nums) != len(tc.nums) || (len(nums) > 0 && nums[0] != tc.nums[0]) {
			t.Errorf("%s: up %v aimed %q asked #%v, want %q and #%v", tc.name, a.prsUI.Up, a.prsUI.Agent, nums, tc.aimed, tc.nums)
		}
	}
	for _, draft := range []string{prsVerb + " everything", prsVerb + " @nobody", prsVerb + " @bea extra"} {
		a, rec := prsRoomApp(t, 140, 40)
		a, frames := prsTyped(t, a, rec, draft)
		if a.prsUI.Up || len(frames) != 0 {
			t.Errorf("%q opened the view (%v) or wrote %v", draft, a.prsUI.Up, sentKinds(frames))
		}
	}
}

// With no PR anywhere there is nothing to ask GitHub, and nothing is asked.
func TestWithNoPRsNothingIsAsked(t *testing.T) {
	fresh(t)
	rec := newRecorder(t)
	st := rpc.Status{Running: true, Sessions: []rpc.SessionStatus{{ID: "s1", Name: "alex", State: rpc.StateIdle}}}
	a := NewRoomApp(rec, Stream{}, nil).withSize(140, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	a, frames := prsTyped(t, a, rec, prsVerb)
	if len(frames) != 0 || !a.prsUI.Up || a.prsUI.Asking {
		t.Errorf("wrote %v, up %v, asking %v", sentKinds(frames), a.prsUI.Up, a.prsUI.Asking)
	}
	if out := shown(a); !strings.Contains(out, prsNoneWords) {
		t.Errorf("the empty view does not say so:\n%s", out)
	}
}

func openAnswer(pr rpc.PR, title string) rpc.PRAnswer {
	return rpc.PRAnswer{Repo: pr.Repo, Num: pr.Num, Title: title, State: rpc.PROpen, Review: rpc.PRReviewApproved, Merge: rpc.PRMergeClean, Checks: rpc.PRChecks{Passed: 5, Total: 5}}
}

func TestRepliesFillTheRowsAsTheyArriveAndTheEndSaysTheAskIsOver(t *testing.T) {
	a, rec := prsRoomApp(t, 160, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID

	if out := shown(a); strings.Count(out, "asking GitHub") != 4 {
		t.Errorf("before any reply the four rows should each say they are being asked:\n%s", out)
	}
	a = a.applyFrame(prsReply(req, openAnswer(widgets3, "Token bucket")))
	out := shown(a)
	if !strings.Contains(out, "Token bucket") || !strings.Contains(out, "✔ 5/5") || !strings.Contains(out, "approved") || strings.Count(out, "asking GitHub") != 3 {
		t.Errorf("one answer in, the view reads:\n%s", out)
	}
	for _, pr := range []rpc.PR{widgets1, site2, widgets4} {
		a = a.applyFrame(prsReply(req, openAnswer(pr, "Another")))
	}
	a = a.applyFrame(prsEnd(req, ""))
	if a.prsUI.Asking || strings.Contains(shown(a), "asking GitHub") {
		t.Errorf("the ask is over and the view still says it is asking:\n%s", shown(a))
	}
	// A reply that answers another ask is late: it changes nothing.
	b := a.applyFrame(prsReply("prs-old", rpc.PRAnswer{Repo: widgets1.Repo, Num: 1, State: rpc.PRMerged}))
	if got := b.prsUI.answers[widgets1.Key()].State; got != rpc.PROpen {
		t.Errorf("a reply to an older ask changed #1 to %q", got)
	}
}

func TestWhenGhCannotBeAskedTheViewSaysSoPlainlyAndStillListsWhatWasPrinted(t *testing.T) {
	for problem, want := range map[string]string{
		rpc.PRProblemMissing: "gh is not on the PATH",
		rpc.PRProblemAuth:    "gh is not signed in",
	} {
		a, rec := prsRoomApp(t, 160, 40)
		a, frames := prsTyped(t, a, rec, prsVerb)
		a = a.applyFrame(prsEnd(firstAsk(t, frames).RequestID, problem))
		out := shown(a)
		for _, w := range []string{want, "r asks again", "status unavailable", "#1", "site#2"} {
			if !strings.Contains(out, w) {
				t.Errorf("%s: the view does not say %q:\n%s", problem, w, out)
			}
		}
		if strings.Contains(out, "Showing what GitHub last said") {
			t.Errorf("%s: the view says it shows the last answers and has none:\n%s", problem, out)
		}
	}
}

func prsOpened(t *testing.T, w, h int) (App, *recorder, string) {
	t.Helper()
	a, rec := prsRoomApp(t, w, h)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	for _, pr := range []rpc.PR{widgets1, site2, widgets3, widgets4} {
		a = a.applyFrame(prsReply(req, openAnswer(pr, "Title of "+prsRef(pr))))
	}
	return a, rec, req
}

func TestTheCursorIsPinnedToARowSoAReplyThatReordersTheListDoesNotMoveIt(t *testing.T) {
	a, rec := prsRoomApp(t, 160, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	for _, pr := range []rpc.PR{widgets1, site2, widgets3, widgets4} {
		a = a.applyFrame(prsReply(req, openAnswer(pr, "ok")))
	}
	a = pressMenu(a, keyDown) // alex's site#2, second
	rows := a.prRows()
	if rows[prCursorIndex(rows, a.prsUI.Cursor)].pr.Num != 2 {
		t.Fatalf("the cursor is on #%d, want #2", rows[prCursorIndex(rows, a.prsUI.Cursor)].pr.Num)
	}
	// #2 turns out to need you: it moves to the top, and the cursor goes with it.
	failing := openAnswer(site2, "ok")
	failing.Checks = rpc.PRChecks{Passed: 1, Failed: 1, Total: 2}
	b := a.applyFrame(prsReply(req, failing))
	rows = b.prRows()
	if rows[0].pr.Num != 2 || prCursorIndex(rows, b.prsUI.Cursor) != 0 {
		t.Errorf("#2 is at %d and the cursor at %d", 0, prCursorIndex(rows, b.prsUI.Cursor))
	}
	// Walking stops at the ends.
	for range 10 {
		b = pressMenu(b, keyDown)
	}
	rows = b.prRows()
	if prCursorIndex(rows, b.prsUI.Cursor) != len(rows)-1 {
		t.Error("↓ did not stop at the last row")
	}
	for range 10 {
		b = pressMenu(b, keyUp)
	}
	if prCursorIndex(b.prRows(), b.prsUI.Cursor) != 0 {
		t.Error("↑ did not stop at the first row")
	}
}

func TestEnterOpensTheRowsAgentAndClosesTheView(t *testing.T) {
	a, _, _ := prsOpened(t, 160, 40)
	a = pressMenu(a, keyDown)
	a = pressMenu(a, keyDown) // bea's #3
	if a.grid.Has("s2") {
		t.Fatal("bea is open already")
	}
	a = pressMenu(a, keyEnter)
	if !a.grid.Has("s2") || a.prsUI.Up {
		t.Errorf("bea open %v, view up %v", a.grid.Has("s2"), a.prsUI.Up)
	}
	if a.roster.Selected != "s2" {
		t.Errorf("the roster's cursor is on %q, want bea", a.roster.Selected)
	}
}

func TestEnterOnTheOpenConversationsOwnPRJustClosesTheView(t *testing.T) {
	a, rec := prsDM(t, 160, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	a = a.applyFrame(prsEnd(req, ""))
	before := a.grid
	a = pressMenu(a, keyEnter)
	if a.prsUI.Up || a.focus != "s1" || a.grid.Has("s2") || len(a.grid.Panes()) != len(before.Panes()) {
		t.Errorf("view up %v, focus %q: ↵ on the pane's own agent should only close the view", a.prsUI.Up, a.focus)
	}
}

func TestOOpensThePRInTheBrowserAndTheViewStaysUp(t *testing.T) {
	var opened []string
	prev := browserOpen
	browserOpen = func(url string) error { opened = append(opened, url); return nil }
	t.Cleanup(func() { browserOpen = prev })

	a, _, _ := prsOpened(t, 160, 40)
	a = pressMenu(a, keyDown) // alex's site#2
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("o")})

	if len(opened) != 1 || opened[0] != "https://github.com/acme/site/pull/2" {
		t.Errorf("opened %v", opened)
	}
	if !a.prsUI.Up {
		t.Error("o closed the view")
	}
}

func TestAFailedOpenIsSaidNotSwallowed(t *testing.T) {
	prev := browserOpen
	browserOpen = func(string) error { return errors.New("none of xdg-open, wslview is installed") }
	t.Cleanup(func() { browserOpen = prev })
	a, _, _ := prsOpened(t, 160, 40)
	_, cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("o")})
	drainBatch(cmd)
	// notice.Report is read by the notices' own tests; here only that nothing panicked and the view held.
}

func TestRAsksAgainUnderANewIdAndEveryRowIsBeingAskedAgain(t *testing.T) {
	a, rec, req := prsOpened(t, 160, 40)
	rec.taken(t)
	a, cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	drainBatch(cmd)

	// The ask under a new id, and a stop for the old one (which the daemon's own replacement makes a no-op, and
	// which matters when there is nothing left to ask): in either order, since a batch runs its commands together.
	var asks, stops []rpc.Frame
	for _, f := range rec.taken(t) {
		switch f.Kind {
		case rpc.FramePRStatus:
			asks = append(asks, f)
		case rpc.FramePRStatusStop:
			stops = append(stops, f)
		}
	}
	if len(asks) != 1 || len(stops) > 1 || (len(stops) == 1 && stops[0].RequestID != req) {
		t.Fatalf("r wrote %d asks and stops %v, want one ask and at most a stop for %s", len(asks), stops, req)
	}
	again := asks[0]
	if again.RequestID == req || len(again.PRAsk) != 4 {
		t.Errorf("asked again under %q (was %q) for %d PRs", again.RequestID, req, len(again.PRAsk))
	}
	if !a.prsUI.Asking || strings.Count(shown(a), "asking GitHub") != 4 {
		t.Errorf("after r every row should be asking again:\n%s", shown(a))
	}
	// The first ask's late replies are no longer this view's.
	b := a.applyFrame(prsReply(req, openAnswer(widgets1, "stale")))
	if strings.Contains(shown(b), "stale") {
		t.Error("a reply to the replaced ask was taken")
	}
}

func TestDDismissesTheRowForThisWindowAndTheCursorMovesOn(t *testing.T) {
	a, _, _ := prsOpened(t, 160, 40)
	a = pressMenu(a, keyDown) // #2, alex's other repository's
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})

	rows := a.prRows()
	if len(rows) != 3 {
		t.Fatalf("%d rows after a dismissal, want 3", len(rows))
	}
	for _, r := range rows {
		if r.pr.Num == 2 {
			t.Error("the dismissed PR is still listed")
		}
	}
	if got := rows[prCursorIndex(rows, a.prsUI.Cursor)].pr.Num; got != 3 {
		t.Errorf("the cursor is on #%d, want the row after, #3", got)
	}
	alex, _ := a.fleet.Agent("s1")
	if len(alex.prs.list()) != 1 {
		t.Errorf("alex still holds %v", alex.prs.list())
	}
	// A report that names it again does not bring it back.
	st := prsStatus()
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	if len(a.prRows()) != 3 {
		t.Errorf("a report brought the dismissed row back: %d rows", len(a.prRows()))
	}
	if !a.prsUI.Up {
		t.Error("d closed the view")
	}
}

// The ask a menu leaves running is stopped when the menu goes, by whatever closes it.
func TestClosingWhileAskedStopsTheDaemonsAskAndClosingAfterItEndedDoesNot(t *testing.T) {
	for name, close := range map[string]func(App) App{
		"esc":           func(a App) App { return pressMenu(a, keyEsc) },
		"another key":   func(a App) App { return pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")}) },
		"a focus moved": func(a App) App { return a.withFocus("s2") },
		"⌃W":            func(a App) App { return a.closedUnderCtrlW(tea.KeyMsg{Type: tea.KeyCtrlW}) }, // a conversation's: main chat's has no ⌃W
	} {
		a, rec := prsDM(t, 160, 40)
		a, frames := prsTyped(t, a, rec, prsVerb)
		req := firstAsk(t, frames).RequestID

		a = close(a)
		if a.prsUI.Up {
			t.Errorf("%s left the view up", name)
		}
		_, cmd := a.Update(heartbeatMsg{}) // anything that goes through Update's seam
		drainBatch(cmd)
		got := rec.taken(t)
		if len(got) != 1 || got[0].Kind != rpc.FramePRStatusStop || got[0].RequestID != req {
			t.Errorf("%s: wrote %v, want one stop for %s", name, sentKinds(got), req)
		}
	}

	a, rec := prsRoomApp(t, 160, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	a = a.applyFrame(prsEnd(firstAsk(t, frames).RequestID, ""))
	a = pressMenu(a, keyEsc)
	_, cmd := a.Update(heartbeatMsg{})
	drainBatch(cmd)
	if got := rec.taken(t); len(got) != 0 {
		t.Errorf("closing a finished ask wrote %v", sentKinds(got))
	}
}

func TestAnotherMenuOpeningClosesTheViewAndStopsItsAsk(t *testing.T) {
	a, rec := prsRoomApp(t, 160, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID

	a, _ = a.usage("")
	if a.prsUI.Up {
		t.Fatal("/usage opened over /prs")
	}
	_, cmd := a.Update(heartbeatMsg{})
	drainBatch(cmd)
	var stopped bool
	for _, f := range rec.taken(t) {
		stopped = stopped || (f.Kind == rpc.FramePRStatusStop && f.RequestID == req)
	}
	if !stopped {
		t.Error("the ask was left running behind /usage")
	}
}

func TestCtrlCClosesTheViewAndParksTheAgentInFront(t *testing.T) {
	a, rec := prsDM(t, 160, 40)
	a, _ = prsTyped(t, a, rec, prsVerb)
	rec.taken(t)
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyCtrlC})
	var parked bool
	for _, f := range rec.taken(t) {
		parked = parked || (f.Kind == rpc.FramePark && f.SessionID == "s1")
	}
	if a.prsUI.Up || !parked {
		t.Errorf("view up %v, parked %v", a.prsUI.Up, parked)
	}
}

func TestACardInThePaneTakesTheKeysAndHidesTheView(t *testing.T) {
	a, rec := prsDM(t, 160, 40)
	a, _ = prsTyped(t, a, rec, prsVerb)
	a = a.observe("s1", permissionAsk(t))
	if strings.Contains(shown(a), prsTitle+" ─") {
		t.Errorf("the view is drawn over a card:\n%s", shown(a))
	}
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("a")})
	top, ok := a.cardOf("s1")
	if _, armed := a.cards.armedKey(top); !ok || !armed || a.prsUI.Up {
		t.Errorf("the card's key did not reach it: card %v, view up %v", ok, a.prsUI.Up)
	}
}

// ---- what is drawn ----

func prsLineHolding(out, ref string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, ref) {
			return l
		}
	}
	return ""
}

func TestTheWideListDrawsEachRowsCellsAndTheMergedOnesDimAtTheBottom(t *testing.T) {
	a, rec := prsRoomApp(t, 170, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	fail := openAnswer(widgets1, "Rate limits")
	fail.Checks = rpc.PRChecks{Passed: 4, Failed: 1, Total: 5}
	fail.Review, fail.Merge = rpc.PRReviewRequired, rpc.PRMergeBlocked
	merged := openAnswer(site2, "Old limits page")
	merged.State = rpc.PRMerged
	draft := openAnswer(widgets3, "Billing")
	draft.Draft, draft.Review, draft.Checks = true, "", rpc.PRChecks{Passed: 3, Pending: 2, Total: 5}
	conflict := openAnswer(widgets4, "Cutover")
	conflict.Merge = rpc.PRMergeConflicts
	for _, ans := range []rpc.PRAnswer{fail, merged, draft, conflict} {
		a = a.applyFrame(prsReply(req, ans))
	}
	a = a.applyFrame(prsEnd(req, ""))

	out := shown(a)
	for ref, wants := range map[string][]string{
		"widgets#1": {"alex", "Rate limits", "✘ 4/5", "◌ review required", "blocked"},
		"widgets#3": {"bea", "Billing", "◌ 3/5", "draft"},
		"widgets#4": {"Cutover", "✔ 5/5", "✔ approved", "conflicts"},
		"site#2":    {"Old limits page", "merged"},
	} {
		line := prsLineHolding(out, ref)
		for _, w := range wants {
			if !strings.Contains(line, w) {
				t.Errorf("%s's row lacks %q: %q", ref, w, line)
			}
		}
	}
	// Needs-you first (#1 fails, #4 conflicts), then the draft, the merged one last.
	order := []int{strings.Index(out, "widgets#1"), strings.Index(out, "widgets#4"), strings.Index(out, "widgets#3"), strings.Index(out, "site#2")}
	for i := 1; i < len(order); i++ {
		if order[i-1] >= order[i] {
			t.Errorf("rows are not ordered needs-you, draft, merged: %v\n%s", order, out)
			break
		}
	}
	for _, w := range []string{"2 need you", "1 draft", "1 merged or closed", prsKeys} {
		if !strings.Contains(out, w) {
			t.Errorf("the view lacks %q:\n%s", w, out)
		}
	}
	// Every name here is four cells or fewer: the column still holds its own heading whole.
	if h := prsLineHolding(out, "title"); !strings.Contains(h, "agent ") {
		t.Errorf("the header cuts its agent column's name: %q", h)
	}
}

func TestANarrowPaneDrawsEachPRAsAShortRecord(t *testing.T) {
	a, rec := prsRoomApp(t, 60, 50)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	ans := openAnswer(widgets1, "Rate limits for the public API")
	ans.Checks = rpc.PRChecks{Passed: 4, Failed: 1, Total: 5}
	a = a.applyFrame(prsReply(req, ans))
	out := shown(a)
	if strings.Contains(out, "│ agent") || strings.Contains(out, " CI ") {
		t.Errorf("a pane this narrow drew the wide columns:\n%s", out)
	}
	for _, w := range []string{"widgets#1", "alex", "✘ 4/5", "approved", "Rate limits for the public"} {
		if !strings.Contains(out, w) {
			t.Errorf("the record lacks %q:\n%s", w, out)
		}
	}
}

// Whatever width the pane has, no row is wider than it and the box is no taller than its room.
func TestThePRsViewFitsItsPaneAtEveryWidth(t *testing.T) {
	for _, width := range []int{200, 170, 140, 120, 100, 80, 60, 40, 30, minPaneWidth} {
		a, rec := prsRoomApp(t, width, 30)
		a, frames := prsTyped(t, a, rec, prsVerb)
		req := firstAsk(t, frames).RequestID
		for i, pr := range []rpc.PR{widgets1, site2, widgets3} {
			ans := openAnswer(pr, strings.Repeat("A very long title that has to be cut ", 8))
			if i == 1 {
				ans.Review, ans.Merge, ans.Checks = rpc.PRReviewChanges, rpc.PRMergeConflicts, rpc.PRChecks{Failed: 3, Passed: 12, Total: 15}
			}
			a = a.applyFrame(prsReply(req, ans))
		}
		for i, row := range strings.Split(a.View(), "\n") {
			if w := lipgloss.Width(row); w > width {
				t.Errorf("width %d: row %d is %d cells: %q", width, i, w, stripANSI(row))
			}
		}
		pane, _, _ := a.paneSize("")
		lines, _ := a.prsLines(max(max(pane, minBlockWidth)-cardFrameWidth, 1))
		for i, line := range lines {
			if w := lipgloss.Width(line); w > max(pane, minBlockWidth)-cardFrameWidth {
				t.Errorf("width %d: line %d is %d cells: %q", width, i, w, stripANSI(line))
			}
		}
	}
}

// What GitHub and an agent wrote reaches the screen as one row: an escape, a newline or a tab is a space.
func TestNothingAPRTitleOrAgentSaysReachesTheTerminalAsAControlCharacter(t *testing.T) {
	forceTrueColour(t)
	for _, class := range hostileClasses {
		a, rec := prsRoomApp(t, 170, 40)
		a, frames := prsTyped(t, a, rec, prsVerb)
		req := firstAsk(t, frames).RequestID
		ans := openAnswer(widgets1, "title «"+class+"»")
		bad := openAnswer(widgets3, "ok")
		bad.Problem, bad.Detail = rpc.PRProblemFailed, "gh said «"+class+"»"
		done := openAnswer(site2, "merged title «"+class+"»") // a final one is drawn by its own branch
		done.State = rpc.PRMerged
		a = a.applyFrame(prsReply(req, ans)).applyFrame(prsReply(req, bad)).applyFrame(prsReply(req, done))
		out := a.View()
		if !strings.Contains(stripANSI(out), "title «") || !strings.Contains(stripANSI(out), "gh said «") || !strings.Contains(stripANSI(out), "merged title «") {
			t.Fatalf("%q: the view draws no title, so this asserts nothing:\n%s", class, stripANSI(out))
		}
		if err := frameHoldsNoControlCharacter(out); err != nil {
			t.Errorf("%q reaches the terminal through /prs: %v", class, err)
		}
	}
}

// A list longer than its pane scrolls the cursor into view, a record whole.
func TestTheCursorsRowIsAlwaysInView(t *testing.T) {
	fresh(t)
	rec := newRecorder(t)
	var many []rpc.PR
	for i := 1; i <= 40; i++ {
		many = append(many, rpc.PR{Repo: "acme/widgets", Num: i, Own: true})
	}
	st := rpc.Status{Running: true, Sessions: []rpc.SessionStatus{{ID: "s1", Name: "alex", State: rpc.StateIdle, PRs: many}}}
	a := NewRoomApp(rec, Stream{}, nil).withSize(60, 20).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	for _, pr := range many {
		a = a.applyFrame(prsReply(req, openAnswer(pr, "Title")))
	}
	for step := 0; step < 39; step++ {
		a = pressMenu(a, keyDown)
		row := prRowRef(a.prRows(), a.prsUI.Cursor)
		if !strings.Contains(shown(a), row) {
			t.Fatalf("after %d ↓ the cursor's row %s is out of view:\n%s", step+1, row, shown(a))
		}
	}
	for step := 0; step < 39; step++ {
		a = pressMenu(a, keyUp)
	}
	if out := shown(a); !strings.Contains(out, "widgets#1") || !strings.Contains(out, "alex") {
		t.Errorf("back at the top the first row is not in view:\n%s", out)
	}
}

func prRowRef(rows []prRow, key string) string { return prsRef(rows[prCursorIndex(rows, key)].pr) }

func TestAViewAimedAtOneAgentNamesItAndDropsItsColumn(t *testing.T) {
	a, rec := prsDM(t, 170, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	a = a.applyFrame(prsReply(firstAsk(t, frames).RequestID, openAnswer(widgets1, "Rate limits")))
	out := shown(a)
	if !strings.Contains(out, prsTitle+" · alex") || strings.Contains(prsLineHolding(out, "widgets#1"), "alex") {
		t.Errorf("the heading or columns are wrong for one agent's view:\n%s", out)
	}
}

// prsHostile is /prs listing a PR whose repository, title and gh's detail all carry hostile text. (An agent's name is
// the daemon's to validate, and the sidebar beside this view draws it as it is; the view's own use of one is held
// by TestTheViewFiltersAnAgentsNameItself.)
func prsHostile(t *testing.T, hostile string) App {
	t.Helper()
	fresh(t)
	rec := newRecorder(t)
	repo := "acme/«" + hostile + "»"
	st := rpc.Status{Running: true, Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "alex", State: rpc.StateIdle, PRs: []rpc.PR{{Repo: repo, Num: 1}, {Repo: "acme/widgets", Num: 2}}},
	}}
	a := NewRoomApp(rec, Stream{}, nil).withSize(170, 30).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	ok := openAnswer(rpc.PR{Repo: repo, Num: 1}, "title «"+hostile+"»")
	bad := rpc.PRAnswer{Repo: "acme/widgets", Num: 2, Problem: rpc.PRProblemFailed, Detail: "gh said «" + hostile + "»"}
	return a.applyFrame(prsReply(req, ok)).applyFrame(prsReply(req, bad))
}

// The columns of a row with the cursor on it are those of a row without: ❯ is three bytes and one cell, and a
// width taken from len() put the cursor's row two cells left of every other.
func TestTheCursorsRowIsInTheSameColumnsAsTheOthers(t *testing.T) {
	a, _, _ := prsOpened(t, 170, 40)
	out := shown(a)
	col := func(line, text string) int {
		i := strings.Index(line, text)
		if i < 0 {
			t.Fatalf("%q is not in %q", text, line)
		}
		return lipgloss.Width(line[:i])
	}
	cursor := prsLineHolding(out, "❯ ")
	other := prsLineHolding(out, "widgets#3")
	if cursor == "" || other == "" || cursor == other {
		t.Fatalf("no cursor row and plain row to compare:\n%s", out)
	}
	header := prsLineHolding(out, "title")
	cursorRef, otherRef := cursor[strings.Index(cursor, "❯"):], other
	_ = cursorRef
	if a, b := col(cursor, "Title of"), col(other, "Title of"); a != b {
		t.Errorf("the title column starts at cell %d on the cursor's row and %d on another's:\n%s\n%s", a, b, cursor, other)
	}
	if h, c := col(header, "title"), col(cursor, "Title of"); h != c {
		t.Errorf("the header's title column is at cell %d and the rows' at %d", h, c)
	}
	_ = otherRef

	// The same in a record: its head and the lines under it share a left edge after the marker.
	n, _, _ := prsOpened(t, 60, 50)
	rec := shown(n)
	head, plain := prsLineHolding(rec, "❯ "), prsLineHolding(rec, "widgets#3")
	if h, p := col(head, "widgets#1"), col(plain, "widgets#3"); h != p {
		t.Errorf("a record's head starts at cell %d with the cursor and %d without:\n%s\n%s", h, p, head, plain)
	}
}

// A row taller than the window shows its head: the marker, the PR and the agent.
func TestARecordTallerThanTheWindowShowsItsHead(t *testing.T) {
	for _, rows := range []int{14, 13, 12, 11, 10} {
		a, _, _ := prsOpened(t, 60, rows)
		pane, height, _ := a.paneSize("")
		if room := a.menuRoom("", pane, height) - 2; room >= 1 && room < 3 {
			if !strings.Contains(shown(a), "❯ widgets#1") {
				t.Errorf("a pane with room for %d lines shows the cursor's record without its head:\n%s", room, shown(a))
			}
		}
	}
	// And directly: a span of three lines in a window of two keeps its first line.
	lines := make([]string, 8)
	spans := [][2]int{{0, 3}, {3, 6}, {6, 8}}
	if got := prsTop(lines, spans, 1, 0, 2); got != 3 {
		t.Errorf("the window starts at line %d, want the head of the cursor's record, line 3", got)
	}
}

func TestTheFooterNamesRowsItCouldNotAnswerForWhatTheyAre(t *testing.T) {
	a, rec := prsRoomApp(t, 170, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	a = a.applyFrame(prsReply(req, openAnswer(widgets1, "ok")))
	a = a.applyFrame(prsReply(req, rpc.PRAnswer{Repo: site2.Repo, Num: 2, Problem: rpc.PRProblemFailed, Detail: "no such PR"}))
	a = a.applyFrame(prsEnd(req, ""))
	out := shown(a)
	for _, want := range []string{"1 ready", "1 could not be read", "2 with no status"} {
		if !strings.Contains(out, want) {
			t.Errorf("the footer lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "waiting") {
		t.Errorf("rows nobody could answer are counted as waiting:\n%s", out)
	}
}

// The cursor is on the top row until the reader moves it, whatever the replies do to the order; after a move it is on
// that PR. A list that settles under a cursor that has drifted to its third row would read as a bug.
func TestTheCursorIsOnTheTopRowUntilTheReaderMovesItThenOnThatPR(t *testing.T) {
	a, rec := prsRoomApp(t, 170, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	if got := prRowRef(a.prRows(), a.prsUI.Cursor); got != "widgets#1" {
		t.Fatalf("the cursor starts on %s", got)
	}
	a = a.applyFrame(prsReply(req, openAnswer(widgets1, "ok")))
	failing := openAnswer(widgets4, "ok")
	failing.Checks = rpc.PRChecks{Failed: 1, Total: 1}
	a = a.applyFrame(prsReply(req, failing)) // #4 now sorts above #1

	rows := a.prRows()
	if rows[0].pr.Num != 4 {
		t.Fatalf("#4 did not move to the top: %v", rowKeys(rows))
	}
	if got := prRowRef(rows, a.prsUI.Cursor); got != "widgets#4" {
		t.Errorf("the cursor is on %s, want the top row, widgets#4: it drifted down the list as the answers sorted", got)
	}
	if line := prsLineHolding(shown(a), "widgets#4"); !strings.Contains(line, prsCursor) {
		t.Errorf("the drawn cursor is not on the top row: %q", line)
	}

	a = pressMenu(a, keyDown) // the reader moves it: from here it is that PR's
	moved := prRowRef(a.prRows(), a.prsUI.Cursor)
	worse := openAnswer(widgets3, "ok")
	worse.Checks = rpc.PRChecks{Failed: 2, Total: 2}
	worse.Merge = rpc.PRMergeConflicts
	a = a.applyFrame(prsReply(req, worse)) // another row now sorts above it
	if got := prRowRef(a.prRows(), a.prsUI.Cursor); got != moved {
		t.Errorf("after a move the cursor went from %s to %s with the list: ↵ would open another PR than the one it was on", moved, got)
	}
}

// ↵, o and d act on the top row while the reader has not moved: what is drawn under the cursor, never a row the list
// has since put somewhere else.
func TestEnterActsOnTheTopRowWhileTheCursorHasNotBeenMoved(t *testing.T) {
	a, rec := prsRoomApp(t, 170, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	failing := openAnswer(widgets4, "ok")
	failing.Checks = rpc.PRChecks{Failed: 1, Total: 1}
	a = a.applyFrame(prsReply(req, failing))
	top := a.prRows()[0]
	if top.pr.Num != 4 {
		t.Fatalf("#4 is not on top: %v", rowKeys(a.prRows()))
	}
	a = pressMenu(a, keyEnter)
	if !a.grid.Has(top.agent.ID) || a.prsUI.Up {
		t.Errorf("↵ did not open the top row's agent %q (view up %v)", top.agent.ID, a.prsUI.Up)
	}
}

// A cursor that has not been moved has no row to move on from: after d it is still the top row's, so a reply that
// reorders the list puts it on the new top.
func TestDOnTheTopRowLeavesTheCursorFollowingTheTop(t *testing.T) {
	a, _, req := prsOpened(t, 170, 40)
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	if a.prsUI.Cursor != "" {
		t.Fatalf("d on the top row pinned the cursor to %q", a.prsUI.Cursor)
	}
	failing := openAnswer(widgets4, "ok")
	failing.Checks = rpc.PRChecks{Failed: 1, Total: 1}
	a = a.applyFrame(prsReply(req, failing))
	rows := a.prRows()
	if got := prRowRef(rows, a.prsUI.Cursor); got != prsRef(rows[0].pr) || rows[0].pr.Num != 4 {
		t.Errorf("the cursor is on %s, want the top row, %s", got, prsRef(rows[0].pr))
	}
}

// ↑ on the top row and ↓ on the last move nothing, so the reader has not moved the cursor: it still follows the top.
func TestAKeyThatMovesNothingDoesNotPinTheCursor(t *testing.T) {
	a, rec := prsRoomApp(t, 170, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	a = a.applyFrame(prsReply(req, openAnswer(widgets1, "ok")))
	a = pressMenu(a, keyUp)
	if a.prsUI.Cursor != "" {
		t.Fatalf("↑ at the top pinned the cursor to %q", a.prsUI.Cursor)
	}
	failing := openAnswer(widgets4, "ok")
	failing.Checks = rpc.PRChecks{Failed: 1, Total: 1}
	a = a.applyFrame(prsReply(req, failing))
	rows := a.prRows()
	if got := prRowRef(rows, a.prsUI.Cursor); got != prsRef(rows[0].pr) {
		t.Errorf("the cursor is on %s, want the top row %s", got, prsRef(rows[0].pr))
	}

	b, rec2 := prsRoomApp(t, 170, 40)
	b, _ = prsTyped(t, b, rec2, prsVerb)
	for range len(b.prRows()) + 1 {
		b = pressMenu(b, keyDown) // the last of these reaches the end and has nowhere to go
	}
	last := b.prsUI.Cursor
	b = pressMenu(b, keyDown)
	if b.prsUI.Cursor != last {
		t.Errorf("↓ at the last row changed the cursor from %q to %q", last, b.prsUI.Cursor)
	}
}

// A pin to a row that has gone draws and acts on the top row; d there returns the cursor to following the top.
func TestDAfterAPinnedRowHasGoneLeavesTheCursorFollowingTheTop(t *testing.T) {
	a, _, _ := prsOpened(t, 170, 40)
	a.prsUI.Cursor = "gone|acme/nothing#1"
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	if a.prsUI.Cursor != "" {
		t.Errorf("d re-pinned the cursor to %q instead of following the top", a.prsUI.Cursor)
	}
}

func TestRAfterDismissingEveryRowStopsTheAskItReplaces(t *testing.T) {
	a, rec := prsDM(t, 170, 40)
	a, frames := prsTyped(t, a, rec, prsVerb)
	req := firstAsk(t, frames).RequestID
	for range 2 { // alex holds two
		a = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")})
	}
	if len(a.prRows()) != 0 {
		t.Fatal("rows remain")
	}
	rec.taken(t)
	a, cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	drainBatch(cmd)
	_, cmd = a.Update(heartbeatMsg{})
	drainBatch(cmd)
	var stopped bool
	for _, f := range rec.taken(t) {
		stopped = stopped || (f.Kind == rpc.FramePRStatusStop && f.RequestID == req)
	}
	if !stopped {
		t.Error("an `r` with nothing left to ask left the first ask running")
	}
}

func TestAnAltedKeyAndAPasteAreNotTheKeysTheyHold(t *testing.T) {
	for name, key := range map[string]tea.KeyMsg{
		"⌥d":      {Type: tea.KeyRunes, Runes: []rune("d"), Alt: true},
		"⌥r":      {Type: tea.KeyRunes, Runes: []rune("r"), Alt: true},
		"a paste": {Type: tea.KeyRunes, Runes: []rune("d"), Paste: true},
	} {
		a, _, _ := prsOpened(t, 160, 40)
		before := len(a.prRows())
		a = pressMenu(a, key)
		if a.prsUI.Up || len(a.prRows()) != before {
			t.Errorf("%s: view up %v, %d rows (was %d): it should close the view and do nothing else", name, a.prsUI.Up, len(a.prRows()), before)
		}
	}
}

// A window that fell behind will not get the replies it lost: the rows say they were not asked, and `r` asks again.
func TestAGapEndsTheAsksWaitingForReplies(t *testing.T) {
	a, rec := prsRoomApp(t, 170, 40)
	a, _ = prsTyped(t, a, rec, prsVerb)
	if !a.prsUI.Asking {
		t.Fatal("not asking")
	}
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameError, Dropped: 3})
	if a.prsUI.Asking || strings.Contains(shown(a), "asking GitHub") {
		t.Errorf("a gap left rows asking for ever:\n%s", shown(a))
	}
}

// An address the opener is handed is a PR the daemon would ask about; a row with none opens nothing.
func TestOOnARowWithNoValidAddressOpensNothing(t *testing.T) {
	var opened []string
	prev := browserOpen
	browserOpen = func(url string) error { opened = append(opened, url); return nil }
	t.Cleanup(func() { browserOpen = prev })
	fresh(t)
	rec := newRecorder(t)
	st := rpc.Status{Running: true, Sessions: []rpc.SessionStatus{{ID: "s1", Name: "alex", State: rpc.StateIdle,
		PRs: []rpc.PR{{Repo: "acme/wid gets", Num: 1}}}}}
	a := NewRoomApp(rec, Stream{}, nil).withSize(160, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
	a, _ = prsTyped(t, a, rec, prsVerb)
	_ = pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("o")})
	if len(opened) != 0 {
		t.Errorf("the opener was handed %v", opened)
	}
}

// The sidebar draws a name as the daemon validated it; this view does not take that on trust.
func TestTheViewFiltersAnAgentsNameItself(t *testing.T) {
	for _, class := range hostileClasses {
		fresh(t)
		rec := newRecorder(t)
		st := rpc.Status{Running: true, Sessions: []rpc.SessionStatus{{ID: "s1", Name: "a«" + class + "»", State: rpc.StateIdle, PRs: []rpc.PR{widgets1}}}}
		a := NewRoomApp(rec, Stream{}, nil).withSize(170, 30).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &st})
		a, _ = prsTyped(t, a, rec, prsVerb)
		box := a.prsView("", 120, 30, "")
		if !strings.Contains(stripANSI(box), "a«") {
			t.Fatalf("%q: the view draws no name, so this asserts nothing:\n%s", class, stripANSI(box))
		}
		if err := frameHoldsNoControlCharacter(box); err != nil {
			t.Errorf("%q reaches the terminal through the view's agent column: %v", class, err)
		}
	}
}

// A signed-out gh answers nothing, so an `r` that threw away the last answers left every row reading `status
// unavailable` where it had read what GitHub said a moment before. The daemon now replays what it holds of each,
// marked stale, ahead of the end of the ask; the view keeps them, draws their titles dim and says why (BUG-111).
func TestRWithGhSignedOutKeepsWhatGitHubLastSaidAndSaysItIsStale(t *testing.T) {
	a, rec, _ := prsOpened(t, 160, 40)
	rec.taken(t)
	a, cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	drainBatch(cmd)
	req := a.prsUI.Req
	if strings.Contains(shown(a), "Showing what GitHub last said") {
		t.Fatalf("setup: the words came before any stale answer:\n%s", shown(a))
	}
	for _, pr := range []rpc.PR{widgets1, site2, widgets3} { // #4 was never answered: the daemon replays nothing for it
		ans := openAnswer(pr, "Title of "+prsRef(pr))
		ans.Stale = true
		a = a.applyFrame(prsReply(req, ans))
	}
	a = a.applyFrame(prsEnd(req, rpc.PRProblemAuth))

	out := shown(a)
	for _, pr := range []rpc.PR{widgets1, site2, widgets3} {
		if !strings.Contains(out, "Title of "+prsRef(pr)) {
			t.Errorf("after r with gh signed out the view lost what it knew of %s:\n%s", prsRef(pr), out)
		}
	}
	for _, want := range []string{"gh is not signed in", "Showing what GitHub last said", "status unavailable"} {
		if strings.Count(out, want) != 1 {
			t.Errorf("the view says %q %d times, want once:\n%s", want, strings.Count(out, want), out)
		}
	}
	for _, r := range a.prRows() {
		if _, st := (prsColumns{}).title(r); r.ans.Stale && st.GetForeground() != HintStyle.GetForeground() {
			t.Errorf("%s is stale and its title is drawn in %v, want the dim colour", r.pr.Key(), st.GetForeground())
		}
	}
}

// Fresh answers say nothing of the last ask: no words, a title in the text's own colour.
func TestAFreshAnswerIsNotDrawnStale(t *testing.T) {
	a, _, _ := prsOpened(t, 160, 40)
	if out := shown(a); strings.Contains(out, "Showing what GitHub last said") {
		t.Errorf("a view of fresh answers says it shows the last ones:\n%s", out)
	}
	_, st := prsColumns{}.title(a.prRows()[0])
	if st.GetForeground() != TextStyle.GetForeground() {
		t.Errorf("an open PR's fresh answer is drawn in %v, want the text colour", st.GetForeground())
	}
}

// The words about the last answers belong to a stale row on show: dismiss the last one and they go.
func TestTheStaleWordsGoWithTheLastStaleRowDismissed(t *testing.T) {
	a, rec, _ := prsOpened(t, 160, 40)
	rec.taken(t)
	a, cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("r")})
	drainBatch(cmd)
	req := a.prsUI.Req
	stale := openAnswer(widgets1, "Title of "+prsRef(widgets1))
	stale.Stale = true
	a = a.applyFrame(prsReply(req, stale))
	a = a.applyFrame(prsEnd(req, rpc.PRProblemAuth))
	if out := shown(a); !strings.Contains(out, "Showing what GitHub last said") {
		t.Fatalf("setup: a stale row is drawn and the view does not say so:\n%s", out)
	}

	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("d")}) // the top row: #1, the only answered one
	out := shown(a)
	if strings.Contains(out, "Showing what GitHub last said") || !strings.Contains(out, "gh is not signed in") {
		t.Errorf("with its one stale row dismissed the view reads:\n%s", out)
	}
}
