"""The keys page: the shortcuts as a static list, and the finder that filters it.

The list is complete HTML a reader sees with no JavaScript; the finder is hidden until a
script shows it. The words are keycopy.py's, the page frame is page.py's.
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
  display:flex;gap:20px;flex-wrap:wrap;align-items:center;min-height:20px}
.k-hint b{color:var(--accent);font-weight:500}
.k-cap{margin-left:auto;display:flex;gap:8px;align-items:center;cursor:pointer}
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
    <div class="k-hint"><span id="k-hint"></span><label class="k-cap"><input type="checkbox" id="k-capture" checked> Capture keys</label></div>
  </div>"""

NOTE = (
    "A browser keeps some keys for itself (on Windows and Linux, ⌃W and ⌃T), so this "
    "page cannot see them. Type a word such as “close” to find those."
)

KEYS_LOGIC_JS = r"""
const MODIFIER_KEYS = ["Control", "Alt", "Shift", "Meta"];
const NAMED = {
  Escape: "esc", Enter: "↵", ArrowUp: "↑", ArrowDown: "↓",
  ArrowLeft: "←", ArrowRight: "→", PageUp: "⇞", PageDown: "⇟",
};
const NAMED_KEYS = new Set(Object.values(NAMED));
const SYMBOLS = {
  BracketRight: "]", BracketLeft: "[", Backslash: "\\", Slash: "/",
  Period: ".", Comma: ",", Space: "space",
};
const SEQUENCE_MS = 1500;

// A letter or digit is what the key says (so a non-QWERTY layout reads right); only when
// event.key is no letter, as on a Mac with option held, does the key's position name it.
function labelOf(e) {
  if (NAMED[e.key]) return NAMED[e.key];
  if (typeof e.key === "string" && /^[a-z0-9]$/i.test(e.key)) return e.key.toUpperCase();
  const code = e.code || "";
  if (/^Key[A-Z]$/.test(code)) return code.slice(3);
  if (/^Digit[0-9]$/.test(code)) return code.slice(5);
  return SYMBOLS[code] || null;
}

// A chord is a named key, or any key held with ctrl or alt. A bare letter is text, and a
// command-key combination belongs to the browser.
function chordOf(e) {
  if (e.metaKey || MODIFIER_KEYS.includes(e.key)) return null;
  // Tab is never taken: capturing it would trap keyboard focus in the box.
  if (e.key === "Tab") return null;
  // AltGr (ctrl and alt together on Windows, the AltGraph state elsewhere) types a character
  // on many layouts. A Mac's Option-typed characters cannot be told from option keys by
  // event.key alone, so they are read as option keys.
  if ((e.ctrlKey && e.altKey) || (e.getModifierState && e.getModifierState("AltGraph"))) {
    return null;
  }
  const label = labelOf(e);
  if (!label) return null;
  if (!NAMED_KEYS.has(label) && !e.ctrlKey && !e.altKey) return null;
  return (e.ctrlKey ? "⌃" : "") + (e.altKey ? "⌥" : "") + (e.shiftKey ? "⇧" : "") + label;
}

// Every prefix, space-joined, of every way to press a row's key: what a second key may continue.
function buildPrefixes(groups) {
  const out = new Set();
  for (const [, rows] of groups) {
    for (const row of rows) {
      for (const seq of row.seqs) {
        for (let n = 1; n <= seq.length; n++) out.add(seq.slice(0, n).join(" "));
      }
    }
  }
  return out;
}

// One keydown: the next state and whether the page takes the key from the browser.
function step(state, e, nowMs, prefixes) {
  if (!state.capture) return { state, prevent: false };
  // Composing text with an input method: Enter, the arrows and Esc belong to the composition.
  if (e.isComposing || e.keyCode === 229) return { state, prevent: false };
  const chord = chordOf(e);
  // A chord the page has no row for (undo, view source, the address bar) is shown but left to the browser.
  if (e.repeat && chord) return { state, prevent: prefixes.has(chord) };
  if (e.key === "Backspace" && state.text === "" && state.chips.length) {
    return { state: { ...state, chips: state.chips.slice(0, -1) }, prevent: true };
  }
  if (!chord) return { state, prevent: false };
  const next = [...state.chips, chord];
  const continues = state.chips.length > 0 && nowMs - state.lastAt <= SEQUENCE_MS && prefixes.has(next.join(" "));
  const chips = continues ? next : [chord];
  return { state: { ...state, chips, text: "", lastAt: nowMs }, prevent: prefixes.has(chips.join(" ")) };
}

function typeText(state, text) {
  return { ...state, text, chips: text === "" ? state.chips : [] };
}

// "hit" a complete match, "partial" the start of a longer sequence, "all" nothing asked, null no match.
function stateOf(row, state) {
  if (state.chips.length) {
    let best = null;
    for (const seq of row.seqs) {
      if (state.chips.length > seq.length || !state.chips.every((c, i) => c === seq[i])) continue;
      if (state.chips.length === seq.length) return "hit";
      best = "partial";
    }
    return best;
  }
  const words = state.text.toLowerCase().split(/\s+/).filter(Boolean);
  if (!words.length) return "all";
  const hay = (row.name + " " + row.desc + " " + row.show.join(" ")).toLowerCase();
  return words.every((w) => hay.includes(w)) ? "hit" : null;
}

if (typeof module !== "undefined") {
  module.exports = { labelOf, chordOf, buildPrefixes, step, typeText, stateOf };
}
"""

