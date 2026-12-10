package ui

// A card keeps its walls (the 2026-12-02 gap in deferred.md, closed here). titledBox
// once clipped a padded body to the edge, so every card lost its right `│` and the
// row was padded back out with blanks; the right sidebar's own border hid it. These
// tests read each kind of card whole, where nothing sits beside it.

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// wallWidths are the widths a card is drawn at: the floor, the narrowest pane and
// widths either side of the breakpoints the card's own layout turns on (a preview
// panel sits beside the options only at wide ones).
var wallWidths = []int{minBlockWidth, minPaneWidth, 40, 52, 80, 100, 140, 200}

// wallCard is one kind of card drawn at a width, as the pane draws it.
type wallCard struct {
	name string
	draw func(width int) string
	// fixed marks a key line that is one sentence the card does not fit to its room
	// (deferred.md, 2026-12-09): a narrow edge cuts it.
	fixed bool
}

// wallCards are the kinds of card: a permission, a question with a preview panel
// (also with its keys cut), a plan and the team-quit confirm, which is a Picker
// drawn through the same cardFrame. The first three are recordings of what Claude asked.
func wallCards(t *testing.T) []wallCard {
	t.Helper()
	by := Agent{ID: "s1", Name: "sydney"}
	card := func(name string, c Card) wallCard {
		return wallCard{name: name, draw: func(w int) string { return oneCard(c).View(c, w, by, false) }}
	}
	question := cardFor(t, recordedAsks(t, choiceFixture)[0])
	if question.sample(question.Detail.Questions[0]) == "" {
		t.Fatal("the recorded question offers no preview, so no panel is drawn and this kind is not the one under test")
	}
	cut := wallCard{name: "a question the pane cannot hold, its keys cut", fixed: true,
		draw: func(w int) string { return oneCard(question).ViewCut(question, w, by) }}
	confirm := confirmOver(t, 2)
	return []wallCard{
		card("permission", cardFor(t, recordedAsks(t, permFixture)[0])),
		card("question with a preview panel", question),
		cut,
		card("plan", planCard(t)),
		{name: "team-quit confirm", draw: confirm.View},
	}
}

// Every row of a card is its width and starts and ends in its walls (or corners), so
// both columns are one rule top to bottom.
func TestEveryCardKeepsItsWallsAtEveryWidth(t *testing.T) {
	for _, c := range wallCards(t) {
		t.Run(c.name, func(t *testing.T) {
			for _, w := range wallWidths {
				rows := strings.Split(stripANSI(c.draw(w)), "\n")
				for i, row := range rows {
					if got := lipgloss.Width(row); got != w {
						t.Fatalf("width %d: row %d is %d wide: %q", w, i, got, row)
					}
					left, right := "│", "│"
					switch i {
					case 0:
						left, right = "╭", "╮"
					case len(rows) - 1:
						left, right = "╰", "╯"
					}
					if !strings.HasPrefix(row, left) || !strings.HasSuffix(row, right) {
						t.Fatalf("width %d: row %d should start in %q and end in %q:\n%s", w, i, left, right, strings.Join(rows, "\n"))
					}
				}
			}
		})
	}
}

// keyLabel is the words set into a card's bottom edge.
var keyLabel = regexp.MustCompile(`^╰─ (.*?) ─+╯$`)

