# Workflow findings — what a headless `Workflow` run puts on the wire

Recorded 2026-09-23 against **2.1.281**, with Wake's own argv (every visibility flag, `--permission-prompt-tool
stdio`, `--permission-mode auto`). Five sessions, one fixture each:

| Fixture | What it is |
|---|---|
| `testdata/stream/workflow-run.jsonl` | A 2-phase, 3-agent workflow (`count-lines`) that completes |
| `testdata/stream/workflow-failed.jsonl` | 3 phases, a 6-wide parallel phase, then a deliberate `throw` — ends `failed` |
| `testdata/stream/workflow-slash.jsonl` | `/workflows`, `/workflow-launch-exec` (bare and with an argument), `/__remote-workflow` |
| `testdata/stream/workflow-saved-command.jsonl` | a saved `.claude/workflows/slow-probe.js` run as `/slow-probe`, then `pause_task` and `stop_task` control requests (both after the run ended) |
| `testdata/stream/workflow-stop.jsonl` | A saved 12-agent sequential workflow stopped mid-run: `stop_task` at one agent's `agentId`, then at the run's `task_id` |
| `testdata/transcript/workflow-agent.jsonl` | One workflow agent's on-disk transcript, **trimmed to its `user`/`assistant` lines** |
| `testdata/stream/workflow-agent-error.jsonl` | Recorded 2026-09-24 against **2.1.282**: a 1-phase, 3-agent workflow (`two-fail`) in which two agents fail and are caught — one on a model that does not exist, one refused for an unusable schema — and one succeeds |
| `testdata/workflow/run-agent-error.json` | That run's own `workflows/wf_<runId>.json` record on disk, scrubbed |
| `testdata/stream/workflow-relaunch.jsonl` | Recorded 2026-12-22 against **2.1.356** (section 8): a 4-agent sequential workflow stopped after two agents, then a message asking the agent to relaunch it, which runs to its end |
| `testdata/workflow/run-stopped.json` | A stopped run's record (`status:"killed"`), from a second take of the same script |
| `testdata/workflow/run-relaunched.json` | The stream's own run's record after its relaunch: the stopped one's file, overwritten |

## Provenance caveats

- **Every init frame's `mcp_servers` is emptied and its `mcp__…` tools removed**, and the saved-command
  recording's opening `/deep-research` turn is cut: under the real `HOME` they named the recording
  machine's own MCP servers, which the scrubber does not strip. Nothing workflow-related was in them.
- **Recorded under the real `HOME`, then scrubbed**, for the partial-messages note's reason (credentials live
  in the keychain). Every `hook_*` frame was then **deleted** from all three stream fixtures: under the real
  `HOME` they carried the operator's own SessionStart hook output, and none of them bears on workflows.
- **The agent was told to call `Workflow` with a given script and not to load a skill.** A first recording
  let it load the bundled workflow-authoring skill, whose full text then arrived as a user frame; that
  recording was discarded rather than scrubbed.
- The agent transcript's other lines (attachments, including a `prompt_snapshot` of the sub-agent's prompt)
  were dropped, so the file is a minimal shape sample, not a byte-for-byte recording.

## 1. A workflow is a dispatch — `task_type: "local_workflow"`

It reuses the five `task_*` subtypes `core.taskUpdate` already decodes. `task_started` carries
`task_type:"local_workflow"`, a `w`-prefixed nine-character `task_id`, `tool_use_id` (the `Workflow` call),
`description` (the script's `meta.description`), **`workflow_name`** (`meta.name`) and the script as `prompt`.
No `subagent_type`. Today it resolves to `core.TaskKindUnknown`, `ui.Task.Openable` is false, and `Fleet.RunningTasks` drops it — so the
sidebar shows nothing while a workflow runs.

## 2. `task_progress` carries `workflow_progress`, a full snapshot

Beside the usual `description` (`"<phase>: <agent label>"`), `usage` and `last_tool_name` (the agent label, not
a tool), some progress frames carry `workflow_progress`: an array of `workflow_phase` entries
(`index`, `title`) followed by `workflow_agent` entries. **Every one is a full snapshot** — all phases and every
agent started so far (10 of 18 progress frames in the failed run; the list grows 6 → 7 as the reducer starts,
and every earlier agent is repeated). A frame without the key changes nothing structural.

A `workflow_agent` entry: `index`, `label`, `phaseIndex`, `phaseTitle`, `agentId` (seventeen characters, the
subagent id), `model`, `state`, `attempt`, `queuedAt`/`startedAt`/`lastProgressAt` (epoch ms), `tokens`,
`toolCalls`, `durationMs`, `lastToolName`, `promptPreview`, `resultPreview`.

`state` is recorded as **`start`**, **`progress`** (mid-tool, `workflow-run.jsonl`/`workflow-saved-command.jsonl`),
**`done`** and **`error`** — never `failed` (`workflow-agent-error.jsonl`). An errored entry adds an **`error`**
field: the reason in one line (`There's an issue with the selected model (…)`). An agent refused **before it
started** — `agent({schema})` with a schema no output can satisfy — is still an entry, `state:"error"`, but with
**no `agentId`**, `startedAt`, `attempt`, `tokens` or `durationMs`: there is no transcript to read for it. The
run itself still ends `completed` when the script catches both failures. A queued agent and a retried one
(`attempt` > 1) are unrecorded.

