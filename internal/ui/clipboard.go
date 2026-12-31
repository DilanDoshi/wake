package ui

// Putting a selection on the clipboard, in layers.
//
// The layers are Claude Code 2.1.232's, and so are its reasons: a native tool
// is the only one that works when the terminal is not listening, tmux has its
// own buffer worth filling, and OSC 52 is the only one that crosses an ssh
// connection. Matched against Claude Code rather than assumed - see the
// design doc's §2.

import (
	"context"
	"encoding/base64"
	"errors"
	"io"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	"github.com/DilanDoshi/wake/internal/notice"
)

// screenChunk is how much base64 goes in one DCS string under GNU screen,
// which truncates a long one rather than refusing it.
const screenChunk = 76

// copyTimeout bounds a clipboard subprocess. A pbcopy that never returns must
// not hold a goroutine for the life of the program.
const copyTimeout = 2 * time.Second

// copiedFormat confirms a copy in the notice slot (count is runes, not bytes);
// copiedNativeFailFormat is the same when the machine's clipboard tool errored
// - OSC 52 still carried the copy, so the tool failure rides along.
const (
	copiedFormat           = "copied %d chars to clipboard"
	copiedNativeFailFormat = "copied %d chars (system clipboard unavailable: %v)"
)

// copiedMsg is what a clipboard write produced: a sequence for the terminal,
// how many characters it carried, and whatever went wrong reaching the
// machine's own clipboard.
type copiedMsg struct {
	seq   string
	chars int
	err   error
	turn  uint64 // the copy's place in the order asked; see inOrder
}

// multiplexer names what sits between wake and the terminal, "" for nothing.
//
// It takes the lookup rather than reading the environment so a test can say
// what it wants without setting a process-wide variable.
func multiplexer(env func(string) string) string {
	switch {
	case env("TMUX") != "":
		return "tmux"
	case strings.HasPrefix(env("TERM"), "screen"):
		return "screen"
	default:
		return ""
	}
}

// clipboardSequence is the OSC 52 write, wrapped for whatever is in the way.
func clipboardSequence(text, mux string) string {
	switch mux {
	case "tmux":
		// tmux swallows an OSC it does not understand. A DCS passthrough with
		// the inner ESC doubled reaches the terminal underneath it.
		return "\x1bPtmux;\x1b" + ansi.SetSystemClipboard(text) + "\x1b\\"
	case "screen":
		return screenSequence(text)
	default:
		return ansi.SetSystemClipboard(text)
	}
}

// screenSequence is one OSC 52 split across as many DCS strings as it takes.
//
// The split continues a single sequence rather than emitting a complete one per
// chunk: several complete ones would set the clipboard once per chunk, each
// time to a fragment of the base64, and the last fragment would win.
func screenSequence(text string) string {
	b64 := base64.StdEncoding.EncodeToString([]byte(text))
	var b strings.Builder
	b.WriteString("\x1bP\x1b]52;c;")
	for i := 0; i < len(b64); i += screenChunk {
		if i > 0 {
			b.WriteString("\x1b\\\x1bP")
		}
		b.WriteString(b64[i:min(i+screenChunk, len(b64))])
	}
	b.WriteString("\x07\x1b\\")
	return b.String()
}

// copyToClipboard writes text everywhere it can reach, and is nil when there is
// nothing to write.
func copyToClipboard(text string) tea.Cmd {
	if text == "" {
		return nil
	}
	return copyWhenBuilt(func() string { return text })
}

// copyWhenBuilt is copyToClipboard for text built when the command runs rather
// than on the Update loop: a transcript copy re-renders the markdown it spans.
// Its turn is taken when asked, so copies still land in the order they were.
//
// The machine's own clipboard is a subprocess and happens here. The OSC 52
// sequence has to reach the terminal, which Bubble Tea owns, so it rides back
// on the message for App.update to hand to the writer.
func copyWhenBuilt(build func() string) tea.Cmd {
	turn := clipboardAsked.Add(1)
	return func() tea.Msg {
		text := build()
		if text == "" {
			return nil
		}
		var msg tea.Msg // nil when a newer copy wrote first, which Bubble Tea drops
		nativeOrder.write(turn, func() {
			msg = copiedMsg{
				seq:   clipboardSequence(text, multiplexer(os.Getenv)),
				chars: len([]rune(text)),
				err:   nativeCopy(text),
				turn:  turn,
			}
		})
		return msg
	}
}

// clipboardAsked numbers copies in the order they were asked for. Atomic, so
// asking never waits on a copy still writing - the asking is on the Update loop.
var clipboardAsked atomic.Uint64

// inOrder keeps overlapping writes in the order they were asked for - copies
// here, and friendsmenu.go's keeps of a chosen friend. A
// double-click's word and the triple-click's row a moment later are two commands
// running at once, and whichever finished last was what the clipboard kept. Each
// write runs under one lock, and one that finds a newer copy already written
// skips its own, so the newest request stays. The machine's clipboard and the
// terminal's OSC 52 are two writes, so each has its own.
type inOrder struct {
	mu      sync.Mutex
	written uint64
}

