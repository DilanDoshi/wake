"""Tests for the scripted agent's MCP control answers (agent/mcpctl.py).

    python3 -m unittest discover -s demo

A clip of /mcp's sign-in runs the scripted agent, never a real claude (a real sign-in stores a token in
the keychain), so what the scripted one answers has to be what testdata/stream/mcp-authenticate-2-1-358.jsonl
(reconstructed from a probe) and mcp-status-2-1-354.jsonl (recorded) hold: an address for mcp_authenticate, nothing said when a sign-in finishes,
a server that reads connected once the browser approved it.
"""

from __future__ import annotations

import os
import sys
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.join(HERE, "agent"))

import mcpctl  # noqa: E402

SPEC = {
    "authorize": "https://auth.harbor.example/authorize?response_type=code&client_id=wake-demo",
    "servers": [
        {"name": "harbor-docs", "url": "https://mcp.harbor.example/mcp", "state": "needs-auth", "tools": ["search_docs"]},
        {"name": "harbor-db", "url": "https://db.harbor.example/mcp", "state": "connected", "tools": ["query", "schema"]},
        {"name": "local-files", "command": "npx", "args": ["-y", "files-mcp"], "state": "connected", "tools": ["read"]},
    ],
}


class Rig:
    def __init__(self, approve: bool = True, tokens: bool = False) -> None:
        self.frames = []
        self.dir = tempfile.TemporaryDirectory()
        self.approve = os.path.join(self.dir.name, "approved")
        spec = dict(SPEC, approve_file=self.approve) if approve else dict(SPEC)
        if tokens:
            spec["token_dir"] = os.path.join(self.dir.name, "tokens")
        self.spec = spec
        self.ctl = mcpctl.McpControl(spec, self.frames.append)

    def ask(self, sub: str, rid: str = "r1", **req: str) -> tuple[bool, dict | None]:
        self.frames.clear()
        handled = self.ctl.handle(sub, rid, dict(req, subtype=sub))
        return handled, (self.frames[0]["response"] if self.frames else None)

    def servers(self) -> dict[str, dict]:
        _, r = self.ask("mcp_status")
        return {s["name"]: s for s in r["response"]["mcpServers"]}

    def approve_in_browser(self) -> None:
        open(self.approve, "w").close()


