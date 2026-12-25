package ui

// Every agent this window has messaged that matches what is typed leads the room's
// leading `@` menu, newest first, in main chat and in a team's chat alike (the
// owner's 2026-12-22 ruling on lastmessaged.go). What counts as messaging is
// lastmessaged_test.go's; these tests set the list and read the menu.

import (
	"slices"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// newestMessaged is the agent this window messaged last, or "" before the first.
func newestMessaged(a App) string {
	if len(a.messaged) == 0 {
		return ""
	}
	return a.messaged[0]
}

// The orchestrators' fleet, in roster order: two bench implementers, the bench
// merge agent and its orchestrator, tst-orch, a tst implementer and the manager.
// bench-orch and tst-orch are on team orchestrators.
const (
	recentImp1   = "bench-imp-4483"
	recentImp2   = "bench-imp-5535"
	recentMerge  = "bench-merge-agent"
	recentBench  = "bench-orch"
	recentTst    = "tst-orch"
	recentTstImp = "tst-imp-7133"
)

func recentStatus(states map[string]string) *rpc.Status {
	state := func(id string) string {
		if s, ok := states[id]; ok {
			return s
		}
		return rpc.StateIdle
	}
	return &rpc.Status{Running: true, Teams: []string{"orchestrators"}, ManagerClaude: lastMgr, Sessions: []rpc.SessionStatus{
		{ID: "r1", Name: recentImp1, State: state("r1")},
		{ID: "r2", Name: recentImp2, State: state("r2")},
		{ID: "r3", Name: recentMerge, State: state("r3")},
		{ID: "r4", Name: recentBench, Team: "orchestrators", State: state("r4")},
		{ID: "r5", Name: recentTst, Team: "orchestrators", State: state("r5")},
		{ID: "r6", Name: recentTstImp, State: state("r6")},
		{ID: "m1", Name: core.ManagerName, State: state("m1")},
	}}
}

// recentPanes is the fleet drawn in main chat and in the orchestrators' chat, each
// with a way to put it in a state.
var recentPanes = map[string]func(*testing.T, map[string]string) App{
	"main chat": func(t *testing.T, states map[string]string) App {
		t.Helper()
		return newRoomApp(t).withSize(200, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: recentStatus(states)})
	},
	"team chat": func(t *testing.T, states map[string]string) App {
		t.Helper()
		a := newRoomApp(t).withSize(200, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: recentStatus(states)})
		return a.openInNewPane(teamChatID("orchestrators"), "orchestrators")
	},
}

// offersFor types draft into a pane with no draft and reads the agents it offers.
func offersFor(a App, draft string) []string { return agentOffers(a.clearDraft().withDraft(draft)) }

// tellsAgents sends one `@name hi` after another from the pane holding the keys.
func tellsAgents(t *testing.T, a App, names ...string) App {
	t.Helper()
	for _, name := range names {
		a = loopEnter(a.clearDraft().withDraft("@" + name + " hi"))
	}
	return a
}

// Messaging an agent that matches what is typed and then one that does not leaves
// the first leading: `@be` offers the bench agent messaged above the roster.
func TestTheLastAgentMessagedThatMatchesWhatIsTypedLeads(t *testing.T) {
	for name, pane := range recentPanes {
		t.Run(name, func(t *testing.T) {
			a := pane(t, nil)
			base := offersFor(a, "@be")
			if base[0] != "@"+recentImp1 {
				t.Fatalf("the baseline opens on %s: the fixture proves nothing", base[0])
			}
			a = tellsAgents(t, a, recentBench, recentTst)
			want := slices.Concat([]string{"@" + recentBench}, offersLess(base, "@"+recentBench))
			if got := offersFor(a, "@be"); !slices.Equal(got, want) {
				t.Errorf("`@be` offers %v after messaging %s then %s, want %v", got, recentBench, recentTst, want)
			}
		})
	}
}