The run's own record is written to `<session>/workflows/wf_<runId>.json` once it ends (`run-agent-error.json`).
Its `workflowProgress` holds the same entries as the stream's `workflow_progress`, the same `state` and `error`
words included, beside the run's `taskId`, `workflowName`, `summary`, `status`, `startTime`, `durationMs`,
`totalTokens` and `script`.

## 3. Nothing a workflow agent says reaches stdout

No frame carries a `parent_tool_use_id` in either run — `--forward-subagent-text` does not forward a workflow
agent's speech. What each agent did is on disk, at
`~/.claude/projects/<slug>/<session>/subagents/workflows/<runId>/agent-<agentId>.jsonl` (with a `.meta.json`
beside it and a `journal.jsonl` for the run), and `agentId` is in the snapshot. The run id (`wf_…`) is on no
system frame: it appears only in the `Workflow` tool result's text, which also names the transcript directory
and script path. The agent transcript's lines are ordinary `user`/`assistant` lines with `isSidechain:true`.

## 4. Endings

Success: `task_updated {patch:{status:"completed", end_time}}` then `task_notification {status:"completed",
summary, usage, output_file}`. Failure: the patch adds **`error`** (a message plus a JS stack) and the
notification's `status` is `"failed"`, its `summary` beginning `Dynamic workflow "<description>" failed:`.
The notification then starts a **new turn** (the second `result` in each fixture) on which the parent
reports the outcome. `background_tasks_changed` brackets the run with the live set.

## 5. Launching one: a saved workflow is a slash command

The four internal slash probes are no-op receipts (`num_turns:0`, `$0`): `/workflows` "isn't available in this
environment"; `workflow-launch-exec` is an internal hand-off with nothing pending; `__remote-workflow` runs only
in a remote session. But a **saved** workflow — a script in `.claude/workflows/<name>.js` (or
`~/.claude/workflows/`) — is advertised in headless `init.slash_commands` under its name, and sending `/<name>`
makes the agent call `Workflow` with it (`workflow-saved-command.jsonl`). The bundled `/deep-research` is
advertised too (it asked for a topic when sent bare, and spent a model turn doing it). Nothing in
`slash_commands` marks which entries are workflows. Otherwise, a workflow starts when a prompt asks for one.

## 6. Controlling one: stop exists, pause does not

- **`control_request {subtype:"stop_task", task_id:<workflow task id>}`** — the wire form of the Agent SDK's
  documented `stopTask(taskId)` — stops the run: `task_updated {patch:{status:"killed"}}`, then
  `task_notification {status:"stopped"}`, then a `success` receipt (`workflow-stop.jsonl`).
- The same request at a **workflow agent's `agentId`** is answered `success` and **does nothing** — that agent
  finished normally. Success is not a verdict, as for every other receipt here.
- **`pause_task`** is refused: `subtype:"error"`, `"Unsupported control request subtype: pause_task"`. The
  SDK documents no pause, resume or restart. (2.1.355's scan found `resume_task` and `resume_workflow` refused
  the same way; a stopped or failed run is relaunched by a message instead, section 8.)

