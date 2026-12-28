package ui

import (
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// signInLink is the address a sign-in reply names, as the recording has it.
const signInLink = "http://127.0.0.1:18931/authorize?response_type=code&client_id=cid-88cc7ea9&redirect_uri=http%3A%2F%2Flocalhost%3A51539%2Fcallback&state=qvasPGhxfiAd3CGMEHwX7vmuhw9loPM-n4fMeT0wp2w"

// quietSignIn replaces what a sign-in does outside the window - opening a browser and
// the two-second tick - so a test sees it asked and never waits for it. The tick's
// command answers at once, and nothing delivers that answer unless the test does.
func quietSignIn(t *testing.T) *[]string {
	t.Helper()
	opened := []string{}
	was, wasTick := openSignInAddress, mcpTick
	openSignInAddress = func(url string) error { opened = append(opened, url); return nil }
	mcpTick = func(_ time.Duration, f func(time.Time) tea.Msg) tea.Cmd {
		return func() tea.Msg { return f(time.Time{}) }
	}
	t.Cleanup(func() { openSignInAddress, mcpTick = was, wasTick })
	return &opened
}

func signInReply(session, server, link, why string) rpc.Frame {
	return mcpReplyFrame(session, core.MCPResult{Ask: core.MCPAskSignIn, Server: server, AuthURL: link, Error: why})
}

// signingIn is alex's menu on higgsfield, which needs signing in, with Authenticate
// pressed and the session's answer in: the sign-in page.
func signingIn(t *testing.T) (App, *recorder, *[]string) {
	t.Helper()
	opened := quietSignIn(t)
	a, rec := loadedMenu(t)
	a = pressMenu(openDetail(t, a, 3), keyEnter) // higgsfield: Authenticate
	if got := sentKinds(rec.taken(t)); len(got) != 1 || got[0] != rpc.FrameMCPSignIn+" s1 higgsfield" {
		t.Fatalf("Authenticate wrote %v, want one sign-in for higgsfield", got)
	}
	a = deliver(a, signInReply("s1", "higgsfield", signInLink, ""))
	rec.taken(t)
	return a, rec, opened
}

// ticked is the page's two-second tick arriving, and what it wrote.
func ticked(t *testing.T, a App, rec *recorder) (App, []string, []tea.Msg) {
	t.Helper()
	pg := a.mcpUI.menu.Page
	m, cmd := a.Update(mcpSignInTickMsg{Session: "s1", Server: "higgsfield", Gen: pg.Gen})
	msgs := drainBatch(cmd)
	return m.(App), sentKinds(rec.taken(t)), msgs
}

func pasteInto(a App, s string) App {
	return pressMenu(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
}

func pageText(a App) string { return menuText(a) }

// linkWhole is whether the link is on the page unbroken but for the wrapping: the box's walls and
// the padding either side of each row are taken off before the rows are joined.
func linkWhole(text, link string) bool {
	var rows strings.Builder
	for _, row := range strings.Split(text, "\n") {
		rows.WriteString(strings.Trim(row, "│ "))
	}
	return strings.Contains(rows.String(), strings.TrimPrefix(link, "http://"))
}

// Authenticate asks the session for the address to sign in at, and holds no
// terminal: nothing is handed over, so the answer is a frame and not an exec.
func TestAuthenticateAsksTheSessionForTheSignInAddress(t *testing.T) {
	quietSignIn(t)
	a, rec := loadedMenu(t)
	m, cmd := pressKey(openDetail(t, a, 3), keyEnter) // higgsfield: Authenticate
	drainBatch(cmd)
	a = m
	if got := sentKinds(rec.taken(t)); len(got) != 1 || got[0] != rpc.FrameMCPSignIn+" s1 higgsfield" {
		t.Fatalf("wrote %v, want one sign-in ask for higgsfield", got)
	}
	if text := pageText(a); !strings.Contains(text, "signing in…") {
		t.Errorf("nothing says the ask is out:\n%s", text)
	}
}

// The address opens the sign-in page: the wait, the link in full, the paste box and the
// browser asked to open it.
func TestTheAddressOpensTheSignInPage(t *testing.T) {
	a, _, opened := signingIn(t)
	if a.mcpUI.menu.Level != mcpSignIn {
		t.Fatalf("level = %v, want the sign-in page", a.mcpUI.menu.Level)
	}
	text := pageText(a)
	for _, want := range []string{"Authenticate with higgsfield", "Waiting for you to sign in with your browser", "esc to cancel", "paste the URL"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page lacks %q:\n%s", want, text)
		}
	}
	if !linkWhole(text, signInLink) {
		t.Errorf("the link is not on the page whole:\n%s", text)
	}
	if len(*opened) != 1 || (*opened)[0] != signInLink {
		t.Errorf("the browser was asked to open %v, want the link", *opened)
	}
}

// With no opener (a box with no desktop) the link stays on the page and the page says why.
func TestABrowserThatCannotOpenKeepsTheLinkAndSaysSo(t *testing.T) {
	a, _, _ := signingIn(t)
	openSignInAddress = func(string) error { return errors.New("none of open is installed") }
	m, _ := a.Update(mcpBrowserMsg{Session: "s1", Server: "higgsfield", Gen: a.mcpUI.menu.Page.Gen, Err: errors.New("none of open is installed")})
	text := pageText(m.(App))
	if !strings.Contains(text, "could not open a browser") || !strings.Contains(text, "none of open is installed") {
		t.Errorf("the page does not say the browser did not open:\n%s", text)
	}
	if !linkWhole(text, signInLink) {
		t.Errorf("the link left the page:\n%s", text)
	}
}

// claude's own refusal is the page's own text, and the menu stays on the server's page.
func TestARefusedSignInShowsClaudesWordsOnTheServersPage(t *testing.T) {
	quietSignIn(t)
	a, rec := loadedMenu(t)
	a = pressMenu(openDetail(t, a, 3), keyEnter)
	rec.taken(t)
	a = deliver(a, signInReply("s1", "higgsfield", "", "Server not found: higgsfield"))
	if a.mcpUI.menu.Level != mcpDetail {
		t.Fatalf("level = %v, want the server's page", a.mcpUI.menu.Level)
	}
	if text := pageText(a); !strings.Contains(text, "✘ Server not found: higgsfield") || strings.Contains(text, "signing in…") {
		t.Errorf("the refusal is not on the page, or the ask is still waiting:\n%s", text)
	}
}

func TestAnAddressWakeWillNotOpenIsShownAsARefusal(t *testing.T) {
	quietSignIn(t)
	a, _ := loadedMenu(t)
	a = pressMenu(openDetail(t, a, 3), keyEnter)
	a = deliver(a, signInReply("s1", "higgsfield", "", core.MCPUnopenableAddress))
	if text := pageText(a); !strings.Contains(text, core.MCPUnopenableAddress) || a.mcpUI.menu.Level == mcpSignIn {
		t.Errorf("an address Wake will not open reached the page:\n%s", text)
	}
}

// The page asks the one agent for its servers every two seconds and keeps asking: the
// tick says whether the server is connected yet, which is the only way a headless
// session tells.
func TestThePageAsksForTheServersEveryTick(t *testing.T) {
	a, rec, _ := signingIn(t)
	a, got, msgs := ticked(t, a, rec)
	if len(got) != 1 || got[0] != rpc.FrameMCPList+" s1 " {
		t.Fatalf("a tick wrote %v, want one list ask for s1", got)
	}
	var next *mcpSignInTickMsg
	for _, m := range msgs {
		if tk, ok := m.(mcpSignInTickMsg); ok {
			next = &tk
		}
	}
	if next == nil || next.Gen != a.mcpUI.menu.Page.Gen {
		t.Errorf("the tick did not schedule the next one: %v", msgs)
	}
	if !strings.Contains(pageText(a), "0:02") {
		t.Errorf("the page does not count the wait:\n%s", pageText(a))
	}
}

// One ask at a time: a slow daemon is never buried under asks it has not answered.
func TestATickWaitsForTheLastAnswerBeforeAskingAgain(t *testing.T) {
	a, rec, _ := signingIn(t)
	a, _, _ = ticked(t, a, rec)
	a, got, _ := ticked(t, a, rec)
	if len(got) != 0 {
		t.Errorf("a second tick wrote %v while the first ask was unanswered", got)
	}
	a = deliver(a, serversReply("s1", mcpFirecrawl, mcpHiggsfield, mcpGithub, mcpEcho))
	if _, got, _ = ticked(t, a, rec); len(got) != 1 {
		t.Errorf("after the answer a tick wrote %v, want one ask", got)
	}
}

// A tick that belongs to a page that is gone (cancelled, reopened, another server) does nothing
// and schedules nothing.
func TestAStaleTickDoesNothing(t *testing.T) {
	a, rec, _ := signingIn(t)
	m, cmd := a.Update(mcpSignInTickMsg{Session: "s1", Server: "higgsfield", Gen: a.mcpUI.menu.Page.Gen + 1})
	if msgs := drainBatch(cmd); len(msgs) != 0 || len(rec.taken(t)) != 0 {
		t.Errorf("a stale tick did something: %v", msgs)
	}
	_ = m
	a = pressMenu(a, keyEsc)
	rec.taken(t) // esc's own fresh list ask
	_, cmd = a.Update(mcpSignInTickMsg{Session: "s1", Server: "higgsfield", Gen: 1})
	if msgs := drainBatch(cmd); len(msgs) != 0 || len(rec.taken(t)) != 0 {
		t.Errorf("a tick for a cancelled page did something: %v", msgs)
	}
}

// The server turning connected is the sign-in finishing: the menu closes on Claude's own
// sentence, and the agents that were stuck on it are asked, as a hand-over's sign-in did.
func TestTheServerTurningConnectedFinishesTheSignIn(t *testing.T) {
	a, rec, _ := signingIn(t)
	notice.Reset()
	connected := mcpHiggsfield
	connected.State, connected.Tools = core.MCPConnected, manyTools(1)
	a = deliver(a, serversReply("s1", mcpFirecrawl, connected, mcpGithub, mcpEcho))
	if strings.Contains(shown(a), mcpTitle) {
		t.Errorf("the menu stayed open after the sign-in finished:\n%s", shown(a))
	}
	got := sentKinds(rec.taken(t))
	for _, want := range []string{rpc.FrameMCPList + " s2 ", rpc.FrameMCPList + " s3 "} {
		if !contains(got, want) {
			t.Errorf("after the sign-in the client wrote %v, missing %q", got, want)
		}
	}
	if contains(got, rpc.FrameMCPReconnect+" s1 higgsfield") {
		t.Errorf("the asking agent was reconnected though it connected itself: %v", got)
	}
	// bea is stuck on it too; cy never had it.
	a = deliver(a, serversReply("s2", mcpHiggsfield))
	if got := sentKinds(rec.taken(t)); !contains(got, rpc.FrameMCPReconnect+" s2 higgsfield") {
		t.Errorf("bea was stuck on higgsfield and was not reconnected: %v", got)
	}
	a = deliver(a, serversReply("s3", mcpFirecrawl))
	if got := rec.taken(t); len(got) != 0 {
		t.Errorf("cy has no higgsfield and was asked for %v", sentKinds(got))
	}
	deliver(a, mcpReplyFrame("s2", core.MCPResult{Ask: core.MCPAskReconnect, Server: "higgsfield"}))
	if n := latestNotice(t); n != "Signed in and connected to higgsfield. · reconnected on alex and bea" {
		t.Errorf("the closing line = %q", n)
	}
}

// Alone in the fleet, the sign-in is one line the moment it is seen.
func TestASignInWithNobodyElseStuckSaysSoAtOnce(t *testing.T) {
	quietSignIn(t)
	a, rec := mcpDM(t)
	a = deliver(a, serversReply("s1", mcpHiggsfield))
	a = pressMenu(pressMenu(a, keyEnter), keyEnter)
	rec.taken(t)
	a = deliver(a, signInReply("s1", "higgsfield", signInLink, ""))
	rec.taken(t)
	notice.Reset()
	connected := mcpHiggsfield
	connected.State, connected.Tools = core.MCPConnected, manyTools(1)
	// bea and cy are idle agents of this fleet and are asked; answer them with servers that do not have it.
	a = deliver(a, serversReply("s1", connected))
	a = deliver(a, serversReply("s2"))
	deliver(a, serversReply("s3"))
	if n := latestNotice(t); n != "Signed in and connected to higgsfield." {
		t.Errorf("the closing line = %q", n)
	}
}

// The wait is bounded: after five minutes of ticks the page gives up, says so on the
// server's page, and the chain of asks ends.
func TestThePageGivesUpAfterFiveMinutes(t *testing.T) {
	a, rec, _ := signingIn(t)
	for range int(mcpSignInLimit/mcpSignInEvery) - 1 {
		a, _, _ = ticked(t, a, rec)
		a = deliver(a, serversReply("s1", mcpFirecrawl, mcpHiggsfield, mcpGithub, mcpEcho))
	}
	if a.mcpUI.menu.Level != mcpSignIn {
		t.Fatalf("gave up early, at %v", a.mcpUI.menu.Page.Waited)
	}
	a, _, last := ticked(t, a, rec)
	if a.mcpUI.menu.Level != mcpDetail {
		t.Fatalf("level = %v after the limit, want the server's page", a.mcpUI.menu.Level)
	}
	if text := pageText(a); !strings.Contains(text, "✘ Sign-in did not finish within 5 minutes") {
		t.Errorf("the page does not say it gave up:\n%s", text)
	}
	for _, m := range last {
		if _, ok := m.(mcpSignInTickMsg); ok {
			t.Error("the chain of ticks went on after the limit")
		}
	}
}

// esc stops waiting and goes back to the server's page, with one line about what stopping
// leaves: an approval made later still signs in, because claude has no cancel.
func TestEscStopsWaitingAndSaysWhatThatLeaves(t *testing.T) {
	a, rec, _ := signingIn(t)
	a = pressMenu(a, keyEsc)
	rec.taken(t) // esc's own fresh list ask (TestEscAsksForAFreshListOnTheWayOut)
	if a.mcpUI.menu.Level != mcpDetail {
		t.Fatalf("level = %v, want the server's page", a.mcpUI.menu.Level)
	}
	if text := pageText(a); !strings.Contains(text, "Stopped waiting") || !strings.Contains(text, "later approval") {
		t.Errorf("the page does not say what stopping leaves:\n%s", text)
	}
	if _, got, _ := ticked(t, a, rec); len(got) != 0 {
		t.Errorf("a cancelled page kept asking: %v", got)
	}
}

// ⌃C cancels the wait as esc does and parks nobody: the habit that cancels a sign-in must
// not stop the agent in front of the operator.
func TestCtrlCCancelsTheWaitAndParksNobody(t *testing.T) {
	a, rec, _ := signingIn(t)
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyCtrlC})
	for _, f := range rec.taken(t) {
		if f.Kind == rpc.FramePark {
			t.Errorf("⌃C on the sign-in page parked an agent: %+v", f)
		}
	}
	if a.mcpUI.menu.Level != mcpDetail || !a.mcpUI.menu.Open() {
		t.Errorf("⌃C did not go back to the server's page (level %v, open %v)", a.mcpUI.menu.Level, a.mcpUI.menu.Open())
	}
	// the next ⌃C is the menu's own, as everywhere else in /mcp
	a = pressMenu(a, tea.KeyMsg{Type: tea.KeyCtrlC})
	if a.mcpUI.menu.Open() {
		t.Error("a second ⌃C left the menu open")
	}
}

