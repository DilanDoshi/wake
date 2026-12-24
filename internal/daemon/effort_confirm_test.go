package daemon

import (
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// effortAgent is a live agent with a session that has not started a process -
// enough for snapshot() and the stdin queue, the same shape colorAgent uses.
func effortAgent(t *testing.T) *agent {
	t.Helper()
	return newAgent(idAlpha, "sydney", "dev-1", "/repo/api", "",
		core.NewSession(core.Config{SessionID: idAlpha}), func() {})
}

// The status snapshot shows the level a /model probe confirmed once it has one,
// and the level Wake asked for until then. A default-effort session with no
// probe yet shows nothing rather than a guess.
func TestSnapshotPrefersConfirmedEffort(t *testing.T) {
	a := effortAgent(t)
	a.effort = core.EffortHigh
	if got := a.snapshot().Effort; got != core.EffortHigh {
		t.Fatalf("asked-for should show when nothing is confirmed: %q", got)
	}
	a.confirmedEffort = core.EffortXHigh
	if got := a.snapshot().Effort; got != core.EffortXHigh {
		t.Fatalf("confirmed should win over asked-for: %q", got)
	}

	blank := effortAgent(t)
	if got := blank.snapshot().Effort; got != "" {
		t.Fatalf("a session with neither asked-for nor confirmed shows nothing, got %q", got)
	}
}

// The snapshot carries the model a /model probe read back, empty until one has
// answered - the report's own route for a fact the init frame reports a turn
// stale after a runtime /model.
func TestSnapshotCarriesTheConfirmedModel(t *testing.T) {
	a := effortAgent(t)
	if got := a.snapshot().ConfirmedModel; got != "" {
		t.Fatalf("a session with no probe yet reports a model: %q", got)
	}
	a.confirmedModel = "Sonnet 5 (1M context)"
	if got := a.snapshot().ConfirmedModel; got != "Sonnet 5 (1M context)" {
		t.Fatalf("snapshot did not carry the confirmed model: %q", got)
	}
}

// The probe is a bare /model queued on the agent's own stdin path, marked so
// apply can send it without counting it as an operator turn.
func TestProbeEnqueuesBareModel(t *testing.T) {
	a := effortAgent(t)
	a.probeWanted[modelProbe] = true
	a.tryProbe()
	select {
	case p := <-a.in:
		if p.probe != modelProbe {
			t.Error("the probe pending is not marked as a probe")
		}
		if p.frame.Kind != rpc.FrameSend || p.frame.Text != "/model" {
			t.Errorf("probe queued %+v, want a /model FrameSend", p.frame)
		}
	default:
		t.Fatal("tryProbe queued nothing")
	}
}

// A probe is refused for an agent that is blocked on an ask (its stdin is a
// closed decision) or already gone - a probe there is noise at best and an
// answer nobody made at worst.
func TestProbeSkipsABlockedOrGoneAgent(t *testing.T) {
	blocked := effortAgent(t)
	blocked.probeWanted[modelProbe] = true
	blocked.pending = []ask{{id: "r1"}}
	blocked.tryProbe()
	if len(blocked.in) != 0 {
		t.Error("a blocked agent was probed")
	}
	if !blocked.probeWanted[modelProbe] {
		t.Error("a probe skipped for a block was not kept due for later")
	}

	gone := effortAgent(t)
	gone.probeWanted[modelProbe] = true
	close(gone.gone)
	gone.tryProbe()
	if len(gone.in) != 0 {
		t.Error("a gone agent was probed")
	}
}

// absorbProbe swallows the probe's reply and its turn end, records the level,
// and asks for one status push - while letting every other frame through, so a
// real turn draining on the same goroutine is untouched.
func TestAbsorbProbeSuppressesReplyAndRecordsEffort(t *testing.T) {
	a := effortAgent(t)
	a.incProbe(modelProbe)

	// A real assistant frame that is not a /model reply passes through, even
	// mid-window: suppression is keyed on the reply's shape, not the flag alone.
	if suppress, _ := a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "echo: hi"}); suppress {
		t.Fatal("a non-reply frame was suppressed during the probe window")
	}

	// The reply: suppressed, level recorded, one publish.
	suppress, answered := a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: Opus 5 (effort: max)", LocalCommand: true})
	if !suppress || answered != modelProbe {
		t.Fatalf("the reply must be suppressed and publish the effort: suppress=%v answered=%v", suppress, answered)
	}
	if a.confirmedEffort != core.EffortMax {
		t.Fatalf("effort not recorded: %q", a.confirmedEffort)
	}
	// The same reply names the model, and the probe reads it back for display.
	if a.confirmedModel != "Opus 5" {
		t.Fatalf("model not recorded: %q", a.confirmedModel)
	}

	// The probe turn's end: a local command (num_turns==0), so suppressed, no
	// second publish, window closed.
	if suppress, answered := a.absorbProbe(core.Event{Kind: core.KindTurnEnd, Text: "done", LocalCommand: true}); !suppress || answered != notProbe {
		t.Fatalf("the probe turn end: suppress=%v answered=%v, want true/none", suppress, answered)
	}

	// After the window, an ordinary turn end passes through.
	if suppress, _ := a.absorbProbe(core.Event{Kind: core.KindTurnEnd, Text: "done"}); suppress {
		t.Fatal("frames after the probe window are still suppressed")
	}
}

