package ui

import (
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
)

// kept records what a window asked to be remembered.
type kept struct {
	mu    sync.Mutex
	calls []keptCall
}

type keptCall struct {
	on   bool
	zone string
}

func (k *kept) save(on bool, zone string) error {
	k.mu.Lock()
	defer k.mu.Unlock()
	k.calls = append(k.calls, keptCall{on, zone})
	return nil
}

func (k *kept) last() (keptCall, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if len(k.calls) == 0 {
		return keptCall{}, false
	}
	return k.calls[len(k.calls)-1], true
}

// stampApp is a window with main chat, a team chat and a held conversation, the
// setting on in the machine's zone as cmd/wake hands it over.
func stampApp(t *testing.T, k *kept) App {
	t.Helper()
	a := newRoomApp(t).withSize(200, 40).withAgents("john")
	a = a.WithTimestamps(Timestamps{On: true, Save: k.save})
	a = a.withChat(teamChatID("api"), a.seededChat("api", "key"))
	return a.withDM("s1", NewDM("s1", "john"))
}

// runStampCommand runs a command through the composer, as an operator does, and the save
// it asked for.
func runStampCommand(t *testing.T, a App, text string) App {
	t.Helper()
	next, cmd := pressKey(a.withDraft(text), tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil {
		runCmdMaybe(cmd)
	}
	return next
}

// runCmdMaybe runs a command that may be a batch or may return nothing.
func runCmdMaybe(cmd tea.Cmd) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		if batch, ok := cmd().(tea.BatchMsg); ok {
			for _, c := range batch {
				if c != nil {
					runCmdMaybe(c)
				}
			}
		}
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
	}
}

func TestTimestampsFollowTheKeptSettingOnOpen(t *testing.T) {
	a := newRoomApp(t).WithTimestamps(Timestamps{On: true, Zone: "PT"})
	if !a.room.stamps.on || a.room.stamps.zone.label != "PT" {
		t.Fatalf("main chat = %+v, want on in PT", a.room.stamps)
	}
	off := newRoomApp(t).WithTimestamps(Timestamps{On: false, Zone: "ET"})
	if off.room.stamps.on || off.room.stamps.zone.label != "ET" {
		t.Fatalf("main chat = %+v, want off, zone kept", off.room.stamps)
	}
	bad := newRoomApp(t).WithTimestamps(Timestamps{On: true, Zone: "somewhere/else"})
	if !bad.room.stamps.on || bad.room.stamps.zone.label != zoneLocal {
		t.Fatalf("an unreadable kept zone = %+v, want the machine's", bad.room.stamps)
	}
	if bare := newRoomApp(t); bare.room.stamps.on {
		t.Fatal("a window nobody configured draws times")
	}
}

func TestBareTimestampsFlipsIt(t *testing.T) {
	var k kept
	a := stampApp(t, &k)
	off := runStampCommand(t, a, "/timestamps")
	if off.room.stamps.on || notice.Count("timestamps off") != 1 {
		t.Fatalf("bare /timestamps left it on (%+v) or said %q", off.room.stamps, "timestamps off")
	}
	if call, ok := k.last(); !ok || call.on {
		t.Fatalf("the choice was not kept as off: %+v %v", call, ok)
	}
	on := runStampCommand(t, off, "/timestamps")
	if !on.room.stamps.on || notice.Count("timestamps on · local") != 1 {
		t.Fatalf("a second /timestamps did not turn it back on (%+v)", on.room.stamps)
	}
}

func TestTimestampsOnAndOffSayWhichOutright(t *testing.T) {
	var k kept
	a := stampApp(t, &k)
	a = runStampCommand(t, a, "/timestamps off")
	a = runStampCommand(t, a, "/timestamps off")
	if a.room.stamps.on {
		t.Fatal("/timestamps off twice turned it on")
	}
	a = runStampCommand(t, a, "/timestamps on")
	a = runStampCommand(t, a, "/timestamps ON")
	if !a.room.stamps.on {
		t.Fatal("/timestamps on twice turned it off")
	}
}

