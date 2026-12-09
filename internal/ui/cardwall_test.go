package ui

// A card keeps its right wall (the 2026-12-02 gap in deferred.md, closed here).
//
// titledBox once clipped a padded body to the edge, so every card lost its right
// `│` and a column of padding and the row was padded back out with blanks. The
// right sidebar hid it: its own border sits in the next column, so a card read as
// closed. These tests read each kind of card whole, at widths where nothing sits
// beside it.

import (
	"fmt"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// wallWidths are the widths a card is drawn at: the floor, the narrowest pane
// (minPaneWidth is 24), and widths either side of every breakpoint the card's own
// layout turns on (a preview panel splits the body at wide ones).
var wallWidths = []int{minBlockWidth, 24, 40, 52, 80, 100, 140, 200}

// wallCard is one kind of card drawn at a width, as the pane draws it.
type wallCard struct {
	name string
	draw func(width int) string
	// fixed is a card whose key line is one sentence the card does not fit to its
	// room (deferred.md, 2026-12-09): below about 52 columns the edge cuts it.
	fixed bool
}

// wallCards are the four kinds of card: a permission, a question with a preview
// panel, a plan and the team-quit confirm. The first three are recordings of what
// Claude asked; the confirm is the Picker that draws through the same cardFrame.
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

// Every row of a card ends in the wall (or a corner) at the card's own width, so
// the right column is a single rule top to bottom.
func TestEveryCardKeepsItsRightWallAtEveryWidth(t *testing.T) {
	for _, c := range wallCards(t) {
		t.Run(c.name, func(t *testing.T) {
			for _, w := range wallWidths {
				rows := strings.Split(stripANSI(c.draw(w)), "\n")
				for i, row := range rows {
					if got := lipgloss.Width(row); got != w {
						t.Fatalf("width %d: row %d is %d wide: %q", w, i, got, row)
					}
					want := "│"
					switch i {
					case 0:
						want = "╮"
					case len(rows) - 1:
						want = "╯"
					}
					if !strings.HasSuffix(row, want) {
						t.Fatalf("width %d: row %d should end in %q, the card's right column:\n%s", w, i, want, strings.Join(rows, "\n"))
					}
				}
			}
		})
	}
}

// keyLabel is the words set into a card's bottom edge.
var keyLabel = regexp.MustCompile(`^╰─ (.*?) ─+╯$`)

// A card's key line is budgeted what the bottom edge really keeps for a label
// (titleRoom), not the card's inner width, which is four columns more. So once a
// card draws its line whole it draws it whole at every wider width - a clause is
// dropped whole, never cut - and a wider card never says less. The narrowest
// panes, where even the shortest line does not fit and the edge cuts it, are the
// deferred entry's (the arming hint is appended unfitted), so the sweep starts
// where a card first draws its line whole.
func TestACardsKeyLineIsNeverCutByItsBottomEdge(t *testing.T) {
	for _, c := range wallCards(t) {
		if c.fixed {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			whole, widest := 0, 0
			for w := wallWidths[1]; w <= 140; w++ {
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
			}
			if whole == 0 {
				t.Fatal("no width in the sweep draws the key line whole: this test asserts nothing")
			}
		})
	}
}

// The frame costs a card exactly its two edges: the box is the body's rows and
// two, whatever the wall does. menuRows clips from the bottom and cardFullyDrawn
// decides whether the keys are read at all, so a card a row taller is a card whose
// keys go dead at a height that used to serve. From the narrowest pane up: at the
// 20-column floor glamour pads a plan past the room it was given and the frame
// wraps that row, which the wall neither causes nor changes.
func TestTheWallLeavesEveryCardTheHeightItsBodyHas(t *testing.T) {
	by := Agent{ID: "s1", Name: "sydney"}
	for name, c := range map[string]Card{
		"permission": cardFor(t, recordedAsks(t, permFixture)[0]),
		"question":   cardFor(t, recordedAsks(t, choiceFixture)[0]),
		"plan":       planCard(t),
	} {
		cs := oneCard(c)
		for _, w := range wallWidths[1:] {
			inner := max(max(w, minBlockWidth)-cardFrameWidth, 1)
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
