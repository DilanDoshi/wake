#!/usr/bin/env python3
"""Builds the landing site: the beat clips beside the claim each proves.

    python3 page.py /path/to/wake-landing

writes index.html (the story), features.html (the cards), keys.html (the shortcuts),
releases.html (the GitHub releases, rendered at build time), media/ (one
mp4 and one poster per beat), what a search engine reads first (robots.txt,
sitemap.xml) and the icons a browser asks for (favicon.svg and its PNGs, built
by favicon.py) into that checkout. --pages-only does all of it but the media; a
full run also removes the clips and posters no page links to any more.
The site is served under a CSP that allows same-origin media and no external
hosts but fonts, so clips are files beside the pages and the release notes are
baked in rather than fetched. Edit this file and pagecopy.py, cardcopy.py or keycopy.py, never the output.
"""

import html
import json
import os
import re
import subprocess
import sys
from typing import Callable

import favicon
from cardcopy import (
    CARD_GROUPS,
    FEATURES_EYEBROW,
    FEATURES_SUB,
    FEATURES_TITLE,
    Card,
)
from keycopy import KEYS_SUB, KEYS_TITLE
from pagecopy import (
    FRIENDS,
    FRIENDS_HEADING,
    FRIENDS_PROSE,
    META,
    POSTERS,
    SHARE_IMAGE,
    SHOTS,
    Friend,
    Cut,
    Shot,
)
from keyspage import KEYS_CSS, keys_body
from sitestyle import CSS, JS

HERE = os.path.dirname(os.path.abspath(__file__))
ROOT = os.path.dirname(HERE)
OUT = os.path.join(HERE, ".work", "out")
REPO = "DilanDoshi/wake"
GITHUB = "https://github.com/" + REPO
LATEST = GITHUB + "/releases/latest"
# Where the site is served: canonical links, the sitemap and the share image
# are absolute. Change it here when the site moves to its own domain.
SITE = "https://wake-landing-rouge.vercel.app"
INSTALL = (
    "curl -fsSL https://raw.githubusercontent.com/%s/main/scripts/install.sh | sh"
    % REPO
)
# goreleaser's default changelog, the shape RELEASING.md says not to repeat:
# shown folded, since it is a commit list rather than notes.
AUTO_CHANGELOG = "## Changelog"


# A recording may fall this many seconds short of a cut: VHS rounds a take's length.
CUT_TOLERANCE = 0.25


def run(args: list[str]) -> None:
    subprocess.run(args, check=True)


def poster_at(clip: str, dur: float) -> float:
    """Where in the cut clip its poster frame is taken: the frame pagecopy names for
    it, else three fifths in. A poster is all a visitor sees until the clip plays."""
    return POSTERS.get(clip, dur * 0.6)


def recorded_length(clip: str) -> float:
    """A recording's length in seconds, as ffprobe reads it."""
    out = subprocess.run(
        [
            "ffprobe",
            "-v",
            "error",
            "-show_entries",
            "format=duration",
            "-of",
            "csv=p=0",
            os.path.join(OUT, clip + ".mp4"),
        ],
        check=True,
        capture_output=True,
        text=True,
    ).stdout
    return float(out)


def clip_cuts() -> list:
    """Every cut of a clip a page plays beside its words: the home sections' and the cards'."""
    cards = [c.cut for _, _, group in CARD_GROUPS for c in group if c.cut]
    return [Cut(s.clip, s.start, s.dur) for s in SHOTS] + cards


def cuts() -> list:
    """Every cut the site carries: the clips and the friends."""
    return clip_cuts() + [Cut(f.clip, f.start, f.dur) for f in FRIENDS]


def short_cuts(length_of: Callable[[str], float]) -> list[str]:
    """The cuts a recording cannot cover: ffmpeg would write a short clip and no
    poster frame, or leave an old poster in place, and the page would not say."""
    problems = []
    for clip, start, dur in cuts():
        try:
            have = length_of(clip)
        except (FileNotFoundError, subprocess.CalledProcessError):
            problems.append(
                f"{clip}: no recording at {os.path.join(OUT, clip + '.mp4')}"
            )
            continue
        if start + dur > have + CUT_TOLERANCE:
            problems.append(
                f"{clip}: the cut wants {start + dur:.1f}s ({start} + {dur}) "
                f"but the recording is {have:.1f}s"
            )
    return problems