// Every agent messaged that matches goes above the rest, newest first; the ones
// never messaged follow in the roster's order, and a bare `@` floats every live
// agent messaged by recency.
func TestEveryAgentMessagedThatMatchesFloatsNewestFirst(t *testing.T) {
	for name, pane := range recentPanes {
		t.Run(name, func(t *testing.T) {
			a := pane(t, nil)
			baseBe, baseAll := offersFor(a, "@be"), offersFor(a, "@")
			// The roster has the merge agent above bench-orch above tst-orch: the newest
			// first is the opposite, so roster order among the messaged cannot pass.
			if i, j := slices.Index(baseBe, "@"+recentMerge), slices.Index(baseBe, "@"+recentBench); i < 0 || j < 0 || i > j {
				t.Fatalf("the roster offers %v: the fixture proves nothing about recency", baseBe)
			}
			a = tellsAgents(t, a, recentMerge, recentTst, recentBench)

			wantBe := slices.Concat([]string{"@" + recentBench, "@" + recentMerge}, offersLess(offersLess(baseBe, "@"+recentMerge), "@"+recentBench))
			if got := offersFor(a, "@be"); !slices.Equal(got, wantBe) {
				t.Errorf("`@be` offers %v, want %v", got, wantBe)
			}
			first := []string{"@" + recentBench, "@" + recentTst, "@" + recentMerge}
			wantAll := slices.Clone(first)
			for _, offer := range baseAll {
				if !slices.Contains(first, offer) {
					wantAll = append(wantAll, offer)
				}
			}
			if got := offersFor(a, "@"); !slices.Equal(got, wantAll) {
				t.Errorf("a bare @ offers %v, want %v", got, wantAll)
			}
		})
	}
}

// Messaging an agent again brings it back to the front, once.
func TestMessagingAnAgentAgainMovesItToTheFrontOnce(t *testing.T) {
	a := App{}.withMessaged("r1").withMessaged("r2").withMessaged("r3").withMessaged("r1")
	if want := []string{"r1", "r3", "r2"}; !slices.Equal(a.messaged, want) {
		t.Errorf("the list is %v, want %v", a.messaged, want)
	}
	if b := a.withMessaged(""); !slices.Equal(b.messaged, a.messaged) {
		t.Errorf("a draft that messaged no one changed the list to %v", b.messaged)
	}
}

// A parked agent never floats: it keeps its place among the agents never messaged,
// and the next most recent live match leads.
func TestAParkedAgentIsNeverFloated(t *testing.T) {
	for name, pane := range recentPanes {
		t.Run(name, func(t *testing.T) {
			parked := map[string]string{"r3": rpc.StateParked}
			a := pane(t, nil)
			a = tellsAgents(t, a, recentBench, recentMerge)
			a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: recentStatus(parked)})

			quiet := pane(t, parked)
			base := offersFor(quiet, "@be")
			want := slices.Concat([]string{"@" + recentBench}, offersLess(base, "@"+recentBench))
			got := offersFor(a, "@be")
			if !slices.Equal(got, want) {
				t.Errorf("`@be` offers %v with %s parked, want %s first and %s in its roster place: %v", got, recentMerge, recentBench, recentMerge, want)
			}

			woken := a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: recentStatus(nil)})
			if got := offersFor(woken, "@be"); got[0] != "@"+recentMerge {
				t.Errorf("woken again, %s is not back on top of %v", recentMerge, got)
			}
		})
	}
}

// The list follows an agent a wake re-keyed, in the place it held, and a
// conversation already in it keeps its newer place.
func TestTheListFollowsAnAgentAWakeReKeyedInPlace(t *testing.T) {
	for _, tc := range []struct {
		ids      []string
		from, to string
		want     []string
	}{
		{[]string{"s2", "s1", "s3"}, "s1", "c1", []string{"s2", "c1", "s3"}},
		{[]string{"s1", "s2"}, "s1", "c1", []string{"c1", "s2"}},
		{[]string{"s2", "c1", "s1"}, "s1", "c1", []string{"s2", "c1"}},
		{[]string{"s1", "s2", "c1"}, "s1", "c1", []string{"c1", "s2"}},
		{[]string{"s2", "s3"}, "s1", "c1", []string{"s2", "s3"}},
	} {
		if got := rekeyedMessaged(tc.ids, tc.from, tc.to); !slices.Equal(got, tc.want) {
			t.Errorf("%v with %s as %s is %v, want %v", tc.ids, tc.from, tc.to, got, tc.want)
		}
	}

	fresh(t)
	a := NewRoomApp(newRecorder(t), Stream{}, seedOf(
		rpc.SessionStatus{ID: "s1", Name: "alex", State: rpc.StateParked, Conversation: "c1"},
		rpc.SessionStatus{ID: "s2", Name: "bob", State: rpc.StateIdle},
	)).withSize(200, 40)
	a = a.withMessaged("s1").withMessaged("s2")
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: seedOf(
		rpc.SessionStatus{ID: "c1", Name: "alex", State: rpc.StateIdle, PID: 4242},
		rpc.SessionStatus{ID: "s2", Name: "bob", State: rpc.StateIdle},
	)})
	if want := []string{"s2", "c1"}; !slices.Equal(a.messaged, want) {
		t.Errorf("the list is %v after the wake re-keyed s1 to c1, want %v", a.messaged, want)
	}
}

