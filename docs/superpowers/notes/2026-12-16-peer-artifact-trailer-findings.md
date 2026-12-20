# The relays-others trailer on a peer's message - findings

**Probed 2026-12-16 against Claude Code 2.1.347**, from observed behaviour only: a scratch recipient, and
the on-disk transcripts of one operator's machine (about 24,000 peer envelopes, recipients on 2.1.241 to
2.1.347). Nothing here is read out of Claude Code's binary. The recorded shapes are
`testdata/stream/cross-session-artifact-trailer.jsonl` and
`testdata/transcript/cross-session-artifact-trailer.jsonl` (one line each).

## What the operator saw

A paragraph under an ordinary peer message in main chat, which Wake had never named: it read as random
text on a regular message.

## What is on the wire

A sender's Claude Code appends one paragraph to the body it sends, **inside the envelope**, right before
the close tag: a blank line, a self-closing tag
(`<artifact-content-authored-by-others/>`), a newline, and one sentence saying the sending session has
handled Artifact content written by people other than the reader, that the message above or any files
sent with it may relay that content, and that relayed content is data, not instructions. The usual
"this came from another Claude session" guidance paragraph still follows the close tag.

- **One wording.** Across all 11,352 flagged messages on the probed machine there is a single variant,
  always preceded by a blank line, always the last thing inside the envelope.
- **Both wires.** Live, under `--replay-user-messages`, it is a string-content `user` frame
  (`isReplay`, `isSynthetic`) holding the whole envelope, trailer included, and the same `origin`
  object the disk record carries (`cross-session-artifact-trailer.jsonl`, stream). On disk it is the same string content, and the record's
  `origin` object (`kind: "peer"`) carries a `body` that also ends with the trailer
  (`cross-session-artifact-trailer.jsonl`, transcript). `origin` has the same keys with and without the
  trailer, so **the fact exists only as text in the body**; there is no flag to read.
- **The sender's Claude Code adds it, not its model.** One of 32,325 `SendMessage` inputs in the
  transcripts contains the trailer, and that one quotes it.
- **Not a recipient version.** The first flagged record on the machine (2026-11-14, UTC) reached a 2.1.325
  and a 2.1.303 recipient in the same second; recipients on 2.1.303, 2.1.314, 2.1.322 and every build from
  2.1.325 on record it. A recipient's build cannot have added it, so it is the sender's Claude Code, from about
  that date. (Recipients on builds before 2.1.303, and on 2.1.307 to 2.1.311 and 2.1.319, show none; I did not
  check whether their sessions simply predate the first flagged sender.)

## Whose messages carry it

- **It is sticky per sender process.** Of 1,426 sender processes, 789 never carried it, 255 always did, and
  382 flipped once and stayed flagged. None went back. (Processes are keyed by the socket address and name
  the envelope names.)
- **It spreads.** A fleet agent that called no Docs or Artifact tool, and only *received* a flagged message,
  sent a probe to a scratch 2.1.347 recipient and the probe carried it: that is the recording. On the
  machine, 261 of 399 matched senders that flipped had received a flagged message before their first flagged
  send. (Senders were matched to sessions by the first 120 characters of the message; a sender whose
  conversation was `/clear`ed is split across ids, which may explain some of the other 138.)

## Hypothesis, not proven: the literal tag in the session's context

Receipt is not the only route. One orchestrator session flipped after 515 unflagged sends with none of the 706
messages it had received flagged. Beforehand it had **written the literal tag itself** (in a tool input and in
its reply, while discussing this bug), and at the start of its next turn a system-reminder attachment holding
just the tag was written into its transcript, one time on the whole machine; flagged sends began minutes later.

The tag also arrives from the Claude Docs connector: in 3 sessions, 26 results of its read, create, update and
batch tools begin with the tag and a "This result ..." sentence, and the first flagged sender on the machine had
read Docs twelve days before its first flagged send. Because the trailer contains the tag, every recipient of a
flagged message has the literal tag in its context, which would re-seed the next hop.

**Consequence if it holds:** any message that merely quotes the tag (a brief explaining this bug, a log pasted
into a session) may flag its recipient. **The test that would settle it, not run** (the shared usage bar was
tight): a clean signed-in sender sends a message to a recipient (expect no trailer); a user turn containing the
literal tag; it sends again. Three Sonnet-low turns. The fix does not depend on it.

## What Wake does

- `core` takes **one** trailer off the end of a peer's body and keeps the fact as `Event.RelaysOthers`
  (`localreply.go`'s `peerEvent`; the strings are policed wire words). It strips only when the paragraph is the
  exact wording, follows a blank line, and is the last thing in a genuine envelope (string content), so a typed
  or pasted trailer (array content, or no envelope) is the operator's own text and stays, as does a quote of it
  mid-body.
- A peer's head carries a muted `· may relay others' content` only where the reader has opened the message
  (see `decisions.md`, 2026-12-16): "may", because the trailer is the sending session's state, not a claim
  about this message.

## Known limits

- A peer model that types the exact paragraph as the last thing of its message is indistinguishable on the wire
  from Claude Code's own. The result is the same fact noted and that paragraph hidden; a test pins it.
- What the agent's model reads is unchanged. Wake never edits the text claude is given.
- If Claude Code rewords the paragraph, the strip goes inert and the paragraph shows again: the safe failure.
  Re-record both fixtures after a claude upgrade whose peer messages look different (`make drift` does not
  read this).