// c copies the link and o opens it again, but only while the box is empty: from the first
// typed letter they are letters of a pasted address.
func TestCopyAndOpenAgainAreForAnEmptyBox(t *testing.T) {
	a, _, opened := signingIn(t)
	m, cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	if cmd == nil {
		t.Error("c on an empty box copied nothing")
	}
	m, cmd = pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("o")})
	drainBatch(cmd)
	if len(*opened) != 2 {
		t.Errorf("o opened %v, want the link opened again", *opened)
	}
	m = pasteInto(pasteInto(m, "h"), "o") // two single letters: the second is an o, and with a letter typed it is no command
	if len(*opened) != 2 || m.mcpUI.menu.Page.Draft != "ho" {
		t.Errorf("typing into the box opened %v, draft %q", *opened, m.mcpUI.menu.Page.Draft)
	}
	m, cmd = pressKey(m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	if cmd != nil || m.mcpUI.menu.Page.Draft != "hoc" {
		t.Errorf("a c with letters in the box was taken for a copy: draft %q", m.mcpUI.menu.Page.Draft)
	}
}

// The paste box takes a whole redirect address, which no filter line's cap allows.
func TestThePasteBoxTakesAWholeRedirectAddress(t *testing.T) {
	a, _, _ := signingIn(t)
	addr := "http://localhost:51539/callback?code=" + strings.Repeat("a", 300) + "&state=qvasPGhxfiAd3CGMEHwX7vmuhw9loPM-n4fMeT0wp2w"
	a = pasteInto(a, addr)
	if got := a.mcpUI.menu.Page.Draft; got != addr {
		t.Errorf("the box kept %d of %d characters", len(got), len(addr))
	}
}

