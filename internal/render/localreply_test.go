package render

import (
	"strings"
	"testing"
)

// The wrap comparisons over the corpus leave out exactly the replies Wake draws
// as their own lines: /context's, which is markdown, stays in them.
func TestTheCorpusKeepsTheLocalReplyDrawnAsMarkdown(t *testing.T) {
	context, costs := false, false
	for _, s := range corpusTexts(t) {
		context = context || strings.HasPrefix(s, "## Context Usage")
		costs = costs || strings.HasPrefix(s, "Estimated cost:")
	}
	if !context || costs {
		t.Fatalf("/context's reply sampled %v, cost statistics sampled %v; want true and false", context, costs)
	}
}
