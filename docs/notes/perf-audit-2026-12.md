# Large-fleet performance audit — 2026-12

Why: the owner reports Wake "is starting to lag under load" while he develops another project with it, on
fleets of 16–36 agents left open for weeks. This is a report, not a change: no product code is touched by it.

**Status of the numbers.** Everything marked *measured* was taken in-process by the harness named under
[Reproducing](#reproducing) on one machine (Apple M5 Max) while it was heavily loaded (load average 50–105,
at times 280), so it is process CPU time (`getrusage`), never wall clock. Everything marked *read* is from
reading the code and is not yet measured. The real-binary pty run and the v0.1.17-against-main CPU A/B are
listed under [Still to measure](#still-to-measure).

## Verdict

1. **Upgrading will not fix the memory growth.** The three unbounded stores below behave identically on v0.1.17
   and on main (1840f54c): same heap to the megabyte in the probes. v0.1.20 changes none of those paths.
2. **The idle CPU is a design cost, not a leak**: while any one agent in the fleet is mid-turn, the client redraws
   the whole frame 20 times a second, and at fleet scale a frame costs about 2 ms. Measured: 1.0% of a core with
   nobody working, 5.5% with six agents mid-tool and nothing streaming. That is the owner's 6–11%.
3. **The machine itself was oversubscribed** (load average mostly 100–175, 290 at its worst) by the owner's other
   project's test runs and containers. A window using 6–11% of a core on such a machine is scheduled late, which is felt as lag
   beyond what its own CPU suggests. Nothing in Wake changes that.
4. **The daemons are not the problem** (24–57 MB RSS, 0.2–1.2% CPU, up 8–19 days). Two daemon costs are worth
   fixing for their own sake (below), but neither explains the window.

What to do now, with no code change: see [What the owner can do today](#what-the-owner-can-do-today).

## The owner's windows (read off `ps`, nothing attached)

| window | agents | up | RSS | CPU now | CPU time |
|---|---|---|---|---|---|
| A | 36 | 19 d | 853 MB | 6–11% | 700 min |
| B | 23 | 8 d | 172 MB | 0.7–1.8% | 113 min |
| C | 16 | 15 d | 133 MB | 8–9% | 153 min |

Their daemons: 57 MB, 28 MB and 24 MB. Window A holds 5× window B's memory for 1.6× the agents and 2.4× the
uptime, which is not linear in fleet size: it is growth with age and with how many conversations were opened.
Window C has the fewest agents and the second-highest CPU: that fits "some agent is working right now", not
fleet size.

## Finding 1 — idle CPU: a 20 Hz heartbeat over a ~2 ms frame (measured)

`beat.go`: while `Fleet.anyWorking()` (any agent in `working`, drawn or not) the client re-arms a 50 ms tick
(`shimmerStep`). Each tick is an `Update` and then Bubble Tea's `View` of the whole window: main chat, every
drawn conversation, the N-agent roster, the strip, the usage bar. The tick is gated on neither a drawn pane,
nor a window blur, nor whether anything on screen can change. The daemon calls an agent `working` whenever a tool
is outstanding, so a 16–36 agent fleet almost always has one.

`BenchmarkAuditQuietFleet` (real `tea.Program`, 36 agents, main chat plus three conversations of 3,000 events
each, a 400-column terminal, nothing streaming):

| agents working | views/s | CPU | loop busy | ms per View |
|---|---|---|---|---|
| 0 | 2.0 (the cursor blink) | 1.0% | 0.5% | 1.9 |
| 6 | 21.8 | 5.5% | 4.8% | 2.1 |

Two runs of the 6-working arm: 5.52% and 5.58%. The repo's recorded "View is 250–400 µs" is for one pane
(`decisions.md`); at fleet scale with three panes and a 36-row roster it is about 2 ms. The CPU profile of the
window is flat, which is what makes it hard: of the View samples, lipgloss `Style.Render` is 59% cumulative,
`Roster.View` 32%, `Composer.View` 29%, `ansi.StringWidth` 18%. There is no hotspot to remove; there is a
frame that is rebuilt from scratch 20 times a second to move one highlighted column.

What is *not* the cost: the Update seam (read: microseconds per message), the report fold, the per-event fold for a
fleet whose agents are not streaming. BUG-67's token path is already fixed on main.

A caveat that bounds any fix: with main chat drawn and any agent working, main chat's own working line shimmers
(`roomWorkingLine`), and that shimmer's 50 ms step is the product's matching of Claude Code. So slowing the tick is
only a win when nothing drawn shimmers; the general win has to be a cheaper frame.

## Finding 2 — memory: what a window keeps (measured; the same on v0.1.17 and main)

Probes in `perfaudit_mem_test.go`, live heap after two collections. RSS runs above live heap by Go's GC
headroom (up to 2× at the default GOGC; not measured here), so a 400–600 MB live heap is consistent with an
850 MB window.

### 2a. A closed conversation is kept, and still fed

`hideDM` (⌃W) keeps the conversation in `App.dms` "for when it comes back". Only a `/quit` confirmed in this very
window forgets one (`forgetConversation`); an agent that ends another way, or is quit from a second window, keeps
its conversation and its roster row here for the life of the process (read: `Fleet.WithStatus` never deletes a row
a report stops listing). Every event of a kept conversation is still folded and rendered whether or not a pane
draws it (`observe.go`: `dm.Append` runs for any entry of `a.dms`).

| a held conversation at its 3,000-event cap | per conversation | 10 held | 36 held |
|---|---|---|---|
| prose only | 2.7 MB | 27 MB | 98 MB |
| tool-heavy, 2 KB results | 4.4 MB | 44 MB | 158 MB |
| tool-heavy, 16 KB results | 18 MB | 181 MB | 650 MB |

The cap counts events, not bytes: a conversation of large tool results is six times a prose one at the same
count. Folding an event into a held conversation nobody draws costs CPU too: one prose frame is 324 µs with none
held, 370 µs with 10, 560 µs with 36 (main; v0.1.17 323/371/529).

### 2b. `DM.calls` and `DM.outcomes` are never trimmed

`toolblocks.go` `observedTool` adds every tool call's `*core.ToolCall` (which carries `Input`, Claude's tool input
verbatim: Write contents, Edit strings, Agent prompts) to `d.calls`, and every result to `d.outcomes`. The
retention cut (`retained`, `dmretention.go`) trims `d.events` and leaves both maps. Only `/clear` empties them
(`clear.go`). The events go and the inputs stay.

Past the cap, one conversation, 2 KB tool inputs, 2 KB results:

| tool-using turns | live heap above start | events held |
|---|---|---|
| 1,000 | 6.4 MB | 3,000 |
| 2,000 | 9.2 MB | about 3,100 |
| 4,000 | 14.4 MB | about 3,200 |
| 8,000 | 24.6 MB | about 3,100 |
| 16,000 | 45.2 MB | about 3,100 |

The events are flat at about 3,100 and the heap grows 2.6 KB per tool call, without end. (Measured on v0.1.17;
main's run printed the same heap, 45.3 MB at 16,000. The "events held" column is v0.1.17's `events.count()`; the
main run's label printed the cumulative count by mistake and has since been corrected in the probe.)

### 2c. `Fleet.subs` is never trimmed, and needs no conversation

`fleetsubs.go` keeps every forwarded subagent frame of every dispatch of every session, and its header says so
("neither map is ever trimmed"). `Fleet.drop` (`/quit`) deletes `agents`, `tasks` and `checklists`, and the park and end branch of `WithStatus`
deletes `tasks`; neither deletes `subs`. One agent, no conversation open, 60 forwarded frames per
dispatch (a 200-byte input and a 1 KB result per call):

| dispatches | forwarded events held | live heap |
|---|---|---|
| 100 | 6,000 | 8 MB |
| 400 | 24,000 | 32 MB |
| 1,600 | 96,000 | 128 MB |

About 1.3 KB per forwarded event, linear, identical on v0.1.17 and main. A fleet that leans on Task/Explore
subagents grows here with no window action at all. `DM.subs` (`dm.go`) is the same shape for opened
conversations (read).

### Why this is the explanation for window A, and what is inference

Measured: each term above, and that they are old. Inference: that window A's 850 MB is made of them. The owner's
process cannot be profiled (not permitted here), so the composition is not observed; a heap profile of a live
window, or the counters proposed in fix M6, would settle it. The arithmetic fits: 36 held tool-heavy
conversations are 158–650 MB before 2b and 2c.

## Finding 3 — daemon (read; costs unmeasured)

The daemons are small; these are what scales with agents × clients × park-book rows, found by reading:

- **Every status report scans the projects directory once per park-book row** (`report.go` `fleet()` calls
  `parkedStatuses`, which calls `transcriptPath`: `os.ReadDir` of the projects directory plus an `lstat` per
  project directory until it finds the file). `fleet()` runs on every status push and every `wake status`, which
  the fleet note tells each agent it may run. Cost per report is rows × project directories; the park book only
  shrinks on a wake or `wake stop`. Verified by reading both functions.
- **A report carries every session's whole slash-command list** (`rpc.SessionStatus.Commands`, about 150 names a
  session), plus up to 32 ended rows, and is encoded once per client. The report's size and the client's decode
  of it (several per second on a busy fleet) are unmeasured; this is the leading unmeasured suspect for the CPU
  above the heartbeat's 5.5% in window A.
- **A window attach asks the daemon for every live session's room history**, each a read of the whole transcript
  about three times (two decode passes and the live decode), on an unbounded goroutine per ask. It is paid once
  per window open, so it explains slow starts and a transient memory peak, not growth.
- Per-event sends re-encode per client and write unbatched; a client's output buffer keeps the capacity of the
  largest frame it ever sent. Small at today's client counts.

Checked and bounded: one 30 s liveness ticker and nothing else on a timer, kqueue watchers armed only while an
agent is limit- or network-stopped, partials folded per session (`partialCeiling`), client queues capped at 512
frames, recent endings capped at 32, goroutines about 7 per agent and 3 per client with no leak found.

## Checked and bounded on the client

Room (trims at 3,000), `Room.raw`, `expanded`, `typedIn`, `counts`, team chats (closed on ⌃W), the inbox (a ring of
2,048, partials fold to one slot), `transcript` side maps (copied for retained entries only), `DM.marks`, glamour
renderers (nine widths, LRU), `composermeasure`, notices, cards, `roomAsked`, `compacting`, `retrying`, the queue
maps, completion index (one live), `bangOutput`, the resume picker rows. No package-level cache or `sync.Map` was
found in `ui`, `render`, `notice` or `gitref`.

## Fixes

Each: where it lives, what it changes, what could go wrong, and the release it belongs in. No size estimates (the
owner's standing rule). "Owner" marks a behaviour the owner has ruled on and must decide to change.

### Memory

**M1 — prune `DM.calls`, `DM.outcomes` (and the other id-keyed maps `retained` leaves) to the events kept.**
`dmretention.go` `retained`, `toolblocks.go`. A kept result is never kept without its call (`cutFrom`'s guarantee), so
trimming both maps to the ids still in `d.events` loses nothing a draw reads. Risk: a map read for an id after the
cut (an expanded-tool key, a rollup read) must still find what it needs; needs a test that reclaims and then
re-draws, and a mutation check that the test goes red without the prune. **v0.1.21.** Closes 2b.

**M2 — bound `Fleet.subs` and `DM.subs`.** `fleetsubs.go` `foldSub`, `fleettasks.go`, the park/end branch in
`fleet.go`, `Fleet.drop` in `quit.go`. In three steps, safest first:
a) free a session's backlog where its tasks are freed (park, end, `/quit`): those rows are gone, so no pane can
   open on a dispatch of theirs. Risk: low.
b) cap a *running* dispatch's backlog by count and bytes: `askSubagent` already reads a running subagent's own
   file when its pane opens and `subagentArrived` replaces the backlog when the file holds more. Risk: low.
c) release a dispatch's frames when it finishes. **Not safe as things stand:** a finished dispatch's pane opens
   from the live backlog alone, because `askSubagent` asks only for a running one (`runningAgent`). Doing (c) needs
   that ask to cover a finished dispatch, which the daemon's reply (`sendAgentTranscript`, keyed by agent id,
   not by running state) appears to allow, but whether claude keeps a finished subagent's file has not been
   verified. Risk: moderate; a pane would open blank until the reply, or for good if the file is gone.
