# Large-fleet performance audit — 2026-12

Why: the owner reports Wake "is starting to lag under load" while he develops another project with it, on
fleets of 16–36 agents left open for weeks. This is a report, not a change: no product code is touched by it.

**Status of the numbers.** *Measured* means taken by the harness named under [Reproducing](#reproducing), on one
machine (Apple M5 Max) that was heavily loaded the whole time (load average 46–320, mostly 100–250), so every CPU
figure is process CPU time (`getrusage` or `ps`), never wall clock; the load is recorded beside each table and the
A/B arms were interleaved so contention reached both builds alike. Two kinds of run: in-process (a real
`tea.Program` over the real `App`, output discarded) and **real-binary** (the real `wake` in a pty, 36 scripted
agents, the window process read off `ps`). *Read* means found by reading the code and not measured.

## Verdict

1. **Upgrading will not fix the memory growth.** The three unbounded stores below behave identically on v0.1.17
   and on main (1840f54c): same heap to the megabyte in the probes. v0.1.20 changes none of those paths.
2. **The idle CPU is a design cost, not a leak, and it is the same on v0.1.17 and main.** While any one agent in the
   fleet is mid-turn the client redraws the whole frame 20 times a second, and at fleet scale a frame costs about
   2 ms. Real binary, 36 agents, nothing streaming: 1.6% of a core with nobody working, **5.4–5.7% with every agent
   mid-turn, 6.6% with two conversations open** (v0.1.17: 1.55 / 5.67 / 6.55). That is the owner's 6–11%. In process, it is
   independent of fleet size (16 agents cost the same as 36) and of history length.
3. **The machine itself was oversubscribed** (load average mostly 100–250, 320 at its worst) by the owner's other
   project's test runs and containers. A window using 6–11% of a core on such a machine is scheduled late, which is felt as lag
   beyond what its own CPU suggests. Nothing in Wake changes that.
4. **The daemons are not the problem** (24–57 MB RSS, 0.2–1.2% CPU, up 8–19 days). Two daemon costs are worth
   fixing for their own sake and are measured below: a report scans the projects directory once per park-book row
   (26 ms of CPU a report at 50 rows), and every report carries every session's command list (243 KB at 36 agents,
   48 times a report without them, 3 ms to decode). Neither explains the window's memory.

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
is outstanding (`stateLocked`), so a 16–36 agent fleet almost always has one.

### The real window (real binary, 36 scripted agents, nothing streaming)

The agents are the test binary's fake `claude` (`TestAuditRealWindow`); "all working" is `@all go` to an agent that
opens a turn and never closes it, so every agent is `working` with a tool-less open turn and no tokens. CPU is the
window process's `ps` time over the span (10 s; the second pair is 40 s).

| phase | main (1840f54c) | v0.1.17 | main, 40 s | v0.1.17, 40 s |
|---|---|---|---|---|
| idle | 2.9–3.1% | 2.6% | 1.58% | 1.55% |
| all working, main chat only | 5.5–5.6% | 5.59% | 5.40% | 5.67% |
| all working, 2 conversations open | 6.6–6.8% | 6.49% | 6.64% | 6.55% |

Load average during these runs 124–285. RSS of a fresh window: 36–45 MB. (The 10 s "idle" reading is high
because the agents spawned a moment earlier are still settling; the 40 s reading is the steady one.) **The two builds
are the same to within noise: nothing in 0.1.18–0.1.20 changed this.**

A CPU profile of the window itself (a scratch window; a signal-driven `pprof` hook, see Reproducing) says where it goes
over the 40 s spans, as share of the window's CPU:

| | idle | all working | + 2 conversations |
|---|---|---|---|
| `App.View` | 33% | 38% | 36% |
| of which `Roster.View` | 13% | 15% | 15% |
| of which `Room.View` | 15% | 13% | 5% |
| of which `Composer.View` | 9% | 10% | 9% |
| `lipgloss.Style.Render` (inside View) | 29% | 26% | 27% |
| `ansi.StringWidth` (inside View) | 11% | 12% | 11% |
| Go scheduler (`schedule`/`findRunnable`/`kevent`) | 40% | 35% | 33% |
| renderer `flush` | — | 5% | 6% |
| GC mark workers | 5% | 5% | 6% |

Two readings. A third of the window's CPU is not drawing at all but the Go scheduler waking for timers (the 20 Hz
heartbeat, Bubble Tea's 60 Hz renderer ticker, the 2 Hz blink), so a lower tick rate pays twice: fewer Views and
fewer wakeups. And the roster is the single largest piece of View, ahead of the main chat pane. A lead, from 4–5
samples (low confidence): at idle `Room.View` re-lays out its composer every frame (`Room.laidOut` →
`Composer.WithMaxRows` → `reposition` → `textarea.Model.View`, about 10% of idle CPU) although the layout rule says
a re-lay that changes nothing measures nothing.

