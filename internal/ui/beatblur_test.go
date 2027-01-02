package ui

// A window the terminal reports blurred ticks its heartbeat at the spinner's own
// step (glyphStep), and the moment it is focused again the fast tick is back. The tick is the one
// timer (beat.go); only its period depends on the window, so a quiet fleet, a
// stale tick and a terminal that never reports are the properties to hold.

import (
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// heartbeatsFrom runs what Update handed back, a batch flattened, and returns the
// heartbeats that arrive: the one thing a refocus must hand the runtime, since
// the timer seam only says a tick was scheduled, not that anything will wait on it.
func heartbeatsFrom(cmd tea.Cmd) []heartbeatMsg {
	var (
		mu    sync.Mutex
		found []heartbeatMsg
		run   func(tea.Cmd)
	)
	run = func(c tea.Cmd) {
		if c == nil {
			return
		}
		go func() {
			switch m := c().(type) {
			case tea.BatchMsg:
				for _, sub := range m {
					run(sub)
				}
			case heartbeatMsg:
				mu.Lock()
				found = append(found, m)
				mu.Unlock()
			}
		}()
	}
	run(cmd)
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	return append([]heartbeatMsg(nil), found...)
}

// containsPlain says whether the drawn frame, styling stripped, holds want.
func containsPlain(frame, want string) bool { return strings.Contains(ansi.Strip(frame), want) }

// withWorkingAgent is one working agent, pipit, arriving the way production frames
// do, off the drain goroutine, so Update's own seam starts the heartbeat.
func (a App) withWorkingAgent(t *testing.T) App {
	t.Helper()
	st := workingStatus(1)
	st.Sessions[0].Name = "pipit"
	frame := rpc.Frame{Kind: rpc.FrameStatusPush, Status: st}
	m, _ := a.Update(streamMsg{gen: a.gen, batch: batch{frames: []rpc.Frame{frame}}})
	return m.(App)
}

// The period a working fleet's tick is scheduled at follows the window: 20 a
// second focused, one per spinner frame blurred.
//
// Mutation check: reading shimmerStep in every case fails the blurred row.
func TestTheHeartbeatsPeriodFollowsTheWindowsFocus(t *testing.T) {
	for _, tc := range []struct {
		name    string
		blurred bool
		want    time.Duration
	}{
		{"focused", false, 50 * time.Millisecond},
		{"blurred", true, glyphStep},
	} {
		t.Run(tc.name, func(t *testing.T) {
			log := countTicks(t)
			a := newRoomApp(t).withSize(120, 40)
			if tc.blurred {
				a, _ = windowBlur(a)
			}
			a.withWorkingAgent(t)

			if log.n() != 1 || log.last() != tc.want {
				t.Errorf("a %s window scheduled %v, want one tick of %v", tc.name, log.every, tc.want)
			}
		})
	}
}

// A window that never reports focus is a focused one: nothing here changes what
// it draws or how often.
func TestAWindowThatNeverReportsKeepsTheFastTick(t *testing.T) {
	log := countTicks(t)
	a := newRoomApp(t).withSize(120, 40).withWorkingAgent(t)

	for range 3 {
		m, _ := a.Update(log.msgs[len(log.msgs)-1])
		a = m.(App)
	}
	if log.n() != 4 {
		t.Fatalf("a window that never reported focus ticked %d times over three landings, want the loop to run on (4)", log.n())
	}
	for i, d := range log.every {
		if d != shimmerStep {
			t.Errorf("tick %d of a window that never reported focus was %v, want %v", i, d, shimmerStep)
		}
	}
}

// Blur needs no code of its own: the fast tick already in flight lands, and the
// next one it schedules is the blurred one.
//
// Mutation check: choosing the period once, at the first beat, fails this.
func TestABlurChangesTheNextTickToLand(t *testing.T) {
	log := countTicks(t)
	a := newRoomApp(t).withSize(120, 40).withWorkingAgent(t)
	a, _ = windowBlur(a)

	m, _ := a.Update(log.msgs[0])
	if !m.(App).beating {
		t.Fatal("the tick that landed in a blurred window did not reschedule")
	}
	if got := log.last(); got != glyphStep {
		t.Errorf("the tick after a blur was scheduled at %v, want %v", got, glyphStep)
	}
}

// Refocus starts the fast tick that very Update, and the blurred tick still asleep
// is then stale: it lands and is dropped, so there is one ticker and not two.
//
// Mutation check: re-arming without a generation (or not at all) fails the
// count; a generation that the message does not carry fails the stale drop; a
// command Update drops instead of returning fails the delivery.
func TestRefocusStartsTheFastTickAtOnceAndTheBlurredOneIsDropped(t *testing.T) {
	log := countTicks(t)
	a := newRoomApp(t).withSize(120, 40)
	a, _ = windowBlur(a)
	a = a.withWorkingAgent(t)
	slow := log.msgs[0]
	if log.last() != glyphStep {
		t.Fatalf("setup: the blurred tick was %v, want %v", log.last(), glyphStep)
	}

	a = fastBlink(a)
	m, cmd := a.Update(tea.FocusMsg{})
	a = m.(App)
	if got := log.every; len(got) != 2 || got[1] != shimmerStep {
		t.Fatalf("refocus scheduled %v, want the blurred tick then one of %v", got, shimmerStep)
	}
	if !a.beating {
		t.Error("refocus left no heartbeat in flight")
	}
	// And the runtime was handed it: a tick nothing waits on would leave the
	// loop dead for good, with `beating` stuck on.
	if got := heartbeatsFrom(cmd); len(got) != 1 || got[0].gen != a.beatGen {
		t.Errorf("the command refocus returned delivers %v, want the fresh tick (gen %d)", got, a.beatGen)
	}

	// The blurred tick lands a moment later: nothing to do, nothing scheduled.
	m, cmd = a.Update(slow)
	if cmd != nil || log.n() != 2 {
		t.Errorf("a stale tick scheduled again: %d ticks, cmd %v", log.n(), cmd != nil)
	}
	if !m.(App).beating {
		t.Error("a stale tick cleared the live tick's in-flight mark")
	}

	// The live one keeps the loop going at the fast rate.
	m.Update(log.msgs[1])
	if log.n() != 3 || log.last() != shimmerStep {
		t.Errorf("after refocus the loop ran %v, want the fast tick to keep going", log.every)
	}
}

// A typed key proves the window has the keyboard, so it heals a missed focus
// report and the fast tick comes back with it. A paste proves nothing.
//
// Mutation check: re-arming only on a FocusMsg fails the key; healing on a paste
// fails the paste; dropping the command fails the delivery.
func TestATypedKeyThatHealsTheWindowRestoresTheFastTick(t *testing.T) {
	log := countTicks(t)
	a := newRoomApp(t).withSize(120, 40)
	a, _ = windowBlur(a)
	a = a.withWorkingAgent(t)

	a = fastBlink(a)
	m, cmd := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x")})
	if got := log.every; len(got) != 2 || got[0] != glyphStep || got[1] != shimmerStep {
		t.Errorf("a typed key into a window thought blurred scheduled %v, want the blurred tick then one of %v", got, shimmerStep)
	}
	if m.(App).windowBlurred {
		t.Error("the typed key did not heal the window")
	}
	if got := heartbeatsFrom(cmd); len(got) != 1 || got[0].gen != m.(App).beatGen {
		t.Errorf("the command the key returned delivers %v, want the fresh tick", got)
	}
}

func TestAPasteIntoABlurredWindowLeavesTheBlurredTick(t *testing.T) {
	log := countTicks(t)
	a := newRoomApp(t).withSize(120, 40)
	a, _ = windowBlur(a)
	a = a.withWorkingAgent(t)

	m, _ := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("x"), Paste: true})
	if !m.(App).windowBlurred || log.n() != 1 || log.last() != glyphStep {
		t.Errorf("a paste changed the window or its tick: blurred %v, ticks %v", m.(App).windowBlurred, log.every)
	}
}

