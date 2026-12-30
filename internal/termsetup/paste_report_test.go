package termsetup

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// arrivals builds a finished check: what ⌘V saw, then what ⌃V saw.
func arrivals(cmdV, ctrlV []func(PasteProbe) PasteProbe) PasteProbe {
	p := PasteProbe{}
	for _, f := range cmdV {
		p = f(p)
	}
	p = p.Next()
	for _, f := range ctrlV {
		p = f(p)
	}
	return p.Next()
}

var (
	aPath   = func(p PasteProbe) PasteProbe { return p.Pasted("/tmp/shot.png", true) }
	someTxt = func(p PasteProbe) PasteProbe { return p.Pasted("hello", false) }
	nothing = func(p PasteProbe) PasteProbe { return p.Pasted("", false) }
	aByte   = func(p PasteProbe) PasteProbe { return p.CtrlV() }
	aTyped  = func(p PasteProbe) PasteProbe { return p.Typed() }
	none    = []func(PasteProbe) PasteProbe(nil)
)

func one(f func(PasteProbe) PasteProbe) []func(PasteProbe) PasteProbe {
	return []func(PasteProbe) PasteProbe{f}
}

func TestThePasteReportSaysWhatArrivedAndWhatWakeDoesWithIt(t *testing.T) {
	for _, tc := range []struct {
		name   string
		p      PasteProbe
		reads  bool
		want   []string
		unwant []string
	}{
		{
			name: "a terminal that pastes the image's path, as cmux does",
			p:    arrivals(one(aPath), none),
			want: []string{"✔ ⌘V with an image", "path", "reads that as an image to attach", "✘ ⌃V", "nothing arrived"},
		},
		{
			name:  "a path and the ⌃V byte together are both said",
			p:     arrivals([]func(PasteProbe) PasteProbe{aPath, aByte}, one(aByte)),
			reads: true,
			want:  []string{"✔ ⌘V with an image", "path", "⌃V key", "✔ ⌃V", "attaches the image once"},
		},
		{
			name:   "a path and the byte together, where nothing reads the clipboard, promise no single attach",
			p:      arrivals([]func(PasteProbe) PasteProbe{aPath, aByte}, one(aByte)),
			want:   []string{"✔ ⌘V with an image", "reads that as an image to attach"},
			unwant: []string{"attaches the image once"},
		},
		{
			name: "a terminal that sends nothing for ⌘V, where Wake cannot read the clipboard",
			p:    arrivals(none, one(aByte)),
			want: []string{"✘ ⌘V with an image", "nothing arrived", "drag the file", "✘ ⌃V", "a ⌃V key", "no way to read an image off this machine's clipboard"},
			unwant: []string{
				"paste a copied image with ⌃V",
			},
		},
		{
			name:   "the same, where Wake can read the clipboard",
			p:      arrivals(none, one(aByte)),
			reads:  true,
			want:   []string{"✘ ⌘V with an image", "nothing arrived", "paste a copied image with ⌃V", "✔ ⌃V", "pastes the clipboard's image"},
			unwant: []string{"no way to read an image off this machine's clipboard", "drag the file", "attaches the image once"},
		},
		{
			name:   "⌘V turned into ⌃V by the terminal works where Wake reads the clipboard",
			p:      arrivals(one(aByte), one(aByte)),
			reads:  true,
			want:   []string{"✔ ⌘V with an image", "⌃V key"},
			unwant: []string{"attaches the image once"},
		},
		{
			name: "⌘V turned into ⌃V does not work where it does not",
			p:    arrivals(one(aByte), one(aByte)),
			want: []string{"✘ ⌘V with an image", "⌃V key", "no way to read an image off this machine's clipboard"},
		},
		{
			name: "an empty paste is said, and Wake's lack of a use for it",
			p:    arrivals(one(nothing), none),
			want: []string{"✘ ⌘V with an image", "empty paste", "does not act on"},
		},
		{
			name: "typed characters are an unbracketed paste",
			p:    arrivals(one(aTyped), none),
			want: []string{"✘ ⌘V with an image", "typed characters", "did not bracket"},
			unwant: []string{
				"nothing arrived: this terminal sends nothing for it",
			},
		},
		{
			name:   "⌃V answered by an image's path, as macOS terminals do, works and is the way",
			p:      arrivals(none, one(aPath)),
			want:   []string{"✘ ⌘V with an image", "✔ ⌃V", "a paste of the image's path", "paste a copied image with ⌃V"},
			unwant: []string{"drag the file"},
		},
		{
			name:   "a ⌃V that failed carries no advice of its own",
			p:      arrivals(one(aPath), none),
			want:   []string{"✔ ⌘V with an image", "✘ ⌃V"},
			unwant: []string{"instead:"},
		},
		{
			name:   "⌃V is not the way when it did not arrive, even where Wake can read the clipboard",
			p:      arrivals(none, none),
			reads:  true,
			want:   []string{"✘ ⌘V with an image", "drag the file"},
			unwant: []string{"paste a copied image with ⌃V"},
		},
		{
			name: "a paste of text is not the image",
			p:    arrivals(one(someTxt), none),
			want: []string{"✘ ⌘V with an image", "text", "not the image"},
		},
		{
			name: "a ⌃V that arrives as a paste, not a key",
			p:    arrivals(none, one(someTxt)),
			want: []string{"✘ ⌃V", "text", "instead of a key"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(PasteReport(AppleTerminal, tc.p, tc.reads, 0), "\n")
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("the report does not say %q:\n%s", want, got)
				}
			}
			for _, unwant := range tc.unwant {
				if strings.Contains(got, unwant) {
					t.Errorf("the report says %q:\n%s", unwant, got)
				}
			}
		})
	}
}

