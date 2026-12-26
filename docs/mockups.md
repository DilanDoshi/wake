# Design mockups

How a Wake design question is put to the owner before it is built (the owner's 2026-12-23 ask: mockups are
real renders; the 2026-12-25 ask: keep the look of the `/model` and `/effort` page as the one to reuse).
`docs/mockups/template.html` is the page to copy. This file is the rules; the page is the look.

A mockup decides **what to build**. It is not a PR video: those follow CLAUDE.md's Git section and are recorded
live against the finished branch. A mockup is recorded against a throwaway prototype, before any of it is built.

## When a mockup is owed

- A design question whose answer the owner should pick: a new menu, a changed layout, a key, a wording that
  shows on screen, two ways of doing one thing. Send the mockups first and **wait for the owner's go**; build
  nothing in the meantime.
- Not owed: a bug fix, a change with nothing visible, or something CLAUDE.md or `decisions.md` already rules.
- Offer **two or three options** when there is a real choice, **one** with its open questions when there is
  not. Every option carries a one-line trade-off, and the page says which one you recommend.
- When the owner picks, the pick is a ruling: the PR that builds it writes it into `docs/notes/decisions.md`
  with its date, and CLAUDE.md's rule for the surface says "the owner's picks" with that date.

## The rule: real renders

A picture a person drew says nothing about whether the idea fits in 80 columns, survives a short pane, or
collides with a key. So every frame is **the real `wake` binary, drawn by VHS, in colour**, driving scripted
agents, with a throwaway prototype of the feature built into it. No hand-drawn boxes, no text sketches, no
frames edited in an image tool (cropping is the one edit).

1. **A detached worktree** for the prototype, inside the repo like every worktree
   (`.worktrees/<feature>-mock`), cut from the commit the feature would build on: `main`, or the open PR it waits
   on. **Nothing is committed or pushed.** The prototype may hard-code state, skip tests and fake a daemon's
   answer; none of it ships, and the real build starts again from a failing test. Keep its diff beside the
   page (`/tmp/wake-mockups/<feature>-prototype.diff`) so the build can be compared with what was shown.
2. **Scripted agents** (`demo/agent/claude`, put on `PATH` as `claude` through a shim directory, as
   `demo/setup.sh` does). A scenario writes what the agents say and which tools they run, so a take is
   repeatable and costs nothing. A scripted agent must answer a local command (`/model`, `/effort`) as a
   `<synthetic>`-model assistant frame, or Wake never confirms it. A scenario can draw a fake usage bar:
   write a minimal one for a take that has none to show.
3. **A scratch fleet, per take**: a fresh directory under `/tmp` for the socket, a scratch `HOME`, a neutral
   project directory such as `/tmp/harbor` (macOS prints it as `/private/tmp`; use whichever spelling the
   frame draws). **Never the owner's fleet**: unset `WAKE_SOCKET` inherited from the shell, then set the
   scratch one inside the tape, and never run a verb against the default socket. The fleet's name is the socket
   directory's name and is drawn on screen (`harbor` makes the manager `manager-harbor`), so name it for the
   product, not for a person.
4. **VHS `Screenshot`**, not a video, for a design still. Take each state at three sizes:
   - **wide**, about 200 columns and 55 rows (a full window with its sidebar);
   - **narrow**, about 80 columns, where most layouts break first;
   - **short**, about 15 rows, where a menu has to give up rows.
5. **Today and proposed, side by side**, for every option that changes something that exists. The
   "today" frame is a build of the same base without the prototype, doing the same thing.
6. **A shim for any outside tool** the feature calls. A fake `gh`, a browser opener or an editor is a shell
   script in a directory placed first on the take's `PATH`; it prints what the real one would and touches
   nothing.

## The tape

A take is a script: build once, then one tape per frame set. The shape that works:

```
Output "/tmp/wake-mockups/<feature>-kit/out/take.gif"
Set Shell bash
Set FontSize 16
Set Width 1800
Set Height 1000
Set Framerate 2
Hide
Type "export WAKE_SOCKET=/tmp/<scratch>/harbor/wake.sock HOME=/tmp/<scratch>/home PATH=/tmp/<scratch>/bin:$PATH" Enter
Type "wake" Enter
Wait+Screen@90s /ready/
Show
Screenshot "/tmp/wake-mockups/<feature>-kit/out/a1-wide-new.png"
Sleep 1s
```

