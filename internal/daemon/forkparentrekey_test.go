package daemon

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

// BUG-119. A fork's ParentID is the id of the row it was cut from, which never
// changes, and a wake after a /clear files that row under its conversation
// instead. The report must name the parent where it is now, or a window attached
// after the wake finds no row under the fork's ParentID and draws no `forked from`.
var (
	idKitFork   = testSessionID("d44d")
	idLeeFork   = testSessionID("e55e")
	idTheaPlain = testSessionID("f66f")
	idDeltaConv = testSessionID("a77a")
)

// liveFork is a running fork of parent: a row that holds the parent's id as it
// was when the fork was cut.
func liveFork(t *testing.T, s *server, id, name, parent string) *agent {
	t.Helper()
	if _, err := s.names.claim(name); err != nil {
		t.Fatalf("claim %q: %v", name, err)
	}
	f := newAgent(id, name, "dev", t.TempDir(), parent, core.NewSession(core.Config{SessionID: id}), func() {})
	if !s.register(f) {
		t.Fatalf("fork %s could not be put in the fleet", id)
	}
	return f
}

// wokenAs is what a wake of was files in its place: a new row under conv.
func wokenAs(was *agent, conv string) *agent {
	return newAgent(conv, was.name, "dev", was.dir, "", core.NewSession(core.Config{SessionID: conv}), func() {})
}

// parentOf is the ParentID a window attached right now is told for one session.
func parentOf(s *server, id string) string {
	for _, row := range s.fleet().Sessions {
		if row.ID == id {
			return row.ParentID
		}
	}
	return "<no row>"
}

// A wake that re-keys the parent moves its forks' ParentID with it.
func TestAForksParentIsReportedUnderTheConversationItsParentWasWokenOnto(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	fork := liveFork(t, s, idKitFork, "kit", idAlpha)
	clearTo(was, idAlpha, idBeta)

	if got := parentOf(s, fork.id); got != idAlpha {
		t.Fatalf("before the wake the fork's parent is %s, want the row it was cut from, %s", got, idAlpha)
	}
	if !s.replaceParked(wokenAs(was, idBeta), was) {
		t.Fatal("the wake could not take the row")
	}
	if got := parentOf(s, fork.id); got != idBeta {
		t.Errorf("after the wake the fork's parent is %s, want the conversation its parent is filed under, %s: "+
			"a window attached now finds no row under it and draws no `forked from`", got, idBeta)
	}
}

// A second /clear and wake moves it on again.
func TestAForksParentFollowsEveryWakeThatReKeysIt(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	fork := liveFork(t, s, idKitFork, "kit", idAlpha)

	clearTo(was, idAlpha, idBeta)
	first := wokenAs(was, idBeta)
	if !s.replaceParked(first, was) {
		t.Fatal("the first wake could not take the row")
	}
	first.markParked()
	clearTo(first, idBeta, idGamma)
	if !s.replaceParked(wokenAs(first, idGamma), first) {
		t.Fatal("the second wake could not take the row")
	}
	if got := parentOf(s, fork.id); got != idGamma {
		t.Errorf("after two wakes the fork's parent is %s, want the newest conversation, %s", got, idGamma)
	}
}

// A wake that fails to start puts the old row back, and the fork's parent goes back with it.
func TestAFailedWakeLeavesTheForksParentWhereItWas(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	fork := liveFork(t, s, idKitFork, "kit", idAlpha)
	clearTo(was, idAlpha, idBeta)
	woken := wokenAs(was, idBeta)

	if !s.replaceParked(woken, was) {
		t.Fatal("the wake could not take the row")
	}
	s.withdraw(woken, was, nil)
	if got := parentOf(s, fork.id); got != idAlpha {
		t.Errorf("a failed wake left the fork's parent at %s, want the row that is back, %s", got, idAlpha)
	}
}

// A wake that keeps the id (nothing was cleared), a fork of another agent and a
// session nobody forked all report what they always did.
func TestAWakeThatKeepsItsIdMovesNoParent(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	other := parkedRow(t, s, idGamma, "sydney")
	fork := liveFork(t, s, idKitFork, "kit", idAlpha)
	ofOther := liveFork(t, s, idLeeFork, "lee", other.id)
	plain := parkedRow(t, s, idTheaPlain, "thea")

	if !s.replaceParked(wokenAs(was, idAlpha), was) {
		t.Fatal("the wake could not take the row")
	}
	for _, c := range []struct{ id, want string }{
		{fork.id, idAlpha}, {ofOther.id, other.id}, {plain.id, ""},
	} {
		if got := parentOf(s, c.id); got != c.want {
			t.Errorf("%s reports parent %q, want %q", c.id, got, c.want)
		}
	}

	// Another agent's re-key leaves unrelated forks alone.
	clearTo(other, idGamma, idBeta)
	if !s.replaceParked(wokenAs(other, idBeta), other) {
		t.Fatal("the other wake could not take the row")
	}
	if got := parentOf(s, fork.id); got != idAlpha {
		t.Errorf("another agent's re-key moved this fork's parent to %s", got)
	}
	if got := parentOf(s, ofOther.id); got != idBeta {
		t.Errorf("the other agent's fork reports parent %s, want %s", got, idBeta)
	}
}

