package daemon

// What each agent has used, in memory and nowhere else: claude's running total
// per conversation, off each result's modelUsage, which claude restores across a
// resume and empties at a /clear. Asked by /usage (usageask.go).

import (
	"bufio"
	"cmp"
	"io"
	"os"
	"slices"
	"sync"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// spendBook keys turns and conversations by agent, and a fork's inheritance by
// conversation, which a wake does not move. Its own lock: fanOut notes under no
// other.
type spendBook struct {
	mu        sync.Mutex
	turns     map[string]int
	convs     map[string]map[string][]core.ModelSpend
	inherited map[string][]core.ModelSpend
}

// note folds a result: its turn, unless it was a local command's, and the
// conversation's running total. A total only grows.
func (b *spendBook) note(agentID string, ev core.Event) {
	if ev.Kind != core.KindTurnEnd {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !ev.LocalCommand {
		if b.turns == nil {
			b.turns = map[string]int{}
		}
		b.turns[agentID]++
	}
	if ev.Session == nil || len(ev.Session.Spend) == 0 {
		return
	}
	if b.convs == nil {
		b.convs = map[string]map[string][]core.ModelSpend{}
	}
	// One conversation is one agent's: a /resume takes it from whoever held it.
	for other, held := range b.convs {
		if other != agentID {
			delete(held, ev.SessionID)
		}
	}
	if b.convs[agentID] == nil {
		b.convs[agentID] = map[string][]core.ModelSpend{}
	}
	b.convs[agentID][ev.SessionID] = mergeSpend(b.convs[agentID][ev.SessionID], ev.Session.Spend, largest)
}

// move files an agent's figures under the id a wake brought it back as.
func (b *spendBook) move(from, to string) {
	if from == to {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if n, ok := b.turns[from]; ok {
		b.turns[to] += n
		delete(b.turns, from)
	}
	if held, ok := b.convs[from]; ok {
		if b.convs[to] == nil {
			b.convs[to] = map[string][]core.ModelSpend{}
		}
		for conv, spend := range held {
			b.convs[to][conv] = mergeSpend(b.convs[to][conv], spend, largest)
		}
		delete(b.convs, from)
	}
}

// forget drops an ended agent's turns and conversations: nothing lists it, and
// a resume of one of them starts from claude's total for that one alone.
func (b *spendBook) forget(agentID string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	delete(b.turns, agentID)
	delete(b.convs, agentID)
}

// inherit records what a fork's conversation opened with, which is its source's.
func (b *spendBook) inherit(conversation string, spend []core.ModelSpend) {
	if spend == nil {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.inherited == nil {
		b.inherited = map[string][]core.ModelSpend{}
	}
	b.inherited[conversation] = spend
}

// report is one agent's turns and tokens, false for one that has none.
func (b *spendBook) report(agentID string) (rpc.AgentUsage, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var total []core.ModelSpend
	for conv, spend := range b.convs[agentID] {
		total = mergeSpend(total, without(spend, b.inherited[conv]), sum)
	}
	turns := b.turns[agentID]
	if turns == 0 && len(total) == 0 {
		return rpc.AgentUsage{}, false
	}
	return rpc.AgentUsage{SessionID: agentID, Turns: turns, Spend: total}, true
}

// How two totals of one model combine, field by field.
func sum(a, b int) int     { return a + b }
func largest(a, b int) int { return max(a, b) }

// mergeSpend is a new list of held and next combined model by model, sorted by
// model.
func mergeSpend(held, next []core.ModelSpend, combine func(a, b int) int) []core.ModelSpend {
	byModel := make(map[string]core.ModelSpend, len(held)+len(next))
	for _, m := range held {
		byModel[m.Model] = m
	}
	for _, n := range next {
		h := byModel[n.Model]
		byModel[n.Model] = core.ModelSpend{
			Model: n.Model, Input: combine(h.Input, n.Input), Output: combine(h.Output, n.Output),
			CacheWrite: combine(h.CacheWrite, n.CacheWrite), CacheRead: combine(h.CacheRead, n.CacheRead),
		}
	}
	out := make([]core.ModelSpend, 0, len(byModel))
	for _, m := range byModel {
		out = append(out, m)
	}
	slices.SortFunc(out, func(a, b core.ModelSpend) int { return cmp.Compare(a.Model, b.Model) })
	return out
}

// without is spend less what base holds of each of its models, never below zero.
func without(spend, base []core.ModelSpend) []core.ModelSpend {
	out := slices.Clone(spend)
	for i, m := range out {
		if j := slices.IndexFunc(base, func(b core.ModelSpend) bool { return b.Model == m.Model }); j >= 0 {
			b := base[j]
			out[i] = core.ModelSpend{
				Model: m.Model, Input: max(m.Input-b.Input, 0), Output: max(m.Output-b.Output, 0),
				CacheWrite: max(m.CacheWrite-b.CacheWrite, 0), CacheRead: max(m.CacheRead-b.CacheRead, 0),
			}
		}
	}
	return out
}

// inheritedSpend is the source conversation's total as claude wrote it within
// the first size bytes of its transcript: what a fork taken then restored. nil
// for no transcript or no record.
func inheritedSpend(conversation string, size int64) []core.ModelSpend {
	path, ok := transcriptPath(conversation)
	if !ok {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		logf("wake: could not read what a fork of %s inherited: %v", conversation, err)
		return nil
	}
	defer func() { _ = f.Close() }()
	br := bufio.NewReader(io.NewSectionReader(f, 0, size))
	var out []core.ModelSpend
	for {
		line, err := readTranscriptLine(br)
		if spend, ok := core.DecodeCostState(line); ok {
			out = spend
		}
		if err != nil {
			return out
		}
	}
}

// carrySpend keeps a launch's figures right: a wake files them under the id it
// came back as, and a fork - new, or resumed by a daemon that did not take it -
// takes its source's total off, read off their transcripts behind the launch.
func (s *server) carrySpend(a, replaces *agent, cfg core.Config) {
	switch {
	case replaces != nil:
		s.spend.move(replaces.id, cfg.SessionID)
	case cfg.ForkFrom != "":
		s.start(func() { s.spend.inherit(cfg.SessionID, inheritedSpend(cfg.ForkFrom, a.forkBytes)) })
	case cfg.ResumeFrom != "":
		s.start(func() { s.spend.inherit(cfg.ResumeFrom, forkedInheritance(cfg.ResumeFrom)) })
	}
}

// forkSourceScanLines bounds the search for a fork's derivation record, which
// claude writes among a transcript's first lines.
const forkSourceScanLines = 64

// forkedInheritance is what claude restores into a resumed conversation that was
// a fork: its source's last total within the records the fork copied, which it
// keeps under the same uuids. nil for no fork, or a source that is gone.
func forkedInheritance(conversation string) []core.ModelSpend {
	path, ok := transcriptPath(conversation)
	if !ok {
		return nil
	}
	source, ok := forkSourceOf(path)
	if !ok {
		return nil
	}
	sourcePath, ok := transcriptPath(source)
	if !ok {
		return nil
	}
	copied, err := uuidsAt(path)
	if err != nil {
		logf("wake: could not read what fork %s inherited: %v", conversation, err)
		return nil
	}
	f, err := os.Open(sourcePath)
	if err != nil {
		logf("wake: could not read what fork %s inherited: %v", conversation, err)
		return nil
	}
	defer func() { _ = f.Close() }()
	return lastCostWithin(f, copied)
}

// forkSourceOf is the conversation path's transcript says it was forked from.
func forkSourceOf(path string) (string, bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false
	}
	defer func() { _ = f.Close() }()
	br := bufio.NewReader(f)
	for range forkSourceScanLines {
		line, err := readTranscriptLine(br)
		if source, ok := core.DecodeForkSource(line); ok {
			return source, true
		}
		if err != nil {
			break
		}
	}
	return "", false
}

func uuidsAt(path string) (map[string]bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	return recordUUIDs(f)
}

// lastCostWithin is the source's total as it stood where the copy ends: the last
// cost-state before the first message after the copied ones that was not copied.
// A note claude adds beside a turn may not be copied, so it ends nothing.
func lastCostWithin(r io.Reader, copied map[string]bool) []core.ModelSpend {
	br := bufio.NewReader(r)
	var last, atCopy []core.ModelSpend
	inCopy := false
	for {
		line, err := readTranscriptLine(br)
		if spend, ok := core.DecodeCostState(line); ok {
			last = spend
			if inCopy {
				atCopy = last
			}
		} else if n, ok := core.DecodeTranscriptNode(line); ok && n.UUID != "" {
			switch {
			case copied[n.UUID]:
				inCopy, atCopy = true, last
			case n.IsMessage():
				inCopy = false
			}
		}
		if err != nil {
			return atCopy
		}
	}
}
