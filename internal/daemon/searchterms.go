package daemon

// What a search query means, and what a match looks like.
//
// A query is whitespace-separated terms, all of which must be in one message,
// in any order, whatever their case. The daemon decides a match and cuts the
// snippet once, so the window draws the spans it is given and never matches
// text itself. internal/ui/searchbox.go is the other half.

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	// searchMinRunes is the shortest term a query may be built on: one letter would
	// pass every line of every transcript.
	searchMinRunes = 2

	// searchMaxTerms and searchMaxTermRunes bound what one query can ask of a scan.
	searchMaxTerms     = 8
	searchMaxTermRunes = 64

	// searchSnippetRunes is the window of a message a hit carries, searchSnippetLead
	// of it before the first match: the window draws what fits and cuts the rest.
	searchSnippetRunes = 160
	searchSnippetLead  = 40

	searchEllipsis = '…'
)

// searchQuery is a query's terms, each folded to the one case matching compares in.
type searchQuery struct {
	words [][]rune
	// raw is each term as typed, which the prefilter reads its bytes from.
	raw []string
}

// parseSearchQuery reads a query, and says whether it is one: it needs a term of at
// least searchMinRunes runes.
func parseSearchQuery(text string) (searchQuery, bool) {
	var q searchQuery
	longest := 0
	for _, w := range strings.Fields(text) {
		if len(q.words) == searchMaxTerms {
			break
		}
		runes := []rune(w)
		if len(runes) > searchMaxTermRunes {
			runes = runes[:searchMaxTermRunes]
		}
		longest = max(longest, len(runes))
		q.words = append(q.words, foldRunes(runes))
		q.raw = append(q.raw, string(runes))
	}
	return q, longest >= searchMinRunes
}

// foldRune is the one case matching compares in: the smallest rune of a letter's
// case orbit. A rune outside ASCII never folds onto a rune inside it (Kelvin sign and
// long s would), so the byte prefilter, which folds ASCII alone, can follow it.
func foldRune(r rune) rune {
	if r < utf8.RuneSelf {
		if 'A' <= r && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}
	f := r
	for o := unicode.SimpleFold(r); o != r; o = unicode.SimpleFold(o) {
		f = min(f, o)
	}
	if f < utf8.RuneSelf {
		return r
	}
	return f
}

func foldRunes(rs []rune) []rune {
	out := make([]rune, len(rs))
	for i, r := range rs {
		out[i] = foldRune(r)
	}
	return out
}

// flatten is text on one line - every run of space a single space, none at the ends -
// with its folded twin, one rune each.
func flatten(text string) (shown, folded []rune) {
	space := true // a leading run of space is dropped
	for _, r := range text {
		if unicode.IsSpace(r) {
			if !space {
				shown, folded = append(shown, ' '), append(folded, ' ')
			}
			space = true
			continue
		}
		space = false
		shown, folded = append(shown, r), append(folded, foldRune(r))
	}
	if n := len(shown); n > 0 && shown[n-1] == ' ' {
		shown, folded = shown[:n-1], folded[:n-1]
	}
	return shown, folded
}

// indexRunes is where word first occurs in folded at or after from, or -1.
func indexRunes(folded, word []rune, from int) int {
	for i := from; i+len(word) <= len(folded); i++ {
		if folded[i] != word[0] {
			continue
		}
		if runesEqual(folded[i:i+len(word)], word) {
			return i
		}
	}
	return -1
}

func runesEqual(a, b []rune) bool {
	for i := range b {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// match says whether text holds every term, and cuts the snippet that shows it: a
// window of the text on one line around the first term found, an ellipsis where it
// is cut, and the rune ranges of the snippet each term occupies.
func (q searchQuery) match(text string) (snippet string, spans [][2]int, ok bool) {
	shown, folded := flatten(text)
	first := len(folded)
	for _, w := range q.words {
		at := indexRunes(folded, w, 0)
		if at < 0 {
			return "", nil, false
		}
		first = min(first, at)
	}
	start := max(first-searchSnippetLead, 0)
	end := min(start+searchSnippetRunes, len(shown))
	offset := 0
	window := shown[start:end]
	if start > 0 {
		window, offset = append([]rune{searchEllipsis}, window...), 1
	}
	if end < len(shown) {
		window = append(window, searchEllipsis)
	}
	return string(window), q.spansIn(folded, start, end, offset), true
}

// spansIn is every occurrence of a term lying whole inside folded[start:end], as rune
// ranges of the snippet, in order and with overlapping ones joined.
func (q searchQuery) spansIn(folded []rune, start, end, offset int) [][2]int {
	var spans [][2]int
	for _, w := range q.words {
		for at := indexRunes(folded[:end], w, start); at >= 0; at = indexRunes(folded[:end], w, at+1) {
			spans = append(spans, [2]int{at - start + offset, at - start + offset + len(w)})
		}
	}
	sortSpans(spans)
	return joinSpans(spans)
}

func sortSpans(spans [][2]int) {
	for i := 1; i < len(spans); i++ {
		for j := i; j > 0 && spans[j][0] < spans[j-1][0]; j-- {
			spans[j], spans[j-1] = spans[j-1], spans[j]
		}
	}
}

func joinSpans(spans [][2]int) [][2]int {
	var out [][2]int
	for _, sp := range spans {
		if n := len(out); n > 0 && sp[0] <= out[n-1][1] {
			out[n-1][1] = max(out[n-1][1], sp[1])
			continue
		}
		out = append(out, sp)
	}
	return out
}

// prefilter is the bytes a line must hold, compared with its ASCII folded, to be worth
// decoding: the longest run of a term's runes that JSON writes as they are. A quote or a
// backslash is escaped, so is a control character, and some writers escape < > and &;
// a rune with a case outside ASCII cannot be followed by a byte search. nil when no term
// has a run left, and every line is then decoded.
func (q searchQuery) prefilter() []byte {
	var best []byte
	for _, w := range q.raw {
		var run []byte
		for _, r := range w {
			if !plainInJSON(r) {
				best, run = longer(best, run), nil
				continue
			}
			run = utf8.AppendRune(run, r)
		}
		best = longer(best, run)
	}
	if len(best) == 0 {
		return nil
	}
	foldASCII(best, best)
	return best
}

// foldASCII lowers the ASCII letters of src into dst - which may be src - and touches
// no other byte: the one case a prefilter and the lines it reads are compared in.
func foldASCII(dst, src []byte) {
	for i, c := range src {
		if 'A' <= c && c <= 'Z' {
			c += 'a' - 'A'
		}
		dst[i] = c
	}
}

func longer(best, run []byte) []byte {
	if len(run) > len(best) {
		return run
	}
	return best
}

// plainInJSON is a rune a transcript line holds as itself, in the one case a byte
// search compares in.
func plainInJSON(r rune) bool {
	switch {
	case r == '"' || r == '\\' || r == '<' || r == '>' || r == '&':
		return false
	case r < utf8.RuneSelf:
		return r >= ' ' && r != 0x7f
	case r == 0x2028 || r == 0x2029 || r == utf8.RuneError:
		return false
	}
	return unicode.SimpleFold(r) == r // no case: its bytes are the same in every spelling
}
