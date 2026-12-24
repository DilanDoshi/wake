package daemon

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math/rand"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"unicode/utf16"

	"github.com/DilanDoshi/wake/internal/core"
)

// countingReaderAt counts the bytes a read took off the file.
type countingReaderAt struct {
	ra   io.ReaderAt
	read atomic.Int64
}

func (c *countingReaderAt) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.ra.ReadAt(p, off)
	c.read.Add(int64(n))
	return n, err
}

func forwardLines(content string, maxLine int) []string {
	var out []string
	for _, l := range strings.Split(content, "\n") {
		if l != "" && len(l) <= maxLine {
			out = append(out, l)
		}
	}
	return out
}

func TestReverseLinesIsTheForwardLinesBackwards(t *testing.T) {
	rng := rand.New(rand.NewSource(11))
	const maxLine = 50
	for trial := range 400 {
		var b strings.Builder
		for range rng.Intn(30) {
			n := rng.Intn(40)
			if rng.Intn(8) == 0 {
				n = maxLine + 1 + rng.Intn(80) // a line the reader drops, as history does
			}
			for range n {
				b.WriteByte(byte('a' + rng.Intn(26)))
			}
			if rng.Intn(10) != 0 { // sometimes an empty line, sometimes none
				b.WriteByte('\n')
			}
		}
		content := b.String()
		want := forwardLines(content, maxLine)
		slices.Reverse(want)

		var got []string
		block := 1 + rng.Intn(70)
		err := reverseLines(context.Background(), bytes.NewReader([]byte(content)), int64(len(content)), block, maxLine, func(line []byte) bool {
			got = append(got, string(line))
			return true
		})
		if err != nil || strings.Join(got, "\n") != strings.Join(want, "\n") {
			t.Fatalf("trial %d (block %d): got %q want %q err %v\ncontent %q", trial, block, got, want, err, content)
		}
	}
}

// A line a gigabyte long is dropped, and never held: what is carried between blocks stays within the
// longest line kept, whatever the file holds.
func TestAReadGoingBackNeverCarriesMoreThanTheLongestLineItKeeps(t *testing.T) {
	const maxLine = 50
	c := backLine{maxLine: maxLine, fn: func([]byte) bool { return true }}
	middle := bytes.Repeat([]byte("x"), 30) // thirty bytes of one line's middle, forty times over
	for i := range 40 {
		c.block(middle)
		if len(c.tail) > maxLine {
			t.Fatalf("after %d blocks of one line %d bytes are carried, more than the %d a line may be", i+1, len(c.tail), maxLine)
		}
	}
	c.block([]byte("ab\n")) // the line's start: the whole line is dropped
	if c.skipping || len(c.tail) > maxLine {
		t.Errorf("after the long line's start skipping=%v with %d bytes carried", c.skipping, len(c.tail))
	}
}

func TestReverseLinesStopsReadingWhenAskedTo(t *testing.T) {
	content := strings.Repeat("a line of text\n", 5000)
	ra := &countingReaderAt{ra: bytes.NewReader([]byte(content))}
	n := 0
	err := reverseLines(context.Background(), ra, int64(len(content)), 1024, transcriptScanBytes, func([]byte) bool {
		n++
		return n < 3
	})
	if err != nil || n != 3 || ra.read.Load() > 2048 {
		t.Errorf("read %d bytes for %d lines (err %v), want it to stop within a block or two of the third", ra.read.Load(), n, err)
	}
}

func TestReverseLinesStopsAtACancelledContext(t *testing.T) {
	content := strings.Repeat("a line of text\n", 5000)
	ctx, cancel := context.WithCancel(context.Background())
	ra := &countingReaderAt{ra: bytes.NewReader([]byte(content))}
	err := reverseLines(ctx, ra, int64(len(content)), 1024, transcriptScanBytes, func([]byte) bool {
		cancel()
		return true
	})
	if err == nil || ra.read.Load() > 2048 {
		t.Errorf("a cancelled read returned %v after %d bytes, want the context's error within a block or two", err, ra.read.Load())
	}
}