func TestEnterSendsThePastedAddressAndAnEmptyBoxSendsNothing(t *testing.T) {
	a, rec, _ := signingIn(t)
	pressMenu(a, keyEnter)
	if got := rec.taken(t); len(got) != 0 {
		t.Fatalf("an empty box sent %v", sentKinds(got))
	}
	const addr = "http://localhost:51539/callback?code=abc&state=s"
	a = pasteInto(a, "  "+addr+"  ")
	pressMenu(a, keyEnter)
	got := rec.taken(t)
	if len(got) != 1 || got[0].Kind != rpc.FrameMCPCallback || got[0].SessionID != "s1" || got[0].Text != "higgsfield" || got[0].URL != addr {
		t.Errorf("wrote %+v, want the trimmed address for higgsfield", got)
	}
}

// claude takes the address and the token is stored, but the session only connects on a
// reconnect: an accepted paste is followed by one, and that landing is the sign-in.
func TestAnAcceptedPasteIsFollowedByAReconnectThatFinishesTheSignIn(t *testing.T) {
	a, rec, _ := signingIn(t)
	a = pressMenu(pasteInto(a, "http://localhost:1/cb?code=x&state=y"), keyEnter)
	rec.taken(t)
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskCallback, Server: "higgsfield"}))
	if got := sentKinds(rec.taken(t)); !contains(got, rpc.FrameMCPReconnect+" s1 higgsfield") {
		t.Fatalf("an accepted paste wrote %v, want a reconnect", got)
	}
	notice.Reset()
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskReconnect, Server: "higgsfield"}))
	if strings.Contains(shown(a), mcpTitle) {
		t.Errorf("the menu stayed open after the reconnect:\n%s", shown(a))
	}
	deliver(deliver(a, serversReply("s2")), serversReply("s3"))
	if n := latestNotice(t); !strings.HasPrefix(n, "Signed in and connected to higgsfield.") {
		t.Errorf("notice = %q, want the sign-in's sentence", n)
	}
}

