# BEAT 38 — the sidebar as an agent list, on the big fleet: some agents work (a held tool), three
# wait on you, the rest are idle. Three idle agents are each sent a message and show a different
# kind of row under their name: a background shell (pay-refunds), a subagent (infra-alerts), a
# workflow (web-errors). The rows leave as they finish, and the agent that ran the shell is marked
# done. Record it with WANT_AGENTS=22.
Output .work/out/38-sidebar.mp4
Source .work/head.tape
Hide
Source .work/stage-fleet.tape
# The staging's last notice times out before the camera is on.
Sleep 12s
Show
Sleep 4s

# A background shell: the agent goes idle with it still running.
Type "@pay-refunds run the refund gate"
Sleep 600ms
Enter
Sleep 6s

# A subagent, listed under the agent that started it.
Type "@infra-alerts audit the paging thresholds"
Sleep 600ms
Enter
Sleep 6s

# A workflow: one row, agents finished over agents started.
Type "@web-errors triage today's client errors"
Sleep 600ms
Enter
Sleep 16s
