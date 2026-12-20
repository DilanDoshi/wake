---
name: release-qa
description: "Run the live pre-release QA on a Wake release candidate: follow docs/release-qa.md on the given SHA, report findings, fix nothing. Use when asked to QA a release candidate or when docs/RELEASING.md reaches its live gate."
trigger: /release-qa
---

# /release-qa

Follow `docs/release-qa.md` in this repository, start to finish, on the candidate named in the arguments
(`/release-qa <sha>`). With no SHA, ask for one: never guess `main`'s head.

- Read the whole document first, then `docs/live-testing.md`. The brief, its safety section and its report
  format are the instructions; this file adds none.
- You find and report bugs. You do not fix them: no commits, no PRs, no pushes.
- The safety section is not optional: a scratch `WAKE_SOCKET` per scenario, never `~/.wake`, only the
  candidate's own binary, kill only PIDs you started.
- Report a blocker or major to the session that asked, the moment you confirm it; send one summary at the end.