func TestARefusedPasteStaysOnThePageWithClaudesWords(t *testing.T) {
	a, _, _ := signingIn(t)
	a = pressMenu(pasteInto(a, "http://localhost:1/cb?code=x&state=y"), keyEnter)
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskCallback, Server: "higgsfield", Error: "Callback URL not accepted: state mismatch"}))
	text := pageText(a)
	if a.mcpUI.menu.Level != mcpSignIn || !strings.Contains(text, "✘ Callback URL not accepted: state mismatch") {
		t.Errorf("the refusal is not under the box, or the page left:\n%s", text)
	}
	if a.mcpUI.menu.Page.Draft == "" {
		t.Error("the refused address was thrown away")
	}
	// and the box takes another try
	a = pressMenu(a, keyEnter)
	if a.mcpUI.menu.Busy != core.MCPAskCallback {
		t.Errorf("a second try was not sent (busy %q)", a.mcpUI.menu.Busy)
	}
}

func TestAReconnectThatFailsAfterAPasteSaysSoOnThePage(t *testing.T) {
	a, _, _ := signingIn(t)
	a = pressMenu(pasteInto(a, "http://localhost:1/cb?code=x&state=y"), keyEnter)
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskCallback, Server: "higgsfield"}))
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskReconnect, Server: "higgsfield", Error: "down"}))
	if text := pageText(a); a.mcpUI.menu.Level != mcpSignIn || !strings.Contains(text, "Couldn't reconnect to higgsfield") {
		t.Errorf("the failed reconnect is not on the page:\n%s", text)
	}
}

// Another agent's reply, another server's, and a reply for a page already gone settle nothing.
func TestOtherRepliesLeaveTheSignInPageAlone(t *testing.T) {
	a, _, _ := signingIn(t)
	for name, f := range map[string]rpc.Frame{
		"another agent's":  signInReply("s2", "higgsfield", "http://127.0.0.1:1/other", ""),
		"another server's": signInReply("s1", "firecrawl", "http://127.0.0.1:1/other", ""),
	} {
		b := deliver(a, f)
		if b.mcpUI.menu.Page.Link != signInLink {
			t.Errorf("%s reply replaced the page's link with %q", name, b.mcpUI.menu.Page.Link)
		}
	}
}

// A gap may have eaten an answer: the page keeps waiting, asks again at its next tick and
// never counts an ask it will not see answered.
func TestAGapDoesNotStrandThePagesAsk(t *testing.T) {
	a, rec, _ := signingIn(t)
	a, _, _ = ticked(t, a, rec)
	a = a.notedGap(3)
	a, cmd := a.settle()
	drainBatch(cmd)
	rec.taken(t)
	if a.mcpUI.menu.Level != mcpSignIn {
		t.Fatalf("a gap closed the page (level %v)", a.mcpUI.menu.Level)
	}
	if _, got, _ := ticked(t, a, rec); !contains(got, rpc.FrameMCPList+" s1 ") {
		t.Errorf("after the gap the next tick wrote %v, want a fresh list ask", got)
	}
}

// A refusal of the page's own ask (the session ended, a full queue) is on the page, not lost.
func TestARefusedAskIsShownOnThePage(t *testing.T) {
	a, _, _ := signingIn(t)
	a = pressMenu(pasteInto(a, "http://localhost:1/cb?code=x"), keyEnter)
	a = deliver(a, rpc.Frame{Kind: rpc.FrameError, SessionID: "s1", Text: "session s1 is not accepting input"})
	if text := pageText(a); !strings.Contains(text, "not accepting input") || a.mcpUI.menu.Busy != "" {
		t.Errorf("the refusal is not on the page, or the page still waits:\n%s", text)
	}
}

func TestThePageClosesWhenItsAgentEnds(t *testing.T) {
	a, _, _ := signingIn(t)
	a = a.withRoster(rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateEnded})
	if strings.Contains(shown(a), mcpTitle) {
		t.Errorf("the sign-in page stayed up for an ended agent:\n%s", shown(a))
	}
}

// Re-authenticate on a server that is connected has no change of state to wait for, so it signs the
// server out first and signs it in when that is done. A failed server needs no such step.
func TestReauthenticateOnAConnectedServerSignsOutFirst(t *testing.T) {
	quietSignIn(t)
	a, rec := remoteMenu(t, 1) // View tools, Re-authenticate
	a = pressMenu(a, keyEnter)
	if got := sentKinds(rec.taken(t)); len(got) != 1 || got[0] != rpc.FrameMCPSignOut+" s1 linear" {
		t.Fatalf("Re-authenticate on a connected server wrote %v, want a sign-out first", got)
	}
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskSignOut, Server: "linear"}))
	if got := sentKinds(rec.taken(t)); len(got) != 1 || got[0] != rpc.FrameMCPSignIn+" s1 linear" {
		t.Fatalf("after the sign-out the client wrote %v, want the sign-in", got)
	}
	if !strings.Contains(pageText(a), mcpTitle) {
		t.Error("the sign-out before a re-authentication closed the menu")
	}
}