- **Quote every path** in `Output` and `Screenshot`.
- **Wait for a word on the screen**, never a fixed sleep: `Wait+Screen@90s /re/`. The alternate screen leaves
  the cursor line without the word, so a plain `Wait` times out.
- **Set the shell** (`Set Shell bash`), or a login shell's own prompt and hooks shape the take.
- **Flip state inside the tape.** Under load a screenshot is written late and shows the end state, so a frame
  that needs the app in a state is made by putting it there inside `Hide` ... `Show`: a prototype-only silent
  slash command the tape types. A tape that is entirely inside `Hide` records no frames, so `Show` comes before
  the first `Screenshot`.
- **Framerate 2** for stills, `Sleep 1s` after each `Screenshot` and a trailing `Sleep`, so the last file lands
  before the take ends.
- **Name each still with a letter first** (`a1-wide-today.png`): VHS and the page builder sort by name.
- VHS 0.11 has no Home or End key; a frame needing the caret at a line's ends types the text so it ends there.
- Check what a frame means by eye. A frame that shows a different state from its caption is the commonest
  mistake and the one the owner cannot catch from a caption.

## The page

One self-contained HTML file: **`/tmp/wake-mockups/<feature>.html`**, the PNGs inlined as base64 so it opens
anywhere and moves in one piece, a click on a frame zooming it. Copy `docs/mockups/template.html`; it carries the
CSS, the click-to-zoom script and every block below. Sections, in this order:

1. **Title**: the feature in the owner's words, the command in `<code>`; under it one line saying the frames
   are real renders, of which base and what prototype, with nothing pushed.
2. **What is being decided**: a boxed list: the question, and the options by name.
3. **Each option**: a numbered `h2`, its frames (wide, narrow, short; today beside proposed), and a one-line
   **trade-off**. Frames get a caption saying what they show, and **one tag**, `today` or `new`.
4. **Recommendation**: your pick, numbered, with the reason.
5. **Open questions for you**: numbered, each answerable in a word, each with what its options cost.
6. **What is staged**: everything the frames fake, said plainly: scripted agents, a prototype-only command, a
   shim, a state flipped inside the tape, a place the prototype is worse than the real build would be.
7. **How these were made**: the base commit, the prototype's size and where its diff is, the window sizes, the
   checks run on the frames.

A page names the feature in its filename, and its kit (tapes, take script, shims, scenarios, `out/`) lives in
`/tmp/wake-mockups/<feature>-kit/`, so a later session can re-take one frame after a change of mind.

Build it with a short script, never by hand-pasting base64:

```python
import base64, html, pathlib

def img(path, alt=""):
    data = base64.b64encode(pathlib.Path(path).read_bytes()).decode()
    return f'<img src="data:image/png;base64,{data}" alt="{html.escape(alt)}">'

def fig(path, caption, alt=""):
    # caption is authored HTML; tags (today/new) and <code> belong in it
    return f"<figure>{img(path, alt)}<figcaption>{caption}</figcaption></figure>"
```

Crop a frame to the part that matters when the rest is chrome (a menu over a composer); a crop is a frame of the
same render, not a new one. Leave the full frame one click away by keeping the uncropped image for the zoom.

To check the page, serve it and look at it: `python3 -m http.server --bind 127.0.0.1 <a free port>` in the page's
directory (pick a port nothing holds; another session may have one), screenshot it in a browser, kill the server
by its own PID. A browser tool may refuse `file:` URLs, which is why it is served.

## The look

The page is dark, plain and quiet, so the frames carry it. It is the `/model` and `/effort` page's design
system, held in `docs/mockups/template.html`:

