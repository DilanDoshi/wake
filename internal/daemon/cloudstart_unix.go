//go:build unix

package daemon

// Starting a cloud session needs a terminal: `claude --cloud` refuses to run with
// its output piped (verified on 2.1.358), because a non-interactive run would
// silently ignore the flag. So the one command runs under a pty. This is a ruled
// exception to "no PTY" (the owner's OK, 2026-12-29, decisions.md): one command, no
// emulator, nothing drawn and nothing forwarded; its three lines are read and the
// process group is killed after a bound.
//
// Two questions claude asks first-time (trust this folder, upload this repository)
// are the operator's consent and are never answered here: the command waits on
// them, the bound ends it, and the refusal says to answer them once in a terminal.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/creack/pty"
)

// cloudStartDeadline bounds a start: it measured 2 s in a trusted folder. A var only so
// tests can compress it.
var cloudStartDeadline = 60 * time.Second

// ptyOutputBytes bounds what a start may print: three short lines and, before them,
// whatever a question draws.
const ptyOutputBytes = 64 << 10

// escapes are a terminal's colour and cursor codes, which claude writes to a pty.
var escapes = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]|\x1b\][^\x07]*\x07|\x1b[()][A-Za-z0-9]`)

func (c *claudeCloud) Start(ctx context.Context, dir string, cfg core.CloudStartConfig) (core.CloudStart, error) {
	if err := core.ClaudeOnPath(); err != nil {
		return core.CloudStart{}, err
	}
	ctx, cancel := c.s.boundedByDaemon(ctx, cloudStartDeadline)
	defer cancel()
	cmd := core.CloudStartCommand(ctx, dir, cfg)
	cmd.Env = append(cmd.Env, "TERM=xterm-256color")
	// pty.Start makes the child a session leader, whose group is its own: asking for
	// a group of its own as well is refused.
	if cmd.SysProcAttr != nil {
		cmd.SysProcAttr.Setpgid = false
	}
	tty, err := pty.StartWithSize(cmd, &pty.Winsize{Rows: 40, Cols: 120})
	if err != nil {
		return core.CloudStart{}, fmt.Errorf("could not start claude under a terminal: %w", err)
	}
	var out bytes.Buffer
	read := make(chan struct{})
	go func() { // ends when the child's side closes, which is when the process does
		defer close(read)
		_, _ = io.Copy(&out, io.LimitReader(tty, ptyOutputBytes))
	}()
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	select {
	case <-waited:
	case <-ctx.Done():
		_ = core.KillGroup(cmd.Process.Pid)
		<-waited
	}
	_ = tty.Close()
	<-read
	return startFromTerminal(out.String(), dir, ctx.Err())
}

// startFromTerminal reads the three lines out of what the terminal received, or
// says what claude was left waiting for.
func startFromTerminal(raw, dir string, ended error) (core.CloudStart, error) {
	text := strings.ReplaceAll(escapes.ReplaceAllString(raw, ""), "\r", "")
	start, err := core.CloudStartFromOutput(text)
	if err == nil {
		return start, nil
	}
	if errors.Is(ended, context.DeadlineExceeded) {
		return core.CloudStart{}, fmt.Errorf("claude --cloud did not finish in %v: it is probably asking a question only you may answer "+
			"(trust this folder, or upload this repository). Run `claude --cloud` once in %s in a terminal to read and answer it yourself: a yes there goes on to start a real "+
			"cloud session on your plan, and an upload question sends this repository to Anthropic, so answer no unless you mean it. It had said: %s",
			cloudStartDeadline, dir, tailOf(text))
	}
	return core.CloudStart{}, err
}