func TestReauthenticateOnAFailedServerSignsStraightIn(t *testing.T) {
	quietSignIn(t)
	a, rec := mcpDM(t)
	failed := mcpRemote
	failed.State, failed.Tools, failed.Error = core.MCPFailed, nil, "401"
	a = deliver(a, serversReply("s1", failed))
	rec.taken(t)
	a = pressMenu(a, keyEnter) // the page: Re-authenticate, Clear authentication, ...
	pressMenu(a, keyEnter)
	if got := sentKinds(rec.taken(t)); len(got) != 1 || got[0] != rpc.FrameMCPSignIn+" s1 linear" {
		t.Errorf("Re-authenticate on a failed server wrote %v, want the sign-in", got)
	}
}

// Clear authentication is the session's own sign-out: no process, no reconnect. The menu
// closes on Claude's sentence.
func TestClearAuthenticationAsksTheSessionToSignOut(t *testing.T) {
	a, rec := remoteMenu(t, 2) // View tools, Re-authenticate, Clear authentication
	a = pressMenu(a, keyEnter)
	if got := sentKinds(rec.taken(t)); len(got) != 1 || got[0] != rpc.FrameMCPSignOut+" s1 linear" {
		t.Fatalf("wrote %v, want one sign-out for linear", got)
	}
	if !strings.Contains(shown(a), "clearing authentication") {
		t.Errorf("nothing says the sign-out is under way:\n%s", shown(a))
	}
	notice.Reset()
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskSignOut, Server: "linear"}))
	if strings.Contains(shown(a), mcpTitle) {
		t.Errorf("a cleared server left the menu open:\n%s", shown(a))
	}
	if n := latestNotice(t); n != "Authentication cleared for linear. linear requires authentication. Use the 'Authenticate' option." {
		t.Errorf("notice = %q, want Claude's sentence", n)
	}
	if got := rec.taken(t); len(got) != 0 {
		t.Errorf("a cleared server wrote %v after the answer", sentKinds(got))
	}
}

func TestAClearThatFailedStaysOnThePageAndSaysWhy(t *testing.T) {
	a, _ := remoteMenu(t, 2)
	a = pressMenu(a, keyEnter)
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskSignOut, Server: "linear", Error: "no stored credentials"}))
	if view := shown(a); !strings.Contains(view, "✘ no stored credentials") || !strings.Contains(view, "Clear authentication") {
		t.Errorf("a failed sign-out is not on the page:\n%s", view)
	}
}

// A name that reads as a flag is a JSON string now, never an option: it is signed out as any other.
func TestAServerNamedLikeAFlagIsSignedOutLikeAnyOther(t *testing.T) {
	a, rec := mcpDM(t)
	odd := mcpRemote
	odd.Name = "--help"
	a = deliver(a, serversReply("s1", odd))
	rec.taken(t)
	a = pressMenu(a, keyEnter)
	pressMenu(pressMenu(pressMenu(a, keyDown), keyDown), keyEnter)
	if got := rec.taken(t); len(got) != 1 || got[0].Kind != rpc.FrameMCPSignOut || got[0].Text != "--help" {
		t.Errorf("wrote %+v, want a sign-out for the server named --help", got)
	}
}

// A sign-out answered after the menu moved on settles no other action, and a cleared
// server still shows in a list that said otherwise.
func TestASignOutAnsweredAfterTheMenuMovedOnLeavesItAlone(t *testing.T) {
	a, rec := twoServerMenu(t)
	a = pressMenu(pressMenu(a, keyDown), keyEnter) // linear
	a = pressMenu(pressMenu(pressMenu(a, keyDown), keyDown), keyEnter)
	if !strings.Contains(shown(a), "clearing authentication") {
		t.Fatalf("the sign-out is not under way:\n%s", shown(a))
	}
	a = pressMenu(a, keyEsc)
	a = pressMenu(pressMenu(a, keyUp), keyEnter) // atlas
	rec.taken(t)
	notice.Reset()
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskSignOut, Server: "linear"}))
	if !strings.Contains(shown(a), mcpTitle) {
		t.Errorf("a sign-out the menu had left closed it:\n%s", shown(a))
	}
	if got := sentKinds(rec.taken(t)); !contains(got, rpc.FrameMCPList+" s1 ") {
		t.Errorf("a late sign-out wrote %v, want a fresh list", got)
	}
	if n := latestNotice(t); !strings.HasPrefix(n, "Authentication cleared for linear.") {
		t.Errorf("notice = %q", n)
	}
}

func TestASignOutThatFailsAfterThePageWasReopenedIsANotice(t *testing.T) {
	a, _ := twoServerMenu(t)
	a = pressMenu(pressMenu(a, keyDown), keyEnter)                     // linear
	a = pressMenu(pressMenu(pressMenu(a, keyDown), keyDown), keyEnter) // Clear authentication: waiting
	a = pressMenu(a, keyEsc)
	a = pressMenu(pressMenu(a, keyUp), keyEnter) // atlas
	a = pressMenu(a, keyEsc)
	a = pressMenu(pressMenu(a, keyDown), keyEnter) // linear again, a new page
	notice.Reset()
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskSignOut, Server: "linear", Error: "late failure"}))
	if text := menuText(a); strings.Contains(text, "late failure") || !strings.Contains(text, "Status:") {
		t.Errorf("a late failure landed on the reopened page:\n%s", text)
	}
	if n := latestNotice(t); n != "linear: late failure" {
		t.Errorf("notice = %q", n)
	}
}

