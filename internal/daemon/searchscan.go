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
	var pending []byte // the end of a line that began in an earlier block
	skipping := false  // that line is longer than maxLine
	emit := func(line []byte) bool {
		return len(line) == 0 || len(line) > maxLine || fn(line)
	}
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
		last := bytes.LastIndexByte(d, '\n')
		if last < 0 { // no line begins here: all of d is the middle of one
			if !skipping {
				pending = append(bytes.Clone(d), pending...)
			}
			skipping = skipping || len(pending) > maxLine
			if skipping {
				pending = nil
			}
			continue
		}
		if !skipping { // the line that began after d's last newline is whole now
			line := d[last+1:]
			if len(pending) > 0 {
				line = append(bytes.Clone(line), pending...)
			}
			if !emit(line) {
				return nil
			}
		}
		rest := d[:last]
		for i := bytes.LastIndexByte(rest, '\n'); i >= 0; i = bytes.LastIndexByte(rest, '\n') {
			if !emit(rest[i+1:]) {
				return nil
			}
			rest = rest[:i]
		}
		pending, skipping = bytes.Clone(rest), len(rest) > maxLine
		if skipping {
			pending = nil
		}
	}
	if !skipping && len(pending) > 0 { // the first line of the file
		emit(pending)
	}
	return nil
}

// scanTranscript is the newest limit messages of the transcript in ra that hold the
// query, newest first, and whether it stopped at the limit with more of the file unread.
// A record skip names is not offered: a fork's copy of one its source holds. skip is asked
// only of a message that matches, and may be nil.
func scanTranscript(ctx context.Context, ra io.ReaderAt, size int64, q searchQuery, limit int, skip func(id string) bool) ([]rpc.SearchHit, bool, error) {
	pat := q.prefilter()
	var scratch []byte
	var hits []rpc.SearchHit
	capped, undecodable := false, 0
	err := reverseLines(ctx, ra, size, searchBlock, transcriptScanBytes, func(line []byte) bool {
		if len(hits) >= limit {
			capped = true
			return false
		}
		if pat != nil {
			if cap(scratch) < len(line) {
				scratch = make([]byte, len(line))
			}
			folded := scratch[:len(line)]
			foldASCII(folded, line)
			if !bytes.Contains(folded, pat) {
				return true
			}
		}
		events, err := core.DecodeTranscriptLine(line)
		if err != nil {
			undecodable++
		}
		if hit, ok := q.hitOf(events, skip); ok {
			hits = append(hits, hit)
		}
		return true
	})
	if undecodable > 0 {
		logf("wake: a search skipped %d transcript lines it could not decode", undecodable)
	}
	return hits, capped, err
}

// hitOf is the first message among the events of one record that holds the query. The
// events are the ones a conversation shows: a probe's, a daemon's own resume and a shell
// record are no message of anybody's.
func (q searchQuery) hitOf(events []core.Event, skip func(id string) bool) (rpc.SearchHit, bool) {
	for _, ev := range events {
		ev = resumedLine(ev)
		if !isProse(ev) || ev.Notice != "" || ev.MessageID == "" || probeLine(ev) {
			continue
		}
		snippet, spans, ok := q.match(ev.Text)
		if ok && (skip == nil || !skip(ev.MessageID)) {
			return rpc.SearchHit{MessageID: ev.MessageID, Kind: ev.Kind, At: ev.At, Snippet: snippet, Spans: spans}, true
		}
	}
	return rpc.SearchHit{}, false
}
