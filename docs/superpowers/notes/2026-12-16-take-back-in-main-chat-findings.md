# Taking a message back, on claude 2.1.347, and in main chat

Recorded 2026-12-16 against **Claude Code 2.1.347**, model sonnet (`claude-sonnet-5-5`, effort low), with Wake's own
argv, driven through real Wake on a scratch socket in a `/tmp` project. A logging shim in front of `claude` kept every
line each direction with its time. A v0.1.20 pre-release live test reported that a message taken back with `↑`
returned to the draft and the agent still ran it. This note says it was not claude.

## Provenance caveats

- **Recorded under the real `HOME`** with `--safe-mode`, as `2026-10-02-mid-turn-delivery-findings.md` was (credentials
  live in the keychain), then `scripts/scrub-fixtures.py`. Two of the recorder's own commands (`claude-approvals`,
  `eval-builder`, which a sterile HOME with no login does not advertise) were neutralised into placeholders on the
  allowlist's `neutral` list, as any operator command is. A signed-in 2.1.347 also answers `initialize` with an `account` naming the
  person, the organization and the plan, and with the organization its stored login belongs to at the top level, which the
  scrubber did not know: it now keeps only `tokenSource` and `apiProvider` of the `account` (`REPLY_ACCOUNT_KEEP`),
  deletes `stored_login_organization_uuid` (`REPLY_DEAD_KEYS`, with its twin `replyEnvironmentKeys`), and
  `TestNoRecordedInitializeReplyNamesAnAccount` holds the corpus to the first.
- `midturn-recall-now-2-1-347.jsonl` is the whole stdout of one agent's process, byte for byte after the scrub. Its stdin
  fixture is not the whole stdin: the two stamped user lines, the cancel and the send-now, with the handshake and the
  daemon's own probes left out.
- Two shorter probes (a cancel 50 ms after the send, and one after the line had started) were read off a raw driver
  that kept parsed lines, so they are **not committed**; what they showed is stated here and nothing depends on them.

## 1. The cancel works on 2.1.347, as on 2.1.288

`midturn-recall-now-2-1-347.jsonl`: a line written behind a running Bash is acknowledged `queued` at the instant it is
written (`:24`), then the `cancel_async_message` is answered by the lifecycle `cancelled` (`:25`) and the receipt
(`:26`), in that order, as `midturn-cancel.jsonl:32-33` recorded. The cancelled uuid never starts. The send-now that
replaces it is a new uuid with `priority:"now"` (`:27`), moves the Bash to the background and starts (`:32`) inside the same
turn, and the turn's result names the first message and the replacement, not the cancelled one (`:97`). The agent said
the word once.

**One change:** the success receipt now carries `message_uuid` beside `cancelled:true`. Wake reads the bool and ignores
the rest, so nothing needed a change; `message_uuid` left the vocabulary's "unrecorded" excuses because the corpus now carries it.

The two probes not committed: **a cancel 50 ms after the send** was still `queued`, then `cancelled`, receipt `true`, the
line never ran. **A cancel sent after the line had started** was answered `cancelled:false` with no `message_uuid` and
no lifecycle, and the line had been delivered, as `midturn-cancel-late.jsonl` recorded. Further uncommitted probes
found that version-8 uuids (Wake's room sends; the committed fixture's lines are version 4, a conversation's) and the
`initialize` handshake change nothing about the cancel.

## 2. What the pre-release test saw was main chat, which never sent a cancel

Main chat holds the keys as `""` (a team chat as `team:<name>`). `keys.go` asked claude for the queue only for a
conversation, so `↑` in main chat fell through to the prompt history, which draws the last prompt back as a draft: at
once, with no notice, looking exactly like a take-back, while the original line stayed queued at claude and ran. With
main chat's keys and the agent's conversation drawn side by side, the agent's pin (`⧗ …`) was still there after `↑`,
and the shim's log of the agent's stdin held no `cancel_async_message`. The transcript of that session read the same:
the line's `enqueue` is stamped with the send time; only its place in the file follows the tool boundary.

`⌃]` with nothing typed returned at once for the same reason. `⌃]` with a draft already worked from main chat
(`hurry`, per target): the cancel, then one `now` carrying the old line and the draft, each said once.

Neither guard was ever a regression: `a.focus != ""` guarded `↑`, and `a.focus == ""` guarded `⌃]`'s empty draft, in the
commit that added both (`8e5cb8b6`, 2026-10-02); the team-chat commit (`9e1c2044`, 2026-12-13) widened them to `inRoom()`.

## What Wake does with this

`↑` in a group chat asks claude for every line typed in that chat that its agent has not read, and
`internal/ui/recallchat.go` returns the words to that chat's box; `⌃]` with an empty box hurries the agents holding
such a line. See `decisions.md` (2026-12-16).