// No hand-over, no process: the terminal is never given away, so a sign-in cannot leave the
// window without its mouse, its title or its friend. Every key of the whole journey - the
// press of Authenticate itself included - is read for the command that would have done it.
func TestNothingInTheUIHandsTheTerminalOver(t *testing.T) {
	quietSignIn(t)
	a, _ := loadedMenu(t)
	a = openDetail(t, a, 3)
	for _, k := range []tea.KeyMsg{keyEnter, keyEnter, keyEsc, keyEsc} { // Authenticate (and nothing else to press), then out
		m, cmd := pressKey(a, k)
		a = m
		for _, msg := range drainBatch(cmd) {
			if name := strings.ToLower(fmt.Sprintf("%T", msg)); strings.Contains(name, "exec") {
				t.Errorf("key %v produced %s", k, name)
			}
		}
		if k.Type == tea.KeyEnter && a.mcpUI.menu.Busy == core.MCPAskSignIn {
			a = deliver(a, signInReply("s1", "higgsfield", signInLink, ""))
		}
	}
}

// A gap may have eaten an answer the finished sign-in's sweep is waiting on: it reports what it has
// rather than waiting forever, and says nothing it did not see.
func TestAGapSettlesTheSweepOfAFinishedSignIn(t *testing.T) {
	a, rec, _ := signingIn(t)
	connected := mcpHiggsfield
	connected.State, connected.Tools = core.MCPConnected, manyTools(1)
	a = deliver(a, serversReply("s1", mcpFirecrawl, connected, mcpGithub, mcpEcho))
	if !a.mcpUI.sweep.active() {
		t.Fatal("a finished sign-in started no sweep")
	}
	rec.taken(t)
	notice.Reset()
	a = a.notedGap(3)
	a, cmd := a.settle()
	drainBatch(cmd)
	if a.mcpUI.sweep.active() {
		t.Error("the sign-in's sweep still waits after the gap")
	}
	if n := latestNotice(t); !strings.Contains(n, "higgsfield") || strings.Contains(n, "still failing") {
		t.Errorf("the sweep's line = %q; after a gap it may not claim a failure it never saw", n)
	}
}

// An agent that fails to reconnect is named in the line.
func TestASweepNamesTheAgentThatCouldNotReconnect(t *testing.T) {
	a, _, _ := signingIn(t)
	connected := mcpHiggsfield
	connected.State, connected.Tools = core.MCPConnected, manyTools(1)
	a = deliver(a, serversReply("s1", mcpFirecrawl, connected, mcpGithub, mcpEcho))
	a = deliver(a, serversReply("s2", mcpHiggsfield))
	a = deliver(a, serversReply("s3", mcpFirecrawl))
	notice.Reset()
	deliver(a, mcpReplyFrame("s2", core.MCPResult{Ask: core.MCPAskReconnect, Server: "higgsfield", Error: "down"}))
	if n := latestNotice(t); n != "Signed in and connected to higgsfield. · reconnected on alex · still failing on bea" {
		t.Errorf("the closing line = %q, want bea named as still failing", n)
	}
}

// The page keeps what the operator needs in the room it is given: whole in a pane that fits it, and the wait,
// the link on one row and the paste box in one that does not.
func TestThePageFitsANarrowAndAShortPane(t *testing.T) {
	a, _, _ := signingIn(t)
	menu := a.mcpUI.menu
	for _, c := range []struct {
		name        string
		width, rows int
	}{{"narrow", 44, 40}, {"short", 100, 9}, {"narrow and short", 44, 9}} {
		lines := menu.signInLines(c.width, c.rows)
		for i, row := range lines {
			if w := ansi.StringWidth(row); w > c.width {
				t.Errorf("%s: row %d is %d cells in a pane of %d: %q", c.name, i, w, c.width, stripANSI(row))
			}
		}
		if c.rows < 20 && len(lines) > c.rows {
			t.Errorf("%s: %d rows in a pane of %d", c.name, len(lines), c.rows)
		}
		text := stripANSI(strings.Join(lines, "\n"))
		for _, want := range []string{"Waiting for you to sign in", "> "} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: the page lost %q:\n%s", c.name, want, text)
			}
		}
	}
	if !linkWhole(stripANSI(strings.Join(menu.signInLines(44, 40), "\n")), signInLink) {
		t.Error("the link is cut in a narrow pane that has the rows for it")
	}
}

// The page's paste box is text being typed: ⌃W is a dead key there, as it is over the jump box, so a
// delete-a-word reflex does not close the conversation and throw the half-typed address away.
func TestCtrlWOnTheSignInPageIsADeadKey(t *testing.T) {
	a, _, _ := signingIn(t)
	a = pasteInto(a, "http://localhost:51539/callback?code=ab")
	next, _ := pressKey(a, keyCtrlW)
	if next.focus != "s1" || !next.grid.Has("s1") {
		t.Errorf("⌃W closed the pane under the paste box (focus %q)", next.focus)
	}
	if menu := next.mcpUI.menu; menu.Level != mcpSignIn || menu.Page.Draft != "http://localhost:51539/callback?code=ab" {
		t.Errorf("⌃W changed the page: level %v, draft %q", menu.Level, menu.Page.Draft)
	}
}

// An answer to a sign-in the operator already left (esc back to the list within the moment claude takes)
// opens no page and no browser: the menu is where they put it.
func TestALateSignInAnswerDoesNotOpenAPageOverTheList(t *testing.T) {
	opened := quietSignIn(t)
	a, rec := loadedMenu(t)
	a = pressMenu(openDetail(t, a, 3), keyEnter) // Authenticate, in flight
	rec.taken(t)
	a = pressMenu(a, keyEsc) // back to the list before the answer
	a = deliver(a, signInReply("s1", "higgsfield", signInLink, ""))
	if a.mcpUI.menu.Level == mcpSignIn || len(*opened) != 0 {
		t.Errorf("a late answer opened the page (level %v) or the browser %v", a.mcpUI.menu.Level, *opened)
	}
	if a.mcpUI.menu.Busy != "" {
		t.Errorf("the menu still waits on %q after the answer", a.mcpUI.menu.Busy)
	}
}