class McpControlTest(unittest.TestCase):
    def test_status_lists_every_server_in_the_recorded_shape(self) -> None:
        s = Rig().servers()
        self.assertEqual(s["harbor-docs"]["status"], "needs-auth")
        self.assertEqual(s["harbor-docs"]["config"], {"type": "http", "url": "https://mcp.harbor.example/mcp"})
        self.assertNotIn("tools", s["harbor-docs"])
        self.assertEqual(s["harbor-db"]["status"], "connected")
        self.assertEqual([t["name"] for t in s["harbor-db"]["tools"]], ["query", "schema"])
        self.assertEqual(s["local-files"]["config"]["command"], "npx")
        self.assertEqual(s["harbor-db"]["scope"], "user")

    def test_a_request_it_does_not_own_is_left_alone(self) -> None:
        handled, _ = Rig().ask("interrupt")
        self.assertFalse(handled)

    def test_authenticate_answers_with_the_address_and_nothing_else_happens(self) -> None:
        r = Rig()
        handled, reply = r.ask("mcp_authenticate", serverName="harbor-docs")
        self.assertTrue(handled)
        self.assertEqual(reply["subtype"], "success")
        body = reply["response"]
        self.assertTrue(body["authUrl"].startswith(SPEC["authorize"]))
        self.assertIn("state=", body["authUrl"])
        self.assertTrue(body["requiresUserAction"] and body["callbackExpected"])
        self.assertEqual(r.servers()["harbor-docs"]["status"], "needs-auth")  # no event says anything finished

    def test_authenticate_refuses_what_claude_refuses_in_claudes_words(self) -> None:
        r = Rig()
        _, reply = r.ask("mcp_authenticate", serverName="nosuch")
        self.assertEqual((reply["subtype"], reply["error"]), ("error", "Server not found: nosuch"))
        _, reply = r.ask("mcp_authenticate", serverName="local-files")
        self.assertEqual(reply["error"], 'Server type "stdio" does not support OAuth authentication')

    def test_the_browser_approving_connects_the_server_on_the_next_status(self) -> None:
        r = Rig()
        r.ask("mcp_authenticate", serverName="harbor-docs")
        self.assertEqual(r.servers()["harbor-docs"]["status"], "needs-auth")
        r.approve_in_browser()
        s = r.servers()["harbor-docs"]
        self.assertEqual(s["status"], "connected")
        self.assertEqual([t["name"] for t in s["tools"]], ["search_docs"])
        self.assertFalse(os.path.exists(r.approve), "an approval is spent once")

    def test_an_approval_with_no_sign_in_started_signs_nobody_in(self) -> None:
        r = Rig()
        r.approve_in_browser()
        self.assertEqual(r.servers()["harbor-docs"]["status"], "needs-auth")

    def test_a_pasted_address_is_taken_but_connects_nothing_until_a_reconnect(self) -> None:
        r = Rig()
        _, reply = r.ask("mcp_authenticate", serverName="harbor-docs")
        state = reply["response"]["authUrl"].split("state=")[1].split("&")[0]
        _, bad = r.ask("mcp_oauth_callback_url", serverName="harbor-docs", callbackUrl="http://localhost:1/cb?code=x&state=other")
        self.assertEqual(bad["subtype"], "error")
        self.assertTrue(bad["error"].startswith("Callback URL not accepted:"))
        _, ok = r.ask("mcp_oauth_callback_url", serverName="harbor-docs", callbackUrl="http://localhost:1/cb?code=abc&state=" + state)
        self.assertEqual(ok["subtype"], "success")
        self.assertNotIn("response", ok)
        self.assertEqual(r.servers()["harbor-docs"]["status"], "needs-auth")
        _, rc = r.ask("mcp_reconnect", serverName="harbor-docs")
        self.assertEqual(rc["subtype"], "success")
        self.assertEqual(r.servers()["harbor-docs"]["status"], "connected")

    def test_a_reconnect_with_no_token_fails_as_claudes_does(self) -> None:
        _, reply = Rig().ask("mcp_reconnect", serverName="harbor-docs")
        self.assertEqual((reply["subtype"], reply["error"]), ("error", "Server status: needs-auth"))

    def test_clear_auth_signs_a_connected_server_out_at_once(self) -> None:
        r = Rig()
        _, reply = r.ask("mcp_clear_auth", serverName="harbor-db")
        self.assertEqual((reply["subtype"], reply["response"]), ("success", {}))
        self.assertEqual(r.servers()["harbor-db"]["status"], "needs-auth")

    def test_a_token_one_session_stored_is_the_others_on_its_next_reconnect_only(self) -> None:
        """What a keychain does: every session reads one credential, but a running one picks it up on a reconnect."""
        a, b = Rig(tokens=True), Rig(tokens=True)
        b.spec["token_dir"] = a.spec["token_dir"]
        b.ctl = mcpctl.McpControl(b.spec, b.frames.append)
        a.ask("mcp_authenticate", serverName="harbor-docs")
        a.approve_in_browser()
        self.assertEqual(a.servers()["harbor-docs"]["status"], "connected")
        self.assertEqual(b.servers()["harbor-docs"]["status"], "needs-auth")
        _, reply = b.ask("mcp_reconnect", serverName="harbor-docs")
        self.assertEqual(reply["subtype"], "success")
        self.assertEqual(b.servers()["harbor-docs"]["status"], "connected")
        a.ask("mcp_clear_auth", serverName="harbor-docs")
        self.assertEqual(b.servers()["harbor-docs"]["status"], "connected")  # until it reconnects
        _, reply = b.ask("mcp_reconnect", serverName="harbor-docs")
        self.assertEqual(reply["subtype"], "error")

    def test_a_server_with_no_approval_file_never_connects_by_itself(self) -> None:
        r = Rig(approve=False)
        r.ask("mcp_authenticate", serverName="harbor-docs")
        self.assertEqual(r.servers()["harbor-docs"]["status"], "needs-auth")


if __name__ == "__main__":
    unittest.main()
