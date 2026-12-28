"""The scripted agent's answers to /mcp's control requests, so a clip can sign a server in.

A scenario's "mcp" object lists the servers this session has and names a file whose existence is the
operator approving a sign-in in the browser (the clip's `open` shim creates it). Its "token_dir", if it has
one, is the credential store every session shares, as a keychain is: a sign-in stores a token there, but a
session that was already running reads it only when it reconnects. The shapes are the
fixtures' (testdata/stream/mcp-status-2-1-354.jsonl recorded; mcp-authenticate-2-1-358.jsonl reconstructed
from a probe, not a recording), and so is what is NOT said: nothing announces a sign-in finishing - the server just reads connected the next time
it is asked - and an accepted pasted address connects nothing until a reconnect.
"""

from __future__ import annotations

import os
from typing import Any, Callable

Frame = dict[str, Any]

REFUSED_ADDRESS = (
    "Callback URL not accepted: it belongs to a different sign-in attempt (OAuth state mismatch) or "
    "carries no authorization code. The sign-in in progress is still waiting; submit the redirect URL "
    "from its own browser page."
)


class McpControl:
    def __init__(self, spec: dict[str, Any], emit: Callable[[Frame], None]) -> None:
        self.emit = emit
        self.authorize = spec.get("authorize", "https://auth.example.invalid/authorize")
        self.approve_file = spec.get("approve_file") or os.environ.get("WAKE_DEMO_MCP_APPROVE", "")
        self.servers = [dict(s) for s in spec.get("servers", [])]
        self.token_dir = spec.get("token_dir") or os.environ.get("WAKE_DEMO_MCP_TOKENS", "")
        self.shared = set()  # tokens held in memory when there is no store
        # What this session is connected to: a server that starts connected is, one that needs sign-in is not.
        self.connected = {s["name"]: s.get("state") == "connected" for s in self.servers}
        for name, up in self.connected.items():
            if up and not self._has_token(name):
                self._put_token(name)
        self.pending = None  # the server whose sign-in was started, and the state its address carried
        self.state = ""

    def handle(self, sub: str | None, rid: str | None, req: dict[str, Any]) -> bool:
        """Answer an MCP control request and say so; False for any other, which is not ours."""
        name = req.get("serverName", "")
        if sub == "mcp_status":
            self._poll()
            return self._ok(rid, {"mcpServers": [self._row(s) for s in self.servers]})
        if sub == "mcp_toggle":
            return self._ok(rid)
        if sub not in ("mcp_authenticate", "mcp_oauth_callback_url", "mcp_reconnect", "mcp_clear_auth"):
            return False
        server = self._find(name)
        if server is None:
            return self._err(rid, "Server not found: %s" % name)
        return getattr(self, "_" + sub)(rid, server, req)

    def _find(self, name: str) -> dict[str, Any] | None:
        return next((s for s in self.servers if s["name"] == name), None)

    def _has_token(self, name: str) -> bool:
        if self.token_dir:
            return os.path.exists(os.path.join(self.token_dir, name))
        return name in self.shared

    def _put_token(self, name: str) -> None:
        if self.token_dir:
            os.makedirs(self.token_dir, exist_ok=True)
            open(os.path.join(self.token_dir, name), "w").close()
        else:
            self.shared.add(name)

    def _drop_token(self, name: str) -> None:
        if self.token_dir:
            if os.path.exists(os.path.join(self.token_dir, name)):
                os.remove(os.path.join(self.token_dir, name))
        else:
            self.shared.discard(name)

    def _poll(self) -> None:
        """The browser approved: the pending sign-in stores its token and connects this session, once."""
        if self.pending and self.approve_file and os.path.exists(self.approve_file):
            self._put_token(self.pending)
            self.connected[self.pending] = True
            self.pending = None
            os.remove(self.approve_file)

    def _row(self, s: dict[str, Any]) -> dict[str, Any]:
        row = {"name": s["name"], "status": "connected" if self.connected[s["name"]] else "needs-auth",
               "scope": s.get("scope", "user"), "source": s.get("scope", "user")}
        if "url" in s:
            row["config"] = {"type": "http", "url": s["url"]}
        else:
            row["config"] = {"type": "stdio", "command": s["command"], "args": s.get("args", [])}
        if self.connected[s["name"]]:
            row["tools"] = [{"name": t, "annotations": {}} for t in s.get("tools", [])]
        return row

    def _mcp_authenticate(self, rid: str, server: dict[str, Any], req: dict[str, Any]) -> bool:
        if "url" not in server:
            return self._err(rid, 'Server type "stdio" does not support OAuth authentication')
        self.pending, self.state = server["name"], "demo-state-%d" % (len(self.servers) * 7919)
        sep = "&" if "?" in self.authorize else "?"
        return self._ok(rid, {
            "authUrl": "%s%sstate=%s" % (self.authorize, sep, self.state),
            "requiresUserAction": True, "callbackExpected": True, "redirectScheme": "localhost",
            "state": self.state, "callbackPort": 51539,
        })

    def _mcp_oauth_callback_url(self, rid: str, server: dict[str, Any], req: dict[str, Any]) -> bool:
        url = req.get("callbackUrl", "")
        if self.pending != server["name"] or "code=" not in url or "state=" + self.state not in url:
            return self._err(rid, REFUSED_ADDRESS)
        self._put_token(server["name"])  # kept, the session connects on a reconnect
        self.pending = None
        return self._ok(rid)

    def _mcp_reconnect(self, rid: str, server: dict[str, Any], req: dict[str, Any]) -> bool:
        if not self._has_token(server["name"]):
            return self._err(rid, "Server status: needs-auth")
        self.connected[server["name"]] = True
        return self._ok(rid)

    def _mcp_clear_auth(self, rid: str, server: dict[str, Any], req: dict[str, Any]) -> bool:
        self._drop_token(server["name"])
        self.connected[server["name"]] = False
        return self._ok(rid, {})

    def _ok(self, rid: str | None, body: dict[str, Any] | None = None) -> bool:
        resp = {"subtype": "success", "request_id": rid}
        if body is not None:
            resp["response"] = body
        self.emit({"type": "control_response", "response": resp})
        return True

    def _err(self, rid: str | None, why: str) -> bool:
        self.emit({"type": "control_response", "response": {"subtype": "error", "request_id": rid, "error": why}})
        return True
