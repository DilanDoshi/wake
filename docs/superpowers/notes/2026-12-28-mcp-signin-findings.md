# An MCP sign-in without a terminal: what a headless claude 2.1.358 answers (2026-12-26 probes)

Why this exists: `/mcp` → Authenticate used to hand the whole terminal to `claude mcp login`, which refuses a
non-terminal stdin, because the Agent SDK's published control requests (0.3.358: `mcp_call`, `mcp_message`,
`mcp_read_resource`, `mcp_reconnect`, `mcp_set_servers`, `mcp_status`, `mcp_toggle`) include nothing that signs in.
A running `claude --print --input-format stream-json` session answers three more. They are undocumented.

## Provenance, and what the fixture is

Probed on 2026-12-26 against a scratch OAuth server (dynamic client registration, PKCE) with a scratch `HOME`, one
long-lived headless claude per scenario, every non-init line of its stdout printed. **That practice is banned since the
same day** (a real claude under a scratch `HOME` raised macOS keychain dialogs on the owner's screen), so it is not
repeated. `testdata/stream/mcp-authenticate-2-1-358.jsonl` and `testdata/input/mcp-authenticate.stdin.jsonl` are
**reconstructed** from the answers that probe printed, not raw recordings: the same request ids' shapes, the same error
sentences, the address of the scratch server (`127.0.0.1`), nothing else. They were checked with
`scripts/scrub-fixtures.py --check`. A recording against a real claude waits for the owner's go (it would store a client
registration in his keychain).

## What it does

| Request | Answer |
|---|---|
| `mcp_authenticate {serverName}` | success in ~0.2 s: `authUrl`, `requiresUserAction:true`, `callbackExpected:true`, `redirectScheme:"localhost"`, `state`, `callbackPort`. Claude starts its own loopback listener on that port; it opens **no browser**. A second call listens on a new port and the first stays up (183 s+ seen). A stdio server: `Server type "stdio" does not support OAuth authentication`. An unknown name: `Server not found: <name>`. A server with static headers still answered with an address. |
| `mcp_oauth_callback_url {serverName, callbackUrl}` | success (no body) when the address carries a code and the state of the sign-in in progress; the token is stored but `mcp_status` stays `needs-auth` until an `mcp_reconnect`, which then reads `connected`. Another state or no code: `Callback URL not accepted: it belongs to a different sign-in attempt (OAuth state mismatch) or carries no authorization code. The sign-in in progress is still waiting; …` |
| `mcp_clear_auth {serverName}` | success `{}`; `mcp_status` reads `needs-auth` at once (no reconnect needed). |
| anything else tried (`mcp_cancel_authenticate`, `mcp_cancel_auth`, `mcp_authenticate_cancel`, `mcp_login`, …) | `Unsupported control request subtype: …`. **There is no cancel.** |

## What it does not do

- **No frame says a sign-in finished or failed.** Every stdout line of every scenario was a `control_response`. After the
  browser approved, `mcp_status` read `connected` within about 3 s (claude reconnects its own session). A denial
  (`error=access_denied` redirected to the listener) and a server refusing the code (`/token` answered 400) both left
  `needs-auth` with no message; `claude mcp login` printed `OAuth error: access_denied - …` and
  `Couldn't complete authentication: <the server's words>` for the same. So Wake draws a page that asks one agent for
  its servers every 2 s for up to 5 minutes (`claude mcp login`'s own limit: `Authentication timeout` at 300 s), and says
  a denial is not reported.
- It cannot cancel a sign-in; a late approval still signs in.
- Untested: `mcp_authenticate` on a server that is already connected (so Wake signs it out first, then signs it in), on a
  claude.ai connector (Wake points those at claude.ai and never asks), and whether `mcp_reconnect` in another running
  session picks up a token written here (`docs/live-testing.md`).

## The old route, for the record

`claude mcp login <server>` printed `Starting authentication for "<name>"…`, then `If the browser didn't open, visit:` and
the address, `Waiting for authorization… (^C to cancel)` and (on a terminal) `Or paste the redirect URL here:`; with a
stdin that is not a terminal it exits 1 with `this isn't an interactive terminal`. It exited 0 on SIGINT, which Wake
read as a finished sign-in.