// A failed wake whose old id was taken meanwhile does not put the old row back, so the
// fork's parent stays where the wake filed it: reading it as the id's new holder would
// name an agent that is not the one the fork was cut from.
func TestAFailedWakeWhoseOldIdWasTakenLeavesTheForksParentOffTheNewHolder(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	fork := liveFork(t, s, idKitFork, "kit", idAlpha)
	clearTo(was, idAlpha, idBeta)
	woken := wokenAs(was, idBeta)
	if !s.replaceParked(woken, was) {
		t.Fatal("the wake could not take the row")
	}
	holder := parkedRow(t, s, idAlpha, "sydney") // a /resume of the old conversation, say

	s.withdraw(woken, was, nil)
	if s.agents[idAlpha] != holder {
		t.Fatal("the failed wake put its old row over the id's new holder")
	}
	if got := parentOf(s, fork.id); got != idBeta {
		t.Errorf("the fork's parent reads %s, want %s: the id the wake left is another agent's now, and the row it moved to names nothing", got, idBeta)
	}
}

// The report rewrites its own copies: the agent keeps the edge it was cut with, which a
// woken fork carries as it was.
func TestAReportReadsTheMoveAndNeverWritesIt(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	fork := liveFork(t, s, idKitFork, "kit", idAlpha)
	clearTo(was, idAlpha, idBeta)
	if !s.replaceParked(wokenAs(was, idBeta), was) {
		t.Fatal("the wake could not take the row")
	}

	for i := 0; i < 2; i++ { // twice: the first report changed nothing it reads
		if got := parentOf(s, fork.id); got != idBeta {
			t.Errorf("report %d: the fork's parent is %s, want %s", i+1, got, idBeta)
		}
	}
	if got := fork.snapshot().ParentID; got != idAlpha {
		t.Errorf("the report wrote the agent's own edge: it holds %s, want the id it was cut from, %s", got, idAlpha)
	}
}

// A remembered ending says what the parent was when the fork ended: a fork that ends after
// its parent was re-keyed is remembered under the new id, one that ended before keeps the id
// it was cut from (nothing re-reads an ending).
func TestAnEndedForkIsRememberedWithItsParentAsItWasWhenItEnded(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	before := liveFork(t, s, idKitFork, "kit", idAlpha)
	after := liveFork(t, s, idLeeFork, "lee", idAlpha)
	s.retire(before)
	clearTo(was, idAlpha, idBeta)
	if !s.replaceParked(wokenAs(was, idBeta), was) {
		t.Fatal("the wake could not take the row")
	}
	s.retire(after)

	if got := parentOf(s, before.id); got != idAlpha {
		t.Errorf("the fork that ended before the wake is remembered with parent %s, want %s", got, idAlpha)
	}
	if got := parentOf(s, after.id); got != idBeta {
		t.Errorf("the fork that ended after the wake is remembered with parent %s, want %s", got, idBeta)
	}
}

// A fork woken after its parent was re-keyed carries its edge as it was and reports it
// through the move, so a fork parked and woken is no different from one that never was.
func TestAFormerlyParkedForkStillNamesItsReKeyedParent(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	fork := liveFork(t, s, idKitFork, "kit", idAlpha)
	fork.markParked()
	clearTo(was, idAlpha, idBeta)
	if !s.replaceParked(wokenAs(was, idBeta), was) {
		t.Fatal("the parent's wake could not take the row")
	}
	// launch hands a wake the edge of the row it replaces (park.go: a.parent).
	reborn := newAgent(fork.id, "kit", "dev", fork.dir, fork.parent, core.NewSession(core.Config{SessionID: fork.id}), func() {})
	if !s.replaceParked(reborn, fork) {
		t.Fatal("the fork's wake could not take the row")
	}
	if got := parentOf(s, reborn.id); got != idBeta {
		t.Errorf("the woken fork's parent is %s, want %s", got, idBeta)
	}
}