(a) and (b) alone leave a long-lived agent that dispatches forever growing (its finished dispatches stay); only
(c), or a total cap per session, closes 2c. **v0.1.21: (a), (b) and a total cap; (c) once the file's lifetime is
verified.**

**M3 — decide what a closed conversation is.** `panes.go` `hideDM` keeps it so "a conversation someone returns to
still holds what it held" (`app.go`). Options, in order of risk:
a) fold events into a conversation no pane draws without rendering them, laying it out when it is shown
   (a width change already re-lays a conversation out); keeps every behaviour, saves the per-event CPU and the
   rendered lines, not the events. Risk: moderate: the stored DM's rows and last-read marks are derived from
   what was rendered.
b) keep only the newest few undrawn conversations and drop the rest on `hideDM`, as `/quit` does; a reopen
   then re-reads the transcript as a first open does. **Owner**: it reverses the rule above (scroll position and
   marks of an evicted conversation are lost).
**a: later, once measured. b: the owner's decision.**

**M4 — a byte budget beside `dmRetentionEvents`.** `dmretention.go`. Reclaim when the kept events' text passes a
byte figure as well as a count, so a conversation of 16 KB results stops at about the weight of a prose one.
Risk: moderate: the reclaim already has cut-point and re-wrap rules and a benchmark (`BenchmarkReWrapAtTheRetentionCap`);
a second trigger must keep both. **Later**, after M1–M2 show what is left.