func scanFile(t *testing.T, content string, query string, limit int, skip map[string]bool) ([]string, bool) {
	t.Helper()
	inSkip := func(id string) bool { return skip[id] }
	q := mustQuery(t, query)
	hits, capped, err := scanTranscript(context.Background(), bytes.NewReader([]byte(content)), int64(len(content)), q, limit, inSkip)
	if err != nil {
		t.Fatalf("scanTranscript: %v", err)
	}
	ids := make([]string, len(hits))
	for i, h := range hits {
		ids[i] = h.MessageID
	}
	return ids, capped
}

func TestAScanFindsTheNewestMessagesFirst(t *testing.T) {
	lines := chainLines(10, func(i int) string {
		if i%3 == 0 {
			return "deploy number " + strconv.Itoa(i)
		}
		return "other talk " + strconv.Itoa(i)
	})
	content := strings.Join(lines, "\n") + "\n"

	got, capped := scanFile(t, content, "DEPLOY", 100, nil)

	if want := "rec-9|rec-6|rec-3|rec-0"; strings.Join(got, "|") != want || capped {
		t.Errorf("hits %v capped=%v, want %s newest first and uncapped", got, capped, want)
	}
}

func TestAScanStopsAtItsLimitAndSaysSoOnlyWhenTheFileHasMore(t *testing.T) {
	content := strings.Join(chainLines(10, func(i int) string { return "deploy " + strconv.Itoa(i) }), "\n") + "\n"

	if got, capped := scanFile(t, content, "deploy", 3, nil); len(got) != 3 || got[0] != "rec-9" || !capped {
		t.Errorf("hits %v capped=%v, want the newest three and capped", got, capped)
	}
	if got, capped := scanFile(t, content, "deploy", 10, nil); len(got) != 10 || capped {
		t.Errorf("hits %v capped=%v, want all ten and not capped: the file ended with the limit", got, capped)
	}
}

func TestAScanLeavesOutWhatTheSkipSetNames(t *testing.T) {
	content := strings.Join(chainLines(4, func(i int) string { return "deploy " + strconv.Itoa(i) }), "\n") + "\n"

	got, _ := scanFile(t, content, "deploy", 10, map[string]bool{"rec-0": true, "rec-1": true}) // a fork's copy opens its file

	if strings.Join(got, "|") != "rec-3|rec-2" {
		t.Errorf("hits %v, want rec-3|rec-2: a fork's inherited records are the source's hits", got)
	}
}

func TestAScanIgnoresToolResultsAndShellRecords(t *testing.T) {
	lines := []string{
		recordLine("user", "u1", "", "the real deploy talk"),
		toolResultsLine("t1", "u1"), // "first result", "second result", "third result"
	}
	content := strings.Join(lines, "\n") + "\n"

	if got, _ := scanFile(t, content, "result", 10, nil); len(got) != 0 {
		t.Errorf("hits %v for a word only tool results hold, want none: the search is of what people wrote", got)
	}
	if got, _ := scanFile(t, content, "deploy", 10, nil); len(got) != 1 {
		t.Errorf("hits %v for a word a message holds, want one", got)
	}
}

func TestAHitCarriesItsKindTimeSnippetAndSpans(t *testing.T) {
	content := recordLine("assistant", "a1", "", "Rolled the Staging deploy back") + "\n"
	q := mustQuery(t, "staging")

	hits, _, err := scanTranscript(context.Background(), bytes.NewReader([]byte(content)), int64(len(content)), q, 10, nil)

	if err != nil || len(hits) != 1 {
		t.Fatalf("hits %v err %v, want one", hits, err)
	}
	h := hits[0]
	if h.MessageID != "a1" || h.Kind != core.KindAssistantText || h.At.IsZero() || h.Snippet != "Rolled the Staging deploy back" {
		t.Errorf("hit %+v, want a1, assistant text, a time and the message as the snippet", h)
	}
	if len(h.Spans) != 1 || h.Snippet[h.Spans[0][0]:h.Spans[0][1]] != "Staging" {
		t.Errorf("spans %v do not mark Staging in %q", h.Spans, h.Snippet)
	}
}

