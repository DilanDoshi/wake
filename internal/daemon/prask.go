package daemon

// /prs's question: what does GitHub say of these pull requests? Asked of the daemon once when the menu opens and
// again on `r`, and answered here, not in a window: one `gh pr view` per PR that is not final, a few at a time
// however many windows ask, each answer sent as it returns, the whole ask killed when its menu closes or its window
// goes. The answers are kept (prbook.go), so a merged or closed PR is never asked about again and the report can
// say each PR's verdict to every window.
//
// A turn's end asks too, about the pull requests it printed, for the one word the sidebar draws (prTurnEnded): an
// event, never a timer.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"time"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// prAsksAtOnce is the gh processes this daemon runs at once, whoever asks: the daemon's, not a window's, so
	// thirty turn ends and three open menus together still start four.
	prAsksAtOnce = 4

	// prTurnEndAsks is the newest own-repository pull requests one turn end asks about.
	prTurnEndAsks = 8

	// prOutputMax bounds what is read of gh's stdout and stderr: a pull request with a hundred checks is under
	// 100 KB, and a process an agent shadowed on PATH could print without end.
	prOutputMax = 1 << 20
)

// prAskTimeout bounds one gh. A var so tests can compress it.
var prAskTimeout = 20 * time.Second

// prRefreshEvery is the least time between a turn end's asks about one pull request. Five minutes: a CI run is of
// that order, so a faster look mostly finds the same answer, and it holds the load at 12 asks an hour per PR,
// whatever the fleet's turns are doing (docs/notes/decisions.md, 2026-12-24). A person's own ask (/prs, r) is not
// held to it.
const prRefreshEvery = 5 * time.Minute

// prRefreshShorter, once set, stands for prRefreshEvery: a test's interval, atomic because it is changed while a
// daemon's goroutines read it.
var prRefreshShorter atomic.Int64

// askablePRs is what an ask may name: valid, once each whatever the case of the repository, the first rpc.MaxPRAsk.
func askablePRs(in []rpc.PR) []rpc.PR {
	seen := make(map[string]struct{}, len(in))
	var out []rpc.PR
	for _, pr := range in {
		if _, dup := seen[pr.Key()]; dup || !pr.Valid() {
			continue
		}
		seen[pr.Key()] = struct{}{}
		if out = append(out, pr); len(out) == rpc.MaxPRAsk {
			break
		}
	}
	return out
}

// askPRStatus starts one window's ask on its own goroutine. A window has one at a time: a new ask replaces its
// last (the menu's `r`), killing what that one still had running.
func (s *server) askPRStatus(c *client, f rpc.Frame) {
	prs := askablePRs(f.PRAsk)
	// Stamped here, on the connection's own goroutine, not when gh gets a slot: a turn end that follows this frame
	// on the same connection must find the PR asked about, however long the slots keep this ask waiting.
	now := time.Now()
	stamps := make([]func(), len(prs))
	for i, pr := range prs {
		stamps[i] = s.prBook.touch(pr, now)
	}
	ctx, cancel := context.WithCancel(s.life)
	c.beginPRRun(f.RequestID, cancel)
	s.start(func() {
		defer cancel()
		s.runPRAsk(ctx, c, f.RequestID, prs, stamps)
	})
}

// prRun is what the asks of one run share: whether gh said it is signed out, after which no more are started.
type prRun struct{ signedOut atomic.Bool }

// runPRAsk asks about prs, whose stamps (askPRStatus's, one each) it gives back for every PR gh was not run for.
func (s *server) runPRAsk(ctx context.Context, c *client, req string, prs []rpc.PR, stamps []func()) {
	reply := func(a rpc.PRAnswer) {
		if ctx.Err() == nil {
			c.enqueue(rpc.Frame{Kind: rpc.FramePRStatusReply, RequestID: req, PRAnswer: &a})
		}
	}
	answered := make([]bool, len(prs)) // each goroutine writes its own slot; wg.Wait orders the reads after
	for i, pr := range prs {
		if final, ok := s.prBook.final(pr); ok { // needs no gh: merged and closed are never asked again
			final.Repo, final.Num = pr.Repo, pr.Num
			reply(final)
			answered[i] = true
		}
	}
	gh, err := exec.LookPath("gh")
	if err != nil {
		for _, release := range stamps {
			release()
		}
		s.replayStale(reply, prs, answered)
		reply(rpc.PRAnswer{Last: true, Problem: rpc.PRProblemMissing})
		return
	}
	s.prBook.setProblem("") // a person's ask tries again

	run := &prRun{}
	var wg sync.WaitGroup
	for i, pr := range prs {
		if answered[i] {
			continue
		}
		wg.Add(1)
		s.start(func() {
			defer wg.Done()
			if ans, asked := s.askGitHub(ctx, gh, pr, run); asked {
				reply(ans)
				answered[i] = true
			} else {
				stamps[i]()
			}
		})
	}
	wg.Wait()
	end := rpc.PRAnswer{Last: true}
	if run.signedOut.Load() {
		end.Problem = rpc.PRProblemAuth
		s.replayStale(reply, prs, answered)
	}
	reply(end)
}

