package daemon

// Reading one transcript for a query, newest line first.
//
// Newest first because a hit is wanted newest first and a common word is found in
// its newest few: the read stops at a limit instead of decoding a file whole, and
// transcripts here run to a gigabyte. Decoding is what costs (about 14 ms a MB against a
// byte search's gigabyte a second), so a line is decoded only if it holds the query's
// longest JSON-plain run (searchQuery.prefilter), which no line a decode would match
// can lack; an oracle test holds the two to the same answers.

import (
	"bytes"
	"context"
	"errors"
	"io"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// searchBlock is how much of a transcript is read at a time, walking it back.
	searchBlock = 1 << 20

	// searchPerAgent is how many of an agent's newest matches a read keeps.
	searchPerAgent = 20
)

// reverseLines calls fn with each line of the file of size bytes, last first, until fn
// says stop or the file is read. A line longer than maxLine is dropped whole, as the
// conversation's own read drops it, and an empty one is not a line. It reads block bytes
// at a time from the end and holds at most a block and a line; a cancelled ctx ends it.
func reverseLines(ctx context.Context, ra io.ReaderAt, size int64, block, maxLine int, fn func(line []byte) bool) error {
	buf := make([]byte, block)
	carry := backLine{maxLine: maxLine, fn: fn}
	for end := size; end > 0; {
		if err := ctx.Err(); err != nil {
			return err
		}
		start := max(end-int64(block), 0)
		d := buf[:end-start]
		if n, err := ra.ReadAt(d, start); n < len(d) {
			return errors.Join(io.ErrUnexpectedEOF, err)
		}
		end = start
		if !carry.block(d) {
			return nil
		}
	}
	carry.first()
	return nil
}

// backLine is a read going back through a file: the end of a line whose start is in a block
// not yet read, and whether that line is past the longest kept.
type backLine struct {
	maxLine  int
	fn       func([]byte) bool
	tail     []byte
	skipping bool
}

// emit gives fn a line unless it is empty or too long, and says whether to go on.
func (c *backLine) emit(line []byte) bool {
	return len(line) == 0 || len(line) > c.maxLine || c.fn(line)
}

// carried is rest as the end of a line that began earlier, dropped if it is too long to keep.
func (c *backLine) carried(rest []byte, joined bool) {
	if joined {
		rest = append(bytes.Clone(rest), c.tail...)
	} else {
		rest = bytes.Clone(rest)
	}
	c.skipping = len(rest) > c.maxLine
	c.tail = rest
	if c.skipping {
		c.tail = nil
	}
}

// block folds the block d, which comes before every line given so far, and says whether fn
// asked to go on: the line that began after d's last newline is whole with what was carried,
// the lines inside d follow, and what is left before d's first newline is carried.
func (c *backLine) block(d []byte) bool {
	last := bytes.LastIndexByte(d, '\n')
	if last < 0 { // no line begins here: all of d is the middle of one
		if !c.skipping {
			c.carried(d, true)
		}
		return true
	}
	if !c.skipping {
		line := d[last+1:]
		if len(c.tail) > 0 {
			line = append(bytes.Clone(line), c.tail...)
		}
		if !c.emit(line) {
			return false
		}
	}
	rest := d[:last]
	for i := bytes.LastIndexByte(rest, '\n'); i >= 0; i = bytes.LastIndexByte(rest, '\n') {
		if !c.emit(rest[i+1:]) {
			return false
		}
		rest = rest[:i]
	}
	c.carried(rest, false)
	return true
}

// first gives the file's first line, which nothing precedes.
func (c *backLine) first() {
	if !c.skipping {
		c.emit(c.tail)
	}
}

// scanTranscript is the newest limit messages of the transcript in ra that hold the
// query, newest first, and whether it stopped at the limit with more of the file unread.
// A record skip names is not offered: a fork's copy of one its source holds. skip is asked
// only of a message that matches, and may be nil.
func scanTranscript(ctx context.Context, ra io.ReaderAt, size int64, q searchQuery, limit int, skip func(id string) bool) ([]rpc.SearchHit, bool, error) {
	pats := q.prefilter()
	var scratch []byte
	var hits []rpc.SearchHit
	capped, undecodable := false, 0
	err := reverseLines(ctx, ra, size, searchBlock, transcriptScanBytes, func(line []byte) bool {
		if len(hits) >= limit {
			capped = true
			return false
		}
		if pats != nil {
			if cap(scratch) < len(line) {
				scratch = make([]byte, len(line))
			}
			folded := scratch[:len(line)]
			foldASCII(folded, line)
			if !containsAny(folded, pats) {
				return true
			}
		}
		events, err := core.DecodeTranscriptLine(line)
		if err != nil {
			undecodable++
		}
		hit, ok, inherited := q.hitOf(events, skip)
		if inherited {
			return false // a fork's own records come after the copy it opens with: nothing older is its own
		}
		if ok {
			hits = append(hits, hit)
		}
		return true
	})
	if undecodable > 1 { // the newest line may be mid-write
		logf("wake: a search skipped %d transcript lines it could not decode", undecodable)
	}
	return hits, capped, err
}

func containsAny(line []byte, pats [][]byte) bool {
	for _, p := range pats {
		if bytes.Contains(line, p) {
			return true
		}
	}
	return false
}

// hitOf is the first message among the events of one record that holds the query, and
// whether it is one skip refuses (inherited). The events are the ones a conversation shows: a
// probe's, a daemon's own resume and a shell record are no message of anybody's.
func (q searchQuery) hitOf(events []core.Event, skip func(id string) bool) (hit rpc.SearchHit, ok, inherited bool) {
	for _, ev := range events {
		ev = resumedLine(ev)
		if !isProse(ev) || ev.Notice != "" || ev.MessageID == "" || ev.Text == core.ImagePlaceholder || probeLine(ev) {
			continue
		}
		snippet, spans, matched := q.match(ev.Text)
		switch {
		case !matched:
		case skip != nil && skip(ev.MessageID):
			return rpc.SearchHit{}, false, true
		default:
			kind := ev.Kind
			if rpc.ManagerSent(ev.MessageID) {
				kind = core.KindCrossSession // a message from the manager, drawn as a peer's, never as the operator's
			}
			return rpc.SearchHit{MessageID: ev.MessageID, Kind: kind, At: ev.At, Snippet: snippet, Spans: spans}, true, false
		}
	}
	return rpc.SearchHit{}, false, false
}