### In-process arms, main against v0.1.17 (interleaved, three rounds)

`BenchmarkAuditQuietFleet` (real `tea.Program`, nothing streaming; CPU % per round, then the median):

| arm | main | v0.1.17 | views/s | ms per View |
|---|---|---|---|---|
| 36 agents, nobody working | 1.08, 1.05, 1.01 | 1.06, 0.97, 1.05 | 2.0 | 2.2 |
| 36 agents, 6 working, 3 conversations, 400 cols | 5.76, 5.75, 5.38 | 5.53, 5.60, 5.42 | 21.6 | 2.2–2.4 |
| the same, working agents **not** the drawn ones | 5.63, 5.57, 5.37 | 5.57, 5.32, 5.12 | 21.7 | 2.3 |
| the same at 200 columns | 4.92, 4.57, 4.47 | 4.75, 4.55, 4.48 | 21.6 | 1.8–1.9 |
| **16** agents, 4 working | 5.17, 5.09, 5.00 | 5.23, 5.00, 4.81 | 21.6 | 2.1 |
| 36 agents, 6 working, short transcripts (100 events) | 6.53, 6.09, 6.10 | 6.45, 6.27, 6.04 | 21.6 | 2.7–2.8 |

Load 61–182 across the rounds. What this settles: (1) the builds are the same; (2) the cost does not depend on which
agents work or are drawn; (3) it barely depends on fleet size (16 agents cost as much as 36; the roster is one
column of the frame) or on history (short transcripts cost *more*, not less, which is unexplained and probably
the empty-conversation banner); (4) a narrower window is only slightly cheaper. The repo's recorded "View is
250–400 µs" is for one pane; at three panes and a roster it is about 2 ms.

### What a fix could buy: ceilings, not implementations (measured)

Two measurement-only hooks (in the patch named under Reproducing) bound the two obvious levers. 36 agents, 6
working, 3 conversations, in-process, two rounds that agreed to within 0.1 point (load 154–323):

| change | CPU | views/s | ms per View |
|---|---|---|---|
| none | 5.4% | 21.5 | 2.3 |
| roster frozen at its first draw | 4.6% | 21.6 | 1.8–1.9 |
| composers frozen at their first draw | 4.0% | 21.6 | 1.5 |
| both frozen | 3.1% | 21.5 | 1.1 |
| tick 120 ms instead of 50 (working agents off screen) | 2.85% | 10.2 | 2.2 |
| tick 1 s | 1.15% | 2.9–3.0 | 2.0–2.2 |

A frozen draw is the most any memo of it could save: freezing the roster takes 15% off this run's CPU, the
composers 25%, both 42%. A slower tick is the bigger lever, and the real window would plausibly gain more from it
than the in-process run shows (inference: its scheduler share, 33–40% above, scales with wakeups; not measured). The cost of the slower tick is visual: main chat's own
working line shimmers one column per 50 ms to match Claude Code, so a 120 ms tick makes that sweep visibly coarser.
That is the owner's call, not a performance one.

What is *not* the cost: the `Update` seam (read: microseconds a message), the report fold (0.2–0.5 ms a report),
the per-event fold for a fleet that is not streaming. BUG-67's token path is already fixed on main.

## Finding 2 — memory: what a window keeps (measured; the same on v0.1.17 and main)

A fresh window on the same 36-agent fleet is 36–45 MB RSS (the real-binary runs above), so window A's 853 MB is
about 810 MB of accumulation, not baseline. Probes in `perfaudit_mem_test.go`, live heap after two collections. RSS runs above live heap by Go's GC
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

## Finding 3 — daemon (the two costs measured; the rest read)

The daemons are small; these are what scales with agents × clients × park-book rows:

- **Every status report scans the projects directory once per park-book row** (`report.go` `fleet()` calls
  `parkedStatuses`, which calls `transcriptPath`: `os.ReadDir` of the projects directory plus an `lstat` per
  project directory until it finds the file). `fleet()` runs on every status push and every `wake status`, which
  the fleet note tells each agent it may run. The park book only shrinks on a wake or `wake stop`. *Measured*
  (`BenchmarkAuditParkedStatuses`, half the rows with a transcript, load 230; CPU time per report):

  | project dirs | park rows | CPU per report |
  |---|---|---|
  | 139 | 10 | 4.6 ms |
  | 139 | 50 | 26 ms |
  | 139 | 100 | 52 ms |
  | 50 | 50 | 10.7 ms |
  | 300 | 50 | 52 ms |

  Linear in rows × directories. The owner's daemons spend 0.2–1.2% of a core, so their park books are small
  today (a book of 50 at one push a second would be 2.6% of a core on its own); the cost is a scaling trap, not
  today's symptom. The syscalls are inflated by the load, so read these as an upper bound.
