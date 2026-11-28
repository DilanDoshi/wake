# BEAT 37 — mention one, and the chat follows. A draft that starts with `@omar` narrows the
# group chat to omar's conversation: his lines, every broadcast, what was said to him. Backspace
# the name and the chat widens again. `@priya …` sent narrows to priya and her answer lands in
# her conversation; the roster's cursor (⇧↓, sent as Ctrl+G through shiftkeys.py) and ↵ open
# it, and it is Claude Code's own: the session's commands advertised on its init frame. This
# replaces 07-grid and 12-filter on the site (07-grid's tape stays for build.sh's film);
# placing panes is 33-jump's and 34-drag's now.
Output .work/out/37-mention.mp4
Source .work/head.tape
Hide
Source .work/stage.tape
Type "@all we're adding per-key rate limiting to the gateway. maya take the middleware, omar the 429 state in the client, priya a --rate-limit flag, luca the changelog."
Enter
Sleep 12s
Show
Sleep 2s

# Narrow to omar. Held so the room visibly drops everybody else.
Type "@omar"
Sleep 3500ms

# Un-resolve the name and the room widens as you type.
Backspace 5
Sleep 1500ms

# Narrow to priya, then ask her something in her own conversation.
Type "@priya"
Sleep 3s
Type " does --rate-limit take a number or a plan name?"
Sleep 800ms
Enter
Sleep 6s

# Down the roster to priya, and open her conversation. The cursor starts on maya; 0.1.18's
# roster lists manager-harbor next, then priya (a dev take with three presses opened luca).
Ctrl+G
Sleep 500ms
Ctrl+G
Sleep 900ms
Enter
Sleep 3500ms

# The session's own commands, advertised on its init frame — not Wake's guesses.
Type "/co"
Sleep 3s
Backspace 3
Sleep 2s
