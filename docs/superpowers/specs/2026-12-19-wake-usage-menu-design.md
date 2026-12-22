# Wake's own `/usage`: design

2026-12-19. Status: **approved by the owner and built** (`feat/wake-usage-menu`). Where the build differs from the
mockups: the reading's age is the clock time it was read (`read 4:09pm`), since an idle screen is not redrawn and an
"ago" would go stale; the key line adds `⇞⇟`; safe mode alone loads no MCP server, so `--strict-mcp-config` is not passed;
the reply's structured `usage_report` is read rather than its English; a resumed fork's inheritance is read from claude's
`derived-from` record; narrow panes drop columns and put a reset on its own line.

## Intent

`/usage` passes through to the agent and draws claude's English as plain lines. Wake takes the word over
(owner, 2026-12-19) and draws a read-only menu over the composer: the account's five-hour and weekly windows,
a sortable table of live agents, and tokens by model. Nothing is written to any agent.

## Mockup: 100 columns (sidebar shown, pane 74 cells)

Figures are made up.

```
 ╭─ Usage ────────────────────────────────────────────────────────────────╮│╭ all ────────────────╮
 │ Session    █████████████░░░░░░░░░░░░░░░░░░░░░░░░░  34%  resets 4:09pm  │││ ◆ manager           │
 │ Week       ████████████░░░░░░░░░░░░░░░░░░░░░░░░░░  32%  resets Mon 3pm │││ ● orin              │
 │ Week·Fable ░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░   1%  resets Mon 3pm │││ ○ rhea              │
 │ from claude's /usage · 4s ago                                          │││ ○ juno              │
 │                                                                        │││ ○ tern              │
 │ agent                              model        turns tokens▾ ctx left │││ ○ wren              │
 │ orin                               Opus 5.5        41   12.4m      38% │││ ○ lark              │
 │ manager                            Opus 5.5        17    6.1m      61% ││╰─────────────────────╯
 │ rhea                               Sonnet 5.5      26    4.8m      52% ││
 │ juno                               Sonnet 5.5      19    3.9m      74% ││
 │ tern                               Sonnet 5.5      12    2.2m      81% ││
 │ wren                               Haiku 5.5        9    640k      88% ││
 │ lark                               Sonnet 5.5       —       —        — ││
 │ fleet · 7 agents (1 not counted)                  124   30.0m          ││
 │                                                                        ││
 │ by model            input     output   cache wr   cache rd      total  ││
 │ Opus 5.5              58k       212k       1.4m      16.8m      18.5m  ││
 │ Sonnet 5.5            31k       164k       980k       9.7m      10.9m  ││
 │ Haiku 5.5              9k        22k       110k       499k       640k  ││
 │                                                                        ││
 │ tokens: claude's totals per conversation, as of each agent's last      ││
 │ finished turn (— means none yet) · turns: since Wake started           ││
 ╰─ ↑↓ scroll · s sorts: tokens · any other key closes ───────────────────╯│
 ╭────────────────────────────────────────────────────────────────────────╮│───────────────────────
 │ >                                                                      ││███████░░░░░░░░░░░  34%
 ╰────────────────────────────────────────────────────────────────────────╯│session · ↻ 4:09pm
```

## Mockup: 80 columns (sidebar hidden, pane 78 cells)

```
 ╭─ Usage ────────────────────────────────────────────────────────────────────╮
 │ Session    ██████████████░░░░░░░░░░░░░░░░░░░░░░░░░░░░  34%  resets 4:09pm  │
 │ Week       █████████████░░░░░░░░░░░░░░░░░░░░░░░░░░░░░  32%  resets Mon 3pm │
 │ Week·Fable ░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░░   1%  resets Mon 3pm │
 │ from claude's /usage · 4s ago                                              │
 │                                                                            │
 │ agent                                  model        turns tokens▾ ctx left │
 │ orin                                   Opus 5.5        41   12.4m      38% │
 │ manager                                Opus 5.5        17    6.1m      61% │
 │ rhea                                   Sonnet 5.5      26    4.8m      52% │
 │ juno                                   Sonnet 5.5      19    3.9m      74% │
 │ tern                                   Sonnet 5.5      12    2.2m      81% │
 │ wren                                   Haiku 5.5        9    640k      88% │
 │ lark                                   Sonnet 5.5       —       —        — │
 │ fleet · 7 agents (1 not counted)                      124   30.0m          │
 │                                                                            │
 │ by model             input      output    cache wr    cache rd       total │
 │ Opus 5.5               58k        212k        1.4m       16.8m       18.5m │
 │ Sonnet 5.5             31k        164k        980k        9.7m       10.9m │
 │ Haiku 5.5               9k         22k        110k        499k        640k │
 │                                                                            │
 │ tokens: claude's totals per conversation, as of each agent's last finished │
 │ turn (— means none yet) · turns: since Wake started                        │
 ╰─ ↑↓ scroll · s sorts: tokens · any other key closes ───────────────────────╯
 ╭────────────────────────────────────────────────────────────────────────────╮
 │ >                                                                          │
 ╰────────────────────────────────────────────────────────────────────────────╯
```

A narrow split pane drops `turns`, then `model`; the bars shrink. The weekly row while asking, and when it fails:

```
Week       checking…
Week       ████████████░░░░░░░░  32%  resets Mon 3pm · 4m old · checking…
Week       — claude did not answer · last read 32%, 4m ago
Week       — no plan limits for this login (API key, or signed out)
```

## Keys and aim

`↑↓` scroll · `s` cycles the sort (tokens, context left, turns, name) · any other key, esc included, closes
and is swallowed, as `/status` does · `⌃C` closes and parks. Opens in main chat, a team chat and a DM.
`/usage @who` (or `@who /usage`) highlights and scrolls to that agent's row and lists its models under it, in claude's
own words (`<model>: N input, N output, N cache read, N cache write`, no total, no dollar figure; 2026-12-22); in a DM a
bare `/usage` does the same for its own agent. A parked agent is not in the table, and `@who` says so. A team target is refused. `/cost` still goes to the agent.

## Where each number comes from

| Figure | Source |
|---|---|
| Session %, reset | `rate_limit_event`'s `five_hour`, held by `daemon/usage.go` (the roster bar's book); the one-shot's reading goes into the same book |
| Week %, reset | `rate_limit_event`'s `seven_day` when carried; the one-shot's `Current week (all models)` |
| Per-model week row | the one-shot only (`Current week (Fable)`); the event keys these by an opaque id |
| Agent, model | the window's fleet (confirmed model, else observed), without `(1M context)` |
| Context left | `ContextTokens` / `ContextWindow`, the status bar's figure |
| Turns | the daemon counts results with `num_turns > 0` |
| Tokens, by-model | each result's `modelUsage`: input + output + cache write + cache read |

**`seven_day`.** Live on 2.1.352 and 2.1.353 it arrived beside `five_hour`, matching `/usage`. The corpus
says it is not dependable: 2.1.282, 2.1.302 and 2.1.310 sent `five_hour` alone, and 2.1.322 under a weekly
warning sent `seven_day` alone. So the event is used when it carries the window, and the one-shot is what
guarantees it. `sessionUsage` (`core/account.go`) must read each window on its own.

**`modelUsage`** (verified on 2.1.353): cumulative per conversation, emptied by `/clear`, **restored by
`--resume`**, inherited by a fork, present on local-command results too. It includes subagents' work, which
`result.usage` does not (`subagent-nested.jsonl`: 2,123 output tokens against 320).

## The one-shot

```
claude --print --input-format stream-json --output-format stream-json --verbose
       --safe-mode --tools "" --no-session-persistence
       --name wake-usage --settings '{"crossSessionInbound":"refuse"}'
```

One `/usage` line on stdin, then EOF. Run in the socket's directory with an agent's environment: it keeps the
credential, unlike the `/list-agents` one-shot, and cannot be `--bare`, which never reads the login.

- **Cost:** `$0`, `num_turns: 0`; 5.5 to 10 s; about 12 KB of stdout.
- **Hooks:** `--safe-mode` gave 0 hook frames against 4 in a plain run, and drops plugins, MCP and CLAUDE.md.
  Admin-managed hooks still run.
- **Traces:** no transcript and no leftover session record. **While it runs it is in the session registry**
  (under a directory-derived name, then `wake-usage`). Wake's peer listing drops it by name and directory;
  another claude's `/list-agents` could show it for those seconds.
- **When:** only when `/usage` opens, never on a timer; one run at a time, every asker answered by it; only if
  some agent advertises `usage`; 30 s bound; 1 MiB output cap; a run that takes a model turn turns it off.
- **Reply:** parsed in `localreply.go` (airlock), resets through `account.go`'s reset clause. The "What's
  contributing" section is dropped, never stored or shown.
- **Failure:** no claude, non-zero exit, timeout or unreadable text keeps the last reading with its age and
  says so. An API-key or signed-out login answers with cost stats and no `Current session` line.

## Where the totals live

**The daemon, in memory. Nothing new is stored.** It keeps the latest `modelUsage` per conversation id (latest
replaces; `/clear` starts a new id) and an agent's total is the sum, kept across park and wake. A fork
subtracts what it inherited, read once from the source transcript's `cost-state` record.

No `rpc.SessionStatus` field: a new `FrameUsage` / `FrameUsageReply` answers the asking window only, as `/mcp`
does, so reports do not grow and the three reflective guards are not touched. A daemon on an older build is
named ("restart the fleet") rather than left at `checking…`.

**Limits.** Turns restart with the daemon. Pre-`/clear` tokens are lost when the daemon restarts. A woken agent
shows `—` until its first turn. A session resumed in place counts its history from before Wake. Parked and
stopped agents are not listed or totalled.

## Approaches considered

1. **Daemon totals from `modelUsage`, plan from the event plus a one-shot (chosen).** Free, live, no polling.
2. **Totals read from transcripts on open.** Claude writes `cost-state` only at exit or `/clear` (a running
   2.1.353 transcript holds none), so a running agent cannot be answered; summing per message means reading
   every transcript on each open.
3. **Show claude's `/usage` text restyled.** No per-agent table and no fleet totals.

## For the owner

1. Tokens: claude's own total per conversation (proposed), or only what was used since Wake started?
2. Should the `/usage` reading also refresh the roster's session bar, filling it in a fresh fleet (proposed)?
3. Keep the per-model week row (proposed)?
