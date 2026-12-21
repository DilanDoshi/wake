package daemon

// What each agent has used: claude's running total per conversation, turns
// counted, a fork's inheritance taken off.

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const spendModel = "claude-sonnet-5-5"

// spendResult is a result on conversation conv whose running total is out
// output tokens of spendModel.
func spendResult(conv string, out int) core.Event {
	return core.Event{Kind: core.KindTurnEnd, SessionID: conv, Session: &core.SessionFacts{
		Spend: []core.ModelSpend{{Model: spendModel, Output: out}},
	}}
}

func output(t *testing.T, b *spendBook, agent string) (turns, out int) {
	t.Helper()
	got, ok := b.report(agent)
	if !ok {
		return 0, 0
	}
	for _, m := range got.Spend {
		out += m.Output
	}
	return got.Turns, out
}

// claude's figure is a running total, so the latest replaces the one before.
func TestTheBookKeepsClaudesLatestTotalForAConversation(t *testing.T) {
	var b spendBook
	b.note(idAlpha, spendResult(idAlpha, 4))
	b.note(idAlpha, spendResult(idAlpha, 9))
	if turns, out := output(t, &b, idAlpha); turns != 2 || out != 9 {
		t.Fatalf("turns %d output %d, want 2 and 9", turns, out)
	}
}

// A /clear starts a conversation that claude counts from nothing, and what the
// one before spent is still this agent's.
func TestAClearKeepsWhatTheConversationBeforeItSpent(t *testing.T) {
	var b spendBook
	b.note(idAlpha, spendResult(idAlpha, 9))
	b.note(idAlpha, spendResult(idBeta, 2))
	if _, out := output(t, &b, idAlpha); out != 11 {
		t.Fatalf("output %d, want 9 + 2", out)
	}
}

// A total only grows: a figure lower than the held one (a process killed before
// claude wrote its record) does not take tokens back.
func TestATotalNeverGoesBackwards(t *testing.T) {
	var b spendBook
	b.note(idAlpha, spendResult(idAlpha, 9))
	b.note(idAlpha, spendResult(idAlpha, 3))
	if _, out := output(t, &b, idAlpha); out != 9 {
		t.Fatalf("output %d, want 9", out)
	}
}

// A local command's result (the daemon's /model probe, /context) carries the
// total and runs no turn.
func TestALocalCommandIsNoTurn(t *testing.T) {
	var b spendBook
	probe := spendResult(idAlpha, 4)
	probe.LocalCommand = true
	b.note(idAlpha, probe)
	if turns, out := output(t, &b, idAlpha); turns != 0 || out != 4 {
		t.Fatalf("turns %d output %d, want 0 and 4", turns, out)
	}
}

// A fork opens with the source's total, which is the source's to count.
func TestAForkCountsOnlyWhatItSpentItself(t *testing.T) {
	var b spendBook
	b.inherit(idBeta, []core.ModelSpend{{Model: spendModel, Output: 9}})
	b.note(idBeta, spendResult(idBeta, 12))
	if _, out := output(t, &b, idBeta); out != 3 {
		t.Fatalf("output %d, want 12 - 9", out)
	}
}

// A wake after a /clear files the agent under its new conversation's id, and
// its earlier figures go with it.
func TestAWakeMovesTheBookToTheNewID(t *testing.T) {
	var b spendBook
	b.note(idAlpha, spendResult(idAlpha, 9))
	b.move(idAlpha, idBeta)
	b.note(idBeta, spendResult(idBeta, 2))
	if turns, out := output(t, &b, idBeta); turns != 2 || out != 11 {
		t.Fatalf("turns %d output %d, want 2 and 11", turns, out)
	}
	if _, ok := b.report(idAlpha); ok {
		t.Fatal("the old id still has figures")
	}
}