// escapedLine is a record whose text a JSON writer has escaped: quotes, backslashes,
// newlines, tabs, non-ASCII, and the characters Go's encoder (and some others) escape.
func escapedLine(t *testing.T, kind, uuid, parent, text string) string {
	t.Helper()
	body, err := json.Marshal(text)
	if err != nil {
		t.Fatal(err)
	}
	p := `null`
	if parent != "" {
		p = `"` + parent + `"`
	}
	return `{"type":"` + kind + `","uuid":"` + uuid + `","parentUuid":` + p + `,"isSidechain":false,"timestamp":"2026-09-29T10:00:00Z","message":{"role":"` + kind + `","content":[{"type":"text","text":` + string(body) + `}]}}`
}

// asciiOnly is a JSON line as a writer that escapes every non-ASCII character writes it: Claude Code
// 2.1.226 did, and a transcript that old is still resumable (testdata/transcript/interrupt-spike.jsonl).
func asciiOnly(line string) string {
	var b strings.Builder
	for _, r := range line {
		switch {
		case r < 0x80:
			b.WriteRune(r)
		case r > 0xFFFF:
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&b, `\u%04x\u%04x`, hi, lo)
		default:
			fmt.Fprintf(&b, `\u%04x`, r)
		}
	}
	return b.String()
}

// bruteHits is the slow way a scan must agree with: every line decoded.
func bruteHits(t *testing.T, lines []string, q searchQuery, skip func(id string) bool) []string {
	t.Helper()
	var ids []string
	for _, line := range lines {
		events, _ := core.DecodeTranscriptLine([]byte(line))
		if h, ok, _ := q.hitOf(events, skip); ok {
			ids = append(ids, h.MessageID)
		}
	}
	slices.Reverse(ids)
	return ids
}

func TestThePrefilterNeverLosesAHitTheDecoderWouldFind(t *testing.T) {
	texts := []string{
		`She said "hi" to the deploy`, `a back\slash path C:\deploy\x`, "two lines\nof deploy\ttabbed",
		"CAFÉ au lait, café noir", "ÉCOLE seulement", "ПРИВЕТ мир", "Привет again", "東京 deploy 検索", "emoji 🙂 deploy", "<tag> & deploy </tag>", "plain deploy",
		"ſk Kelvin K and ask", "a\u2028b deploy", "x\u0001y deploy", "deploy—done", "x&y deploy", "bad\ufffdbyte deploy",
	}
	var lines []string
	parent := ""
	for i, text := range texts {
		id := "e-" + strconv.Itoa(i)
		lines = append(lines, escapedLine(t, "user", id, parent, text))
		parent = id
		twin := "x-" + strconv.Itoa(i) // the same message from a writer that escapes what is not ASCII
		lines = append(lines, asciiOnly(escapedLine(t, "assistant", twin, parent, text)))
		parent = twin
	}
	content := strings.Join(lines, "\n") + "\n"
	needles := []string{
		`"hi"`, `say "hi`, `back\slash`, `C:\deploy`, "of deploy", "TWO LINES", "café", "CAFÉ", "caf", "école", "ÉCOLE", "привет", "ПРИВЕТ", "Мир", "東京", "検索",
		"🙂", "<tag>", "a<b", "& deploy", "&", "deploy", "DEPLOY", "ask", "KELVIN", "éé", "é", "tabbed", "deploy tabbed",
		"deploy—done", "—done", "🙂🙂", "東京東京", "x&y", "bad\ufffdbyte", "x\x01y",
	}
	for _, needle := range needles {
		q, ok := parseSearchQuery(needle)
		if !ok {
			continue
		}
		want := bruteHits(t, lines, q, nil)
		hits, _, err := scanTranscript(context.Background(), bytes.NewReader([]byte(content)), int64(len(content)), q, 1000, nil)
		if err != nil {
			t.Fatal(err)
		}
		got := make([]string, len(hits))
		for i, h := range hits {
			got[i] = h.MessageID
		}
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Errorf("needle %q: the scan found %v, decoding every line finds %v: the prefilter %q lost or invented a hit", needle, got, want, q.prefilter())
		}
	}
}