// A card's key line is fitted to the room the bottom edge keeps for a label
// (titleRoom), not to the body's inner width, which is four columns more: once a
// card draws its line whole it never draws it cut at a wider width, and a wider card
// never draws a shorter one (which clauses it keeps is each shape's own priority).
// The full line first appears exactly when the edge has room for it - its width and
// the edge's frame and border - so a budget off by a column either way is red. The
// narrowest panes, where the edge cuts even the shortest line (the arming hint is
// appended unfitted), are deferred.md's, so the sweep starts where a line first fits.
func TestACardsKeyLineIsNeverCutByItsBottomEdge(t *testing.T) {
	for _, c := range wallCards(t) {
		if c.fixed {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			whole, widest, full := 0, 0, ""
			firstAt := map[string]int{}
			for w := minPaneWidth; w <= 140; w++ {
				rows := strings.Split(stripANSI(c.draw(w)), "\n")
				m := keyLabel.FindStringSubmatch(rows[len(rows)-1])
				if m == nil {
					t.Fatalf("width %d: the bottom edge holds no key line: %q", w, rows[len(rows)-1])
				}
				label := m[1]
				if got := lipgloss.Width(label); got < widest {
					t.Errorf("width %d: the key line is %d columns, narrower than the %d a narrower card drew: %q", w, got, widest, label)
				} else {
					widest = got
				}
				switch cut := strings.Contains(label, ellipsis); {
				case !cut && whole == 0:
					whole = w
				case cut && whole != 0:
					t.Errorf("width %d: the key line is cut mid-word, though it was whole at %d: %q", w, whole, label)
				}
				if _, seen := firstAt[label]; !seen {
					firstAt[label] = w
				}
				full = label
			}
			if whole == 0 {
				t.Fatal("no width in the sweep draws the key line whole: this test asserts nothing")
			}
			if want := lipgloss.Width(full) + boxFrameWidth + titleMinBorder; firstAt[full] != want {
				t.Errorf("the full key line %q first appears at width %d, want %d: its %d columns and the edge's frame and border", full, firstAt[full], want, lipgloss.Width(full))
			}
		})
	}
}

// The frame costs a card exactly its two edges: the box is the body's rows and
// two, whatever the wall does. menuRows clips from the bottom and cardFullyDrawn
// decides whether the keys are read at all, so a card a row taller is a card whose
// keys go dead at a height that used to serve. From the narrowest pane up: at 20
// and 21 columns glamour pads a plan past the room it was given and the frame wraps
// that row (deferred.md, 2026-12-09), which the wall neither causes nor changes.
func TestTheWallLeavesEveryCardTheHeightItsBodyHas(t *testing.T) {
	by := Agent{ID: "s1", Name: "sydney"}
	for name, c := range map[string]Card{
		"permission": cardFor(t, recordedAsks(t, permFixture)[0]),
		"question":   cardFor(t, recordedAsks(t, choiceFixture)[0]),
		"plan":       planCard(t),
	} {
		cs := oneCard(c)
		for _, w := range wallWidths {
			if w < minPaneWidth {
				continue
			}
			inner := max(w-cardFrameWidth, 1)
			want := lipgloss.Height(joinBlock(cs.body(c, inner))) + 2
			if got := lipgloss.Height(cs.View(c, w, by, false)); got != want {
				t.Errorf("%s at width %d is %d rows, want the body's %d and the two edges", name, w, got, want)
			}
		}
	}
}

// The wall is drawn where the pane draws the card, with the activity sidebar
// closed: a conversation open and the agent's question asked, then every row of
// the card ends where its top edge does.
func TestAQuestionInAConversationKeepsItsRightWallWithTheSidebarClosed(t *testing.T) {
	for _, width := range []int{narrowColumns, dmTakeoverColumns - 1, 140, 200} {
		t.Run(fmt.Sprintf("%d columns", width), func(t *testing.T) {
			a, _ := asking(t, width)
			if a.layout.ShowRoster {
				a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyCtrlR})
			}
			if a.layout.ShowRoster {
				t.Fatal("⌃R did not close the sidebar, so this test reads a frame with one")
			}
			rows := strings.Split(stripANSI(a.View()), "\n")
			top, bottom := -1, -1
			for i, row := range rows {
				if top < 0 && strings.Contains(row, cardLead) && strings.HasSuffix(strings.TrimRight(row, " "), "╮") {
					top = i
				} else if top >= 0 && strings.Contains(row, "╯") {
					bottom = i
					break
				}
			}
			if top < 0 || bottom < 0 {
				t.Fatalf("no card in the frame:\n%s", strings.Join(rows, "\n"))
			}
			col := utf8.RuneCountInString(strings.TrimRight(rows[top], " ")) - 1
			for i := top + 1; i < bottom; i++ {
				cells := []rune(rows[i])
				if col >= len(cells) || cells[col] != '│' {
					t.Fatalf("row %d of the card has no wall under the top edge's corner (column %d):\n%s", i-top, col, strings.Join(rows[top:bottom+1], "\n"))
				}
			}
		})
	}
}
