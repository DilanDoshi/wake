package daemon

// Retrying a login's resume that reached a process still on the old login
// (BUG-64, the owner's 2026-11-07 go).
//
// Claude's config file names the new account before every running claude has
// taken the new login: a resume sent the moment the account changes can find the
// login not written yet ("Not logged in", 2026-10-21) or the process still
// holding the old account's token (its limit again, 2026-11-06). Either way the
// turn fails for want of time, not because the new account is limited, so the
// daemon tries again a few times on its one timer before leaving the stop to its
// reset or the next login. decisions.md (2026-11-07) holds the numbers' evidence.

import (
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// loginRetries are the waits before each retry, after the failure before it:
// past the ten seconds a process held the old login on 2026-11-06, then a
// minute, then five - still under the six minutes after which a hand-sent
// continue worked. A var only so tests can run them at their own pace.
var loginRetries = []time.Duration{15 * time.Second, time.Minute, 5 * time.Minute}

// loginTry is a resume a login made: the reset of the stop it answered, and how
// many retries came before it. The zero value is any other resume.
type loginTry struct {
	made  bool
	reset time.Time
	tries int
}

// failed is the stop a login's resume leaves when its turn fails the way a
// process still on the old login fails - "Not logged in", or the limit it
// answered, naming the same reset - with the next retry armed while any is left.
// The stop's account is the one signed in now, so only a further login resumes
// it early. Any other failure is the turn's own.
func (l loginTry) failed(notice core.Notice, reset, now time.Time, account core.Account) (usageStop, bool) {
	if !l.made {
		return usageStop{}, false
	}
	switch notice {
	case core.NoticeAPIError:
	case core.NoticeUsageLimit:
		if !reset.Equal(l.reset) {
			return usageStop{}, false // the new account's own limit
		}
	default:
		return usageStop{}, false
	}
	stop := usageStop{at: now, account: account, tries: l.tries + 1}
	if l.reset.After(now) {
		stop.reset = l.reset
	}
	if stop.tries <= len(loginRetries) {
		stop.retry = now.Add(loginRetries[stop.tries-1])
	}
	return stop, true
}

// loginNotReady is the word that the failure ev, which noteLimit judged at now,
// was a login's resume reaching a process that cannot take the new login yet: the
// try that failed, how many there are, and the wait before the next - zero once
// none is left. The stop noteLimit re-armed is the proof: it carries that instant.
func (a *agent) loginNotReady(ev core.Event, now time.Time) (core.Event, bool) {
	if ev.Kind != core.KindAPIError || ev.Subagent != nil {
		return core.Event{}, false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.limit.tries == 0 || !a.limit.at.Equal(now) {
		return core.Event{}, false
	}
	var wait time.Duration
	if !a.limit.retry.IsZero() {
		wait = a.limit.retry.Sub(now)
	}
	retry := &core.APIRetry{Attempt: a.limit.tries, Max: len(loginRetries), Delay: wait}
	return core.Event{Kind: core.KindSystem, Notice: core.NoticeLoginNotReady, Retry: retry}, true
}
