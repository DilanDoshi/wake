package ui

// A key that leaves the caret on the row the view was settled for does not settle it again
// (composersettle.go). What that must not change is the box: it draws what a composer that
// repositions in full on every key draws, whatever was typed, held, put in or resized before.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"math/rand"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/bubbles/cursor"
	tea "github.com/charmbracelet/bubbletea"
)

// viewOp is one thing that can happen to a composer, named for the failure message.
type viewOp struct {
	name  string
	apply func(Composer) Composer
}

func keyOp(name string, k tea.KeyMsg) viewOp {
	return viewOp{name, func(c Composer) Composer { c, _ = c.Update(k); return c }}
}

func runeOp(s string) viewOp {
	return keyOp("type "+fmt.Sprintf("%q", s), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)})
}

func pasteOp(s string) viewOp {
	return keyOp("paste "+fmt.Sprintf("%q", s), tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s), Paste: true})
}

func wheelOp(lines int) viewOp {
	return viewOp{fmt.Sprintf("wheel %d", lines), func(c Composer) Composer { c, _ = c.Wheel(lines); return c }}
}

func draftOp(text string) viewOp {
	return viewOp{"put in a draft of " + fmt.Sprint(strings.Count(text, "\n")+1) + " lines", func(c Composer) Composer { return c.WithDraft(text) }}
}

func resizeOp(width, bound int) viewOp {
	return viewOp{fmt.Sprintf("resize to %d wide, %d rows", width, bound), func(c Composer) Composer {
		return c.SetWidth(width).WithMaxRows(bound)
	}}
}

func caretOp(offset int) viewOp {
	return viewOp{fmt.Sprintf("click at rune %d", offset), func(c Composer) Composer {
		return c.placeCursor(c.Value(), offset).reposition()
	}}
}

var (
	opUp, opDown       = keyOp("↑", tea.KeyMsg{Type: tea.KeyUp}), keyOp("↓", tea.KeyMsg{Type: tea.KeyDown})
	opLeft, opRight    = keyOp("←", tea.KeyMsg{Type: tea.KeyLeft}), keyOp("→", tea.KeyMsg{Type: tea.KeyRight})
	opHome, opEnd      = keyOp("ctrl+a", tea.KeyMsg{Type: tea.KeyCtrlA}), keyOp("ctrl+e", tea.KeyMsg{Type: tea.KeyCtrlE})
	opBackspace        = keyOp("⌫", tea.KeyMsg{Type: tea.KeyBackspace})
	opDelete           = keyOp("⌦", tea.KeyMsg{Type: tea.KeyDelete})
	opNewline          = keyOp("⌃J", tea.KeyMsg{Type: tea.KeyCtrlJ})
	opSpace            = keyOp("space", tea.KeyMsg{Type: tea.KeySpace, Runes: []rune{' '}})
	opKillLine         = keyOp("ctrl+k", tea.KeyMsg{Type: tea.KeyCtrlK})
	opKillWord         = keyOp("ctrl+w", tea.KeyMsg{Type: tea.KeyCtrlW})
	opBlink            = viewOp{"blink", func(c Composer) Composer { c, _ = c.Update(cursor.BlinkMsg{}); return c }}
	opWheelDownMessage = viewOp{"a wheel message through Update", func(c Composer) Composer {
		c, _ = c.Update(tea.MouseMsg{Action: tea.MouseActionPress, Button: tea.MouseButtonWheelDown})
		return c
	}}
)

// reference is c made to settle its view in full at its next reposition, which is what every
// composer did before the mark.
func reference(c Composer) Composer { c.settled = settledAt{}; return c }

// agree runs ops on two composers made alike, one marking where its view is settled and one
// made to settle it in full before every op, and fails on the first op after which the two
// draw a different box or hold a different draft.
func agree(t *testing.T, start func() Composer, ops []viewOp) {
	t.Helper()
	a, b := start(), start()
	for i, op := range ops {
		a, b = op.apply(a), op.apply(reference(b))
		width := a.taWidth + textAreaFrameWidth
		if a.Value() != b.Value() {
			t.Fatalf("after op %d (%s) the drafts differ:\n%q\n%q", i, op.name, a.Value(), b.Value())
		}
		if got, want := a.View(width), b.View(width); got != want {
			names := make([]string, i+1)
			for j := range names {
				names[j] = ops[j].name
			}
			t.Fatalf("after op %d (%s) the box differs from the one a full reposition draws\nops: %s\nmarked:\n%s\nin full:\n%s",
				i, op.name, strings.Join(names, ", "), got, want)
		}
	}
}