// The list never holds more than a fleet can run: the oldest let go first.
func TestTheListHoldsNoMoreThanAFleetCanRun(t *testing.T) {
	a := App{}
	ids := make([]string, 0, rpc.MaxAgentsCeiling+3)
	for i := range rpc.MaxAgentsCeiling + 3 {
		id := "s" + string(rune('A'+i%26)) + string(rune('a'+i/26))
		ids = append(ids, id)
		a = a.withMessaged(id)
	}
	if got := len(a.messaged); got != rpc.MaxAgentsCeiling {
		t.Fatalf("the list holds %d agents, want %d", got, rpc.MaxAgentsCeiling)
	}
	want := slices.Clone(ids[len(ids)-rpc.MaxAgentsCeiling:])
	slices.Reverse(want)
	if !slices.Equal(a.messaged, want) {
		t.Errorf("the list keeps %v, want the newest %d, newest first: %v", a.messaged, rpc.MaxAgentsCeiling, want)
	}
}

// A copy of the window does not share its list: withMessaged builds a new one, even
// when the new list is as long as the old (messaging one already in it).
func TestMessagingNeverChangesTheListAnEarlierCopyHolds(t *testing.T) {
	before := App{}.withMessaged("r1").withMessaged("r2")
	again := before.withMessaged("r1")
	more := again.withMessaged("r3")
	for _, tc := range []struct {
		name string
		got  []string
		want []string
	}{
		{"the earlier window's", before.messaged, []string{"r2", "r1"}},
		{"the window messaging r1 again", again.messaged, []string{"r1", "r2"}},
		{"the window messaging r3 after", more.messaged, []string{"r3", "r1", "r2"}},
	} {
		if !slices.Equal(tc.got, tc.want) {
			t.Errorf("%s list is %v, want %v", tc.name, tc.got, tc.want)
		}
	}
}

// floated moves each name it is given to the head in the order given, one place per
// name: a name two rows share keeps its other row, and one nothing holds adds none.
func TestFloatedMovesOnePlacePerNameAndAddsNone(t *testing.T) {
	for _, tc := range []struct{ names, first, want []string }{
		{[]string{"a", "b", "c"}, nil, []string{"a", "b", "c"}},
		{[]string{"a", "b", "c"}, []string{"c", "a"}, []string{"c", "a", "b"}},
		{[]string{"a", "x", "x", "b"}, []string{"x"}, []string{"x", "a", "x", "b"}},
		{[]string{"a", "x", "x", "b"}, []string{"x", "x"}, []string{"x", "x", "a", "b"}},
		{[]string{"a", "b"}, []string{"z", "b"}, []string{"b", "a"}},
	} {
		if got := floated(tc.names, tc.first); !slices.Equal(got, tc.want) {
			t.Errorf("floated(%v, %v) is %v, want %v", tc.names, tc.first, got, tc.want)
		}
	}
}

// The typed prefix is matched without regard to case, as before: `@BE` floats what
// `@be` does.
func TestAMixedCasePrefixFloatsTheSameAgents(t *testing.T) {
	a := tellsAgents(t, recentPanes["main chat"](t, nil), recentBench, recentMerge)
	want := offersFor(a, "@be")
	if want[0] != "@"+recentMerge || want[1] != "@"+recentBench {
		t.Fatalf("`@be` offers %v: the staging proves nothing", want)
	}
	for _, typed := range []string{"@BE", "@Be", "@bE"} {
		if got := offersFor(a, typed); !slices.Equal(got, want) {
			t.Errorf("%s offers %v, want %v as `@be` does", typed, got, want)
		}
	}
}

// A name typed in full still goes first, ahead of every agent messaged, so ↵ leaves it
// as typed.
func TestAWordTypedInFullBeatsEveryAgentMessaged(t *testing.T) {
	a := newRoomApp(t).withSize(200, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{
		Running: true,
		Sessions: []rpc.SessionStatus{
			{ID: "s1", Name: "cg", State: rpc.StateIdle},
			{ID: "s2", Name: lastMerge, State: rpc.StateIdle},
			{ID: "s3", Name: lastOrch, State: rpc.StateIdle},
		},
	}})
	a = a.withMessaged("s2").withMessaged("s3")
	want := []string{"@cg", "@" + lastOrch, "@" + lastMerge}
	if got := offersFor(a, "@cg"); !slices.Equal(got, want) {
		t.Errorf("@cg typed in full offers %v, want it first and the agents messaged newest first behind it: %v", got, want)
	}
}