// A report that repeats what the window already is changes nothing: no second
// ticker in either direction.
func TestARepeatedFocusReportStartsNoSecondTicker(t *testing.T) {
	log := countTicks(t)
	a := newRoomApp(t).withSize(120, 40).withWorkingAgent(t)

	a, _ = windowFocus(a)
	a, _ = windowFocus(a)
	if log.n() != 1 {
		t.Errorf("focus reports into a focused window scheduled %v, want the one tick", log.every)
	}

	a, _ = windowBlur(a)
	windowBlur(a)
	if log.n() != 1 {
		t.Errorf("blur reports scheduled %v; only the landing tick may reschedule", log.every)
	}
}

// A quiet fleet schedules nothing, blurred or not, and a refocus does not start
// a heartbeat with nothing to animate.
func TestAQuietFleetSchedulesNoTickAcrossABlurAndARefocus(t *testing.T) {
	log := countTicks(t)
	a := newRoomApp(t).withSize(120, 40)

	a, _ = windowBlur(a)
	windowFocus(a)
	if log.n() != 0 {
		t.Errorf("a blur and a refocus on a quiet fleet scheduled %v", log.every)
	}
}

// The work a window is told of is drawn when it arrives, blurred or not: the
// blurred tick only decorates. The agent a status frame names is on screen the same
// Update, and the turn it starts has its heartbeat at the blurred rate. A guard on
// the design (nothing defers a frame to the tick), not on the new code: only the
// period check goes red if the diff is reverted.
func TestAFrameStillDrawsTheMomentItArrivesInABlurredWindow(t *testing.T) {
	log := countTicks(t)
	a := newRoomApp(t).withSize(120, 40)
	a, _ = windowBlur(a)

	a = a.withWorkingAgent(t)
	if !containsPlain(a.View(), "pipit") || log.n() != 1 {
		t.Errorf("the frame did not draw the same Update, or scheduled %v", log.every)
	}
}

