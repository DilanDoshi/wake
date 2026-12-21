package core

import (
	"reflect"
	"testing"
)

// lastSpend is the last result's per-model tokens in a recorded stream.
func lastSpend(t *testing.T, path string) []ModelSpend {
	t.Helper()
	var out []ModelSpend
	for _, dl := range decodeFixture(t, path) {
		if dl.Kind == KindTurnEnd && dl.Session != nil && dl.Session.Spend != nil {
			out = dl.Session.Spend
		}
	}
	return out
}

// A result's modelUsage is claude's total for the conversation, subagents
// included: this turn's own result.usage says 320 output tokens and this says
// 2,123 (subagent-nested.jsonl).
func TestAResultCarriesEachModelsTokensForTheConversation(t *testing.T) {
	got := lastSpend(t, "../../testdata/stream/subagent-nested.jsonl")
	want := []ModelSpend{{Model: "claude-haiku-5-5", Input: 16, Output: 2123, CacheWrite: 31784, CacheRead: 75234}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("spend = %+v, want %+v", got, want)
	}
}

// A conversation that has run no model names none: /usage's own result and a
// /clear's carry an empty modelUsage.
func TestAResultWithNoModelUsageCarriesNoSpend(t *testing.T) {
	if got := lastSpend(t, "../../testdata/stream/usage-nologin.jsonl"); got != nil {
		t.Fatalf("spend = %+v, want none", got)
	}
}

func TestSpendIsSortedByModel(t *testing.T) {
	got := modelSpend(map[string]wireModel{"z-model": {Output: 1}, "a-model": {Output: 2}})
	if len(got) != 2 || got[0].Model != "a-model" || got[1].Model != "z-model" {
		t.Fatalf("spend = %+v, want a-model then z-model", got)
	}
}

// claude writes a conversation's totals into its transcript when it ends; the
// last one is what a resume or a fork restores (cost-state.jsonl).
func TestTheLastCostStateIsTheConversationsTotal(t *testing.T) {
	var got []ModelSpend
	for _, line := range fixtureLines(t, "../../testdata/transcript/cost-state.jsonl") {
		if spend, ok := DecodeCostState([]byte(line)); ok {
			got = spend
		}
	}
	want := []ModelSpend{{Model: "claude-sonnet-5-5", Input: 6, Output: 16, CacheWrite: 678, CacheRead: 7715}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cost state = %+v, want %+v", got, want)
	}
}

func TestOnlyACostStateRecordIsATotal(t *testing.T) {
	for _, line := range []string{
		`{"type":"assistant","modelUsage":{"m":{"outputTokens":1}},"text":"cost-state"}`,
		`{"type":"cost-state","modelUsage":{}}`,
		`not json "cost-state"`,
	} {
		if spend, ok := DecodeCostState([]byte(line)); ok {
			t.Errorf("DecodeCostState(%s) = %+v, true; want false", line, spend)
		}
	}
}