// Two probes in flight suppress two replies, not one. A bool cleared by the
// first reply let the second - the response to a later /effort - leak into the
// transcript; the counter closes that.
func TestAbsorbProbeSuppressesBothOfTwoOverlappingProbes(t *testing.T) {
	a := effortAgent(t)
	a.incProbe(modelProbe)
	a.incProbe(modelProbe) // two /model sends went out before either answered

	reply := func(level string) {
		if suppress, _ := a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: Opus 5 (effort: " + level + ")", LocalCommand: true}); !suppress {
			t.Fatalf("a probe reply (effort %s) leaked to clients", level)
		}
		if suppress, _ := a.absorbProbe(core.Event{Kind: core.KindTurnEnd, Text: "done", LocalCommand: true}); !suppress {
			t.Fatalf("a probe turn end (effort %s) leaked to clients", level)
		}
	}
	reply("high") // first probe's turn
	reply("max")  // second probe's turn - must still be suppressed

	if a.confirmedEffort != core.EffortMax {
		t.Fatalf("the later probe's level did not win: confirmedEffort = %q", a.confirmedEffort)
	}
	// The window is closed: an ordinary turn now passes through.
	if suppress, _ := a.absorbProbe(core.Event{Kind: core.KindTurnEnd, Text: "done"}); suppress {
		t.Fatal("the probe window did not close after both replies")
	}
}

// The startup probe fires on the session's init and only once, so a per-turn
// init does not re-probe on every turn.
func TestFirstInitFiresOnce(t *testing.T) {
	a := effortAgent(t)
	initEv := core.Event{Kind: core.KindSystem, Session: &core.SessionFacts{Model: "claude-opus-5"}}
	if !a.firstInit(initEv) {
		t.Fatal("the first init did not trigger the probe")
	}
	if a.firstInit(initEv) {
		t.Fatal("a second init re-triggered the probe")
	}
	b := effortAgent(t)
	if b.firstInit(core.Event{Kind: core.KindSystem}) {
		t.Fatal("a system frame carrying no facts (a hook) triggered the probe")
	}
}

// The probe is the daemon's only unprompted stdin write, and a turn in flight
// is exactly the state that let a probe's reply interleave with that turn's own
// frames. tryProbe must refuse to send while one is owed, whatever else about
// the agent looks probeable, and keep the request due for the turn's end.
func TestProbeDoesNotEnqueueWhileATurnIsOwed(t *testing.T) {
	a := effortAgent(t)
	a.probeWanted[modelProbe] = true
	a.owed = true
	a.tryProbe()
	if len(a.in) != 0 {
		t.Error("a probe was queued while a turn was owed")
	}
	if !a.probeWanted[modelProbe] {
		t.Error("a probe deferred by the idle gate was dropped instead of kept due")
	}
}

// A startup or re-probe requested mid-turn (wantProbe) does not fire until
// the turn it was requested behind actually ends (probeIfWanted) - never on
// the trigger itself, and never merely because the agent looks idle before
// that turn's own end has been observed.
func TestStartupProbeWaitsForTheFirstTurnEndBeforeFiring(t *testing.T) {
	a := effortAgent(t)
	a.owed = true // the operator's first turn, whose init this request rides in on

	a.wantProbe()
	if len(a.in) != 0 {
		t.Fatal("the probe fired during the turn instead of waiting for it to end")
	}

	// Events besides a turn end must not fire the deferred request early.
	a.probeIfWanted()
	if len(a.in) != 0 {
		t.Fatal("probeIfWanted fired without a turn end to license it")
	}

	// fanOut's own hook: called after observe has cleared owed for this turn.
	a.owed = false
	a.probeIfWanted()
	select {
	case p := <-a.in:
		if p.probe != modelProbe {
			t.Error("the deferred probe pending is not marked as a probe")
		}
	default:
		t.Fatal("the probe never fired once the turn it was deferred behind ended")
	}
}

