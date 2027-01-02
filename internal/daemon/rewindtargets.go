package daemon

// What a session could be rewound to: its active-branch user prompts, uuid
// and text, oldest first. FrameRewind's own RewindTarget and RewindLastSeen
// are a transcript message's own uuid, and core.Event carries neither - the
// UI has no other source for one, since only the daemon reads claude's disk.
// This reuses history.go's active-branch reconstruction rather than a second
// walk of the tree. The turns before a compaction are on that branch for history,
// but the picker reads it through Branch.Rewindable and starts at the compaction's
// boundary, as it always has (QA read claude as refusing an earlier one; unprobed).

import (
	"bufio"
	"errors"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// sendRewindTargets answers one client's FrameRewindTargets.
//
// Read on the connection's own goroutine rather than handed to an agent, for
// sendHistory's own reason: there may be no agent, and the file is claude's
// rather than Wake's.
func (s *server) sendRewindTargets(c *client, id string) {
	targets, tip, err := RewindTargets(s.transcriptID(id))
	if err != nil {
		c.enqueue(errorFrame(id, "could not read that conversation's transcript: "+err.Error()))
		return
	}
	c.enqueue(rpc.Frame{Kind: rpc.FrameRewindTargetsReply, SessionID: id, RewindTargets: targets, RewindLastSeen: tip})
}

// RewindTargets is one session's active-branch user prompts, oldest first, and the
// tip a FrameRewind's RewindLastSeen wants: the newest active turn claude knows of,
// which is a prompt, one it started itself (a loop's wakeup), a message it took up
// mid-turn or a local command (/model, /rename). Declared as the prompt before one, a rewind is refused as an
// "unseen later turn" (2.1.329, 2.1.347).
//
// An id with no transcript is not an error, on History's own terms: a
// session that has never taken a turn has nothing to rewind to, and the
// caller draws an empty list, which is what it would have drawn anyway.
//
// Two passes over the file, exactly as History takes: the first reconstructs
// the active branch from tree structure alone, the second reads the user
// lines the first pass kept.
func RewindTargets(id string) ([]rpc.RewindTarget, string, error) {
	path, ok := transcriptPath(id)
	if !ok {
		return nil, "", nil
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = f.Close() }()

	branch, err := activeBranchOf(f)
	if err != nil {
		return nil, "", err
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, "", err
	}
	return livePrompts(f, branch)
}

// rewindTargetsMax bounds how many prompts one reply carries: the tail, not
// the whole active branch. history.go's own reasoning - an unbounded reply
// can approach rpc's 16MB frame cap - applies here too, and the picker only
// ever shows recent prompts, so the newest rewindTargetsMax is what a caller
// can use regardless of how long the conversation has run.
const rewindTargetsMax = 100

// livePrompts collects the active branch's user prompts, in file order,
// tail-bounded at rewindTargetsMax. A line whose tree node is off the active
// branch is a rewound turn and is skipped whole - its content is never
// decoded - on liveHistory's own terms.
//
// A ring rather than everything-then-slice, liveHistory's own reason: memory
// stays proportional to the bound rather than to the whole active branch.
func livePrompts(r io.Reader, branch core.Branch) ([]rpc.RewindTarget, string, error) {
	ring := make([]rpc.RewindTarget, 0, rewindTargetsMax)
	var tip string
	br := bufio.NewReaderSize(r, 64*1024)
	for {
		line, err := readTranscriptLine(br)
		if len(line) > 0 {
			if t, started, ok := promptTarget(line, branch); ok {
				tip = t.UUID
				if !started {
					ring = append(ring, t)
					if len(ring) > rewindTargetsMax {
						// Trimmed from the front, which is what keeps this the tail.
						ring = ring[1:]
					}
				}
			} else if cmd, ok := localCommandTip(line, branch); ok {
				tip = cmd
			}
		}
		if err != nil {
			if errors.Is(err, io.EOF) {
				return ring, tip, nil
			}
			return nil, "", err
		}
	}
}

// promptTarget is one line's rewind target, or false for a line that is not
// a genuine typed prompt on the active branch: no tree node, a node off the
// branch, or a line whose decoded events carry no genuine typed text.
//
// Which line is a "user" turn is never spelled here - DecodeTranscriptLine
// only ever produces a core.KindUserText event for a line Claude's own wire
// called "user", so filtering on that Wake-native kind is the airlock's own
// answer rather than a second copy of its vocabulary. An event carrying a
// Notice (Claude's own "[Request interrupted by user]" marker resolves to
// one) or one that is Echoed is on-disk chatter rather than something typed.
// An Absorbed one was typed, but claude stored it as an attachment taken up
// mid-turn, and rewinding to one is unrecorded: it is no target, and is a turn
// claude counts, so its uuid is the tip.
//
// A turn claude started itself (a loop's wakeup) is no prompt and offers no target,
// but it is a turn claude knows of: started is true and only its uuid is set, for
// the tip. So is a message the manager sent: the operator typed none of it, and
// claude counts it. A turn it started for a task notification or an isMeta wakeup is not
// (Event.Uncounted): no recording shows claude counts one, so the tip stays where it was.
func promptTarget(line []byte, branch core.Branch) (t rpc.RewindTarget, started, ok bool) {
	node, ok := core.DecodeTranscriptNode(line)
	if !ok || !branch.Rewindable(node.UUID) {
		return rpc.RewindTarget{}, false, false
	}
	events, err := core.DecodeTranscriptLine(line)
	if err != nil {
		logf("wake: an active-branch prompt could not be decoded: %v", err)
		return rpc.RewindTarget{}, false, false
	}
	if slices.ContainsFunc(events, core.Event.CountedStart) || rpc.ManagerSent(node.UUID) {
		return rpc.RewindTarget{UUID: node.UUID}, true, true
	}
	var text strings.Builder
	absorbed := false
	for _, ev := range events {
		absorbed = absorbed || ev.Absorbed
		if ev.Kind != core.KindUserText || ev.Notice != "" || ev.Echoed || ev.Absorbed {
			continue
		}
		if text.Len() > 0 {
			text.WriteByte('\n')
		}
		text.WriteString(ev.Text)
	}
	if text.Len() == 0 {
		if absorbed { // a turn claude counts, with no target: the tip only
			return rpc.RewindTarget{UUID: node.UUID}, true, true
		}
		return rpc.RewindTarget{}, false, false
	}
	return rpc.RewindTarget{UUID: node.UUID, Text: text.String()}, false, true
}

// localCommandTip is the uuid of a built-in local command's invocation on the
// active branch: no prompt and no target, but a turn claude counts, so a rewind
// that declares an earlier tip is refused as an "unseen later turn" (2.1.347).
func localCommandTip(line []byte, branch core.Branch) (string, bool) {
	if !core.IsLocalCommandRecord(line) {
		return "", false
	}
	node, ok := core.DecodeTranscriptNode(line)
	return node.UUID, ok && branch.Rewindable(node.UUID)
}
