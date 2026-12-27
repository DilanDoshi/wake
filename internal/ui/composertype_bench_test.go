package ui

// What one typed character costs while the query box already holds a lot of text, and
// what a frame costs with such a draft sitting in it. A key pays App.Update (the box takes
// the character and is re-laid) and then App.View (the frame is drawn once), so each
// benchmark reports the two halves apart.
//
// Run: go test ./internal/ui -run XXX -bench 'BigDraft' -benchmem -benchtime 20x

import (
	"fmt"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

// draftShape is a draft of about n characters in one of the shapes the box is asked to
// hold: "oneline" is prose with no newline, "lines" prose a sentence to a line, and "code"
// a pasted block with tabs.
func draftShape(shape string, n int) string {
	const sentence = "the retry path allocates the buffer before the context is checked so "
	switch shape {
	case "oneline":
		return strings.Repeat(sentence, n/len(sentence)+1)[:n]
	case "lines":
		var b strings.Builder
		for b.Len() < n {
			b.WriteString(strings.TrimSpace(sentence) + "\n")
		}
		return b.String()[:n]
	case "code":
		var b strings.Builder
		for b.Len() < n {
			b.WriteString("func f(a int) int {\n\tif a > 0 {\n\t\treturn a * 2\n\t}\n\treturn 0\n}\n")
		}
		return b.String()[:n]
	}
	panic("unknown draft shape " + shape)
}

// bigDraftApp is main chat, or a conversation beside it, at 120x40 with draft in the focused
// box and the caret at its end, or in the middle of it.
func bigDraftApp(tb testing.TB, conversation bool, draft string, caretMid bool) App {
	tb.Helper()
	fresh(tb)
	m, _ := NewRoomApp(&recorder{}, Stream{}, nil).Update(tea.WindowSizeMsg{Width: 120, Height: 40})
	a := m.(App).withAgents("sydney")
	if conversation {
		a = a.openRight("s1", "sydney").withFocus("s1")
	}
	c := a.composer().WithDraft(draft)
	if caretMid {
		c = c.placeCursor(c.Value(), len([]rune(c.Value()))/2).reposition()
	}
	m, _ = a.withComposer(c).Update(typedX)
	return m.(App)
}

var typedX = tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'x'}}

// BenchmarkTypeIntoBigDraft is one typed key into a draft of each shape and size, in main
// chat and in a conversation, the caret at the end and in the middle.
func BenchmarkTypeIntoBigDraft(b *testing.B) {
	for _, pane := range []string{"room", "dm"} {
		for _, shape := range []string{"oneline", "lines", "code"} {
			for _, n := range []int{500, 2000, 10000, 50000} {
				for _, where := range []string{"end", "mid"} {
					b.Run(fmt.Sprintf("%s/%s/%d/%s", pane, shape, n, where), func(b *testing.B) {
						a := bigDraftApp(b, pane == "dm", draftShape(shape, n), where == "mid")
						var update, view time.Duration
						b.ReportAllocs()
						for b.Loop() {
							t0 := time.Now()
							m, _ := a.Update(typedX)
							a = m.(App)
							t1 := time.Now()
							_ = a.View()
							update += t1.Sub(t0)
							view += time.Since(t1)
						}
						b.ReportMetric(float64(update.Microseconds())/float64(b.N)/1000, "update-ms")
						b.ReportMetric(float64(view.Microseconds())/float64(b.N)/1000, "view-ms")
					})
				}
			}
		}
	}
}

// BenchmarkBigDraftFrame is a frame drawn again with nothing typed: a heartbeat tick or a
// caret blink over a draft sitting in the box.
func BenchmarkBigDraftFrame(b *testing.B) {
	for _, pane := range []string{"room", "dm"} {
		for _, n := range []int{2000, 10000} {
			b.Run(fmt.Sprintf("%s/%d", pane, n), func(b *testing.B) {
				a := bigDraftApp(b, pane == "dm", draftShape("lines", n), false)
				b.ReportAllocs()
				for b.Loop() {
					_ = a.View()
				}
			})
		}
	}
}
