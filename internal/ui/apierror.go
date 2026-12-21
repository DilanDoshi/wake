package ui

// A turn that failed on the API - an expired login, a rejected key, an overload
// - surfaces as a fleet-level pop-up and a remembered "needs re-auth" mark, not
// as agent speech in the transcript. observe routes core.KindAPIError here
// before the fold, the way it routes a rate-limit event to ratelimit.go, so the
// synthetic error frame never reaches the room, a DM, or a roster turn line.
//
// The mark is what /reauth reads to restart the affected sessions in place (see
// reauth.go). A shared OAuth token expires for the whole fleet at once, so
// several sessions land here together and the operator recovers them without
// killing the fleet - which, before this, was the only way out. Root cause and
// the upstream bug: docs/notes/bugs.md.

import (
	"fmt"
	"slices"
	"strings"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// apiErrored marks the failed session and pops a notice naming the recovery. It
// is the whole of what a KindAPIError does now: like rateLimited, the event
// never reaches a transcript or the fleet, because it is infrastructure failing
// rather than the model speaking.
//
// A usage limit is only pinned: the quota resets on its own and the same process
// answers again, so a mark for /reauth or a park would cost a restart for nothing.
// The API only says it to a login it knows, so it is also proof the login works.
// An unreachable API is only pinned too, and proves nothing: the daemon resumes
// the agent once the connection is back. Any other failed turn - a rejected
// request - is only told: the next send retries it, and a pin is for a
// condition that stands.
func (a App) apiErrored(sessionID string, ev core.Event) App {
	msg := apiErrorFallback
	if ev.Text != "" {
		msg = ev.Text
	}
	who := sessionID
	if agent, ok := a.fleet.Agent(sessionID); ok && agent.Name != "" {
		who = agentPrefix + agent.Name
	}
	switch ev.Notice {
	case core.NoticeTurnFailed:
		notice.Report(turnFailedFormat, who, msg)
	case core.NoticeUsageLimit:
		said := fmt.Sprintf(usageLimitFormat, who, msg)
		notice.Report("%s", said)
		return a.clearAuthFailed(sessionID).apiAnswered(sessionID).pinAPIError(sessionID, stuckPin{msg: msg, said: said, format: usageLimitFormat})
	case core.NoticeAPIUnreachable:
		said := fmt.Sprintf(unreachableFormat, who, msg)
		notice.Report("%s", said)
		return a.pinAPIError(sessionID, stuckPin{msg: msg, said: said, format: unreachableFormat})
	case core.NoticeAPIError:
		if agent, ok := a.fleet.Agent(sessionID); ok && agent.login.envVar() != "" {
			said := a.envCredentialText(who, agent.login)
			notice.Report("%s", said)
			return a.pinAPIError(sessionID, stuckPin{msg: msg, said: said, login: agent.login, standing: true})
		}
		said := fmt.Sprintf(apiErrorFormat, who, msg, reauthVerb)
		if a.signIn.out {
			// /reauth restarts a session onto a login, and there is none yet: the
			// pin (signin.go) names the way in, so the notice says only what failed.
			said = fmt.Sprintf(turnFailedFormat, who, msg)
		}
		notice.Report("%s", said)
		return a.markAuthFailed(sessionID).bumpAuthRetries(sessionID).pinAPIError(sessionID, stuckPin{msg: msg, said: said})
	}
	return a
}

const (
	// apiErrorFallback stands in when the frame carried no message, so the
	// notice still says which agent needs attention rather than nothing.
	apiErrorFallback = "the API rejected a turn"

	// apiErrorFormat is who, what the API said, and the command that recovers
	// it - /reauth while the session runs, /resume once it is parked.
	apiErrorFormat = "%s: %s — %s to bring it back"

	// apiAwaitFormat is a session parked for a failing API, which wakes itself;
	// the tail says on what (apirecover.go).
	apiAwaitFormat = "%s: %s — parked; %s"

	// usageLimitFormat is a usage limit: nothing to run - the daemon resumes the
	// agent itself (internal/daemon/usagelimit.go).
	usageLimitFormat = "%s: %s — Wake resumes it at the reset, or when you sign in to another account"

	// unreachableFormat is an API that never answered: nothing to run - the
	// daemon resumes the agent itself (internal/daemon/unreachable.go).
	unreachableFormat = "%s: %s — Wake resumes it when the connection is back"

	// turnFailedFormat is any other failed turn: who, and what the API said.
	turnFailedFormat = "%s: %s"
)

// pinAPIError keeps a session's failure on the notice row until it recovers:
// a usage limit or a dead login stops the agent until a reset or a wake, and a
// linger would let that fact go while it is still true. See noticelinger.go.
func (a App) pinAPIError(id string, pin stuckPin) App {
	next := make(map[string]stuckPin, len(a.notices.stuck)+1)
	for held, p := range a.notices.stuck {
		next[held] = p
	}
	next[id] = pin
	a.notices.stuck = next
	return a
}

// unpinAPIError drops a session a healthy turn has proved recovered, and the
// timed notice that announced its failure if nothing has been reported since.
func (a App) unpinAPIError(id string) App {
	pin, held := a.notices.stuck[id]
	if !held {
		return a
	}
	if n, ok := notice.Latest(); ok && n.Text == pin.said {
		notice.ClearIf(n.Seq)
	}
	next := make(map[string]stuckPin, len(a.notices.stuck))
	for other, p := range a.notices.stuck {
		if other != id {
			next[other] = p
		}
	}
	a.notices.stuck = next
	return a
}

// reconciledPins reads recovery off a fleet report: a pinned session seen parked
// (a fleet row, or after a reattach only the park book) and then live again was
// resumed, by this window or any other, onto a fresh process - so its mark goes
// with its pin and notice, or this window's /reauth would park the new process.
// /reauth's park alone does not unpin - it is the step before a resume. A usage
// limit or an unreachable API is not lifted by a new process, so only a turn that
// goes through unpins it.
func (a App) reconciledPins() App {
	if len(a.notices.stuck) == 0 {
		return a
	}
	inBook := make(map[string]bool, len(a.fleet.Parked()))
	for _, s := range a.fleet.Parked() {
		inBook[s.ID] = true
	}
	next := make(map[string]stuckPin, len(a.notices.stuck))
	var resumed []string
	for id, p := range a.notices.stuck {
		agent, ok := a.fleet.Agent(id)
		switch {
		case inBook[id] || (ok && agent.State == rpc.StateParked):
			p.parked = true
		case ok && agent.State != rpc.StateEnded && p.parked && p.format == "" && !p.standing:
			resumed = append(resumed, id)
		}
		next[id] = p
	}
	a.notices.stuck = next
	for _, id := range resumed {
		a = a.clearAuthFailed(id).unpinAPIError(id)
	}
	return a
}

// pinnedNotice is the row under every timed notice: a claude that is not signed
// in (signin.go), the cause every agent's "Not logged in" shares, else the first
// stuck session by name and a count of the rest. A session the fleet no longer
// holds, or one that ended, has nothing to recover and pins nothing.
func (a App) pinnedNotice() string {
	if a.signIn.out {
		return signInPin
	}
	var stuck []Agent
	for id := range a.notices.stuck {
		if agent, ok := a.fleet.Agent(id); ok && agent.State != rpc.StateEnded {
			stuck = append(stuck, agent)
		}
	}
	if len(stuck) == 0 {
		return ""
	}
	slices.SortFunc(stuck, func(x, y Agent) int { return strings.Compare(x.Name, y.Name) })
	first, pin := stuck[0], a.notices.stuck[stuck[0].ID]
	who := agentPrefix + first.Name
	var text string
	tail, wakes := a.apiParkTail(first.ID)
	switch {
	case pin.standing:
		text = a.envCredentialText(who, pin.login)
	case wakes && first.State == rpc.StateParked:
		text = fmt.Sprintf(apiAwaitFormat, who, pin.msg, tail)
	case first.State == rpc.StateParked:
		text = fmt.Sprintf(apiErrorFormat, who, pin.msg, resumeVerb)
	case pin.format != "":
		text = fmt.Sprintf(pin.format, who, pin.msg)
	default:
		text = fmt.Sprintf(apiErrorFormat, who, pin.msg, reauthVerb)
	}
	if more := len(stuck) - 1; more > 0 {
		text += fmt.Sprintf(" · +%d more", more)
	}
	return text
}

// markAuthFailed adds one session to the copy-on-write set /reauth reads.
// awaitingQuit's shape, for its reason: the map is shared by value, so a fold
// that changes it writes a fresh one.
func (a App) markAuthFailed(id string) App {
	next := make(map[string]struct{}, len(a.authFailed)+1)
	for held := range a.authFailed {
		next[held] = struct{}{}
	}
	next[id] = struct{}{}
	a.authFailed = next
	return a
}

// authRetryParkAttempt is how many 401s Wake rides out before it auto-parks the
// session. One or two can still recover (the token refreshes on a later attempt),
// so Wake surfaces from the first but does not kill the process until the login is
// clearly dead - which is what ends Claude Code's ~5-min retry hang. See bugs.md.
const authRetryParkAttempt = 3

// bumpAuthRetries counts one 401 for a session, copy-on-write like markAuthFailed.
func (a App) bumpAuthRetries(id string) App {
	next := make(map[string]int, len(a.authFailRetries)+1)
	for held, n := range a.authFailRetries {
		next[held] = n
	}
	next[id]++
	a.authFailRetries = next
	return a
}

// autoParkStalled parks every auth-failed session that has 401'd enough times to
// be a dead login rather than a blip. It is derived after a frame fold the way
// beat is: observe returns only App and a park is a write, so the
// command cannot be issued from the fold. The parking guard makes it fire once
// per session; the count and mark clear on recovery, a wake, or /reauth.
//
// Its candidate set is authFailedLive (reauth.go), so a session the fleet has no
// row for - never registered, or dropped on an ending - and a parked or ended
// one are excluded there: a park of an id nothing owns pollutes state nothing
// ever clears. And a blocked agent is refused here as parkTarget and reauth
// refuse one - a park closes stdin, and a permission ask that dies that way reads
// as a deny nobody made and survives the wake.
func (a App) autoParkStalled() (App, tea.Cmd) {
	var frames []rpc.Frame
	for _, id := range a.authFailedLive() {
		if a.authFailRetries[id] < authRetryParkAttempt {
			continue
		}
		if _, parking := a.parking[id]; parking {
			continue
		}
		if a.blockedAgent(id) {
			continue
		}
		a = a.awaitingPark(id).parkedForAPI(id)
		frames = append(frames, rpc.Frame{Kind: rpc.FramePark, SessionID: id})
	}
	if len(frames) == 0 {
		return a, nil
	}
	return a, a.write(parkFailed, frames...)
}

// clearedAuthFailedOn drops an auth-failed mark the moment the session proves the
// login works again: model output - prose, a tool call, thinking - which a failed
// turn never produces; its synthetic frame is the KindAPIError observe routed away.
// Claude's own reply to a local command (LocalCommand, e.g. /context) ran no
// inference and works on a dead login, so it proves nothing. Without it a mark
// outlived the failure, and a later /reauth re-parked a session that had already
// recovered. The fleet shares one login, so the same output is the auto-wake's proof.
func (a App) clearedAuthFailedOn(sessionID string, ev core.Event) App {
	if ev.ModelOutput() {
		return a.clearAuthFailed(sessionID).unpinAPIError(sessionID).apiAnswered(sessionID)
	}
	return a
}

// clearAuthFailed drops one session from the set. The three ways a mark stops
// describing a session all reach it: /reauth acting on it (reauth.go), a healthy
// turn (clearedAuthFailedOn), and a wake (wakeArrived) - so a stale mark cannot
// make a later /reauth re-park an already-recovered agent.
func (a App) clearAuthFailed(id string) App {
	if _, held := a.authFailed[id]; !held {
		return a
	}
	next := make(map[string]struct{}, len(a.authFailed))
	for held := range a.authFailed {
		if held != id {
			next[held] = struct{}{}
		}
	}
	a.authFailed = next
	if _, counted := a.authFailRetries[id]; counted {
		nextN := make(map[string]int, len(a.authFailRetries))
		for held, n := range a.authFailRetries {
			if held != id {
				nextN[held] = n
			}
		}
		a.authFailRetries = nextN
	}
	return a
}
