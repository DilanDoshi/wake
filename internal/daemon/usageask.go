package daemon

// /usage's question: what the daemon holds, at once, then claude's own /usage
// from a one-shot (core.UsageCommand), answering every window that asked while
// it ran. Asked only when the menu opens, so nothing runs on a timer.

import (
	"context"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// What the menu says when there is no fresh reading.
const (
	noPlanProblem     = "this login has no plan limits (API key, or signed out)"
	noUsageProblem    = "no running agent's claude offers /usage"
	usageOffProblem   = "claude's /usage took a model turn, so this daemon runs it no more"
	usageFailProblem  = "claude did not answer its /usage"
	usageShapeProblem = "claude's /usage reply is a shape this build cannot read"
)

// defaultUsageDeadline bounds one run: the recorded ones answer in 5 to 10 s.
const defaultUsageDeadline = 30 * time.Second

// usageDeadline is a var only so tests can compress it.
var usageDeadline = defaultUsageDeadline

var errUsageShape = errors.New(usageShapeProblem)

// planRun is the run in flight, who waits on it, and what the last one said
// beyond the book's windows. Its lock is taken before s.mu or any a.mu and never
// while holding one.
type planRun struct {
	mu      sync.Mutex
	running bool
	off     bool // a run took a model turn, so this daemon runs no more
	waiting []*client
	models  []rpc.ModelUsage
	readAt  time.Time
	problem string
}

// askUsage answers one window's FrameUsage at once, joining the run in flight or
// starting one off the dispatch goroutine; the reply when it ends follows. Each
// frame is enqueued under b.mu so the first cannot arrive after the second.
func (s *server) askUsage(ctx context.Context, c *client) {
	agents := s.agentUsage()
	b := &s.planRun
	b.mu.Lock()
	defer b.mu.Unlock()
	start := false
	switch {
	case b.running:
	case b.off:
		b.problem = usageOffProblem
	case !s.advertised(core.UsageVerb): // sent to the one-shot, and required of an agent first
		b.problem = noUsageProblem
	default:
		b.running, b.problem, start = true, "", true
	}
	if b.running && !slices.Contains(b.waiting, c) {
		b.waiting = append(b.waiting, c)
	}
	c.enqueue(s.usageFrame(agents))
	if start {
		s.start(func() { s.finishUsage(s.readUsage(ctx)) })
	}
}

// readUsage runs the one-shot and reads its reply, which is never logged: it
// names the operator's own sessions.
func (s *server) readUsage(ctx context.Context) (core.PlanReading, error) {
	ev, err := s.oneShotReply(ctx, usageDeadline, core.UsageCommand, slashPrefix+core.UsageVerb)
	if err != nil {
		logf("wake: could not read claude's /usage: %v", err)
		return core.PlanReading{}, err
	}
	r, ok := core.PlanFromReply(ev.Text, time.Now())
	if !ok {
		logf("wake: could not read claude's /usage: %v", errUsageShape)
		return core.PlanReading{}, errUsageShape
	}
	return r, nil
}

// finishUsage keeps what the run read, answers everyone who waited, and pushes
// the session reading to the roster's bar when it moved.
func (s *server) finishUsage(r core.PlanReading, err error) {
	now := time.Now()
	changed := err == nil && s.usage.read(r, now)
	agents := s.agentUsage()
	b := &s.planRun
	b.mu.Lock()
	b.running = false
	b.off = b.off || errors.Is(err, errModelTurn)
	b.problem = usageProblem(r, err)
	if err == nil {
		b.models = modelLimits(r.Models, now)
		if !r.NoPlan {
			b.readAt = now
		}
	}
	f := s.usageFrame(agents)
	for _, c := range b.waiting {
		c.enqueue(f)
	}
	b.waiting = nil
	b.mu.Unlock()
	if changed {
		s.pushStatus()
	}
}

// usageFrame is the reply as things stand. The caller holds s.planRun.mu.
func (s *server) usageFrame(agents []rpc.AgentUsage) rpc.Frame {
	b := &s.planRun
	return rpc.Frame{Kind: rpc.FrameUsageReply, Usage: &rpc.UsageReport{Agents: agents, Plan: rpc.PlanReport{
		Session: s.usage.report(), Week: s.usage.weekly(limitClock()), Models: b.models,
		ReadAt: b.readAt, Checking: b.running, Problem: b.problem,
	}}}
}

// usageProblem is why a finished run left no fresh reading, "" for none.
func usageProblem(r core.PlanReading, err error) string {
	switch {
	case err == nil && r.NoPlan:
		return noPlanProblem
	case err == nil:
		return ""
	case errors.Is(err, errModelTurn):
		return usageOffProblem
	case errors.Is(err, errUsageShape):
		return usageShapeProblem
	}
	return usageFailProblem
}

// modelLimits is each model's own weekly limit as the menu draws it.
func modelLimits(weeks []core.ModelWeek, now time.Time) []rpc.ModelUsage {
	var out []rpc.ModelUsage
	for _, m := range weeks {
		out = append(out, rpc.ModelUsage{Name: m.Name, SessionUsage: planReadingOf(m.PlanWindow, now)})
	}
	return out
}

// agentUsage is each live agent's turns and tokens. A parked agent is not listed.
func (s *server) agentUsage() []rpc.AgentUsage {
	s.mu.Lock()
	agents := make([]*agent, 0, len(s.agents))
	for _, a := range s.agents {
		agents = append(agents, a)
	}
	s.mu.Unlock()
	var out []rpc.AgentUsage
	for _, a := range agents {
		if a.isParked() {
			continue
		}
		if u, ok := s.spend.report(a.id); ok {
			out = append(out, u)
		}
	}
	return out
}
