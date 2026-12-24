package daemon

import (
	"math/rand"
	"slices"
	"strings"
	"testing"
	"unicode"
)

func mustQuery(t *testing.T, text string) searchQuery {
	t.Helper()
	q, ok := parseSearchQuery(text)
	if !ok {
		t.Fatalf("parseSearchQuery(%q) refused a query it should take", text)
	}
	return q
}

func TestAQueryNeedsAWordOfTwoRunes(t *testing.T) {
	for _, text := range []string{"", "   ", "a", "a b", "é"} {
		if _, ok := parseSearchQuery(text); ok {
			t.Errorf("parseSearchQuery(%q) took a query with no word of two runes", text)
		}
	}
	for _, text := range []string{"ab", "a bc", "  Staging   Deploy ", "検索"} {
		if _, ok := parseSearchQuery(text); !ok {
			t.Errorf("parseSearchQuery(%q) refused a query that has a word of two runes", text)
		}
	}
}

func TestEveryTermMustBeInTheMessageInAnyOrderAnyCase(t *testing.T) {
	q := mustQuery(t, "failed STAGING")
	if _, _, ok := q.match("The staging deploy FAILED twice"); !ok {
		t.Error("both terms are in the message, in the other order and case: it should match")
	}
	if _, _, ok := q.match("The staging deploy went well"); ok {
		t.Error("one term is missing: a query is every term, not any")
	}
}

func TestMatchingFoldsCaseBeyondASCIIAndNeverOntoIt(t *testing.T) {
	if _, _, ok := mustQuery(t, "café").match("un CAFÉ au lait"); !ok {
		t.Error("café should match CAFÉ")
	}
	// The byte prefilter folds ASCII only, so a rune outside ASCII must never fold onto
	// a letter that is: Kelvin sign and long s are the two Unicode does.
	for r := rune(0x80); r < 0x3000; r++ {
		if f := foldRune(r); f < 0x80 {
			t.Fatalf("foldRune(%U) = %q: a non-ASCII rune folded onto ASCII, which the prefilter cannot follow", r, f)
		}
	}
}

func TestASnippetIsOneLineWithTheTermsSpanned(t *testing.T) {
	q := mustQuery(t, "bar BAZ")
	snippet, spans, ok := q.match("foo\n\n  bar   baz\tqux")
	if !ok || snippet != "foo bar baz qux" {
		t.Fatalf("snippet %q ok=%v, want the whitespace flattened to single spaces", snippet, ok)
	}
	var got []string
	for _, sp := range spans {
		got = append(got, string([]rune(snippet)[sp[0]:sp[1]]))
	}
	if strings.Join(got, "|") != "bar|baz" {
		t.Errorf("spans mark %q, want bar and baz", got)
	}
}

func TestALongMessageIsCutAroundTheFirstMatchWithEllipses(t *testing.T) {
	text := strings.Repeat("lorem ipsum ", 60) + "needle " + strings.Repeat("dolor sit ", 60)
	snippet, spans, ok := mustQuery(t, "needle").match(text)
	if !ok {
		t.Fatal("the needle is in the message")
	}
	runes := []rune(snippet)
	if len(runes) > searchSnippetRunes+2 || runes[0] != '…' || runes[len(runes)-1] != '…' {
		t.Errorf("snippet is %d runes %q…, want at most %d and an ellipsis at each cut end", len(runes), string(runes[:12]), searchSnippetRunes+2)
	}
	if len(spans) != 1 || string(runes[spans[0][0]:spans[0][1]]) != "needle" {
		t.Errorf("spans %v do not mark the needle in the snippet", spans)
	}
}

func TestASpanNeverReachesPastTheSnippetOrOverlapsAnother(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	alphabet := []rune("abAB é\n東 ")
	for range 300 {
		var b strings.Builder
		for range rng.Intn(400) {
			b.WriteRune(alphabet[rng.Intn(len(alphabet))])
		}
		q, ok := parseSearchQuery(string(alphabet[rng.Intn(2)]) + "b é")
		if !ok {
			continue
		}
		snippet, spans, ok := q.match(b.String())
		if !ok {
			continue
		}
		runes, end := []rune(snippet), 0
		for _, sp := range spans {
			if sp[0] < end || sp[0] >= sp[1] || sp[1] > len(runes) {
				t.Fatalf("span %v of %q is out of order, empty or past the snippet (%d runes)", sp, snippet, len(runes))
			}
			end = sp[1]
		}
	}
}

func TestThePrefilterIsTheLongestRunTheJSONLeavesAlone(t *testing.T) {
	cases := []struct{ query, want string }{
		{"Staging Deploy", "staging"},
		{`say "hi"`, "say"}, // quotes are escaped in JSON, so they break a run
		{`a<b>cd`, "cd"},    // angle brackets and ampersands are escaped by some writers
		{"foo-bar_baz", "foo-bar_baz"},
		{"café", "caf"},           // é has a case, which a byte search cannot follow
		{"deploy—done", "deploy"}, // an older writer escapes the dash: only ASCII is the same bytes in every writer
	}
	for _, c := range cases {
		if got := prefilterWords(mustQuery(t, c.query)); len(got) != 1 || got[0] != c.want {
			t.Errorf("prefilter(%q) = %q, want %q", c.query, got, c.want)
		}
	}
}

func prefilterWords(q searchQuery) []string {
	var out []string
	for _, p := range q.prefilter() {
		out = append(out, string(p))
	}
	return out
}

// A term of letters that all have a case outside ASCII has no run a byte search can follow, so
// the line must hold one of the spellings of one of its letters: it still turns away the English
// of nearly every tool result, which is what the prefilter is for.
func TestATermOfCasedLettersIsFollowedBySpellingsOfOneOfThem(t *testing.T) {
	for query, want := range map[string][]string{
		"éé":     {"É", `\u00c9`, "é", `\u00e9`}, // each case, raw and as an older writer escapes it
		"привет": {"П", `\u041f`, "п", `\u043f`},
		"東京":     {"東", `\u6771`},       // no case: one letter, in both writings
		"🙂🙂":     {"🙂", `\ud83d\ude42`}, // outside the BMP an escape is a surrogate pair
	} {
		if got := prefilterWords(mustQuery(t, query)); !slices.Equal(got, want) {
			t.Errorf("prefilter(%s) = %q, want %q", query, got, want)
		}
	}
	if got := mustQuery(t, `"<>`).prefilter(); got != nil {
		t.Errorf("a term of nothing but what JSON escapes has prefilter %q, want none: every line is decoded", got)
	}
}

func TestFoldRuneAgreesWithUnicodeSimpleFoldOrbits(t *testing.T) {
	for _, r := range "aZßÀ東ǅ" {
		f := foldRune(r)
		for o := unicode.SimpleFold(r); o != r; o = unicode.SimpleFold(o) {
			if o >= 0x80 && foldRune(o) != f {
				t.Errorf("%q and %q are one letter in two cases but fold to %q and %q", r, o, f, foldRune(o))
			}
		}
	}
}