## 7. Claude Code's own `/workflows` view, as behaviour

Observed by driving an interactive session in a pty, and per the public workflows docs (not the binary). A
header (name, description, `N/M agents · elapsed · state`); a **Phases** column (`✔ Count 2/2`, a number while
a phase is unfinished) beside the selected phase's agents (`✔ label  model · tokens  duration`, `⏺` while
running); `↵`/`→` drills into an agent, whose detail shows status and model, tokens · tool calls · duration,
**Prompt**, **Activity** (its tool calls) and **Outcome**, and `↵` there expands Activity to each call's input
and result. `esc`/`←` backs out a level. Keys: `f` filter agents by status, `j`/`k` scroll the detail, `p`
pause/resume, `x` stop (an agent, or the run when focus is on it), `r` restart a running agent, `s` save the
script as `/<name>` (project or user scope). Of those, headless reaches **stop on the whole run** (§6) and,
as a message to the agent, the resume half of `p` for a run that has ended (§8); save is a file write with no
control request.

## 8. Relaunching a stopped or failed run: a message, not a request

Recorded 2026-12-22 against **2.1.356** with Wake's own argv, a real HOME, Sonnet 5.5 at low effort and a scratch
`/tmp` project (`testdata/stream/workflow-relaunch.jsonl`). The claim that headless has no resume request
(`pause_task`, `resume_task` and `resume_workflow` all answer "Unsupported control request subtype") is the 2.1.355
scan's, probed there and not re-run; `stop_task` was, and works. The route claude documents is the `Workflow`
tool's `resumeFromRunId` input, which only the model can call, so the one way to resume is to ask it to.

- **Three ids, one of them on no frame.** `task_id` (`w`-prefixed, nine characters) is the run's task. The task
  frames also carry a `run_id` (`0mxz4heb2-b568e620`'s shape) from 2.1.356 - **not** what `resumeFromRunId` takes.
  The run id it takes is `wf_` and twelve characters: it is in the `Workflow` tool's result text, in the run's
  directory names, and in `runId` on the run's own record, which claude writes as the run ends or is stopped
  (`run-stopped.json`). Wake reads it off the record (`core.WorkflowRun.RunID`).
- **The message.** `Relaunch workflow run wf_X: call the Workflow tool with the same script and resumeFromRunId set
  to "wf_X".` Given that, claude called `Workflow` with the inline script and `resumeFromRunId` on the first try.
  Only a **stopped** run was recorded live; a failed one is relaunched the same way by claude's docs, which say a
  stopped or failed run resumes and that claude refuses to resume one until its agents have exited.
- **What the stream says.** The relaunch is a **new task**: a new `task_started` (new `w…` id, same
  `workflow_name`) under the **same `wf_` run id**; the stopped task's row stays as it ended. The new task's first
  snapshot already shows the agents that finished before the stop as `done`, with the **same `agentId`s** and no
  `tokens` or `durationMs` (replayed, not run); the agent that was mid-run at the stop - told `error` in the
  stop's own notification - runs again under a new id, and the rest run. The record is **one file per run id**: the
  relaunch overwrites it, so its `taskId` is the latest task's (`run-relaunched.json`) and the stopped task's
  record is gone from disk.
- **A stop starts no turn of its own** here: with stdin open, the stopped run's `task-notification` waited and was
  delivered inside the relaunch turn, so there was one `result` for both.
- **Same session only** (claude's docs). A `/clear` starts a new session id, so the run's record stays in the old
  conversation's directory (inferred, not probed): Wake offers `p` only for a record it reads from the current one.
- **Provenance.** A real HOME (a model turn needs the login), then `scripts/scrub-fixtures.py`, then by hand: the
  partial `stream_event` frames and the `rate_limit_event` (the account's usage) are dropped, each result's
  `credential_expires_at` is deleted, and each `init`'s `mcp__` tool names are removed; its `slash_commands` were cut
  to the allowlist's before the scrubber ran. The
  scrubber deleted its plugin, agent and skill lists. Its account, organisation and email fields do not exist in
  the frame, and nothing names the operator's projects (the script is four `Reply with only the number N` agents).
