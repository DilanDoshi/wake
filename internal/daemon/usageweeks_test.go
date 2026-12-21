package daemon

// Each model's own week, kept across readings that leave its line out.

import (
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestAModelsWeekStandsWhileItsWindowRunsAndLapsesAtItsReset(t *testing.T) {
	reset := time.Unix(1792883400, 0)
	week := func(name string, p int) core.ModelWeek {
		return core.ModelWeek{Name: name, PlanWindow: core.PlanWindow{Percent: p, Resets: reset}}
	}
	before := reset.Add(-time.Hour)
	held := mergeWeeks(nil, []core.ModelWeek{week("Fable", 1), week("Opus", 5)}, before)
	held = mergeWeeks(held, []core.ModelWeek{week("Opus", 7)}, before)
	if len(held) != 2 || held[0].Name != "Fable" || held[0].Percent != 1 || held[1].Percent != 7 {
		t.Fatalf("weeks = %+v, want Fable kept and Opus moved", held)
	}
	drawn := weeksAt(held, reset)
	if !drawn[0].Lapsed || !drawn[1].Lapsed || held[0].Lapsed {
		t.Fatalf("at the reset: %+v (held %+v), want the copies lapsed", drawn, held)
	}
	// A reading after the reset that no longer names one drops it.
	if after := mergeWeeks(held, []core.ModelWeek{week("Opus", 0)}, reset.Add(time.Minute)); len(after) != 1 || after[0].Name != "Opus" {
		t.Fatalf("weeks = %+v, want Fable's lapsed window dropped", after)
	}
	var none []rpc.ModelUsage
	if got := weeksAt(none, reset); got != nil {
		t.Fatalf("weeksAt(nil) = %+v", got)
	}
}
