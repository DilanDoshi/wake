# Bugs seen in real use

Defects the owner hit **running the build**, as opposed to work put off or parity gaps. Three notes
files, three questions:

| File | Asks |
|---|---|
| `deferred.md` | what did we consciously put off |
| `claude-code-gap.md` | what does Claude Code do that we do not |
| **this file** | what did somebody watch go wrong |

An entry earns its place by having been *observed*, not reasoned about. That is the whole
distinction: `HANDOFF-NEXT.md` exists because the first real run hit basic UI bugs none of 2,342
tests caught, and this is where the next one goes.

**Rule for this file, inherited from `deferred.md`:** an entry leaves only when it is fixed or when
somebody decides it never will be, and the decision is written down. And **before acting on an
entry, check it still describes the tree** — four of the last dozen entries in `deferred.md` did not
by the time somebody read them.

**Say which part is a decision.** Most of what looks like a bug in this tree is a ruling meeting a
case it did not anticipate. An entry that reports a symptom without separating the two sends the
next person to delete a guard that was right.

**Status — 2026-08-25.** A merge pass landed thirteen fixed bugs and dropped their entries per the
rule above: **BUG-5, 11, 13, 14, 18, 19, 20, 22, 23, 24, 26, 27, 28** (PRs #91–#97, #105–#109, #111).
**BUG-28** closed only the crash-recovery clear it named; the `shutdown` clean-exit clear stays
deferred (see `deferred.md`). **BUG-16** is held — its supervisor (PRs #104/#113) rewrites the core
session lifecycle and collides with `main`'s own evolution of it, so it wants a rebase by its author
rather than a blind merge. **BUG-25** is partly overtaken by merged #103 and #105 — see its entry.

---


## BUG-35 — a fleet-wide `401 API key is invalid`, and closing the whole fleet was the only way out

**Watched go wrong 2026-09-04.** Every agent in a running fleet showed
`Failed to authenticate. API Error: 401 API key is invalid.` at the same moment, under each agent's
own name in the room, as if the models had each said it. Nothing the owner did fixed it — including
`/login` in an outside Claude Code session — and the only escape was closing the whole fleet, which
lost the mid-flight work. The owner is on a Max plan, so there is no API key at all.

**The part that is not Wake's.** This is a known, still-open Claude Code bug
(`anthropics/claude-code#48786`, `#54443`, `#28207`, all closed without a fix). A Max-plan `/login`
stores **one** OAuth credential (macOS Keychain; `apiKeySource:"none"` in every fixture). The access
token expires ~8h for the whole fleet at once; every session then races to refresh a shared,
rotating-refresh-token credential with no file-locking, so one refresh wins and the rest 401. Wake
only triggers it because it runs 15–30 concurrent `claude` processes — a 1–2-session user rarely
hits the cliff. `CLAUDE_CODE_OAUTH_TOKEN` via `claude setup-token` is reported broken on some
versions and can revoke the live token, so it is not a safe blanket fix. "API key is invalid" is
just Claude Code's generic label for an OAuth 401.

**The part that was Wake's, and is fixed (PR on `fix/fleet-auth-401`).** Two rulings met a case they
did not anticipate:

- **The error rendered as agent speech.** Claude sends an API failure as a *synthetic* assistant
  frame (`is_api_error_message:true`, inner `model:"<synthetic>"`), and `messageEvents` decoded it as
  ordinary `KindAssistantText`. The discriminator is `is_api_error_message`, **not** `api_error_status`
  — that field is `null` even here, and `subtype` is a misleading `"success"` (recorded in
  `testdata/stream/api-error-auth.jsonl`, the not-logged-in variant; the 401-invalid variant shares
  the shape). Now it decodes to `core.KindAPIError`, `observe` routes it to a notice like a rate-limit
  and marks the session, and it never reaches the transcript.
- **The only recovery was `wake stop`.** A running `claude` process never picks up a refreshed token
  (which is why the owner's external `/login` did nothing), so the process must be *replaced*.
  `/reauth` (`internal/ui/reauth.go`) parks the marked sessions in place — stopping the stale process,
  keeping the transcript on disk — so `/resume all` brings them back on a fresh login, the affected
  sessions only, the rest untouched. A mark is cleared once the session produces a healthy turn or is
  woken, so a later `/reauth` cannot re-park a recovered agent.
- **The restore path would have re-shown it.** The failed turn *is* written to the on-disk transcript,
  and there the marker is **camelCase `isApiErrorMessage`** — a different wire from the stream's
  snake_case `is_api_error_message`, and the frame's `type` is an ordinary `"assistant"`. So a `/resume`
  (the recovery path itself) re-reading disk would have decoded it as `KindAssistantText` and rendered
  the 401 as agent speech again. `DecodeTranscriptLine` now drops it, like a sidechain line
  (`testdata/transcript/api-error-auth.jsonl`). Found by recording the on-disk transcript rather than
  assuming it matched the stream.

**Still a workaround, and the decision behind it.** The upstream race is unfixed, so a woken session
whose login is still expired will 401 again and re-mark — self-correcting, but it means `/reauth`
guides the login step (Wake cannot run `claude auth login`: no-PTY) rather than guaranteeing success.
The wake is now automatic (2026-09-27, `fix/usage-limit-recovery`): a session parked for a failing API
wakes once a turn the API accepted from any agent (not Claude's own local-command reply, which works
on a dead login), or a signed-in `/login`, proves the login works after the confirmed park; one that
fails again after that wakes only on `/login` (`internal/ui/apirecover.go`). A usage limit is no longer counted toward the auto-park at all — it
recovers in the same process when the quota resets.

**Still open after the fix — the surfacing is easy to miss (watched 2026-09-09).** The rebuild that
first put #66 in a running binary showed the recovery works and the *presentation* does not. `pablo`
401'd, the notice fired, and the operator sitting in pablo's DM saw none of it. Three residuals, one
root — the failure has one tell, it is transient, and it is not where the operator is:

- **One global, last-writer-wins notice row.** `noticeLine` draws `notice.Latest()` (`appview.go`) —
  the single slot `CLAUDE.md` says routine fleet activity overwrites within seconds — and the durable
  `authFailed` mark renders **nowhere** (only `apierror.go`/`reauth.go`/`app.go`): no roster row,
  status bar, awareness strip, or the failed agent's own pane. So the one signal is displaceable and
  has nothing behind it. **Partly closed (`fix/notice-expiry`, 2026-09-24):** the failure is now
  pinned under the timed notices and redrawn whenever none is up, until a healthy turn or a resume
  (`pinnedNotice`, `noticelinger.go`); it is still one row, not the failed agent's own pane.
- **The failed turn still paints a done line.** pablo's DM read `✻ Ferried for 3m 2s · done 10:44 PM`
  over the 401'd turn: `doneAt`/`turnDur` are captured at the working→idle edge (`Fleet.WithStatus`)
  with no knowledge of `authFailed` (absent from `beat.go`/`dmbeat.go`/`fleet.go`/`report.go`) —
  BUG-34's shape one turn on, a done line minted over a *failure* rather than a stale one over live
  work. **Closed (`fix/no-done-on-a-failed-turn`, 2026-11-07)** for every failure kind, not only the 401:
  the agent's own `KindAPIError` sets `Agent.failed`, which `turnDone` reads, so the done line, the roster's
  `✔` and the strip's `N done` all go, and nothing is drawn in their place. Its own next model output
  clears it (`internal/ui/turnoutcome.go`, decisions.md 2026-11-07).
- **The retry storm is silent.** #66 keys on the terminal `isApiErrorMessage` frame; the ~3–4 min of
  `system/api_error` retries before it are unmarked (nine unmarked, then one marked, in a real
  transcript), so even the notice waits minutes. (Read from the frames; the first two were watched.)

*What would settle it:* give `authFailed` a render — the failed agent's DM working line becoming
`✻ … · auth failed — /reauth` in the row the done line already owns, plus a roster/awareness glyph
for the closed-DM case; suppressing the done line for an `authFailed` session is a one-line gate
beside BUG-34's `notDone`.


## BUG-10 — the picker takes four keys the legend says belong to something else, and says nothing

**Measured 2026-08-23**, by driving `App` directly rather than by reading `pickerKey`:

```
alt+down:  picker cursor 0 -> 1     (the legend reads `⌥↑↓ prompt history`)
alt+enter: picker open true -> false (⌥↵ is Wake's newline key)
picker view mentions any key glyph: false
```

`pickerKey` switches on `m.Type` alone and never consults `m.Alt`, so `⌥↑`, `⌥↓` and `⌥↵` are taken
by the menu. **Its two siblings both release the modifier deliberately** — `board.go` has a comment
saying so, and `cardkeys.go` checks `m.Alt` twice — so this is one of three implementations
disagreeing rather than an unconsidered case.

`↑↓` and `↵` are the sharper half. While a picker is open they move the choice and confirm it, and
the legend under the composer goes on advertising `↑↓ pick agent` and `↵ send`. **A card in the same
position draws its own key line**, and `cards.go`'s rule is quoted in `CLAUDE.md`: *"The key line is
honest in both directions."* `Picker.View` draws a header and option rows and no key line at all.

**What is decision and what is not.** That a picker claims `↑↓`/`↵` is deliberate and right — it is
a menu. That it claims them **while the only visible key line says otherwise** is the defect, and
`⌥` is not a decision at all: nothing chose it, the switch simply does not look.

*Cheapest honest fix:* release `m.Alt` in `pickerKey` the way `board.go` does, and give
`Picker.View` the key line `optionRow`'s neighbour already draws.

---

## BUG-12 — the dispatch list is unbounded and unclipped, so a short pane draws more rows than it was given

**Read from the code 2026-08-23, not yet reproduced on a screen.**

`DM.taskRowCount` is `len(rows) + 1` with no cap, and `Tasks` keeps finished dispatches, so the
count only grows. It is counted into `baseChrome`, which means it is honest about its own height —
and `DM.minHeight` therefore grows with it. What does not happen is anybody consulting that floor
when the grid splits a column: `App.paneFloor` has exactly one caller, and it is the card sizing in
`appview.go`, not the row split.

So a stacked pane (`⌃B`) in a short terminal can be handed fewer rows than its conversation needs
once that agent has dispatched anything. The frame's final cut keeps the alt screen safe — this is
not the scrolling failure — but it takes the rows off the **bottom**, which is the awareness strip
and the notice line first, and the composer and status bar as the list grows.

**The menu block in the same position is clipped** (`DM.menuRows`), which is what makes this an
inconsistency rather than an unconsidered case.

*What would settle it:* a pty test at 15 rows with a stacked pane and one dispatched task — the
harness can do this, and a screen is the only thing that can show which rows went missing.

---


## BUG-15 — `TestAnOversizedLineEndsTheSessionAndReapsWhatItSpawned` fails in a full run and passes alone

**Not reproducible on `9fd48573` (re-read 2026-11-07); kept for the record.** Under `-race` it passed
30/30 at load 66, about 1s each against its 12s budget, and in three full lanes that day (0.55s in the
race lane). The failure below took the whole budget on both runs, so it was a hang rather than a slow
path, and the ending has been rebuilt since (Wake owns stdout's read end; `awaitExit`'s grace). The
fixing commit cannot be named: history before 0.1.0 is squashed. Every wait in the test is on a real
condition. What the re-read did find was a false pass: `startFake`'s 10s deadline fell inside the
test's own wait, and a run it ended ("read |0: file already closed") passed every assertion without
the oversized line ever being read - a helper made to sleep 11s first passed at 10.00s. Closed on
`fix/ci-package-timeout-and-two-flakes`: the session starts under a context nothing cancels until the
test is over, and the error must wrap `bufio.ErrTooLong`. That slow helper now passes by its own path
(11.27s); a pump whose kill waits for a cancel fails at 12.03s with the message below.

**Observed 2026-08-23**, and settled the same day by running the gate on both sides.

```
--- FAIL: TestAnOversizedLineEndsTheSessionAndReapsWhatItSpawned (12.03s)
    procgroup_unix_test.go:138: events channel never closed: the scan gave up and
        nothing ended the process it stopped reading
```

**It is `main`'s, and that is measured rather than assumed.** It failed twice in `make ci` on a
branch that changes `DecodeLine` — which is exactly the path this test exercises, so the branch was
the obvious suspect — and then failed on **pristine `origin/main` at `4246c01` with the identical
duration**, `make ci` exiting 2 on both sides with the same two tests. Isolated it passes: `-count=3`
on the branch, and the whole `internal/core` package with `-race`.

**It is the fourth entry in one class**, after BUG-3 (fixed), BUG-6 and BUG-7: a pty or process test
that passes alone and fails inside a whole-suite run. BUG-7's entry already names what they have in
common — `settle()` and its relatives are being used as *"the work is done"* when they only mean
*"the frame stopped moving"* — and this one is the same shape one layer down: the assertion is a
channel close, and the wait gives up rather than waiting for the thing that would close it.

**Why this one matters more than its severity suggests.** `make ci` is the only gate this repository
has, and it now fails on `main` for reasons that have nothing to do with any diff. Every branch
opened today has had to run the gate on `main` as well, by hand, to find out whether its own red was
real — which is a manual ownership investigation per PR, and exactly the state BUG-3's entry warned
about when it said nobody can tell a real regression from this.

*What would settle it:* the class, not the instance. Sweep `cmd/wake` and `internal/core` for waits
that stand in for completion — `settle()` before a negative assertion, a fixed timeout on a channel,
an `await` on a string that appears before the work finishes — and give the harness the primitive
BUG-7 says is missing: a wait on a **count**, and a wait on a process having ended.

---

## BUG-16 — a daemon has two ways to end and neither is "nothing left to supervise"

**Observed 2026-08-23** while cleaning leaked processes off the machine: **21 `wake daemon`
processes**, the oldest **10 days old**, and **28 orphaned scratch socket directories** under
`$TMPDIR`. Fifteen are from the pty harness's own temp dirs; the rest are real.

**`beginQuit` has exactly two callers**, both in `dispatch`: `rpc.FrameStop` (`wake stop`) and
`rpc.FrameParkAll` (`⌃Q`). There is no idle timeout, no empty-fleet exit, and `dropClient` does
nothing but delete the client. So a daemon outlives:

- every session being parked with `⌃C` and the client detaching — the book has records, no record
  has a process;
- every session ending on its own;
- the last client going away with nothing running.

**This is a design rule meeting a case, not a mechanism that failed.** The daemon is *supposed* to
outlive its client — that is what detach means, and `⌃O ↵` leaving the fleet alive is the whole
point. What was never decided is what happens when there is nothing left to outlive it *for*. And
fleets multiply the effect: each is its own directory and its own socket, so `wake --fleet a` and
`wake --fleet b` are two immortal daemons.

**Severity — and this entry got it wrong the first time.** It originally read *"accumulation, not
cost"*, on the grounds that every one of the 21 measured **0.0% CPU**. That measured the wrong
resource. A daemon is idle; **what it is holding is not.** Re-measured 2026-08-23:

```
12 leaked daemons → 26 live `claude` children → 4.48 GB resident
```

And each of those daemons is a **ticker**: `silenceLimit` is 5 minutes, so `livenessInterval()`
clamps to `livenessCheckMax` of 30s and every daemon wakes twice a minute for the life of the
process whether or not it holds anything. That is consistent with the 0.0% CPU above —
`probeQuietAgents` spawns nothing unless an agent is due — but it is the "process on a timer" shape
the second non-negotiable names, sitting inside a population that never ends.

Every `claude` under a daemon nobody will ever quit is an agent nobody will ever stop, and a headless
`claude` is tens to hundreds of MB. The daemons are free; the fleet they are keeping alive is not.
That is the severity, and it follows directly from the daemon having no way to end rather than being
a separate problem.

**The test suite is the accelerated version of what a person does**, which is why it shows up there
first — but the reason is narrower than this entry first claimed, and the first claim would have sent
somebody to build a thing that already exists.

*It said:* "`startWake` gives each pty test its own scratch socket and nothing stops the daemon
afterwards." **That is false.** `cmd/wake/screen_unix_test.go` has a `t.Cleanup` that runs `wake stop`
on the scratch socket, and `main_test.go` removes the built binary after `m.Run()`. `git log -S` puts
both in the harness's founding commit; they have always been there.

*What is true:* *the cleanup does not survive the test binary dying.* A package timeout, a `go test`
interrupted with `⌃C`, or a SIGKILL skips every `t.Cleanup` **and** the line after `m.Run()`. That is
the ordinary outcome of an agent abandoning a slow `make ci`, and it is why the machine carries 22
`wake-screen*` build directories (**373 MB**, one 17 MB binary each) and 28 `waket*` socket
directories against a harness that tidies up correctly on the happy path.

*What would settle it — a decision, not a patch, and it belongs to the owner:*

- exit when the last client disconnects **and** no session has a live process (closest to what detach
  already means, and it leaves a fleet with parked records alive only while somebody is attached —
  which may be wrong, since `/resume` is exactly the verb you attach to use);
- or an idle timeout, which is a process on a timer and the second non-negotiable says why that is
  not free;
- or leave it and give the harness a `t.Cleanup` that stops its daemon, which fixes the tests and
  none of the product.

---

## BUG-29 — `TestTheWholeLifecycleComposesFromAKeyboard` waits 15s for a woken agent, in a full run

**Fixed on `fix/test-waits-on-real-conditions` (PR awaiting merge); the wake was never slow.** Seen again on
2026-11-09 (the v0.1.15 gate, plain lane) with the draft still in the box. The test waited on the *daemon*
(`awaitSessionState`, `awaitParkBook`) and then typed `@name zebrafish↵`, but the room routes on its own
fleet, which folds the daemon's report a beat later. A ↵ folded first finds no live `@name`, so `sendRoom`
refuses it and leaves the draft. A throwaway relay that delivered the window's frames 500ms late failed it 3/3 with
the logged symptom. The test now types the words, waits for the window's own route line `@name · direct`
(drawn only for a live match, from the same `route` `sendRoom` reads), then sends: 5/5 under that lag, and red
again with the wait removed.

**Observed 2026-08-23**, in the `make ci` immediately after PR #86, #87 and #88 merged together.

```
--- FAIL: TestTheWholeLifecycleComposesFromAKeyboard (15.33s)
    lifecycle_unix_test.go:189: waited 15s for the woken agent's answer
        (any of ["agent heard: zebrafish"]) and none appeared.
```

**Not caused by any of the three, and PR #87 is the one that had to be cleared** — it added two pty
tests to this package, so it is the obvious suspect for pushing a marginal timeout over. Measured
instead of argued: the whole package re-run on the merged tree passes (**192.2s**), and on `34f6e38`
— the commit before #87 — passes with the same shape (**189.5s**). Three seconds between them, which
is the two new tests, and nowhere near the margin a 15s wait would need. Isolated it passes 3 of 3.

**Fifth entry in the class**, after BUG-3 (fixed), BUG-6 (fixed), BUG-7 (fixed) and BUG-15. It is not
the same *mechanism* as the three that were fixed — those read `settle()` as "the work is done", and
this one has an honest wait — but it shares the property that makes the class expensive: **it only
fails when the whole package runs, so the gate is the only place it appears and the gate is the one
thing that has to be trustworthy.**

*What is different here, and what would settle it:* the bound is a **hard-coded 15s** in the test
rather than the harness's `screenTimeout`, so it does not move with the harness and nobody editing
`screenTimeout` would know. A wake resumes a real scripted process; under a loaded full run that can
exceed 15s while being perfectly correct. Either the wait belongs to the harness — one constant,
raised once — or this test needs the same treatment the class got: wait on the thing rather than on a
clock. Nobody has measured how close to 15s a healthy wake actually runs, and that number is what
decides which.


---


## BUG-31 — `TestAHungWorktreeAddHasItsTreeReapedOnTheDeadline` races git against its own 2s test deadline, under load

**Observed 2026-08-26**, in `make ci` runs during unrelated work (the PR #122 kill-switch fix, which
touches no daemon code). Reproduced on `origin/main`'s daemon code — the branch that saw it changes
zero lines under `internal/daemon`.

```
--- FAIL: TestAHungWorktreeAddHasItsTreeReapedOnTheDeadline (17.10s)
    worktreespawn_unix_test.go:155: the post-checkout hook never recorded a pid at …/childpid
```

**A test-harness flake, not a feature bug — the feature it covers works.** The test hangs a
`git worktree add` with a post-checkout hook (`sleep 60 & echo $! > pidFile; wait`) and asserts the
daemon's git deadline bounds the add *and reaps the whole tree* (the `sleep 60` the hook spawned). To
run in seconds it compresses the deadline with `shortGitTimeout(t, 2*time.Second)` — production
`gitTimeout` is **2 minutes** (`worktree.go`). Under a loaded full run (`make ci`'s `-race` daemon
step, memory pressure) `git worktree add` takes longer than that artificial **2s** just to *reach*
the post-checkout hook, so the 2s deadline fires and kills git's group **before the hook ever runs**.
The deadline did its job — the hung add was bounded — but git died before spawning the tree the test
wants to watch get reaped, so the hook never records a pid and `recordedPid` (which polls for 15s)
gives up at line 155. Isolated it passes 4 of 5; under the gate's `-race` daemon step it fails
reliably.

**No live-user impact.** In production the deadline is 2 minutes and a real `git worktree add` reaches
its hook in seconds, so the deadline only ever fires on a genuinely hung add (a blocking hook, an NFS
stall) — which is exactly what it is for. The flake is the *test's* compressed 2s bound losing a race
to git-under-load, which the 2-minute production bound cannot lose.

**Same class as BUG-29** — a wall-clock bound in a test that only loses the race under a full loaded
run, so the gate is the one place it appears and the gate is the thing that must be trustworthy.

*What would settle it:* the test needs git to reliably *reach* the hook before the deadline fires,
then hang there. Either raise the compressed deadline enough to clear a loaded checkout (and keep it
well under the hook's `sleep 60`), or gate the deadline's start on the hook having recorded its pid —
so the bound measures the *hang*, not the checkout. The current 2s measures both.

**Fixed on `fix/ci-package-timeout-and-two-flakes` (PR awaiting merge), close to the second way.**
Re-read 2026-11-07: under CPU load 32–66 and a 120s fsync hammer it passed 45/45, git reaching its
hook in ~0.3s; a hook made to sleep 2.5s before it backgrounds its child failed it every time with the
logged symptom (17.18s). `git` now takes the caller's context and sets `gitTimeout` under it, and the
test, renamed `TestAHungWorktreeAddHasItsTreeReapedWhenItsCallEnds`, ends the call by hand once the
hook has recorded its pid, through the same cancel a deadline reaches; that slow hook now passes.
`TestAGitCallRunsUnderGitTimeout` pins that the call carries a deadline from `gitTimeout`, with one
already past, so nothing races a clock.


---




## BUG-21 — a fleet directory is never removed, and the 24-name pool is keyed on directory existence

**Fixed 2026-11-11** (branch `fix/done-fleets-leave-the-list`; the owner's ruling, via wake-orch, is in
`decisions.md`). `wake stop` removes a named fleet once it is down: under the fleet's own daemon lock it
removes Wake's files one by one, the lock last, then the directory (never the tree), and every old name
forwarding to it, so the name is free for `nextFleetName`. With no daemon it forgets the park book itself
and names each session. A crash's leftovers, an unreadable book or roster, or anything Wake does not
remove (`debug/`, a hand-made backup) keep the fleet, and so does a live daemon's lock. `wake fleets`
says what each fleet is (`running`, `parked`, `crashed`, `stopped`), read off the dial and the files
and never a lock. `FleetSocketPath` makes no named fleet's directory: the daemon makes its own as it starts, and a
bare `wake` makes the one it drew. `internal/daemon/fleetend.go`, `cmd/wake/fleetend.go`.

**Observed 2026-08-23: 9 of 24 fleet names are consumed on this machine, 5 of them by directories
with no daemon and no socket.**

`nextFleetName` computes "first free" from a `ReadDir` of `~/.wake/fleets/`. `wake stop` removes the
roster, the park book and the socket — and not the directory, the lock, the log or `mcp.json`. So a
stopped fleet holds its name forever, `wake fleets` lists it forever with no state column to tell it
from a live one, and **there is no verb that removes a fleet**. Past 24 the pool numbers to
`harbor-2`.

`FleetSocketPath` also creates the directory **before the command is validated**, so `wake --fleet
typo bogus` leaves one behind.

This is BUG-16 one level up and the same shape: `beginQuit` has no idle exit and `wake` has no
fleet-removal verb, so **both halves of a fleet's lifetime are create-only.** The ruling that a
directory with no socket is still a fleet is deliberate and right; what was never decided is whether
a fleet is ever *done*.

---



## BUG-25 — every *ordinary* ending leaves the process group alive, and then deletes the only record of it

**`wake stop` re-checked 2026-11-11: it sweeps every agent's group.** `TestAStopLeavesNothingOfTheFleetRunning`
(`internal/daemon/sweep_unix_test.go`) stops a two-agent fleet whose agents each left a child in their
group: the daemon exits and `kill(-pgid, 0)` is `ESRCH` for every group, and removing retire's sweep turns
it red. A real stop leaks anyway, through what claude puts *outside* the group: BUG-73.

**Mostly overtaken 2026-08-25.** Merged **#103** made `retire`'s clean non-park exit sweep the group
(`core.KillGroup(a.sess.Pgid())`), so the normal-exit path this opens with no longer leaks; and merged
**#105** (the old BUG-28) closed the un-huntable-record half, keeping the roster records a failed reap
could not finish. What is left is whether the other endings it names (`Stop`/`FrameStop`, `wake stop`)
still leak the group — re-check that against the tree before dropping this.

**Found 2026-08-23.** Which endings kill the group: context cancel, an oversized line, `agent.kill()`,
and shutdown past `quitGrace`. Which do not: **normal exit, `Stop`/`FrameStop`, park (`⌃C`),
park-all (`⌃Q`) and `wake stop`.** Every killing path is a failure path; every ordinary path reaps
the leader only.

That much is documented — `session.go` says *"anything a cleanly ended session left behind is
nobody's to reap. Wake does not hunt it."* **The unrecorded half is what happens next:** `retire`
and `completePark` remove the roster row, and the roster is `reapOrphans`' only input, while the park
book carries no PID by design. So a group with a live member and a dead leader is not merely
un-hunted — it is **un-huntable**, by this daemon, by `wake status`, by `wake stop` and by every
future daemon.

`deferred.md` records the first half and is now stale on the mechanism: it says the pgid *"must be a
pgid recorded on `Session` at spawn"*, and `Session.Pgid()` exists and is deliberately never cleared
for exactly this caller. The item is one call from closable.

---


## BUG-32 — `⌘←` / `⌘→` do nothing in the composer, where macOS puts line-start / line-end

**Observed 2026-08-28** typing into the query/composer: `⌘←` and `⌘→` — the macOS reflex for
jump-to-line-start and jump-to-line-end — move the cursor nowhere.

**Most of this is a ruling, not a mechanism that failed, and it is the same ruling the pane keys
turn on.** No macOS terminal transmits `⌘` to a tty, and bubbletea v1.3.10 names *nothing* for
`⌘`+arrow: its arrow table knows modifier params 2–8, `⌘` is bit 8, so `⌘→` is param 9 and falls off
the end. That is the measured reason moving the keys between panes is `⇧`+arrow and not the `⌘`+arrow
that was asked for — `TestNoKeyIsACtrlArrow`, `keyprobe_test.go`, and the write-up in
`decisions.md`. So the bytes never reach Wake: there is no `App.key` case or composer binding that
*could* act on `⌘←`, and adding one would bind a key that is never delivered — the exact trap that
once shipped the grid keys as unpressable chords.

**What works instead, and the one part that is a genuine casualty.** The composer overrides only
`InsertNewline`; everything else is the bubbles textarea's default keymap, so `⌃A` and `Home` reach
it as line-start, `End` as line-end (where the terminal sends them), and `⌥←` / `⌥→` are word
movement (needs Option→Meta, e.g. iTerm2's *"Esc+"*). **The exception is `⌃E`**: the textarea binds
it to line-end by default, but `App.key` takes `tea.KeyCtrlE` for expand (the documented ⌃E
collision) before the composer sees it — so the readline line-end chord is shadowed, and `End` is the
only line-end that fires.

**Which part is a decision.** The `⌘`-never-arrives half is settled and not fixable in Wake's key
layer, identical to the pane keys. The residual worth a ruling is the `⌃E` shadow, which leaves
line-end with no chord where the terminal sends no `End` key (a bare MacBook keyboard: `End` is
`Fn+→`).

**What would settle it:** either (a) accept it and document that macOS line-movement in the composer
is `⌃A` / `Home` / `End` / `⌥←→` (a `live-testing.md` note, since no `go test` has a `⌘` to press),
or (b) a Wake terminal-setup that remaps `⌘←/→` to deliverable `ESC`-prefixed sequences — the same
terminal-config side effect the `⇧↵` entry in `deferred.md` weighs and does not reach for.

---

## BUG-33 — a subagent's row in the right sidebar reportedly named `general-purpose` for a dispatch that was not

**Reported 2026-08-31**, secondhand: a session dispatching a named subagent (a custom
`subagent_type`, not the built-in default) showed `general-purpose` on its row in the right sidebar
instead. No transcript of the session was available to this investigation.

**Audited and not reproduced.** The whole path was read end to end: `core.taskUpdate` reads
`subagent_type` off `task_started`/`task_progress` unconditionally into `TaskUpdate.Type`
(`internal/core/protocol.go`); `Tasks.updated` (`internal/ui/tasks.go`) applies it to `Task.Type`
only when the frame carries a non-empty value, so `task_updated`/`task_notification` — which carry
none — cannot clobber what `task_started` set; and `subagentRow`/`subagentName`
(`internal/ui/rostersubs.go`) reads `Task.Type` first, with no fallback that could read as
`general-purpose` (`subagentUnnamed` is `"subagent"`). No cross-wiring, no keying bug: rows are keyed
on `task_id`, exact, including under two concurrent dispatches.

**Three live dispatches were then recorded against a real `code-reviewer` subagent definition** (not
committed — see below) to settle whether the CLI itself was at fault: a single dispatch, two
concurrent dispatches with different `subagent_type`s, and one against a nonexistent type (which the
model declined to attempt, so it settled nothing). In every completed run, `task_started`,
`task_progress` (when it fired) and the tool-use receipt all carried the real subagent type
end to end — never `general-purpose`. **The mechanism this entry was written to find was not
found.**

**Why nothing was committed.** The corpus rule (`CLAUDE.md`'s "Never test against a live LLM... any
session that misbehaves in real use gets recorded") calls for exactly this — record the session that
went wrong. But the session that went wrong was never available to record: the report was
secondhand, the reporter's own transcripts do not carry the frames in question (Claude does not
persist `task_*` system events to the on-disk transcript at all — confirmed by scanning a large local
corpus of real sessions for `type":"system"` subtypes and finding none), and a *fresh* recording that
reproduces the correct behavior is not evidence of the bug — it is evidence against reproducing it
under the conditions tried. Committing it would have added a fixture that asserts nothing this entry
is about.

**What would settle it, if it recurs.** The three live tests above never got a `task_progress` frame
to fire (both dispatches finished before one arrived) — that is the one lifecycle shape this audit
could not exercise, and `TaskUpdate.Type`'s own doc comment already flags it as unverified for
anything but `general-purpose` in the recorded corpus. If it recurs, the one fact worth capturing
under `--debug-file` (`CLAUDE.md`'s per-session logging) is whether a `task_progress` frame for that
dispatch ever carries a *different* `subagent_type` than its `task_started` — that is the only gap
this audit did not close.

---

## BUG-34 — a DM's done line read `✻ … done 10:41 PM` while the agent was actively calling tools

**Reported 2026-09-01**, with a screenshot: an agent had entered a worktree and was reading files and
running bash — visibly, in the transcript — while the line above the composer read
`✻ Computed for 2h 24m · done 10:41 PM`. The summary claimed the turn was finished on a pane where
the next turn was plainly in flight. The reporter added that it also tends to strand a done line
**after answering a question or accepting a permission** — the same root cause, sharpened (below).

**Root cause: `idle` is not "not working," and the done line trusted that it was.** `stateLocked`
(`internal/daemon/agent.go`) reports `StateIdle` whenever `!a.owed` — no turn is owed *to Wake*. Wake
spawns every agent `--brief`, and the daemon header plus `deferred.md` both spell this out: an agent
that self-starts a turn, or continues a long job between turns, owes Wake nothing and reads idle while
it works. The done line's gate (`DM.showsDone` = `State==idle && !doneAt.IsZero()`) took that idle as
"turn finished, nothing happening." A prior turn had set `doneAt`/`turnDur`; the summary is meant to
stand only "until the next turn," and its **only** end-mechanism was `WithStatus`'s
working→idle→**working** report edge — which never fires when the daemon cannot see the new turn. So
nothing forgot the stale summary, and it stood over live tool calls.

**The permission/question sharpening.** An unowed turn that hits a permission is `StateBlocked`
(`pending>0` overrides `!owed`). Answering it clears the ask, and `stateLocked` then returns **idle**
(not working — the turn is still unowed) — a `blocked→idle` edge `WithStatus` *captures a done line
on* (`TestABlockedTurnStillRecordsADoneTime` is the legitimate case it cannot be told apart from). So
accepting a permission on an unowed turn mints a *fresh* wrong done line, and the granted tool then
runs — its result is a `KindToolResult`, not a new block — so the summary stands for the whole length
of that tool (a long bash → a long-lived lie).

**Fix (`Agent.notDone`, `internal/ui/fleet.go`; in `turnoutcome.go` since 2026-11-07).** The client sees the events the daemon's `owed`
model cannot: the agent's own new-turn content forgets the done summary in `fold` — `KindToolUse`,
`KindToolResult`, `KindAssistantText`, `KindThinking`, all gated `ev.Subagent==nil` (a subagent
streams past the parent's result and is not the agent's turn). It is the mirror of `WithStatus`
reconciling `inDM` off the report because a gap can eat the `KindTurnEnd` — here the report is blind
and the event stream is the observable. A **streaming preview** forgets it on the DM's own
`showsDone` instead (a partial never reaches `fold`; thinking deltas are dropped, so only a completed
`KindThinking` block clears through `fold`). While such a turn runs the pane draws the live
preview/activity but not the false "done."

**Not fixed here: the daemon still reports idle for a working self-started turn.** That is the
deliberate liveness model (`agent.go`'s header: being wrongly idle is harmless, wrongly silent invites
a kill) and the open "done state" design in `deferred.md`. This entry closes the *lie* — a done line
over live work — not the deeper question of a working line for a turn Wake did not initiate.

---

## BUG-35 — the done line still stood while a *background subagent* edited beneath it (BUG-34's one uncovered path)

**Reported 2026-09-07**, with a screenshot: `✻ Squared for 15m 45s · done 1:13 PM`, no beating
heartbeat, while `Edit(…)` calls streamed into the pane. BUG-34's `notDone` did not catch it.

**Root cause: `notDone` excludes a subagent's frames by design, so a *background* subagent leaves
the parent's `doneAt` standing.** BUG-34 clears the done summary on the agent's own new-turn content,
all gated `ev.Subagent==nil` — a subagent streams past the parent's result and is not the parent's
turn, so the room must not attribute it. That exclusion is right for the room but wrong for the done
line: a *synchronous* subagent keeps the parent owed (`StateWorking`, so `showsDone` was already
false), but a **background** one lets the parent's turn end (`doneAt` captured) and go idle while the
subagent edits on — and its `Subagent!=nil` frames never clear `doneAt`. The drawn pane already
self-corrects for the agent's *own* content (`dmFor` refreshes `d.Agent` from the fleet every render;
`fold`'s `notDone` runs per event), so this subagent path was the only survivor.

**Fix (`DM.subRunning`, `internal/ui/dmbeat.go` + `appview.go`).** `showsDone` gains `&& !d.subRunning`,
set for the draw by `dmFor` off `Fleet.RunningTasks(id)` — the same list the sidebar draws. The
parent's turn genuinely ended, so `fold` still keeps `doneAt`; the *display* gate is what says the
agent is not "done" while work it launched runs. Verified against the recorded async shape
(`testdata/stream/subagent-no-forward-async.jsonl`): `task_started` (`local_agent`) → `RunningTasks`
non-empty → line suppressed; `task_ended` → line returns with `doneAt` intact.

**Two caveats carried, not fixed.** A task row that never gets its terminal frame (dropped in a gap,
or an unrecorded subagent-failure path — `deferred.md` notes nothing records how a subagent fails)
keeps the line hidden until the agent's next turn or a park; a stuck row was only a phantom sidebar
entry before and now costs the done line too. And on return the line shows the *parent's* turn-end
wall-clock, not the subagent's finish — defensible, since the parent's own turn is what ended.

---


## BUG-36 — the sidebar heartbeat dies mid-tool: a long `bash` reads `silent`, a self-started tool turn reads `idle`

**Observed 2026-09-12**, operator-reported: *"sometimes the heartbeat 'dies' in the sidebar but the
agent is still working … usually when using a tool like bash."*

**Root cause.** `agent.stateLocked` decided `working` from `owed` and elapsed quiet alone. A single
slow tool call — a build, a test suite, an install — emits the `tool_use` frame and then nothing at
all until its `tool_result`, so after `silenceLimit` (5 min) an *owed* agent reads `silent`, and a
turn the agent started on its own (owed false, e.g. `--brief`) reads `idle` from the first
`tool_use`. Either way `rpc.StateWorking` is lost, and `internal/ui/roster.go`'s `rowGlyph` only
animates on `StateWorking` — so the glyph goes static, the heartbeat "dies," while the agent is
working perfectly well. The DM working line vanishes for the same reason.

**Fix.** `stateLocked` gains a `case a.tool != ""` arm returning `StateWorking`, after the `blocked`
(pending) check and before the `!owed`/silence arms. `a.tool` is set on `KindToolUse` and cleared on
`KindTurnEnd`, so it is non-empty exactly while a turn with a tool in it is in flight — which is work
whoever started the turn. The two sharper liveness nets are untouched: a failed stdin write still
reports `silent` at once (`a.unreachable != nil`, checked earlier), and the OS probe
(`probeQuietAgents`) still reclaims a process group that is genuinely gone.

**Residual — the window this widens, and why it is acceptable.** A process that dies *mid-tool* while
a grandchild holds its stdout open (`a.tool` still recorded, `owed` still true, the pump parked in
Scan) now reads `working` rather than flipping to `silent` at the 5-minute mark. It is caught the
moment anyone writes to it (failed write → `silent`), and reclaimed when the OS probe's own decaying
schedule confirms the process group gone (up to ~`probeCeiling()`, 30 min capped, after the first
probe), at which point it jumps to `ended`. `silent` bounds a report and never a kill, and this
corner is indistinguishable from a long tool from the stream alone — so the trade is a dim-glyph
signal on a rare, self-resolving corner against an animated heartbeat on the common case the state
exists to serve. The owner chose this scope over a new state or a raised limit.

**A pre-existing test flake fixed alongside.** Running the gate surfaced
`TestTheWholeLifecycleComposesFromAKeyboard` failing at `lifecycle_unix_test.go:189` ("the park book
still holds … after the session was woken") — reproduced on `origin/main` too, so unrelated to the
fix above. It is the wake-side twin of the race `awaitParkBook`'s own header describes on the park
side: the durable record is deleted in the launch outcome (`parkLaunchOutcome` →
`settleParkReservation` → `parked.commit`), which can settle a beat *after* the woken session first
reports `idle`, so a single-shot `parkBookRecords` read right after `awaitSessionState(StateIdle)`
loses the race under a loaded full run. Fixed by waiting — `awaitParkBook(t, socket)` for empty — the
same treatment the class (BUG-3/6/7/15/29) got. Safe in the window: the record is reserved and
`resumeSafe` refuses any second process under the id, so nothing double-spawns before the commit.


---

## BUG-37 — the working line beats on while only a *background subagent* runs (BUG-35's inverse, on the daemon side)

**Reported 2026-09-14**, with a screenshot: `✻ Fossicking… (1m 17s)` beating in a DM whose own turn
had ended, with a background subagent (`opus48-worker`) still running beneath it. Where BUG-35 was the
*done* line standing while a background subagent worked, this is the *working* line beating after the
parent is done — the same background-subagent path, seen from the state that precedes `doneAt`.

**Root cause: the daemon attributed a subagent's forwarded `tool_use` to the parent.** `agent.observe`
set `a.tool`/`a.toolArg` from every `KindToolUse` frame, without the `ev.Subagent==nil` gate the rest
of the tree takes on tool activity (`ui/fold`, and this same function's `prs`/`goal`/`loop` folds).
Wake spawns with `--forward-subagent-text`, so a background subagent's tool calls arrive as ordinary
`KindToolUse` frames with `Subagent!=nil`. BUG-36 made `stateLocked` read `a.tool != ""` as
`StateWorking`; so although the parent's own `KindTurnEnd` cleared `a.tool`, each subsequent forwarded
subagent tool call re-set it and flipped the parent back to `working`, and the working line drew off
`StateWorking`. Confirmed against `testdata/stream/subagent-background.jsonl`: `task_started`
(`local_agent`) at frame 14, the parent's `result` (turn end) at 29, then forwarded subagent tool
frames 30–76 — each of which re-set `a.tool` before the fix.

**Fix, part 1 (`internal/daemon/agent.go`).** Gate the `KindToolUse` assignment on `ev.Subagent==nil`,
matching the tree's rule: a subagent's tool is not the parent's own turn. The parent now reads idle
once its turn ends; the working line stops, and BUG-35's `showsDone`/`!subRunning` already keeps the
done line hidden too, so the pane goes quiet with the subagent in the sidebar — Claude Code's own
behavior.

**Fix, part 2 (the fork consequence the owner chose to keep).** Reporting the parent idle relaxed a
*second* gate: `forkRefusal` refuses `working`/`blocked`/`silent`, so ⌃F fork — previously refused
throughout a background dispatch *because the parent misreported as working* — was now permitted while
the subagent still wrote the parent's transcript. That incidental refusal was itself a symptom of the
bug, but forking a transcript a subagent is concurrently writing is the unrecorded concurrent-flush
case `forkRefusal` refuses a working parent for. `forkRefusal` reads State/Name/ID alone
(`forkgate_test.go`) and cannot see a subagent, so the guard lives in `forkSource`, off the live
agent: a per-agent `runningSubs` set folded from the dispatch lifecycle (`trackSub`, keyed on
`TaskStarted`/`TaskEnded` phase — the running-and-openable subset of `ui.Tasks`, agent tasks only,
since a shell forwards nothing into the parent's conversation), and `forkSource` refuses an idle
parent with a live one, pointing the operator at waiting or stopping the turn. Scoped to `StateIdle`:
an ended or parked parent's process is gone, so nothing is writing.

**Two residuals, documented not fixed** (found by the adversarial review). **(1) A missing terminal
frame leaves a stale entry.** A dispatch that never gets its `task_ended` — dropped in a gap, or an
unrecorded subagent-failure path — leaves a stale `runningSubs` entry, so a fork of that idle parent
stays refused **until the session is parked or ends**; nothing else reconciles the set, and a later
parent turn does *not* clear it (only `TaskEnded` does). This is the same fidelity the sidebar's
`RunningTasks` already ships with — it too retires a row only on a frame — and the trade errs toward
refusing a fork rather than shipping one whose contents are unknown. **(2) The parent's own completion
turn is not covered.** After the subagent's `task_ended`, the parent often writes a completion turn
reacting to it; that turn is **unowed and toolless, so it reads idle** (`stateLocked`'s own residual,
BUG-36), and this guard — which tracks the *subagent*, now finished and no longer writing — does not
extend to it. A fork in that brief window is the general "forking a parent mid-unowed-turn" gap
`forkRefusal` has always had for `--brief`, not the subagent-write hazard this guard closes; covering
it would mean solving the unowed-turn-reads-idle problem the owner scoped out in BUG-36.

## BUG-38 — a click in a tall query does not move the caret, and highlight-then-⌫ deletes nothing

**Reported 2026-09-27**: once the query outgrew the box, a click on a typed character left the caret
where it was; the owner then found highlight-to-delete dead the same way, while highlight-to-copy
still worked (copy reads the drawn rows; the other two map them back to the draft).

**Root cause: the drawn-row → draft mapping counted rows from the draft's top.** `composerRowStarts`
enumerated display rows from row 0 and declined any draft with more rows than the box draws (more
than 10, fewer in a short pane), because bubbles keeps the view's scroll offset unexported. Both
`caretAtPoint` and `deleteSelected` inherited the decline, and both tests pinning it called it
intended. Worse, it *misplaced* rather than declined when a line exactly fills the width: bubbles
wraps a one-space row after such a line that its `CursorDown` clamps short of, so the walk
under-counted and returned `ok` over the wrong rows. And `placeCursor` climbed at most 10 rows, so a
deep caret landed on the wrong line even where the mapping held.

**Fix (`composerdelete.go`).** The window is found from the caret: `reposition` leaves the caret on the
bottom drawn row of a tall draft and the view at the top of one that fits, so the first drawn row is
the caret's less up to `bound-1` rows. `drawnRowStarts` walks there and down on a copy, stepping by
column within a line (`rowUp`/`rowDown`, which reach that trailing row), bounded by the box. It runs
at the press on the composer *as drawn* — a menu changes the box's height from the stored one — and
rides in `composerDrag` beside the rows. `placeCursor` hops logical lines, linear in the draft. A
click then scrolls the clicked row to the box's bottom, as ↑↓ do (owner's choice over keeping the
view still, which would mean changing `reposition`'s scroll policy).

**Two stale-mapping paths the adversarial review found, fixed with it.** `drawnComposer` sized a DM
without `WithCompacting`, which `dmPane` draws: in a short pane the compacting bar takes a row from the
box, so a press mapped against a box two rows taller than the one on screen. And an image read or a
rewind's prefill edits the draft without a keystroke, so a highlight taken meanwhile kept rows that
no longer mapped, and ⌫ deleted a neighbouring run; both now drop that pane's query-box selection
(`droppedComposerSelection`), as a keystroke does.

**Two residuals on the same bubbles wrap, not fixed here.** (1) **↓ cannot cross a full-width line
mid-draft**: `CursorDown` stalls on it, so `CanCursorDown` reads false. (2) A draft that fits and ends
in a full-width line leaves the caret on that trailing row, **below the fitted box** — `draftRows`
counts the row as padding, so the caret is not drawn until the next character.

---

## BUG-39 — a conversation's `@` hid every session named with a space

**Reported 2026-09-29**: the owner's `@` menu left out most of the Claude sessions open on the
machine. The one-shot `/list-agents` listed 29 and `core.PeersFromListAgents` read all 29, but
`conversationMenu` dropped each name holding whitespace — 10 of them, every hand-named interactive
session (`/rename` takes spaces; Wake's own names never hold one).

**Root cause: the drop assumed a spaced name cannot be one mention.** Claude Code's cross-session
messaging docs say otherwise: a name with a space or any character outside letters, digits, `-` and
`_` is typed in double quotes, `@"release notes"`, and its typeahead inserts the quotes.

**Fix (`completionpeers.go`'s `peerMention`, `completion.go`'s `mentionStem`).** A listed session is
offered bare when every rune is an ASCII letter, digit, `-` or `_`, and quoted otherwise, so a
non-ASCII letter is quoted too (a quote claude did not need costs nothing). A name is offered only
when its row draws exactly what ⇥ inserts: no `"` (it has no escape), no whitespace but single
spaces (`optionRow` collapses the rest, so `foo bar` and `foo  bar` would be one row), and every rune
graphic — which drops the raw escape bytes and bidi overrides `main` offered and drew. An open quote is one token through its spaces (`@"release n` narrows), ending at the closing
quote or anything no offered name holds, so a stray `@"` never turns the prose after it into a
mention; and an opening quote begins a name even past a `/` (`canBeginName`), since no path holds a
quote. Subagent types keep the whitespace drop: `@agent-<type>` is the one form claude resolves
headless (findings §3).

**Residual, not changed:** an outside session sharing a fleet agent's name (another fleet's
`manager`) is still dropped by `heldNames` — `@manager` would name both, and claude would have to ask.

---

## BUG-40 — a local command's reply was one paragraph in a conversation

**Reported 2026-09-30** (seen on PR #134's video): `/list-agents` in a conversation drew its
session rows run together as one reflowed paragraph. `/cost`, `/config`, `/mcp` and `/agents` did the
same — their rows, and `/cost`'s aligned columns, folded into prose.

**Root cause: the reply was drawn as markdown.** A local command's text reaches the DM as assistant
text marked `LocalCommand` (a `<synthetic>` frame), and `kindBlock` sent all assistant text through
glamour, which reads a single newline as a space. Claude Code draws local-command output as its
lines. Probed 2026-09-30 (2.1.285, sterile `HOME`, local commands only): of `/context`, `/cost`,
`/usage`, `/stats`, `/config`, `/mcp` and `/agents`, only `/context` replies in markdown, opening with
`## Context Usage`.

**Fix (`dm_blocks.go`'s `drawnAsLines`, `localReplyBlock`).** A local command's reply is drawn as
its lines — indentation and column alignment kept, wrapped to the pane one margin in — unless it
opens with a markdown heading, as `/context`'s does. The same predicate sends its copy through
`typedRejoins` (`copytext.go`), so a copy gives back the rows the command printed.

**Not changed:** the room still draws a public local reply (`@name /list-agents`) as markdown.

## BUG-42 — a subagent's hand-back came back as the operator's own turn

**Reported 2026-10-03** (screenshot of a reopened conversation): a code-reviewer subagent's final
report was drawn as `› you`, envelope and harness guidance included, while a peer's message right
after it drew as `↪ steer`.

**Root cause: an envelope core did not know.** A subagent in auto mode reports through
`SubagentHandback` (claude 2.1.271+), which arrives as an `<agent-message>` user line instead of the
`<task-notification>` core already drops. Live it is an Echoed replay, dropped; on disk it is a plain
string user line, so a reopen, the rewind picker and `↑` all took it for a typed turn. The same
audit found skill bodies, image notes and idle notices restoring the same way: core read no
`isMeta`. `docs/superpowers/notes/2026-10-03-subagent-handback-findings.md`.

**Fix (`isAgentMessage`; `decodeTranscript`'s `isMeta` fail-safe).** The envelope yields no event on
either wire, and an `isMeta` line's plain user turn is dropped on disk. **Decision:** hidden, not
drawn as a peer line (owner, 2026-10-03). A reopened conversation therefore shows no ending for a
subagent that handed back. A DM-only restored ending line is the follow-up offered.

---

## BUG-41 — `@"fable wake"` came and went: one renamed session emptied every `@` menu

**Reported 2026-10-03**: `@"fable wake"` was offered in a conversation only some of the time,
and never in the room. The daemon log held nine `could not list the machine's Claude sessions:
its listing is a shape this build cannot read`, the first three seconds after the operator's
`/clear` then `/rename at-agent-bug` in one agent's conversation.

**Root cause: a renamed session's row has a fifth column.** claude 2.1.288 lists a session renamed
after holding its name a while as `[idle]  ·  wf-delta  ·  says it was wf-alpha until 3s ago  ·  <cwd>
·  started 1m ago` (`testdata/stream/list-agents-bare-renamed.jsonl`). `peerFromRow` wanted exactly
four columns, and `PeersFromListAgents` refused the whole listing for one row it could not read, so
the daemon answered every `@` opening, in every fleet on the machine, with no outside sessions until
the annotation aged out. Any Wake `/name` or typed `/rename` of a long-lived agent set it off.

**Fix (`localreply.go`'s `peerFromRow`, `peersFromRows`).** The renamed row is read under its new
name only — a name is never an alias. A `[state]` row of a shape never shown is dropped and counted
while the header and its count still hold, so the next column claude adds costs one session rather
than the menu; the daemon logs the count, never the row (owner's ruling, 2026-10-03, decisions.md).

**The room never offered it:** by the 2026-09-27 ruling its `@` held fleet names only. Behind a
leading `@who ` that ↵ sends to that one live agent it now offers that agent's conversation menu
(`completion.go`'s `behindAddressee`). A bare `@"fable wake" hi` as the room's leading mention still
goes to the manager, which has no `SendMessage` — the manager relay is its own branch.

---

## BUG-43 — a conversation's `ctx:` read 0% for one turn on a 1M session — PARKED, not reproduced

**Reported 2026-10-03** by the owner: a conversation's status bar showed `ctx:0%` on a
`claude-opus-5-5[1m]` agent, then read correctly again after its next turn. The daemon's report
held 1,000,000 / 627,155 for that session (≈ `ctx:37%`) once the owner asked. The turn before the 0%
had ended on a network failure (`ENOTFOUND`, after claude's own retries); it may or may not be related.

**What is known.** `contextLeft` reads 0% only when the level is ≥ 99% of the window. The session never
held more than ~640k, so the window the bar held must have been under that. The only writers of
`ContextWindow`/`ContextTokens` are a result frame's facts (`resultFacts`: `modelUsage`'s window,
`usage.iterations`' last element) and the daemon's report built from the same frames. Result frames
are not kept on disk, so the frame that set it cannot be read back.

**Ruled out, each recorded under the owner's permission (scratch takes, not in the corpus):**
- A subagent's smaller-window model: `modelUsage` keeps every model the epoch used, and the largest wins.
- A mid-turn API failure (proxy cut after two tool round-trips), retries off and on, on haiku and on
  `opus[1m]`: the error result still carries `iterations` with the last good call, and the 1M window.
- Mid-turn deliveries (steer's 30 recordings on `feat/steer-mid-turn`): every result sane.
- The API omitting `iterations`: all 850 real assistant usages in that session carry it.

**Parked by the owner, 2026-10-03.** The design not built: the daemon logs a result's figures (model
keys, windows, level) when one leaves a session at or past its window, and the bar keeps its last sane
figure instead of drawing a level at or above its own window.

---

## BUG-44 — the confirmed model wore backticks, and a session with no effort set never got one

**Seen 2026-10-03** while recording the manager relay; checked by fable wake against the owner's own
transcripts. Since claude 2.1.28x a bare `/model` replies `Current model: \`Opus 5.5 (1M context)\`
(effort: xhigh)`, the name in backticks (`testdata/stream/bare-model-effort.jsonl`). `ModelFromModelReply`
trimmed the prefix and the clause but not the backticks, so every confirmed model - the name the status
bar prefers - carried them. A session with no level set replies with no clause at all
(`bare-model-no-effort.jsonl`), and `confirmModelLocked` required the clause, so it never confirmed
the model either.

**Fix (`localreply.go`'s `ModelFromModelReply`, `probe.go`'s `confirmModelLocked`).** The backtick pair is
trimmed. A reply is known by one name in backticks, or in the older shape by a valid clause, and only a
local command's reply is read - every recorded one is - so an agent's own prose that opens
"Current model:" confirms nothing (both reviews). The model is confirmed with no level, and the level
only with its clause; a reply with no clause leaves the level as it was, since the report falls back to
the level Wake asked for and an empty confirmation could not show through it.

**Not a bug, now pinned:** a probe's reply on disk is a `system/local_command` record the transcript
decoder drops whole, with or without the clause (`testdata/transcript/model-reply-*.jsonl`), so it never
restores as speech.

## BUG-45 — an idle agent with a background shell running read ✔ done, and nothing said a shell was running

**Reported 2026-10-06**, with a screenshot: `merger` had started `make ci` with Bash `run_in_background`, ended
its turn and gone idle. The roster drew `✔ merger`, the DM `✻ … · done 8:34 PM`, the strip `N done` - and no row,
anywhere, said a shell was running.

**Root cause: `Fleet.RunningTasks` dropped every shell.** It kept `Running && (Openable() || Workflow)`, and a shell
is neither - it forwards no frames, so nothing can be opened. Every "is anything still running" gate reads
`len(RunningTasks) > 0` into `turnDone`'s `subRunning` (`Fleet.done`, `dmFor`, the roster row, the strip), so a shell
never counted and an idle agent with a witnessed turn was done. The wire side was fine: `task_started`
`local_bash` decodes to `core.TaskShell` and the daemon retained it. The shape is
`testdata/stream/interrupt-cancel-queued-empty.jsonl`: the shell starts at line 38, the turn's `result` is line 45,
and the shell's endings come at 63-64. A short foreground `Bash` emits no task frame; a long one does
(`midturn-absent.jsonl`, `is_backgrounded:false`), so a `⎿ shell` row also shows while a long foreground command
runs - the agent is working then, and the ✔ is unaffected.

**A second way a shell stopped being running, found in review.** `task_updated` was always read as an ending, but it
also patches `is_backgrounded` - ⌃] (send-now) moving a foreground `Bash` to the background
(`midturn-now-human.jsonl:36`, `midturn-recall-now.jsonl:40`) - and names no status. Read as an ending it dropped the
shell from the UI list and the daemon's replay set while it ran on, the same bug by another road. A frame that names
no outcome is no ending (`core.taskUpdate`); `TestAShellMovedToTheBackgroundStaysRunningThroughTheRecordedTurn`
replays both recordings through the decoder and the fold.

**Fix.** `RunningTasks` lists running shells, and `Task.Selectable()` (agent or workflow - the old filter) is what the
cursor and a click ask: `walkable` skips a shell, and `Roster.At` and `boardHit` return its agent with no dispatch, so
nothing opens an empty pane. Drawn by `shellRow` (`⎿ shell <description>`, the roster and board list); a tile counts
shells apart from subagents. One choke point, so ✔, the done line and `N done` agree.

**A shell outliving its process in the fleet is the common case here, not BUG-35's rare residual.** A graceful
park closes stdin, and claude then kills the shells it tracks and reports them (`task_updated` killed,
`task_notification` stopped end `interrupt-cancel-queued-empty.jsonl`, `midturn-now-human.jsonl` and
`midturn-recall-now.jsonl`, whose recorders only closed stdin) - but a crash, a kill, or a frame a slow client
dropped delivers no ending. So the parked or ended report is the second observable, as it is for `doneAt`:
`Fleet.WithStatus` forgets `f.tasks` on it, and the daemon's `finish` clears `a.runningTasks` so a late client is
not replayed a shell that is gone. Without the first, a woken agent kept a phantom shell and never read ✔ again.
A park does not sweep the process group (a parked session's untracked children are its woken world), so a shell
claude failed to kill outlives the park; Wake draws nothing for a parked agent either way.

**What it changes beyond the report.** A long-lived shell (a dev server, a `Monitor`) holds the ✔ and the done line
back for as long as it runs - the point of the fix. `subRunning` also gates the loop-wait line, so an idle agent with
a live `/loop` and a running shell draws no beat line in its pane (the sidebar carries both rows).

**Carried, not fixed.** A shell whose terminal frame is lost in a gap holds the ✔ back until the next turn or a park
(BUG-35's caveat). `⌃C` on an idle agent kills its running shell with the process; there is no refusal and no notice,
and a one-line "parking @x ends its running shell" is the owner's call. `forkSource` stays agents-only: a shell writes
nothing into the transcript.

**Not reproduced: "the check did not change while it answered a room message".** The owner saw `✔` stay and the done
time not move after a 9-second turn. The merger was not stuck (its transcript shows the turn and its `make ci` was
still running), and a probe through the real daemon `agent` on this shape reports idle → `working` at the send →
idle at `result`, the shell staying tracked. The one code path that explains both is a lost `working` push
(`fanOut` pushes only on a transition and `doneAt` is captured only at a witnessed working→idle edge; a slow client's
`clientQueue` or the inbox ring can drop a frame), or a UI process older than its daemon. No code change until it
reproduces: ask for the DM's done time after such a turn (8:34 = the edge was missed), any gap notice, and the
daemon log around the turn.

---

## BUG-46 — a just-spawned agent's `/` menu offered none of its skills

**Reported 2026-10-06** by the owner: typing a first brief to a fresh agent in the room and ending it
with `/complete-linear-ticket` drew no menu, and `⇥` did nothing. The same agent offered its skills
once it had taken a turn.

**Root cause: the menu reads `Agent.advertised`, and the only thing that fed it was `init`.** Claude
sends `init` per turn, so an agent that has not taken one advertises nothing, and the menu has
nothing to offer (`decisions.md`, 2026-08-28, which had left this half alone).

**Fix (`control.go`, `daemon/mcpask.go`, `daemon/fanout.go`).** The `initialize` handshake the daemon
already sends at spawn is answered with the session's commands, recorded 2026-10-06 on 2.1.289
(`testdata/stream/initialize.jsonl`). The airlock reads each entry's name onto the receipt's
`SessionFacts.SlashCommands`; `handshakeAnswered` keeps them for the report when the agent has none
yet, and `fanOut` pushes a status because nothing else changes for a quiet agent. An init's list is
never replaced by the handshake's. The reply still reaches no window; a refused one folds nothing.
Regression tests, red without the fix: `core`'s `TestTheHandshakesReplyCarriesTheSessionsCommands`,
`daemon`'s `TestAFreshAgentReportsTheCommandsItsHandshakeNamed`, and the pty
`TestAFreshAgentsSkillsCompleteInTheRoomBeforeItsFirstTurn`. `ui`'s
`TestAFreshAgentsReportedSkillsCompleteAtTheEndOfALongBrief` pins the report → menu → `⇥` path the
owner's brief takes. A side effect, pinned by `TestAHandshakeNamingListAgentsListsTheSessionsBeforeAnyTurn`:
the `@` menu's machine-session listing, gated on some agent's claude naming `list-agents`, now opens
before any turn too.

**Not changed:** the same reply's `agents` would fill the `@agent-<type>` menu of a fresh agent; the
scrubber still deletes it until something decodes it.

---

## BUG-48 — a wrapped link's underline ran through the row's padding to the pane's right edge

*Numbered BUG-45 in PR #155's title and commits; renumbered because #154 merged first holding BUG-45.*

**Reported by the owner, 2026-10-06,** from a screenshot of a list of links: a link glamour wrapped across rows
was underlined past its last glyph, through the blank cells to the pane's edge. **That shape (a list)
was already fixed by `0ea85f0` on 2026-09-30**, and the window it was seen in predated that build.
This entry is for the shapes still broken on main afterwards: a paragraph with a long URL, a line
opening with a URL or a link, a block quote, a heading that is a URL, strikethrough, and an image's URL.

**Root cause: glamour pads before it resets.** glamour v1.0.0's margin writer pads a row through
muesli/reflow's `padding.Writer`, whose write on `\n` pads before it resets, so the blanks land inside
the span the row ends in (`…https://jobs.example.␣␣␣␣␣ESC[0m`). `sealRows` only closed a style still on
at the row's end, so such a row read as sealed; `reflowProse`'s rewrap repairs list rows only.

**Fix (`markdown.go`'s `sealRows`, `parkPadding`).** `sealRows` moves each row's trailing blanks past
its last escape first (`trimRightCells` keeps every escape, in order, so the row keeps its cell count).
A row whose trailing blank is drawn with a background or in reverse keeps its blanks where they are:
chroma's catppuccin themes paint a diff fence's `+`/`-` lines, the line's own trailing spaces included,
and a blank a terminal shows is text (Codex's review; `paintsTrailingBlank`, `sgrPaint`); for the same
reason `sealRows` closes a painted span still open at a row's end after its blanks, not before them. Guards
(`padstyle_test.go`): `TestAWrappedStyledSpanNeverStylesThePadding` (twelve shapes, every width from the
floor to the widest shape's longest line, no trailing blank drawn with any style on),
`TestADiffFenceKeepsItsOwnTrailingBlanks`, and `TestParkPaddingKeepsTheRowsCells`. `trimRightCells`,
now run on every row, gathers its escapes in one pass: a quote row carries one per padded cell.

**Also found:** a fenced block's rows were padded inside a foreground-only span as well. That is
invisible on a blank cell and the fix moves those pads too; a table never carried one.

---

## BUG-47 — a long streamed answer scrolled inside a three-row box while the transcript never moved

**Reported 2026-10-07** by the owner: in a conversation whose transcript already filled the pane, a
long answer streamed into a box three rows tall at the bottom, scrolling its own text, while the
conversation above it stood still and the answer's start was cut off. Claude Code pushes the whole
transcript up a row at a time as the answer grows.

**Root cause: `DM.previewCap` took `max(blank, minPreviewRows)` capped by the room, and `blank` is
negative over a full transcript.** The cap is three there, by the 2026-09-10 design that grew the
preview only into rows the transcript was not using. Preview rows are chrome, so a bigger preview
would have cost the transcript its rows, which that design refused to do (`decisions.md`, 2026-08-15,
its 2026-10-07 amendment).

**Fix (`partial.go`, `dm.go`, `followbanner.go`, `expand.go`).** `previewCap(following)`: a reader who
follows the newest line gets the pane's room (the pool less the transcript's one-row floor); one scrolled
back keeps the old formula, so nothing they read moves. The composer's ceiling leaves the preview's rows
out and the preview is capped against the composer as drawn, so the draft wins. Every return to the
newest line goes through `DM.followed()` (⌃E, the banner click, a fold, a subagent view, a restore),
and `ScrollUp` settles the stored layout to the drawn one before it moves and holds the bottom line across
a change of cap; the layout also settles when the preview clears. `SetSize` and `Append` pass the
`following` they sampled, because `tr.atBottom()` is stale after a width re-wrap. A stored composer
write (`WithComposer`) settles the layout too, so a draft sent or deleted mid-answer gives the preview
its room back (`TestAComposerThatShrinksGivesThePreviewItsRoomBack`). `View` re-lays when a menu is up over a preview above
the floor, since a preview at its ceiling made the menu's rows and the dropped `composerGap` cancel in
`chromeHeight`.
Regression tests, red on the unmodified tree: `TestAStreamedAnswerPushesTheTranscriptUpAsItGrows`,
`TestEveryReturnToTheNewestLineRestoresThePreviewsRoom` (wheel, banner click, ⌃E),
`TestTheDraftWinsOverAFullPreview`, and the follower half of
`TestThePreviewFillsAnEmptyPaneAndAFullOneGivesAFollowerItsRoomAndAReaderBackTheFloor`.
Round 1 of review added, red before their fixes: `TestAWheelNotchMovesTheDrawnBottomLineByExactlyTheNotch`,
`TestAStoredFullPreviewLayoutDoesNotOutliveItsPreview`, `TestAParentTalkingDoesNotSqueezeASubagentView`,
`TestFoldingALongResultOverAStreamingAnswerRestoresThePreviewsRoom`,
`TestADragThatPullsAFollowerBackMapsThePointerIntoTheNewWindow`, and the sweep's menu case (a menu
under a draft in a tight pane drew two rows too many). Pinned green beside them:
`TestAScrolledBackReaderKeepsTheFloorWhileAnAnswerStreams`, `TestAMenuTakesItsRowsBackFromAFullPreview`,
`TestTheFinishedBlockReplacesAFullPreviewInPlace`, `TestThePaneIsItsHeightAtEveryPreviewSize`.

**The owner's rulings.** Following gets the pane (pushing the transcript up is the behaviour asked
for). **The draft wins over the preview.** The preview stays plain text for this change, so a long answer
streams as raw markdown and is redrawn formatted when its block lands; a follow-up formats finished
paragraphs as they complete (`deferred.md`, 2026-10-07).

**Not changed:** the first wheel notch off the bottom of a long answer is exactly three lines, but the
preview drops to three rows at once, so the rows it gave back return to the transcript in one step. A
scrolled-back reader returning mid-answer regrows the preview from about five rows (`deferred.md`,
2026-10-07).

## BUG-49 — a tab-indented answer left stale rows on the screen

**Seen 2026-10-07** filming the streamed-preview PRs: after an agent streamed a long answer with a
tab-indented Go fence, the terminal kept fragments of earlier frames (a `}` before `var h Harbor`),
drew code lines and the composer twice, and lost a pane divider. It happened on `main` too.

**Root cause: a tab reached the terminal.** `ansi.StringWidth` counts a tab as no cell; a terminal moves
to the next eight-column stop without erasing the cells it skips, so the frame before shows through, the
row overruns its pane, and a wrap past the terminal's width shifts every row below. The streamed preview
joined its raw text into the frame. Markdown kept tabs in its stored rows (`stylingOnly` passed them) and
`transcript.view`'s lipgloss render turned each into four spaces only after it was measured, which cut a
deep code line off and moved selection columns. Diffs and tool results already expanded theirs; surfaces
drawn by lipgloss alone (an own turn, cards, local replies, thinking) get its four spaces before it wraps.

**Fix:** `render.ExpandTabs` (`tabs.go`, the old `expandTabs` moved and made cell-aware, the column reset
at each newline) runs where text is measured: `Markdown`'s source (a fenced block's code from its own edge
past a list item's or quote's prefix, as CommonMark places it - `expandSource`), `partial.add`'s intake (from the column
its line reached, kept on the partial because the tail's trim can cut the line's start), diffs and tool
results. `stylingOnly` turns a tab an entity decoded into a space. Not at the airlock: an
answer is keyed on the ask's raw text. Guards: `TestAStreamedGoAnswerLeavesAWholeFrameOnARealScreen`
(the real binary, dividers and each code line once, red without the fix),
`TestNoRecordedEventLeavesATabInAFrameOrATranscript` and `…OnTheBoard` (the whole stream corpus with every
space turned into a tab), `TestAMarkdownRowIsDrawnAtTheWidthItIsMeasured`, `TestATabInsideCodeRunsToItsStop`,
`TestATabInANestedFenceIndentsFromTheCodesEdge`, `TestAStreamedPreviewDrawsNoTab`, `TestExpandTabs`. A copied
code block now carries spaces where its source had tabs.

**Not this entry:** the non-tab control characters (an escape in a resume row's directory or a peer's
directory, an SGR an entity decodes) are BUG-50, its own PR; the class is closed when both merge.

## BUG-50 — text Wake did not write could still drive the terminal: a resumable's directory, and an SGR spelled as a character reference

**Reproduced 2026-10-07 by failing tests** while auditing BUG-9's fence for the control characters
other than tab (the tab is BUG-49's); not seen on a screen. Two holes and one gap:

- **The resume picker's row.** `daemon.OneLine`'s header said the picker ran its assembled row
  through that fence. The picker moved into `internal/ui` (#112), which may not import the daemon,
  and its rows went through `collapseWhitespaceOneLine` - whitespace folded, nothing else. A disk
  session's `Dir` is the filesystem's name, so a directory named `proj\x1b[2J\x1b]0;…\aend` cleared
  the screen and retitled the terminal when `/resume` drew it. **Fix:** `collapseWhitespaceOneLine`
  runs ui's `oneLine` first. Its other callers (a card's question, header and labels, `/mcp`'s
  error and result, the command echo, the `@` menu's name check) gain the same fence; none relied
  on a control character.
- **An SGR through a character reference.** glamour decodes `&#x1b;[8m` into a live run, and
  `stylingOnly` kept any complete `ESC[…m`, so a reply could conceal, blink or reverse what followed.
  **Fix:** `stylingOnly` keeps a run only when the style emits every parameter (`styleSGR`,
  `styleEmits`; decisions.md, 2026-10-07); a refused run is dropped whole, so the text it would have hidden
  is drawn plainly.
- **U+2028/U+2029 through a reference** passed `stylingOnly`, whose class now matches core's
  `actsOnTheTerminal`.

Regression tests, red without the fix: cmd/wake `TestAResumablesDirCannotDriveTheTerminal` (a
transcript on disk, discovery, a bare `/resume`, the drawn row); render's separator rows in
`TestAnEntityCannotSmuggleAnEscapeThroughTheRenderer`, `TestAnEntityCannotSmuggleAnSGRTheStyleDoesNotEmit`
`TestARefusedRunInAWrappedParagraphIsNotRepeatedAsText`, `TestTheOutputFenceDropsNoRunTheRendererEmits`
and `TestTheOutputFenceKeepsExactlyWhatTheStyleEmits` (`TestAnEntitySmuggledColourIsReadAsAColour`
holds `38;5;7` as a colour); and ui's class guard `TestNoSurfaceDrawsAControlCharacterItWasHanded`,
whose `frameHoldsNoControlCharacter` reads the whole frame of six surfaces - the picker, the `@`
menu, a reply, a tool's output, a question card, an `/mcp` server's error.

**Checked, not a hole:** the `@` menu's outside-session directory. `core.Peer` is parsed from a
`/list-agents` result's `Event.Text`, which `DecodeLine` has already contained
(`daemon/peers.go`'s `runListAgents`); the class guard plants the listing through that path.

**Residual:** a colour smuggled through a reference is kept, so a reply can still hide words by
painting them near the background - concealment by colour, not screen corruption; decisions.md
(2026-10-07) says how it could be closed. **Not changed:** glamour
measures a smuggled escape as no cells, so a neutralised one widens its row and `fitToWidth` wraps
it - cosmetic, as for every escape neutralised since BUG-9.

---

## BUG-51 — a subagent opened from the sidebar drew an empty pane when this client had not watched it speak

**Reported 2026-10-10 by the owner:** a session spawns a general-purpose subagent, the row is in the
sidebar, clicking it opens a pane with nothing in it - and the composer still works. (The composer
addresses the *parent*; `deferred.md`'s 2026-08-26 request names that gap, which is not this bug.)

**Cause, read off the code and then reproduced by failing tests - not seen on a screen against a live
claude.** The pane draws `DM.subs[dispatch]`, and `Task.Openable` lists a row on its `task_started`
alone. `Fleet.subs` is only the frames this client was sent, and `replayRunningTasks` hands a client
that attaches after the subagent began the `task_started` and nothing it had said. So a reattach, a
second window or a room reopened over a running fleet draws the row and has nothing to show for it
until the subagent speaks again. `668b2746` fixed the same symptom for a DM never opened; this is the
client never attached.

**Fix:** opening a subagent asks the daemon for its own file (`FrameSubagent`, by the task id - the
same id claude names `subagents/agent-<id>.jsonl` by, on all three recorded dispatches) and replaces
the pane's frames with the answer, attributed to the dispatch (`internal/ui/subtranscript.go`,
`daemon.AgentHistory`). History's rules apply: dropped if a frame arrived since the ask or a `/clear`
came, asked afresh on every open - and dropped unless longer than what the pane holds, the daemon's
read being a bounded tail. Each ask carries a number the reply echoes (`WorkflowFrame.Ask`), so two
opens before either answer cannot leave the older snapshot standing; a re-open never reseeds the pane
from the fleet's shorter copy (`withSubBacklog` replaces only when the fleet's is longer); and the
reply is bounded by its encoded size (`fitReply`), because `trimRing` counts an event's `Text` and a
tool call's command or diff is not `Text` - forty 400 KB commands encoded to 49 MB against rpc's 16 MiB
cap, which ends the client's connection. That last gap is `History`'s too and is not closed there.

Regression tests, red without the fix: ui `TestOpeningASubagentThisClientNeverWatchedAsksForItsTranscript`
and its neighbours in `subtranscript_test.go`; daemon `TestAgentHistoryReadsAPlainSubagentsTranscript`
and `TestTheDaemonAnswersASubagentFrame`; cmd/wake `TestClickingASubagentDrawsWhatItSaidBeforeThisWindowWatched`
(a real pty, a click on the row).

**Residual, shared with `history.go`:** nothing orders the daemon's disk read against the live fan-out,
and no live event carries an identity (`Event.MessageID` is set only on a user echo and a local
command's reply). A line already on disk whose live copy has not yet arrived when the answer lands is
drawn twice; if claude flushes the file behind its stdout, a live line the disk lacks is lost to the
replacement. Both are a window of milliseconds on an open, self-healing on the next. Closing it needs
an identity both sides share - the forwarded frame's own `uuid` against the sidechain line's, if they
match - and that is a recording to make first.

**Not verified:** every forwarded-frame fixture was recorded at claude 2.1.226 and this was found at
2.1.296, so a wire change that stopped a *continuously attached* client's pane filling is not ruled out
by this entry. The fix reads claude's own file and does not depend on it, but the re-record
(`HOME=$(mktemp -d)`, both the stdout stream and the session's `subagents/agent-*.jsonl`) is still owed,
and with it the premise the fix stands on: that claude writes the subagent's lines to that file as it
streams them, as the parent does.

---

## BUG-52 — a recorded demo take could leave its fleet running, and the script would have ended a real one

**Found 2026-10-19, checking a report that "Wake daemons are not shut down by demo and test runs".** Of 24
daemons on the owner's machine, 17 were demo or take kits: sockets in `/tmp/wake-take.*`, parent launchd, 8 to
20 days old, two or three agents each, every socket still alive - so a `wake stop` would have ended them. Which
run made which is not known. What was watched: a `record.sh` run of the staged beats left its seven-agent fleet
running until it was stopped by hand, and on the real binary the same beat recorded with `main`'s script left a
daemon and seven agents behind where the fixed one left none.

**Causes, read off the script and then reproduced by failing tests.** `demo/record.sh` ended a fleet in one
place: the success path of a tape that wrote `.work/take-socket`. The staged fleet (`/tmp/wake-demo`, every
ordinary beat) was never ended - the next beat's staging stops it, so the last take of a session left one;
`vhs` failing (`exit 1` before the stop), an interrupt, and a stop that failed (`>/dev/null 2>&1 || true`) all
left a detached daemon behind; and `demo/README.md` told its reader to run a bare `vhs`, which ends nothing.
And the socket it counted and stopped was whatever the tape wrote: nothing checked it was scratch, in a
recorder that inherits the operator's real fleet.

**Fix:** `record.sh` ends every fleet it staged or a tape minted, on every exit but SIGKILL, and the README names
it as the way to record. A socket is counted or ended only if it is a `wake.sock` (no real fleet's is called that)
that resolves - no `..`, no link, in the physical directory - to `/tmp/wake-demo/` or `/tmp/wake-take.*`. A stop
that fails is said, keeps the take's record so the exit hook tries again, and fails the run; a signal during
cleanup does not cut it short; a run killed outright leaves its record and the next run ends what it names. The
shared staged socket is ended only by a run whose tape has a `Source .work/stage.tape` line, so a run that films
a take with its own socket cannot stop another checkout's staged take. A record that names nothing fails the run
instead of reading as a fleet that was ended, and one recorder owns a checkout at a time (a pid claim): a second
refuses, running no cleanup, rather than ending the first one's fleet.

Regression tests, `internal/core/recordsh_unix_test.go`, over a stub `wake` and `vhs` (never a real fleet): the
staged fleet is ended, a failed recording still ends it, a tape that stages nothing leaves the shared socket
alone, a tape's own socket is ended once whether vhs finished or failed, a killed run's record is ended first,
five spellings of a socket that is not scratch are neither counted nor stopped, a failed stop is said and
retried and fails the run, a second Ctrl-C during cleanup leaves no fleet behind and does not reach the stop it
waits on, a recorder refuses while another is live and recovers a dead one's record, and a record that names
nothing fails. All are red on `main`'s
script but the one that keeps the shared staged socket from the fix's own reach (`main` never touched it).

**Not this bug, and not proven to be Wake's:** one test-run daemon from 2026-10-10 that nothing ended, and
daemons that carry the cmux environment of an older cmux launch - both in `deferred.md`.

---

## BUG-53 — a machine that went down took every running fleet with it: nothing was parked, and the next daemon forgot the rest

**Found 2026-10-21, the owner's machine going down with fleets running.** `last` shows a reboot with no shutdown
record before it. The two largest fleets held a manager and 27 agents, and a manager and 6. After the reboot,
`wake --fleet <name>` opened a room holding only a freshly spawned manager, and `/resume all` found nothing
parked. The new daemon's `reapOrphans` logged *"28 sessions were recorded by a daemon that is no longer
running"*, then one *"could not be shown to be still running, so it is not signalled"* line per session, and
cleared `sessions.json`. The ⌃Q that followed parked only the new, empty manager. What survived was every
transcript, the dead daemon's `sessions.json` (until the fleet's next daemon started), and after that only the
reaper's log lines: ids, no names.

**Causes, read off the tree.**

1. **Only ⌃Q writes the park book.** `quitPark` is the one ending that parks (`server.go`'s `quitVerb`). A crash,
   a power loss or a SIGKILL runs nothing. SIGINT and SIGTERM cancel `serveDaemon`'s context, which is
   `quitNone`: *"Sessions are stopped, the park book is left exactly as it is."* So a clean OS shutdown or
   logout, which sends SIGTERM to every process, loses the fleet too. Its roster empties as each session ends,
   so not even the ids reach a log. That half is reasoned from the code, not watched.
2. **Nothing turns a roster record back into an agent**, by design (`roster.go`'s header). And the record
   could not be turned back if something tried: it carries id, name, label, pid and start time. A wake also
   needs the start directory, the conversation after a `/clear`, effort, model, budget, fallback, colour, team,
   and the manager's claude name.
3. **The reaper clears a record whose process is gone**, which was the last trace Wake held.

**Which part is a decision.** The spec is not ambiguous: *"If Wake crashes, nothing is lost — relaunch and 20
sessions resume by UUID. **Protect this property.**"* Its failure-mode table agrees: *"Wake crashes | roster on
disk; sessions resume by UUID; nothing lost"*. The spec wins, so this is a bug. Three rulings stand and the fix
should keep them:
- *A daemon restores nothing.* Crashed sessions should land in the park book, where `/resume all` reaches them
  as it does after ⌃Q, not wake on their own.
- *The park book is a second file, not a wider roster* (`decisions.md`, 2026-08-10).
- *`wake stop` is the one ending with no way back.*

The ruling that met a case it did not anticipate is `quitVerb`'s *"neither may park a fleet nobody asked to
park"*: an OS shutdown is a signal. **The owner ruled 2026-10-21 that a signal parks** (`decisions.md`, same
date), so a clean shutdown and a crash both end in the park book. `deferred.md`'s *"A daemon that is signalled,
crashed or merely restarted hands the fleet on"* was false for the first two and is corrected.

**Recovered by hand, which is the workaround until this is fixed.**
- **Ids:** from the dead roster, or from the reaper's log once a daemon had cleared it.
- **Directory:** the transcript `cwd` whose slug equals its project folder. Two had moved into worktree
  folders, so the first `cwd` was wrong for them.
- **Name:** the newest `customTitle`.
- **Effort:** the newest `/model` probe reply recorded in the transcript.
- **Team and colour:** the old manager's own `set_team`/`set_color` calls, the last one winning.

Those were written into `parked.json` while no daemon held the fleet, with the old manager replacing the empty
one, then `wake --fleet <name>` and `/resume all`. Sessions another terminal had already resumed were left out:
two processes on one id branch the transcript. Lost for good: teams the operator set with `/team`, the model,
budget and fallback, and two managers that never had a turn, so had no transcript to resume.

**Fixed on `fix/crashed-fleet-reaches-park-book` (PR awaiting merge).** What was built:
- **A park-ready record per live agent**, in `parkready.json` beside the roster (`parkready.go`). It is
  rewritten when a wake's inputs change: at launch and on a rename, team or colour through `s.record`; when a
  `/clear`'s successor is learned (`fanOut`, since no status push follows a `/clear`); and on every status
  push for the rest (an `/effort`, through its confirming probe's push), writing only what differs. A row
  leaves with its roster row, a stop fences it out the moment it is queued (a stopped session's last turn can
  take a while) and is taken back if the queue refuses it, and the file goes with every orderly ending,
  `wake stop` before its grace starts and for good, so a writer already in flight cannot bring it back.
- **The reaper hands records to the park book.** When `reapOrphans` finishes a record (gone, recycled pid, or
  group signalled), it moves that agent's park-ready record into the park book instead of forgetting it. The
  reaper's proof that the process is gone is `completePark`'s own precondition, and `unparkRecord` still
  re-proves it through `resumeSafe` at wake. A record the reaper retains stays out of the book, a park-ready
  record with no roster row beside it is dropped (the roster is the proof the session was running), and a book
  row already under that conversation wins unless the crashed daemon's record changed after it (`reap.go`'s
  `handOver`; the record's time is its last change).
- **A signal parks.** A cancelled `Serve` context begins `quitSignal` (`stopAcceptingOnStop`), which parks as
  ⌃Q does and first interrupts every agent whose stdin is open, as Esc would, cancelling what is queued
  behind its turn, so a turn in flight ends at once and parks inside the grace rather than being killed at
  its end (`shutdownstop.go`; owner's 2026-10-22 ruling). `quitNone` is now only the daemon becoming empty.
- **The state files are synced** (`atomicfile.go`): a write's file before its rename and its directory after,
  and a removal's directory, so a force restart or a power cut finds the last change rather than a cache's.
- **A crashed manager comes back as the manager.** `ensureManager` already wakes a parked one, so it is not
  replaced by a fresh spawn.
- **Tests first.** A daemon holding agents with teams, colours, an effort, a `/clear` and a renamed manager is
  SIGKILLed with its roster left behind. A new daemon on that socket must report every one in `Status.Parked`
  with all of those fields, and `/resume all` must wake them. The old manager must take the manager's seat. A
  record the reaper retains must stay out of the book. `wake stop` must still leave nothing. If the signal
  ruling changes, SIGTERM gets the same test.

**Residuals, known and not fixed.**
- A crash in the instant between a `/clear`'s reset and its successor's first frame offers the pre-clear
  conversation: until the successor speaks there is no conversation to write.
- A wake whose park-book deletion failed leaves the old row on disk under the old conversation id, and after
  a `/clear` and a crash both conversations are offered. That is the park book's own double fault; the
  same-conversation case is handled by the timestamp rule above.
- Under `⌃Q` (not a signal) a session still mid-turn when the grace ends is killed and not parked, as
  before. A signal interrupts it instead; whether `⌃Q` should too is the owner's call (`deferred.md`).
- Under a signal: a message typed ahead of a turn is dropped with it; a frame already in the daemon's input
  queue when the signal lands can be written after the interrupt and start a turn of its own; an agent
  already stopped (a `⌃C` or a `/quit` finishing its turn) cannot be interrupted; and an agent whose stdin
  write never returns is still killed at the grace's end. A ⌃Q pressed before the signal is not escalated.
- `wake stop` with no daemon running says so and leaves a crashed fleet's roster and park-ready file, so the
  next `wake` parks a fleet the operator thought stopped. The owner's call (`deferred.md`).
- `completePark` removes the roster row before the book write, so a crash in that gap loses the session. It
  was so before this change.
- A session reads parked from the moment its process is gone, but a wake is accepted only once `completePark`
  has written the park down, and one in between is refused as "not parked". The synced writes widen that
  window from under a millisecond to tens of milliseconds, which a person typing `/resume` does not reach
  and a test waking off a status reply did (`roomhistoryfork_test.go` now waits for the park's own push).

---

## BUG-54 — ↑ while typing a question's own answer put the last prompt in the box

**Found 2026-10-21 by the owner.** With a question card up, they picked `Other…`, started typing an
answer, and pressed ↑ to go back to the options. The box filled with the previous prompt instead, and the
option cursor did not move.

**Cause.** Answer mode (`cardanswer.go`) gave every key but ↵ to the composer, so on a one-line draft ↑
reached `App.key`'s prompt history (`prompts.go`) and replaced the answer. The refusal's reason box (`d`)
had the same hole, and that reason reaches the model verbatim.

**Fix:** branch `fix/answer-mode-arrows-move-options`. A bare ↑↓ that would walk the history leaves `Other…`
for the option above or below, with the words kept in that row, as Claude Code keeps them. Choosing the row
again puts them back in the box. In the refusal's box the arrow does nothing. A multi-line draft keeps its
line keys, an open completion menu its walk, and ⌥↑↓ stay the history's.

## BUG-55 — an agent the network dropped mid-turn stayed stopped after the network came back

**Found 2026-10-22 by the owner**: disconnecting the network stopped every working agent, and none carried
on when it came back. Their transcripts showed it was routine: 89 failed turns in 54 sessions over 30
days, each followed by nothing until the owner typed `continue` by hand (one batch sat 1 h 36 min).

**Cause.** claude retries a request it cannot get answered for about three minutes, then ends the turn
with a synthetic frame whose `error` is `server_error` (`testdata/stream/api-error-unreachable.jsonl`).
`apiNotice` read that as `core.NoticeTurnFailed`, the "next send retries it" kind, so the UI showed a
timed notice and nothing ever sent the next message. The process stayed alive and idle.

**Fix:** branch `fix/network-loss-resume`. `server_error` is `core.NoticeAPIUnreachable`, and the
daemon's usage-limit resume carries it (owner's ruling, `decisions.md` 2026-10-23): one `continue` once
another agent's turn goes through after the stop, or the OS reports a network change after it.

---

## BUG-56 — `↵` over the menu sent a question's own answer, and `esc` threw its words away

**Found 2026-10-23 by the owner**, on one question card, two ways. Typing an answer in `Other…`, an `@` menu
came up with `↵ complete` on its key line, and `↵` sent the half-typed answer instead of taking the offer. And
after typing an answer, stepping to another question and coming back, `Other…` opened an empty box.

**Cause.** Answer mode (`cardkeys.go`) took every `↵` for `commitAnswer` before `enterCompletes` was asked, so
the menu offered a key the box would not honour; the refusal's reason box (`d`) had the same hole, and that
reason reaches the model verbatim. And `esc`, which the card names "back to the options", dropped the words
(`cancelAnswer`), where ↑↓ kept them since BUG-54. `←→` are the box's own cursor while it holds a draft, so `esc`
is the key a typed answer is left by on the way to another question.

**Fix:** branch `fix/answer-mode-completion-enter-and-kept-draft`. `↵` over an open menu completes the word
(a word typed in full still sends). `esc` keeps the words as the `Other…` answer, as ↑↓ do, and an emptied box
takes a kept answer away; on a multi-select question the cursor lands on the walk-on row, so a second `↵` walks
on rather than unticking the words. The refusal's reason belongs to no question, so `esc` there still drops it.

## BUG-58 — one message between two fleet agents was drawn twice in the room

**Found 2026-10-29 by the owner**: `↪ wake-imp-puffer → uds:/tmp/cc-socks/73009.sock ✅` and `↪ wake-imp-puffer →
wake-orch ✅` for one SendMessage. The sender's transcript holds a single call, `to` the socket; PID 73009 was
wake-orch's claude.

**Cause.** An agent replying to a cross-session message copies its `from`, a `uds:` socket address, as its `to`.
`withSend` draws a send unless `ByName(to)` finds a fleet agent, and an address is no name, so the call drew as a
send outside the fleet - and the receiver, a fleet agent, drew its replayed envelope as well. A `name [ref]` address
did the same, and a conversation headed the send with the raw path and showed its receipt, whose shape for a
socket was not the recorded one.

**Fix:** branch `fix/send-drawn-twice`. The daemon names the session behind an address from Claude Code's session
registry (`daemon/sendto.go`, `decisions.md` 2026-10-29); the room leaves a fleet recipient to its own stream and
heads any other send with the registry's name; a conversation heads its sends the same way and hides the socket
form's receipt too.

## BUG-59 — a two-question ask's review step went dead in a pane that fit its questions

**Found 2026-11-01 by the owner**, in a 0.1.12 window on fleet sing-dev-2: "could not enter/select a
choice in the question hil, could only hit escape and move between choices". The agent's transcript
shows a two-question single-select ask (475- and 346-character questions, descriptions to 274
characters) put at 00:58Z and Wake's esc-dismiss deny at 01:18Z, with nothing written in between: no
↵ produced a frame. Identical on v0.1.12, v0.1.13 and main.

**Cause.** `Card.reviewBody` drew every question whole, so the review step was taller than any
question step: ↵ walked the questions (the "moving between choices"), the review did not fit,
`cardFullyDrawn` went false and `cardKey` refused ↵, the digits, the arrows, ←→ and `d`. The page
opened the cut card on its top (2026-10-20), so the `cardKeysCut` line was below the fold; a digit
typed there landed in the composer and the line then blamed the draft. Only esc - a deny - the wheel
or a resize were live. The band for that shape: terminal heights 20–26 at 80 and 100 columns, 22–30 at
140 with the room beside; the recorded fixture has the same band two rows wide.

**Fix:** branch `fix/card-review-fits-its-pane`. The review cuts each question to one row and drops
its heading and blanks, a card the pane cannot hold opens on its foot - read off the layout it is drawn
in, whatever the pane pins above the card - and the cut line names the cut over a draft (`decisions.md`, 2026-11-02). Tests: the sweep and the height
invariant in `cardreviewfit_test.go`, the pty case
`TestEnterSubmitsTheReviewOfATwoQuestionAskInAShortPane` at 100×24.

## BUG-60 — a turn claude was retrying against a dead network showed only a ticking working timer

**Found 2026-11-02 by the owner**: with the Wi-Fi off, a query "just moved the thinking timer" and nothing said
the connection was lost. Proven on `main` 7a86e5a5 by replaying `api-error-unreachable.jsonl` into a working
agent: ten retries in, the conversation drew `· Netting… (0s)`, the room `@alex · Rekindled for 0s`, the roster
`· alex`, and nothing of the API.

**Cause.** claude retries an unanswered request ten times over about three minutes, one `system`/`api_retry`
frame per retry carrying `attempt`, `max_retries`, `retry_delay_ms` and `error_status`. `apiRetryNotice` read
only the 401 (the fleet-wide OAuth bug) and left every other retry a system event with no notice, which no
surface draws; only the give-up frame (BUG-55) said anything. The working line kept its pool word over the
turn's age - true about the age, wrong about the word.

**Fix:** branch `fix/show-api-retrying`. A non-401 retry is `core.NoticeAPIRetrying` with its count and pause
(`Event.Retry`); the conversation's working row, the room's working line and the roster glyph say so until
the API answers, the turn ends or fails, the conversation is cleared, or a report shows the agent not working
(`internal/ui/apiretry.go`; `decisions.md`, 2026-11-02).

## BUG-61 — a subagent's own subagents were drawn beside it in the sidebar, not under it

**Found 2026-11-03 by the owner**: under `handbook-helper 8`, four `general-purpose` rows and five
`Explore ↓ 2xx.xk` rows sat at one indent, though some Explores were the general-purpose subagents' own.
Proven on `main` fa87e320 by folding `subagent-nested.jsonl` (claude 2.1.314: a general-purpose subagent
dispatching two Explores): the roster drew all three rows at the same `⎿` column.

**Cause.** Since 2.1.3xx a subagent can dispatch its own, and its `task_started` names the dispatching
subagent's task id as `parent_task_id`. The airlock read no such key, and `subagentRow` drew every
dispatch at one fixed indent in start order. Each row's `↓` figure was always its own task's usage (the
outer's does not include its children's), so only the placement was wrong.

**Fix:** branch `fix/nested-subagents-in-the-sidebar`. `core.TaskUpdate.Parent` carries the link;
`Fleet.RunningTasks` returns the running rows as a tree (`internal/ui/tasktree.go`), each under the
nearest running row it descends from, and the sidebar and board indent each level by `⎿ `'s width, down
to `maxSubDepth`. The cursor, clicks and opening a nested row follow the same list.

## BUG-62 — a subagent's pane ended with its hand-back receipt as raw JSON

**Found 2026-11-05 recording BUG-61's fixture**: in auto mode (every Wake agent), a subagent that reports
through `SubagentHandback` gets back a tool result whose one text block is
`{"success":true,"message":"Report delivered to your caller."}` (`subagent-nested.jsonl:53`, claude
2.1.314). `receiptSentence` read only SendMessage's three-key receipt as prose, so the pane drew the JSON;
`TestNoToolResultReachesAReaderAsJSON` caught it on the new recording.

**Fix:** branch `fix/nested-subagents-in-the-sidebar`. `receiptSentence` also reads exactly that receipt -
two keys, a true `success` and the message `Report delivered to your caller.` (all 2,264 delivered receipts on
the recording machine) - as its message. Any other tool's two-key result, a third key (`msg_id: null` too), a
non-bool or false `success` stays whole; a refused hand-back (`"success":false`) still draws as JSON.

## BUG-63 — a query-box drag, click or ⌫ landed a row off in a short conversation with a menu up

**Found 2026-11-06 by the draft-wheel branch's second adversarial review, then confirmed on `main`
fa87e320.** The setup: a conversation pane short of the box's ten-row cap, holding a draft at the box's
bound, with a completion menu up (`dmApp` at 80x14, `tallDraft(20)+" @b"`).

What went wrong: `composerRegion` read the box's first draft row one row above where the frame drew it.
It read the frame's top border as `line 11`, while the frame drew `line 12` on the row below. So:
- a drag copied the row above the one under the pointer;
- a click put the caret on that row;
- ⌫ over a highlight deleted that row.

A room showed the same after any re-lay with its draft tall.

The cause:
- `drawnComposer` laid every pane out afresh with `SetSize`.
- `Room.View` and `DM.View` re-lay only for a size or chrome that moved.
- A one-row menu cancels, in `chromeHeight`, the gap it drops, so the frame kept the stored layout.
- The fresh layout drew the box a row taller than the frame did.

**Fix:** branch `feat/wheel-scrolls-the-draft` (#216). The re-lay predicate is now one function,
`Room.laidOut`/`DM.laidOut`, which `View` and `drawnComposer` both call.
`TestTheWheelMapsTheRowsTheFrameDraws` holds the box the mouse reads to the rows `App.View` draws, and
every box read in `composerscroll_test.go` is checked against that frame.

## BUG-64 — a login's resume that reached a process still on the old login left the agent stopped

**Found in two forms.**
- **2026-10-21** (v0.1.11): at one login, all 12 agents the daemon resumed failed `Not logged in · Please
  run /login` (`authentication_failed`) on their first request. Claude's config file names the new account
  about a second before the login's credential is written, and the daemon resumed the instant the account
  changed. An auth failure is no stop, so nothing resumed them again; peers' messages revived most within a
  minute, which hid it.
- **2026-11-06, 22:37:58 PST** (v0.1.14, two fleets): a login resumed 31 agents a usage limit had stopped.
  6 of them got the old account's limit again, 3 to 10 s after the `continue`: the same `resets 2:40am`, each
  a real API answer. Others had already gone through 2 s after it. So a running process can keep the old
  login's token for at least ten seconds after the config file names the new account. Each new stop was
  recorded under the account signed in now, so the login no longer read as another account, and the six
  waited about four hours for the old account's reset. The operator sent one of them a `continue` by hand
  six minutes later, and it worked.

**Cause.** A login's resume was one-shot, and it took the config file's account as proof the new login was
in use. `sendResume` clears the stop at the write, so the resumed turn's failure was judged as if nothing
had come before it: "Not logged in" is no stop at all, and the old account's limit became a new stop under
the new account.

**Fix:** branch `fix/login-resume-retries-on-the-old-token`. A login's resume is remembered on the agent
(`agent.login`, a `loginTry`) until its turn ends, fails, is interrupted or is cleared. If that turn fails
the way a process still on the old login fails - "Not logged in", or a limit naming the reset the stop named -
the stop is re-armed with a retry. The retries come 15 s, 1 min and 5 min after each failure, on the resume
goroutine's one timer; after the third the stop waits for its reset or the next login. Another turn - the
operator's own, a peer's - that meets the old login meanwhile leaves the retry standing
(`internal/daemon/loginretry.go`; `decisions.md`, 2026-11-07). Held by `usagelimit_e2e_test.go` (the old
limit again, "Not logged in", the cap) and `loginretry_test.go` (what is and is not retried, the retry kept
through another turn, a fresh login's count, the waits and the timer), each mutation-checked.

## BUG-66 — after a `/wake-name` and a `/new`, ⌃Q's exit line sent the operator to a bare `wake` — PARKED, not reproduced

**Seen once, 2026-11-07**, recording takes for `fix/quit-interrupts-and-parks-busy-agents` on `main`
507223b7. The setup was a scratch `HOME` under `/private/tmp`, no `WAKE_SOCKET`, and the demo's scripted
claude. The steps: a bare `wake` (fleet `harbor`), `/wake-name dev`, `/new otto`,
`@otto migrate the sessions table`, then ⌃Q⌃Q with otto mid-turn. The line read
``Parking 2 agents. `wake` reopens the room…``. A bare `wake` starts a new fleet, so it sent the operator
away from the parked one. The same take without the rename named `harbor`, and without the `/new` it
named `dev`.

**Not reproduced in about 20 tries on 507223b7:**
- 7 VHS takes of that flow:
  - 3 were the take's own tape regenerated with only the paths changed;
  - 1 used the take's own binary, whose `leavingLine` disassembles the same as `main`'s;
  - 1 put `wake` on `PATH` as a symlink, as the take's kit did.
- 13+ pty runs, with otto idle and busy, under the Go fake and the demo claude.

Every run printed `wake --fleet dev`. Builds that logged at `leavingLine` read `dev` from both name
sources, and no report carried an empty `Fleet`.

**What is unexplained.** A bare line needs both of ⌃Q's name sources empty:
- `App.FleetName()`, the last report's name;
- `daemon.FleetName(socket)`, its fallback.

For `fleets/harbor/daemon.sock` the fallback returns `harbor` or `dev` in every state of that directory
(`fleetNameOf`, `forwardedName`). It returned "" only with `HOME` unset or relative (BUG-70, fixed since), and
the take's `HOME` was neither. The take's daemon log and its room before ⌃Q match the takes that printed `dev`.

**Hardened:** the report half. `withFleetName` no longer lets a report naming no fleet wipe a name the
window has (`TestAReportNamingNoFleetKeepsTheNameTheWindowHas`). A named fleet never becomes a hand-set
one, so an empty name after a known one is never news. A hand-set socket and a pre-2026-10-24 daemon
never named one, so they are unchanged.

**Guarded:** `TestCtrlQAfterAWakeNameAndASpawnNamesTheFleet`. It runs a bare `wake` under a scratch
`HOME`, `/wake-name dev`, `/new otto` with a turn in flight and ⌃Q⌃Q, then reads `wake --fleet dev`.
It passed on 507223b7, so it guards the scenario rather than proving a fix. Since
#230 it waits for the exit line's own words (`Parking 2 agents (…)`, #221's
wording), which the keypress notice never draws, and for otto's turn under otto's name. It goes red on a
bare exit line. Each name source alone is held by unit tests: `TestCtrlQsLineNamesTheFleetTheLastReportNamed`
for the report, and `TestCtrlQsLineFallsBackToTheSocketsFleet` for the fallback. A pty test cannot part them,
since the old name's link still forwards until the daemon exits.

**Parked 2026-11-07 by wake-orch.** Reopen on a take that prints it again, with both name sources
logged at `leavingLine`: the fallback half is the part nobody can explain.

## BUG-70 — under a relative `HOME`, every fleet read as a socket set by hand — FIXED by #230

**Found 2026-11-10 by wake-imp-renameexit, in #222's post-merge review, and reproduced on the real binary on
`main` 6e27337d.** `HOME=h`, `./h` or a literal `~`, from any directory. Not BUG-66's cause: that take's `HOME`
was absolute.

`daemon.StateRoot` returned `filepath.Join(home, ".wake")` unresolved, and `fleetNameOf` compares it with the
socket's directory after `filepath.Abs`. A relative root never matches an absolute directory, so every name
source read "": the report's `Fleet` and `daemon.FleetName` (leavingLine's fallback, the kill switch, `wake
manager`, `wake stop`). On a named fleet:
- `/wake-name dev` was refused as a socket set by hand with `WAKE_SOCKET`, though nobody had set one;
- ⌃Q⌃Q printed ``Parking 1 agent (a turn in flight is interrupted). `wake` reopens the room…``, and a bare
  `wake` starts a new fleet.

The UI had the same flaw twice: `/new ~/x` built `h/x`, which the daemon refuses as relative, and the status
bar's `shortPath` never drew `~`, since `filepath.Rel` cannot relate a relative home to an absolute directory.

**Fixed:** `core.HomeDir` resolves a relative `HOME` with `filepath.Abs`, against the working directory as any
relative path is, and returns Abs's error wrapped. `StateRoot`, `absoluteDir` and `shortPath` all use it.
`shortPath` draws `~` where the cwd claude reports is spelled as the working directory is. Through a symlink
(`/private/var` for `/var`) it still does not, as with an absolute symlinked `HOME`.

A relative `HOME` now gives an absolute socket path. A deep working directory can therefore meet
`checkSocketPath`'s socket-path limit, and that refusal says so and names `WAKE_SOCKET`.

Guards:
- `TestHomeDirResolvesARelativeHome`;
- `TestAFleetUnderARelativeHomeKeepsItsName`;
- `TestARelativeHomeKeepsTheFleetsName` (pty: `/wake-name`, where the fleet lands, and ⌃Q's exit line);
- `TestShortPathUsesTildeUnderARelativeHome`;
- `TestNewResolvesTildeUnderARelativeHome`.

Left open: the paths Wake only opens, and where claude itself puts `~/.claude` (`deferred.md`, 2026-11-10).

## Residuals carried from bugs that are fixed and merged

Their entries are gone; `git log -p docs/notes/bugs.md` still has every one in full. What is kept
here is only the part that is **still open**, so this file stays a worklist rather than an archive.

**From BUG-57 (a fork's pane opens on the conversation it was taken from).** claude writes a fork's
transcript only on its first turn, so the daemon answers the pane from the source's transcript as long as
it was at the fork (`server.history`, `agent.forkBytes`). Still open, each in `deferred.md`: a fork parked
before its first turn cannot be woken (claude refuses `--resume` of an id with no transcript), `esc esc`
offers no rewind target before that turn, and a source rewound during the fork's start-up shows its
dropped turns until then.

**From BUG-17 (a silent agent is reclaimed now).**
- `rpc.FrameKill` still has no producer. The owner chose automatic reclaim only, which closes the
  harm that entry described. An agent wedged in a way `ps` cannot see still has no operator verb.
- The ending's wording is core's rather than the watchdog's — *"stopped reading stdout: file already
  closed"* instead of *"something it spawned is holding its output open"*. Preferring `unreachable`
  in `snapshot` was tried and reverted: when both are set, `a.err` may carry the leader's real exit
  status and stderr tail, and burying that on the sessions most worth diagnosing is the worse trade.

**From BUG-9 (an agent's output can no longer drive the terminal).** The four existing
`oneLine`-shaped fences are still four, and `core.Contained` added a fifth shape rather than closing
that. `deferred.md` carries the unification.

**From BUG-4 (an ask stays in the conversation that put it).** If a blocked agent ever goes unnoticed
on a narrow terminal, the pane-width path is the first thing to look at — ahead of putting a card
back in the room.

**From BUG-30 (two gap producers, one invalidation).** Both producers now route through `notedGap`
for the permission mode and the turn's tool/counts, and `inDM` is reconciled at the report's
working→idle edge (`Fleet.WithStatus`) rather than on the gap itself — clearing it on the gap would
leak a still-running private turn into the room. The only residual: a gap that eats *both* the
`KindTurnEnd` event and the working→idle report for the same turn leaves `inDM` stale until the next
observed turn-end, so that agent's room prose is held back until then. Far narrower than the original,
where a daemon-side gap invalidated nothing at all.

## BUG-67 — a fleet streaming answers keeps the window's draw loop busy all the time

**Found 2026-11-08 while measuring the scroll jank of `fix/scroll-moves-by-the-notch-during-a-stream`, on
`main` f4a9b55a.**

**Fixed on `fix/draw-loop-idle-under-a-streaming-fleet` (PR awaiting merge)**, by direction 1 deferred rather
than dropped, and direction 3 (the owner's go through wake-orch, 2026-11-10):
- Update's seam tells the inbox `App.tokensUnseen`: the sessions the fleet holds with no drawn conversation, no
  tile on a tiled board and no standing retry. A token for one of them folds into its one slot without ringing
  and is handed over, in order, with the next frame that rings; `applied` answers it with `unsynced` alone.
  Every other token, and every other frame, rings as before. Nothing is dropped and nothing waits on a timer.
- Two windows over one scripted fleet, one woken for every frame as main is, draw the same bytes after every
  frame (`TestLettingTokensWaitChangesNothingDrawn`). The one difference is a pane coming on screen mid-answer:
  it is handed the tokens that waited for it, so it draws every word main draws and some main lost while it
  was off screen (`TestAPaneComingOnScreenMidAnswerDrawsAtLeastWhatMainDid`).
- `BenchmarkStreamingFleetSteadyArrival` is direction 3: the real program at steady arrival. With 30 agents
  talking and one conversation open, main drew 1,346 Views a second with the loop busy 86% and the process at
  110% of a core; the branch draws 116-120 a second, busy 14-15%, at 21-24%. Its token, key and wheel latency
  with 30 talking equals main's with one (`talking=1`): main's lower figures under a fleet came from a loop
  that never went idle.
- On the real binary, 30 scripted agents streaming at 43 tokens a second: the window used 73-74% of a core on
  main and 21% on the branch, with token-to-screen, key and wheel latency the same within noise.

The setup:
- The real binary in a pty, 200×50, with one conversation open beside the room.
- A scratch fleet of 31 sessions: 30 agents spawned with `/new`, plus the manager.
- Every session is the demo's scripted claude streaming at the corpus median, 43 tokens a second.
- The window process's CPU was read with `ps -o time=` over 10 seconds.

| fleet | window process |
|---|---|
| 31 sessions streaming, `main` | 14.9 CPU s in 10 s: **148% of one core** |
| the same, the scroll branch | 12.0 CPU s in 10 s: 119% |
| the same 31 sessions idle, `main` | 0.13 CPU s in 10 s: 1% |

**Why.** Bubble Tea calls `View` after every message, and each `streamMsg` is one message. The inbox hands
over whatever is waiting (`take`). Frames from 30 agents arrive evenly, about 1,300 a second, and the loop
drains faster than they arrive. So each batch holds about 1.3 frames, and the loop draws about 1,000
frames a second at about 1 ms each.

Only the one conversation on screen changes anything the frame draws. The other agents' tokens are
dropped in `App.wants`, but only after they have woken the loop and paid for a `View`.

An in-process run of the same arrival pattern (30 × 43 tokens a second, spread evenly) gave:
- 3,008 batches in 3 s, 1.3 frames a batch, 3,097 `View`s;
- the loop busy 100% of the time;
- a wheel notch still handled within 3 ms p50 and 10 ms max, so scrolling stays smooth.

The cost is power and heat on a machine that runs a fleet all day. It is the "cheap to leave open" rule's
own case.

**Why nothing caught it.** `BenchmarkStreamingFleetSecond` folds the fleet's second in 256-frame batches,
which is the most `take` hands over, not what it hands over under steady arrival. So it prices about 1% of a
core where the loop pays a whole one.

**Directions, not chosen:**
1. Drop an undrawn session's partial frames in the inbox, before they ring the doorbell. The pump would read
   a snapshot of the drawn set, and a pane that comes on screen mid-block would be marked `Lost` there.
2. Skip the draw for a batch that changed nothing on screen, keyed on what the frame reads.
3. A benchmark that feeds the loop at steady arrival, to price either.

A timer that coalesces the doorbell is the poll the first non-negotiable rules out.

## BUG-68 — the friend's screen test kept a half-painted corner as the picture to match

**Found 2026-11-09 in run 2 of `make ci` on 8d73179f (the v0.1.15 bump), race lane, at load 6–7 from another
project's tests.** `TestAFriendSitsInTheCornerAndTheChoiceOutlastsTheWindow` failed with "the next window
opened with" Bo's five rows, "want Bo's" top two rows over three blank ones. It passed 5/5 alone and on the
next run. Wake drew nothing wrong; the test misread the screen.

**Why.** `awaitCorner` returned the first read of the corner holding any `▀`/`▄`. Bubble Tea writes a frame
in one write, rows top to bottom, but vt10x does not read it in one piece. Its `Parse` lets go of the lock
each time its 4 KiB buffer empties, so a frame larger than that is always parsed across several lock holds,
and the pty can split it further. A harness read can land between two of them. After `/friends bo` the
corner was blank, so a read two rows into Bo's paint counts as drawn, and it became the `want` the next
window was held to. Replaying a real window's bytes into vt10x a rune at a time shows that shape and a
dozen others mid-frame. `skip` had the same weakness, and so did the `bo == skip` check it feeds.

**Fix:** branch `fix/friend-corner-waits-for-a-settled-paint`. A corner read counts only when vt10x's cursor
is on the screen's last row. Bubble Tea's alt-screen renderer paints top to bottom and leaves the cursor
there after every frame, so every row above it, the corner's among them, belongs to one frame. In that
replay, the corners the rule accepts are only three: blank, Skip whole and Bo whole.

`TestTheCornerIsNeverReadHalfPainted` hands vt10x one frame cut inside the corner's last row, and holds the
rest back for three reads. It is red on the old helper and on three plausible wrong rules: the cursor merely
near the bottom, two equal reads in a row, and every corner row holding a block.

No other wait in `cmd/wake`'s pty tests keeps its first match to compare later. Related reads were left
alone and listed on the PR.

**The related reads, on `fix/test-waits-on-real-conditions` (stacked on the fix above).** The rule now lives
in one place, `screen.frame()`, and `corner` reads its rows from it; outside the alt screen (before the TUI,
after it exits) nothing paints frames, so every read there is whole. `settle` counts only whole frames and
returns the rows it settled on; `awaitFrame` waits for a whole frame a predicate accepts and returns it. A
throwaway feed that handed vt10x 16 bytes a millisecond turned `agentName` (await `╭`, parse a later read) red
9/10; adding a 120ms stall every 97th chunk turned the settle-then-read sites in `sidebarscreen` and
`sidebarwheelscreen` red in 4 of 9 runs, one read mixing two frames. All of them pass 28/28 on that feed now.
`completionscreen`'s two row reads and `fleetOfNine`'s counts never went red (the rows they read carry over
from the previous frame) and read one awaited whole frame anyway. Where a test expects the screen to change,
it waits for the change before it settles, since a whole frame can still be the frame before the keystroke.
`TestSettleNeverSettlesOnHalfAFrame` and `TestAConversationsNameIsReadFromAWholeFrame` hold the two helpers.

## BUG-69 — a conversation a resize hides mid-answer comes back with a hole in its streamed answer

**Found 2026-11-10 by the adversarial review of `fix/draw-loop-idle-under-a-streaming-fleet` (BUG-67), and on
`main` 6e27337d.**

**Fixed on `fix/resize-leaves-a-hidden-conversation` (PR awaiting merge, stacked on BUG-67's)**, by the direction
below moved from the settle to Update's seam: every message ends with `App.left` over `drawnIDs` before and
after it, the predicate `App.wants` refuses tokens by, leaving each conversation that stopped being drawn and
resuming each one that came back, so a round trip that missed nothing draws no rule. The settle alone was not
enough: `wants` reads the *pending* geometry, so a drag past the takeover that came back before any settle
refused tokens with no settle to leave in. The reviews found three more ways off screen with no leave, all on
`main` too and now covered by the seam: a ⇥ before the settle (refocus read the committed layout; it reads
`drawnIDs` now), ⌃Y below the takeover sliding the focused conversation off, and ⌃R or ⇧↓ opening the roster and
dropping a column. One absence stays one rule: the seam leaves no pane taken out of the grid (hideDM and show
leave those as they take them), show leaves a displaced pane only if it was drawn and resumes the one it opens only
once it is. A pane that comes back previews from its next token (BUG-67's inbox hands it the ones that waited
first).
`TestAPaneComingOnScreenMidAnswerDrawsAtLeastWhatMainDid` fails on any hole in either window, with a case for
each path; `resizeleave_test.go` holds the rule's cases.

A resize that takes a conversation off screen - narrower than `dmTakeoverColumns` with the room holding the
keys, or, by the same code, a height that hides a lower pane - never calls `DM.Leave`; only `refocus`, `hideDM`
and a displaced pane do (`panes.go`). So the pane keeps its preview and its synced mark. The tokens it misses
while hidden are refused by `App.wants`, which unsyncs it, and when a resize brings it back its next tokens are
drawn glued onto the old preview: `s1001 s1002 s1003 s1004 s1015`, words 5 to 14 gone with nothing to say so.
The landed block replaces it whole.

Reproduction: `TestAPaneComingOnScreenMidAnswerDrawsAtLeastWhatMainDid`'s case "a narrow window hides it
mid-answer and a wide one brings it back" - width 200, the room holding the keys, s1's conversation open; a
message start and words 1 to 4 drawn; a resize to `dmTakeoverColumns-10` and its settle; words 5 to 14 while
hidden; a resize back and its settle; word 15. Main draws `1 2 3 4 15`. The BUG-67 branch draws
`1 2 3 4 11 12 13 14 15`, because the words that waited in the inbox are handed over, and never a wider hole.

Direction: in the resize's settle, leave a conversation that stops being drawn, as `App.refocus` does with its
was/now walk. A pane that comes back then previews from its next token, raw, as every other way of coming on
screen does.

## BUG-71 — `make ci` false reds from the harness: a refused first dial, a stale lint cache, a killed `ps`, the checkout's own name

**Seen on the v0.1.15 and #223 gates, 2026-11-07 to -09.** Each failed a gate with no code at fault. Fixed on
`fix/test-waits-on-real-conditions` (PR awaiting merge).

- **`Dial: … connection refused` on a test's first attach** (`shutdownstop_test.go`'s ctrl-q case). The
  harness waited for the socket *file*, which exists before `listen()`; a successor's path holds a crashed
  daemon's stale file, then none, until `listen()` binds its own. A socket bound but not yet listening refuses
  a dial every time, but 3,400 real starts (14 CPU hogs, `-race`) never caught that window, so the observed
  refusal may equally be the kernel declining to queue a connection under heavy load (`listen()`'s comment:
  ECONNREFUSED is ambiguous). `mustDial`, which every attach goes through, now retries a refused or missing
  socket until `testTimeout` (#208's `dialWhenUp`, which it replaces). Not a probe dial in
  `waitForListening`: an accepted connection that closes makes an empty daemon quit (`reconsiderEmptyExit`).
  cmd/wake had the same file-only wait in `startRealDaemonAt`, `serveOn` and `serveInProcess`, and there the
  first dial is the product's own (`wake stop` printed "No daemon is running." in #232's gate,
  `TestStatusAndStopReachTheirOwnCommands`). All three now share `awaitListening`, which dials and holds the
  connection, drained, until the test ends, since one closed at once ends an empty daemon (shown: two status
  tests then fail with "daemon closed the connection without answering").
- **`../bump-0115/internal/ui/panes.go: func App.toggleGroups is unused`** from a worktree already removed.
  golangci-lint's shared cache is keyed by package contents, so it served that worktree's finding, with its
  paths, to another checkout; the gone file's `//nolint` could not be read, so the finding stood. Reproduced
  deterministically on a scratch cache (lint A, remove A, lint B: exit 1). `make lint` now keeps a cache per
  checkout (`.lintcache`, ignored), which goes with the worktree.
- **`ps -A: signal: killed`** in two `wake_durability` tests at load 64–100. That is `exec.CommandContext`
  killing `ps` at `probeTimeout` (2s), after which `resumeSafe` refuses the wake, as it must in production. A
  `ps` slowed by 2.5s fails `TestAWokenSessionComesBackUnderItsOwnIdAndName` the same way. internal/daemon's
  `TestMain` now sets `probeTimeout` to `testTimeout`; the tests about a `ps` that cannot answer already set
  their own with `shortProbeTimeout`.
- **`2 rows hold /resume, want the one in the composer`** on `fix/resume-plumbing-is-not-a-reply`, and PR
  #204's "fork" in a worktree path. Every screen draws the directory wake runs in and its branch, and a pty
  test naming no directory ran in the checkout, so a word in a worktree's name was on screen: a count read it,
  and an await on it would return at once. Such a test now runs in `screenWorkspace`, a repository on `main`
  at a fixed path shaped like a main checkout's, under a scratch `HOME`; internal/ui's `TestMain` pins `wakeDir`, the room
  banner's directory, the same way. Both failures reproduced in a worktree named `fork-ready-resume` on
  `fix/resume-fork-ready`, and pass there now. cmd/wake's in-process conversation (`startConversation`) had
  the same leak, since `requestSpawn` starts the agent where the process stands: there a "ready" in the
  path passed the opening-turn wait at once. It now `t.Chdir`s into the workspace. A second pty window
  shares the first's workspace, so its agents draw under the same `~`.

---

## BUG-72 — `wake stop` forgot a ⌃Q'd park book without saying so

**Found and fixed 2026-11-11** with BUG-21 (branch `fix/done-fleets-leave-the-list`). `wake stop` counted
parked sessions in `rpc.Status.Sessions` alone, but the park book arrives on `Status.Parked`, disjoint from
them by design (a daemon restores nothing); only a session ⌃C parked inside a live daemon sits in
`Sessions`. So a live stop of a fleet woken from a ⌃Q'd book said "Stopping 3 agents." and then cleared
every parked session in it (`quitStop` → `parkBook.clear`), naming none; and with no daemon, where
`FleetOnDisk` puts every parked row on `Parked`, the "parked" branch of `reportNothingToStop` was
reachable only from tests. `parkedCount` now counts both lists, so the stop's line names what it forgets.
Tests: `TestStoppingLineCountsOnlyWhatIsAlive` (a book beside a ⌃C park), `TestStopWithNoDaemonCountsTheParkBook`,
and `TestStopRemovesANamedFleetOnceItIsDown` against a real daemon holding a book.

---

## BUG-73 — `wake stop` leaves claude's background shells running

**Observed 2026-11-11** with the branch binary and real claude 2.1.322 (one approved live probe: a scratch
socket, a `/tmp` project, `--model haiku`). An agent ran `sleep 4246` with the Bash tool's
`run_in_background`; `wake stop` said "Stopped. The fleet is down." and exited 0. Of the eight processes
in the daemon's tree, the daemon, both launchers, both claudes and the manager's `wake mcp` ended; **the
background shell (`zsh -c … sleep 4246`) and its `sleep` survived**, reparented to launchd.

**Why the sweep misses them.** Wake makes each claude a process-group leader and kills that group on every
non-park ending (retire, BUG-25), which reaches everything that *stays* in the group - claude's stdio MCP
servers do (probed). Claude 2.1.322 starts a background Bash shell in a **new** process group (pgid = the
shell's own pid), and a hook command too: a `SessionStart` hook that backgrounded `sleep 4244` left it in
a group of its own with launchd as parent. Claude's own exit on stdin EOF does not end the background
shell. So any agent that started a dev server or a watcher in the background keeps it running after a
stop - and after a park, which sweeps nothing by design (`TestParkingDoesNotSweepTheProcessGroup`), where
the park book holds no pid to find it by later.

**What a fix needs** (not built; the owner decides whether, and the park question is his): while claude
lives, a background shell is its direct child in a foreign group, so an ending could note claude's
children by ppid before closing its stdin and kill each one's group once claude has exited (never on a
park). That leaves a hook's escapee whose shell already exited, reachable only through an inherited
marker (its environment, read with `sysctl`) - a larger change.

**Fixed 2026-11-12** (`fix/no-processes-outlive-their-fleet`, #241), as that sketch said and with the park
question answered (owner, 2026-11-11): a `⌃C` park inside a live daemon keeps the groups, and every daemon exit
sweeps them (`decisions.md`, 2026-11-11). The ppid snapshot is in `internal/daemon/world.go`. The hook's escapee
is **not** reached, and the marker walk is refused (it follows `wake new` into another fleet): see
`deferred.md` and the live acceptance below, BUG-75, BUG-76.

## BUG-74 — an orphaned inner subagent's report reaches the agent and Wake shows none of it

**Found 2026-11-11 by wake-imp-subending's 2.1.322 recording** (`subagent-nested-background.jsonl`, on
`fix/inner-subagent-ending-names-its-parent`). Not built: filed for the owner's call (wake-orch's ruling).

A headless background outer subagent can end before its own background subagents do (`:66`). Their
hand-backs then reach the agent itself as `<agent-message from="<inner id>">` user lines with no parent tool
use (`:108`, `:114`). Core drops every hand-back line, so the agent's conversation shows no trace of what
came back: only the agent's own reply says. Interactive Claude Code never reaches this state, since it keeps
the outer alive until its children end. A headless outer is recorded waiting on its own background shell
(`subagent-waits-background.jsonl`, handled), never on its background subagents.

**Directions, not chosen:** draw a hand-back in the conversation it reaches (a ruling for every subagent's
hand-back, not only an orphan's), or attribute an orphan's report to the outer it belonged to.

---

## BUG-75 — `/quit` of an agent with a background shell never ends it

**Found 2026-11-12** with the branch binary's live acceptance of BUG-73's fix (claude 2.1.322, a scratch fleet,
`--model haiku`, a `sleep 7312` run in the background). `/quit` (`FrameStop`) closes the agent's stdin and
lets the turn finish; **a headless claude does not exit on stdin EOF while a background shell runs**, so the
agent never ended: the row sat `idle` indefinitely, `retire` never ran, and claude, its launcher and the shell
survived until the daemon exited. Reproduced on `origin/main`: 6 survivors a minute after the stop.

**Fixed** with BUG-73 (`fix/no-processes-outlive-their-fleet`): a stopped agent that is between turns with a
shell in `runningTasks` has its process ended (`agent.endIfHeldOpen`), at the stop and at the turn end of one
stopped mid-turn; `retire` then sweeps its own group and the groups it started. `wake stop` no longer waits out
the 30 s grace for such an agent either. Tests: `TestAStopEndsAnAgentItsShellWouldHoldOpen`,
`TestAStopMidTurnEndsAnAgentItsShellWouldHoldOpenOnceTheTurnIsDone`,
`TestWakeStopDoesNotWaitOutTheGraceForAnAgentItsShellHoldsOpen`, and
`TestAnAgentThatWasNotStoppedIsNotEndedWhenATurnEndsWithAShellRunning` (a shell running is not a reason).
The adversarial review found the first cut too eager and each is held now: a turn claude opened itself
(`TestAParkInATurnTheAgentStartedItselfLetsTheTurnFinish`), a message typed before the stop
(`TestAMessageQueuedBeforeTheStopIsAnsweredEvenWithAShellRunning`) and a shell started after the stop's listing
(`TestAShellStartedAfterTheStopsListingIsSweptWhenItsTurnEndsTheAgent`). Only a shell was probed.

## BUG-76 — a `⌃C` park of an agent with a background shell never completes

The same cause: the park closes stdin, claude stays for its shell, and the agent never reaches `parked` (the
row reads `idle`). Found in the same probe (2026-11-12); on `origin/main` it was still not parked after 60 s.
So a hand park with a dev server running did nothing, and "a park keeps the processes" had never been
exercised on the real thing. **Fixed** by BUG-75's mechanism: `endProcess` keeps the park label, `completePark`
books it, and the shell's group is held in the daemon's ledger for the wake. `TestAParkEndsAnAgentItsShellWouldHoldOpenAndKeepsTheShell`.
Ending claude takes its own group with it (as the grace's kill always did); the shell is what stays.

## BUG-77 — a `/clear` dropped the rows of work it did not kill

Claude 2.1.319 stopped killing the background agents, shells and workflows a `/clear` finds running; their
`task_updated` and `task_notification` arrive under the new session id. Wake dropped the rows at the reset
(`Fleet.fold`, the daemon's `runningTasks`), so running work left the sidebar, its ending arrived as a nameless
row and an unnamed `● … finished`, the done line could draw while it ran, and a late window disagreed with the
daemon. **Fixed:** a reset keeps the running rows and their backlog and drops the finished ones
(`Fleet.keepRunning`; the daemon's replay map is left alone). Recorded in
`testdata/stream/clear-keeps-background.jsonl` (the recording's `ui_invalidate` frame, which this decoder
does not read until #235, is left out, and its init frames' command lists are cut to the allowlist).

## BUG-78 — ⌥← or ⌥B with no word to its left froze the room

**Found 2026-11-23** by a parity test on another branch: `NewComposer().Update(⌥←)` never returns on an empty
draft. The room's `Update` goroutine spins on one core and draws nothing more; `⌃C⌃C` still leaves, being read
off the tty before Bubble Tea. **Cause, upstream:** bubbles v1.0.0's `textarea.wordLeft` steps left until it lands
on a non-space and stops for nothing else, and at row 0, column 0 the step is a no-op. So it never returns when
no non-space lies left of the caret on any row above or before it: an empty draft, spaces only (a no-break or
ideographic space too, bubbles reads `unicode.IsSpace`), `" a"` with the caret in the space, and an empty line or
the start of a line under blank lines. **The one exception is the caret at the very start of the draft, before a
word:** there it returns at once and moves nothing. The same column 0 on a later line, under blank lines only,
hangs. A draft whose current line is empty but a line above has text is fine.

**Probed, not reasoned:** every caret of a spread of drafts, one child process per key. Only ⌥← and ⌥B hang; ⌥→ ⌥F ⌥⌦ ⌥D ⌥⌫ ⌃W
⌥U ⌥L ⌥C never hang or panic (the text area's own bounds and `Update`'s clamps hold), so `Composer` is the only
place with the defect and this tree has no `textinput`. **Fixed Wake-side, no `replace`** (as glamour's wrap;
`go install` forbids one): `Composer.Update` answers the key with a no-op when nothing non-space lies left of the
caret (`wordLeftStuck`, keyed on the text area's own `WordBackward` binding), through the same `fit().reposition()`
seam as typed runes. **The guard is a superset of the hang**: it also answers the start-of-draft case above, where
the text area would have moved nothing anyway. A caret that has a word to its left moves as before.
Tests: `composerwordmove_test.go`, each case under a deadline so a regression fails, not hangs, over every
caret of its drafts at a wide and two narrow widths (soft-wrapped rows, wide and Unicode spaces), with the caret
read off a typed marker, not the line info the guard reads.

## BUG-79 — a rewind redrew the pane with the turns it had dropped, and a re-read lost the next prompt

**Found 2026-12-16** by wake-qa-020's live test of v0.1.20: restore the conversation to the second of three
prompts and the draft is prefilled, but the pane still draws one, two and three, even after a new prompt. A
fresh window on the same fleet draws the right history. It reproduces on v0.1.19. Two defects, neither claude
drift (probed on claude 2.1.288, .310, .335 and .347, Wake's argv, Sonnet at low effort):

**1. The redraw read the file before the marker was on it.** Claude answers `rewind_conversation` on stdout at once
and appends the `last-prompt{rewound}` marker about 100 ms later, in its transcript writer's next batch (receipt
1-2 ms after the request, marker 100-107 ms after the receipt, on all four versions). `noteRewind` asks for the
history on the receipt and the daemon read the file in between: no marker, so the full tree came back and the pane,
just reset, drew it. `ui/rewind.go` said the receipt follows the marker; no version ever did it, and no fake wrote a
marker, so nothing could notice. **Fixed in the daemon, the UI untouched:** a rewound receipt is held in `fanOut`
(that agent's events alone) until a `rewound` marker is in the transcript past the length it had when the request
went out, bounded at 2 s and forwarded with one log line if the bound passes (`daemon/rewindmarker.go`).

**2. A rewind followed by a prompt lost the prompt on every re-read.** The marker's `leafUuid` is the last user or
assistant record before the cut (the `/model` command's user record when a local command came between). The cut
prompt, and so its replacement, hangs off a *later* record claude chained under it before writing the marker: the
turn-end `attachment` (every turn, 2.1.288 on) or the local command's `system` record. `descendNewest` follows only
children written after the marker, so it never reached the replacement: after any rewind and a new prompt, reopening
the pane or a second window showed the conversation up to the cut and none of what came after. The recorded Aug fixture
had the replacement under the leaf itself, so it passed. **Fixed in `core.ActiveBranch`:** the descent begins at the
newest post-marker child of the leaf or of a hop, a record written before the marker that is neither a user nor an
assistant one, reached from the leaf through such records (`startsFrom`). A hop never enters a user or assistant
record, so the cut branch stays dead and its trailing attachment is out of reach.

**3. A rewind to the first prompt named no leaf.** Found by the adversarial review and probed on 2.1.347: the marker is
`leafUuid:null` with `cutUuid` set, and the next prompt is a new root. A marker that names no node was ignored, so
the walk fell back to the last node written with no cutoff: right once a replacement existed, the whole dead
conversation drawn until then, and a stacked one could pick the wrong branch. A rewound marker with no leaf now
stands for the root (`ActiveBranch`: nothing before the first prompt is live; a root written after the marker, or
under a root attachment, is). It predates this branch and is the same symptom, so it is fixed here.
`testdata/transcript/rewind-first-prompt-2.1.347.jsonl`.

`cutUuid` (2.1.335 on) is not read: 2.1.288 and .310 markers lack it, and the hop rule gives the same path on every
recorded transcript (`TestActiveBranchKeepsTheReplacementAfterARewindOnEveryRecordedVersion` holds it to the cut's
parent where the marker names one). Fixtures: `testdata/transcript/rewind-hop-*.jsonl`, skeletons of four live
recordings (ids, parents, text, markers). Tests: `activebranch_test.go`, `daemon/rewindmarker_test.go`, and the pty
`TestARewindRedrawsThePaneWithoutTheTurnItDropped`, each mutated red with its fix reverted.

## BUG-80 — `↑` and `⌃]` in main chat never took a message back, and `↑` looked as if it had

**Found 2026-12-16** by the v0.1.20 pre-release live test: a line sent to a working agent from main chat, then `↑`,
came back to the draft and the agent still ran it ("done" then "world"). **Cause, in Wake, not in claude:** main chat
holds the keys as `""` (a team chat as `team:<name>`), and the take-back asked claude for a *conversation's* queue only,
so in a group chat `↑` fell through to the prompt history, which draws the last prompt back as a draft with no round trip and
no notice, and `⌃]` with nothing typed did nothing. Claude was fine: its cancel stuck on 2.1.347 about 1.7 s after the send in
the committed recording and 50 ms after it in an uncommitted probe, with the Bash still running, and answered `cancelled:false` once the line had started
(`docs/superpowers/notes/2026-12-16-take-back-in-main-chat-findings.md`).
**Never a regression:** the guards (`a.focus != ""` for `↑`, `a.focus == ""` for an empty-draft `⌃]`) came in the commit
that added both, `8e5cb8b6` (2026-10-02), and the team-chat commit `9e1c2044` (2026-12-13) widened them to `inRoom()`.
**Why no test caught it:** `TestATakenBackRoomMessageLeavesTheRoomARecord` takes a room send back from the recipient's
*conversation* (`idleDM`, focus on the agent), and `TestSendNowInTheRoomHurriesOnlyTheWorkingTargets` sends a draft, so
nothing ever pressed `↑` with main chat holding the keys. Reproduced live, real Wake and real claude, the shim's log
of the agent's stdin showing no cancel at all.
**Fixed** in `internal/ui/recallchat.go` (`decisions.md`, 2026-12-16): `↑` and `⌃]` in a group chat ask claude, per
agent, for what was typed in the chat pressed. Tests: `recallchat_test.go`, `recall347_test.go`, and the pty
`cmd/wake/takebackchatscreen_unix_test.go`.

## BUG-81 — a second rewind was refused as an "unseen later turn", and a rewind left the removed turn's done line

**Found 2026-12-16** by wake-qa-020 on the #290 stack (2.1.347): rewind to turn 2 of three, then `esc esc` and rewind to
`one`: `! @ann refused that rewind: unseen later turn`, the pane unmoved; and the removed turn's `✻ … done` line still
drawn under `one`.

**1. The tip.** `RewindTargets` returned the newest typed prompt (or a turn claude started) as the tip a rewind declares
as its last-seen message. Claude counts more than that, and declared behind such a turn the earlier prompt is refused.
**Probed free, logged out** (a scratch HOME: a prompt fails "Not logged in" and is still a valid target; local commands
spend nothing): a prompt, then `/model`, `/rename x`, `/effort low` or `/context`, then a rewind to the prompt declaring the
prompt: `unseen later turn`; declaring the command's own user record: accepted. The same on claude 2.1.288, .310, .335
and .347. A command *before* the newest prompt changes nothing, which is why three turns rewound fine, and after
`/model` then `/rename` only the newer record is accepted. So a rewind to the newest prompt was refused once any local
command followed it, with no prior rewind needed: Wake's own `/model` probe lands after turn one of every agent (and again
after every `/effort` or `/model`), so a one-turn conversation could not be rewound at all, and an operator's `/rename`
or `/context` did the same. After a rewind the marker's leaf is that command's record, which is how qa met it.

The adversarial review found a second kind, **a message claude took up mid-turn** (the `queued_command` attachment a
steer leaves, `midturn-absorbed.jsonl`): reproduced against a scripted model on a local endpoint, declaring the prompt
behind it was refused and the attachment's own uuid accepted. Sending to a working agent is Wake's default path, so this
one was likelier than a command. **Fixed:** the tip counts both (`core.IsLocalCommandRecord`, `daemon/rewindtargets.go`'s
`localCommandTip`, and an `Absorbed` line in `promptTarget`); a command's caveat and output are not it, and a record on a
branch a rewind dropped is not. Neither is a picker target.

**Probed by the review, not counted** (so no change): a bash-mode record (`!cmd`, Wake's exact record, also probed here
with `shouldQuery:false`), the interrupt marker `[Request interrupted by user]`, a task-notification turn, a skill's call
(its isMeta body), a trailing isMeta record. Those probes used a scripted model on a loopback endpoint and were not re-run
here. **Claude accepts a tip at or after the newest turn it counts** (the final assistant, a `system` record, the file's
last uuid, the interrupt marker all passed; an invented uuid, the caveat or an older command are refused), so a leaf, the
newest user, assistant or system record on the active branch, would need no per-kind list. Not adopted: it changes what
`RewindLastSeen` means for every conversation. `deferred.md` keeps it as the fallback.

**2. The done line.** `noteRewind` re-read the conversation but left the agent's `doneAt`, so the line, the roster's ✔
and the strip's `N done` kept describing a turn the rewind had removed. A successful receipt now forgets it
(`Fleet.forgetDone`, the `notDone` family), for the rewound agent alone and whether or not a pane holds it; a refusal keeps
it, and the next turn is done again.

**3. A rewind to the first prompt left the pane drawing the removed turns** (qa-020 on #292's head, four windows; a fresh
attach drew the banner alone). `noteRewind` empties the conversation (`resetDM`) and asks for it again, and the pane is
drawn again by `DM.Before`, which a reply with events calls. The oldest prompt has nothing before it, so the reply has none,
`historyArrived` ignores a reply with no events, and `resetDM` had emptied the events but not the rendered transcript: the
pane kept drawing what it had, with the pinned checklist, for good. A rewind to any later prompt redrew through `Before`.
**Fixed:** `resetDM` draws the emptied conversation itself (`DM.redrawn`, the tail `Before` ends with, shared), and also
clears the checklist and the room's seed. Main chat keeps a removed turn's lines until it is reopened, for a rewind to any
prompt alike (`deferred.md`); not changed.

Tests: `daemon/rewindtip_test.go` (the recorded `rewind-hop-localcommand-2.1.347.jsonl` cut after the probe, after a
rewind and before the newest prompt; two commands; a command on a rewound branch; a mid-turn message),
`core/localreply_test.go`, `ui/rewinddone_test.go`, `ui/rewindempty_test.go` and the pty `TestARewindToTheFirstPromptEmptiesThePane`; each mutated red.

## Live acceptance of BUG-73, 75, 76 (2026-11-12, claude 2.1.322, `--model haiku`)

A scratch fleet per take (a fresh socket directory, a `/tmp` project, the operator's own login), a background
`sleep NNNN`, processes snapshotted by pid and start time before and after; only own leftovers killed, by
literal pid.

| Ending | `origin/main` | this branch |
|---|---|---|
| `wake stop` | shell + sleep survive (2) | 0 |
| `/quit` | agent never ends, 6 survive | agent ends, 0 |
| ⌃Q⌃Q, daemon exits | 0 (claude ends its tasks on an interrupted clean exit) | 0 |
| ⌃C park, then `wake stop` | never parks; 2 survive the stop | parks, shell kept, then 0 |

A session parked this way, then woken (`wake`), answered a turn on the same claude (2026-11-12).
⌃Q⌃Q needed nothing for a plain background shell: claude ends its own tasks when it exits after the interrupt.
The daemon's exit sweep is for what claude leaves, an own-group child of a parked agent (`npm run dev &`).
The contract tests, with fakes that leave one, hold it.

**Residual, probed and recorded (BUG-73's hook and foreground shapes):** a shell that has *exited* before the
ending leaves its child orphaned under launchd in a group of its own, with no parent to find it by. Both
survive a `wake stop`: `nohup sleep NNNN &` run in a *foreground* Bash call, and a `SessionStart` hook
command that backgrounds one. Claude starts the foreground shell in a group of its own too, and it exits
before anything lists the tree. `deferred.md` carries why they stay.

## BUG-82 — a park whose `ps` was slow ended an agent without noting the shell its turn had started

**Found 2026-12-18** as a load flake of `TestAShellStartedAfterTheParksListingIsSweptWhenItsTurnEndsTheAgent` (`world_unix_test.go`,
`pid N of what the agent started is still running`, in gates at load 10-25), then reproduced naturally at a load average of
about 55 (1 failure in 60 runs) and on demand by holding the listing. It is the daemon's, not the test's: **a shell outlived the
fleet**, which the 2026-11-11 ruling forbids.

`stopWorld` (a park's stop) listed, then stopped the agent, then ended it if a shell held it open, **without listing again**.
`endIfHeldOpen` is gated on `stopped`, which `stop` sets after the listing. With a slow `ps` the turn the park lets run can start
its shell and end inside the listing: its `turn_end` then reads `stopped` false and does nothing, the listing (taken before the shell
existed) notes nothing, and the stop's own `endIfHeldOpen` found the agent held open and ended it at once. The listing the shell's
`task_started` asked for was still waiting on `ps`, and by the time it returned the agent was ended, so `noteWorldFrom` dropped it
(a group number of an ended agent may be anyone's). The shell's group was in no ledger, so no sweep signalled it. The failing runs'
logs lack the `started a process group of its own (…); noted for its ending` line every passing run has.

**Fixed:** `endIfHeldOpen` notes the world before it ends an agent, from both callers (the turn's end already did; the stop's did
not), so the `refresh` parameter is gone, and it checks again after the listing (one helper, `heldOpen`: claude may open a turn of its
own, or the shell end, while it runs, and ending the agent then would kill a turn in flight). `listingHold` (`worldsweep.go`) is the test seam that holds a listing: called as one
starts, it returns what runs once the snapshot is taken. `TestAParkWhoseListingOutlastsTheTurnStillNotesTheShellItStarted` holds
the park's listing until the turn has ended and the shell's start has asked for its own, and that one until the agent is parked,
and the fake's turn waits on the test (`fakeTurnAfterEnv`), so no ordering depends on a duration. Red on the old order with the natural failure's message and log; green
with the fix. The natural test stays as the end-to-end check.

## BUG-84 — ⌃W did not close a pane while the /mcp menu, /status, /usage or the workflows view was over it

**Found 2026-12-21** from the owner's report ("when i am in the mcp menu i cannot ctrl w to close the window"); **on `main` too** (a137faf9),
reproduced in-process on it and on #309's head.

`App.key` (and `Update`, for the workflows and help views) asks each modal's own handler before the switch that holds `case
tea.KeyCtrlW: closeDM`, and a handler that "owns every key" returns handled for one it does not name, so ⌃W never arrived.
There is no shared path and ⌃C is the only key they all hand back (the kill switch's precedent). The pickers (`/effort`, `/model`,
`/friends`) return unhandled for an unnamed key and always closed the pane.

**Fixed:** `closedUnderCtrlW` (`ctrlw.go`), called once from `Update` before any handler: ⌃W closes the menus drawn over the
focused pane that have no text to type (`/mcp`, `/status`, `/usage`, the workflows view), as `closeModalsExcept` does when the pane
goes, and the key goes on to `closeDM`. **What is left as it was:** a surface with a query being typed (the jump box, the resume and help search boxes, the workflows'
save dialog) swallows ⌃W as a dead key, so a reflex that means delete-a-word elsewhere does not close a pane; the sidebar's bar lets go
of the keys and the key then closes the pane, as it always did; and in main chat, which no key closes, nothing is closed by this change
(`/mcp` and `/workflows` over it keep the key silently, `/status` and `/usage` close on any key). `TestCtrlWClosesThePaneWhateverMenuIsOverIt`
(each surface, shown open first), `TestCtrlWWithATextSurfaceUp` (the search boxes and the bar), `TestCtrlWAndTheWorkflowsView`, `TestOnlyCtrlWClosesTheMenusOverAPane`, and the pty
`TestCtrlWClosesThePaneWithTheMCPMenuOpen` (red without the fix: `"MCP · @name" never left the screen`).

## BUG-85 — ⌃W with a completion menu open crashed the program

**Found 2026-12-21** while probing BUG-84, **on `main` too** (a137faf9): type `/mc` or `@b` in a conversation and press ⌃W.

`closeDM` drops the conversation and then `resizePanes` runs `windowed()`, which sized the completion menu against
`a.completion.pane` - still the dropped pane's id, for which `paneSize` answers the room's column - so `menuRoom` measured a
conversation that no longer exists and `textarea.SetWidth` dereferenced a nil. Nothing reset a completion when its pane went.

**Fixed at the reader:** `windowed()` drops a completion whose pane is neither the room nor in the grid (whatever took the pane away:
⌃W, a `/quit`, a replaced slot), `TestCtrlWWithACompletionMenuOpenDoesNotPanic` and the pty
`TestCtrlWWithACompletionMenuOpenClosesThePaneOnScreen` (red without the fix: the program is gone).

## BUG-83 — a login's resume was written before the new login could be read, and main chat said "resumed" for every attempt

**Found 2026-12-21** (the owner, `sing-dev`, two agents a usage limit had stopped; PST, daemon log and the two transcripts). The owner
switched accounts to clear a limit; main chat said `↻ … resumed after the usage limit` and nothing kept going.

- 11:46:12.012 the config file named the new account and the daemon wrote `continue` to both agents. The synthetic "Not logged in"
  came back 51 and 78 ms later: too fast for a request, so claude's own local no-credentials gate.
- The 15 s retry (BUG-64) failed the same way, 5 and 25 ms after its write. One agent went through on the 1 min retry (11:47:27, first
  output 4 s later); the other when the owner typed `continue` himself at 11:46:55 (its own 1 min retry was due at 11:47:27 and would
  have worked). So the new login became usable between 15 and 43 s after the config file named it.
- Main chat drew one `↻ … resumed after the usage limit` line at the first write and #248's fold turned the later attempts into `×N`:
  nothing on screen said any of them had failed. The owner waited 75 s for what read as a working resume.
- **How often:** of the 1,588 login resumes in every `daemon.log` under `~/.wake` since 2026-11-22, 1,412 (89%) went through at the first
  `continue`, 97 needed one retry and 79 two, and none the third. A 1 min wait is the usual price of the tail, and the line was wrong on
  every one of the 176.

**Cause, two parts.** (1) `resumeOnLogin` took the config file's account as proof the new login could be read; BUG-64 gave a failed
resume a retry but not a reason to wait first. (2) The resume line was drawn when the `continue` was written, the one moment nothing
yet said it had worked.

**Measured, 2026-12-21, claude 2.1.354, a scratch `HOME` and `CLAUDE_CONFIG_DIR`, nothing sent off the machine** (`ANTHROPIC_BASE_URL`
on a closed local port; no real login touched):
- A running claude that started signed out, and had just failed a turn "Not logged in", took credentials written to its
  `.credentials.json` **on its very next turn** (0.0 s): it re-reads per request, for a file-backed credential.
- `claude auth status --json` is a fresh process (40-90 ms), shows a credential write and a removal at once, and when signed out exits 1
  but still prints `loggedIn:false`.
- A second `initialize` on a running session is accepted, but its `account` stays `tokenSource: none` through a credential write and a
  removal, so it cannot ask a process whether it holds the login.
- **Not established:** whether the 15-43 s lag is the credential being written after the config file, or a running claude holding the
  keychain read for a while (the owner's login is the keychain's, and no keychain was written). The fix is right under either: under
  the second a fresh process reads the new login at once, the `continue` is written as before and BUG-64's retries recover it. See
  `deferred.md` (2026-12-21) for the owner's read-only check.

**Fix:** branch `fix/login-resume-waits-for-login`. `internal/daemon/logincheck.go`: before the one `continue` a login makes, the
daemon asks `claude auth status --json` in the agents' own environment (`core.AuthStatusCommand`, `--no-api-key` honoured), one run for
the whole fleet. Signed in or no answer: resume as before. Signed out: look again after 2, 4, 8 and 16 s on the resume goroutine's one
timer (`usageStop.look`), four looks in all, and when the last wait is out resume anyway. Main chat (`internal/ui/roomresumestate.go`): a live resume
(`core.Event.Resuming`) reads `↻ resuming kit after the usage limit…` and is redrawn in place: `resumed` on the agent's own model
output, the daemon's `core.NoticeLoginNotReady` with the real wait (`the new login isn't ready yet - trying again in 1m`, or that it
stopped trying), `- and stopped again` when the turn failed some other way. Decided in `decisions.md` (2026-12-21).

Held by `loginwait_e2e_test.go` and `logincheck_test.go` (the wait, the cap, one look for the fleet and none for a config write, the schedule, each condition that ends or holds a look, the environment), `usagelimit_e2e_test.go`'s
`TestAFailedLoginResumeSaysWhenItWillTryAgain`, `roomresumestate_test.go` and the screen test `loginresumescreen_unix_test.go`. Red
before: the daemon resumed at once and never asked.

## BUG-86 — the window took no click or wheel notch after /mcp's Authenticate hand-over

**Found 2026-12-26** (the owner, a `sing-dev` window opened the evening before with about 16 agents: it stopped taking clicks, the
pointer turned to an I-beam over it - the terminal had stopped reporting the mouse - and ⌃Q⌃Q with a reopen cured it). **That window's
trigger is not confirmed**: nothing records a sign-in, and the daemon logs none. The mechanism below was measured on the real binary, and
the hand-over is the one path in the tree that switches the mouse modes off and keeps the program running.

**Cause.** Bubble Tea v1.3.10's `ReleaseTerminal` (what `tea.Exec` runs first) calls `restoreTerminalState`, which disables the cell-motion,
all-motion and SGR mouse modes. `RestoreTerminal` puts back the alt screen, bracketed paste and focus reports (`altScreenWasActive`,
`bpWasActive`, `reportFocus`) and nothing for the mouse; Bubble Tea acts on no mouse flag outside Windows (`Program.mouseMode` is set, and only Windows reads it). v1.3.11 is the same, so an upgrade
does not fix it. The only `tea.Exec` is /mcp's Authenticate (`mcpauth.go`), so every sign-in, finished or not, left the window taking no
click or wheel notch until it was reopened. What the hand-over gives back was pinned for XTSHIFTESCAPE, the friends' images, the title and
focus reports; the mouse was not on that list.

**Ruled out.** Wake's own writes: the only `?1002l` outside tests is the emergency restore, which ends the program. Claude's words, a
tool's output and a pull request's text are held by `core.Contained`, `stylingOnly` and `TestNoSurfaceDrawsAControlCharacterItWasHanded`
(not widened here). A terminal-side reset cannot be seen from the tree.

**Fixed:** `mcpSignedIn` returns `tea.EnableMouseCellMotion` in both of its batches, after Bubble Tea's restore (the exec runs on the event
loop and only then sends the callback). `TestTheMouseReportsComeBackWithTheTerminalAfterAHandOver` (both paths, through `Update`; taking
the enable out of either path turns its own case red) and the pty `TestTheWindowTakesClicksAgainAfterTheSignIn` and
`...AfterACancelledSignIn` (red without the fix: after the hand-over the terminal's mouse bits are gone, mode `0x10209`).

**Gone with the hand-over (2026-12-28, #341).** `/mcp`'s Authenticate no longer hands the terminal to `claude mcp login`, so the `tea.Exec`
that caused this no longer runs: `mcpSignedIn`, its `tea.EnableMouseCellMotion` fix and the three tests above were removed with it, and
`TestAuthenticateSignsInOnWakesOwnScreen` reads the terminal's mouse mode before and after a sign-in instead. The owner's window's trigger was
never confirmed (above); nothing else in the tree switches the mouse modes off and keeps the program running.

## BUG-87 — a draft put in the query box by a recall, an accepted completion or a rewind was drawn from its top, with its caret out of view

**Found 2026-12-26** reading why typing into a long draft was slow, **on `main` too** (99aa5495): a conversation whose box is at its
ten-row bound, handed a longer draft by `Composer.WithDraft` (an `↑` recall over a draft with its caret on the top row, an
accepted `@` or `/` completion, a rewind's prefill, a reopened conversation's bookmark), draws the draft's first rows and not the
end the caret is at, until the next key. `SetValue` resets the text area's view to the top and nothing put it back: a box that
grew would have been re-laid by `DM.drawnLayout`, but one already at its bound has no chrome that moved. Main chat hid it, because its
layout went stale after any multi-row key and so every frame laid it out again, reposition included.

**Fixed:** `WithDraft` ends in `fit().reposition()`, so the view is over the caret whoever calls it, and main chat now settles its
layout on a key (`App.withComposer`) instead of on every frame, which needed that. `TestWithDraftDrawsTheDraftOverItsCaret` is red
without it, and so is `TestAcceptingACompletionInALongDraftShowsTheMention` in a conversation (the real accept path; the `↑` recall was
not driven: from an empty box it grows the box and is re-laid, and the draft-already-at-its-bound case is read from the code).

## BUG-88 — a /model or /effort picked from the menu in main chat was drawn without who it went to

**Found 2026-12-27** (the owner, in `sing-dev` on v0.1.23: after `@<agent> /model` and `@<agent> /effort`, ↵ drew the command and
"does not show who it sent it to". The screenshot's own rows read, in order, `@<agent> /model opus` (typed in full), `/model claude-opus-5-6`,
`/model claude-opus-5-6` and `/effort xhigh`).

**Cause.** The typed form goes through `sendRoom`, which draws the draft as typed with the thread it was aimed at and the channel it was typed
in (`appendUser`). A bare `@thea /model` opens the menu instead (`configure`), and its ↵ (`confirmPicker`) built `/model <id>` itself and drew it
through `Room.Append`: no addressee, no thread, no channel. That held for one agent, a team and `@all`, in main chat and in a team's chat (probed on
`main` at 99aa5495: every pick drew bare, every typed form drew `@who ...`). A conversation draws it bare, rightly: its pane names its agent.

**Not a double send, as far as it was looked at.** The repeated `/model claude-opus-5-6` was not reproduced: one pick is one frame per agent and
one row, in process and on the real binary. The likely reading is two picks of one row, since the menu opens on the row the agent is already on and
↵ re-sends its model. Harmless; unchanged.

**Restore.** A reopened main chat draws neither form: a built-in command's invocation record is plumbing (`isLocalCommandPlumbing`, applied in
`protocol.go`), so there was nothing to bring back.

**Fixed:** the menu holds how its draft was aimed from the opening, as it holds its targets (`Picker.aim`: the mention as typed, the thread, the
agent it messaged), and ↵ draws through the typed form's own echo (`echoInRooms`, taken out of `sendRoom`): `@thea /model claude-opus-5-6`,
with the typed form's channel stamp, outside-the-channel notice and place in the `@` menu's messaged list. A draft that named nobody still draws bare,
as every unaddressed line does. `internal/ui/pickerecho.go`.

Held by `pickerecho_test.go` (every way to aim a bare command in main chat and a team's chat, the channel rule, the messaged list, a pick against
the typed form of the same words, a conversation staying bare; each part of the fix, taken out, turns a test red), the tightened
`TestTheMenuCanBeAimedFromMainChat` and the pty `TestAPickInMainChatNamesWhoItWentTo` and `...InATeamChatNamesWhoItWentTo`. Red before: every aimed
case drew the bare command.

## BUG-89 — a conversation hid every queued message past its second, the newest first

**Found 2026-12-27** (the owner, via wake-orch: "multiple queued messages should show in the chat like claude does as well"),
by recording what a conversation draws with one to five messages queued to a working agent. One to three are listed as `⧗` rows;
the fourth makes the pin `⧗ first`, `⧗ second`, `⧗ +2 more queued`, so **the message just typed, and the third, are not on screen**,
and the count grows with each one (`+3` at five). Claude Code lists what is queued in the conversation, one entry each, gray until
claude starts on it, and `↑` takes them all back.
**Cause:** `maxQueuedPinRows = 3` (`internal/ui/queue.go`) bounded the pin by a constant and spent its last row on the count, so the
overflow was the *newest* messages; a take-back still returned all of them, so the loss was only from view.
**Fixed** in `queue.go` (`decisions.md`, 2026-12-27): every message is listed, oldest first, bounded by the pane (`queuedPinCap`: a
quarter of it, between 2 and 6 message rows), the oldest folding into one `+N earlier queued` row so the newest is always in view,
and a hint row `↑ take back · ⌃] send now` under whatever is queued. Tests: `queue_test.go` (`TestTheQueuedPinListsEveryMessageInOrderWithAHint`,
`TestAQueueDeeperThanTheCapFoldsItsOldestAndKeepsTheNewest`, `TestTheQueuedPinTakesFewerRowsInAShortPane`, the rows-counted guards) and the
pty `cmd/wake/queuedpinscreen_unix_test.go`.

## BUG-90 — main chat and a team's chat drew a queued line as delivered, and a conversation opened later drew it twice

**Found 2026-12-27**, with BUG-89. A line sent from main chat or a team's chat to a working agent was drawn in the chat at once, in the
look of a delivered line, and nothing changed when the agent read it, so the chat could not say which lines an agent had not read.
**Seen once in the screen harness** (a fake agent with no transcript on disk): queue three lines from main chat, then open that agent's
conversation - each was in its transcript, `› you · from chat`, **and** in its pin. **Cause:** `roomseed.go`'s `Room.turnsFor` seeds a
conversation opened after main chat already spoke to the agent with every line the operator sent that agent alone, the unread ones
included; the seed is cleared when the on-disk read folds in, and a read that races an event is dropped and leaves it standing (the
file's own header calls that the ordinary case for an active agent). With a transcript on disk and a clean read it did not draw twice
(a scripted agent that writes one); **not reproduced with a real claude**, which was not run.
**Fixed** in `internal/ui/roomqueue.go` (`decisions.md`, 2026-12-27): a line to working agents waits in its chat's pin and enters the chat
when the first agent reads it, so main chat's memory never holds an unread line and there is nothing to seed; the two lines main chat does
draw at once but an agent still holds pinned (a held `/rename`, a send-now) are taken out of the seed (`roomSeedFor`). Tests: `roomqueue_test.go`
(`TestAConversationOpenedLaterIsNotSeededWithAnUnreadLine` and the hold, release and free cases) and the pty
`cmd/wake/queuedpinscreen_unix_test.go`.

## BUG-91 — the manager's messages to several agents were drawn as the operator's own lines, and showed in the thread of an agent spawned after them

**Found 2026-12-28** from the owner's report on v0.1.23 (his other fleet): he typed `@name …` to an agent he had never messaged, main chat
narrowed to its thread, and the thread held several long notices the manager had sent other agents before that agent existed, drawn in the
operator's own style with no sender. "The filter should only show messages that the agent has read." **On `main` too** (3245b5b8).

**Cause, two parts, read in the code.** (1) The manager's `send_to_agent` and `send_to_team` wrote a `FrameSend` with no `MessageID`
(`cmd/wake/mcp.go`), so the turn is on disk under a random uuid, the same bytes as a typed one. A restore proves a broadcast by the same
words in two or more transcripts inside five seconds (`broadcastRuns`), and a manager's team send is exactly that: it came back as one
line of the operator's own, with no speaker (`collapseBroadcasts` sets `by` to nothing), and opened the turn so the agents' replies came
back too. Live, the same message arrives on the receiver's stream as a replayed user frame, which `fold` drops, so a manager's send was in
main chat nowhere (`deferred.md`, 2026-10-21's note, "true of the room unfocused too"). (2) A line with `to == ""` is a broadcast and
`focusAdmits` shows it in every narrowed thread, an agent that did not exist yet included - for the operator's own marked broadcasts too.

**Fixed:** the manager's sends carry a mark (`rpc.MessageManager`, the uuid's eighth flag) and are drawn as the manager's message to
that agent, `↪ manager → kit`, live and restored (`managersend.go`: the turn becomes a peer line before any room-send reader sees it, and the turn it opens is public unless the message was taken up mid-turn). A proved broadcast is
addressed to the sessions that held it (restored, `addressedAsSent`) or reached (live, the echo's `to`), so an agent that came after it
does not show it; a peer line addressed to several is in each of their threads (`focusAdmits`). **An old send has no mark:** a turn found
in two or more transcripts with no mark, from v0.1.8's tag (2026-10-01 04:33 UTC; the operator's room sends began carrying one in `e4a0a6bb`), is
no room send of the operator's, so it is drawn `↪ sender unknown → kit, lee` and never as theirs; before that date it reads as it always
did. Held by `managersend_test.go` (each rule mutation-checked red), `roomprovenance_test.go`, `rpc`'s `TestAManagerSendKeepsItsMark` and
`cmd/wake`'s `TestSendToAgentStampsTheManagersMark`. Decided in `decisions.md` (2026-12-28).

## BUG-92 — forking a session that had taken no turn started a process that ended at once, and left a blank pane

**Found 2026-12-29** in the v0.1.24 live QA (candidate 7315d8c7): `/fork` on a fork that had had no turn yet. The daemon logged "No conversation
found", the new fork (`marco`) ended at once and its pane was blank. **Cause, read in the code:** `forkSource` checked the parent's state, a
`/clear`'s gap, a running subagent and its directory, and never whether claude had a conversation to resume. A fork is `--resume <parent>
--fork-session`, and claude exits 1 on an id with no transcript (CLAUDE.md's trap); it writes one on a session's first turn, a fork's
included, so a fork of a fork that has taken none - and just as well a fresh agent nobody has spoken to, or a `/clear`'s successor before its
first turn - forks a conversation that is not on disk. The existing tests never met it: their fake claude writes no transcript.
**Fixed:** `forkSource` refuses it up front, naming who and what to do (`noConversationYet`, `daemon/forkturn.go`): `<name> has no
conversation to fork yet: send it a message first.` It asks `transcriptPath` for the conversation the fork would copy (`cmp.Or(Conversation, ID)`),
the one lookup (the reopen's check asks it directly, the park book's index through its `lookup`), after the mid-turn, `/clear` and subagent refusals; the UI repeats nothing (`fork.go`'s
header). A fork of a fork that has taken a turn still forks. Tests: `forknoturn_test.go` (a session with no turn, a fork with none, then its
first turn) and `forknoturnclear_unix_test.go` (a `/clear`'s successor, whatever the old conversation left on disk); the 19 existing tests that forked a parent the fake never gave a transcript now plant one (`plantTranscript`) and assert what
they asserted before.

## BUG-93 — a parked agent's status bar still read `permissions: bypass`

**Found 2026-12-29** in the v0.1.24 live QA. A parked agent has no process and a wake starts it in `auto` (PR #313's rule), but its pane's bar
and its board tile's bar kept naming the mode this window last heard. **Cause, read in the code:** `permissionSegment` drew whatever mode the
window believed (`App.modeOf`), and the belief is kept across a park on purpose, for the notice a wake says (`modeReverted`); only the roster's
marker asked whether the agent was `markable`. **Fixed:** `permissionSegment` drops the segment for a parked or ended agent, by the roster's
own predicate (`markable`); the belief stays, and `statusBar` is the one place both the pane and the tile draw it. An ended agent has no
process either, so it reads the same. `styledMode` styles a segment only when there is one: under a colour profile an empty one drew escape
codes and a separator (found by the review, held by `TestAParkedAgentsBarLeavesNoEmptyModeSegmentUnderColour`; the other bar tests run
without colour). **Not changed:** `/status` still names the belief for a parked agent, as "(as this window last heard)".
Tests: `TestAParkedOrEndedAgentsBarNamesNoMode`, `TestAParkedAgentsTileBarNamesNoMode` (`bypassmode_test.go`).

## BUG-94 — a restored `@manager <text>` came back as `<text>`, without the `@manager`

**Found 2026-12-29** in the v0.1.24 live QA's final report (main chat after a reopen). **Older than #340**: `v0.1.23` has the same code. **Cause, read in the
code:** a room send is marked direct (`rpc.MessageDirect`) when `r.mentioned && r.mode == MentionDirect`, and a restore puts the `@name ` back
only on a turn marked direct (`addressedAsSent`: the mention is stripped before claude receives it). `App.route` sets `mentioned` only for a
leading `@name` that matched a live agent; the manager reaches `core.Resolve` as the service, not among them (`fleetMention`'s own comment), so a
typed `@manager` was marked solo and not direct and restored bare. **Fixed:** `roomRoute.viaService` (`mentionedService`, `mention.go`) is set when
a leading mention matched the service - `core` takes the mention off the text it routes, so a route to the service whose text is unchanged is the
default and not a mention - and the send marks such a line direct too (`send.go`'s `roomSends`). The restore then draws `@<the name the fleet shows>`,
`@manager-dev` where the report names the manager. A bare line to the manager stays solo-only and restores bare; open mode never widened the
manager and still does not; `#340`'s thread rules hold (the manager's own thread shows the turn, a narrowed `@kit` thread does not). **Old transcripts
stay as they are**: a turn sent before this has no direct mark and the mention is on no disk, so it still restores bare. Tests:
`managermention_test.go` (the `r.Text != typed` and `Targets[0] == service.ID` terms, the send's use of `viaService` and the route's setting it
were each mutation-checked red).

## BUG-95 — `$CLAUDE_CONFIG_DIR` moved claude's transcripts and Wake kept reading `~/.claude/projects`

**Not watched go wrong on a live fleet** (the rule above wants an observation; this is here at wake-orch's ask, with the closure already in
`deferred.md`, 2026-09-30): found by reading, then reproduced 2026-12-29 as seven red tests. Claude Code's own docs say the variable moves the
configuration directory and with it session history, to `$CLAUDE_CONFIG_DIR/projects`; no live claude was run. **Cause, read in the code:**
`daemon.ProjectsDir` was `WAKE_PROJECTS` else `~/.claude/projects`, while `workflowsave.go`'s `claudeConfigDir` and `core.ConfigFile` already
honoured the variable. Everything keyed on it missed: `History` (a woken pane opened empty), `discover` and `discoverStream` (`/resume` and
`wake import` listed nothing), `discoverID` (a pick by id), `parkedStatuses` through `transcriptPath` and `transcriptindex.go`'s stamps (a `⌃Q`'d
fleet dropped out of the park book as "nothing to bring back"), and the other `transcriptPath` readers: the reopen (`reopen.go`), a fork's
parent check (`forkturn.go`) and its size (`transcriptSize`), a fork's or cleared pane's history and `/search` (`agent.transcriptFile`), a fork's
room history (`inheritedBy`), rewind targets and the rewind marker, spend (`spend.go`) and a workflow's records (`workflowdisk.go`). **The same
readers used `os.UserHomeDir`**, so under a relative `HOME` they read relative paths (`deferred.md`, 2026-11-10). **Fixed:** `core.ClaudeConfigDir`
(`internal/core/home.go`) is the one place that says where claude keeps its files: `$CLAUDE_CONFIG_DIR`, else `.claude` under `core.HomeDir`.
`ProjectsDir` is its `projects` (the `WAKE_PROJECTS` override stays), `userWorkflowDir` and `sendto.go`'s registry lookup call it, the daemon's own
`claudeConfigDir` is deleted (and `registered`'s empty-directory guard with it, unreachable now), and `core.ConfigFile`'s fallback reads
`core.HomeDir`. `demo/setup.sh`'s `env.sh` unsets the variable, so a recorder's own claude directory cannot reach the camera.
**Not changed:** a relative `$CLAUDE_CONFIG_DIR` is used as given (how claude resolves one is unrecorded); `mcp/spawnguard.go`'s operator-home guard
keeps `os.UserHomeDir` on purpose (it refuses a relative HOME); termsetup reads the `HOME` it is handed, never `os.UserHomeDir`, so it is no
reader of this. **Left open, in `deferred.md` (2026-12-29):** a window's own listings read the window's environment and the daemon its own, and
the `drift`/`live` lanes' helpers still spell `~/.claude`. Tests: `claudeconfigdir_test.go` (`ProjectsDir`, `History`, `Discoverable`,
`parkedStatuses`, `importSource` and `resumeSource`, `userWorkflowDir`, under the variable, a relative `HOME` and no home) and `home_test.go`
(`ClaudeConfigDir`, `ConfigFile`); each of `ClaudeConfigDir` ignoring the variable or reading `os.UserHomeDir`, `ConfigFile` reading
`os.UserHomeDir`, `ProjectsDir`, `userWorkflowDir`, `sendto`, `importSource` and `resumeSource` reading elsewhere, and the error paths ignored,
was mutation-checked red. Two of the tests are guards that pass before the fix and go red only under their mutation
(`TestWakeProjectsStillBeatsTheConfigDir`, the no-home pair). **Switching the variable on after sessions exist** hides the ones under `~/.claude/projects`
(claude cannot resume those ids either); a reopen then finds no transcript, spends each mark and says `has no saved conversation to resume`, which unsetting
the variable does not undo.

## BUG-96 — ↑/↓ recall left main chat's target line and its lone-`@` narrowing as they were

**Found 2026-12-29** by a read-only triage. After ↑ brought back `@sydney hello` the target line still read `→ @name or @all` and main chat
was not narrowed to sydney, until the next key; ↵ still routed right, since a send routes the draft as it stands. **Cause, read in the code:**
`Update`'s keystroke tail (`retarget().recompleted().scanning()`) runs only for a key `App.key` did not take, and `walkPrompts` takes ↑↓ (it
returns handled), so a recall changed the draft with nothing re-reading where ↵ would send it. `acceptCompletion`, `deleteSelectedDraft` and a take-back's `returned`
already call the tail themselves. **Fixed:** `walkPrompts` calls `retarget()` after it sets the draft, which covers main chat and every team's chat
(`retarget` runs each). **Not changed, on purpose:** the `@` menu is not re-asked on a recall. A recalled prompt that ends in an open token
(`@sydney ask @thea`, a bare `/mod`) would open a menu, and `App.key` gives a menu ↑↓ before the history, so the next ↑ would walk its offers
instead of going further back; recall stays menu-less and the next typed key opens one, as before. Tests (`recallretarget_test.go`): the target and
narrowing after ↑ and after ↓ equal what typing the same words gives, in main chat and a team's chat; a recall ending in an open mention opens no menu
and the next ↑ reaches the prompt before it (mutation-checked: dropping `retarget()` reds the first three, adding `recompleted()` reds the last).
**Cost, stated:** a recall now pays what typing the same mention pays, once per ↑ whose prompt narrows main chat to a different agent than the one before:
measured over alternating `@sydney`/`@thea` drafts, a narrowing change re-renders the chat in about 20 ms at 500 lines, 78 ms at 2,000 and 104 ms at 5,800
(`retarget` itself, 0.24 ms when the target does not change). Holding ↑ through history that alternates agents, in a long main chat, therefore steps at
that rate; a walk through prompts to one agent, or to nobody, pays none of it.

## BUG-97 — a directory listing cut at 512 was never read again, so `@node_modules/react` was never offered

**Found 2026-12-29** by a read-only triage (the gap was in `deferred.md` since 2026-11-12, with the fix named). Main chat always lists a directory and
a conversation lists any git did not index (`node_modules`, build output), from `readDirBounded`'s first `pathScanMax` (512) entries in the order the
filesystem gives them; typing only narrowed those (`listed()` prefix-filters what was read), and `scanningPaths` skipped the read once `want == dir`.
A name past the first 512 was never offered however much of it was typed, and the key line said only `listing cut at 512`. **Cause, read in the code:**
the skip asked whether the directory was listed, not whether the listing could answer what is typed. **Fixed:** the read takes the prefix (`readDirBounded(dir,
prefix)`: the names that begin with it, lower-cased as `listed()` compares, up to 512, going on through the directory a batch at a time and holding none of
what it passes), `pathMenu.filter` records which prefix the listing was read for, and `pathMenu.answers` asks the read again only when the listing cannot
answer: it is for another directory, the typed prefix does not extend the one it was read for (a backspace past it), or it was cut and the typed prefix is
longer than its own. A listing that was not cut answers every longer prefix, so typing on costs no further read; a directory of 512 or fewer is read once, as
before (`TestADirectoryOneReadHoldsIsReadOnce`). **Cost, stated:** one read is the directory's size in entries (a `getdents` loop, nothing held), off the draw
goroutine and one at a time as before: measured over 100,000 entries, a prefix with no match takes 0.2 s (1.4 ms for the first 512 as before), so a directory of
millions is seconds, and a read still out when the draft moves to another directory holds up that directory's read until it finishes (a read cannot be
cancelled). Meanwhile the menu shows the listing it holds narrowed by the new prefix - empty, or after a backspace past the read prefix a subset of what the shorter one
has - until the read lands; nothing signals a read in flight. A read that fails part-way through a directory records what it had as nothing and whole, as a failed single read always did. `deferred.md`'s gap is closed
(its `index.left` note stays). The key line of a cut listing now asks for typing, `listing cut at 512 - keep typing`, as the menu does past its ceiling
(`keyLine`; the owner's go, via wake-orch; `TestACutListingSaysSo`). Tests (`completioncut_test.go`): a name the first read left out is offered when typed; typing on through a cut
directory reads only until the listing is whole; a backspace within the read prefix reads nothing and one past it reads again; the filtered read keeps
only the prefix, any case, and says when it was cut. Mutation-checked: `answers` as the old skip, without the same-prefix clause (which loops reads),
treating a cut listing as covering, a read that ignores its prefix, and a dispatch that reads with the wrong filter or does not lower-case it each red the tests above
(they run the Cmd `scanningPaths` returns, `theReadOut`, not a read they rebuild: the review found a mutation of the dispatch green until they did).

## BUG-98 — an Esc pressed during a mouse drag typed `[<32;61;6M` into the draft, and was read as ⎋⎋

**Found 2026-12-29** by a read-only triage. A drag's motion reports arrive every few milliseconds, so an Esc pressed in one is the pump's one-byte chunk
followed at once by a report's. The pipe keeps no boundaries, so when Bubble Tea reads late it gets `\x1b\x1b[<32;61;6M` in one read (read in the pump's and the pipe's code, not caught live), and ESC followed by
any byte is that byte with Alt held. **Seen** (`keysFor` over those bytes, and the real binary under a pty): `alt+esc` and the runes `[<32;61;6M`. The
runes landed in the draft; the `alt+esc` is Wake's collapsed ⎋⎋ - it clears a conversation's draft and, idle with an empty box, opens the rewind picker -
though ⎋ was pressed once. `dragKey` dropped the runes only while an agent drag was armed. **Fix considered and not taken:** dropping report-shaped runes
after any alt+esc in the ui would clear the garbage and keep the false ⎋⎋. **Fixed** where the bytes are read: `alignedPipe.Read`, which already moves a
focus report behind mouse reports (`focusLast`), now moves the Escape keypresses of a read made only of mouse reports and those keypresses behind the
reports that follow them (`escLast`, `cmd/wake/escreport.go`). With the report first, the same bytes are a mouse message and then an Esc ending a short read,
which Bubble Tea takes as a keypress; no timer, nothing held back. Two fast real escapes and a report still arrive as the report and `alt+esc`. **Only
motion and the wheel move** (`orderFree`): a press or a release keeps its place, since what Esc does depends on which pane the click focused, so an Esc
read with the click it was pressed before must not be undone by moving it behind. **Left as it was:** an Esc sharing a read with a press or release is still
alt+esc and runes (the agent drag's drop in `agentdrag.go` still covers its release), and so is any read with typed text, an arrow or a paste in it; a paste's
body is never touched. Also left: an Esc, motion and a second Esc in one read (the second Esc is a keypress after the report, so the read is not
one run of keypresses and `escLast` leaves it whole). Tests: `escreport_test.go` (the table, and a 50,000-read property: only Escape moves, only behind order-free reports, a press or
release stays put, idempotent), `escreportpipe_unix_test.go` (the pipe, a paste's body left alone), and the pty `escreportscreen_unix_test.go` (one ⎋ and a
drag's report keep the draft and type nothing; two fast escapes and a report still clear it), and `TestOrderFreeIsOnlyMotionAndTheWheel` (the button table, with the release
and past-255 checks no terminal exercises). Mutation-checked: treating a press as order-free, running
`escLast` inside a paste, doing nothing and letting separate Escape runs merge each red a test.

## BUG-99 — a conversation drew a message the manager sent as the operator's own `› you`, and ↑ and the rewind picker offered it

**Found 2026-12-29** (triage after BUG-91; #340 marked the manager's sends and left the conversation's path out). **Cause, read in the code:** #340's
mark (`rpc.MessageManager`) was read by the room's fold, observe and restore only. The conversation's history came through `historyArrived` to
`userBlock` with the turn as a plain user turn, `promptsIn` took it for a prompt the operator typed, and the daemon's `promptTarget` offered it as a
rewind target; live, the replayed frame was an `Echoed` user turn the open conversation drops, so an open conversation showed nothing and a
reopened one showed `› you`. **Fixed:** the history reply and the live frame turn a manager-marked user turn into the peer line the room draws
(`↪ manager`, `App.withManagerPeers` in `apply`'s `FrameHistoryReply` case, `asManagerPeer` in observe), so the first read, an older page, a landing and
a board tile (seeded or live) all draw it, and `↑` never sees a user turn. `rpc.ManagerSent` is the one predicate (ui's copy is gone); the daemon's `promptTarget`
offers no target for it but keeps its uuid as the tip, as for an absorbed message - claude counts it, and a rewind declaring an earlier tip is refused as
`unseen later turn`. Tests: `restoreids_test.go` (`TestAReopenedConversationDrawsTheManagersMessageAsTheManagers`,
`TestAnOpenConversationDrawsTheManagersMessageAsItArrives`), `daemon/rewindmanagersend_test.go`; each call site and the daemon term mutation-checked red.
**The review found a third reader of the same turn**: `/search`'s hit marked it `› ` as the operator's own; `hitOf` now reports the manager's message as the peer kind
(`daemon/searchmanager_test.go`, `rpc`'s `TestManagerSentIsTrueOnlyForTheManagersMark`).

## BUG-100 — a wake that re-keyed an agent hid what main chat held from before it, in the agent's narrowed thread and its teams', and a fork lost `forked from`

**Found 2026-12-29** (triage after BUG-91; `deferred.md` carried the first half). **Cause, read in the code:** `rekeyed` moves the pane, the wake ask and the
room's asked-at to the conversation's id, and `focusAdmits` is a comparison of ids, so the lines main chat held under the old id (`SessionID`,
`by.ID`, `recipient.ID`, the `to` key; the restored copy `raw` too, which a later history reply re-derives the leading lines from) were no longer the
agent's. Its fork's `ParentID` was the id the daemon cut it from and never changed (BUG-119 moved it), so once `rekeyed` dropped the old row, `parentName` found no parent
on the next report. **Fixed:** `Room.rekeyed` files every line of the room and each team chat under the new id (`chunked.mapped` copies only the
chunks that moved), called from `rekeyed`; `App.movedTo` keeps old id to new, chains collapsed, and `parentName` followed it (BUG-119 replaced that with the daemon's report; `movedTo` stays for a late history reply); an open run of folded resumes, a resume line still being told (`resumeNote.agent`) and the thread's
focus move with the agent (so a `⌃A` that widened the chat stays widened), and a restore reply for the old id that lands after the wake is filed under the new
one and named as the agent (`relabeled`). The narrowed thread is re-derived from the draft by the same report's `retarget`, so nothing here draws again. **Not changed:** a parked fork a daemon restart brings back
still has no `forked from` (the park book carries no parent: its ruling), and **a window attached after the wake** (a second terminal, a detach and
`wake` again) sees the fork's `ParentID` - the old id, which the daemon keeps - with no row under it and nothing that moved it, so its header still draws
no `forked from` (`deferred.md`; closed by BUG-119). Tests: `restoreids_test.go` (the narrowed lone `@alex` and team, narrowed
across the re-key, a history reply after the wake, a fork through one and two re-keys), `chunked_test.go`; every term mutation-checked red - the first claim of that was false: the two reviews found the team-chat term, the `to`, `by` and `recipient` swaps, the multi-id key, one-per-chunk `mapped` and
the `raw` clone unpinned, and `TestARekeyMovesEveryIdALineCarries`, `TestATeamChatKeepsWhatAMemberSaidBeforeItsWakeReKeyedIt` and the several-per-chunk `mapped` case hold them now.

## BUG-101 — a restored message from one agent to another was missing from the sender's narrowed thread

**Found 2026-12-29** (triage after BUG-91). **Cause, read in the code:** `roomHistoryLines` heads a restored peer line with `Agent{Name: e.FromName}`, since
it holds sessions' ids and no fleet; the live line resolves the name through the fleet (`crossSpeaker`), so its `by.ID` is the sender's. `focusAdmits`
admits a peer line to `by.ID == id`, so a restored one reached the receiver's thread only, and a narrowed `@john` after a reopen lacked what john sent.
**Fixed:** `withSenders` (the manager's post-pass, extended) resolves a restored peer line's from-name the way the live one does. A name nothing
holds stays a name; as live, a name reissued since names its new holder (a from-name is a name, not an address). Test: `TestARestoredPeerMessageIsInItsSendersThreadToo`, mutation-checked red.

## BUG-102 — a SendMessage that was refused still read as sent in main chat

**Found 2026-12-29** (triage after BUG-91). **Cause, read in the code:** `withSend` draws an agent's send to a session outside the fleet from the call, "the
manager's intent, not proof of delivery", and nothing read the result afterwards, so a denied or errored send stayed `↪ manager → wf peer` with its
words. A conversation's own send hides a delivery receipt and shows anything else (`toolblocks.go`). **Fixed:** the room remembers each drawn call
(at most 32, `App.drawnSends`) and, when its result arrives and is an error or is not the delivery receipt for that recipient, appends one warn line
under it - `⚠ manager → wf peer not delivered: <reason>`, wrapped, the reason cut at 300 cells (a 100,000-byte result was a 1,054-row line), through `plainWords` (`NoticeSendFailed`, `sendfailed.go`). A
delivered send adds nothing. The recipient the model named goes through `plainWords` where the line is made, so neither this line nor the send's own carries a
sequence or a row of its own from it (the review's probe; a recipient the words reduce to nothing leaves no arrow on the failure line). **Live only**: a restore draws no agent's sends at all. Tests: `TestAFailedSendIsSaidInMainChatAndADeliveredOneAddsNothing`
(an error, an unmarked refusal, an error quoting a receipt, another recipient's receipt, a delivered one), `TestOnlyASendMainChatDrewIsSaidToHaveFailed`,
`TestDrawnSendsAreBoundedAndSettleOnTheirResult`, `TestAFailedSendsReasonIsPlainAndWrapped`; each term mutation-checked red.

## BUG-103 — a compaction's summary or a local command's output closed the public turn in a restored main chat

**Found 2026-12-29** (triage of the v0.1.24 QA batch); the cause had stood in `deferred.md` since 2026-08-15. A broadcast opens a turn in each
transcript that holds it, and the restore keeps an agent's prose only while one is open. **Cause, read in the code and the corpus:** claude writes
two kinds of `user` record nobody typed - a compaction's summary (`isCompactSummary` and `isVisibleInTranscriptOnly`, string content; 939 on this
machine, 2.1.278 to 2.1.358) and a local command's output (a record whose whole string is `<local-command-stdout>…</local-command-stdout>`: `/compact`,
`/login`, `/mcp`; 89, 2.1.241 to 2.1.358) - and `DecodeTranscriptLine` read neither mark, so both were `KindUserText`. `collapseBroadcasts` sets
the turn's state from every `KindUserText` (`open = public[i]`, false for one transcript's record), so one landing mid-turn closed the broadcast and
the agent's answer after it was dropped; the same text in two transcripts inside five seconds (two agents that each ran `/compact`) also passed for a
broadcast and was drawn as the operator's own line. A fork's copy of such a record closed the fork's turn through the same arm. **Fixed:**
`core.Event.Generated`, set in the airlock (`protocol.go`: `isCompactSummary`, one new policed word; `localreply.go`'s `isLocalCommandStdout`, which
`stripLocalCommandStdout` now asks too), and `roomHistoryLines` - the one place the restore's lines are built - leaves a Generated event out, so no
reader of `Room.raw` sees it. **Not changed here, and BUG-117's:** on disk neither record carries `Echoed` (the stream's copies do), so a reopened conversation drew
both as the operator's own `› you` block, `↑` recalled them and `/search` found them; the rewind picker still offers them as targets.
The 2.1.347 `/model` shape is a `system` record core already drops; a stream summary frame carries `isSynthetic`, not the mark, and is not a restore
input. An envelope counts only as one pair of tags (every one of this machine's 89 has exactly one), so two typed into one string are left as typed. Tests: `roomrestoregenerated_test.go` (both fixtures through `DecodeTranscriptLine` into a restored main chat, red before the fix, and the
false broadcast with its control), `generated_test.go` (the airlock; a typed turn quoting either record is never marked), and `isCompactSummary` joined
`injected_test.go`'s tables, which `make drift` also holds this machine's transcripts to. Each arm was mutation-checked red. Fixtures, hand-built from
the shape of claude 2.1.358's real records with made-up content (not captures): `testdata/transcript/compaction-summary.jsonl`, `local-command-stdout.jsonl`,
`compaction-summary-scheduled.jsonl` (a summary inside a turn claude started itself: `claudesTurn` turns it into that turn's started marker, which must
keep its effect, so the mark is not set on a claimed record; 6 of this machine's summaries are such).
**A consequence, found by the adversarial review and left as it is:** a turn claude starts itself leaves the restore no start to read when its own record is
dropped whole (`origin: task-notification`), is `isMeta` (a scheduled wakeup) or is a peer's message, so a broadcast's turn stays open through it. That was
already true of the prose before a summary, and is now true of the prose after one, where the summary used to close the turn by accident (the review counted
114 summaries on this machine that follow a task-notification record). No private turn is exposed - a typed turn closes it. Closing it takes a start marker
from the airlock for those records, which reaches the rewind tip (`promptTarget`, which BUG-99 changed for the manager's messages), so it is its own bug, BUG-118.

## BUG-104 — an agent a usage limit or an unreachable API had stopped came back idle after `⌃Q`, its `continue` forgotten

**Found 2026-12-29** by wake-orch's read-only triage of the daemon's park and reopen paths. **Cause, read in the code:** `markLeft` marked an
agent by the state the roster draws, and a stopped agent reads idle; only a reopen's own owed `continue` (`reopenFor`, `limit.reopened`) made
it `working`. The limit's and the unreachable API's resume lives in `agent.limit`, in this daemon's memory, so the next daemon owed nothing and
the agent sat idle until somebody typed. **Fixed:** `markLeft` marks any agent with a stop pending (`a.limit.stopped()`) working, so the reopen
sends the one `continue`; a limit that still holds fails it, `noteLimit` records a fresh stop with its reset and the ordinary resume takes over.
Tests: `reopenmarks_test.go` (both stops marked working; end to end, the usagelimit fake stopped, `⌃Q`, a login to another account, reopen: one
marked `continue`).

## BUG-105 — a `/resume` in the tens of milliseconds after `⌃C` is refused "not parked" — recorded, not fixed

**Found 2026-12-29** (triage, read in the code). `markParked` publishes the parked state before `completePark` has removed the roster row and
written the book; a wake is accepted only once `markWakeable` says so, and one in between is refused "is not parked". **Not fixed, wake-orch's
call:** the refusal is deliberate (`TestParkIsNotWakeableUntilItsOldGenerationFinishesStorage` holds it: a wake before the old finalizer is done
lets that finalizer erase the successor's roster row or park generation), it is the residual BUG-53's entry already lists ("a wake is accepted only once `completePark` has written the park
down"), and a person typing `/resume` does not reach it. If it is ever fixed the shape is a bounded wait for `markWakeable` in `unpark`.

## BUG-106 — `⌃Q` killed an agent `⌃C` had parked mid-turn and left it out of the park book

**Found 2026-12-29** (triage; `deferred.md` carried it since 2026-11-07). `⌃C` closes stdin and lets the turn finish, so a `⌃Q` that follows has no
stdin left for its interrupt. A turn that outlasted the grace was killed, and a kill withdraws the park (`endForShutdown`), so the agent ended
as an ordinary ending: no book record, no reopen, only `/resume`'s discovery. Reproduced: busy fake, `⌃C`, `⌃Q`, the whole grace, an empty book.
**Fixed (option D, wake-orch's):** `markLeft` notes a park in flight with stdin closed (`handParked`); `endForShutdown` keeps that park when the
grace ends the agent by force, `endAfterGrace` waits (half a second at most, `killEndWait`, once `keptEndWait`) for the kept ending so the book is complete before the clients close,
and the record carries `Left: parked`, so the reopen brings back a `▪` row and sends nothing: the operator parked it (the owner's 2026-12-09 ruling; wake-orch's
first spec booked it working, and the code review's objection won). The same mark covers a hand park that finishes its turn inside the grace, which
used to be booked working. `⌃C` keeps its meaning, and a session killed for any other reason is
still never booked (`TestASessionThatHadToBeKilledIsNotParked`, `TestAWedgedSessionKilledAfterAParkRequestIsReportedEndedAndNeverParked`). What
made the old rule: "what `--resume` loads from a transcript a kill cut is unrecorded"; it has been recorded since BUG-65 (`resume-killed.jsonl`).
Tests: `shutdownstop_test.go`'s `TestAQuitThatEndsAHandParkedBusyAgentByForceKeepsItParkedAndAReopenLeavesItParked`, `reopenmarks_test.go`'s
`TestAHandParkInFlightAtAParkingQuitIsMarkedParkedWhateverItsTurnIsDoing` (a `/quit` in flight stays working).

## BUG-107 — `⌃Q` over a fleet with nothing live sometimes said "Could not confirm" after parking fine

**Found 2026-12-29** (triage; `deferred.md` measured 15 of 25 replies arriving in 2026-08). The window writes `FrameParkAll` and a `FrameStatus`
behind it and takes the first status reply as the answer. With nothing live, shutdown reached `closeClients` in microseconds: it closed the
connection without sending what was queued, and a `FrameStatus` dispatched after it enqueued into a client whose writer had gone. **Measured on
this branch's base:** 2 of 40 runs lost the reply. **Fixed in two halves, each needed** (a 200-run trial with either one reverted
still lost the reply; the committed tests pin each half on its own): `parkAll` answers the asker with a status reply where it reads the verb, before it records it, and `closeClients` lets each client's
writer send its queue before it closes (`closeAfterDrain`; a client that takes nothing is closed after one second). **The window's second write**
(the status behind the verb) can find the connection closed by a daemon that read the verb and hung up in between; `askParkAll` no longer settles
on that error (`internal/ui/parkackwrite_test.go`), or the exit line could still say it could not confirm (the adversarial review estimated one quit in 1,500). Tests: `parkallack_test.go`
(a 30-run e2e, the drain, the dispatch of the frame and its order) and `internal/ui/parkackwrite_test.go`.

## BUG-108 — an agent that ended or parked with an ask outstanding went on reporting it

**Found 2026-12-29** (triage). Only a withdrawal or a turn's end cleared `a.pending`, so a killed, crashed or parked agent kept its asks in its
report (`RequestIDs`) and in the replay a window attaching later is handed (`pendingAskFrames`): a card nobody could answer. **Fixed:** `finish`
clears them, and every ending goes through it. Tests: `askreplay_test.go` (the agent; a kill and a park end to end).

## BUG-109 — the daemon's resume `continue` could be written into a turn claude had started itself

**Found 2026-12-29** (triage). `stateLocked` has read claude's own state word since 2026-12-23, but the resume's readiness (`limited()`,
`sendResume`) did not: a login or a reset landing while claude ran a turn of its own (a background shell's ending woke it) wrote a `continue`
into it. **Fixed:** one `betweenTurnsLocked` (nothing owed, no ask or tool, and no turn claude began after the stop) for both, and claude's `idle` word
nudges the resume goroutine for a stopped agent, since the turn's result, which already did, arrives before it. Only a `running` word *after* the
stop holds a resume (`claudeBusyAt`): no recording shows claude following a limit's or an unreachable API's failure with `idle`
(`2026-12-23-session-state-findings.md` lists both under "Not observed"), and the failed turn's own `running` must never hold the resume it caused. Tests: `resumeturn_e2e_test.go`
(the unit pair, and end to end the `limitself` fake: a login mid-turn holds, the idle word lets it go; the nudge's mutation is caught only with
the result and the idle word apart, which the test places).

## BUG-110 — the `/away` row read `zed · - 41` when a reply opened with a list

**Found 2026-12-25** in v0.1.23's QA, filed then in `deferred.md`. **Cause, read in the code:** `awayTallies` took `firstLine` of an agent's
newest message, and a reply that opens with a list has the list's mark on its first line, so the row read `name · - 41…` (or `* `, `+ `, `• `,
`1. `, `3) `). **Fixed:** the away row's words are `awayWords` (`awaypicker.go`): the first line with a mark taken off, a line that is only a
mark passed over. `firstLine` is shared with the rewind picker and is unchanged; the mark is recognised by `render.ListMarkerWidth` (`tabs.go`,
exported from the helper that expands tabs under a list item), with `•` read beside it. Test: `TestAReplyOpeningWithAListMarkIsReadWithoutTheMark`
(a lone mark standing alone was mutation-checked red).

## BUG-111 — `/prs` threw away the last answers, so a signed-out `gh` left every row reading `status unavailable`

**Found 2026-12-25** in v0.1.23's QA, filed then in `deferred.md`. **Cause, read in the code and reproduced red:** opening the box starts a fresh
`PRsView`, `r` sets `answers` to nil, and the daemon's ask replayed only a *final* (merged or closed) answer from its book; a `gh` signed out or
off the `PATH` answered nothing, so a pull request that had been answered a moment before read `status unavailable`. **Fixed on both sides:** when
the ask ends on `gh_missing` or `gh_auth`, the daemon replays the book's answer for each asked PR it has no fresh answer for, marked `rpc.PRAnswer.Stale`
(new, `omitempty`, so an older window reads it as an ordinary answer), before the reply marked `Last` (`replayStale`, `prask.go`; `prBook.last`); the
window keeps them, draws a stale title dim and adds `Showing what GitHub last said.` to the banner (`prsStaleWords`) while a stale row is on show (a dismissed one does not count). The replay writes nothing to
the book, and a final answer (merged or closed, which needs no gh) is replayed once, as itself, whatever is wrong with gh - the missing-gh path used to answer none. **Not changed:** a PR `gh` fails on while up (`could not read it`) still draws the failure
(`deferred.md`). Tests: `TestAnAskWithGhUnavailableReplaysWhatTheBookHoldsOfAnOpenPR` and
`TestAFinalAnswerIsReplayedAsItselfWhateverIsWrongWithGh` and `TestAFreshAnswerBesideASignInFailureIsNotReplayedStale` (`prask_unix_test.go`), `TestRWithGhSignedOutKeepsWhatGitHubLastSaidAndSaysItIsStale` and
`TestAFreshAnswerIsNotDrawnStale` (`prsmenu_test.go`); each of the two daemon replays, the dim, the banner line and its condition was mutation-checked red.

## BUG-112 — two menus could be open over one pane: a refocus opened `/away` over `/prs` or `/search`, a late `/resume` listing opened over a picker

**Found 2026-12-29** by a triage of v0.1.24 (`/search` closed the picker, rewind, jump and search but not `/prs`). **Cause, read in the code and measured
by opening every menu over every other:** each opener closed the others by a hand-kept list, and no two lists agreed (29 of 56 pairs left two
up). Most are unreachable by key, since each menu swallows keys, but three are not: `paneFree` (the away offer's gate) named neither `/prs` nor the
search box, so a refocus after a blur opened the away picker over either; a `/resume` listing landing late closed `/status`, `/usage`, `/prs`, the jump
box and the search box but not a picker or the rewind picker; and a late rewind reply was dropped over every menu but `/resume`. **Fixed:** one
`closeMenus` and one `menuOpen` (`panes.go`), called by every opener (the pickers, `/resume`, `/jump`, `/search`, `/status`, `/usage`, `/prs`, `/mcp`; the review found `/mcp`, which a late `/resume` listing opened over, and the two views of the pane, `showWorkflow` and `openHelp`, which opened over any menu) and read by
`paneFree` and the rewind gate; they replace six hand-kept lists. The rewind reply still yields to a menu already up. **Held by** `onemenu_test.go`:
every opener over every other (`TestOnlyOneMenuIsEverOpenWhicheverOpensOverWhichever`), `closeMenus` against `menuOpen`, and a reflective guard
that fails for an `App` field (or a field of one: `mcpUI.menu`) with an `Open()` or an `Up` and no row, `/workflows` and `/wake-help` being named as views of the pane, which close the menus they would cover (`TestAViewOfThePaneClosesEveryMenuItWouldCover`); the away picker has its own matrix (`TestTheAwayPickerOpensOverNoOtherMenu`); the refocus table gained `/prs` and the search box. Each of the closer's terms,
`menuOpen`'s, the friends opener's call and a missing row was mutation-checked red.

## BUG-113 — a `!cmd` that had finished could print `failed to reclaim what the command started: operation not permitted`

**Seen once** (2026-12-24, `echo bang-marker-7` under a load of 15 to 25 in a gate run; 200 of 200 on an idle machine), filed then in `deferred.md`. **Cause, measured
2026-12-29:** on macOS `kill(-pgid)` answers `EPERM`, not `ESRCH`, for a process group whose every member is a zombie (a command left `true` in its own
group, polled until `ps` showed `Z`: `bangKillGroup` read "operation not permitted"; after the wait, "process already finished"). After a bang's `Run` the shell is reaped, so such a
zombie is something the command left that exited and awaits its new parent's wait; load stretches that wait. `core.killGroupError` maps only `ESRCH`, and core's test keeps `EPERM`
on purpose, so the report was Wake's. **That `echo` left a zombie is a guess; the mechanism is not.** **Fixed:** `bangKillGroup` waits an `EPERM` out
(`killGroupSettled`: a look every 5 ms for at most 250 ms) until the zombies are reaped and the answer becomes `ESRCH`. `EPERM` is not mapped to "gone": it also
means a member Wake may not signal (a leftover `sudo cmd &`), and one that outlasts the wait is reported as before. Every caller of the kill (`runBang`,
`/login`'s and the sign-in check's `bangRun`, the path index's `runCapped`) runs inside a `tea.Cmd`, and exec's cancel on its own goroutine, never on the draw goroutine.
Tests: `TestAGroupOfOnlyZombiesIsGoneOnceTheyAreReaped` and `TestAGroupThatStaysUnsignalableIsStillReported` (`bangproc_unix_test.go`; they skip where an OS signals zombies);
no wait, a laundered `EPERM` and a wait of two seconds were each mutation-checked red.

## BUG-114 — ⌥↑ and ⌥↓ moved a picker's cursor where the legend says they are prompt history

**BUG-10's residue**, found again 2026-12-29 by a triage of v0.1.24 (BUG-10 measured `alt+down: picker cursor 0 -> 1` in 2026-08 and the `⌥↵` half was fixed for the
bypass confirm). **Cause, read in the code and reproduced red:** `pickerKey` switches on `m.Type` and never reads `m.Alt`, so the pickers it serves
(`/friends`, `/away`, the team-quit and bypass confirms) took ⌥↑/⌥↓ as ↑/↓; a question card hands them back (`cardkeys.go`). **Fixed:** `App.key` closes a picker on ⌥↑/⌥↓ before reading it
(`altArrowHandsBack`, `picker.go`), so the key does what it does with no menu, the prompt-history walk: handing the key back alone would have left the menu up over a recalled
draft, whose `↵` it would then take (the reason `App.update` closes one for any key that reaches the composer). A bare ↑↓ is still the menu's; the `/model` and `/effort`
boxes read every key themselves and are unchanged. **Not changed, and filed in `deferred.md`:** the other menus (the rewind picker, `/prs`, `/usage`, the filter boxes) still
read ⌥↑↓ as ↑↓. Test: `TestAnAltArrowIsPromptHistoryNotAMenusCursor` (each picker kind, both keys, and the bare arrow; the close,
the Alt term and the ↓ half were each mutation-checked red).

## BUG-115 — a killed test run left its scratch directories in the temp directory for good

**Found 2026-12-29** by a read-only triage of the harness: `$TMPDIR` held 14 `wake-screen` (13 empty, one with a 30 MB built binary), 13 `waket`,
15 `waketconfig` and one `wake-mcp-home`, dated 12-17 to 12-25. The same cause BUG-16's entry already named (22 `wake-screen` directories, 373 MB):
the cleanup does not survive the test binary dying. **Cause, read in the code:** each directory was removed only by a `t.Cleanup` or by `TestMain`'s
`RemoveAll` after `m.Run`, and a package timeout, a `⌃C` or a SIGKILL skips both - the ordinary end of a `make ci` somebody abandons.
**Fixed:** `internal/testtmp` names each directory for the process that made it, `<kind>-<pid>-<n>`, from a closed set of kinds (`wake-screen`,
`waketconfig`, `waket`, `wakeh`, `wakepr`, `wakew`), and `Reap`, called in a `TestMain` before its first `New`, removes the ones whose pid is gone (`kill(pid, 0)`
says ESRCH; a process this user may not signal answers EPERM and counts as alive). **A live owner's directory is never touched** - gates run side by
side in parallel worktrees - nor is a name with no readable owner (what `os.MkdirTemp` made before), a file or a link; a reused pid keeps a dead
run's directory until that process is gone too. `cmd/wake` (12 sites), `internal/mcp` (its scratch HOME) and `internal/rpc` (its socket directory,
which gains a `TestMain`) make theirs with `testtmp.New`; each kind counts its own, so for a macOS pid and under a thousand directories of a kind the name is no longer than
`os.MkdirTemp`'s would be for it (`<kind>-<pid>-<n>` against the kind and ten digits), and a socket under a scratch HOME fits where it fitted. `pr` and
`w` became `wakepr` and `wakew`, 2 to 4 bytes longer than before; the deepest socket under either is `<root>/harbor/s`, about 70 bytes at a 49-byte `$TMPDIR`. `internal/core/tempdirs_test.go` is the tripwire: no test asks
`os.MkdirTemp("", …)` or `os.MkdirTemp(os.TempDir(), …)`, and a package that calls `New` calls `Reap` in its `TestMain` (each rule mutation-checked red;
an alias, a variable or another function making the directory is not seen). The 49 old-named directories
(12-12 to 12-27, 29 MB) were removed by hand once `lsof` showed nothing open in them; today's were left. **Shown live:** a `cmd/wake` run killed by
its own `-timeout` left `wake-screen-<pid>-3`, `wakeh-<pid>-2` and `waketconfig-<pid>-1`; the next run removed them, and a second binary starting
while a 150-iteration run was still going left that run's three directories alone.
**Not covered at the time, and fixed by BUG-120:** `internal/daemon`'s `tempRoot` (`harness_test.go`), a second maker (`os.Mkdir` of `wk` and eight random digits under
`os.TempDir()`, 193 call sites through `tempRoot`, `tempSocket` and `tempHome`), still leaked 41 `wk########` directories, because `TestEverySocketPathThisSuiteBuildsFitsInSunPath`
measured its paths against the 103-byte limit and relied on that name's fixed width. Also left: directories made at a spelled-out path on purpose (`os.MkdirTemp("/tmp", …)`, which is the temp directory on a Linux with no `$TMPDIR`, in
`setupclicks_test.go`, `internal/core/recordsh_unix_test.go`, `internal/mcp/spawnnewdir_unix_test.go` and `internal/daemon/fleet_test.go`; a project
root in `livegate_unix_test.go`), `t.TempDir()`'s own, and a daemon a killed run had forked, which keeps running until it exits itself (BUG-16's open
question, not this one).

## BUG-116 — no test drew a Sonnet 5.6 row in `/usage`'s tokens by model

**Found 2026-12-29** by the same triage. Not a defect in the product: `modelDisplay` has `claude-sonnet-5-6`, and the table draws it. It was a hole
in the tests: `TestAModelIsOneRowHoweverItsIDIsSpelled` only spelled Opus 5.5 and Haiku 4.5, so deleting that entry left every test green and the
row drawn as the raw id. **Fixed:** the same test now spends on `claude-sonnet-5-6[1m]` and `claude-sonnet-5-6` and reads one `Sonnet 5.6` row with
the summed 750.0k. Mutation-checked: without the `modelDisplay` entry the row reads `claude-sonnet-5-6` and the test fails.

## BUG-117 — a reopened conversation took a compaction's summary and a local command's output for the operator's own words

**Found 2026-12-29** by the code review of BUG-103's fix. Same records, same cause, a different reader: on the stream both arrive `Echoed` (`isReplay`,
`isSynthetic`), but on disk neither carries a mark `Echoed` reads, so what a reopened conversation read back was a plain `KindUserText`. **Cause, read in
the code:** `userBlock` headed it `› you` (only `Echoed` took the transcript's label, so the live stream and the reopened view disagreed),
`typedByHand` let `↑` recall it (the draft got the summary's text, and `↵` sends a draft back to the model as the operator's words) and `isProse` made
`/search` find it as one of the operator's messages (and count it toward an around page). **Fixed:** each reads the airlock's `Generated` beside
`Echoed` (`userBlock`: the transcript's label; `typedByHand`: not a prompt, which the room's `fold` shares; `isProse`: not a message). **Not changed:** the
rewind picker still lists such a record as a target, because `promptTarget` skips `Echoed`, `Absorbed` and a notice, and nothing in it reads `Generated`; whether claude counts a
summary as a turn when it checks a rewind's last-seen message (`unseen_later_turn`) needs a live probe first, and BUG-99 (`fix/room-restore-ids`) has
since changed `promptTarget` for the manager's messages (they count for the rewind tip and are no target), so it is left to its own work. Tests: `generatedrecords_test.go` (both BUG-103 fixtures through
`DecodeTranscriptLine` into a conversation: the labels, and the prompt history) and `searchgenerated_test.go`; each of the three reads was
mutation-checked red.

## BUG-118 — a turn claude starts itself left a restored main chat's broadcast open through it

**Found 2026-12-29** by the adversarial review of BUG-103's fix; **fixed 2026-12-29** (`fix/self-started-turn-closes-broadcast`, into the bug batch). A restored
broadcast's turn is closed only by something decoded, and claude starts turns of its own that decoded to nothing, so the prose of such a turn was restored as
the broadcast's, against `collapseBroadcasts`'s own rule that what an agent says in a turn claude started is not public. **Cause, read in the code:** a
`task-notification` record was dropped whole (`decodeTranscript`), an isMeta wakeup and a subagent's hand-back were dropped by `claudesTurn` (which started a turn only
for a record that was not isMeta, and claude 2.1.358 writes both isMeta), and a peer's message stayed a `KindCrossSession`, whose arm never ended a turn. **Older than
BUG-103**: the prose before a compaction summary inside such a turn was restored on the base; BUG-103 added the prose after one, where the summary used to close it by accident.
No private turn is exposed: a typed turn closes the broadcast's. **Counts, this machine's last 14 days of transcripts (about 790 files; counts only, nothing from them kept):**
3,609 task-notification records, 449 isMeta scheduled wakeups, 4,533 isMeta peer messages and 703 subagent hand-backs, each a top-level user record at a turn boundary
(nearly all straight after an assistant `end_turn`) and followed by claude's own answer; a message taken up mid-turn is the `queued_command` attachment instead, already `Absorbed`.
**Fixed:** the transcript decoder (never the stream's) gives a task notification's record, an isMeta scheduled record and an isMeta record from a peer whose text is no
cross-session message (a hand-back) the started marker a loop's wakeup has, flagged `core.Event.Uncounted` (`notificationStart`, `claudeOwnMarks.scheduled`, `claudesTurn`'s
`fromPeer`), so `collapseBroadcasts` ends the turn there as it does for a loop's. A sidechain's record gets none (a hand-back a subagent got from one of its own included), and neither does a record that is not a user's; a typed
turn quoting the tags gets none (the mark is `origin`). A peer's message ends the turn in `collapseBroadcasts` itself, unless it is `Absorbed` or the agent had said nothing
in the turn yet (`spoke`): such a message was written before claude answered the prompt, which claude read with it and answered once, and closing there dropped that answer (the
adversarial review: 19 of 31,650 peer records on this machine have a typed prompt for a parent, and the base kept the answer). The manager's message still opens a public turn.
`origin.kind peer` is the one new Claude word read, a plain-English value the airlock guard classes as generic (it was already in `injected_test.go`'s ruled tables).
`claudeOwnMarks` and `claudesTurn` moved from `vocabulary.go` to `localreply.go` (the user records claude wrote itself) to keep both files under the 800-line max.
**The rewind tip, `↑` and the picker are unchanged:** no recording shows claude counts these records for `unseen_later_turn` (BUG-81 found it counts a command's invocation record
and a message taken up mid-turn, not the command's caveat, which is isMeta, or its output), and declaring a record it does not count is untried, so `promptTarget` reads
`Event.CountedStart` (started and not `Uncounted`) and a non-meta wakeup, the one seen counted (2.1.329), still moves the tip. The marker is text-less, so `↑` and the picker
offer nothing for it, and a reopened conversation draws it as nothing. **`Event` did not grow:** `Uncounted` sits in `LocalCommand`'s padding (beside the other bools it made
the struct 336 bytes against 328) and is `json:"-"`, never on a frame.
**Four recorded rulings changed with it**, each in its test: a task-notification line decodes to the started marker (it was nothing), an isMeta record carrying `wakeupSource` or
`turnOrigin:"scheduled"` is a started turn (it was nothing), a subagent's hand-back decodes to the marker (`handback_test.go`: it was no event), and
`compaction-summary-scheduled.jsonl` holds two markers, the wakeup's and the summary's.
**The cost, said plainly:** a marker takes a slot in the daemon's history ring (`historyEvents`, 400) and in `Room.raw` (1,600), so a restore reaches back less far for an agent that
gets many notifications. One broadcast and 250 notification-and-answer pairs is 252 events on the base and 502 with the markers: the adversarial review's probe found the base's ring
kept the broadcast and this one's 400 did not (`more` true), so such a restore draws the later turns and not the broadcast. About 250 markers a day on this machine. Not changed
here (`deferred.md`). **Not changed:** whether claude counts a task notification, an isMeta wakeup, a hand-back or a peer's message as a turn for the tip needs a real claude
(`deferred.md`), and two other isMeta shapes that start turns and still decode to nothing (a `[Cross-session idle notice]`, 2 here, and `origin.kind auto-continuation`, 1 here;
`deferred.md`). Tests: `roomrestoreselfstarted_test.go` (the four records through a restored main chat, red on the base; a peer taken up mid-turn, one read with the broadcast,
the manager's; a reopened conversation and `↑` unchanged), `core/selfstarted_test.go` (each record, the flag, the live decode carries none, the size and the wire),
`daemon/rewindselfstarted_test.go` (the tip stays behind each; a non-meta wakeup counts); the fixtures
`broadcast-then-{task-notification,scheduled-wakeup,peer-message,subagent-handback}.jsonl` are hand-built from the shape of recorded records with made-up content, not captures. Each arm was
mutation-checked red: the notification marker, the isMeta wakeup start, the hand-back's `origin.kind peer` term, the peer arm (its old form, an Absorbed peer closing, a peer closing before the
agent spoke, a turn opening that forgets the agent's silence), `CountedStart`, `Uncounted` on each marker (set false, and set on the non-meta wakeup), the sidechain guards (notification and hand-back) and the user-record guard, the origin-only mark, and the flag's place in the
struct (beside the other bools it makes `Event` 336 bytes, not 328).

## BUG-119 — a window attached after a wake that re-keyed a parent drew no `forked from` for its forks

**Found 2026-12-29** (BUG-100's open half; `deferred.md` carried it). **Cause, read in the code:** `server.fork` hands `launch` the parent's roster id, which `agent.parent` holds and
`snapshot` reports as the fork's `ParentID` for as long as the fork lives. A wake after a `/clear` files the woken agent under its conversation (`replaceParked` deletes the old
row), so the report no longer lists the id the fork names. BUG-100's `App.movedTo` bridged it for a window that saw the row replaced; a second terminal, or a detach and `wake` again,
was never told and had only the old id. **Fixed in the daemon, so every client reads one answer, and by identity, never by id** (`forkparent.go`): each roster row holds a `filing`, the id
it is filed under now, shared by the row and every row a wake of it files in its place (`replaceParked` hands the woken row the old one's and sets its id; `withdraw` sets it back only where
it puts the old row back, so a failed wake reports as before, and if the old id was taken meanwhile it stays at the failed row's id, which names nothing). A fork takes its parent's filing when it
is admitted (`register`), a woken fork keeps its own. `fleet()` reads each live row's parent through it in the same `s.mu` hold that copies the rows and rewrites only its own copy, and `retire`
remembers an ending with the parent as it was when the fork ended. No walk and no map: nothing to loop and nothing that grows. **The first cut kept a map from the old id to the new one, and the code
review and the adversarial one found what a string cannot tell apart:** a session resumed under the id the wake left (`/resume` of the old conversation is not fenced, rightly) is another agent,
and its forks were named after the first; an import's `ParentID` is the id of a transcript no row holds, which `explainHeldSource` matches, and it was rewritten too (a second import
of the source was told "close it there first"); and a failed wake of the new holder erased the first row's entry. A holder of the old id now has a filing of its own and an import has none.
**One more, in the UI, found the same way:** in a window that watched the re-key the report named the fork's parent by its new row while the stale parked row was still in the fleet, so
`parentName`'s name-reuse guard saw two `alex` rows and the header read blank for that report (`renamed` ran before `rekeyed` dropped the old row); a second terminal hears only the push and stayed blank until the
next report. `rekeyed` now runs first (`applyStatus`), and `TestAForkStillNamesItsParentAfterTheParentsWakeReKeyedIt` feeds one push, where it used to feed two. **And once more on the re-review:** a wake reports its row before its process
runs (`rekeyed` waits for a PID), so for those reports the window still holds the old parked row beside the new one, both named the same, and the guard blanked the header again; it now tells them apart by the old
row's `Conversation` (`TestAForkKeepsItsHeaderWhileItsParentsWokenProcessIsStarting`). `explainHeldSource` read the report's `ParentID`, which is now where a parent is filed, so it missed a fork whose
parent was re-keyed (an import's refusal then told the operator to "close it there first" of a process that is Wake's own) and could name that fork for someone else's import of the id the woken row left; it reads
the edge each live row was cut with (`agent.parent`) as it always meant to.
**The park book still holds no parent**: a filing is daemon memory, never written, and every row that holds one dies with the daemon. The UI's own route to the same fact is gone: `parentName`
no longer reads `App.movedTo` (kept, with `movedOnto`, for a history reply that lands after the wake). **A skew:** a UI on this build against a daemon on an older one draws no `forked from` for a
fork whose parent was re-keyed, in a window that watched it too, until the daemon restarts (the status line already names a differing daemon build). `wake status` reads the same report,
so it names the parent in these cases where it printed a short id. **Not changed:** a parked fork a daemon restart brings back still has no `forked from` (the book carries no parent: its ruling);
a fork that ended before its parent was re-keyed is remembered with the id it was cut from (nothing re-reads an ending), so in a window that watched the re-key the ended fork's open DM no longer
follows its parent as it did through `movedTo`, and draws no `forked from`; and a fork admitted in the milliseconds between its parent being read
and its own admission, while another window wakes that parent, finds no row to take a filing from and reads the id as before. Tests: `internal/daemon/forkparentrekey_test.go` (one and two re-keys,
a failed wake, a failed wake whose old id was taken, a wake that keeps its id, a woken fork, an ending before and after, a report that writes nothing, a holder of the old id, an import of it, the holder's failed wake, a refused wake, a second re-key after a fork, an import's refusal, wakes against forks coming and going under `-race`),
`restoreids_test.go` (a window attached after the wake, BUG-100's two moved to the daemon's `ParentID`), and the real binary, `cmd/wake/forkparentscreen_unix_test.go`. **Since BUG-121:** `explainHeldSource` and the tests that read its sentence (here, "an import's refusal" and two more; in `import_test.go` and `fleetlines_unix_test.go`) are gone - a fork is no longer a holder of its source, so there is no import refusal left for a fork to explain.

## BUG-120 — the daemon tests' scratch directories were left in the temp directory by every killed run

**Found 2026-12-29** while closing out BUG-115, which left `internal/daemon`'s `tempRoot` for its own change. **Cause, read in the code:** `tempRoot` made `wk` and eight
random digits under `os.TempDir()` with `os.Mkdir` and removed it in a `t.Cleanup`, which a timeout, a `⌃C` or a SIGKILL skips; nothing ever reaped it, and
`internal/core/tempdirs_test.go` named it outside the guard. **Shown on the base (5f82f281):** a daemon test binary run with a private `TMPDIR` and
`-test.timeout=3s` died with `test timed out` and left `wk96309203`; a second run in the same `TMPDIR` passed and left it there.
**Fixed:** `tempRoot` makes its directory with `testtmp.New(testtmp.Daemon)`, so a name is `wk-<pid>-<n>` (the old `wk########` has no dashes, so `Reap` never reads
it back, as BUG-115's rule says of a name with no readable owner), and the daemon's `TestMain` calls `testtmp.Reap()` after its re-exec switch (the fake daemon, agent, `ps`,
`gh` and `mcp` children are this binary and exit inside the switch, so only a run reaps). **The sun_path budget** was the reason `tempRoot` stayed fixed-width, and it is
kept by budgeting the widest name instead of the drawn one: `testtmp.Widest(kind)` is the kind, two dashes, seven pid digits and six serial digits (17 bytes for `wk`),
`New` refuses a pid or serial wider than that (`newFor`), and `TestEverySocketPathThisSuiteBuildsFitsInSunPath` swaps the drawn name in each real path for `Widest`, so
the verdict depends on `$TMPDIR` alone and not on a run's pid. Measured with the real helpers at a 48-byte `$TMPDIR`: the deepest path the test measures (`SocketPath` under `tempHome`) was 77 bytes
(+29 past `$TMPDIR`) and is now 84 at its widest (+36), 19 under the limit. **The cost is 7 bytes of what the budget test certifies:** the longest `$TMPDIR` it passes is 67 (a 67-byte one passes, 68 reads `104-byte path at its widest (97 as drawn)`),
where it was 74. **That figure is not the suite's real tolerance** (found by the code review; older than this fix, left for its own change): three tests bind a named fleet's socket under
`tempHome` (`build_test.go`, `fleetrename_test.go`; `FleetSocketPath`, `.wake/fleets/<name>/daemon.sock`, 32 bytes past the directory for `canyon` against the 18 of `.wake/daemon.sock`
that the table measures), so at a 64-byte `$TMPDIR` the budget test passes and those two fail on `SocketPath`'s own refusal (`socket path is 107 bytes and the limit is 103`), and at 58 all pass: the
suite tolerates about 60 on macOS: exactly 60 with the old 10-byte name, and now 57 to 61 by the name drawn (`wk-<pid>-<n>` is 9 to 13 bytes), so a `$TMPDIR` of 58 to 61 passes those two or fails them by the run (found by the adversarial review), which the budget test, measuring at the widest name, does not see (a known gap, left for its own change: `deferred.md`, "what BUG-120 left out"). Putting `FleetSocketPath` under `tempHome` in the table would
certify +50 at the widest name (98 bytes at 48, the longest `$TMPDIR` 53), and `cmd/wake`'s pty tests that start a named fleet under a scratch HOME are probably deeper still (read, not measured).
`maxPidDigits = 7` is an assumption written from memory of the kernels' documented limits (Linux's `pid_max` tops out at
2^22, macOS at 99999) and not measured here; `New` fails loudly on a wider pid. The guard grew two rules: `internal/daemon` is on the packages that must reap, and no test file may `os.Mkdir`
or `os.MkdirAll` a path built from `os.TempDir()` in the same function (`handMadeTempDirs`; the old `tempRoot` is its test's first case). **Shown live:** a timeout-killed run's
`wk-<pid>-1` was removed by the next run; a second binary starting while a run was alive left that run's directory alone, and the run killed by its exact pid had its directory removed by the
next. Mutation-checked red: `pidAlive` always false (the live run's directory goes), `TestMain` without `Reap` (the dead run's directory stays; the guard names it too), the old `tempRoot`
shape (the new rule), `New` past `Widest` (`TestNewRefusesAPidOrASerialWiderThanWidestAllows`) and the guard's fixed-point loop cut to one pass (its `assigned in reverse` case). **The 39 old directories** (12-08 to 12-25, 24 KB) were removed one at a time by literal path
once `lsof +D` showed nothing open in each. **Not changed:** a fake daemon a killed run forked keeps running (BUG-16's open question) and the next run's `Reap` removes its directory under it;
`internal/daemon/fleet_test.go`'s `os.MkdirTemp("/tmp", "wkf")` and the other spelled-out paths stay as BUG-115 left them. Tests: `TestWidestIsTheLongestNameNewMayMake`,
`TestNewRefusesAPidOrASerialWiderThanWidestAllows`, `TestTheHandMadeDirectoryRuleSeesWhatTempRootDid`, `TestNoTestMakesItsTempDirectoryOutsideTesttmp`.

## BUG-121 — a parked agent could not be woken while a fork cut from its conversation was running

**Found 2026-12-29** by BUG-119's real-binary scenario. **Fixed** (wake-orch's GO: a fork is no holder of its parent; the owner reviews it in the PR). **Reproduced** on the real binary with the scripted fake
agent (`scriptClears`; not a live model, though the argv is the one `core.identityArgs` builds): `wake new alex`, `/fork` (a fork that stays running), park alex (`/park @alex`), then `/resume alex` was refused:
`@alex: a process is still running under session <alex's conversation>, so resuming it would put two processes on one transcript and silently lose one of them; close it there first`. The same without and with a
`/clear` first. **Cause, read in the code:** `unpark` asks `resumeSafe` for the conversation it would resume; `idsInUse` matched `core.SessionArgvMarkers` over the whole `ps` listing, which includes `--resume <id>`;
and a fork's argv is `--resume <the conversation it was cut from> --fork-session --session-id <its own id>` for the whole life of its process. The marker's own comment kept `--resume` for "a fork in flight ... a parent
whose fork is still starting reads as held", written for *starting*, and it held for the fork's whole life. **The refusal's sentence was false either way**: it told the operator to close a process "there" when the
holder was Wake's own fork, which `wake status` lists under another name.
**Fixed in core, by what a process writes** (`core.HoldsSession`, `argv.go`; `idsInUse` asks it one `ps` line at a time, still one `ps`): a process holds the id after `--session-id`, and the id after `--resume`
unless it is the one adjacent pair `--resume <id> --fork-session` that `identityArgs` builds for every fork and import. A fork reads its parent and writes its own id (the parent's file is byte-identical across a
fork's life while its parent sat idle, `2026-08-10-live-fork-findings.md` §5, `2026-08-09-resume-fork-findings.md` §7; and a fork writes no file at all before its first prompt, `2026-10-29-fork-transcript-findings.md`), so it
holds only its own id: a fork *onto* the id asked about still holds it, and a line that is a fork and a plain resume of the same id still holds it. **Every other arrangement of the two flags keeps the answer it had, a refusal** - a flag between
`--resume <id>` and `--fork-session`, `--fork-session` first - because the unsafe error here is the other one. (Spellings the markers never saw, `--resume=<id>` and `-r <id>`, are still not seen: unchanged.) `SessionArgvMarkers` is unchanged: it says what
names a session, `HoldsSession` says what writes one.
**Import, the same root:** `explainHeldSource` existed only because a Wake fork's `--resume <src>` matched the source's marker forever (the I2 case), and its sentence ("Wake can no longer tell whether
anything else is holding it") is false now that a fork is told apart. It and its tests are gone (`import_test.go`, `fleetlines_unix_test.go`; BUG-119's `forkparentrekey_test.go` kept its `ParentID` assertions and lost the three that read the
sentence). **What changes for an operator:** a second import of a source Wake already imported is allowed, as a second `/fork` of one agent is (two snapshots); a plain `claude --resume <src>` still refuses an import, and says so.
**The accepted risk, unrecorded - and wider than "starting":** a wake (or an import) at any time between a fork's start and its first prompt. A fork's argv is the same in its first second and its last, `init`
is per turn, and **the fork writes no transcript of its own until its first prompt** (`2026-10-29-fork-transcript-findings.md`: about fourteen seconds in that run, and an operator may leave a fork unprompted for minutes or hours),
so nothing on claude's wire or disk says it has finished reading its parent; such a fork is treated as a running one and does not hold its parent. Before this fix it held its parent for that whole stretch. What is unknown is what a fork copies
when its parent's file is appended to between its start and that first prompt: whether the copy is the conversation loaded at start (what `agent.forkBytes` assumes, a guess) or a read of the file then
(`2026-08-10-live-fork-findings.md` §12, "the nastiest composition available"). It puts the fork's copy at risk, not the parent's file, which no recording shows a fork writing (the recordings had an idle parent throughout), and it is the same composition
Wake already permits by forking a live idle parent and then messaging it (`deferred.md`, "Fork - Wake does not stop a parent taking a turn while a fork of it is running"). **The alternative, a Wake-owned fork with no transcript of its own holding its parent,
would bring the bug back for the commonest case**: `/fork`, then park and wake the parent before typing to the fork. **The evidence for "a fork never writes its parent" is old:** the comparison of the parent's bytes was made at claude 2.1.226 (2026-08-10), with the parent idle throughout, and nothing re-checks it at the 2.1.329 to 2.1.358 Wake targets
(2.1.311's note is about when a fork's own file appears). A parent parked with a turn left open is a case no recording covers: a plain `--resume` of it appends a synthetic close (`2026-11-07-interrupted-turn-resume-findings.md`), and whether a fork of the same parent writes its own close only into its
own copy is unrecorded (a guess that it does). **It is unrecorded, and stays so here: recording it needs a real `claude`**, and this change ran none. Tests: `internal/core/argvholds_test.go` (derived from every argv `identityArgs` builds, plus spelled shapes), `internal/daemon/parentwake_unix_test.go` (a real fork
running, a hand fork, and the shapes that still refuse), `import_unix_test.go`, and the real binary, `cmd/wake/parentwakescreen_unix_test.go`.

## BUG-122 — the fleet's sweeps reported `EPERM` for a process group with nothing left in it to signal

**Seen once** (2026-12-29, a load of about 72): `TestTheFleetsEndingSweepsAGroupAnIgnoringAgentStartedDuringTheGrace/ctrl-q` failed with "pid … of what the agent started is still running", and the log before it read
`left a process group that could not be swept: operation not permitted`. **Cause of that line, measured on macOS 27.2.1:** `kill(-pgid)` answers `EPERM`, not `ESRCH`, for a group whose every member is a zombie, and answers success
(signalling the live one) for a group with one member it may signal, so `EPERM` never hides a running member of ours; it can hide one Wake may not signal (a leftover `sudo cmd &`), which is why core keeps it. In the quit test it is
`retire`'s kill of the agent's own group (`spawn.go`), which runs microseconds after Wake reaps the killed agent while the fake's own child is still a zombie awaiting launchd: a temporary diagnostic (not kept) found that child answering
`kill(pid, 0)` with success - a zombie reads as running - in 6 of 7 events, and the group reading "already finished" after 0.13 to 77 ms at a load of 66. **The line is routine, and it is not what failed that run:** it was logged in 11 of 24 runs
of that test at a load of about 55, every one passed, and an orphaned zombie is gone in 1.5 ms at most there against the test's 15 s wait. What did fail is not known; BUG-123 is a real hole with the same symptom, and nothing shows it was
that run's. BUG-113 had waited the `EPERM` out for a `!cmd` only (`killGroupSettled`, `internal/ui`), so `endGroup`, the spawn path's sweep, `worktreeKillGroup`, the world sweep and the reaper passed it on.
**Fixed:** `core.KillGroup` waits out an `EPERM` itself (a look every 5 ms for at most 250 ms, `groupZombieStep`/`groupZombieWait`) and reports it after that, so every caller has it and the UI's copy is gone. It is not taken for "gone".
Where it blocks is off the draw goroutine in every caller (a bang's runs in a `tea.Cmd`, the rest in the daemon, none holding a lock); inside a `cmd.Cancel` it also holds `cmd.Wait` back by up to the wait, since `Wait` returns after `Cancel` does.
The fleet's last sweep (`server.go`'s `sweepFleet`) and the reaper (`reapRecord`, before the accept loop) kill groups one after another, so each group that stays `EPERM` (a `sudo cmd &` member) costs the whole 250 ms: the sweep falls inside `wake stop`'s
10 s release wait, whose own comment says a late report is still correct, and it would take about 40 such groups at once to pass it; 30 of them would hold a restarted daemon's reaper for 7.5 s. After the fix the line was logged in 0 of 24 runs of the same test (11 of 24 before).
Tests: `TestKillGroupIsGoneOnceTheZombiesInItAreReaped` and `TestKillGroupStillReportsAGroupThatStaysUnsignalable` (`killgroupzombie_unix_test.go`, BUG-113's two, moved from the UI; they skip where the OS signals zombies),
`TestEndGroupDoesNotReportAGroupOfOnlyZombiesThatAreReapedAMomentLater` (daemon), and BUG-113's `TestAGroupOfOnlyZombiesIsGoneOnceTheyAreReaped` kept in the UI to hold that the bang's kill is the one that waits; the three share one maker, `internal/testproc`. Mutation-checked red:
no wait, `EPERM` turned into "done", a wait of two seconds, and the bang calling a raw kill.

## BUG-123 — a process group an agent started after the grace's last listing was never ended

**Found 2026-12-29** while looking for what BUG-122's failed run left behind. **Cause, read in the code:** `endAfterGrace` lists the world once more for an agent that ignored the interrupt and the stop, then kills its group; a group the
agent starts between that listing and the kill is nobody's child once the agent is dead (its parent is launchd), so `worldOf` can never find it, and `retire`'s `sweepWorld` and the daemon's last `sweepFleet` signal only groups already noted.
A shell claude starts with a task event is noted when it starts; this is the one with none (a Bash `&`, a hook). **Shown deterministically before it was fixed:** the fake starts its shell only once a gate file exists, and the test opens it
from inside that listing through `listingHold`, after its snapshot, and waits until the shell exists before the daemon goes on to its kill: `wake stop` and `⌃Q` both ended with "pid N of what the agent started is still running", the failed run's
words, and no "started a process group of its own" line in the log. **That is the hole, not a proof that it caused that run**; the one failure's cause is unknown.
**Fixed:** the grace's end freezes each late agent's group (`core.FreezeGroup`, SIGSTOP) before the listing and then kills it as before (SIGKILL ends a stopped group); a stopped group starts nothing, so the listing is the last word.
**A frozen group nobody kills is worse than the leak, so every way out thaws** (`ThawGroup`, SIGCONT): the thaw is deferred and registered before the first signal, and it runs after a bounded wait for each ending (`killEndWait`), since the kill is core's, on its own goroutine, and a
thaw ahead of it would hand the agent back the window the freeze closed. The branches after the freeze, all in `shutdownstop.go`'s `endAfterGrace`: a refused or empty group (`frozenGroups.freeze`) froze nothing and records nothing; the listing failing
(`noteFleet`) logs and goes on to the kill; the kill (`endForShutdown` → `endProcess`, a context cancel that SIGKILLs the group) either lands, and the thaw finds the group gone, or the agent had ended on its own in the gap, so `cancel` has nothing to kill: `gone` closes as `retire` begins, the thaw comes next
and `retire` then sweeps the group (or, for a park, leaves it), so for that branch the members run again for the instants before that sweep, which is the window as it was before the freeze and not a frozen group; a kill that has not landed in 500 ms (one budget for every late agent) is thawed too, as the agent was before; a panic runs the deferred thaw. A quit and a park of one agent cannot disagree about the group: a park only closes stdin, a quit beats it (`agent.quitting`), and nothing else in the tree signals SIGSTOP or SIGCONT.
**A daemon that dies between the freeze and the thaw** (a window of the listing's 2 s bound and the kill, plus up to 500 ms): with a live leader the kernel hangs up the orphaned stopped group, as a daemon's death hangs up an agent anyway - measured with a stand-in parent, the stopped child was gone within 250 ms - and the roster is cleared last, so the next daemon's reaper (`reap.go`'s `probeAgent`) also finds a stopped leader and SIGKILLs it (read, not run).
**A group its leader had already left is never frozen** (`core.FreezeGroup` answers `os.ErrProcessDone` when `kill(pgid, 0)` fails): it is already orphaned, so the kernel's hang-up would not come, and the reaper needs a live leader and skips it, so a daemon dying then would have left it stopped for good (found by the adversarial review; the check is `TestFreezeGroupLeavesAGroupItsLeaderHasLeftAlone`). A leader that exits in the microseconds between that check and the SIGSTOP is the residual (`deferred.md`). `TestEveryFreezeIsPrecededByADeferredThaw` holds the shape: the thaw is deferred before the freeze, there is one thaw, a wait on the endings follows the kill, and nothing else in the tree freezes a group.
Tests: `TestAGroupStartedAfterTheGracesLastListingIsStillEnded` (both verbs; the stopped agent cannot act on the gate, so no shell starts and nothing is left), `TestNothingTheGraceFrozeIsStillStoppedWhenItsEndingIsDone` (state T read at the daemon's last sweep, the first look after `endAfterGrace`), and
the daemon's `TestThawLetsGoWhatFreezeStopped`, `TestThawReachesWhatIsLeftOfAFrozenGroupWhoseLeaderEnded`, `TestFreezeRecordsNothingForAGroupItsLeaderHasLeft` and `TestFreezeSaysWhyItRefusedAndRecordsNothing` (real processes: a thaw that did nothing passed every other behavioural test, since a killed process reads as a zombie, not stopped), and
core's `TestFreezeGroupStopsAGroupAndThawGroupLetsItGo`, `TestAFrozenGroupIsStillEndedByKillGroup`, `TestThawGroupReachesWhatIsLeftOfAGroupWhoseLeaderIsGone`, `TestFreezeGroupLeavesAGroupItsLeaderHasLeftAlone` and the refusals and the zombie group. Mutation-checked red: no freeze, the freeze after the listing, the thaw skipped (with and without the kill), an extra early thaw,
the wait removed, a thaw that does nothing, a freeze that records nothing, the leader check removed, a thaw that sends SIGSTOP and a freeze that keeps `EPERM`. With the kill skipped and the thaw kept the state-T test passes: the thaw alone keeps a frozen group from outliving the function, and the daemon's exit sweep would end it after that.
**Not reached, in `deferred.md`:** the other hard endings take no listing at all, and a child forked a few microseconds before the freeze that has not yet left the agent's group.

## BUG-124 — a drag over the `/mcp` sign-in page's link highlighted, and would have copied, main chat beside it

**Found 2026-12-30** by the owner, in a window split into main chat and an agent's pane with the sign-in page open (#341): a drag from the link's
first character to the end of its last wrapped row highlighted every row between them across the whole frame, main chat's text, the divider and the
sidebar included, and what the release copies is those cells. **Cause, read in the code:** a press that is chrome rather than a transcript or a
query-box row takes a screen selection (`screensel.go`), whose ends were clamped to the frame alone, and `marked.covers` gives a middle row the
columns 0 to the end of the line, which on a frame row is every pane. The link is `ansi.Hardwrap` into rows inside the page's box (`signInLines`),
and nothing told a copy those rows are one token, so what it copied had the box's walls and a break after every row. **Older than #341:** every
screen-selected surface (`/status`, `/usage`, `/prs`, `/workflows`, `/wake-help`, a card, a menu, the roster, the strip) had it; the sign-in page
is where a long wrapped line made it visible. **Fixed:** a screen selection records the surface its press landed in (`selection.within`, from
`App.screenSpan`: a pane's columns and its own rows in a stacked column, the roster or the workspaces sidebar, or the strip and notice rows under
the panes, each without the divider glyph beside it), the head is clamped into it (`rect.point`) and `marked.covers` cuts every row to its columns, so the highlight and the copy read the
same cells. Double- and triple-click read the stored surface instead of a lookup of their own (`screenBounds` is gone). A run of rows that is one
`scheme://` token cut at a box's wall - the first row alone and filling the box, each later row one space-free token at the same column, each but the
last filling it - copies as one line with the walls and pad dropped (`rejoinLinks`, `linkrows.go`); every other row copies as drawn. **Not changed:**
the transcript and query-box selections, the agent-row drag, the board. **Accepted:** a link that ends exactly at the wall, followed directly by a
space-free row at the same column, joins with it (decisions.md, 2026-12-30). Tests: `screenselpane_test.go` (the real sign-in page in a split
window: the highlight, the copy, a drag past the edge in every direction, the roster and the workspaces sidebar, the strip, a stacked column, double- and triple-click, a drag out of a roster header that is not a click, a window with no height), `linkrows_test.go` (prose,
a rule pair, a table and a link short of the wall copy exactly as drawn), pty `selectpanescreen_unix_test.go`.

## BUG-125 — a session rewound and then compacted lost every turn after the compaction on a reopen

**Found 2026-12-31** by release QA on the v0.1.25 candidate (and the same on v0.1.24): send two turns, `esc esc` to an earlier prompt and restore the
conversation, keep talking, `/compact`, send two more turns, `⌃Q⌃Q`, reopen. Main chat and the conversation stopped at the last turn before the
`/compact`, and the rewind picker offered only prompts from before it (choosing one was refused, `target not found`: QA's reading, not probed here).
A session that was compacted and never rewound read back fine. **Cause, read in the code:** claude 2.1.358 writes a compaction's `compact_boundary`
with a null `parentUuid` and the record it follows in `logicalParentUuid`. With a rewind marker, `core.ActiveBranch` starts at the marker's leaf and
walks forward through `children`, which was keyed on `parentUuid` alone, so nothing led to the boundary and the live leaf ended at the last record
before it; with no marker it walks back from the last record written, which reaches the boundary. `DecodeTranscriptNode` never read the field.
History, the room's reply and `RewindTargets` (its prompts and the tip a rewind declares) all read `activeBranchOf`, so all three lost the turns.
**Fixed:** the decoder reads `logicalParentUuid` into `TranscriptNode.LogicalParentUUID`, and a parentless node that names an earlier record is
registered as that record's child for the walk forward only; `parent` is untouched, so the walk back still stops at the boundary exactly as it does
with no rewind. A name that matches no earlier record changes nothing. **Not changed:** a compaction alone (and now a rewound one) reads back from its
boundary, so the turns before it were not drawn on a reopen (they are now, on the owner's word: `decisions.md`, 2027-01-01); the picker still lists the compaction's summary and its `Compacted` record (BUG-103's
deferral). **Not covered:** claude 2.1.278, .283 and .303 wrote a boundary naming a record written *after* it (50 of 971 boundaries in one machine's
transcripts, none since), which is not a link the walk can follow, so a session from those versions that was rewound and then compacted still loses what
follows; and a rewind directly followed by `/compact`, with no prompt between, is unprobed (which record claude names there is not recorded). Tests: `activebranchcompact_test.go` (the hand-built `rewind-then-compact.jsonl`, two compactions, a rewind after one, a rewind to the
first prompt, a name that matches nothing, the decoder), `internal/daemon/rewindcompact_test.go` (the conversation, the room's reply over the socket,
the picker's prompts and tip; a control for a compaction alone in core and in the daemon); each mutation-checked red (the link removed, the field
unread, the walk back made to cross the boundary, a record with a parent re-parented, a name taken that is not of an earlier record).
