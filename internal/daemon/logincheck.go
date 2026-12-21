package daemon

// Waiting for the new login to read before a login's resume (the owner's
// 2026-12-21 report, BUG-83).
//
// Claude's config file names the new account before the login's credentials can
// be taken by the agents' own claude, up to 43 s before on 2026-12-21: a
// "continue" written at that write fails "Not logged in" on the spot (50 ms, no
// request made), and the room has already said "resumed". So the daemon asks
// claude, in the agents' environment, whether the login reads, before it writes
// the one "continue" a login makes, and while the answer is "not signed in" it
// looks again on the resume goroutine's one timer. It is a few 50 ms processes
// for the whole fleet, only while a login's resume is waiting and never more
// than len(loginWaits) per login: Claude's credentials are not always a file
// the config watch could wait on (the keychain's write moves nothing), and
// whatever it cannot answer ends the wait, so BUG-64's retries
// (loginretry.go) remain the backstop. decisions.md (2026-12-21).

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// loginWaits are the waits after each look that finds the login not signed in:
// 2, 4, 8 and 16 s, so there are four looks and 30 s in all, past which the
// "continue" goes out without another look. A var only so tests can run them at
// their own pace.
var loginWaits = []time.Duration{2 * time.Second, 4 * time.Second, 8 * time.Second, 16 * time.Second}

// authDeadline bounds one look: claude answers in about 50 ms, so one still going
// after this is hung, not slow. A var only so tests can compress it.
var authDeadline = 5 * time.Second

// loginState is what claude says of the sign-in the agents run under.
type loginState uint8

const (
	// loginUnknown is every answer that is not one: no claude, a deadline, a claude
	// too old for the command, a shape this build cannot read. The resume goes on.
	loginUnknown loginState = iota
	loginReads
	loginUnread
)

// askLogin runs `claude auth status --json` as the agents' environment would see
// it, beside the socket - a directory Wake owns, as every one-shot runs. A
// signed-out claude exits non-zero and still prints its answer, so the answer is
// read whatever the exit was.
func (s *server) askLogin() loginState {
	ctx, cancel := s.boundedByDaemon(context.Background(), authDeadline)
	defer cancel()
	var out capped
	cmd := core.AuthStatusCommand(ctx, filepath.Dir(s.socket), s.noEnvCredentials.Load())
	cmd.Stdout = &out
	err := cmd.Run()
	endGroup(cmd)
	st, ok := core.DecodeAuthStatus(out.buf.String())
	var exited *exec.ExitError
	switch {
	case !ok:
		if err != nil && !errors.As(err, &exited) {
			logf("wake: could not ask whether the new login reads: %v", err)
		}
		return loginUnknown
	case st.LoggedIn:
		return loginReads
	default:
		return loginUnread
	}
}

// resumeWhenLoginReads resumes each stop whose login the one look finds readable
// or cannot judge, and sets the others to look again after the next wait. A stop
// that has waited out every wait is resumed without a look: nothing it could say
// would change that.
func (s *server) resumeWhenLoginReads(stops map[*agent]heldStop) {
	asking := map[*agent]heldStop{}
	for a, stop := range stops {
		if stop.looks >= len(loginWaits) {
			s.resumeAfterLogin(a, stop)
			continue
		}
		asking[a] = stop
	}
	if len(asking) == 0 {
		return
	}
	state, now := s.askLogin(), limitClock()
	if s.ending() { // a look the daemon's end cut short is no answer to act on
		return
	}
	for a, stop := range asking {
		if state != loginUnread {
			s.resumeAfterLogin(a, stop)
			continue
		}
		wait := loginWaits[stop.looks]
		logf("wake: session %s: the new login is not signed in yet (look %d of %d); looking again in %v", a.id, stop.looks+1, len(loginWaits), wait)
		a.waitForLogin(stop.at, now.Add(wait))
	}
}

// resumeAfterLogin writes the one "continue" a login makes.
func (s *server) resumeAfterLogin(a *agent, stop heldStop) {
	s.resume(a, stop.at, "its usage limit, on a login to another account", loginTry{made: true, reset: stop.reset})
}

// ending reports the daemon being stopped, by a quit or a signal.
func (s *server) ending() bool {
	select {
	case <-s.quit:
		return true
	case <-s.done:
		return true
	default:
		return false
	}
}

// resumeLooks looks again for every login a resume waits on whose look is due,
// one look for all of them. A wait whose login is no longer the one it waited on -
// the limited account signed in again, or none - is over, and the stop is left to
// its next login or its reset. The config file is read only when a look is due.
func (s *server) resumeLooks(now time.Time) {
	var (
		due     map[*agent]heldStop
		account core.Account
		read    bool
	)
	for a, stop := range s.limited() {
		if stop.look.IsZero() || now.Before(stop.look) || !stop.ready {
			continue
		}
		if !read {
			account, read = signedIn(), true
		}
		if account == (core.Account{}) || account == stop.account {
			a.endLoginWait(stop.at)
			continue
		}
		if due == nil {
			due = map[*agent]heldStop{}
		}
		due[a] = stop
	}
	s.resumeWhenLoginReads(due)
}

// waitForLogin records that the stop that hit at looked and found the login not
// signed in, and when it looks again. A newer login supersedes a BUG-64 retry the
// last one armed: its count starts over, as a login's resume starts it, and the
// retry would otherwise write a "continue" the look is holding back.
func (a *agent) waitForLogin(at, look time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.limit.at.Equal(at) {
		a.limit.looks++
		a.limit.look = look
		a.limit.retry, a.limit.tries = time.Time{}, 0
	}
}

// endLoginWait forgets the looks of the stop that hit at.
func (a *agent) endLoginWait(at time.Time) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.limit.at.Equal(at) {
		a.limit.looks, a.limit.look = 0, time.Time{}
	}
}