// Re-authenticate signs out first; when the sign-in then fails the server's page must say what claude now
// reads (signed out), not what it did before.
func TestARefusedSignInAfterTheSignOutAsksForAFreshList(t *testing.T) {
	quietSignIn(t)
	a, rec := remoteMenu(t, 1) // View tools, Re-authenticate
	a = pressMenu(a, keyEnter)
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskSignOut, Server: "linear"}))
	rec.taken(t)
	deliver(a, signInReply("s1", "linear", "", "Server not found: linear"))
	if got := sentKinds(rec.taken(t)); !contains(got, rpc.FrameMCPList+" s1 ") {
		t.Errorf("a refused sign-in wrote %v, want a fresh list", got)
	}
}

// esc leaves the page with one fresh list ask, so an approval that landed since the last check shows on the
// server's page instead of waiting for the operator to reopen it.
func TestEscAsksForAFreshListOnTheWayOut(t *testing.T) {
	a, rec, _ := signingIn(t)
	pressMenu(a, keyEsc)
	if got := sentKinds(rec.taken(t)); !contains(got, rpc.FrameMCPList+" s1 ") {
		t.Errorf("esc wrote %v, want a fresh list ask", got)
	}
}

// A gap under the paste box says no answer came back; there is no list below it to call fresh.
func TestAGapSaysItsOwnWordsUnderThePasteBox(t *testing.T) {
	a, _, _ := signingIn(t)
	a = pressMenu(pasteInto(a, "http://localhost:1/cb?code=x"), keyEnter) // a paste in flight
	a = a.notedGap(3)
	a, cmd := a.settle()
	drainBatch(cmd)
	text := pageText(a)
	if !strings.Contains(text, "no answer came back") || strings.Contains(text, "list below") {
		t.Errorf("the page's gap line is wrong:\n%s", text)
	}
}

// With no browser the link is the way through, so copying it must show it worked.
func TestCopyingTheLinkWithNoBrowserSaysSo(t *testing.T) {
	a, _, _ := signingIn(t)
	m, _ := a.Update(mcpBrowserMsg{Session: "s1", Server: "higgsfield", Gen: a.mcpUI.menu.Page.Gen, Err: errors.New("none of open is installed")})
	a, _ = pressKey(m.(App), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("c")})
	text := pageText(a)
	if !strings.Contains(text, "link is copied") || !strings.Contains(text, "none of open is installed") || !linkWhole(text, signInLink) {
		t.Errorf("copying the link without a browser is not shown:\n%s", text)
	}
}

// esc while a pasted address is in flight must not lose it: claude took it, the token is stored, and a
// session only connects on a reconnect - so the late answer still asks for one, and a fresh list.
func TestAnAcceptedPasteAfterEscStillReconnects(t *testing.T) {
	a, rec, _ := signingIn(t)
	a = pressMenu(pasteInto(a, "http://localhost:1/cb?code=x"), keyEnter)
	a = pressMenu(a, keyEsc)
	if a.mcpUI.menu.Busy != "" {
		t.Errorf("leaving the page left the menu waiting on %q", a.mcpUI.menu.Busy)
	}
	rec.taken(t)
	deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskCallback, Server: "higgsfield"}))
	got := sentKinds(rec.taken(t))
	for _, want := range []string{rpc.FrameMCPReconnect + " s1 higgsfield", rpc.FrameMCPList + " s1 "} {
		if !contains(got, want) {
			t.Errorf("the late accepted paste wrote %v, missing %q", got, want)
		}
	}
}

// Re-authenticate signs out first; leaving for the list before that lands means nothing is being signed in
// to any more, but the list still has to learn the server is signed out.
func TestEscBeforeTheReauthSignOutLandsDoesNotSignIn(t *testing.T) {
	quietSignIn(t)
	a, rec := remoteMenu(t, 1) // View tools, Re-authenticate
	a = pressMenu(a, keyEnter)
	a = pressMenu(a, keyEsc) // to the list, the sign-out still out
	rec.taken(t)
	deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskSignOut, Server: "linear"}))
	got := sentKinds(rec.taken(t))
	if contains(got, rpc.FrameMCPSignIn+" s1 linear") {
		t.Errorf("a sign-in was asked for after the operator left: %v", got)
	}
	if !contains(got, rpc.FrameMCPList+" s1 ") {
		t.Errorf("the list was not refreshed after the sign-out: %v", got)
	}
}

// The owner's pick: the page says plainly that a denial in the browser does not come back.
func TestThePageSaysADenialDoesNotComeBack(t *testing.T) {
	a, _, _ := signingIn(t)
	if text := pageText(a); !strings.Contains(text, "does not come back here") || !strings.Contains(text, "esc stops waiting") {
		t.Errorf("the page does not say a denial is not reported:\n%s", text)
	}
}

// A tick belongs to the attempt that armed it: after esc and a second Authenticate, the first attempt's tick
// does nothing to the new page.
func TestAnOldAttemptsTickDoesNothingToTheNewPage(t *testing.T) {
	a, rec, _ := signingIn(t)
	first := a.mcpUI.menu.Page.Gen
	a = pressMenu(a, keyEsc)
	a = pressMenu(a, keyEnter) // Authenticate again
	a = deliver(a, signInReply("s1", "higgsfield", signInLink, ""))
	rec.taken(t)
	if a.mcpUI.menu.Page.Gen == first {
		t.Fatalf("the second attempt reused generation %d", first)
	}
	m, cmd := a.Update(mcpSignInTickMsg{Session: "s1", Server: "higgsfield", Gen: first})
	if msgs := drainBatch(cmd); len(msgs) != 0 || len(rec.taken(t)) != 0 || m.(App).mcpUI.menu.Page.Waited != 0 {
		t.Errorf("the first attempt's tick moved the new page: %v", msgs)
	}
}