def encode(clip: str, start: float, dur: float, media: str, crop: str = "") -> int:
    """One clip and its poster frame, at the size it was filmed: a smaller copy
    is what a retina screen then blurs. Terminal video is mostly static, so it
    survives a low bitrate far better than camera footage would. crop, ffmpeg's
    w:h:x:y, cuts the friends' band out of the frame."""
    src = os.path.join(OUT, clip + ".mp4")
    dst = os.path.join(media, clip + ".mp4")
    run(
        [
            "ffmpeg",
            "-v",
            "error",
            "-ss",
            str(start),
            "-t",
            str(dur),
            "-i",
            src,
            *(["-vf", "crop=" + crop] if crop else []),
            "-an",
            "-c:v",
            "libx264",
            "-crf",
            "28",
            "-preset",
            "slow",
            "-pix_fmt",
            "yuv420p",
            "-movflags",
            "+faststart",
            "-y",
            dst,
        ]
    )
    poster = os.path.join(media, clip + ".jpg")
    run(
        [
            "ffmpeg",
            "-v",
            "error",
            "-ss",
            str(poster_at(clip, dur)),
            "-i",
            dst,
            "-frames:v",
            "1",
            # Only shown until the clip plays, and fetched with the page.
            "-vf",
            "scale=1920:-2",
            "-q:v",
            "5",
            "-y",
            poster,
        ]
    )
    return os.path.getsize(dst) + os.path.getsize(poster)


def shot_section(shot: Shot) -> str:
    return f"""
    <section id="{shot.clip}">
      <div class="attr"><span class="glyph">{shot.glyph}</span>{shot.who} <span class="lbl">&lt;&gt; {shot.label}</span></div>
      <h2>{shot.heading}</h2>
      <p>{shot.prose}</p>
      <figure>
        <div class="screen">
          <video muted loop playsinline preload="none" poster="media/{shot.clip}.jpg">
            <source src="media/{shot.clip}.mp4" type="video/mp4">
          </video>
        </div>
        <figcaption>Recorded from the real Wake running in a real terminal. Click to enlarge.</figcaption>
      </figure>
    </section>"""


def friend_figure(friend: Friend) -> str:
    width, height = friend.crop.split(":")[:2]
    return f"""
      <figure>
        <div class="screen">
          <video muted loop playsinline preload="none" poster="media/{friend.clip}.jpg" style="aspect-ratio:{width}/{height}">
            <source src="media/{friend.clip}.mp4" type="video/mp4">
          </video>
        </div>
        <figcaption>{friend.caption}</figcaption>
      </figure>"""


def friends_section() -> str:
    clips = "".join(friend_figure(f) for f in FRIENDS)
    return f"""
    <section id="friends">
      <div class="attr"><span class="glyph">·</span>friends <span class="lbl">&lt;&gt; on the usage bar</span></div>
      <h2>{FRIENDS_HEADING}</h2>
      <p>{FRIENDS_PROSE}</p>{clips}
    </section>"""


def breakable(command: str) -> str:
    """The command with a place to break after every path slash, so a long URL wraps inside
    its column; <wbr> adds no character, so a copy reads as written."""
    return re.sub(r"(?<=[^/])/(?=[^/])", "/<wbr>", command).replace("://", "://<wbr>")


def note(title: str, prose: str) -> str:
    return f"""
      <div class="note">
        <h3>{title}</h3>
        <p>{prose}</p>
      </div>"""


def nav(active: str) -> str:
    def link(href: str, label: str) -> str:
        cur = ' aria-current="page"' if href == active else ""
        return f'<a href="{href}"{cur}>{label}</a>'

    return f"""
<nav class="top"><div class="wrap">
  <a class="brand" href="index.html">WAKE</a>
  {link("features.html", "Features")}
  {link("releases.html", "Releases")}
  {link("keys.html", "Keys")}
  <a href="{GITHUB}">GitHub</a>
  <a class="dl" href="{LATEST}">Download</a>
</div></nav>"""


def url_of(active: str) -> str:
    """The URL Vercel's cleanUrls serves a page at, which is its canonical one."""
    return SITE + (
        "/" if active == "index.html" else "/" + active.removesuffix(".html")
    )


def software_ld() -> str:
    """The front page as schema.org's SoftwareApplication."""
    data = {
        "@context": "https://schema.org",
        "@type": "SoftwareApplication",
        "name": "Wake",
        "description": META["index.html"][1],
        "url": url_of("index.html"),
        "downloadUrl": LATEST,
        "applicationCategory": "DeveloperApplication",
        "operatingSystem": "macOS, Linux",
        "license": "https://www.apache.org/licenses/LICENSE-2.0",
        "offers": {"@type": "Offer", "price": "0", "priceCurrency": "USD"},
        "sameAs": [GITHUB],
    }
    return '<script type="application/ld+json">%s</script>' % json.dumps(data)


