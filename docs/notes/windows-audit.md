# Windows audit (2026-12-16)

An audit and a plan, not a port. Nothing here changes behaviour. Read from `origin/main` at `1840f54c`.
Windows was never run: everything below is read off the code, the module sources Wake depends on
(Bubble Tea, `x/term`, `cancelreader`), Claude Code's public documentation, and what a
`GOOS=windows` compile says. **A Windows VM would turn every "verify" below into a fact**; this note
marks each one. Claude Code's binary was not read (CLAUDE.md, public-repository hygiene).

## Verdict

- **Native Windows does not work today, and not by crashing.** `GOOS=windows go build ./...` is green
  (`make ci` runs it), because every Unix-only piece has an `_other.go` stub. The stubs are honest
  about it, but the sum is a daemon that cannot find its own processes, cannot wake a parked session,
  leaks every process an agent started, and dies when its console window closes.
- **WSL2 is the realistic path, and it is a Linux build nobody has run Wake's suite on.** The release
  already ships `linux_amd64` and `linux_arm64`, but `make ci` is only ever run on macOS and Actions
  is unfunded, so Linux has no test evidence at all. This audit's container run (below) is the first.
- **A native port is large but well shaped.** Fifteen `_other.go` stub files hold the whole gap; each has a direct
  Windows mechanism, and `golang.org/x/sys` (already a direct dependency, v0.38.0) carries every Win32
  call needed. The single largest *design* change is one Job Object per agent, which replaces process
  groups, the `ps`-based sweep and the launcher, and is stronger than what Unix has today.
- **The riskiest part is the terminal, not the process model.** Resize events, the kill switch's
  raw-stdin pump and several escape sequences depend on how Windows consoles behave, and none of that
  can be tested without Windows.

## 1. Inventory, by severity

**Blocker** breaks a core promise or makes a core flow unusable. **Major** loses or degrades a
feature visibly. **Minor** is a papercut or setup-specific. **Verify** needs a real Windows box.

"Today" is what a `GOOS=windows` build gets. Files are under `internal/` unless noted.

### Blockers

| # | Piece | Unix behaviour | Today on Windows | What a Windows user hits | Windows mechanism |
|---|---|---|---|---|---|
| B1 | **Process table**: `daemon/world_unix.go` (`processRows`), `livefleet_unix.go` (`processTable`), `liveid_unix.go` (`idsInUse`), `reap_unix.go` (`inspect`, `groupLeader`, `inGroup`) | one `ps -Aww` per question: who runs, which group, which command line | stubs return an error or `false` (`world_other.go`, `livefleet_other.go`, `liveid_other.go`, `reap_other.go`) | `resumeSafe` calls `idsInUse`, so **every `unpark` is refused** with "could not check whether anything is still running": a parked row's wake, a `⌃Q` reopen and `/resume <team>` all fail. `/resume` in place skips `resumeSafe` and still works. Liveness is never decided (agents are never declared lost), no sweep notes anything, the reaper never runs | Toolhelp32 snapshot for pid/ppid; `GetProcessTimes` for the start time that replaces `lstart`; the command line through `NtQueryInformationProcess` (`ProcessCommandLineInformation`, Win 8.1+, same-user processes). Prefer asking the agent's Job Object for its members (B2) and keep command-line matching only for "is a hand-started claude holding session X" |
| B2 | **Process-tree kill**: `core/procgroup_unix.go`, `daemon/worktreeproc_unix.go`, `ui/bangproc_unix.go`, `core/agentlauncher_unix.go` | each agent leads a process group; `kill(-pgid)` reaches MCP servers, hooks and Bash-tool shells; a supervisor re-exec holds fds 3/4/5 | `setProcessGroup` is a no-op, `killProcessGroup` is `Process.Kill()` on one pid, `KillGroup` errors, `agentCommand` execs `claude` directly | a stop, park, quit or `wake stop` ends `claude` and **leaves its children running**: a silent leak, the exact end state the "no process outlives its fleet" rule exists to prevent. `!cmd` timeouts leave pipelines running | one **Job Object per agent** with `JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE`; `TerminateJobObject` is the kill. Children inherit membership and cannot leave without `BREAKAWAY_OK`, so the Unix gap in `deferred.md` ("a hook's background command in a group of its own") does not exist there. See the design choice under phase B |
| B3 | **Daemon detach**: `daemon/detach_unix.go` | `Setsid`: no controlling terminal, immune to the terminal's ^C and SIGHUP | no-op (`detach_other.go`); `fork` starts the daemon attached to the user's console | the daemon shares the shell's console. After a detach, the first Ctrl+C at the shell prompt sends `CTRL_C_EVENT` to every process on that console, which Go turns into SIGINT in the daemon, and it parks the fleet and exits. Closing the window sends `CTRL_CLOSE_EVENT` (Go: SIGTERM), which starts the same park-all, but Windows ends the process about five seconds later, well inside the 30 s quit grace. "TUI exits, fleet keeps working" does not hold. **Verify** | `SysProcAttr{CreationFlags: CREATE_NEW_PROCESS_GROUP \| DETACHED_PROCESS, HideWindow: true}`. **Consequence:** a detached daemon has no console, so every child it starts (`claude`, `git`, hooks) opens a new console window unless started with `CREATE_NO_WINDOW`. That flag has to go on every `exec` the daemon makes |
| B4 | **Daemon lock**: `daemon/lock_unix.go` | `flock` on `daemon.lock` beside the socket; the reaper and fleet removal depend on it | `takeLock` returns a non-exclusive lock (`lock_other.go`) | the daemon starts, but two starts rely only on `listen`'s dial-then-bind probe (the second gate); the reaper never runs; **`wake stop` never removes a named fleet's directory** (`lockFleet` fails closed: "nothing proves no daemon is running"), so a stopped fleet's name is never freed (BUG-21 again) | `LockFileEx` with `LOCKFILE_EXCLUSIVE_LOCK\|LOCKFILE_FAIL_IMMEDIATELY` on a handle opened with `FILE_SHARE_READ\|FILE_SHARE_WRITE\|FILE_SHARE_DELETE`. A held lock is per handle, released at process exit, as `flock` is. Fleet removal must close the handle before deleting the file (Windows cannot delete an open file without `FILE_SHARE_DELETE`/`DELETE_ON_CLOSE`), the one ordering change |

