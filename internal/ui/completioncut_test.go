package ui

// A directory bigger than one read takes is listed from its first pathScanMax
// entries, in the order the filesystem gives them. A name typed past those has
// to be read for, or `@node_modules/react` is never offered however much of it
// is typed (BUG-97).

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/rpc"
)

// bigDir is a directory of pathScanMax+88 files named f1000...; the names one
// unfiltered read leaves out depend on the filesystem's order, so the test asks
// the read rather than assuming one.
func bigDir(t *testing.T) (dir string, unread []string) {
	t.Helper()
	dir = workdir(t)
	var names []string
	for i := range pathScanMax + 88 {
		name := "f" + strconv.Itoa(1000+i)
		names = append(names, name)
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0o600); err != nil {
			t.Fatalf("write: %v", err)
		}
	}
	read, cut := readDirBounded(dir, "")
	if !cut {
		t.Fatalf("a directory of %d files was read whole", len(names))
	}
	for _, name := range names {
		if !slices.ContainsFunc(read, func(e pathEntry) bool { return e.name == name }) {
			unread = append(unread, name)
		}
	}
	if len(unread) == 0 {
		t.Fatalf("one read left no file out of %d", len(names))
	}
	return dir, unread
}

func listingApp(t *testing.T, dir string) App {
	t.Helper()
	fresh(t)
	return newRoomApp(t).withSize(200, 40).withRoster(
		rpc.SessionStatus{ID: "s1", Name: "alex", Dir: dir, State: rpc.StateIdle},
	)
}

// typeAnswering types text a rune at a time, answering each directory read the
// moment it is out the way Bubble Tea would, and counts the reads.
func typeAnswering(t *testing.T, a App, text string) (App, int) {
	t.Helper()
	var reads int
	for _, r := range text {
		m, _ := a.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		a = m.(App)
		for a.completion.paths.out != "" {
			if reads++; reads > 3*len(text) {
				t.Fatalf("%d reads typing %q: the menu keeps asking for a listing it already holds", reads, text)
			}
			m, _ = a.Update(scanPaths(a.completion.paths.out, a.completion.paths.outFilter)())
			a = m.(App)
		}
	}
	return a, reads
}

// A name the first read left out is offered once it is typed.
func TestANameBeyondTheFirstReadOfABigDirectoryIsOfferedWhenTyped(t *testing.T) {
	dir, unread := bigDir(t)
	want := agentPrefix + unread[0]
	got := listingApp(t, dir).withDraft(want).completion.offers
	if !slices.Contains(got, want) {
		t.Errorf("typing %q in a directory of %d files offered %d names, none of them it: "+
			"it was past the %d the first read took and was never read for",
			want, pathScanMax+88, len(got), pathScanMax)
	}
}

// Narrowing a prefix reads again only while the listing is cut: one that was
// not holds every longer prefix, so typing on is free.
func TestTypingOnThroughACutDirectoryReadsOnlyUntilItsListingIsWhole(t *testing.T) {
	dir, _ := bigDir(t)
	// Every name matches `f1`; `f15` leaves the hundred of f1500-f1599.
	a, _ := typeAnswering(t, listingApp(t, dir), agentPrefix+"f15")
	if a.completion.paths.cut {
		t.Fatalf("a hundred names for `f15` is a listing cut at %d", pathScanMax)
	}
	a, reads := typeAnswering(t, a, "99")
	if reads != 0 {
		t.Errorf("typing two more characters over a whole listing read the directory %d times", reads)
	}
	if got := a.completion.offers; !slices.Equal(got, []string{agentPrefix + "f1599"}) {
		t.Errorf("`@f1599` offers %q, want just it", got)
	}
}

// A backspace within the prefix the listing was read for is answered by it; one
// past it has to read again, since what it holds is only the names for the
// longer prefix.
func TestABackspaceBeyondTheReadPrefixReadsAgain(t *testing.T) {
	dir, _ := bigDir(t)
	a, _ := typeAnswering(t, listingApp(t, dir), agentPrefix+"f159") // read for `f15`, whole
	back := func(a App) App {
		m, _ := a.Update(tea.KeyMsg{Type: tea.KeyBackspace})
		return m.(App)
	}
	a = back(a) // `@f15`: still the prefix it was read for
	if a.completion.paths.out != "" {
		t.Fatalf("`@f15` asked for a read: the listing is of exactly that prefix")
	}
	a = back(a) // `@f1`: shorter than it
	if a.completion.paths.out == "" {
		t.Fatalf("`@f1` asked for no read: its listing holds only what begins f15")
	}
	m, _ := a.Update(scanPaths(a.completion.paths.out, a.completion.paths.outFilter)())
	a = m.(App)
	if got := len(a.completion.offers); got != pathScanMax {
		t.Errorf("`@f1` offers %d names, want the %d one read keeps of the %d that begin f1", got, pathScanMax, pathScanMax+88)
	}
}

// A directory one read holds whole is read once, whatever is typed.
func TestADirectoryOneReadHoldsIsReadOnce(t *testing.T) {
	files := make([]string, 40)
	for i := range files {
		files[i] = "g" + strconv.Itoa(100+i)
	}
	a, reads := typeAnswering(t, listingApp(t, workdir(t, files...)), agentPrefix+"g12")
	if reads != 1 {
		t.Errorf("typing into a directory of %d files read it %d times, want once", len(files), reads)
	}
	if got := len(a.completion.offers); got != 10 {
		t.Errorf("`@g12` offers %d names, want the ten g120-g129", got)
	}
}

// What a read keeps is the names that begin with the prefix, any case, up to
// the bound - and says when there were more.
func TestAFilteredReadKeepsOnlyThePrefixAndSaysWhenItIsCut(t *testing.T) {
	dir := workdir(t, "Readme.md", "README.txt", "real.go", "other.go")
	got, cut := readDirBounded(dir, "re")
	names := make([]string, len(got))
	for i, e := range got {
		names[i] = e.name
	}
	slices.Sort(names)
	if want := []string{"README.txt", "Readme.md", "real.go"}; !slices.Equal(names, want) || cut {
		t.Errorf("the read for `re` kept %q cut=%v, want %q whole", names, cut, want)
	}

	big, _ := bigDir(t)
	if got, cut := readDirBounded(big, "f1"); len(got) != pathScanMax || !cut {
		t.Errorf("the read for `f1` over %d matches kept %d cut=%v, want %d and cut", pathScanMax+88, len(got), cut, pathScanMax)
	}
	if got, cut := readDirBounded(big, "f15"); len(got) != 100 || cut {
		t.Errorf("the read for `f15` kept %d cut=%v, want the hundred whole", len(got), cut)
	}
}