def page(active: str, body: str, head: str = "") -> str:
    title, description = (html.escape(s) for s in META[active])
    url = url_of(active)
    return f"""<!DOCTYPE html>
<html lang="en">
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>{title}</title>
<meta name="description" content="{description}">
<link rel="canonical" href="{url}">
<link rel="icon" href="favicon.svg" type="image/svg+xml" sizes="any">
<link rel="icon" href="favicon-32.png" type="image/png" sizes="32x32">
<link rel="icon" href="favicon-48.png" type="image/png" sizes="48x48">
<link rel="apple-touch-icon" href="apple-touch-icon.png">
<meta property="og:type" content="website">
<meta property="og:site_name" content="Wake">
<meta property="og:title" content="{title}">
<meta property="og:description" content="{description}">
<meta property="og:url" content="{url}">
<meta property="og:image" content="{SITE}/media/{SHARE_IMAGE}.jpg">
<meta property="og:image:alt" content="Wake's ⌃F finder over main chat: a few letters of a name and any agent in the fleet is one key away">
<meta name="twitter:card" content="summary_large_image">{head}
<link rel="preconnect" href="https://fonts.googleapis.com">
<link rel="preconnect" href="https://fonts.gstatic.com" crossorigin>
<link rel="stylesheet" href="https://fonts.googleapis.com/css2?family=Newsreader:ital,opsz,wght@0,6..72,300..600;1,6..72,300..500&family=JetBrains+Mono:wght@400;500;700&display=swap">
<style>{CSS}</style>
{nav(active)}
{body}
<footer class="wrap">
  <p class="mono" style="font-size:14px;color:var(--muted)"><a href="{GITHUB}">github.com/{REPO}</a></p>
  <p class="mono" style="font-size:12.5px;color:var(--muted);margin-top:14px">
    Wake is not affiliated with, endorsed by, or sponsored by Anthropic. Claude and
    Claude&nbsp;Code are trademarks of Anthropic.
  </p>
</footer>
<script>{JS}</script>
"""


def hero() -> str:
    return f"""
<header class="hero">
  <div class="wrap">
    <h1 class="mark">Wake</h1>
    <p class="thesis">A terminal for running a fleet of Claude&nbsp;Code sessions.</p>
    <p class="sub">Fifty agents is not fifty terminal tabs. Wake turns the fleet into one group chat:
      <code>@name</code> reaches one agent, <code>@team</code> a group and <code>@all</code> everyone.
      Team channels show one team's messages, a manager agent can act on the fleet for you, and the
      sidebar ranks agents by who needs you and marks the ones that are done. <code>⌃F</code> finds
      any agent from a few letters of its name, drag-to-place panes put agents where you want
      them, and any agent opens as a full conversation, drawn like Claude&nbsp;Code's. Wake V1 is out.</p>
    <div class="meta">
      <a class="pill" href="{LATEST}"><b>Download</b> — latest release&nbsp;→</a>
      <span class="pill req"><b>requires Claude&nbsp;Code</b> — installed and signed in</span>
      <span class="pill"><b>macOS and Linux</b> supported — Windows and others coming soon</span>
      <span class="pill"><b>Go</b> · Bubble&nbsp;Tea</span>
      <span class="pill">no screen-scraping — <b>structured JSON only</b></span>
      <span class="pill">stream-json over a <b>daemon socket</b></span>
    </div>
  </div>
</header>"""


def subhead(eyebrow: str, title: str, sub: str, extra: str = "") -> str:
    return f"""
<header class="subhead">
  <div class="wrap">
    <div class="attr"><span class="glyph">·</span>{eyebrow}</div>
    <h1 class="title">{title}</h1>
    <p class="sub">{sub}</p>{extra}
  </div>
</header>"""


def more_section() -> str:
    count = len(cuts())
    return f"""
  <section>
    <div class="attr"><span class="glyph">·</span>there's more <span class="lbl">&lt;&gt; {count} recordings in all</span></div>
    <h2>Everything else Wake does.</h2>
    <div class="cta">
      <a class="card" href="features.html"><h3>Features →</h3>
        <p>More of what Wake does, with a short clip under the ones that are easier to see than
           to read: questions, <code>!cmd</code>, team boxes, sidebar search, workflows, parking
           and resuming.</p></a>
      <a class="card" href="keys.html"><h3>Keys →</h3>
        <p>The main shortcuts for main chat and conversations, with a search: press a key to
           see what it does.</p></a>
      <a class="card" href="releases.html"><h3>Releases →</h3>
        <p>What changed in each version, newest first, straight from the release notes.</p></a>
    </div>
  </section>"""