**M5 — forget conversations and rows of sessions the daemon reports ended, not only this window's own `/quit`.**
`Fleet.WithStatus`, `forgetConversation`. Risk: an ended agent's conversation can no longer be read in the window;
`/resume` opens a new row. **Owner.**

**M6 — put the counts where a report can read them.** A line in `/status` or `/wake-help`'s footer, or a debug
env var: held conversations, events and bytes in `dms`, `Fleet.subs` events, `calls` entries. Costs nothing to
leave open, and next time there is ground truth instead of inference. **v0.1.21.**

### CPU

**C1 — make the idle frame cheaper.** `panedraw.go`, `roster.go`, `composer.go`. Of a heartbeat View about 29% is
`Composer.View` and 32% `Roster.View`, both rebuilt from unchanged inputs. Memoize each on its inputs (the fleet
version and glyph step for the roster rows; the draft, width, focus and blink phase for the composer), the way
`composermeasure.go` already memoizes measuring. Risk: moderate: App and DM are value types copied per message, so
a stale memo is the failure; the existing "steady frame re-wraps nothing" counters
(`TestASteadyFrameReWrapsNeitherPane`) are the model for a guard. **Prototype and measure in the slot; v0.1.21 if
it halves the frame, otherwise later.**

**C2 — tick by what is drawn.** `beat.go`. A predicate "something drawn shimmers" (a drawn conversation whose agent
works, main chat's working line) keeps 50 ms; with only the roster glyph (120 ms step) or the friend (400 ms)
animating, tick at 120 ms; with only elapsed-seconds counters, 1 s. Risk: low to moderate: a visible cadence change
and the `heartbeatTimer` seam's tests. The caveat above bounds the gain: with main chat drawn it never applies.
**Measure first; likely later.**

**C3 — held conversations: see M3a.** About 236 µs per event at 36 held.

**C4 — daemon: stop scanning the projects directory per row per report.** `parkbook.go` `parkedStatuses`,
`history.go` `transcriptPath`. Remember a row's transcript lookup until the park book changes (a parked session
cannot gain a transcript), or record it at park time. Risk: low. **v0.1.21, after a measurement** (a
micro-benchmark with a fake projects directory and 50 park rows).

