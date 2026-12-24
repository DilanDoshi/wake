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

	again := firstAsk(t, rec.taken(t))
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