// longDraft is a box already past its bound with the caret at the end of it, settled.
func longDraft(width, bound, lines int) func() Composer {
	return func() Composer {
		return NewComposer().SetWidth(width).WithMaxRows(bound).WithDraft(tallDraft(lines))
	}
}

func randomViewOp(r *rand.Rand) viewOp {
	words := []string{"a", "retry", "日本語", "x" + strings.Repeat("y", 30), strings.Repeat("z", 12), "😀"}
	word := func() string { return words[r.Intn(len(words))] }
	text := func() string {
		var b strings.Builder
		for range 1 + r.Intn(40) {
			b.WriteString(word())
			b.WriteString([]string{" ", "", "\n", "  "}[r.Intn(4)])
		}
		return b.String()
	}
	switch n := r.Intn(30); {
	case n < 7:
		return runeOp(word())
	case n < 9:
		return opSpace
	case n < 11:
		return opBackspace
	case n == 11:
		return opDelete
	case n == 12:
		return opNewline
	case n < 16:
		return []viewOp{opUp, opDown}[n%2]
	case n < 18:
		return []viewOp{opLeft, opRight}[n%2]
	case n == 18:
		return []viewOp{opHome, opEnd}[r.Intn(2)]
	case n == 19:
		return []viewOp{opKillLine, opKillWord}[r.Intn(2)]
	case n == 20:
		return pasteOp(text())
	case n < 23:
		return wheelOp([]int{-6, -2, 1, 3, 9}[r.Intn(5)])
	case n == 23:
		return draftOp(text())
	case n == 24:
		return viewOp{"reset", func(c Composer) Composer { return c.Reset() }}
	case n == 25:
		return resizeOp(minComposerWidth+r.Intn(70), 1+r.Intn(maxComposerRows))
	case n == 26:
		return caretOp(r.Intn(400))
	case n == 27:
		return opBlink
	case n == 28:
		return opWheelDownMessage
	default:
		return runeOp(word())
	}
}

// Over random keys, wheel holds, drafts put in, resets, resizes, clicks and messages, a composer
// that marks where its view is settled draws what one that settles it in full does.
func TestTheSettleMarkIsHeldToTheFullReposition(t *testing.T) {
	r := rand.New(rand.NewSource(3))
	for seq := range 36 {
		width := []int{minComposerWidth, 14, 30, 60}[seq%4]
		bound := 1 + seq%maxComposerRows
		draft := tallDraft(8+seq%20) + " " + strings.Repeat("wrapped ", seq%9*6)
		ops := make([]viewOp, 60)
		for i := range ops {
			ops[i] = randomViewOp(r)
		}
		agree(t, func() Composer {
			return NewComposer().SetWidth(width).WithMaxRows(bound).WithDraft(draft)
		}, ops)
	}
}

// The mark names four things, and each is one a key can leave alone while the view still has to
// move. A draft of thirty rows, the caret at its end and a box of five, then one op that moves
// what the field names and nothing else the others do.
func TestTheSettleMarkNamesTheCaretLine(t *testing.T) {
	agree(t, longDraft(40, 5, 30), []viewOp{opUp, opUp, opDown, opUp})
}

func TestTheSettleMarkNamesTheCaretRow(t *testing.T) {
	// One logical line of thirty rows, so the caret moves between wrapped rows of the same line.
	line := strings.Repeat("word ", 150)
	agree(t, func() Composer {
		return NewComposer().SetWidth(30).WithMaxRows(5).WithDraft(line)
	}, []viewOp{opUp, opUp, opUp, opDown, opUp})
}

func TestTheSettleMarkNamesTheWrapWidth(t *testing.T) {
	// The caret at the start of the last line is on its row 0 at either width, but the rows
	// above it are twice as many at the narrow one.
	wide := strings.TrimSuffix(strings.Repeat(strings.Repeat("w", 50)+"\n", 30), "\n")
	agree(t, func() Composer {
		return NewComposer().SetWidth(80).WithMaxRows(5).WithDraft(wide)
	}, []viewOp{opHome, resizeOp(40, 5), resizeOp(80, 5), resizeOp(40, 5)})
}

func TestTheSettleMarkNamesTheBound(t *testing.T) {
	agree(t, longDraft(40, 5, 30), []viewOp{resizeOp(40, 3), resizeOp(40, 8), resizeOp(40, 5)})
}