| Part | Rule |
|---|---|
| Page | background `#121212`, text `#d8d8d8`, system sans at 16 px / 1.55, one column at most 1240 px wide, 32 px of top padding |
| Headings | `h1` 28 px white; `h2` 21 px white with a `#2c2c2c` rule above and 48 px of space; `h3` 16 px `#e8e8e8` |
| Sub-line | `#9a9a9a`, under the title: what the frames are |
| Code and keys | 13.5 px mono on `#1f1f1f`, a `#2d2d2d` hairline, text `#e6c9bd` |
| Boxed note | `#171717`, a `#2d2d2d` hairline and a 3 px `#d77757` left edge: the idea in a few lines, and "what is being decided" |
| Frames | full width, a `#2a2a2a` hairline, 6 px corners; `figcaption` 14 px `#a8a8a8`; a click zooms to 2000 px and scrolls |
| Pairs | `grid2` (today beside new) or `grid3` (steps of a flow), 14 to 16 px gaps; a `grid3` frame does not zoom |
| Tags | a small uppercase mono chip before a caption: `today` on `#2b2b2b` / `#b9b9b9`, `new` on `#3b2218` / `#f0a98a` |
| Words | `.pick` green `#4eba65` for the recommendation, `.warn` amber `#ffc107` for what is worse in the prototype |
| Notes | `small` and `.note` 13.5 px `#8d8d8d`; tables 14 px with `#2c2c2c` borders and a `#1b1b1b` header row |
| Links | `#b1b9f9` |

Keep it that way: no web fonts, no scripts but the zoom, no network, no animation, no colours of your own. The
frames are the point; if the page needs a decoration to be readable, the captions are too thin.

Write for the owner reading in a few minutes: short sentences, the command in `<code>`, a caption that says what
to look at ("the ticked row is the agent's own"), no internal names for things the owner sees (say **main chat**,
not "the room").

## Privacy

A mockup page stays on the owner's machine, but its frames are made the same way as a PR's, and they can end up
in one. **Check every frame by eye and by OCR before the page goes out**:

- A home directory path with a real user name in it (macOS's or Linux's), user names, machine names, emails,
  account text.
- Usage figures and plan names: a real usage bar, a reset time, a spend figure. A frame that needs a usage bar
  uses the scripted one.
- Session names and directories from the owner's own transcripts. **Never the owner's fleet or transcripts on
  camera**: a picker that lists sessions (`/resume`, a peers menu) would list the real ones, so point it at a
  scratch copy or set `WAKE_PROJECTS` to a directory of made-up sessions.
- A raw Claude frame (`init` is an environment dump): never in a page, a doc or a comment.

An OCR pass over every PNG, then a grep for the things above, is cheap (`tesseract frame.png - | grep -Ei ...`
with the names that must not appear); do it on the final images, not an earlier take. A frame that fails is
re-taken, never blurred by hand.

Nothing from a page goes into the repo. A PNG, GIF or MP4 never lands on a feature branch; PR media goes to
the `pr-assets/<branch>` orphan branch (CLAUDE.md, Git).

## Before the page goes out

- [ ] The question and its options are on the page in the owner's words, with a trade-off each.
- [ ] Every frame is a real render at its three sizes, and today sits beside proposed.
- [ ] Every caption says what the frame shows, and the frame shows that.
- [ ] There is a recommendation, and numbered open questions answerable in a word.
- [ ] "What is staged" lists everything faked, and what is worse in the prototype than it would be built.
- [ ] Frames checked by eye and by OCR for paths, names, emails, account text and usage.
- [ ] Nothing pushed, nothing committed, no PNG in the repo; the prototype's diff is beside the page.
- [ ] The path of the page is in the message to the owner, with a one-line summary and the recommendation.

## Cleanup

- Remove the prototype's worktree (`git worktree remove`) once the owner has picked or dropped the idea; keep the
  **page**, its kit and the diff until the feature has merged (a later question reuses them).
- Stop only the processes you started, by PID: the daemon of a scratch fleet (its `wake stop` is against its own
  scratch socket only, after `wake status` there), the page server, a VHS leftover. Never by pattern.
- Delete what a browser tool dropped into the repo (screenshots in the repo root or a tool directory).
- Leave `/tmp/wake-mockups/` itself; it is the place the owner looks.