### Major

| # | Piece | Today on Windows | What a Windows user hits | Windows mechanism |
|---|---|---|---|---|
| M1 | **Resize** (`cmd/wake/killswitch.go` feeding Bubble Tea) | Bubble Tea's `listenForResize` is a no-op on Windows (`signals_windows.go`); resizes arrive only as console input records, which it reads only when its input *is* the console. Wake's input is the kill switch's pipe, so it reads ANSI bytes and never sees one | **the window is laid out once and never again** until a key or the daemon's report happens to redraw at the old size: a resize does not reflow. **Verify** | a goroutine waiting on the console input handle (`ENABLE_WINDOW_INPUT`, `WINDOW_BUFFER_SIZE_EVENT` via `PeekConsoleInput`) that feeds a `tea.WindowSizeMsg` through `Program.Send`, with no timer. Whether those records stay readable while `ENABLE_VIRTUAL_TERMINAL_INPUT` is on is the open question |
| M2 | **`!cmd`**: `ui/bang.go` (`bangShell = "/bin/sh"`, flag `-c`) | the absolute path does not exist; `!ls \| wc -l` fails to start | pick the shell Claude Code itself uses on Windows: Git Bash when present, else PowerShell (Claude Code's docs say it falls back to PowerShell without Git for Windows). The bash-mode record Wake writes for the agent (`<bash-input>`) names the same shell's output, so the choice is visible to the model |
| M3 | **Quit and hand-over reader**: `cmd/wake/killswitch.go`, `handover.go`, `pipequeue_other.go` | compiles; `x/term`'s Windows `MakeRaw` clears line/echo/processed input and **sets `ENABLE_VIRTUAL_TERMINAL_INPUT`**, so the byte pump plausibly works | two defects found in the modules: (a) `cancelreader.NewReader` on Windows gives the cancellable reader only to a file whose `Fd` equals `os.Stdin`'s; the kill switch's pipe gets the fallback reader whose `Cancel` cannot interrupt a read, so **every quit waits out Bubble Tea's 500 ms read-loop timeout** and leaves a goroutine; (b) `queued()` is `true` off Unix (documented in `pipequeue_other.go`): a lone `⎋` that ends a filled read waits for the next byte. SIGHUP and SIGQUIT do not exist (`killsignals_other.go` is `os.Interrupt` alone). **Verify** all three | (a) hand Bubble Tea a reader of Wake's own with a real cancel (a pipe plus an event, or a `cancelreader` over an overlapped handle) rather than the pipe; (b) `PeekNamedPipe` for `queued` |
| M4 | **Network and config watches**: `daemon/netwatch_{darwin,linux,other}.go`, `configwatch_{darwin,linux,other}.go` | stubs return a nil channel | by design a graceful loss: an agent an unreachable API stopped resumes only when another agent's turn goes through; a login elsewhere is not seen (the usage-limit reset timer still works); the sign-in pin lifts on `/login` or a turn | `NotifyIpInterfaceChange` / `NotifyRouteChange2` (both in `x/sys/windows`) for the network; `ReadDirectoryChanges` on `~/.claude.json`'s directory for the config |
| M5 | **Atomic writes and directory sync**: `daemon/atomicfile.go` | `syncDir` opens the directory and calls `Sync` | on Windows `FlushFileBuffers` on a directory handle fails, so **every state write logs "its directory could not be synced, so a power cut may undo it"**. Separately, `os.Rename` over a file another process has open without `FILE_SHARE_DELETE` (a `wake status` reading `parked.json`, an antivirus scan) fails with a sharing violation | make `syncDir` a no-op on Windows (NTFS journals the rename); retry a rename briefly on `ERROR_SHARING_VIOLATION`/`ERROR_ACCESS_DENIED` |
| M6 | **`/wake-name`**: `daemon/fleetrename.go` | renames the fleet's directory and leaves a symlink | `os.Rename` of a directory containing the daemon's open lock, log and socket fails on Windows, and `os.Symlink` needs `SeCreateSymbolicLinkPrivilege` or Developer Mode. The command would refuse with an error, never corrupt | needs a redesign, not a port: a one-line forwarding file (`<old>.name` holding the new name) in place of a directory move and a link. A ruling for the owner |
| M7 | **Agent spawn**: `core/process.go` (`claudeBinary`), `core/agentlauncher_other.go` | `exec.LookPath("claude")` | `claude.exe` (the native installer's) works. An npm-installed `claude.cmd` shim does not survive Go's batch-file argument rule (Go 1.22+ refuses arguments `cmd.exe` would reinterpret), and Wake passes a multi-line `--append-system-prompt` and JSON paths. **Verify** | document the native installer; reject a `.cmd`/`.bat` `claude` with a clear error rather than mangle arguments |
| M8 | **Clipboard**: `ui/clipboard.go` `nativeCopy` | `pbcopy` on darwin, `tmux load-buffer` under tmux, OSC 52 always | OSC 52 only. Windows Terminal's OSC 52 write is reported fixed upstream; conhost has none. **Verify** | Phase A (`fix/linux-wsl-phase-a`) adds `wl-copy`/`xclip`/`xsel` on Linux, which is also WSL2's native copy under WSLg. **`clip.exe` is deliberately not used** (console code page, not UTF-8; where the terminal drops OSC 52 it would be the only write, and non-ASCII text would arrive mangled under a success notice). A native Windows port needs a UTF-16 hand-off to `clip.exe`, or `SetClipboardData` through `x/sys/windows`, checked on Windows |
| M9 | **Release and upgrade**: `.goreleaser.yaml`, `scripts/install.sh`, `upgrade/upgrade.go`, `cmd/wake/upgrade.go` | `tar.gz` for darwin and linux; `install.sh` refuses any other `uname` | no Windows archive, no installer; `wake upgrade` reads only `tar.gz` and replaces the binary by `rename`-over, which Windows refuses for a running `.exe` | `.zip` archive, an `install.ps1`, and the replace-a-running-exe dance (rename the running file aside, move the new one in, delete the old one on next start) |
| M10 | **Terminal setup**: `termsetup/knowledge.go` `ConfigHome` | `$XDG_CONFIG_HOME`, else `$HOME/.config` | `HOME` is normally unset on Windows, so `filepath.Join("", ".config")` is the **relative** path `.config`: `wake setup-terminal` for Alacritty (which runs on Windows and reads `%APPDATA%\alacritty`) would write into the current directory. Windows Terminal is not a known terminal at all (no `WT_SESSION` detection), so the click report and the key advice are generic | resolve through `os.UserConfigDir`/`%APPDATA%`; add Windows Terminal to `termsetup` with the facts below |

### Minor and unverified

| # | Piece | Note |
|---|---|---|
| m1 | **Fleet names** (`daemon/fleet.go`, regexp `^[A-Za-z0-9_][A-Za-z0-9_-]*$`) | each fleet is a directory: `CON`, `NUL`, `AUX`, `COM1`… are not creatable on Windows, and names differing only in case collide (already true on macOS's default filesystem). Add a reserved-name list |
| m2 | **AF_UNIX on Windows** (`daemon/daemon.go` `listen`, `Dial`) | supported by Windows 10 1803+ and by Go's `net`. `maxSocketPath` 103 sits under Windows' 108. A socket file is a reparse point; Go fixed `os.Stat` on one to report `ModeSocket` (golang/go#33357), and Wake builds with Go 1.26, so `listen`'s stale-socket check should work. **Verify** `os.Remove` of a leftover one: a crashed daemon's socket file is never unlinked by the OS |
| m3 | **Signals** (`cmd/wake/main.go` `signal.NotifyContext(SIGINT, SIGTERM)`) | compiles. Windows has no SIGTERM to send, so "SIGTERM parks alike" is unreachable from outside; Go maps console close/logoff/shutdown to SIGTERM, which a *detached* daemon never receives. The socket's `FrameQuit` is the only stop path, which is the one that already matters |
| m4 | **Environment** (`core/process.go` `scrubbedEnv`, `agentEnv`) | compares variable names case-sensitively; Windows names are case-insensitive (`Path` vs `PATH`). Harmless for Wake's own all-caps names; note when porting |
| m5 | **Escape sequences** (`cmd/wake/shiftescape.go`, `ui/title.go`, `ui/kittyplace.go`, `killswitch.go`'s restore string) | Windows Terminal: bracketed paste (2004), focus (1004) and SGR mouse (1006) are reported supported (ucs-detect), Sixel yes, Kitty graphics no, Kitty keyboard no. **Verify**: XTWINOPS title stack `CSI 22;0t`/`23;0t` and XTSHIFTESCAPE `CSI > 1 s` (an unknown private-marker `s` could be read as save-cursor). The friend art already falls back to the half-block sprite when `TERM` is not Kitty's or Ghostty's, and `TERM` is normally unset on Windows. Legacy conhost needs Windows 10 1809+ for VT input and has no OSC 52 |
| m6 | **Keys Windows Terminal takes first** | its default `Alt+Enter` toggles fullscreen, so `⌥↵` never reaches Wake (`⌃J` is the other newline key); `Shift+click` bypasses mouse reporting for native selection, so the Shift-click-opens-below gesture has the same conflict it has in Linux terminals. **Verify** |
| m7 | **Claude's own Windows layout** | the docs say `~/.claude` is `%USERPROFILE%\.claude`, and `CLAUDE_CONFIG_DIR` moves the home-directory files; `~/.claude.json` holds OAuth and MCP state. Wake reads `os.UserHomeDir()` (`%USERPROFILE%`), so the same root. **Two platform-neutral gaps**: `daemon/discover.go`'s `ProjectsDir` ignores `CLAUDE_CONFIG_DIR` (only `workflowsave.go` honours it), and `slugOf` (every non-alphanumeric byte to `-`) is **unverified against how Claude names a project directory for `C:\…`**. The docs do not say; record a transcript on a real Windows box and check, never read the binary |
| m8 | **Claude on Windows** | per the setup docs, Git for Windows is recommended (Claude's Bash tool) and PowerShell is the fallback shell tool; the native installer needs no administrator rights. `wake`'s own checks (`core.ClaudeOnPath`, `claudeMissing`) point at the setup page, which is right |

### Test suite on Windows

- `GOOS=windows go vet ./...` stops at three packages whose **test files** do not type-check:
  `cmd/wake` and `internal/daemon` (helpers are defined only in `_unix_test.go` files) and
  `internal/ui` (five errors: `syscall.Kill` ×3 in `bang_test.go`, `Getrusage`).
  The other nine packages pass vet, so their tests could run on Windows unchanged.
- **548 of 6,203 test functions are Unix-only (9%)**: `cmd/wake` 290 of 634 (99 Unix-only test files, mostly pty
  screen tests; `creack/pty` is unsupported on Windows), `internal/daemon` 183 of 1,042, `internal/core` 56 of
  585, plus `upgrade` 8, `mcp` 6, `ui` 5. Eighteen test files name `sh`, `ps`, `kill`, `sleep` or `ping` (some are already among
  the Unix-only ones).
- The screen tests (`vt10x` over a real pty) are the product's layout and key proof. A Windows
  equivalent needs ConPTY (`CreatePseudoConsole`); **there is no Windows pty library in `go.mod`**.

## 2. Unix-shaped things with no build tag

Everything here compiles for Windows and behaves differently.

- **Paths.** Good: the tree uses `path/filepath` throughout (`path` appears only in `helpcontent.go`
  and `upgrade.go`) and `filepath.IsAbs` for every absolute-path fence (`rpc/paths.go`,
  `daemon/spawnconfig.go`, `mcp/spawndirs.go`). `os.UserHomeDir()` is `%USERPROFILE%`, so `~/.wake` is
  `%USERPROFILE%\.wake`. Not good: `ui` strings print `~/.claude/...` (`workflowsave.go`,
  `mcpmenuview.go`), `maxSocketPath` is a Unix-socket rule only, and `os.TempDir()`/`/tmp` are not
  used by production code (tests assume `/tmp` and short paths: the sun_path guard in `daemon`).
- **`HOME`.** Read directly only in `termsetup` (M10) and `demo/`; everything else goes through
  `os.UserHomeDir`.
- **`ps` parsing.** Four call sites, B1. The column formats (`lstart=`, `state=`) are BSD/procps
  specific and `LC_ALL=C TZ=UTC` is forced for them; none of it translates.
- **Shell assumptions.** `bangShell` (M2). `git` is invoked by name (`daemon/worktree.go`,
  `ui/completionindex.go`), which works wherever Git for Windows is on `PATH`; Wake's own
  `git worktree add` creates `<repo>\.wake\worktrees\<name>`, where Windows' 260-character path limit
  is a risk on deep checkouts.
- **Signals in plain files.** `syscall.SIGINT/SIGTERM` in `main.go` compile on Windows, behave as m3;
  `agentlauncher_unix.go` (`syscall.Kill`, `WaitStatus.Signaled`) is stubbed out.
- **File permissions.** `0o600`/`0o700` on the state, lock, log, park-book and friends files are
  accepted and **ignored** on Windows: the files get the parent directory's ACL. State under
  `%USERPROFILE%` is user-private by default, so this is only a note, but the "kept at 0600" claims in
  comments and `decisions.md` do not hold there.
- **Terminal sequences.** m5, m6.
- **Daemon log and `debug/` files.** Opened by the daemon and read by `wake` verbs: confirm they are
  opened with `FILE_SHARE_READ`/`FILE_SHARE_DELETE` (Go's `os.OpenFile` does both) so a removal does
  not fail.

## 3. WSL2

WSL2 runs the Linux binary, so the question is whether the Linux build is sound and what WSL adds.

- **Is Linux a supported platform today?** It is shipped (`.goreleaser.yaml` builds linux amd64 and
  arm64) and has Linux-specific files (`configwatch_linux.go` inotify, `netwatch_linux.go` netlink,
  `lease_pipe_linux.go`), but it is **never tested**: `make ci` runs on the maintainer's Mac and
  Actions is unfunded. The tests for the Linux watches are `_linux_test.go` files that no one runs.
- **Container run** (this audit; `golang:1.26`, linux/arm64, repo mounted read-only, uid 1000,
  2 CPUs, plain lane, no `-race`): see "Linux results" at the end of this note.
- **Known Linux/WSL gaps from reading the code:**
  - clipboard: `nativeCopy` had `pbcopy` and tmux only, so a Linux or WSL user got OSC 52 alone. Phase A
    (`fix/linux-wsl-phase-a`) adds `wl-copy`/`xclip`/`xsel`, which under WSLg should also reach Windows'
    clipboard (unconfirmed); `clip.exe` stays out (M8);
  - state and projects must stay on the Linux filesystem: `flock`, AF_UNIX sockets and inotify are
    unreliable on `/mnt/c` (DrvFs). `~/.wake` and `~/.claude` are in the Linux home by default, so this
    only bites a project directory on `/mnt/c`, where Claude's transcript slug is of a `/mnt/c/...` path;
  - Claude Code must be installed *inside* WSL; the Windows `claude.exe` on `PATH` through WSL's
    interop would run outside the distro's process tree (a different `~/.claude`) and should be refused
    or warned about (`core.ClaudeOnPath` could notice a `/mnt/c` resolution);
  - `ps` is procps on Linux, and the daemon's `ps`-based tests (liveness, sweep, `idsInUse`) pass in the
    container, so `lstart=` and the column parsing hold there.
- **WSL1** has no real `flock` semantics for sockets and a different process model: unsupported, say so.

## 4. Plan

### Phase A: document WSL2, and fix what Linux needs

1. Run the plain suite on Linux (done once here, below) and put it in front of every release: a
   `linux/arm64` container run is the cheapest gate this machine has (Docker Desktop is installed).
2. Fix what the run found (see "Linux results"): `install.sh`'s dash exit, the three macOS-shaped daemon
   tests (sun_path limit, the lease's close-on-exec, a test that needs a real `claude`), and the
   clipboard (`wl-copy`/`xclip`/`xsel` beside `pbcopy`; `clip.exe` left out, M8). **Built** on
   `fix/linux-wsl-phase-a`. Finish the one thing not learned: `cmd/wake`'s screen suite on Linux, from a
   plain clone.
3. A README section: "Windows: use WSL2 with Claude Code installed in the distro; state lives in the
   distro's home; Windows Terminal is the terminal." Add Windows Terminal to `wake setup-terminal`
   (key facts, click facts, `Alt+Enter`).
4. Teach `core.ClaudeOnPath` to say when `claude` resolves to a Windows binary under `/mnt/`.

No code in the daemon changes. This phase ships without a Windows machine.

### Phase B: a native port, piece by piece

Order is by what a Windows user needs for the first useful fleet, not by effort.

| Step | Piece | Mechanism | Risk / what cannot be tested without Windows |
|---|---|---|---|
| 1 | **Job Object per agent** (B2, replaces `procgroup`, `worktreeproc`, `bangproc` and the launcher) | `CreateJobObject`, `SetInformationJobObject(KILL_ON_JOB_CLOSE)`, start the child `CREATE_SUSPENDED`, `AssignProcessToJobObject`, then `NtResumeProcess` (Go's `os/exec` returns no thread handle) | the assign-after-start window if not suspended; nested jobs need Win 8+. **Design call for the owner:** `KILL_ON_JOB_CLOSE` also kills a crashed daemon's agents, where Unix leaves them for the next daemon's reaper to hand over (BUG-53). Sessions stay resumable from their transcripts, but the in-flight turn is lost. Either accept that on Windows or hold the job open from a tiny supervisor |
| 2 | **Detach + `CREATE_NO_WINDOW` everywhere** (B3) | `CreationFlags` on `fork`; one `hideWindow(cmd)` helper on every daemon `exec` | easy to miss one call site; a console flash is the symptom. Needs eyes on a real desktop |
| 3 | **Lock** (B4) | `LockFileEx` | fleet removal ordering; test needs two real processes |
| 4 | **Process table** (B1) | Toolhelp32 + `GetProcessTimes` + `NtQueryInformationProcess`; shrink to the Job's member list where the question is "is my agent's tree gone" | command-line access across integrity levels; start-time equality as the PID-reuse proof |
| 5 | **Terminal** (M1, M3, M5) | resize goroutine; a cancellable reader of Wake's own; `PeekNamedPipe`; `syncDir` no-op | **the highest risk.** All of it is behaviour of ConPTY, conhost and Windows Terminal; only real hardware settles it. Keep Wake out of PTY territory: this is reading a console, not emulating one |
| 6 | **`!cmd` shell, clipboard, config dirs** (M2, M8, M10) | Git Bash or PowerShell; a UTF-16 `clip.exe` hand-off or `SetClipboardData` (Phase A took Linux's tools and left Windows out); **`termsetup.ConfigHome`** (`$XDG_CONFIG_HOME`, else `$HOME/.config`, a relative `.config` when `HOME` is unset, as it normally is on Windows) through `os.UserConfigDir`/`%APPDATA%`, and Windows Terminal added to `termsetup` (Phase A left both) | the Bash-versus-PowerShell choice leaks into what the agent sees |
| 7 | **Watches** (M4) | `NotifyRouteChange2`, `ReadDirectoryChanges` | optional: the stubs already degrade gracefully, and they can ship last |
| 8 | **`/wake-name` and named-fleet removal** (M6) | forwarding file instead of a link | a design ruling, since it changes `fleetrename.go`'s contract |
| 9 | **Test lane** | un-tag the helpers that are portable (`cmd/wake`, `daemon` and `ui` test files fail to compile only on a few helpers); ConPTY for screen tests (`UserExistsError/conpty`-style or a hand-rolled `CreatePseudoConsole` wrapper) | a second, slow lane on a Windows runner; Actions is unfunded, so this lives on a Windows machine the owner has, or nowhere |

**Libraries.** `golang.org/x/sys` is already a direct dependency at v0.38.0, and its `windows`
package carries every call above: `CreateJobObject`, `SetInformationJobObject`,
`AssignProcessToJobObject`, `TerminateJobObject`, `LockFileEx`, `CreateToolhelp32Snapshot`,
`OpenProcess`, `GetProcessTimes`, `NtQueryInformationProcess`, `ReadDirectoryChanges`,
`NotifyRouteChange2`, `NotifyIpInterfaceChange`, `SetConsoleCtrlHandler`. **No new dependency is
needed for the product.** `charmbracelet/x/term`, `cancelreader` and `atotto/clipboard` already
have Windows implementations. Only the Windows pty test harness would add one.

**Non-negotiables this touches.** "Not a terminal emulator": the port reads a console, it does not
become one. "Cheap to leave open": no polling; each Windows watch is a kernel wait. "No parallel
implementations": every `_other.go` stub is *replaced* by a `_windows.go`, never added beside.
**Build tags** change shape: today `unix` vs `!unix`; a port makes it `unix`, `windows`, and a true
fallback, so `_other.go` files are renamed `_windows.go` and the `GOOS=windows go build` step in `make
ci` becomes a real test of them.

### Phase C: release

1. `.goreleaser.yaml`: add `windows` to `goos` (`amd64`, `arm64`), `format_overrides: zip` for it, and
   the `.exe` name (`binary: wake` gets it automatically).
2. `scripts/install.ps1` (checksum verify, `PATH` update) and a README line; the existing
   `install.sh` stays for Unix.
3. `wake upgrade` (`internal/upgrade`): read `.zip`, replace a running exe by rename-aside.
4. Do **not** publish before steps 1-5 of phase B hold on real hardware. A binary that starts, finds
   no process table and refuses to wake a session is worse than no binary: it reads as a product bug.
5. `docs/RELEASING.md`: a Windows smoke step (start, spawn, park, wake, quit, `wake stop`, no leftover
   processes) before the tag.

## 5. What cannot be known without Windows

- Whether resizes reach the UI at all (M1), whether VT input keeps window-size records readable.
- The quit stall (M3a) and the lone-⎋ behaviour (M3b) in each of Windows Terminal, conhost, VS Code's
  terminal and WezTerm.
- OSC 52, XTSHIFTESCAPE and the title stack in each host (m5).
- How Claude Code names a `C:\…` project directory in `~/.claude/projects` (m7), and whether its
  headless mode reads `\`-paths in `--add-dir`/`--worktree`-style flags as Wake sends them.
- `os.Stat` on an AF_UNIX socket file (m2), and Defender's effect on `daemon.sock` and the state files.
- Console windows flashing (B3), which only a desktop shows.

## Linux results

One plain-lane run (`go test`, no `-race`, no coverage) in a throwaway `golang:1.26` container: Go
1.26.10, linux/arm64, uid 1000, 2 CPUs, the worktree mounted read-only and the module cache read-only
with `GOPROXY=off`, output in a scratch directory. `go build ./...` and `GOOS=windows go build ./...`
were both green in it. The first attempt printed nothing because `go test` reports packages in list
order and `cmd/wake` (first, slowest) held everything back, so it was restarted package by package,
fastest first. The machine was at load 140-210 throughout. `cmd/wake` was stopped at the 15-minute
limit: **its result is not known** (see below).

| Package | Result | Time |
|---|---|---|
| `internal/version`, `notice`, `gitref`, `rpc`, `render`, `termsetup`, `mcp` | pass | seconds |
| `internal/ui` (3,521 test functions) | **pass** | 359 s |
| `internal/core` | 4 fail, all one cause, an artifact (below) | 60 s |
| `internal/upgrade` | 6 fail, **one real Linux bug** (below) | 1 s |
| `internal/daemon` (1,042 test functions) | 3 fail, none in a production path (below) | 161 s |
| `cmd/wake` (634 test functions, the pty screen suite) | not run to the end here; see the follow-up below | stopped at 3 min |

**The first Linux evidence the suite has is good**: the whole UI package and all but three daemon tests
pass on Linux, including the Linux-only watch files' neighbours. Nothing in the failing set is a
crash or a data-loss path.

1. **`scripts/install.sh` exits 2 under dash with no controlling terminal** (real, user-facing). Six
   `internal/upgrade` tests fail, each with the script printing `Installed wake 9.9.9 ...` and then
   stopping. The cause: `elif { : </dev/tty; } 2>/dev/null` is a redirection failure on a *special*
   builtin, which POSIX makes fatal to a non-interactive shell; dash (Debian's and Ubuntu's `/bin/sh`,
   so WSL's default distro) exits with status 2 where macOS's `sh` and bash do not. Reproduced in the
   container with `setsid -w sh -c '{ : </dev/tty; } 2>/dev/null; echo survived'`: dash exits 2, bash
   survives. The binary is installed, but the PATH advice and the "claude is not signed in" warning
   are skipped, and the exit status is non-zero, so a Dockerfile, CI job or `ssh host 'curl ... | sh'`
   install on Debian or Ubuntu looks failed. An interactive `curl | sh` has `/dev/tty` and is fine.
   The fix is one line (`true </dev/tty` in place of `:`, or a subshell).
2. **Four `internal/core` corpus tests** (`TestTheCorpusNamesNobodysHomeDirectory` and three siblings)
   fail with `git ls-files: exit status 128`: a worktree's `.git` is a file pointing at a gitdir that
   is not in the container. An artifact of this audit's mount, not a Linux defect; a plain clone mounted
   read-only would pass them.
3. **`TestMaxSocketPathIsWhereTheKernelActuallyStops`** fails: it asserts a 104-byte socket path cannot
   bind, which is darwin's limit; Linux's `sun_path` is 108, so it binds. `maxSocketPath` (103) is
   deliberately the smaller of the two, so production is right and the test is macOS-shaped.
4. **`TestClosingTheTestLeaseReclaimsAForkedDaemonAndItsAgent`** fails: "the daemon did not mark its
   lease descriptor close-on-exec". The test-parent lease (`lease_unix.go`) is test-support, active only
   when a test sets its environment variable. Not investigated further; not a user path.
5. **`TestAFreshDaemonOverATeamTaggedBookListsThoseTeams`** fails with "`claude` is not on your PATH":
   the test needs a real `claude` installed. It passes on the maintainer's Mac and will fail on any
   machine, runner or contributor box without one. A test-hygiene item (put the fake agent on `PATH`).

**What was not learned here** is answered by the follow-up below.

## Linux results, `cmd/wake` (follow-up, 2026-12-16)

The package this note could not finish, run on its own: PR #294's head `d6443545` (v0.1.20 plus Phase A), a **plain
`git clone`** of it (so `git ls-files` works and the corpus tests are not in the way), mounted read-only in a
throwaway `golang:1.26` linux/arm64 container, uid 1000, 2 CPUs, `go test ./cmd/wake -v -timeout 40m`, no `-race`.
It took 375 s: **1,124 tests and subtests ran, 1,117 passed, 7 failed, none skipped.** The real binary, a real pty and
`vt10x` work on Linux; the failures are two causes.

1. **`ECONNRESET` where macOS gives EOF (6 failures, one cause, a real Linux bug).** A daemon that is shutting down
   keeps its listener bound until it has finished, and the kernel completes new dials into the backlog; closing the
   listener last is what lets a waiting client leave. On macOS the queued connection then reads EOF. On Linux, closing a
   listening socket with unaccepted connections *resets* them, and the client reads
   `read: connection reset by peer`. `waitForHello` (`cmd/wake/attach.go`) treats only a clean EOF as "the daemon went
   away, start afresh" and returns any other read error as a failure, as does `stopFleet`'s read. What a Linux or WSL2
   user sees: `⌃Q⌃Q`, then `wake` again within the old daemon's shutdown window prints
   `wake: reading from the daemon: read frames: ... connection reset by peer` and exits, instead of waiting for the old
   daemon and starting a new one. Failing tests: the two unit tests that model it
   (`TestASilentListenerIsWaitedOutRatherThanTimedOut`, `TestStopAgainstADaemonThatIsAlreadyStoppingWaitsForIt`) and the four
   screen tests that quit and reopen (`TestQuitParksTheFleetAndTheNextRunComesBackAsItWasLeft`,
   `TestAnAgentMidTurnAtQuitComesBackAndIsToldToContinue`,
   `TestAnAgentOnSeveralTeamsKeepsItsBoxesThroughAParkAndAReopen`, `TestATeamChatIsNotRestoredWhenTheFleetReopens`), whose
   screens show that line. **Not fixed**: it is outside Phase A. The likely fix is small (treat `syscall.ECONNRESET`
   like EOF at those two reads) and the two unit tests already pin it.
2. **A colour test that needs `COLORTERM` (1 failure, an environment dependence).**
   `TestEveryCopyOfTheSelectedAgentIsLitAndTheCursorsIsBrighter` compares two shades of the accent. The macOS machine
   running the suite exports `COLORTERM=truecolor` and the harness passes the environment through; the container has
   none, so Wake draws in 256 colours, where the two shades map to one and the "brighter" cursor copy cannot be told
   apart. Re-run alone, it **fails without `COLORTERM` and passes with `COLORTERM=truecolor`**. Two follow-ups: pin
   `COLORTERM` in the harness so the test says what it needs, and ask whether the cursor's own copy is still
   distinguishable on a 256-colour terminal (macOS Terminal.app is one), which is a product question, not a Linux one.

**Both fixed, 2026-12-16 (`fix/linux-reset-on-reopen`).**

1. `rpc.ReadFrames` ends cleanly on `ECONNRESET`. Every socket read goes through it, so `waitForHello`, `stopFleet` and
   the rest read a reset as the vanished peer an EOF is, with no change at a call site. A bare-socket probe on both systems
   found the kernel difference wider than the two reads above: Linux also resets an *accepted* connection its peer closed
   over bytes it never read, and the daemon's own read of a client that closes holding frames it never read (a detaching
   window). Pinned by `internal/rpc/connreset_test.go`. On Linux the six tests pass 30 of 30 with it and fail without it.
   Two of them passed on one first run and failed 12 of 12 when repeated alone, so that run's pass was timing, not health.
2. The harness gives wake `COLORTERM=truecolor` and blanks `CI`, `NO_COLOR` and `CLICOLOR` (`screenColourEnv`), which
   termenv also reads to switch colour off. **A correction to the colour finding above:** the two levels are not two
   shades. They are one accent colour with and without the Faint attribute (`copyStyle`), written as the same bytes at 256
   colours and in true colour, and the test failed on Linux because its regex reads only true-colour foregrounds. Whether
   a terminal that ignores Faint (Terminal.app is unchecked) shows the cursor's copy apart from the others stays open, in
   `deferred.md`.

Nothing else in the package failed on Linux: the key, mouse, completion, card, sidebar, board, workflow and manager screens
all pass, and so do the tests that fork real daemons and agents.