// A window of rows that read alike - a draft that ends in blank lines - is one a loop that stops
// when two draws read the same stops in early: the box grown from three rows to nine over such a
// draft was left short of the caret's row, and with the mark nothing healed it. The caret's row is
// the box's last whatever the rows around it read.
func TestABoxGrownOverBlankLinesDrawsTheCaretOnItsLastRow(t *testing.T) {
	for _, blanks := range []int{12, 30} {
		start := func() Composer {
			return NewComposer().SetWidth(40).WithMaxRows(3).WithDraft("notes:\n" + strings.Repeat("\n", blanks))
		}
		ops := []viewOp{resizeOp(40, 9), runeOp("x")}
		agree(t, start, ops)
		c := start()
		for _, op := range ops {
			c = op.apply(c)
		}
		rows := drawnTail(c, 40)
		if len(rows) != 9 || rows[len(rows)-1] != "x" {
			t.Errorf("%d blank lines: the box draws %q, want nine rows with the typed x on the last", blanks, rows)
		}
	}
}

// What moves the view without moving the caret clears the mark, and each is held to it by a key
// that would otherwise find the mark matching.
func TestTheSettleMarkIsClearedByTheWheelsHold(t *testing.T) {
	agree(t, longDraft(40, 5, 30), []viewOp{wheelOp(9), runeOp("x"), wheelOp(-3), opBackspace})
}

func TestTheSettleMarkIsClearedByADraftPutIn(t *testing.T) {
	// Two drafts of the same shape: the caret ends on the same row of both, and SetValue has
	// reset the view to the top of the second.
	agree(t, longDraft(40, 5, 30), []viewOp{draftOp(tallDraft(30)), runeOp("x")})
}

func TestTheSettleMarkIsClearedByAMouseMessage(t *testing.T) {
	agree(t, longDraft(40, 5, 30), []viewOp{opWheelDownMessage, runeOp("x"), opBackspace})
}

// A space is typed like any character, a blink moves nothing and neither costs the draft a
// layout: both land in the mark and leave the view where it was.
func TestAKeyAlongTheRowAndABlinkDrawTheSameAsAFullReposition(t *testing.T) {
	agree(t, longDraft(40, 5, 30), []viewOp{opSpace, runeOp("ab"), opLeft, opRight, opBackspace, opDelete, opBlink, opHome, opEnd})
}

// Every call that can move bubbles' view is one that keeps the mark honest. A new one fails this
// until it is added here with the way it does: the list is what a reader of composersettle.go
// is promised, so it is read off the source, not kept beside it. It reads calls written on the
// box's `ta` field, so a call through an alias of it (`ta := &c.ta`) is not seen.
func TestEveryCallThatMovesTheViewKeepsTheSettleMark(t *testing.T) {
	want := []string{
		"Update:Composer.Update",       // clears the mark for a mouse message; a key's caret row is the mark's to compare
		"Update:Composer.heldUpdate",   // a held view's mark was cleared by showFrom, and what it returns is repositioned
		"Update:Composer.reposition",   // settles the view and sets the mark
		"Update:Composer.showFrom",     // clears the mark
		"SetValue:Composer.setValue",   // clears the mark; the only SetValue on the box's own text area
		"caretTo:Composer.showFrom",    // clears the mark
		"caretTo:Composer.placeCursor", // moves the caret, whose row is what the mark is compared with
	}
	var got []string
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	ownText := func(e ast.Expr) bool { // c.ta, or &c.ta
		if u, ok := e.(*ast.UnaryExpr); ok {
			e = u.X
		}
		sel, ok := e.(*ast.SelectorExpr)
		return ok && sel.Sel.Name == "ta"
	}
	for _, f := range files {
		if f.IsDir() || !strings.HasSuffix(f.Name(), ".go") || strings.HasSuffix(f.Name(), "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, f.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			owner := fn.Name.Name
			if fn.Recv != nil {
				recv := fn.Recv.List[0].Type
				if star, ok := recv.(*ast.StarExpr); ok {
					recv = star.X
				}
				owner = fmt.Sprint(recv) + "." + owner
				if id, ok := recv.(*ast.Ident); ok {
					owner = id.Name + "." + fn.Name.Name
				}
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch fun := call.Fun.(type) {
				case *ast.Ident:
					if fun.Name == "caretTo" && ownText(call.Args[0]) {
						got = append(got, "caretTo:"+owner)
					}
				case *ast.SelectorExpr:
					if ownText(fun.X) && slices.Contains([]string{"Update", "SetValue", "Reset"}, fun.Sel.Name) {
						got = append(got, fun.Sel.Name+":"+owner)
					}
				}
				return true
			})
		}
	}
	slices.Sort(got)
	got = slices.Compact(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the calls that move the box's view are\n%s\nwant\n%s\n(a new one must keep composersettle.go's mark: clear it, or move the caret's row, and be added to the list)",
			strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
