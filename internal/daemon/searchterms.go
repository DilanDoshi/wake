package daemon

// What a search query means, and what a match looks like.
//
// A query is whitespace-separated terms, all of which must be in one message,
// in any order, whatever their case. The daemon decides a match and cuts the
// snippet once, so the window draws the spans it is given and never matches
// text itself. internal/ui/searchbox.go is the other half.

import (
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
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
	return q, longest >= rpc.SearchMinRunes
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

// prefilter is what a line must hold, compared with its ASCII folded, to be worth decoding: any
// one of the byte strings returned. Usually one - the longest run of a term's runes that every
// writer of a transcript writes as they are, which is ASCII but a quote, a backslash, a control
// character and < > & (some writers escape those; Claude Code 2.1.226 escaped everything that is
// not ASCII as \uXXXX, and a transcript that old can be resumed). A query of nothing but other runes is
// followed by the writings of one of them - each case of it, raw and escaped - which still turns
// away the English of nearly every tool result. nil when a query has neither, and every line is decoded.
func (q searchQuery) prefilter() [][]byte {
	var best []byte
	for _, w := range q.raw {
		var run []byte
		for _, r := range w {
			if !plainInJSON(r) {
				best, run = longer(best, run), nil
				continue
			}
			run = append(run, byte(r))
		}
		best = longer(best, run)
	}
	if len(best) == 0 {
		return q.writings()
	}
	foldASCII(best, best)
	return [][]byte{best}
}

// writings is every way a transcript can hold the first letter of the query outside ASCII: each
// case of it, as the bytes of the rune and as the \u escape (a pair of them outside the BMP) an
// older writer used, in lower case as a line is read. nil when the query has no such letter.
func (q searchQuery) writings() [][]byte {
	for _, w := range q.raw {
		for _, r := range w {
			if r < utf8.RuneSelf {
				continue
			}
			var out [][]byte
			for _, o := range orbit(r) {
				if o >= utf8.RuneSelf && foldRune(o) == foldRune(r) {
					out = append(out, utf8.AppendRune(nil, o), jsonEscape(o))
				}
			}
			return out
		}
	}
	return nil
}

// jsonEscape is how a writer that escapes what is not ASCII writes r.
func jsonEscape(r rune) []byte {
	if r > 0xFFFF {
		hi, lo := utf16.EncodeRune(r)
		return fmt.Appendf(nil, `\u%04x\u%04x`, hi, lo)
	}
	return fmt.Appendf(nil, `\u%04x`, r)
}

// orbit is a letter in every case, smallest first.
func orbit(r rune) []rune {
	out := []rune{r}
	for o := unicode.SimpleFold(r); o != r; o = unicode.SimpleFold(o) {
		out = append(out, o)
	}
	slices.Sort(out)
	return out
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

// plainInJSON is a rune every writer of a transcript line holds as itself, in the one case a byte
// search compares in: ASCII but a quote, a backslash and < > &. (A control character is escaped,
// but core decodes one to a space, so no term holding one can match and none needs a rule.)
func plainInJSON(r rune) bool {
	if r == '"' || r == '\\' || r == '<' || r == '>' || r == '&' {
		return false
	}
	return r < utf8.RuneSelf
}
