# claude's session state frames, 2026-12-23

What `system/session_state_changed` does, probed on claude 2.1.357 in a headless session with Wake's own argv
(`--print`, stream-json both ways, `--permission-prompt-tool stdio`, the five visibility flags), default permission
mode, Sonnet 5.5 at low effort, a `/tmp` project, the operator's login. Behaviour only: no raw frame is quoted
here (an `init` is an environment dump); the recordings are `testdata/stream/session-state-*.jsonl` (the `init`,
`rate_limit_event` and `stream_event` frames dropped, nothing else changed; the scrubber found nothing to do).
Probed and not recorded: the control requests and local commands below, and the interrupt in a subagent's tail.

## The frame

`{type: "system", subtype: "session_state_changed", state, uuid, session_id, written_at}`. Sent only when
`CLAUDE_CODE_EMIT_SESSION_STATE_EVENTS` is set (a run without it sent none). `initialize`'s reply carries a
`session_state` field with or without it (`idle` at start; `initialize.jsonl`). The frame is sent on a turn that
fails before a model is reached (a signed-out claude: `running`, then `idle`).

## The three states, and where they sit

- `running`: the first frame of a turn, before `command_lifecycle` `queued` and `started` and before `init`. With a
  SessionStart hook configured the hook frames come first, about 90 ms earlier.
- `idle`: the last frame, after the `result` and the final `command_lifecycle`. A turn interrupted, denied or failed
  ends the same way.
- `requires_action`: written just before the ask's `control_request`, the two arriving within the same millisecond
  (the probe's own clock; the recordings hold the order, and only the state frames carry a time). After the answer
  (allow or deny) `running` follows at once; after an interrupt that withdraws the ask: `control_cancel_request`, the
  interrupt's receipt, `running`, the turn's `result` and `idle`, inside 4 ms.
  `AskUserQuestion` is the same. A subagent's own ask is too, and arrives after the parent's `result`.
- Parallel tool calls in one message ask one at a time: `requires_action` → `running` → `requires_action`, never two
  asks outstanding.

## What the stream alone does not say

- **A background shell past the turn's end:** `idle` comes at the `result` with the shell still alive. When the shell
  ends claude starts a turn of its own: `task_notification`, then `running` about 5 ms later, with **no
  `command_lifecycle` at all** and nothing Wake wrote; its `result` and `idle` close it.
  `CLAUDE_CODE_BG_TASKS_REPORT_RUNNING=1` changed nothing in this run.
- **A background subagent past the turn's end:** no `idle` at the `result`. The state stays `running` (or
  `requires_action` while the subagent asks) until the turn the subagent's ending wakes is over: about 14 s from the
  first `result` to `idle` in the recording.
- **A command queued behind a running turn** (`/model` sent mid-tool; `/context` the same): `running` through the turn's `result` and the
  command's own `result`, one `idle` at the very end (`session-state-queued.jsonl`).
- **`/clear`:** `running` carries the old session id; after `conversation_reset` the `idle` carries the new one.
- A wedged claude emits nothing, so the last word stands: there is no `silent`, and Wake's timer stays Wake's.

## Control requests and local commands (a scratch fleet, no login, no model turn)

- **No state frame for a control request:** `initialize`, `mcp_status`, `set_permission_mode` (the mode changes, a
  `status` frame follows) and an `interrupt` while idle each got their `control_response` and nothing else.
- **A local command is a turn:** `/model`, `/rename` and `/effort` each sent `running`, the reply (a `<synthetic>`
  assistant frame, `init`, a replayed user line), a `result` with `num_turns: 0` and `idle`. Wake's probes are exactly
  these, which is why a `running` that arrives while one is in flight is no turn of the agent's (decisions.md).

## An interrupt during a subagent's tail

The interrupt's receipt, then the subagent and its shell both ended `stopped` (`task_notification`), the interrupt
marker as a user line, and `idle` 50 ms later with **no `result`**. Claude Code's `-p` session ends the background work
an interrupt reaches; a Wake `esc` sends one whatever the agent's state.

## A loop, and a compaction (probed, not recorded)

- **Between a loop's wakeups claude is `idle`**, self-paced (`ScheduleWakeup`) and fixed (`CronCreate`, `/loop 1m`) alike: `idle`
  at the turn's end, then `running` for each fired turn with its own `result` and `idle`. Wake's loop line (idle plus a live
  loop) is unaffected, and each fired turn is a self-started turn that now reads working.
- **A `/compact`** is `running` through the compaction (`status` compacting, `compact_boundary`), then a `result` with
  `num_turns: 0` and `idle`.

## Also probed, not recorded

Two asks in one message (one at a time, above), a SessionStart hook's frames ahead of `running`, a signed-out claude
(`running`, the failure as a `result`, `idle`), and `CLAUDE_CODE_BG_TASKS_REPORT_RUNNING=1` (no effect on a background shell).

## Not observed

An API retry, a usage limit, a plan-mode ask, a `/clear` mid-turn, a stop mid-turn, a
`rewind_conversation` or `rewind_files` request, `mcp_reconnect` and `mcp_toggle` (no connector to run them against).