// The turn's clock is the wall's, so a blurred tick loses frames and never position:
// the age on the line is the age at the instant it is drawn. A guard on the design
// (a row cached at tick time would fail it), not on the new code.
func TestABlurredHeartbeatReadsTheWallClockWhenItDraws(t *testing.T) {
	log := countTicks(t)
	start := time.Now()
	clock = func() time.Time { return start }
	t.Cleanup(func() { clock = time.Now })

	a := newRoomApp(t).withSize(120, 40)
	a, _ = windowBlur(a)
	a = a.withWorkingAgent(t)

	clock = func() time.Time { return start.Add(7 * time.Second) }
	m, _ := a.Update(log.msgs[0])
	if want := elapsedText(7 * time.Second); !containsPlain(m.(App).View(), want) {
		t.Errorf("the working line after a blurred tick does not read %q", want)
	}
}

// A blur and a refocus before the fast tick in flight has landed: that tick is
// stale and dropped, and one fresh fast tick is the only one left.
//
// Mutation check: re-arming without bumping the generation fails the count.
func TestABlurAndARefocusBeforeTheTickLandsLeaveOneTicker(t *testing.T) {
	log := countTicks(t)
	a := newRoomApp(t).withSize(120, 40).withWorkingAgent(t)
	inFlight := log.msgs[0]

	a, _ = windowBlur(a)
	a, _ = windowFocus(a)
	if log.n() != 2 || log.last() != shimmerStep {
		t.Fatalf("a blur and a refocus scheduled %v, want the first tick and one fresh fast one", log.every)
	}

	if _, cmd := a.Update(inFlight); cmd != nil || log.n() != 2 {
		t.Errorf("the tick the refocus replaced rescheduled: %d ticks", log.n())
	}
	if _, cmd := a.Update(log.msgs[1]); cmd == nil || log.n() != 3 || log.last() != shimmerStep {
		t.Errorf("the fresh tick did not keep the loop going: %v", log.every)
	}
}

// A compaction animates on the same tick with no turn in flight, so a blurred
// window ticks it at the same step.
//
// Mutation check: slowing only a working fleet's tick fails this.
func TestABlurredCompactionTicksAtTheSpinnersStep(t *testing.T) {
	ticks := countTicks(t)
	var a App
	a.fleet = NewFleet()
	a.windowBlurred = true
	a = a.observeCompaction("s1", compactStart("s1"))

	a.beat()
	if ticks.n() != 1 || ticks.last() != glyphStep {
		t.Errorf("a blurred compaction scheduled %v, want one tick of %v", ticks.every, glyphStep)
	}
}

// A blurred window with a working agent asks for its next tick at the spinner's
// own step, and the spinner moves on at every tick it lands: the asterisk keeps
// its true speed in a window without focus. The pulse holds each end frame for two
// steps, so a full cycle of twelve ticks changes frame ten times.
//
// Mutation check: a blurred period above glyphStep fails the period (and leaves
// frames out); one below it repeats frames and fails the count.
func TestABlurredWindowsSpinnerMovesOnAtEachTick(t *testing.T) {
	log := countTicks(t)
	start := time.Now()
	clock = func() time.Time { return start }
	t.Cleanup(func() { clock = time.Now })

	a := newRoomApp(t).withSize(120, 40)
	a, _ = windowBlur(a)
	a = a.withWorkingAgent(t)

	prev, changes := heartbeatGlyph(0), 0
	for i := range 2 * len(heartbeatFrames) {
		if got := log.last(); got != glyphStep {
			t.Fatalf("tick %d was scheduled at %v, want %v", i, got, glyphStep)
		}
		now := clock().Add(log.last())
		clock = func() time.Time { return now }
		m, _ := a.Update(log.msgs[len(log.msgs)-1])
		a = m.(App)
		if g := heartbeatGlyph(now.Sub(start)); g != prev {
			changes, prev = changes+1, g
		}
	}
	if want := 2*len(heartbeatFrames) - 2; changes != want {
		t.Errorf("a cycle of ticks changed frame %d times, want %d", changes, want)
	}
}
