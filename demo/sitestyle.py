"""The landing site's stylesheet and script, kept apart from the page builders in page.py."""

CSS = """
:root{
  --ground:#faf8f6; --surface:#fffdfc; --ink:#1a1614; --muted:#6f655f;
  --rule:#e8dfd9; --accent:#c2603f; --accent-soft:#f0d9cf; --shadow:24px 24px 0 -12px #efe6e0;
}
@media (prefers-color-scheme:dark){
  :root:not([data-theme="light"]){
    --ground:#141313; --surface:#1b1918; --ink:#f2efec; --muted:#9a918b;
    --rule:#2e2a28; --accent:#d77757; --accent-soft:#3a2620; --shadow:24px 24px 0 -12px #201d1b;
  }
}
:root[data-theme="dark"]{
  --ground:#141313; --surface:#1b1918; --ink:#f2efec; --muted:#9a918b;
  --rule:#2e2a28; --accent:#d77757; --accent-soft:#3a2620; --shadow:24px 24px 0 -12px #201d1b;
}

*{box-sizing:border-box}
html{scroll-padding-top:72px}
body{
  margin:0; background:var(--ground); color:var(--ink);
  font-family:Newsreader,Georgia,"Times New Roman",serif;
  font-size:19px; line-height:1.62; -webkit-font-smoothing:antialiased;
}
.mono{font-family:"JetBrains Mono",ui-monospace,SFMono-Regular,Menlo,monospace}
code{font-family:"JetBrains Mono",ui-monospace,Menlo,monospace;font-size:.86em;
  background:var(--accent-soft); color:var(--accent); padding:.1em .35em; border-radius:3px}

.wrap{max-width:1080px;margin:0 auto;padding:0 32px}

/* Nav ------------------------------------------------------------------- */
nav.top{position:sticky;top:0;z-index:5;border-bottom:1px solid var(--rule);
  background:color-mix(in srgb,var(--ground) 90%,transparent);backdrop-filter:blur(8px)}
nav.top .wrap{display:flex;align-items:center;gap:24px;height:58px;
  font-family:"JetBrains Mono",monospace;font-size:13px;letter-spacing:.04em}
nav.top a{color:var(--muted);text-decoration:none}
nav.top a:hover,nav.top a[aria-current]{color:var(--ink)}
nav.top .brand{color:var(--ink);font-weight:700;letter-spacing:.22em;margin-right:auto}
nav.top .dl{color:var(--ground);background:var(--accent);padding:6px 14px;border-radius:999px}
nav.top .dl:hover{color:var(--ground);filter:brightness(1.08)}

/* Hero ------------------------------------------------------------------ */
header.hero{padding:96px 0 56px;border-bottom:1px solid var(--rule)}
header.subhead{padding:80px 0 44px;border-bottom:1px solid var(--rule)}
.mark{font-family:"JetBrains Mono",monospace;font-weight:700;font-size:clamp(52px,8vw,86px);
  letter-spacing:.22em;margin:0 0 4px;text-transform:none}
.title{font-size:clamp(34px,4.6vw,54px);line-height:1.15;margin:0;font-weight:500;
  text-wrap:balance;max-width:22ch}
.thesis{font-size:clamp(22px,2.6vw,30px);line-height:1.34;max-width:22ch;margin:18px 0 0;
  text-wrap:balance;font-weight:400}
.sub{color:var(--muted);max-width:62ch;margin:22px 0 0}
.meta{display:flex;flex-wrap:wrap;gap:10px;margin-top:30px}
.pill{font-family:"JetBrains Mono",monospace;font-size:12.5px;letter-spacing:.06em;
  border:1px solid var(--rule);border-radius:999px;padding:6px 13px;color:var(--muted)}
.pill b{color:var(--accent);font-weight:500}
.pill.req{border-color:var(--accent);color:var(--ink)}
a.pill{text-decoration:none;background:var(--accent);border-color:var(--accent);color:var(--ground)}
a.pill b{color:inherit}

/* Sections -------------------------------------------------------------- */
section{padding:76px 0;border-bottom:1px solid var(--rule)}
.attr{font-family:"JetBrains Mono",monospace;font-size:13.5px;letter-spacing:.04em;
  color:var(--accent);margin-bottom:18px}
.attr .glyph{opacity:.85;margin-right:.5em}
.attr .lbl{color:var(--muted)}
h2{font-size:clamp(28px,3.4vw,40px);line-height:1.2;margin:0 0 16px;font-weight:500;
  text-wrap:balance;max-width:20ch}
section p{max-width:64ch;margin:0 0 30px;color:var(--ink)}

figure{margin:0}
.screen{position:relative;border:1px solid var(--rule);border-radius:10px;overflow:hidden;
  background:#141313;box-shadow:var(--shadow);
  /* Out of the reading column: prose wants ~65 characters, a 230-column
     terminal wants every pixel there is. Two measures, two widths. */
  width:min(1760px,94vw);margin-left:50%;transform:translateX(-50%);cursor:zoom-in}
.screen:fullscreen{width:100vw;border:0;border-radius:0;transform:none;margin:0;
  display:flex;align-items:center;background:#141313}
.screen:fullscreen video{max-height:100vh;object-fit:contain}
.screen video{display:block;width:100%;height:auto;aspect-ratio:2400/1320}
figcaption{max-width:64ch;font-family:"JetBrains Mono",monospace;font-size:12px;color:var(--muted);
  margin-top:12px;letter-spacing:.03em}

/* Cards ----------------------------------------------------------------- */
.cta{display:grid;grid-template-columns:repeat(auto-fit,minmax(280px,1fr));gap:24px;margin-top:28px}
.cta .card{display:block;border:1px solid var(--rule);border-radius:10px;padding:26px 28px;
  background:var(--surface);color:var(--ink);text-decoration:none;transition:border-color .15s,transform .15s}
.cta .card:hover,.cta .card:focus-visible{border-color:var(--accent);transform:translateY(-2px)}
.cta .card h3{font-family:"JetBrains Mono",monospace;font-size:14px;letter-spacing:.06em;
  color:var(--accent);margin:0 0 10px;font-weight:500}
.cta .card p{margin:0;font-size:17px;color:var(--muted)}

/* Build notes ----------------------------------------------------------- */
.notes{display:grid;grid-template-columns:repeat(auto-fit,minmax(268px,1fr));gap:34px;margin-top:34px}
.note h3{font-family:"JetBrains Mono",monospace;font-size:13px;letter-spacing:.05em;
  text-transform:uppercase;color:var(--accent);margin:0 0 10px;font-weight:500}
.note p{font-size:17px;color:var(--muted);margin:0;max-width:44ch}
.notes.dense{gap:26px 30px;margin-top:30px}
.notes.dense .note h3{text-transform:none;font-size:13.5px;margin-bottom:6px}
.notes.dense .note p{font-size:16px}
.note code{font-size:.8em}

/* The features page: groups of cards in two columns, a small clip under a few. */
.fgrid{display:grid;grid-template-columns:repeat(2,minmax(0,1fr));gap:46px 52px;margin-top:34px}
.feat h3{font-family:"JetBrains Mono",monospace;font-size:14px;letter-spacing:.04em;font-weight:500;
  margin:0 0 8px}
.feat p{font-size:17px;color:var(--muted);margin:0 0 18px;max-width:46ch}
.feat code{font-size:.8em}
.mini .screen:not(:fullscreen){width:100%;margin-left:0;transform:none;box-shadow:none}
@media (max-width:820px){ .fgrid{grid-template-columns:1fr;gap:38px} }

.disclosure{border-left:2px solid var(--accent);padding:4px 0 4px 20px;margin-top:44px}
.disclosure p{font-size:17px;color:var(--muted);max-width:66ch;margin:0}

/* Releases -------------------------------------------------------------- */
pre.install{margin:24px 0 0;max-width:100%;width:max-content;overflow-x:auto;padding:14px 18px;
  border:1px solid var(--rule);border-radius:8px;background:var(--surface);font-size:14px}
pre.install code{background:none;color:var(--ink);padding:0;font-size:inherit}
.release{padding:56px 0;border-bottom:1px solid var(--rule)}
.release h2 a{color:var(--ink);text-decoration:none;font-family:"JetBrains Mono",monospace;letter-spacing:.04em}
.release h2 a:hover{color:var(--accent)}
.badge{font-family:"JetBrains Mono",monospace;font-size:12px;letter-spacing:.08em;vertical-align:middle;
  margin-left:14px;padding:3px 10px;border-radius:999px;background:var(--accent-soft);color:var(--accent)}
.rel-body{max-width:72ch}
.rel-body h2{font-size:22px;margin:34px 0 10px;max-width:none}
.rel-body h3{font-size:19px;font-weight:600;margin:24px 0 6px}
.rel-body p,.rel-body li{font-size:17.5px}
.rel-body ul{padding-left:1.2em}
.rel-body li{margin:7px 0}
.rel-body a{color:var(--accent);text-decoration:none;border-bottom:1px solid var(--accent-soft)}
.rel-body pre{background:var(--surface);border:1px solid var(--rule);border-radius:6px;
  padding:14px 16px;overflow-x:auto;font-size:14px}
.rel-body pre code,.rel-body pre{color:var(--ink)}
.rel-body pre code{background:none;padding:0}
.rel-body .anchor,.rel-body .octicon{display:none}
.rel-body .markdown-heading{display:block}
.rel-body details summary{cursor:pointer;color:var(--muted);font-family:"JetBrains Mono",monospace;font-size:13px}

footer{padding:64px 0 96px}
footer p{max-width:66ch}
footer a,.note a,.sub a,.feat a{color:var(--accent);text-decoration:none;border-bottom:1px solid var(--accent-soft)}
footer a:hover,footer a:focus-visible,.note a:hover,.note a:focus-visible,.sub a:hover,.sub a:focus-visible,
.feat a:hover,.feat a:focus-visible{border-bottom-color:var(--accent)}
.note code,.feat code{overflow-wrap:anywhere}
:focus-visible{outline:2px solid var(--accent);outline-offset:3px}

@media (max-width:640px){ body{font-size:17.5px} section{padding:56px 0} .wrap{padding:0 20px}
  nav.top .wrap{gap:14px;font-size:12px} }
@media (max-width:420px){ nav.top .wrap{gap:9px;font-size:11px;padding:0 14px}
  nav.top .brand{letter-spacing:.12em} nav.top .dl{padding:5px 10px} }
@media (max-width:340px){ nav.top a[href$="/wake"]{display:none} }
@media (prefers-reduced-motion:reduce){ .screen video{outline:none} .cta .card{transition:none} }
"""

JS = """
// Play a clip only while it is on screen: a page of terminal recordings all
// decoding at once is real work on a laptop. preload="none" means a clip is not
// fetched at all until it is first scrolled to.
const vids = [...document.querySelectorAll('video')];
const reduce = matchMedia('(prefers-reduced-motion: reduce)').matches;
if (!reduce && 'IntersectionObserver' in window) {
  const io = new IntersectionObserver(es => es.forEach(e => {
    if (e.isIntersecting) { e.target.play().catch(() => {}); }
    else { e.target.pause(); }
  }), { threshold: 0.25 });
  vids.forEach(v => io.observe(v));
} else {
  vids.forEach(v => { v.controls = true; });
}

document.querySelectorAll('.screen').forEach(el => {
  el.addEventListener('click', () => {
    if (document.fullscreenElement) document.exitFullscreen();
    else if (el.requestFullscreen) el.requestFullscreen().catch(() => {});
  });
});
"""