// wantProbe requested while the agent is already idle - the turn it was meant
// to ride ended before the request reached this goroutine - has no future
// turn end to catch it, so it fires at once instead of waiting forever.
func TestWantProbeFiresAtOnceWhenAlreadyIdle(t *testing.T) {
	a := effortAgent(t)
	a.wantProbe() // a.owed is false: the zero value, same as a freshly spawned agent
	select {
	case p := <-a.in:
		if p.probe != modelProbe {
			t.Error("the immediate probe pending is not marked as a probe")
		}
	default:
		t.Fatal("wantProbe did not fire immediately for an already-idle agent")
	}
}

// The probe's own end is swallowed whether or not a real turn has since marked
// owed, because it is keyed on the end being a local command (num_turns==0), not
// on owed. A real send landing right behind the probe ("world") sets owed before
// the probe's near-instant reply is read; keying the swallow on !owed instead
// leaked the probe's own result as a phantom turn end - which cleared owed - and
// then ate the real turn's end under the still-armed window, reporting the agent
// idle for a whole turn it was actually working.
func TestAbsorbProbeSwallowsTheProbesOwnEndEvenWhenARealTurnHasStarted(t *testing.T) {
	a := effortAgent(t)
	a.incProbe(modelProbe)

	if suppress, answered := a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: Opus 5 (effort: high)", LocalCommand: true}); !suppress || answered != modelProbe {
		t.Fatalf("the probe's own reply was not suppressed and published: suppress=%v answered=%v", suppress, answered)
	}

	// A real send landed right behind the probe and marked the turn owed before
	// the probe's near-instant reply was read off stdout.
	a.owed = true

	// The probe's OWN result (a local command, num_turns==0) is the next turn
	// end, and must be swallowed even though a real turn is now owed.
	if suppress, answered := a.absorbProbe(core.Event{Kind: core.KindTurnEnd, Text: "the probe's own result", LocalCommand: true}); !suppress || answered != notProbe {
		t.Fatalf("the probe's own end was not swallowed while a real turn was owed: suppress=%v answered=%v", suppress, answered)
	}
	if a.confirmedEffort != core.EffortHigh {
		t.Fatalf("the confirmed level was lost: %q", a.confirmedEffort)
	}
	if a.pendingProbes[modelProbe] != 0 {
		t.Fatalf("the suppression window did not close: pendingProbes = %d", a.pendingProbes[modelProbe])
	}

	// The real turn's own end follows with the window closed, and reaches
	// clients rather than being eaten.
	if suppress, _ := a.absorbProbe(core.Event{Kind: core.KindTurnEnd, Text: "the real turn's own result"}); suppress {
		t.Fatal("the real turn's own end was eaten after the probe's window had closed")
	}
}

// A real turn whose assistant text coincidentally begins "Current model:" arms
// the suppression window (the arm is content-matched and cannot tell it from a
// probe reply), but its own end is a real inference turn (num_turns>=1), so it
// must NOT be swallowed - only a local-command end (the probe's own) is. The
// real turn's end reaches clients, and the actual probe that follows still
// confirms cleanly. Keying the swallow on the arm alone ate this real end.
func TestAbsorbProbeDoesNotEatARealTurnThatLooksLikeAProbeReply(t *testing.T) {
	a := effortAgent(t)
	a.incProbe(modelProbe) // a probe is in flight behind this real turn

	// The real turn's assistant frame happens to start "Current model:", so it
	// arms the window and is (pre-existing) suppressed.
	if suppress, _ := a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: is the phrase this agent chose to open with", LocalCommand: true}); !suppress {
		t.Fatal("a Current-model-shaped assistant frame did not arm the window")
	}
	a.owed = true // it is a real inference turn, in flight

	// The real turn's own end (num_turns>=1, not a local command) must pass
	// through - eating it was the regression removing the !owed gate introduced.
	if suppress, _ := a.absorbProbe(core.Event{Kind: core.KindTurnEnd, Text: "the real turn's end", LocalCommand: false}); suppress {
		t.Fatal("a real turn's own end was swallowed because its text looked like a probe reply")
	}

	// The actual probe's reply and its local-command end still confirm cleanly.
	if suppress, answered := a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: Opus 5 (effort: max)", LocalCommand: true}); !suppress || answered != modelProbe {
		t.Fatalf("the real probe reply did not confirm after the look-alike: suppress=%v answered=%v", suppress, answered)
	}
	if suppress, _ := a.absorbProbe(core.Event{Kind: core.KindTurnEnd, Text: "probe end", LocalCommand: true}); !suppress {
		t.Fatal("the probe's own local-command end was not swallowed")
	}
	if a.confirmedEffort != core.EffortMax || a.pendingProbes[modelProbe] != 0 {
		t.Fatalf("probe did not confirm/close after the look-alike: effort=%q pending=%d", a.confirmedEffort, a.pendingProbes[modelProbe])
	}
}