KEYS_JS = r"""
(function () {
  const dataEl = document.getElementById("keys-data");
  const finder = document.querySelector(".k-finder");
  if (!dataEl || !finder) return;
  const groups = JSON.parse(dataEl.textContent);
  const prefixes = buildPrefixes(groups);
  const rows = groups.flatMap(([, list]) => list);
  const rowEls = [...document.querySelectorAll(".k-row")];
  const groupEls = [...document.querySelectorAll(".k-group")];
  const input = document.getElementById("k-input");
  const chipsEl = document.getElementById("k-chips");
  const clearBtn = document.getElementById("k-clear");
  const hint = document.getElementById("k-hint");
  const count = document.getElementById("k-count");
  const empty = document.getElementById("k-empty");
  const capture = document.getElementById("k-capture");
  const idleCount = count.textContent;
  let state = { chips: [], lastAt: 0, capture: true, text: "" };

  function hintText(filtering) {
    if (!state.capture) return "Key capture is off: keys type as normal.";
    if (state.chips.length) return "Keys you pressed. ⌫ removes the last one; another key starts over.";
    if (filtering) return "Matching names and descriptions.";
    return "Press a key such as ⌃F or esc, or type a word such as park, pane or send. ⇥ moves focus as usual; find it by name.";
  }

  function render() {
    chipsEl.replaceChildren(...state.chips.map((c) => {
      const chip = document.createElement("code");
      chip.textContent = c;
      return chip;
    }));
    input.placeholder = state.chips.length ? "" : "Press a key, or type what you want to do";
    const filtering = state.chips.length > 0 || state.text.trim() !== "";
    clearBtn.hidden = !filtering;
    let shown = 0;
    rowEls.forEach((el, i) => {
      const st = stateOf(rows[i], state);
      el.hidden = st === null;
      el.classList.toggle("hit", filtering && st === "hit");
      el.classList.toggle("partial", st === "partial");
      if (st !== null) shown++;
    });
    groupEls.forEach((g) => {
      g.hidden = ![...g.querySelectorAll(".k-row")].some((r) => !r.hidden);
    });
    const asked = state.chips.length ? state.chips.join(" ") : state.text.trim();
    count.textContent = filtering ? shown + (shown === 1 ? " shortcut" : " shortcuts") + " for " + asked : idleCount;
    empty.classList.toggle("show", filtering && shown === 0);
    empty.textContent = filtering && shown === 0 ? "No Wake shortcut for " + asked + "." : "";
    hint.textContent = hintText(filtering);
  }

  input.addEventListener("keydown", (e) => {
    const result = step(state, e, Date.now(), prefixes);
    state = result.state;
    if (result.prevent) e.preventDefault();
    if (input.value !== state.text) input.value = state.text;
    render();
  });
  input.addEventListener("input", () => {
    state = typeText(state, input.value);
    render();
  });
  clearBtn.addEventListener("click", (e) => {
    e.preventDefault();
    state = { ...state, chips: [], text: "" };
    input.value = "";
    render();
    input.focus();
  });
  capture.addEventListener("change", () => {
    state = { ...state, capture: capture.checked };
    render();
  });
  document.getElementById("k-box").addEventListener("click", () => input.focus());
  finder.hidden = false;
  render();
})();
"""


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
    """The groups as the finder reads them; every `<` is escaped so no row can end or reopen the script tag."""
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
    return json.dumps(data, ensure_ascii=False).replace("<", "\\u003c")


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
  <script>{KEYS_LOGIC_JS}{KEYS_JS}</script>
</main>"""