def requirements_section() -> str:
    return f"""
  <section>
    <div class="attr"><span class="glyph">·</span>what you need <span class="lbl">&lt;&gt; before the first wake</span></div>
    <h2>Wake runs on your Claude&nbsp;Code.</h2>
    <p>Wake is not a model and not a service. Every agent is your own <code>claude</code> running
      headless, spawned and supervised by Wake — so Claude&nbsp;Code has to work from your terminal
      before Wake can do anything, and every turn bills to whatever plan or API key Claude&nbsp;Code
      is already using.</p>
    <div class="notes">{
        note(
            "Claude Code, signed in",
            "Installed, on your <code>PATH</code>, and authenticated — a Claude subscription or an "
            "API key that Claude&nbsp;Code accepts. Wake adds no model access of its own. "
            "<code>/login</code> inside main chat shows the auth status it found.",
        )
    }{
        note(
            "Platforms",
            "macOS and Linux are supported, on amd64 and arm64. Windows and other platforms are "
            "coming soon. Until then, Wake runs on a Windows machine inside WSL2, as the Linux "
            f'program it is there; <a href="{GITHUB}/blob/main/docs/user_manual/01-getting-started.md#windows-wsl2">'
            "the getting-started guide</a> says how.",
        )
    }{
        note(
            "Install",
            f'<code>{breakable(INSTALL)}</code> installs the <a href="{LATEST}">latest release</a> for macOS or '
            "Linux and puts <code>wake</code> on your <code>PATH</code>; <code>wake upgrade</code> keeps "
            "it current. Run <code>wake</code> in a project: a daemon starts and main chat opens "
            "with the manager alone — ask it for agents, or start one with <code>/new</code>.",
        )
    }{
        note(
            "Any terminal",
            "Wake is not a terminal multiplexer and needs nothing from your terminal beyond an ordinary session. "
            "<code>wake setup-terminal</code> teaches Ghostty, Kitty and Alacritty to send "
            "<code>⇧↵</code> as a newline and <code>⌘←</code>/<code>⌘→</code> as line start and "
            "end, which they cannot do unaided. It also says which clicks your terminal passes on to Wake "
            "(a click, a drag, Shift-click and Ctrl-click), and <code>wake setup-terminal --check-clicks</code> "
            "tests them: you click inside a box and it reports what arrived.",
        )
    }
    </div>
  </section>"""


def built_section() -> str:
    return f"""
  <section>
    <div class="attr"><span class="glyph">·</span>how it's built <span class="lbl">&lt;&gt; the parts that matter</span></div>
    <h2>The constraints are the design.</h2>
    <div class="notes">{
        note(
            "Never screen-scraped",
            "Every agent is a headless <code>claude</code> in stream-json mode with a Wake-assigned "
            "session id. All state arrives as structured JSON on stdout — nothing is read off a "
            "rendered screen.",
        )
    }{
        note(
            "One place reads Claude's output",
            "Only nine files in Wake are allowed to read Claude Code's JSON. Everything built on "
            "top of them sees Wake's own event type, and a test pins the list of those files so a "
            "tenth cannot be added quietly.",
        )
    }{
        note(
            "Cheap to leave open",
            "Wake does no work per frame that could be done once per change, and it never polls. "
            "A streamed answer is shown as a preview and recorded only when it finishes, because "
            "re-rendering every token measured 65 times the cost.",
        )
    }{
        note(
            "Wake owns almost no state",
            "Claude keeps the transcripts, and Wake reads one back when a conversation opens. Wake "
            "itself keeps only the list of agents, the parked sessions, team groups, "
            "the friend you picked and your message-time setting, so it can crash and lose nothing.",
        )
    }
    </div>
    <div class="disclosure">
      <p>Every frame here is the real binary in a real terminal — the daemon, main chat, the
        rendering and the wire protocol are all genuine, and the git branch in the status bar is a
        real branch. What is scripted is <em>what the models say</em>: the recordings drive a
        stand-in <code>claude</code> so takes are deterministic, cost nothing, and cannot leak
        anything from the machine that recorded them.</p>
    </div>
  </section>"""