func TestThePasteReportNamesTheTerminalAndReadsNothing(t *testing.T) {
	lines := PasteReport(ITerm2, arrivals(none, none), false, 0)
	if !strings.Contains(lines[0], "paste check - iTerm2") {
		t.Errorf("the first line does not name the check and the terminal: %q", lines[0])
	}
	if !strings.Contains(strings.Join(lines, "\n"), "reads no clipboard") {
		t.Errorf("the report does not say it read no clipboard:\n%s", strings.Join(lines, "\n"))
	}
}

func TestThePasteReportFitsTheWindow(t *testing.T) {
	for name, p := range map[string]PasteProbe{
		"a path with the byte, then text": arrivals([]func(PasteProbe) PasteProbe{aPath, aByte}, one(someTxt)),
		"nothing at all, so advice":       arrivals(none, none),
		"ended at once, not checked":      PasteProbe{},
		"ended after ⌘V":                  PasteProbe{}.Next(),
		"typed characters":                arrivals(one(aTyped), one(aTyped)),
	} {
		for _, width := range []int{MinWrapWidth, 80, 100} {
			for _, reads := range []bool{false, true} {
				for _, row := range PasteReport(Ghostty, p, reads, width) {
					if ansi.StringWidth(row) > width {
						t.Errorf("%s, reads %v, at %d columns this row is %d cells: %q", name, reads, width, ansi.StringWidth(row), row)
					}
				}
			}
		}
	}
}

// A check ended early (q, esc, ⌃C) says nothing of the pastes it never asked for: a
// diagnostic that calls an unasked ⌃V "kept by the terminal" is a false one.
func TestAnEarlyEndLeavesTheUnaskedPastesNotChecked(t *testing.T) {
	for _, tc := range []struct {
		name string
		p    PasteProbe
		want []string
		not  []string
	}{
		{
			name: "ended at once",
			p:    PasteProbe{},
			want: []string{"- ⌘V with an image", "- ⌃V", "not checked"},
			not:  []string{"✘", "✔", "nothing arrived"},
		},
		{
			name: "a path arrived and the person quit before moving on",
			p:    PasteProbe{}.Pasted("/tmp/shot.png", true),
			want: []string{"✔ ⌘V with an image", "- ⌃V", "not checked"},
			not:  []string{"✘", "nothing arrived"},
		},
		{
			name: "moved on from ⌘V with nothing, then quit",
			p:    PasteProbe{}.Next(),
			want: []string{"✘ ⌘V with an image", "nothing arrived", "- ⌃V", "not checked"},
			not:  []string{"kept ⌃V"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(PasteReport(Ghostty, tc.p, false, 0), "\n")
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("the report does not say %q:\n%s", want, got)
				}
			}
			for _, not := range tc.not {
				if strings.Contains(got, not) {
					t.Errorf("the report says %q:\n%s", not, got)
				}
			}
		})
	}
}

// The end of `wake setup-terminal` says how to paste an image, and where to find out what
// the terminal sends; where Wake cannot read an image off the clipboard it does not send the
// person to a Ctrl+V that would only paste text.
func TestThePasteNoteSaysHowToPasteAnImageWhereItCanBeRead(t *testing.T) {
	got := PasteNote(true)
	for _, want := range []string{"paste an image with Ctrl+V", "--check-paste", "turns the image into a file path (cmux does)"} {
		if !strings.Contains(got, want) {
			t.Errorf("the note does not say %q: %q", want, got)
		}
	}
	if strings.Contains(got, "anywhere") {
		t.Errorf("the note says Ctrl+V works anywhere, which the check can show it does not: %q", got)
	}
	if strings.ContainsAny(got, "\n\r") || strings.Count(got, "`")%2 != 0 {
		t.Errorf("the note is not one line with its backticks closed: %q", got)
	}
}

func TestThePasteNoteDoesNotSendYouToACtrlVThatCannotPasteAnImage(t *testing.T) {
	got := PasteNote(false)
	if strings.Contains(got, "paste an image with Ctrl+V") {
		t.Errorf("the note sends the person to Ctrl+V where Wake cannot read an image: %q", got)
	}
	for _, want := range []string{"Ctrl+V cannot read one", "wl-clipboard or xclip", "--check-paste", "turns the image into a file path (cmux does)"} {
		if !strings.Contains(got, want) {
			t.Errorf("the note does not say %q: %q", want, got)
		}
	}
	if strings.ContainsAny(got, "\n\r") || strings.Count(got, "`")%2 != 0 {
		t.Errorf("the note is not one line with its backticks closed: %q", got)
	}
}
