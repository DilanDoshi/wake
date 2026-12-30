package daemon

// The state helper: one claude, kept open while the fleet has a cloud agent, with
// Remote Control on so its /list-agents lists the account's cloud sessions as
// idle, running or waiting on their operator. A listing takes about 0.2 s, no
// model turn and no plan usage; a process per question would cost a start each.
//
// It is a ruled exception to "no process on a timer" (decisions.md, 2026-12-29):
// it exists only while a cloud row does, it is one process, it takes no model
// turn, and it ends with the last row and with the daemon. It runs with no tools
// and refuses a peer's message, because while Remote Control is on it is itself a
// session in the operator's Claude app.

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"sync"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	// cloudHelperDeadline bounds a listing and the helper's start: a healthy one
	// answers in a fraction of a second, so one past this is hung.
	cloudHelperDeadline = 10 * time.Second
	cloudHelperRequest  = "wake-cloud-remote"
	// cloudHelperAsks is how many listings one helper answers before it is replaced: a
	// local command's reply stays in the session's memory, so a helper asked every 5 s would
	// grow for as long as a window stays open.
	cloudHelperAsks = 360
	// cloudHelperOffWait is how long a helper being ended is given to turn Remote Control off.
	cloudHelperOffWait = 1500 * time.Millisecond
)

// cloudHelper is the process and the lines it printed.
type cloudHelper struct {
	mu    sync.Mutex
	cmd   *exec.Cmd
	stdin io.WriteCloser
	lines chan []byte
	done  chan struct{}
	asks  int
}

// rows asks the helper for the listing, starting it first if it is not running.
// Any failure ends the helper, so the next ask starts a fresh one.
func (h *cloudHelper) rows(ctx context.Context, start func(context.Context) (*exec.Cmd, error)) ([]core.CloudRow, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.cmd != nil && h.asks >= cloudHelperAsks {
		h.stopLocked() // worn out: the next listing starts a new one
	}
	if h.cmd == nil {
		h.asks = 0
		if err := h.startLocked(ctx, start); err != nil {
			h.stopLocked()
			return nil, err
		}
	}
	h.asks++
	rows, err := h.askLocked(ctx)
	if err != nil {
		h.stopLocked()
		return nil, err
	}
	return rows, nil
}

// startLocked starts the process and turns Remote Control on, waiting for claude's
// receipt so the first listing is the cloud's.
func (h *cloudHelper) startLocked(ctx context.Context, start func(context.Context) (*exec.Cmd, error)) error {
	cmd, err := start(ctx)
	if err != nil {
		return err
	}
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return fmt.Errorf("the cloud helper's input: %w", err)
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return fmt.Errorf("the cloud helper's output: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("could not start the cloud helper: %w", err)
	}
	h.cmd, h.stdin = cmd, stdin
	h.lines, h.done = make(chan []byte, 64), make(chan struct{})
	go h.read(out, h.lines, h.done)

	req, err := core.EncodeRemoteControl(cloudHelperRequest, core.CloudHelperName)
	if err != nil {
		return err
	}
	if _, err := stdin.Write(req); err != nil {
		return fmt.Errorf("the cloud helper's input: %w", err)
	}
	return h.awaitLocked(ctx, func(ev core.Event) (bool, error) {
		if ev.Kind != core.KindControlReceipt || ev.RequestID != cloudHelperRequest {
			return false, nil
		}
		if ev.Control != nil && ev.Control.Error != "" {
			return true, fmt.Errorf("claude would not turn Remote Control on, so cloud sessions cannot be listed: %s", ev.Control.Error)
		}
		return true, nil
	})
}

// askLocked sends one /list-agents and reads the local command's reply. A reply
// that ran a model turn ends the helper and is no listing: it was never to spend.
func (h *cloudHelper) askLocked(ctx context.Context) ([]core.CloudRow, error) {
	ask, err := core.EncodeUserMessage(slashPrefix+listAgentsVerb, nil, "", false)
	if err != nil {
		return nil, err
	}
	if _, err := h.stdin.Write(ask); err != nil {
		return nil, fmt.Errorf("the cloud helper's input: %w", err)
	}
	var rows []core.CloudRow
	err = h.awaitLocked(ctx, func(ev core.Event) (bool, error) {
		if ev.Kind != core.KindTurnEnd {
			return false, nil
		}
		if !ev.LocalCommand {
			return true, errModelTurn
		}
		var ok bool
		if rows, ok = core.CloudRowsFromListAgents(ev.Text); !ok {
			return true, errors.New("its listing is a shape this build cannot read")
		}
		return true, nil
	})
	return rows, err
}

// awaitLocked reads the helper's events until done says it has seen its answer, the
// deadline passes, the helper ends or ctx is cancelled.
func (h *cloudHelper) awaitLocked(ctx context.Context, done func(core.Event) (bool, error)) error {
	return h.awaitUntilLocked(ctx, cloudHelperDeadline, done)
}

// awaitUntilLocked is awaitLocked with its own bound.
func (h *cloudHelper) awaitUntilLocked(ctx context.Context, bound time.Duration, done func(core.Event) (bool, error)) error {
	timer := time.NewTimer(bound)
	defer timer.Stop()
	for {
		select {
		case line, open := <-h.lines:
			if !open {
				return errors.New("the cloud helper ended")
			}
			events, err := core.DecodeLine(line)
			if err != nil {
				continue // one unreadable line is not an unreadable helper
			}
			for _, ev := range events {
				if finished, err := done(ev); finished {
					return err
				}
			}
		case <-timer.C:
			return errors.New("the cloud helper did not answer in time")
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// read passes the helper's output lines on until it ends.
func (h *cloudHelper) read(out io.Reader, lines chan<- []byte, done chan<- struct{}) {
	defer close(done)
	defer close(lines)
	sc := bufio.NewScanner(out)
	sc.Buffer(make([]byte, 0, 64<<10), peersOutputBytes)
	for sc.Scan() {
		line := append([]byte(nil), sc.Bytes()...)
		select {
		case lines <- line:
		default: // nobody is asking and the buffer is full: the oldest news is stale
		}
	}
}

// stop ends the helper and what it started.
func (h *cloudHelper) stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.stopLocked()
}

func (h *cloudHelper) stopLocked() {
	if h.cmd == nil {
		return
	}
	h.turnOffLocked()
	if h.stdin != nil {
		_ = h.stdin.Close()
	}
	endGroup(h.cmd)
	if h.cmd.Process != nil {
		_ = h.cmd.Process.Kill()
	}
	_ = h.cmd.Wait()
	h.cmd, h.stdin, h.lines = nil, nil, nil
}

// turnOffLocked asks the helper to leave Remote Control, and waits a moment for it to: the
// session is listed in the Claude app while it is on, and a killed one stays listed for a while.
func (h *cloudHelper) turnOffLocked() {
	off, err := core.EncodeRemoteControlOff(cloudHelperRequest+"-off", core.CloudHelperName)
	if err != nil || h.stdin == nil || h.lines == nil {
		return
	}
	if _, err := h.stdin.Write(off); err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), cloudHelperOffWait)
	defer cancel()
	_ = h.awaitUntilLocked(ctx, cloudHelperOffWait, func(ev core.Event) (bool, error) {
		return ev.Kind == core.KindControlReceipt && ev.RequestID == cloudHelperRequest+"-off", nil
	})
}