def fetch_releases() -> list[dict]:
    """Every published release, notes rendered to HTML by GitHub itself."""
    raw = subprocess.run(
        [
            "gh",
            "api",
            "-H",
            "Accept: application/vnd.github.full+json",
            "repos/%s/releases" % REPO,
            "--paginate",
        ],
        check=True,
        capture_output=True,
        text=True,
    ).stdout
    return [r for r in json.loads(raw) if not r["draft"]]


def release_article(rel: dict, latest: bool) -> str:
    tag = html.escape(rel["tag_name"])
    date = rel["published_at"][:10]
    badge = ' <span class="badge">latest</span>' if latest else ""
    body = rel["body_html"]
    if (rel.get("body") or "").lstrip().startswith(AUTO_CHANGELOG):
        body = f"<details><summary>Commit list</summary>{body}</details>"
    return f"""
  <article class="release" id="{tag}">
    <div class="attr"><span class="glyph">·</span>{date}</div>
    <h2><a href="{html.escape(rel["html_url"])}">{tag}</a>{badge}</h2>
    <div class="rel-body">{body}</div>
  </article>"""


def write(path: str, text: str) -> None:
    with open(path, "w", encoding="utf-8") as fh:
        fh.write(text)


def write_bytes(path: str, data: bytes) -> None:
    with open(path, "wb") as fh:
        fh.write(data)


def write_releases(dest: str, rels: list[dict]) -> None:
    # GitHub's own "latest": the newest that is not a prerelease, as the Download link resolves.
    latest = next((r["tag_name"] for r in rels if not r["prerelease"]), None)
    articles = "".join(release_article(r, r["tag_name"] == latest) for r in rels)
    write(
        os.path.join(dest, "releases.html"),
        page(
            "releases.html",
            subhead(
                'releases <span class="lbl">&lt;&gt; newest first</span>',
                "What changed, version by version.",
                "Install the newest with the one-line installer, or run "
                "<code>wake upgrade</code> on an existing install.",
                f'<pre class="install"><code>{INSTALL}</code></pre>',
            )
            + f'<main class="wrap">{articles}</main>',
        ),
    )


def index_page() -> str:
    home = "".join(shot_section(s) for s in SHOTS) + friends_section()
    return page(
        "index.html",
        hero()
        + f'<main class="wrap">{home}{more_section()}{requirements_section()}{built_section()}</main>',
        software_ld(),
    )


def card_html(c: Card) -> str:
    """One feature: its title and words, and under them its small clip if it has one."""
    clip = anchor = ""
    if c.cut:
        anchor = f' id="{c.cut.clip}"'
        clip = f"""
        <figure class="mini">
          <div class="screen">
            <video muted loop playsinline preload="none" poster="media/{c.cut.clip}.jpg">
              <source src="media/{c.cut.clip}.mp4" type="video/mp4">
            </video>
          </div>
        </figure>"""
    return f"""
      <div class="feat"{anchor}>
        <h3>{c.title}</h3>
        <p>{c.prose}</p>{clip}
      </div>"""


def feature_group(slug: str, title: str, cards: list) -> str:
    body = "".join(card_html(c) for c in cards)
    return f"""
    <section id="{slug}">
      <h2>{title}</h2>
      <div class="fgrid">{body}
      </div>
    </section>"""


def features_page() -> str:
    groups = "".join(feature_group(*g) for g in CARD_GROUPS)
    return page(
        "features.html",
        subhead(FEATURES_EYEBROW, FEATURES_TITLE, FEATURES_SUB)
        + f'<main class="wrap">{groups}</main>',
    )


def keys_page() -> str:
    return page(
        "keys.html",
        subhead(
            'keys <span class="lbl">&lt;&gt; press one to find it</span>',
            KEYS_TITLE,
            KEYS_SUB,
        )
        + keys_body(),
        f"\n<style>{KEYS_CSS}</style>",
    )


def write_crawl_files(dest: str, icons: dict) -> None:
    """What a crawler reads before any page, and the icons a browser asks for."""
    urls = "".join(f"  <url><loc>{url_of(p)}</loc></url>\n" for p in META)
    write(
        os.path.join(dest, "sitemap.xml"),
        '<?xml version="1.0" encoding="UTF-8"?>\n'
        '<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">\n'
        f"{urls}</urlset>\n",
    )
    write(
        os.path.join(dest, "robots.txt"),
        f"User-agent: *\nAllow: /\n\nSitemap: {SITE}/sitemap.xml\n",
    )
    for name, data in icons.items():
        write_bytes(os.path.join(dest, name), data)