// An id a wake moved a row off is free again, and a session resumed under it is a different
// agent: its forks name it, not the row the wake moved. (A /resume of the old conversation
// registers under the old id, which nothing fences once the row has left it.)
func TestAForkOfARowThatReoccupiesAnOldIdNamesThatRowNotTheOneTheWakeMoved(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	older := liveFork(t, s, idKitFork, "kit", idAlpha)
	clearTo(was, idAlpha, idBeta)
	if !s.replaceParked(wokenAs(was, idBeta), was) {
		t.Fatal("the wake could not take the row")
	}
	holder := parkedRow(t, s, idAlpha, "sydney")
	newer := liveFork(t, s, idLeeFork, "lee", holder.id)

	if got := parentOf(s, older.id); got != idBeta {
		t.Errorf("the fork cut before the wake names %s, want the row the wake moved, %s", got, idBeta)
	}
	if got := parentOf(s, newer.id); got != idAlpha {
		t.Errorf("the fork of the row that now holds %s names %s: a fork cut from the holder is the holder's", idAlpha, got)
	}
}

// The edge an import carries is the id of the transcript it copied, which a wake never moved:
// it is reported as it is, and the import's own refusal still finds it.
func TestAnImportOfAnOldIdIsNotMovedWithTheRowThatOnceHeldIt(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	clearTo(was, idAlpha, idBeta)
	if !s.replaceParked(wokenAs(was, idBeta), was) {
		t.Fatal("the wake could not take the row")
	}
	imported := liveFork(t, s, idKitFork, "kit", idAlpha) // no row holds idAlpha: the source is a transcript on disk

	if got := parentOf(s, imported.id); got != idAlpha {
		t.Errorf("the import's source is reported as %s, want the transcript's id, %s", got, idAlpha)
	}
	err := s.explainHeldSource(idAlpha, errors.New("a process is still running"))
	if err == nil || !strings.Contains(err.Error(), "has already been imported, as @kit") {
		t.Errorf("a second import of the source is told %v, want the already-imported sentence", err)
	}
}

// A wake that fails for the row that reoccupies an old id undoes only its own move.
func TestAFailedWakeOfARowThatReoccupiesAnOldIdLeavesTheOriginalsForksAlone(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	older := liveFork(t, s, idKitFork, "kit", idAlpha)
	clearTo(was, idAlpha, idBeta)
	if !s.replaceParked(wokenAs(was, idBeta), was) {
		t.Fatal("the wake could not take the row")
	}
	holder := parkedRow(t, s, idAlpha, "sydney")
	woken := wokenAs(holder, idAlpha)
	if !s.replaceParked(woken, holder) {
		t.Fatal("the holder's wake could not take the row")
	}
	s.withdraw(woken, holder, nil)

	if got := parentOf(s, older.id); got != idBeta {
		t.Errorf("the holder's failed wake moved the original's fork to %s, want %s", got, idBeta)
	}
}

// A fork of a fork follows the middle row's own re-key, and the first fork's parent does not move with it.
func TestAForkOfAForkFollowsTheMiddleRowsOwnReKey(t *testing.T) {
	s := newServer(tempSocket(t))
	root := parkedRow(t, s, idAlpha, "alex")
	middle := liveFork(t, s, idKitFork, "kit", root.id)
	leaf := liveFork(t, s, idLeeFork, "lee", middle.id)
	clearTo(middle, idKitFork, idGamma)
	if !s.replaceParked(wokenAs(middle, idGamma), middle) {
		t.Fatal("the middle row's wake could not take the row")
	}

	if got := parentOf(s, leaf.id); got != idGamma {
		t.Errorf("the leaf's parent is %s, want the middle row where it is filed now, %s", got, idGamma)
	}
	if got := parentOf(s, idGamma); got != idAlpha {
		t.Errorf("the middle row's own parent is %s, want the root, %s", got, idAlpha)
	}
}

// A wake that fails undoes only its own move: another agent's forks keep the parent they were told.
func TestAFailedWakeLeavesAnotherAgentsMoveAlone(t *testing.T) {
	s := newServer(tempSocket(t))
	first := parkedRow(t, s, idAlpha, "alex")
	second := parkedRow(t, s, idGamma, "sydney")
	ofFirst := liveFork(t, s, idKitFork, "kit", first.id)
	clearTo(first, idAlpha, idBeta)
	if !s.replaceParked(wokenAs(first, idBeta), first) {
		t.Fatal("the first wake could not take the row")
	}
	clearTo(second, idGamma, idDeltaConv)
	failing := wokenAs(second, idDeltaConv)
	if !s.replaceParked(failing, second) {
		t.Fatal("the second wake could not take the row")
	}
	s.withdraw(failing, second, nil)

	if got := parentOf(s, ofFirst.id); got != idBeta {
		t.Errorf("another agent's failed wake moved this fork's parent to %s, want %s", got, idBeta)
	}
}

