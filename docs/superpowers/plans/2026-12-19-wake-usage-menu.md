# Wake's own `/usage` Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:executing-plans (native, inline), then two fresh reviewers.

**Goal:** `/usage` draws a read-only menu: the account's five-hour and weekly windows, a sortable table of live agents, tokens by model.

**Architecture:** the daemon folds each result's `modelUsage` in memory, holds both plan windows in one book fed by `rate_limit_event` and by a free `claude` one-shot, and answers a new `FrameUsage` to the asking window. The UI draws it over the composer like `/status`.

**Tech Stack:** Go, bubbletea, lipgloss.

**Spec:** `docs/superpowers/specs/2026-12-19-wake-usage-menu-design.md` (approved 2026-12-19).

## Global Constraints

- Claude's JSON and its reply text only in the airlock: `account.go`, `localreply.go`.
- `protocol.go` and `vocabulary.go` keep their 798 lines (a guard reads CLAUDE.md, which is not edited here). No file over 800. `slash.go` is at 797: move `AdoptUsage` to `adopt.go` first.
- Nothing new on disk. No `rpc.SessionStatus` field. No timer.
- One-shot: `--print --safe-mode --strict-mcp-config --tools "" --no-session-persistence --name wake-usage --settings '{"crossSessionInbound":"refuse"}'` plus stream-json in/out and `--verbose`; agent environment (credential kept); run in the socket's directory; 30 s; 1 MiB; off for good once a run takes a model turn; only when `/usage` opens.
- Tokens = claude's total for the conversation; a fork subtracts what it inherited.
- The one-shot's reading also refreshes the roster bar.
- No Claude attribution; no home paths in fixtures (`scripts/scrub-fixtures.py`).

## Review Focus

1. A login with no plan (API key, signed out): the menu says so and shows the agents' table anyway.
2. An agent parked, woken, `/clear`ed or forked: its total is neither zeroed nor counted twice.
3. A pane too short or too narrow for the table (split pane, 80 columns): nothing overflows the frame; `↑↓` reaches every row.
4. The one-shot hung, missing, or answering an unknown shape: `checking…` ends with words, the last reading stays.
5. A key typed while the menu is open must not reach the draft, and a card in the pane must still be answerable.

## Tasks

Each: failing test, run it, implement, run it, mutate the change to see the test go red, commit.

### 1. core: per-model tokens off a result, and off a transcript's `cost-state`
- Files: `internal/core/facts.go`, `account.go`, `protocol.go` (net 0 lines), `wire.go` (`wireModel` moves out), `airlock_test.go` (police `modelUsage`, `cost-state`); test `internal/core/spend_test.go`.
- Produces: `type ModelSpend struct{Model string; Input, Output, CacheWrite, CacheRead int}`; `SessionFacts.Spend []ModelSpend` (sorted by model); `DecodeCostState(line []byte) ([]ModelSpend, bool)`.

### 2. core: the weekly window on `rate_limit_event`
- Files: `event.go` (`Event.WeekUsage *SessionUsage`), `account.go`, `protocol.go` (same line); test `account_usage_test.go`.
- `seven_day` alone still yields a weekly reading; verdict only when `rateLimitType` names that window.

### 3. core: parse claude's `/usage` reply; the one-shot's argv and command
- Files: `usage.go` (types), `localreply.go`, `argv.go`, `process.go`; fixture `testdata/stream/usage.jsonl`, `usage-nologin.jsonl`; scrubber cuts the "What's contributing" section.
- Produces: `PlanFromReply(text string, now time.Time) (PlanReading, PlanOutcome)`; `PlanReading{Session, Week *PlanWindow; Models []ModelWeek}`; `UsageCommand(ctx, dir) *exec.Cmd`; `UsageOneShotName = "wake-usage"`.

### 4. rpc: the frames
- Files: `rpc/usage.go`, `rpc/wire.go` (`Frame.Usage *UsageReport`).
- `FrameUsage`, `FrameUsageReply`; `UsageReport{Agents []AgentUsage; Plan PlanReport}`; `AgentUsage{SessionID string; Turns int; Spend []core.ModelSpend}`; `PlanReport{Session, Week *SessionUsage; Models []ModelWeek; ReadAt time.Time; Checking bool; Problem string}`.

### 5. daemon: the spend book
- Files: `daemon/spend.go`, `fanout.go`, `spawn.go` (fork baseline, wake's re-file); test `spend_test.go`.
- `note(agentID, ev)`, `move(from, to)`, `inherit(conversation, spend)`, `report(agentIDs) []rpc.AgentUsage`.

### 6. daemon: two windows in one book, the one-shot, the frame
- Files: `daemon/usage.go`, `usageask.go`, `peers.go` (shared one-shot runner; drop `wake-usage` and the socket's directory from listings), `server.go`; test `usageask_test.go`.
- Reply at once with what is held, again when the run ends; a changed session reading pushes status.

### 7. ui: claim `/usage`, help, the view
- Files: `slash.go`, `slashhelp.go`, `adopt.go`, `usagemenu.go`, `usagedraw.go`, `usagebar.go` (shared bar), `keys.go`, `panes.go`, `app.go`, `helpcontent.go`, `statusbar.go` (model names, context percent); guard tables in `slashguard_test.go`, `helpguard_test.go`.

### 8. screen tests, docs
- `cmd/wake/usagescreen_unix_test.go` at 80 and 100 columns; `docs/notes/decisions.md`; `docs/notes/deferred.md` (the weekly-window gap is closed).