// A /model reply this build cannot parse - matching the "Current model:"
// prefix but not the (effort: …) clause - must still close the suppression
// window it opened. Leaving pendingProbes stuck open the way the old code did
// left every later turn's own end swallowed under a window nothing could ever
// legitimately close again.
func TestAbsorbProbeClosesTheWindowOnAnUnrecognizedReply(t *testing.T) {
	a := effortAgent(t)
	a.incProbe(modelProbe)

	suppress, answered := a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: something this build does not recognise", LocalCommand: true})
	if !suppress {
		t.Fatal("an unrecognized /model reply was not suppressed")
	}
	if answered != notProbe {
		t.Fatal("an unrecognized reply must not publish - nothing new was confirmed")
	}
	if a.confirmedEffort != "" {
		t.Fatalf("an unrecognized reply recorded a level anyway: %q", a.confirmedEffort)
	}

	if suppress, _ := a.absorbProbe(core.Event{Kind: core.KindTurnEnd, Text: "done", LocalCommand: true}); !suppress {
		t.Fatal("the probe's own turn end was not suppressed")
	}
	if a.pendingProbes[modelProbe] != 0 {
		t.Fatalf("the suppression window did not close: pendingProbes = %d", a.pendingProbes[modelProbe])
	}
}

// The whole round trip over a real process: the startup probe confirms the
// level a default-effort session is actually at, the reply never reaches a
// client, and a runtime /effort re-probes and re-confirms.
func TestTheProbeConfirmsEffortInvisibly(t *testing.T) {
	fakeClaudeOnPath(t, "probe")
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.spawn(idAlpha, "sydney")

	// A real first turn: init is that turn's header (session.go), and the
	// startup probe waits behind whatever turn its init belongs to rather than
	// firing into it.
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "hello"})

	// The startup probe reads back the level the fake reports, though the spawn
	// asked for none - fired once that first turn has ended, never during it.
	c.await("effort confirmed as max", func(f rpc.Frame) bool {
		return f.Status != nil && sessionRow(*f.Status, idAlpha).Effort == core.EffortMax
	})

	// And the reply was suppressed: nothing a client saw carries it.
	for _, f := range c.seen {
		if f.Kind == rpc.FrameEvent && f.Event != nil && core.IsModelReply(f.Event.Text) {
			t.Fatalf("the probe reply leaked to a client: %q", f.Event.Text)
		}
	}

	// A runtime /effort re-probes, so the confirmed level follows the change.
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "/effort low"})
	c.await("effort re-confirmed as low", func(f rpc.Frame) bool {
		return f.Status != nil && sessionRow(*f.Status, idAlpha).Effort == core.EffortLow
	})
}

// The same probe reads the model back, so a runtime /model shows on the report
// at once rather than at the next turn's init - the bug this change fixes. The
// startup probe confirms the model the session is at; a /model re-probes.
func TestTheProbeConfirmsTheModelAfterAModelChange(t *testing.T) {
	fakeClaudeOnPath(t, "probe")
	d := startDaemon(t)
	c := attach(t, d.socket)

	c.spawn(idAlpha, "sydney")

	// A real first turn: init is that turn's header, so the startup probe has
	// nothing to defer behind until one exists - see the same note above.
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "hello"})

	// The startup probe reads the model back, though the init only names an id.
	c.await("model confirmed", func(f rpc.Frame) bool {
		return f.Status != nil && sessionRow(*f.Status, idAlpha).ConfirmedModel == "Opus 5 (1M context)"
	})

	// A runtime /model re-probes, so the confirmed model follows the change.
	c.send(rpc.Frame{Kind: rpc.FrameSend, SessionID: idAlpha, Text: "/model sonnet"})
	c.await("model re-confirmed as sonnet", func(f rpc.Frame) bool {
		return f.Status != nil && sessionRow(*f.Status, idAlpha).ConfirmedModel == "sonnet"
	})

	// And no probe reply leaked to a client on either round.
	for _, f := range c.seen {
		if f.Kind == rpc.FrameEvent && f.Event != nil && core.IsModelReply(f.Event.Text) {
			t.Fatalf("a probe reply leaked to a client: %q", f.Event.Text)
		}
	}
}

