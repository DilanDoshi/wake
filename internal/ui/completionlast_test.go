package ui

// The room's leading `@` menu puts the agent this window last messaged first
// (the owner's 2026-12-02 ask, lastmessaged.go). What counts as messaging is
// lastmessaged_test.go's; these tests set the memory and read the menu.

import (
	"slices"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	lastOrch  = "cg-orch"
	lastMerge = "cg-merge-agent"
	lastMgr   = "manager-harbor"
)

// lastStatus is a fleet in roster order - alex, bob, cg-orch, cg-merge-agent,
// carol on team backend and the manager - with states overriding the idle ones.
func lastStatus(states map[string]string) *rpc.Status {
	state := func(id string) string {
		if s, ok := states[id]; ok {
			return s
		}
		return rpc.StateIdle
	}
	return &rpc.Status{Running: true, Teams: []string{"backend"}, ManagerClaude: lastMgr, Sessions: []rpc.SessionStatus{
		{ID: "s1", Name: "alex", State: state("s1")},
		{ID: "s2", Name: "bob", State: state("s2")},
		{ID: "s3", Name: lastOrch, State: state("s3")},
		{ID: "s4", Name: lastMerge, State: state("s4")},
		{ID: "s5", Name: "carol", Team: "backend", State: state("s5")},
		{ID: "m1", Name: core.ManagerName, State: state("m1")},
	}}
}

func lastRoom(t *testing.T) App {
	t.Helper()
	return newRoomApp(t).withSize(200, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: lastStatus(nil)})
}

// afterMessaging is the room once this window has messaged id.
func (a App) afterMessaging(id string) App {
	a.lastMessaged = id
	return a
}

// agentOffers is the names half of the open menu: the agents, then the teams and
// the broadcast, with the file paths the `@` also offers left off.
func agentOffers(a App) []string {
	c := a.completion
	return slices.Clone(c.offers[:min(len(c.names), len(c.offers))])
}

func offersLess(offers []string, drop string) []string {
	return slices.DeleteFunc(slices.Clone(offers), func(o string) bool { return o == drop })
}

// A bare `@` has the last agent messaged first and the cursor on it, so ↵ or ⇥
// picks it; everything else keeps the order it had, the teams and `@all` last.
func TestABareAtOffersTheAgentLastMessagedFirstWithTheCursorOnIt(t *testing.T) {
	base := agentOffers(lastRoom(t).withDraft("@"))
	if base[0] == "@"+lastMerge {
		t.Fatalf("the baseline already opens on %s: the fixture proves nothing", base[0])
	}

	a := lastRoom(t).afterMessaging("s4").withDraft("@")
	got := agentOffers(a)

	want := slices.Concat([]string{"@" + lastMerge}, offersLess(base, "@"+lastMerge))
	if !slices.Equal(got, want) {
		t.Errorf("a bare @ offers %v, want the last agent messaged first and the rest as before: %v", got, want)
	}
	if a.completion.cursor != 0 {
		t.Errorf("the cursor is on row %d, want 0: ↵ must take the agent just messaged", a.completion.cursor)
	}
	if tail := got[len(got)-3:]; !slices.Equal(tail, []string{"@backend", "@" + core.NoTeamName, "@" + core.BroadcastName}) {
		t.Errorf("the offers end %v: the teams, @none and @all stay behind the agents", tail)
	}
}

// With a prefix typed it moves above its siblings: `@cg` offers cg-merge-agent
// above cg-orch once it was the last one messaged.
func TestAMatchingPrefixBringsTheLastAgentMessagedAboveItsSiblings(t *testing.T) {
	base := agentOffers(lastRoom(t).withDraft("@cg"))
	if want := []string{"@" + lastOrch, "@" + lastMerge}; !slices.Equal(base, want) {
		t.Fatalf("the baseline is %v, want %v: the fixture proves nothing", base, want)
	}
	got := agentOffers(lastRoom(t).afterMessaging("s4").withDraft("@cg"))
	if want := []string{"@" + lastMerge, "@" + lastOrch}; !slices.Equal(got, want) {
		t.Errorf("@cg offers %v, want %v", got, want)
	}
}

// An agent the typed prefix does not match leaves the list as it was.
func TestAPrefixTheLastAgentMessagedDoesNotMatchLeavesTheOrderAlone(t *testing.T) {
	for _, typed := range []string{"@al", "@b", "@car", "@zz"} {
		base := agentOffers(lastRoom(t).withDraft(typed))
		got := agentOffers(lastRoom(t).afterMessaging("s4").withDraft(typed))
		if !slices.Equal(got, base) {
			t.Errorf("%s offers %v after messaging %s, want %v as before", typed, got, lastMerge, base)
		}
	}
}

