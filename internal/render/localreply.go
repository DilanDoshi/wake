package render

import (
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
)

// markdownHeading opens the one local reply written as a markdown document:
// /context's `## Context Usage` (slash-commands.jsonl).
const markdownHeading = "#"

// DrawnAsLines reports whether ev is a local command's reply printed as lines -
// /list-agents, /config, /cost - which Claude Code draws as printed and markdown
// would fold into one paragraph. /context's opens with a heading and stays
// markdown. Here, not in ui, so the wrap tests over the corpus ask the same one.
func DrawnAsLines(ev core.Event) bool {
	return ev.Kind == core.KindAssistantText && ev.LocalCommand &&
		!strings.HasPrefix(strings.TrimSpace(ev.Text), markdownHeading)
}