// replayStale answers each pull request the ask got no answer for from what the book last held of it, marked
// Stale: gh cannot be asked, and a row that read GitHub's answer a moment ago should not read nothing. The book
// is not written (BUG-111).
func (s *server) replayStale(reply func(rpc.PRAnswer), prs []rpc.PR, answered []bool) {
	for i, pr := range prs {
		if answered[i] {
			continue
		}
		if ans, ok := s.prBook.last(pr); ok {
			ans.Repo, ans.Num, ans.Stale = pr.Repo, pr.Num, true
			reply(ans)
		}
	}
}

// askGitHub runs gh for one pull request under the daemon's slots and keeps what it says. asked is false when it
// was not run at all (cancelled while waiting, or gh already said it is signed out), and then there is nothing to send.
func (s *server) askGitHub(ctx context.Context, gh string, pr rpc.PR, run *prRun) (ans rpc.PRAnswer, asked bool) {
	ans, ran := s.viewInSlot(ctx, gh, pr, run)
	if !ran {
		return rpc.PRAnswer{}, false
	}
	// With the slot already given back: a report is built from every session, and a gh waiting behind it would idle.
	if ans.Problem == "" && s.prBook.store(pr, ans, time.Now()) {
		s.pushStatus() // the word the sidebar draws moved
	}
	ans.Repo, ans.Num = pr.Repo, pr.Num
	return ans, true
}

// viewInSlot is viewPR while holding one of the daemon's prAsksAtOnce slots. ran is false for an ask that never
// started or that ended with its ask, and a signed-out gh is noted before the slot is given back so the next to
// take it sees it.
func (s *server) viewInSlot(ctx context.Context, gh string, pr rpc.PR, run *prRun) (ans rpc.PRAnswer, ran bool) {
	select {
	case s.prSlots <- struct{}{}:
	case <-ctx.Done():
		return rpc.PRAnswer{}, false
	}
	defer func() { <-s.prSlots }()
	if run.signedOut.Load() || ctx.Err() != nil {
		return rpc.PRAnswer{}, false
	}
	ans, signedOut, cancelled := viewPR(ctx, gh, pr)
	switch {
	case cancelled:
		return rpc.PRAnswer{}, false
	case signedOut:
		run.signedOut.Store(true)
		s.prBook.setProblem(rpc.PRProblemAuth)
		return rpc.PRAnswer{}, false
	}
	return ans, true
}

// viewPR runs `gh pr view` for pr. cancelled is the ask ending under it, which is no answer.
func viewPR(ctx context.Context, gh string, pr rpc.PR) (ans rpc.PRAnswer, signedOut, cancelled bool) {
	runCtx, stop := context.WithTimeout(ctx, prAskTimeout)
	defer stop()
	cmd := exec.CommandContext(runCtx, gh, "pr", "view", pr.URL(), "--json", prViewFields)
	cmd.Env = append(os.Environ(), "GH_PROMPT_DISABLED=1", "GH_NO_UPDATE_NOTIFIER=1", "GH_SPINNER_DISABLED=1", "NO_COLOR=1", "CLICOLOR=0")
	// gh may start helpers (a credential helper, git): one signal must reach them all, or a deadline reaps gh
	// and leaves them (worktreeproc_unix.go's pair, which is any command's).
	worktreeSetGroup(cmd)
	cmd.Cancel = func() error { return worktreeKillGroup(cmd) }
	cmd.WaitDelay = time.Second
	var out, errOut cappedBuffer
	cmd.Stdout, cmd.Stderr = &out, &errOut

	err := cmd.Run()
	switch {
	case ctx.Err() != nil:
		return rpc.PRAnswer{}, false, true
	case errors.Is(runCtx.Err(), context.DeadlineExceeded):
		return rpc.PRAnswer{Problem: rpc.PRProblemFailed, Detail: "timed out"}, false, false
	case err != nil:
		exit := -1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			exit = ee.ExitCode()
		}
		problem, detail := classifyGhFailure(exit, errOut.String())
		if exit == -1 {
			detail = oneLine(err.Error(), prDetailMax)
		}
		return rpc.PRAnswer{Problem: problem, Detail: detail}, problem == rpc.PRProblemAuth, false
	case out.over:
		return rpc.PRAnswer{Problem: rpc.PRProblemFailed, Detail: "an answer too large to read"}, false, false
	}
	ans, perr := parsePRView(out.Bytes())
	if perr != nil {
		return rpc.PRAnswer{Problem: rpc.PRProblemFailed, Detail: oneLine(perr.Error(), prDetailMax)}, false, false
	}
	return ans, false, false
}