// A session with no level set gets a reply with no effort clause, but its name
// in backticks (bare-model-no-effort.jsonl) - a shape no agent's prose takes -
// so the probe still confirms the model and publishes it; there is no level to
// confirm.
func TestAbsorbProbeConfirmsTheModelWithNoEffortClause(t *testing.T) {
	a := effortAgent(t)
	a.incProbe(modelProbe)

	suppress, answered := a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: `Opus 5.5 (default)`\nUsage: /model <name>.", LocalCommand: true})
	if !suppress || answered != modelProbe {
		t.Fatalf("the reply must be suppressed and publish the model: suppress=%v answered=%v", suppress, answered)
	}
	if a.confirmedModel != "Opus 5.5 (default)" || a.confirmedEffort != "" {
		t.Fatalf("confirmed model=%q effort=%q, want the model alone", a.confirmedModel, a.confirmedEffort)
	}
}

// The model and level are read only off a local command's reply - every recorded
// one is (bare-model*.jsonl) - so an agent's own prose that opens with a quoted
// name while a probe is in flight confirms nothing.
func TestAgentProseWithAQuotedNameConfirmsNothing(t *testing.T) {
	a := effortAgent(t)
	a.incProbe(modelProbe)
	a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: `Sonnet` (effort: low)"})
	if a.confirmedModel != "" || a.confirmedEffort != "" {
		t.Fatalf("agent prose confirmed model=%q effort=%q, want neither", a.confirmedModel, a.confirmedEffort)
	}
}

// /effort auto hands the level back to the model, and the /model reply after it
// carries no effort clause (model-switch-2-1-358.jsonl), so nothing would ever
// replace the level an earlier probe confirmed: the roster, the header and the
// menu's tick kept saying xhigh. Wake records auto when it sees it go by, and a
// confirmation from before it must not outrank that.
func TestEffortAutoDropsTheLevelAnEarlierProbeConfirmed(t *testing.T) {
	a := effortAgent(t)
	a.effort = core.EffortHigh
	a.confirmedEffort = core.EffortXHigh

	if !a.noteEffort("/effort auto") {
		t.Fatal("/effort auto was not recorded")
	}
	if got := a.snapshot().Effort; got != core.EffortAuto {
		t.Fatalf("after /effort auto the agent reports %q, want %q", got, core.EffortAuto)
	}

	// The clause-less reply that follows it confirms the model and leaves the level.
	a.incProbe(modelProbe)
	a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: `Sonnet 5.6 (default)`\nUsage: /model <name>.", LocalCommand: true})
	if got := a.snapshot().Effort; got != core.EffortAuto {
		t.Fatalf("the clause-less reply put %q back; want %q", got, core.EffortAuto)
	}

	// A level chosen afterwards is confirmed as before.
	a.noteEffort("/effort high")
	a.incProbe(modelProbe)
	a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: `Sonnet 5.6 (default)` (effort: high)\nUsage: /model <name>.", LocalCommand: true})
	if got := a.snapshot().Effort; got != core.EffortHigh {
		t.Fatalf("a level chosen after auto reports %q, want %q", got, core.EffortHigh)
	}
}

// A busy agent runs its commands after the turn, so the probe sent for `/effort xhigh` can
// answer after `/effort auto` was recorded. That late reply names xhigh, and the clause-less
// one that follows (the probe for auto) is what has to put the agent back to auto.
func TestALateProbeReplyDoesNotStrandTheLevelAutoReplaced(t *testing.T) {
	a := effortAgent(t)
	a.noteEffort("/effort xhigh")
	a.noteEffort("/effort auto")
	a.incProbe(modelProbe)
	a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: `Opus 5.6` (effort: xhigh)\nUsage: /model <name>.", LocalCommand: true})
	a.incProbe(modelProbe)
	a.absorbProbe(core.Event{Kind: core.KindAssistantText, Text: "Current model: `Opus 5.6`\nUsage: /model <name>.", LocalCommand: true})
	if got := a.snapshot().Effort; got != core.EffortAuto {
		t.Fatalf("the agent reports %q after auto's own reply, want %q", got, core.EffortAuto)
	}
}

// Only auto drops a confirmation: any other level keeps the confirmed one until the probe
// that follows it answers (the snapshot's rule, TestSnapshotPrefersConfirmedEffort).
func TestALevelOtherThanAutoKeepsTheConfirmedOneUntilTheProbeAnswers(t *testing.T) {
	a := effortAgent(t)
	a.confirmedEffort = core.EffortXHigh
	a.noteEffort("/effort high")
	if got := a.snapshot().Effort; got != core.EffortXHigh {
		t.Fatalf("/effort high dropped the confirmed level: the agent reports %q", got)
	}
}