// Every recorded transcript, with needles drawn from what its own messages say.
func TestTheScanAgreesWithDecodingEveryLineOverTheRecordedTranscripts(t *testing.T) {
	files, err := filepath.Glob("../../testdata/transcript/*.jsonl")
	if err != nil || len(files) == 0 {
		t.Fatalf("no recorded transcripts found: %v", err)
	}
	checked := 0
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		lines := forwardLines(string(data), transcriptScanBytes)
		for _, needle := range needlesFrom(lines) {
			q, ok := parseSearchQuery(needle)
			if !ok {
				continue
			}
			want := bruteHits(t, lines, q, nil)
			hits, _, err := scanTranscript(context.Background(), bytes.NewReader(data), int64(len(data)), q, 100000, nil)
			if err != nil {
				t.Fatal(err)
			}
			got := make([]string, len(hits))
			for i, h := range hits {
				got[i] = h.MessageID
			}
			if strings.Join(got, "|") != strings.Join(want, "|") {
				t.Errorf("%s, needle %q: the scan found %v, decoding every line finds %v", filepath.Base(file), needle, got, want)
			}
			checked++
		}
	}
	if checked < 50 {
		t.Errorf("only %d needles were checked over %d transcripts: the oracle has stopped looking", checked, len(files))
	}
}

// needlesFrom is words and word pairs of the messages in lines, in two spellings.
func needlesFrom(lines []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, line := range lines {
		events, _ := core.DecodeTranscriptLine([]byte(line))
		for _, ev := range events {
			if !isProse(ev) {
				continue
			}
			words := strings.Fields(ev.Text)
			for i := 0; i < len(words) && i < 12; i += 3 {
				for _, n := range []string{words[i], strings.ToUpper(words[i])} {
					if len([]rune(n)) >= 2 && !seen[n] {
						seen[n] = true
						out = append(out, n)
					}
				}
				if i+1 < len(words) {
					if pair := words[i+1] + " " + words[i]; !seen[pair] {
						seen[pair] = true
						out = append(out, pair)
					}
				}
			}
		}
	}
	sort.Strings(out)
	if len(out) > 40 {
		out = out[:40]
	}
	return out
}

// A fork's inherited copy is the head of its file, so in a newest-first read the first record the
// skip names is the start of it: nothing older is the fork's own, and none of it is read.
func TestAScanStopsAtTheFirstMatchTheSkipRefuses(t *testing.T) {
	content := strings.Join(chainLines(10, func(i int) string { return "deploy " + strconv.Itoa(i) }), "\n") + "\n"
	asked := 0
	inherited := map[string]bool{"rec-0": true, "rec-1": true, "rec-2": true, "rec-3": true, "rec-4": true, "rec-5": true}
	skip := func(id string) bool { asked++; return inherited[id] }

	hits, _, err := scanTranscript(context.Background(), bytes.NewReader([]byte(content)), int64(len(content)), mustQuery(t, "deploy"), 100, skip)

	if err != nil || len(hits) != 4 || hits[3].MessageID != "rec-6" {
		t.Fatalf("hits %v err %v, want the fork's own four", hits, err)
	}
	if asked != 5 {
		t.Errorf("the skip was asked of %d matches, want 5: the read went on through a copy it had been told was the source's", asked)
	}
}

// An image is no words: the decoder gives it a placeholder so a reopened turn draws something, and a
// search for "image" must not find every picture anybody pasted.
func TestAnImageIsNotAMessageToFind(t *testing.T) {
	image := `{"type":"user","uuid":"i1","parentUuid":null,"isSidechain":false,"timestamp":"2026-09-29T10:00:00Z","message":{"role":"user","content":[` +
		`{"type":"image","source":{"type":"base64","media_type":"image/png","data":"AAAA"}},{"type":"text","text":"look at this image"}]}}`
	content := image + "\n"

	got, _ := scanFile(t, content, "image", 10, nil)

	if len(got) != 1 {
		t.Errorf("hits %v for a turn that holds a picture and the words 'look at this image', want that one message and not its placeholder too", got)
	}
	if hits, _ := scanFile(t, strings.Replace(content, "look at this image", "look at this", 1), "image", 10, nil); len(hits) != 0 {
		t.Errorf("hits %v for a picture alone: the placeholder is not a message", hits)
	}
}