- **A report carries every session's whole slash-command list** (`rpc.SessionStatus.Commands`), plus up to 32 ended
  rows. *Measured* (`BenchmarkAuditStatusReport`; names synthetic but of realistic length, 150 a session, so a
  fleet with more skills installed is larger; wall time at load 285, allocation counts are load-independent):

  | report | on the wire | encode, per client | decode, client | fold, client |
  |---|---|---|---|---|
  | 36 agents, no command lists | 5 KB | 25 µs | 0.13 ms, 312 allocs | 0.24 ms |
  | 36 agents, 150 commands each | **243 KB** | 0.36 ms | **3.1 ms, 6,039 allocs, 1.1 MB** | 0.32 ms |
  | + 32 ended rows carrying theirs (assumed) | 459 KB | 0.86 ms | 5.7 ms, 11,385 allocs, 2.2 MB | 0.46 ms |
  | 16 agents, 150 commands each | 108 KB | 0.20 ms | 1.4 ms | 0.26 ms |

  The lists make a report 48 times larger. At the report rate a busy fleet plausibly has (1–5 a second, *unmeasured*:
  the daemon pushes on every state change) that is 0.3–2% of the window's core on decode alone, and the daemon
  encodes it again for every attached client. Whether an ended row really keeps its list was not checked. This is the
  leading candidate for the CPU the heartbeat does not explain in window A (6–11% against the 5.5% the heartbeat gives).
- **A window attach asks the daemon for every live session's room history** (read), each a read of the whole
  transcript about three times (two decode passes and the live decode), on an unbounded goroutine per ask. It is
  paid once per window open, so it explains slow starts and a transient memory peak, not growth. Unmeasured.
- Per-event sends re-encode per client and write unbatched; a client's output buffer keeps the capacity of the
  largest frame it ever sent (read). Small at today's client counts.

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

**C1 — make the frame cheaper.** `roster.go` `Roster.View`, `composer.go` `Composer.View`, `panedraw.go`. Measured
ceilings: the roster is up to 15% of the in-process run's CPU and the composers 25% (42% together); in the real
window `Roster.View` alone is 13–15% of its CPU and `lipgloss.Style.Render` 26–29%. Memoize the roster's rows on
the fleet version and the glyph step (120 ms), and each composer's view on draft, width, focus and blink phase, the
way `composermeasure.go` already memoizes measuring. Separately, `Room.View` re-lays its composer out every frame
(`Room.laidOut` → `WithMaxRows` → `reposition` → `textarea.Model.View`, about 10% of idle CPU in a 40 s profile): per-frame work
that could be per-change, and the layout rule says it measures nothing; confirm with a longer profile before
fixing. Risk: moderate: App and DM are value types copied per message, so a stale memo is the failure; the
"steady frame re-wraps nothing" counters (`TestASteadyFrameReWrapsNeitherPane`) are the model for a guard.
**v0.1.21 candidate: the ceiling is large and the rule it serves ("cheap to leave open") is a non-negotiable; build
the real memo and measure what share of the 42% it keeps before deciding.**

**C2 — tick by what is drawn.** `beat.go`. Measured: a 120 ms tick takes the 5.4% run to 2.85%, a 1 s tick to
1.15% (the idle baseline). But main chat's own working line shimmers on the 50 ms step, and main chat is drawn in
nearly every window, so a lower rate means a coarser sweep on a line the owner asked to match Claude Code. Options:
keep 50 ms only while main chat or a drawn conversation shows a working line and slow to 120 ms when only the roster
glyph (120 ms step) or the friend (400 ms) moves (the gain then needs the working line off screen, so it rarely
applies); or accept a coarser sweep (about 8 Hz) always. Risk: low (the `heartbeatTimer` seam's tests), but it
changes how a visible thing looks. **The owner's decision.**

**C3 — held conversations: see M3a.** About 236 µs per event at 36 held.

**C4 — daemon: stop scanning the projects directory per row per report.** `parkbook.go` `parkedStatuses`,
`history.go` `transcriptPath`. Remember a row's transcript lookup until the park book changes (a parked session
cannot gain a transcript), or record it at park time. Measured cost above (26 ms CPU a report at 50 rows, 139
directories). Risk: low. **v0.1.21.**