// The opener's answer belongs to the attempt that asked too.
func TestAnOldAttemptsBrowserAnswerIsIgnored(t *testing.T) {
	a, _, _ := signingIn(t)
	m, _ := a.Update(mcpBrowserMsg{Session: "s1", Server: "higgsfield", Gen: a.mcpUI.menu.Page.Gen + 1, Err: errors.New("none of open is installed")})
	if pg := m.(App).mcpUI.menu.Page; pg.OpenErr != "" || pg.Opened {
		t.Errorf("another attempt's answer reached the page: %+v", pg)
	}
}

// Two ↵ are one paste, and what the box said before is gone the moment the next is sent.
func TestASecondEnterSendsNothingAndASendClearsTheOldRefusal(t *testing.T) {
	a, rec, _ := signingIn(t)
	a = pressMenu(pasteInto(a, "http://localhost:1/cb?code=x"), keyEnter)
	a = pressMenu(a, keyEnter)
	if got := rec.taken(t); len(got) != 1 {
		t.Errorf("a second ↵ while one was out wrote %v, want only the first", sentKinds(got))
	}
	a = deliver(a, mcpReplyFrame("s1", core.MCPResult{Ask: core.MCPAskCallback, Server: "higgsfield", Error: "Callback URL not accepted: x"}))
	if !strings.Contains(pageText(a), "✘ Callback URL not accepted") {
		t.Fatal("the refusal is not on the page")
	}
	a = pressMenu(a, keyEnter)
	if text := pageText(a); strings.Contains(text, "✘") {
		t.Errorf("the old refusal stayed under the box once the next try was sent:\n%s", text)
	}
}

// A refused check (the queue was full) is shown, and the next tick asks again.
func TestARefusedCheckIsShownAndTheNextTickAsksAgain(t *testing.T) {
	a, rec, _ := signingIn(t)
	a, _, _ = ticked(t, a, rec)
	a = deliver(a, rpc.Frame{Kind: rpc.FrameError, SessionID: "s1", Text: "session s1 queue is full"})
	if text := pageText(a); !strings.Contains(text, "queue is full") {
		t.Errorf("the refused check is not shown:\n%s", text)
	}
	if _, got, _ := ticked(t, a, rec); !contains(got, rpc.FrameMCPList+" s1 ") {
		t.Errorf("after the refusal the next tick wrote %v, want a fresh ask", got)
	}
}

// A sweep waits on agents that may stop: it stops waiting on the ones that did, in either of its two waits
// (asked for their servers, and asked to reconnect), and a gap settles the second too.
func TestASweepStopsWaitingOnAgentsThatEnd(t *testing.T) {
	connected := mcpHiggsfield
	connected.State, connected.Tools = core.MCPConnected, manyTools(1)
	finished := func(t *testing.T) App {
		a, _, _ := signingIn(t)
		return deliver(a, serversReply("s1", mcpFirecrawl, connected, mcpGithub, mcpEcho))
	}
	ended := func(a App, ids ...string) App {
		for _, id := range ids {
			a = a.withRoster(rpc.SessionStatus{ID: id, Name: map[string]string{"s2": "bea", "s3": "cy"}[id], State: rpc.StateEnded})
		}
		return a
	}
	t.Run("asked for their servers", func(t *testing.T) {
		a := ended(finished(t), "s2", "s3")
		if a.mcpUI.sweep.active() {
			t.Errorf("the sweep still waits on agents that ended: %+v", a.mcpUI.sweep)
		}
	})
	t.Run("asked to reconnect", func(t *testing.T) {
		a := finished(t)
		a = deliver(a, serversReply("s2", mcpHiggsfield)) // bea is stuck: a reconnect is out
		a = deliver(a, serversReply("s3", mcpFirecrawl))
		if !a.mcpUI.sweep.redial["s2"] {
			t.Fatalf("bea was not asked to reconnect: %+v", a.mcpUI.sweep)
		}
		if a = ended(a, "s2"); a.mcpUI.sweep.active() {
			t.Errorf("the sweep still waits on a reconnect for an agent that ended: %+v", a.mcpUI.sweep)
		}
	})
	t.Run("a gap", func(t *testing.T) {
		a := finished(t)
		a = deliver(a, serversReply("s2", mcpHiggsfield))
		a = deliver(a, serversReply("s3", mcpFirecrawl))
		a = a.notedGap(3)
		a, cmd := a.settle()
		drainBatch(cmd)
		if a.mcpUI.sweep.active() {
			t.Errorf("a gap left the sweep waiting on a reconnect: %+v", a.mcpUI.sweep)
		}
	})
}

// A refused ask of the sweep is a failure it names, not a silence.
func TestARefusedSweepAskIsNamedInTheClosingLine(t *testing.T) {
	a, _, _ := signingIn(t)
	connected := mcpHiggsfield
	connected.State, connected.Tools = core.MCPConnected, manyTools(1)
	a = deliver(a, serversReply("s1", mcpFirecrawl, connected, mcpGithub, mcpEcho))
	a = deliver(a, serversReply("s3", mcpFirecrawl))
	notice.Reset()
	deliver(a, rpc.Frame{Kind: rpc.FrameError, SessionID: "s2", Text: "session s2 is not accepting input"})
	const closing = "Signed in and connected to higgsfield. · reconnected on alex · still failing on bea"
	if notice.Count(closing) != 1 { // the refusal's own notice follows it, so it is counted, not read as the latest
		t.Errorf("the closing line %q was not reported", closing)
	}
}

// /wake-help lists the sign-in page's keys and its paste box's, since nothing else says that ⌃C there stops
// waiting instead of parking.
func TestTheHelpListsTheSignInPagesKeys(t *testing.T) {
	want := map[string]string{
		mcpVerb + " sign in":                MCPMenu{Level: mcpSignIn}.keyHint(),
		mcpVerb + " sign in, the paste box": queryEditKeys,
	}
	for _, s := range helpSurfaces() {
		if s.via == "mcpMenuKey" && want[s.name] == s.keys {
			delete(want, s.name)
		}
	}
	for name := range want {
		t.Errorf("the help has no %q row with the page's keys", name)
	}
}