// One conversation is one agent's: a /resume of a conversation another agent
// still holds figures for moves them to the resumer, counted once.
func TestAConversationIsCountedByOneAgent(t *testing.T) {
	var b spendBook
	b.note(idGamma, spendResult(idAlpha, 9))
	b.note(idGamma, spendResult(idGamma, 2))
	b.note(idAlpha, spendResult(idAlpha, 12))
	_, first := output(t, &b, idGamma)
	_, second := output(t, &b, idAlpha)
	if first != 2 || second != 12 {
		t.Fatalf("the two agents hold %d and %d, want 2 and 12", first, second)
	}
}

func TestAForgottenAgentHoldsNothing(t *testing.T) {
	var b spendBook
	b.note(idAlpha, spendResult(idAlpha, 9))
	b.forget(idAlpha)
	if got, ok := b.report(idAlpha); ok {
		t.Fatalf("report = %+v after forgetting", got)
	}
}

func TestAnAgentWithNothingIsNotReported(t *testing.T) {
	var b spendBook
	b.note(idAlpha, core.Event{Kind: core.KindAssistantText, SessionID: idAlpha})
	if got, ok := b.report(idAlpha); ok {
		t.Fatalf("report = %+v, want none", got)
	}
}

// Every model is counted on its own, in the order claude's ids sort.
func TestTheReportNamesEachModel(t *testing.T) {
	var b spendBook
	ev := spendResult(idAlpha, 4)
	ev.Session.Spend = append(ev.Session.Spend, core.ModelSpend{Model: "a-model", Input: 1, CacheRead: 2, CacheWrite: 3})
	b.note(idAlpha, ev)
	got, _ := b.report(idAlpha)
	want := rpc.AgentUsage{SessionID: idAlpha, Turns: 1, Spend: []core.ModelSpend{
		{Model: "a-model", Input: 1, CacheRead: 2, CacheWrite: 3},
		{Model: spendModel, Output: 4},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("report = %+v, want %+v", got, want)
	}
}

// A fork's inheritance is the source's total as it stood when the fork was
// taken: the last record within that many bytes of its transcript.
func TestInheritedSpendIsTheSourcesRecordAsItStoodAtTheFork(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "transcript", "cost-state.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	projects := t.TempDir()
	t.Setenv("WAKE_PROJECTS", projects)
	dir := filepath.Join(projects, "-tmp-p")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, idAlpha+".jsonl"), raw, 0o600); err != nil {
		t.Fatal(err)
	}
	first := indexAfter(raw, `"type":"cost-state"`)
	for _, tc := range []struct {
		name string
		size int64
		out  int
	}{{"the whole file", int64(len(raw)), 16}, {"as far as the first record", int64(first), 8}, {"before any record", 10, 0}} {
		got := inheritedSpend(idAlpha, tc.size)
		out := 0
		for _, m := range got {
			out += m.Output
		}
		if out != tc.out {
			t.Errorf("%s: output %d, want %d", tc.name, out, tc.out)
		}
	}
	if got := inheritedSpend(idBeta, 100); got != nil {
		t.Errorf("a source with no transcript inherited %+v", got)
	}
}

// indexAfter is the offset just past the line holding marker.
func indexAfter(raw []byte, marker string) int {
	at := bytes.Index(raw, []byte(marker))
	return at + bytes.IndexByte(raw[at:], '\n') + 1
}

// A source that went on after the fork has later totals; the fork carries only
// the one that stood where its copy ends, a record it did not copy aside.
func TestAForkedTotalStopsWhereTheCopyEnds(t *testing.T) {
	record := func(uuid string) string { return `{"type":"user","uuid":"` + uuid + `"}` }
	cost := func(out string) string {
		return `{"type":"cost-state","modelUsage":{"claude-sonnet-5-5":{"outputTokens":` + out + `}}}`
	}
	system := `{"type":"system","subtype":"turn_duration","uuid":"not-copied-note"}`
	source := strings.Join([]string{record("abandoned"), record("a"), cost("8"), record("b"), system, cost("16"),
		record("after-the-fork"), cost("99")}, "\n") + "\n"
	got := lastCostWithin(strings.NewReader(source), map[string]bool{"a": true, "b": true})
	if len(got) != 1 || got[0].Output != 16 {
		t.Fatalf("inherited = %+v, want 16", got)
	}
}
