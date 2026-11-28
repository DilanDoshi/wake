"""The keys page: the shortcuts as a static list, and the finder that filters it.

The list is complete HTML a reader sees with no JavaScript; the finder is hidden until a
script shows it. The words are pagecopy.py's, the page frame is page.py's.
"""

import html
import json

from keycopy import KEY_GROUPS

KEYS_CSS = """
.k-finder{position:sticky;top:58px;z-index:4;padding:18px 0 14px;border-bottom:1px solid var(--rule);
  background:color-mix(in srgb,var(--ground) 94%,transparent);backdrop-filter:blur(8px)}
.k-finder[hidden]{display:none}
.k-box{display:flex;align-items:center;gap:12px;border:1.5px solid var(--rule);background:var(--surface);
  border-radius:12px;padding:12px 16px;cursor:text}
.k-box:focus-within{border-color:var(--accent)}
.k-g{font-family:"JetBrains Mono",monospace;color:var(--muted)}
.k-chips{display:flex;gap:8px}
.k-chips code{font-size:19px;padding:.18em .55em;border-radius:5px}
.k-box input{flex:1;min-width:0;border:0;outline:0;background:transparent;font:inherit;font-size:19px;color:var(--ink)}
.k-x{font-family:"JetBrains Mono",monospace;font-size:12px;color:var(--muted);border:1px solid var(--rule);
  background:transparent;border-radius:999px;padding:3px 10px;cursor:pointer}
.k-hint{font-family:"JetBrains Mono",monospace;font-size:12.5px;color:var(--muted);margin-top:10px;
  display:flex;gap:20px;flex-wrap:wrap;min-height:20px}
.k-hint b{color:var(--accent);font-weight:500}
.k-count{font-family:"JetBrains Mono",monospace;font-size:12.5px;color:var(--muted);margin:26px 0 0}
.k-group{padding:30px 0 6px}
.k-group[hidden]{display:none}
.k-group h3{font-family:"JetBrains Mono",monospace;font-weight:400;font-size:13.5px;letter-spacing:.04em;
  color:var(--accent);margin:0 0 6px}
.k-group h3 .lbl{color:var(--muted)}
.k-row{display:grid;grid-template-columns:230px 1fr;gap:24px;padding:15px 12px;margin:0 -12px;
  border-top:1px solid var(--rule);align-items:baseline;border-radius:6px}
.k-row[hidden]{display:none}
.k-keys{display:flex;gap:8px;flex-wrap:wrap;align-items:baseline}
.k-or{font-family:"JetBrains Mono",monospace;font-size:12px;color:var(--muted)}
.k-what b{font-weight:500}
.k-what span{display:block;color:var(--muted);font-size:17px;line-height:1.5}
.k-row.hit{background:linear-gradient(90deg,var(--accent-soft),transparent 75%)}
.k-row.hit .k-keys code{background:var(--accent);color:var(--ground)}
.k-row.partial .k-keys code{outline:1px dashed var(--accent)}
.k-row.partial .k-what b::after{content:"  …keep pressing";font-family:"JetBrains Mono",monospace;
  font-weight:400;font-size:12px;color:var(--accent)}
.k-empty{display:none;margin:36px 0;padding:26px;border:1px dashed var(--rule);border-radius:12px;color:var(--muted)}
.k-empty.show{display:block}
.k-note{margin:34px 0 90px;color:var(--muted);font-size:16px;max-width:64ch}
@media(max-width:720px){.k-row{grid-template-columns:1fr;gap:6px}}
"""

FINDER = """
  <div class="k-finder" hidden>
    <label class="k-box" id="k-box">
      <span class="k-g">⌕</span>
      <span class="k-chips" id="k-chips"></span>
      <input id="k-input" type="text" autocomplete="off" spellcheck="false" placeholder="Press a key, or type what you want to do" aria-label="Find a Wake shortcut">
      <button class="k-x" id="k-clear" type="button" hidden>clear</button>
    </label>
    <div class="k-hint" id="k-hint"></div>
  </div>"""

NOTE = (
    "A browser keeps some keys for itself (on Windows and Linux, ⌃W and ⌃T), so this "
    "page cannot see them. Type a word such as “close” to find those."
)


def row_html(row) -> str:
    chips = '<span class="k-or">or</span>'.join(
        f"<code>{html.escape(chip)}</code>" for chip in row.show
    )
    return (
        f'<div class="k-row"><div class="k-keys">{chips}</div>'
        f'<div class="k-what"><b>{html.escape(row.name)}</b>'
        f"<span>{html.escape(row.desc)}</span></div></div>"
    )


def group_html(title: str, rows: list) -> str:
    body = "".join(row_html(row) for row in rows)
    return (
        f'<div class="k-group"><h3><span class="lbl">·</span> {html.escape(title)}</h3>'
        f"{body}</div>"
    )


def data_json() -> str:
    """The groups as the finder reads them; `</` is escaped so no row can end the script tag."""
    data = [
        [
            title,
            [
                {
                    "show": list(row.show),
                    "seqs": [list(seq) for seq in row.seqs],
                    "name": row.name,
                    "desc": row.desc,
                }
                for row in rows
            ],
        ]
        for title, rows in KEY_GROUPS
    ]
    return json.dumps(data, ensure_ascii=False).replace("</", "<\\/")


def keys_body() -> str:
    count = sum(len(rows) for _, rows in KEY_GROUPS)
    groups = "".join(group_html(title, rows) for title, rows in KEY_GROUPS)
    return f"""
<main class="wrap">{FINDER}
  <div class="k-count" id="k-count">{count} shortcuts, grouped by what they do</div>
  <div id="k-groups">{groups}</div>
  <div class="k-empty" id="k-empty"></div>
  <p class="k-note">{html.escape(NOTE)}</p>
  <script type="application/json" id="keys-data">{data_json()}</script>
</main>"""