var nativeOrder, terminalOrder inOrder

// write runs f as copy turn, unless a newer copy has written.
func (o *inOrder) write(turn uint64, f func()) bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	if turn < o.written {
		return false
	}
	o.written = turn
	f()
	return true
}

// copied confirms a clipboard write, in one notice: notice keeps a single slot,
// so a separate error report would be overwritten unseen by the confirmation in
// the same Update. OSC 52 went out regardless, so the copy happened even when
// the subprocess failed - the confirmation stands and names the failure inline.
func (a App) copied(m copiedMsg) (tea.Model, tea.Cmd) {
	if m.err != nil {
		notice.Report(copiedNativeFailFormat, m.chars, m.err)
	} else {
		notice.Report(copiedFormat, m.chars)
	}
	return a, a.writeSequence(m.turn, m.seq)
}

// cleared drops a selection, which every keystroke does before doing its own
// job.
//
// Not "esc dismisses a selection": esc is how an operator stops a runaway
// agent, and a highlight left over from a copy two minutes ago swallowing that
// press is an agent that does not stop. The copy has already happened by then,
// so the highlight has nothing left to defend - the same reading as the card
// arm, where every input that is not the confirm takes it back.
func (a App) cleared() App {
	a.sel, a.selecting = selection{}, false
	return a
}

// WithOutput is the terminal Wake may write a clipboard sequence to. It must
// be the same writer Bubble Tea draws through - see cmd/wake/output.go.
func (a App) WithOutput(w io.Writer) App {
	a.out = w
	return a
}

// writeSequence puts an escape sequence on the terminal between frames.
//
// A Cmd rather than a write from Update because Update is the goroutine that
// renders; this, kittyplace.go's transmitFriends, title.go's writeTitle and
// ping.go's writePing are the package's only writes to the terminal that are not frames.
func (a App) writeSequence(turn uint64, seq string) tea.Cmd {
	if a.out == nil || seq == "" {
		return nil
	}
	out := a.out
	return func() tea.Msg {
		terminalOrder.write(turn, func() {
			if _, err := io.WriteString(out, seq); err != nil {
				notice.Report("clipboard: %v", err)
			}
		})
		return nil
	}
}

// nativeCopy fills the machine's own clipboard, and tmux's buffer beside it
// when there is one. Neither is fatal: OSC 52 is still on its way.
func nativeCopy(text string) error {
	var errs []error
	for _, argv := range nativeCommands(runtime.GOOS, os.Getenv, exec.LookPath) {
		errs = append(errs, run(text, argv[0], argv[1:]...))
	}
	return errors.Join(errs...)
}

// nativeCommands are the clipboard tools to run, in order: tmux's buffer under
// tmux, then the platform's own. On Linux (WSL2 with WSLg too) that is the tool
// for the session in use when installed, and none with no display (ssh, a
// console), where OSC 52 carries the copy. Windows has none: clip.exe reads the
// console's code page, not UTF-8 (decisions.md, 2026-12-16).
func nativeCommands(goos string, env func(string) string, look func(string) (string, error)) [][]string {
	var cmds [][]string
	if env("TMUX") != "" {
		cmds = append(cmds, []string{"tmux", "load-buffer", "-w", "-"})
	}
	switch goos {
	case "darwin":
		cmds = append(cmds, []string{"pbcopy"})
	case "linux":
		if argv := linuxClipboardTool(env, look); argv != nil {
			cmds = append(cmds, argv)
		}
	}
	return cmds
}

// linuxClipboardTool is the first installed tool whose display this session has.
func linuxClipboardTool(env func(string) string, look func(string) (string, error)) []string {
	for _, c := range []struct {
		display string
		argv    []string
	}{
		{"WAYLAND_DISPLAY", []string{"wl-copy", "--type", "text/plain"}}, // not sniffed: a JSON selection must paste as text
		{"DISPLAY", []string{"xclip", "-selection", "clipboard"}},
		{"DISPLAY", []string{"xsel", "--clipboard", "--input"}},
	} {
		if hasDisplayTool(env, look, c.display, c.argv[0]) {
			return c.argv
		}
	}
	return nil
}

// hasDisplayTool is whether this session has the display a clipboard tool
// serves (its environment variable is set) and the tool is installed. Reading
// the clipboard (clipboardimage.go) picks its tool by the same test.
func hasDisplayTool(env func(string) string, look func(string) (string, error), display, program string) bool {
	if env(display) == "" {
		return false
	}
	_, err := look(program)
	return err == nil
}

// run feeds text to a command's stdin, bounded so a clipboard tool that hangs
// cannot hold a goroutine for the life of the program.
func run(text, name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), copyTimeout)
	defer cancel()
	c := exec.CommandContext(ctx, name, args...)
	c.Stdin = strings.NewReader(text)
	return c.Run()
}
