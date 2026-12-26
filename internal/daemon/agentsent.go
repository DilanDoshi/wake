package daemon

import "time"

// What Wake has written to one agent's stdin and whether it reached claude: the
// owed-turn ledger the liveness policy in agent.go reads, and the write that
// failed. Split out of agent.go, which holds the judgement itself.

// noteSent records that Wake asked for a turn, which is what makes a later
// silence mean something. It reports whether a turn was already owed, which is
// what unsent needs if the write then fails.
func (a *agent) noteSent() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	was := a.owed
	if !was {
		a.owedAt = time.Now()
	}
	a.owed = true
	return was
}

// unsent takes back noteSent after a write that failed: nothing reached claude,
// so only a turn owed before it - a type-ahead's earlier one - is still owed.
func (a *agent) unsent(was bool) {
	if was {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.owed = false
}

// noteUnreachable records that a write to this agent's stdin failed.
//
// This is the second half of the liveness policy, and the faster half: it is
// evidence rather than a timer. A write that fails on a session nobody stopped
// is the shape of an agent that exited while something it spawned kept its
// stdout, leaving the pump parked in Scan with Err() nil and Events() open. No
// amount of waiting would have told anyone; one failed write says so at once.
//
// **It is enough to report and deliberately not enough to reclaim.** EPIPE says
// stdin has no reader, which is not the same as the process being gone - and
// the gap between those two is a live agent's process group. lostProcess is the
// caller that may kill, and it is the one that asks the OS first. See its
// header; the two must not drift, because this comment said "proof" while that
// one said "not proof" for exactly one revision.
//
// A session Wake stopped is excluded, because a write failing after stop is
// what stop means.
func (a *agent) noteUnreachable(err error) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ended || a.unreachable != nil || a.stopped {
		return false
	}
	a.unreachable = err
	return true
}
