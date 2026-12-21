# Folder trust: how claude decides it (2.1.353)

The manager may start an agent in a directory the fleet does not already have only if claude already trusts it
(`docs/notes/decisions.md`, 2026-12-19), because **headless claude never asks** (`claude --help`, on `-p`: the
workspace trust dialog is skipped), so a folder nobody accepted would run its own hooks and MCP servers unasked.
These rules are claude's behaviour and **may change with a release**; `internal/mcp/spawntrust.go` mirrors them.
`make drift` does not check them, so re-run the probes after a claude upgrade.

## How it was probed

Interactive `claude` 2.1.353 in a pty under a scratch `HOME` whose config was seeded with `hasCompletedOnboarding`
only: no login, no model call, $0. Whether the dialog appears is read off the screen; what it recorded is read off the
scratch `.claude.json` afterwards. The dialog's default is "No, exit".

## What claude does

| Case | Dialog | What is recorded |
|---|---|---|
| Accept in a plain folder | asks | `projects["<folder>"].hasTrustDialogAccepted: true` |
| Open a subfolder of an accepted plain folder | **not asked** | the subfolder gets `false` - an exact-path lookup is wrong |
| Accept inside a git repository (opened in `repo/pkg`) | asks | recorded at the **repository root** |
| A linked worktree of an accepted repository, inside it or elsewhere | not asked | nothing new |
| A worktree of a bare repository (`project.git`) | asks | the **bare repository's folder**; its other worktrees are then not asked |
| A repository nested in an accepted plain folder | **asks again** | |
| A repository nested in an accepted repository | **asks again** | |
| A submodule of an accepted repository | **asks again** | |
| A written `.git` file naming an accepted repository's `.git` | asks | |
| Opened through a symlink | asks | recorded under the **resolved** path |
| Accept a home folder that is not a repository | asks | `false`: never persisted, so it never carries down |
| A home that is a git repository | asks "Trust this repository and your home folder?" | the home, `true`, and its folders are then not asked |
| `$CLAUDE_CONFIG_DIR` set | | written to `$CLAUDE_CONFIG_DIR/.claude.json`, not `~/.claude.json` |

The record's shape is `testdata/config/claude-trust.json`.

## What Wake does with it, and where it is stricter

`claudeTrusts`: in a repository only the root's record counts, and a linked worktree is asked about as its repository
(the folder holding `.git`, or a bare repository itself), never as its own path; outside one, the folder or any parent
**below the home directory**. Stricter than claude, on purpose:

- A record for the home folder or above it is never inherited by a plain folder.
- A record that is now, or passes through, a symlink counts for nothing: the acceptance was for the folder that stood
  there, not for what a link names today.
- A linked worktree is one only if `.git` names a record under its repository's `worktrees/` whose own `gitdir`
  names a `.git` **in that very folder**, so a written, symlinked or hard-linked copy of a real worktree's `.git` is
  nobody's. It is read as files, so no `git` runs in an untrusted folder, and every read is non-blocking.
- No config, or one that cannot be read or parsed, trusts nothing.

One place Wake is looser: a folder renamed only in case after it was accepted is still the same folder to Wake
(`os.SameFile`), where claude, keyed on the path, would ask again.

The config's `projects` key is read through the airlock (`core.DecodeTrustedDirs`).