// cappedBuffer keeps the first prOutputMax bytes written to it and notes that more came. It does not embed a
// bytes.Buffer: that promotes ReadFrom, which os/exec's copy prefers and which reads without limit, never calling
// Write. Write takes everything offered and says it did, so the copy runs to the end rather than failing with a
// short write and closing the pipe under the process.
type cappedBuffer struct {
	buf  bytes.Buffer
	over bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	room := max(prOutputMax-b.buf.Len(), 0)
	if len(p) > room {
		b.over = true
	}
	_, _ = b.buf.Write(p[:min(len(p), room)])
	return len(p), nil
}

func (b *cappedBuffer) Bytes() []byte  { return b.buf.Bytes() }
func (b *cappedBuffer) String() string { return b.buf.String() }

// prTurnEnded asks GitHub, off the end of an agent's turn, about the pull requests its sidebar row can word: the
// own-repository ones, not yet final, whose addresses that turn printed - which is the only turn the row names them
// in (internal/ui/rosterask.go's finishedPR), so a later turn's end has nothing on show for an ask to refresh - at most
// prTurnEndAsks of them, and each at most once per prRefreshEvery. The turn's end is the event; nothing runs on a
// timer. Nothing is asked while gh is missing or signed out, which only a person's /prs finds out about.
func (s *server) prTurnEnded(a *agent) {
	prs := a.takeFreshOwnPRs(prTurnEndAsks)
	if len(prs) == 0 || s.prBook.blocked() {
		return
	}
	gh, err := exec.LookPath("gh")
	if err != nil {
		return
	}
	now := time.Now()
	var due []rpc.PR
	every := prRefreshEvery
	if d := time.Duration(prRefreshShorter.Load()); d > 0 {
		every = d
	}
	for _, pr := range prs {
		if s.prBook.claim(pr, now, every) {
			due = append(due, pr)
		}
	}
	if len(due) == 0 {
		return
	}
	s.start(func() {
		run := &prRun{}
		var wg sync.WaitGroup
		for _, pr := range due {
			wg.Add(1)
			s.start(func() {
				defer wg.Done()
				s.askGitHub(s.life, gh, pr, run)
			})
		}
		wg.Wait()
	})
}

// takeFreshOwnPRs is the newest n pull requests of the repository this agent runs in that it has named since the last
// turn end, newest first, and forgets them all.
func (a *agent) takeFreshOwnPRs(n int) []rpc.PR {
	a.mu.Lock()
	defer a.mu.Unlock()
	fresh := a.freshPRs
	a.freshPRs = nil
	var out []rpc.PR
	for i := len(fresh) - 1; i >= 0 && len(out) < n; i-- {
		if fresh[i].Own {
			out = append(out, fresh[i])
		}
	}
	return out
}

// beginPRRun makes req this client's one ask, killing the one it replaces.
func (c *client) beginPRRun(req string, cancel context.CancelFunc) {
	c.prMu.Lock()
	old := c.prCancel
	c.prReq, c.prCancel = req, cancel
	c.prMu.Unlock()
	if old != nil {
		old()
	}
}

// stopPRRun ends req's ask, or whatever ask is running for "" (the client leaving).
func (c *client) stopPRRun(req string) {
	c.prMu.Lock()
	cancel := c.prCancel
	if cancel == nil || (req != "" && req != c.prReq) {
		c.prMu.Unlock()
		return
	}
	c.prReq, c.prCancel = "", nil
	c.prMu.Unlock()
	cancel()
}