def encode_media(dest: str) -> int:
    """Every clip and poster into dest/media; the bytes written."""
    problems = short_cuts(recorded_length)
    if problems:
        sys.exit("recordings that do not cover their cuts:\n  " + "\n  ".join(problems))

    media = os.path.join(dest, "media")
    os.makedirs(media, exist_ok=True)
    total = 0
    for cut in clip_cuts():
        size = encode(cut.clip, cut.start, cut.dur, media)
        total += size
        print("  %-18s %7.1f KB" % (cut.clip, size / 1024))
    for friend in FRIENDS:
        size = encode(friend.clip, friend.start, friend.dur, media, friend.crop)
        total += size
        print("  %-18s %7.1f KB" % (friend.clip, size / 1024))
    return total


def wanted_media() -> set:
    """The file names a page links to: a clip and its poster, for every cut."""
    wanted = {cut.clip + ext for cut in cuts() for ext in (".mp4", ".jpg")}
    return wanted | {SHARE_IMAGE + ".jpg"}  # og:image, whichever clip leads


def prune_media(dest: str, keep: set) -> list:
    """Removes the clips and posters in dest/media no page links to, so a retired clip
    leaves the site; the names removed. Only .mp4 and .jpg files directly in media/ are
    candidates: nothing else, nothing below it and no link is touched."""
    media = os.path.join(dest, "media")
    if os.path.islink(media) or not os.path.isdir(media):
        return []
    gone = []
    for name in sorted(os.listdir(media)):
        path = os.path.join(media, name)
        if (
            name.endswith((".mp4", ".jpg"))
            and name not in keep
            and os.path.isfile(path)
            and not os.path.islink(path)
        ):
            os.remove(path)
            gone.append(name)
    return gone


USAGE = "usage: page.py <wake-landing checkout> [--releases-only | --pages-only]"


def parse_args(args: list) -> tuple:
    """(checkout, releases_only, pages_only), or an exit that says what was wrong."""
    flags = [a for a in args if a.startswith("--")]
    paths = [a for a in args if not a.startswith("--")]
    unknown = [a for a in flags if a not in ("--releases-only", "--pages-only")]
    if unknown:
        sys.exit("unknown option %s\n%s" % (unknown[0], USAGE))
    if "--releases-only" in flags and "--pages-only" in flags:
        sys.exit(
            "--pages-only and --releases-only are exclusive: one rewrites every page, the other releases.html alone"
        )
    if len(paths) != 1:
        sys.exit(USAGE)
    return paths[0], "--releases-only" in flags, "--pages-only" in flags


def build_icons() -> dict:
    try:
        return favicon.files(ROOT)
    except (OSError, ValueError) as err:
        sys.exit("cannot build the site's icon: %s" % err)


def main() -> None:
    # --releases-only: a release touches only releases.html, and the clips are not
    # re-encoded from whatever recordings this machine holds (docs/RELEASING.md).
    # --pages-only: every page and icon, for a change in a page's head or words
    # and not in a clip; the clips its pages link to must already be there.
    dest, releases_only, pages_only = parse_args(sys.argv[1:])
    if pages_only and not os.path.isdir(os.path.join(dest, "media")):
        sys.exit(
            "%s/media not found: --pages-only leaves the clips alone, so they must be there"
            % dest
        )
    # First, so an icon source that cannot be read, or a gh that is missing or
    # signed out, fails before any page is written.
    icons = {} if releases_only else build_icons()
    rels = fetch_releases()
    if releases_only:
        write_releases(dest, rels)
        print("releases: %s/releases.html — %d releases" % (dest, len(rels)))
        return

    total = 0 if pages_only else encode_media(dest)

    write(os.path.join(dest, "index.html"), index_page())
    write(os.path.join(dest, "features.html"), features_page())
    write(os.path.join(dest, "keys.html"), keys_page())
    write_releases(dest, rels)
    write_crawl_files(dest, icons)
    if not pages_only:
        for name in prune_media(dest, wanted_media()):
            print("  removed %s" % name)

    if pages_only:
        print("\npages only: %s — media untouched, %d releases" % (dest, len(rels)))
        return
    print(
        "\nsite: %s — %d beats, %.1f MB of media, %d releases"
        % (dest, len(cuts()), total / 1e6, len(rels))
    )


if __name__ == "__main__":
    main()