**C5 — send a session's command list when it changes, not in every report.** `rpc.SessionStatus.Commands`,
`report.go`, the client's `withCommands`. Measured: it is 98% of a report's bytes and most of its decode. A
late-attaching client still needs it once, so this is per-client state and a wire change. Cheaper first steps that
need no wire change: skip the list on the 32 ended rows, and share one list across sessions that advertise the
same one. Risk: moderate to high for the wire change, low for the first steps. **v0.1.21: the ended-rows step.
Later: the rest, after the report rate is measured.**

**C6 — daemon: cap concurrent room-history reads and read a transcript's tail once.** `history.go`, `server.go`.
Risk: moderate (the reconstruction walks `parentUuid` from the live leaf). **Later; it affects window start, not a
running window.**

### Release split

v0.1.21: M1, M2 (a, b and a total cap), M6, C4, C5's ended-rows step, and C1 once the real memo is measured. M2(c) once the
subagent file's lifetime is verified. Owner's decision: C2 (a coarser shimmer), M3b, M5. Later: M3a, M4, C5's wire change, C6.

## What the owner can do today

- **Detach and reattach the window every few days** (⌃O then ↵, then `wake --fleet <name>`). A new window process
  starts with none of the growth above and the agents keep running in the daemon. The room is re-derived from the
  transcripts; panes and layout do not come back. This is the only reset until M1–M2 ship.
- **`/quit` agents that are finished.** It frees their conversation in that window (not their `Fleet.subs`, until M2).
- **Do not expect v0.1.20 to change either symptom**; upgrade for its other fixes.
- Two fleets of 23 and 36 agents each running test suites and database containers oversubscribe the machine
  (load average 46–320 was seen over these runs, mostly 100–250): the lag felt then is scheduling, and no Wake change reaches it.

## Still to measure

Not done, and why: the report rate a busy fleet really pushes (needs a real daemon with real turns, not scripted
agents); room-history attach against transcript size; the real C1 memo (only its ceiling is measured); a longer
profile of the idle `Room.laidOut` lead; and the composition of the owner's actual window A, which nobody may profile,
so M6's counters are the way to get it next time.

## Reproducing

Branch `perf/large-fleet-audit`. The memory probes and the real-window test skip unless `WAKE_AUDIT` is set, so no gate
runs them; the benchmarks run only when asked for. Record `uptime` beside every number.

```sh
# memory probes (heap after GC)
WAKE_AUDIT=1 go test ./internal/ui -run 'TestAudit' -v -count=1
# in-process CPU arms (real tea.Program, nothing streaming)
go test ./internal/ui -run XXX -bench AuditQuietFleet -benchtime 1x -count 3
# a profile of one arm
go test ./internal/ui -run XXX -bench 'AuditQuietFleet/agents=36/working=6/open=3/events=3000/cols=400/offscreen=false' \
  -benchtime 1x -cpuprofile cpu.out -o ui.test && go tool pprof -top -cum -focus='metered.View' ui.test cpu.out
# report size, decode, fold; the daemon's park-book scan
go test ./internal/ui -run XXX -bench AuditStatusReport -benchtime 100x -benchmem
go test ./internal/daemon -run XXX -bench AuditParkedStatuses -benchtime 40x
# the real binary: 36 scripted agents in a pty; the window's CPU off ps (WAKE_AUDIT_SPAN seconds per phase)
WAKE_AUDIT=1 WAKE_AUDIT_AGENTS=36 go test ./cmd/wake -run TestAuditRealWindow -v -count=1 -timeout 14m
```

For the other tree: `git worktree add --detach .worktrees/<name> v0.1.17`, copy the `perfaudit_*_test.go` files in, and
change what v0.1.17 spells differently (`hideDM(false)`, `group chat` for `main chat`). The harness reuses
`metered`/`steadyMeter` from `steadyarrival_bench_test.go`.

The ceilings and the window's own CPU profile use measurement-only hooks that are not product code and are not in
the tree: `perf-audit-2026-12.prototype.patch` beside this file adds `WAKE_AUDIT_BEAT_MS` (the tick period),
`WAKE_AUDIT_FREEZE=roster,composer` (freeze those draws at their first output) and, for a scratch window only,
`WAKE_AUDIT_CPUPROFILE=<dir>` (a profile between SIGUSR1 and SIGUSR2; `sample` is not permitted here). Apply it with
`git apply` to measure, and never commit it. The real-window profile was read with `go tool pprof -top -cum`.