**C5 — daemon: send a session's command list when it changes, not in every report.** `rpc.SessionStatus.Commands`,
`report.go`, the client's `withCommands`. A late-attaching client still needs it once, so this is per-client state
and a wire change. Risk: moderate to high. **Later, and only if the report-size measurement shows it matters.**

**C6 — daemon: cap concurrent room-history reads and read a transcript's tail once.** `history.go`, `server.go`.
Risk: moderate (the reconstruction walks `parentUuid` from the live leaf). **Later; it affects window start, not a
running window.**

### Release split

v0.1.21: M1, M2 (a, b and a total cap), M6, C4. M2(c) once the subagent file's lifetime is verified. Measure and decide in the slot: C1, C2. Owner's decision: M3b, M5. Later: M3a, M4, C5, C6.

## What the owner can do today

- **Detach and reattach the window every few days** (⌃O then ↵, then `wake --fleet <name>`). A new window process
  starts with none of the growth above and the agents keep running in the daemon. The room is re-derived from the
  transcripts; panes and layout do not come back. This is the only reset until M1–M2 ship.
- **`/quit` agents that are finished.** It frees their conversation in that window (not their `Fleet.subs`, until M2).
- **Do not expect v0.1.20 to change either symptom**; upgrade for its other fixes.
- Two fleets of 23 and 36 agents each running test suites and database containers oversubscribe the machine
  (load 110–290 was seen): the lag felt then is scheduling, and no Wake change reaches it.

## Still to measure

Waiting on the CPU slot (the v0.1.20 gate has priority): the same arms on v0.1.17 and main interleaved; a 200-column
and a 16-agent variant; working agents off screen; the report's size at 36 agents and its client-side decode; the
`parkedStatuses` micro-benchmark; room-history attach against transcript size; the C1/C2 prototypes; and the
real-binary pty run (36 scripted agents, `ps -o time=` over 10 s) on both builds.

## Reproducing

Worktree `perf/large-fleet-audit`. The probes skip unless `WAKE_AUDIT` is set, so no gate runs them.

```sh
# memory probes
WAKE_AUDIT=1 go test ./internal/ui -run 'TestAudit' -v -count=1
# idle CPU arms (real tea.Program; read `uptime` beside every number)
go test ./internal/ui -run XXX -bench AuditQuietFleet -benchtime 1x -count 3
# a profile of one arm
go test ./internal/ui -run XXX -bench 'AuditQuietFleet/agents=36/working=6/open=3/events=3000' -benchtime 1x \
  -cpuprofile cpu.out -o ui.test && go tool pprof -top -cum -focus='metered.View' ui.test cpu.out
```

The harness reuses `metered`/`steadyMeter` from `steadyarrival_bench_test.go`, so the same file runs on v0.1.17.