// A zone names where the clock is read, turns the times on, and is remembered
// with the switch; going off keeps it.
func TestTimestampsTakeAZone(t *testing.T) {
	var k kept
	a := runStampCommand(t, stampApp(t, &k).WithTimestamps(Timestamps{On: false, Save: k.save}), "/timestamps pst")
	if !a.room.stamps.on || a.room.stamps.zone.label != "PT" {
		t.Fatalf("/timestamps pst = %+v, want on in PT", a.room.stamps)
	}
	if notice.Count("timestamps on · PT") != 1 {
		t.Fatal("the notice did not confirm the zone")
	}
	if call, _ := k.last(); !call.on || call.zone != "PT" {
		t.Fatalf("kept %+v, want on and PT", call)
	}
	a = runStampCommand(t, a, "/timestamps off")
	if call, _ := k.last(); call.on || call.zone != "PT" {
		t.Fatalf("turning off kept %+v, want off and PT", call)
	}
	a = runStampCommand(t, a, "/timestamps local")
	if a.room.stamps.zone.label != zoneLocal || !a.room.stamps.on {
		t.Fatalf("/timestamps local = %+v", a.room.stamps)
	}
}

func TestTimestampsRefuseAZoneTheyDoNotKnow(t *testing.T) {
	var k kept
	a := stampApp(t, &k)
	refused := runStampCommand(t, a, "/timestamps nowhere")
	if refused.room.stamps != a.room.stamps {
		t.Fatalf("a refused zone changed the setting: %+v", refused.room.stamps)
	}
	if _, saved := k.last(); saved {
		t.Fatal("a refused zone was kept")
	}
	said, _ := notice.Latest()
	for _, want := range []string{`no time zone "nowhere"`, "on, off", "PT", "Europe/London"} {
		if !strings.Contains(said.String(), want) {
			t.Fatalf("the refusal %q does not say %q", said.String(), want)
		}
	}
	for _, text := range []string{"/timestamps on PT", "/timestamps PT ET"} {
		if got := runStampCommand(t, a, text); got.room.stamps != a.room.stamps {
			t.Fatalf("%q changed the setting", text)
		}
	}
}

// One window, one setting: main chat, every team chat and every held
// conversation redraw, and a conversation opened afterwards is born with it.
func TestTheSettingReachesEveryPane(t *testing.T) {
	holdClock(t, stampAt)
	var k kept
	a := stampApp(t, &k)
	a = a.withDM("s1", a.dms["s1"].Append(core.Event{Kind: core.KindUserText, Text: "hi"}))
	a = a.applyFrame(frameText("s1", "hello"))
	off := runStampCommand(t, a, "/timestamps off")
	if off.room.stamps.on || off.teamChats[teamChatID("api")].stamps.on || off.dms["s1"].stamps.on {
		t.Fatalf("a pane kept the old setting: room %v chat %v dm %v", off.room.stamps.on, off.teamChats[teamChatID("api")].stamps.on, off.dms["s1"].stamps.on)
	}
	if strings.Contains(ansi.Strip(off.dms["s1"].View(60, 20)), "· ") {
		t.Fatal("the conversation still draws a time")
	}
	on := runStampCommand(t, off, "/timestamps ET")
	born := on.withDM("s2", NewDM("s2", "iris"))
	if !born.dms["s2"].stamps.on || born.dms["s2"].stamps.zone.label != "ET" {
		t.Fatalf("a conversation opened after the change = %+v", born.dms["s2"].stamps)
	}
}

// Two choices made in a row are kept in order: the older one, finishing after the
// newer, must not write over it.
func TestAnOlderKeepNeverOverwritesANewerOne(t *testing.T) {
	var k kept
	a := newRoomApp(t).WithTimestamps(Timestamps{On: true, Save: k.save})
	older := a.keepStamps(stampStyle{on: false, zone: zoneChoice{label: "PT"}})
	newer := a.keepStamps(stampStyle{on: true, zone: zoneChoice{label: "ET"}})
	newer()
	older()
	if call, _ := k.last(); !call.on || call.zone != "ET" || len(k.calls) != 1 {
		t.Fatalf("kept %+v, want only the newer choice (on, ET)", k.calls)
	}
}

// A keep that fails says so; the window itself carries on.
func TestAKeepThatFailsIsSaid(t *testing.T) {
	a := newRoomApp(t).WithTimestamps(Timestamps{On: true, Save: func(bool, string) error { return errors.New("disk full") }})
	a.keepStamps(stampStyle{on: true, zone: zoneChoice{label: "PT"}})()
	said, _ := notice.Latest()
	if !strings.Contains(said.String(), "could not keep the timestamps setting: disk full") {
		t.Fatalf("the failed keep said %q", said.String())
	}
}
