"""The keys the landing site lists, read from Wake's Go source (test_keys.py reads it again whenever the tests run).

Only *which keys exist* is read: the legend's glyphs, as favicon.py reads the banner's ring.
Their words are the site's own (keycopy.py). An unreadable source is an error, never a
fallback; test_keys.py holds the result to a golden.
"""

import os
import re

import favicon

LEGEND = os.path.join("internal", "ui", "legend.go")
COMPOSER = os.path.join("internal", "ui", "composer.go")
HELP = os.path.join("internal", "ui", "helpcontent.go")

# The newline keys come from a bubbles binding and the emergency exit is a literal in
# /wake-help, so neither is a legend entry: the page lists them by hand and check_pinned
# fails when the source stops naming them.
NEWLINE_KEYS = ["alt+enter", "ctrl+j"]
EMERGENCY_EXIT = '"⌃C⌃C"'


def legend_glyphs(source: str) -> list:
    """The glyph of every legendEntries entry, in order. An identifier resolves through
    the string constants the same source declares; anything else is an error."""
    # Every pattern here is anchored to a line start, so a `//` line can match none.
    src = source
    consts = dict(re.findall(r'(?m)^[ \t]*(\w+)\s*=\s*"([^"\n]*)"', src))
    body = re.search(r"(?ms)^var legendEntries = \[\]legendEntry\{\n(.*?)^\}", src)
    if not body:
        raise ValueError("legend.go declares no legendEntries")
    glyphs = []
    for first in re.findall(r"(?m)^[ \t]*\{[ \t]*([^,\n]+?)[ \t]*,", body.group(1)):
        if re.fullmatch(r'"[^"\n]*"', first):
            glyphs.append(first[1:-1])
        elif first in consts:
            glyphs.append(consts[first])
        else:
            raise ValueError(
                "legendEntries' first field %r is neither a string nor a constant legend.go declares"
                % first
            )
    if not glyphs:
        raise ValueError("legendEntries is empty")
    return glyphs


def read(root: str, rel: str) -> str:
    with open(os.path.join(root, rel), encoding="utf-8") as fh:
        return fh.read()


def check_pinned(root: str) -> None:
    """Raises ValueError unless the two keys outside the legend are still what the page says."""
    binding = re.search(
        r"InsertNewline\s*=\s*key\.NewBinding\(\s*key\.WithKeys\(([^)]*)\)",
        favicon.code(read(root, COMPOSER)),
    )
    if not binding or re.findall(r'"([^"]*)"', binding.group(1)) != NEWLINE_KEYS:
        raise ValueError(
            "composer.go's InsertNewline binding no longer names exactly %s"
            % ", ".join(NEWLINE_KEYS)
        )
    if EMERGENCY_EXIT not in favicon.code(read(root, HELP)):
        raise ValueError("helpcontent.go no longer lists %s" % EMERGENCY_EXIT)


def glyphs(root: str) -> list:
    """Every legend glyph, once the two keys beside it are known to be as the page lists them."""
    check_pinned(root)
    return legend_glyphs(read(root, LEGEND))