// Only a live agent moves: a parked one, or one that ended, leaves today's order,
// and one woken again comes back to the top - a park does not forget it.
func TestAnAgentThatIsNotLiveLeavesTheOrderAlone(t *testing.T) {
	for _, state := range []string{rpc.StateParked, rpc.StateEnded} {
		a := lastRoom(t).afterMessaging("s4")
		a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: lastStatus(map[string]string{"s4": state})}).withDraft("@")
		quiet := lastRoom(t)
		quiet = quiet.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: lastStatus(map[string]string{"s4": state})}).withDraft("@")

		if got, want := agentOffers(a), agentOffers(quiet); !slices.Equal(got, want) {
			t.Errorf("%s: a bare @ offers %v, want %v as with nobody messaged", state, got, want)
		}
	}

	a := lastRoom(t).afterMessaging("s4")
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: lastStatus(map[string]string{"s4": rpc.StateParked})}).withDraft("@")
	a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: lastStatus(nil)})
	if got := agentOffers(a); got[0] != "@"+lastMerge {
		t.Errorf("after a wake the menu opens on %s, want %s back on top", got[0], "@"+lastMerge)
	}
}

// A name typed in full still goes first among the names, so ↵ on it leaves it as
// typed rather than completing to a longer sibling that was messaged last.
func TestAWordTypedInFullBeatsTheAgentLastMessaged(t *testing.T) {
	a := newRoomApp(t).withSize(200, 40).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{
		Running: true,
		Sessions: []rpc.SessionStatus{
			{ID: "s1", Name: "cg", State: rpc.StateIdle},
			{ID: "s2", Name: lastMerge, State: rpc.StateIdle},
		},
	}})
	a = a.afterMessaging("s2").withDraft("@cg")

	if got := agentOffers(a); got[0] != "@cg" {
		t.Fatalf("@cg typed in full offers %v, want @cg first", got)
	}
	if _, _, took := a.enterCompletes(); took {
		t.Error("↵ on @cg typed in full completed to another name instead of leaving it")
	}
}

// Only the room's leading mention reorders: a `@` in the middle of prose, and a
// conversation's own menu, keep today's order.
func TestOnlyTheRoomsLeadingMentionIsReordered(t *testing.T) {
	prose := "fix this @cg"
	base := lastRoom(t).withDraft(prose)
	got := lastRoom(t).afterMessaging("s4").withDraft(prose)
	if !slices.Equal(got.completion.offers, base.completion.offers) {
		t.Errorf("a mention inside prose offers %v, want %v as before", got.completion.offers, base.completion.offers)
	}

	dm := func(a App) App { return a.WithOpenDM("s1", "alex").withDraft("@cg") }
	inDM := dm(lastRoom(t).afterMessaging("s4"))
	if inDM.focus == "" {
		t.Fatal("the conversation is not focused: this test would read the room")
	}
	if want := dm(lastRoom(t)); !slices.Equal(inDM.completion.offers, want.completion.offers) {
		t.Errorf("a conversation's menu offers %v, want %v as before", inDM.completion.offers, want.completion.offers)
	}
}

// The memory is an id and the name is read when the menu is built, so a rename
// shows the new name and nothing else changes.
func TestARenamedAgentIsOfferedUnderItsCurrentName(t *testing.T) {
	st := lastStatus(nil)
	st.Sessions[3].Name = "cg-merger"
	a := lastRoom(t).afterMessaging("s4").applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: st}).withDraft("@cg")

	if got := agentOffers(a); got[0] != "@cg-merger" {
		t.Errorf("@cg offers %v after the rename, want @cg-merger first", got)
	}
}

// The manager is on the roster under its drawn name and moves like any agent;
// parked, it does not.
func TestTheManagerIsOfferedFirstUnderItsDrawnNameWhenMessagedLast(t *testing.T) {
	if got := agentOffers(lastRoom(t).afterMessaging("m1").withDraft("@")); got[0] != "@"+lastMgr {
		t.Errorf("a bare @ offers %v, want @%s first", got, lastMgr)
	}
	a := lastRoom(t).afterMessaging("m1").applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: lastStatus(map[string]string{"m1": rpc.StateParked})}).withDraft("@")
	if got := agentOffers(a); got[0] == "@"+lastMgr {
		t.Errorf("a parked manager still leads the menu: %v", got)
	}
}