// A report reads each filing inside the lock that writes it, so wakes and reports at once
// are race-free (the race lane is what holds this: a read outside the lock is a data race).
func TestReportsAndWakesRunAtOnceWithoutARace(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	liveFork(t, s, idKitFork, "kit", idAlpha)
	clearTo(was, idAlpha, idBeta)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 200 {
			woken := wokenAs(was, idBeta)
			if s.replaceParked(woken, was) {
				s.withdraw(woken, was, nil)
			}
		}
	}()
	for {
		select {
		case <-done:
			return
		default:
			s.fleet()
		}
	}
}

// A fork cut from a row carries the id its argv names, and its parent being re-keyed does not
// change what a second import of that id is told: the fork is what holds it.
func TestAnImportRefusalStillNamesTheForkOfARowThatWasReKeyed(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	liveFork(t, s, idKitFork, "kit", idAlpha)
	clearTo(was, idAlpha, idBeta)
	if !s.replaceParked(wokenAs(was, idBeta), was) {
		t.Fatal("the wake could not take the row")
	}

	err := s.explainHeldSource(idAlpha, errors.New("a process is still running"))
	if err == nil || !strings.Contains(err.Error(), "@kit") {
		t.Errorf("an import of the id the fork's argv names is told %v, want the sentence naming @kit", err)
	}
}

// And what a re-keyed fork now reports is not the source of someone else's import: after the
// row it was re-keyed onto ended, an import of that id is its own holder's, not the fork's.
func TestAnImportRefusalNamesTheImportAndNotAForkReKeyedOntoTheSameId(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	liveFork(t, s, idKitFork, "kit", idAlpha)
	clearTo(was, idAlpha, idBeta)
	woken := wokenAs(was, idBeta)
	if !s.replaceParked(woken, was) {
		t.Fatal("the wake could not take the row")
	}
	s.retire(woken)
	liveFork(t, s, idLeeFork, "lee", idBeta) // an import of the id the woken row left behind

	err := s.explainHeldSource(idBeta, errors.New("a process is still running"))
	if err == nil || !strings.Contains(err.Error(), "@lee") {
		t.Errorf("an import of %s is told %v, want the sentence naming @lee", idBeta, err)
	}
}

// A wake the fleet refuses changes nothing the report reads.
func TestARefusedWakeLeavesTheForksParentWhereItWas(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	fork := liveFork(t, s, idKitFork, "kit", idAlpha)
	clearTo(was, idAlpha, idBeta)
	parkedRow(t, s, idBeta, "sydney") // the conversation's id is another row's

	if s.replaceParked(wokenAs(was, idBeta), was) {
		t.Fatal("a wake re-keyed onto an id another row holds")
	}
	if got := parentOf(s, fork.id); got != idAlpha {
		t.Errorf("a refused wake moved the fork's parent to %s, want %s", got, idAlpha)
	}
}

// A fork cut from a row after its first re-key shares that row's filing, so the next re-key
// moves both forks: the filing is shared, never copied.
func TestAForkCutAfterTheFirstReKeyFollowsTheSecond(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	older := liveFork(t, s, idKitFork, "kit", idAlpha)
	clearTo(was, idAlpha, idBeta)
	first := wokenAs(was, idBeta)
	if !s.replaceParked(first, was) {
		t.Fatal("the first wake could not take the row")
	}
	newer := liveFork(t, s, idLeeFork, "lee", idBeta)
	first.markParked()
	clearTo(first, idBeta, idGamma)
	if !s.replaceParked(wokenAs(first, idGamma), first) {
		t.Fatal("the second wake could not take the row")
	}

	for _, f := range []*agent{older, newer} {
		if got := parentOf(s, f.id); got != idGamma {
			t.Errorf("%s names parent %s after the second wake, want %s", f.name, got, idGamma)
		}
	}
}

// Admitting and ending forks run at once with a wake and a report, so a read of a filing outside
// the lock in register or retire is a data race (the race lane holds it).
func TestForksComingAndGoingRunAtOnceWithAWakeWithoutARace(t *testing.T) {
	s := newServer(tempSocket(t))
	was := parkedRow(t, s, idAlpha, "alex")
	clearTo(was, idAlpha, idBeta)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 100 {
			woken := wokenAs(was, idBeta)
			if s.replaceParked(woken, was) {
				s.withdraw(woken, was, nil)
			}
			_ = i
		}
	}()
	for n := 0; ; n++ {
		select {
		case <-done:
			return
		default:
			id := testSessionID(fmt.Sprintf("%04x", n%0xffff))
			f := newAgent(id, "fk", "dev", "", idAlpha, core.NewSession(core.Config{SessionID: id}), func() {})
			if s.register(f) {
				s.retire(f)
			}
			s.fleet()
		}
	}
}
