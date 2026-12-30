package ui

// ⌃V pastes an image off the system clipboard as an `[Image #N]` chip, falls
// back to the composer's own text paste when there is none, and never attaches
// the same image twice when a terminal's own paste of it arrives as well.
// Every read goes through a fake: no test touches a real clipboard, and none runs
// the text paste, which would.

import (
	"context"
	"errors"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

var ctrlV = tea.KeyMsg{Type: tea.KeyCtrlV}

// clipboardOf is a reader that answers the same every time, and counts its asks.
type clipboardOf struct {
	block core.ImageBlock
	err   error
	asked int
	until time.Time // the deadline of the last ask
}

func (c *clipboardOf) read(ctx context.Context) (core.ImageBlock, error) {
	c.asked++
	c.until, _ = ctx.Deadline()
	return c.block, c.err
}

func (a App) withClipboard(r clipboardImageReader) App {
	a.clipImage = r
	return a
}

// pressCtrlV presses ⌃V and returns the app before its read has come back, with
// the message that read will deliver.
func pressCtrlV(t *testing.T, a App) (App, tea.Msg) {
	t.Helper()
	a, cmd := pressKey(a, ctrlV)
	if cmd == nil {
		t.Fatal("⌃V started no clipboard read")
	}
	for _, msg := range drainBatch(cmd) {
		if m, ok := msg.(clipboardImageMsg); ok {
			return a, m
		}
	}
	t.Fatal("⌃V's command did not deliver a clipboardImageMsg")
	return a, nil
}

// pasteFromClipboard presses ⌃V and folds the answer, returning what the answer
// asked for next.
func pasteFromClipboard(t *testing.T, a App) (App, tea.Cmd) {
	t.Helper()
	a, msg := pressCtrlV(t, a)
	m, cmd := a.Update(msg)
	return m.(App), cmd
}

// isTextPaste is whether a command is, or a batch holds, the composer's own text
// paste. It is compared by identity and never run: running it reads the real
// clipboard. A batch is opened to look inside, which runs none of what it holds;
// Update batches commands, so a bare comparison would miss one.
func isTextPaste(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}
	pc := reflect.ValueOf(cmd).Pointer()
	if pc == reflect.ValueOf(textarea.Paste).Pointer() {
		return true
	}
	// Only Bubble Tea's own batch closure is safe to call. Its name survives inlining
	// into the caller (ui.App.Update.Batch.compactCmds), so the package is not tested.
	if !strings.Contains(runtime.FuncForPC(pc).Name(), "compactCmds") {
		return false
	}
	batch, ok := cmd().(tea.BatchMsg)
	if !ok {
		return false
	}
	for _, c := range batch {
		if isTextPaste(c) {
			return true
		}
	}
	return false
}

func TestCtrlVAttachesTheClipboardImageInMainChat(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)

	a, cmd := pasteFromClipboard(t, a)

	if got := a.composer().Value(); !strings.Contains(got, "[Image #1]") {
		t.Errorf("draft = %q, want an [Image #1] chip", got)
	}
	if imgs := a.composer().Images(); len(imgs) != 1 || imgs[0].Data != onePixelPNG || imgs[0].MediaType != "image/png" {
		t.Errorf("Images() = %+v, want the clipboard's PNG", imgs)
	}
	if isTextPaste(cmd) {
		t.Error("an image was attached and the text paste ran as well")
	}
}

func TestCtrlVAttachesTheClipboardImageInAConversation(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).
		withRoster(rpc.SessionStatus{ID: "s1", Name: "sydney", State: rpc.StateIdle}).
		openDMWith("s1", "sydney").withClipboard(clip.read)

	a, _ = pasteFromClipboard(t, a)
	a = a.withDraft(a.composer().Value() + "what is this?")
	sent, cmd := pressKey(a, tea.KeyMsg{Type: tea.KeyEnter})
	frame := sendFrameOf(t, sent, cmd)

	if len(frame.Images) != 1 || frame.Images[0].Data != onePixelPNG {
		t.Fatalf("send carried %d images, want the clipboard's one", len(frame.Images))
	}
	if frame.Text != "what is this?" {
		t.Errorf("wire text = %q, want the question alone, the chip taken out", frame.Text)
	}
}

// The read is the key's command, never the key itself: the Update loop does no
// I/O, and the read is bounded.
func TestTheClipboardIsReadOffTheUpdateLoopAndBounded(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)

	_, cmd := pressKey(a, ctrlV)
	if clip.asked != 0 {
		t.Fatalf("the clipboard was read %d times inside Update", clip.asked)
	}
	before := time.Now()
	drainBatch(cmd)
	if clip.asked != 1 {
		t.Fatalf("the clipboard was read %d times by the command, want 1", clip.asked)
	}
	if limit := clip.until.Sub(before); limit <= 0 || limit > clipboardReadTimeout+time.Second {
		t.Errorf("the read's deadline is %v out, want about %v", limit, clipboardReadTimeout)
	}
}

// Nothing on the clipboard but text: ⌃V does what it did before this key was
// Wake's, the composer's own text paste, and says nothing.
func TestCtrlVWithNoImageFallsThroughToTheTextPaste(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{err: errNoClipboardImage}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)

	a, cmd := pasteFromClipboard(t, a)

	if !isTextPaste(cmd) {
		t.Error("with no image the composer's text paste did not run")
	}
	if a.composer().Value() != "" {
		t.Errorf("draft = %q, want nothing added by the image path", a.composer().Value())
	}
	if n, ok := notice.Latest(); ok {
		t.Errorf("notice %q: no image on the clipboard is not worth one", n.Text)
	}
}

// A clipboard Wake could not ask - the tool missing, no display - says why, and
// the text paste still runs: a Mac with a broken osascript can still paste words.
func TestCtrlVWithAnUnavailableClipboardSaysSoAndStillPastesText(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{err: clipboardUnavailable{"image paste needs wl-clipboard (Wayland) or xclip (X11), and neither is installed"}}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)

	a, cmd := pasteFromClipboard(t, a)

	if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, "image paste") || !strings.Contains(n.Text, "wl-clipboard") {
		t.Errorf("notice = %+v, want the install advice under image paste", n)
	}
	if !isTextPaste(cmd) {
		t.Error("the text paste did not run behind the notice")
	}
	if strings.Contains(a.composer().Value(), "[Image") {
		t.Errorf("draft = %q, a failed read must leave no chip", a.composer().Value())
	}
}

// An image found and refused is not text: nothing is pasted, the notice says why.
func TestCtrlVWithAnImageTooBigRefusesAndPastesNothing(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{err: errClipboardImageTooBig}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)

	a, cmd := pasteFromClipboard(t, a)

	if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, "larger than 8MB") {
		t.Errorf("notice = %+v, want the size refusal", n)
	}
	if cmd != nil {
		t.Error("a refused image still started a follow-up command (the text paste)")
	}
	if a.composer().Value() != "" {
		t.Errorf("draft = %q, want it untouched", a.composer().Value())
	}
}

// An answer that arrives after the keys moved lands in the pane ⌃V was pressed
// in, and the text paste - which goes to whatever holds the keys - does not run.
func TestCtrlVAnswerFindsItsPaneAfterTheFocusMoved(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).
		withRoster(rpc.SessionStatus{ID: "s1", Name: "sydney", State: rpc.StateIdle}).
		withClipboard(clip.read)
	a, msg := pressCtrlV(t, a) // pressed in main chat
	a = a.openDMWith("s1", "sydney")

	m, _ := a.Update(msg)
	a = m.(App)

	if got := len(a.room.Composer().Images()); got != 1 {
		t.Errorf("main chat holds %d images, want the one pressed there", got)
	}
	if got := len(a.composer().Images()); got != 0 {
		t.Errorf("the pane that has the keys now holds %d images, want none", got)
	}

	clip.err = errNoClipboardImage
	a2, msg2 := pressCtrlV(t, newRoomApp(t).withSize(120, 30).
		withRoster(rpc.SessionStatus{ID: "s1", Name: "sydney", State: rpc.StateIdle}).withClipboard(clip.read))
	a2 = a2.openDMWith("s1", "sydney")
	_, cmd := a2.Update(msg2)
	if isTextPaste(cmd) {
		t.Error("a text paste ran in a pane ⌃V was not pressed in")
	}
}

// A terminal that turns an image into a path (cmux) delivers it as a bracketed
// paste. If it sends ⌃V too, the paste has already attached the image, and the
// key's read must not attach it again.
func TestCtrlVRightAfterAPathPasteAttachesNothingMore(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)
	a = dropImage(t, a, writePNG(t, "shot.png"))

	a, cmd := pasteFromClipboard(t, a)

	if got := len(a.composer().Images()); got != 1 {
		t.Errorf("Images() = %d, want the one the path paste attached", got)
	}
	if isTextPaste(cmd) {
		t.Error("a twin read still ran a text paste")
	}
}

// The other order: ⌃V first, the path paste while the read is out. Whichever
// attaches second is dropped.
func TestAPathPasteWhileTheClipboardIsBeingReadWins(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)
	a, msg := pressCtrlV(t, a)
	a = dropImage(t, a, writePNG(t, "shot.png"))

	m, cmd := a.Update(msg)
	a = m.(App)

	if got := len(a.composer().Images()); got != 1 {
		t.Errorf("Images() = %d, want the path paste's one and not the clipboard's as well", got)
	}
	if isTextPaste(cmd) {
		t.Error("the dropped read still ran a text paste")
	}
}

// ⌃V's read lands first and the terminal's path paste after it: the path paste
// is the twin, and the image is attached once.
func TestAPathPasteAfterTheClipboardImageLandedAttachesNothingMore(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)
	a, _ = pasteFromClipboard(t, a)

	a = dropImage(t, a, writePNG(t, "shot.png"))

	if got := len(a.composer().Images()); got != 1 {
		t.Errorf("Images() = %d, want 1: the path paste is the clipboard image's twin", got)
	}
	if strings.Count(a.composer().Value(), "[Image #") != 1 {
		t.Errorf("draft = %q, want one chip", a.composer().Value())
	}
}

// A path paste that could not be read attached nothing, so it is nobody's twin:
// the clipboard's image still attaches, and the path is put back as it always is.
func TestAFailedPathPasteDoesNotCostTheClipboardImage(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)
	a, msg := pressCtrlV(t, a)
	missing := filepath.Join(t.TempDir(), "gone.png")
	a = dropImage(t, a, missing)

	m, _ := a.Update(msg)
	a = m.(App)

	if got := len(a.composer().Images()); got != 1 {
		t.Errorf("Images() = %d, want the clipboard's image after a failed path read", got)
	}
	if !strings.Contains(a.composer().Value(), missing) {
		t.Errorf("draft = %q, want the unreadable path put back", a.composer().Value())
	}
}

// Two presses a moment apart are two pastes: the guard is for the other source's
// twin of an image, not for an operator who wants it twice.
func TestTwoCtrlVPressesAttachTwice(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)

	a, _ = pasteFromClipboard(t, a)
	a, _ = pasteFromClipboard(t, a)

	if got := len(a.composer().Images()); got != 2 {
		t.Errorf("Images() = %d, want 2", got)
	}
}

// Two files dropped one after the other are two images.
func TestTwoPathPastesAttachTwice(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(120, 30)
	a = dropImage(t, a, writePNG(t, "a.png"))
	a = dropImage(t, a, writePNG(t, "b.png"))

	if got := len(a.composer().Images()); got != 2 {
		t.Errorf("Images() = %d, want 2", got)
	}
}

// The guard has a horizon: an image the other source attached long ago is not a
// twin.
func TestCtrlVLongAfterAPathPasteReadsTheClipboard(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)
	a = dropImage(t, a, writePNG(t, "shot.png"))
	a.attached.at = time.Now().Add(-10 * time.Second)

	a, _ = pasteFromClipboard(t, a)

	if got := len(a.composer().Images()); got != 2 {
		t.Errorf("Images() = %d, want the path paste's and the clipboard's", got)
	}
}

func TestTheTwinWindowIsAMomentNotAMinute(t *testing.T) {
	if pasteTwinWindow <= 0 || pasteTwinWindow > 3*time.Second {
		t.Errorf("pasteTwinWindow = %v: it must cover a terminal's two writes and not a second paste on purpose", pasteTwinWindow)
	}
}

// Pasted words are not an image, and count as nobody's.
func TestAPlainTextPasteDoesNotMakeAClipboardImageATwin(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)
	a, _ = pressKey(a, tea.KeyMsg{Type: tea.KeyRunes, Paste: true, Runes: []rune("some words")})

	a, _ = pasteFromClipboard(t, a)

	if got := len(a.composer().Images()); got != 1 {
		t.Errorf("Images() = %d, want ⌃V to attach after a text paste", got)
	}
}

// Holding the key repeats it: one read at a time, so a held ⌃V is not a process
// per repeat.
func TestCtrlVWhileAReadIsOutStartsNoSecondRead(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)
	a, msg := pressCtrlV(t, a)

	a, again := pressKey(a, ctrlV)
	if again != nil {
		t.Fatal("⌃V with a read still out started another")
	}

	m, _ := a.Update(msg)
	a, _ = pasteFromClipboard(t, m.(App)) // the answer came back: the key reads again
	if got := len(a.composer().Images()); got != 2 {
		t.Errorf("Images() = %d, want 2: the first read's and the later press's", got)
	}
}

// ⌃V is somebody who has stopped choosing: it closes a rewind picker the way
// every other key that reaches the box does, or the next ↵ rewinds instead of
// sending.
func TestCtrlVClosesAnOpenRewindPicker(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: imageBlockFor(t)}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)
	a.rewind = RewindPicker{Session: "s1"}

	a, _ = pressKey(a, ctrlV)

	if a.rewind.Open() {
		t.Error("⌃V left the rewind picker open: the next ↵ would choose a prompt to rewind to")
	}
}

func TestAPathPasteClosesAnOpenRewindPicker(t *testing.T) {
	fresh(t)
	a := newRoomApp(t).withSize(120, 30)
	a.rewind = RewindPicker{Session: "s1"}

	a, _ = pastePath(a, writePNG(t, "shot.png"))

	if a.rewind.Open() {
		t.Error("a pasted image path left the rewind picker open")
	}
}

// A failed drop is a notice that says "image drop", and a failed clipboard read
// is one that says "image paste" and never puts a path back (it has none).
func TestAFailedFileDropStillSaysImageDrop(t *testing.T) {
	fresh(t)
	dropImage(t, newRoomApp(t).withSize(120, 30), "/nonexistent-wake-dir/gone.png")
	if n, ok := notice.Latest(); !ok || !strings.HasPrefix(n.Text, "image drop:") {
		t.Errorf("notice = %+v, want the drop's own prefix", n)
	}
}

func TestAClipboardImageOverTheTotalBudgetIsRefusedByName(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{block: core.ImageBlock{MediaType: "image/jpeg", Data: strings.Repeat("A", 7<<20)}}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)
	a, _ = pasteFromClipboard(t, a)
	a, _ = pasteFromClipboard(t, a)

	if got := len(a.composer().Images()); got != 1 {
		t.Errorf("Images() = %d, want 1: the second would pass the frame budget", got)
	}
	if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, "the clipboard image would take the message past") {
		t.Errorf("notice = %+v, want the budget refusal naming the clipboard image", n)
	}
}

func TestAReadFailureErrorKeepsItsText(t *testing.T) {
	fresh(t)
	clip := &clipboardOf{err: errors.New("the clipboard image is image/bmp, which Wake cannot send")}
	a := newRoomApp(t).withSize(120, 30).withClipboard(clip.read)
	_, cmd := pasteFromClipboard(t, a)
	if cmd != nil {
		t.Error("a refusal started a follow-up")
	}
	if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, "image/bmp") {
		t.Errorf("notice = %+v, want the refusal's own words", n)
	}
}

// A menu drawn over the composer hides the chip an image attaches to the draft under it, so whichever menu is
// up when an image lands is down by then (the one-menu rule, BUG-112: the list of menus is closeMenus's, not a
// second one here). A menu that owns every key (the search boxes, /resume, /mcp) keeps ⌃V and the key never
// reaches the paste, so nothing attaches and it stays; a path paste is read above every menu and always does.
func TestAnImageThatAttachesLeavesNoMenuUpOverIt(t *testing.T) {
	fresh(t)
	attached := map[string]int{}
	for _, menu := range oneMenus() {
		for _, how := range []string{"a pasted path", "ctrl+v"} {
			t.Run(menu.name+"/"+how, func(t *testing.T) {
				clip := &clipboardOf{block: imageBlockFor(t)}
				a := clickAgent(t, blueFleet(t, 200, 40), "s1").withClipboard(clip.read)
				a = menu.open(a)
				if !menu.up(a) {
					t.Fatalf("setup: %s did not open", menu.name)
				}
				var cmd tea.Cmd
				if how == "ctrl+v" {
					a, cmd = pressKey(a, ctrlV)
				} else {
					a, cmd = pastePath(a, writePNG(t, "shot.png"))
				}
				for _, msg := range drainBatch(cmd) {
					switch msg.(type) {
					case imageDropMsg, clipboardImageMsg:
						m, _ := a.Update(msg)
						a = m.(App)
					}
				}
				if len(a.composer().Images()) == 0 {
					return
				}
				attached[how]++
				if up := menusUp(a); len(up) != 0 {
					t.Errorf("%s attached an image and left %v up over it after %s", how, up, menu.name)
				}
			})
		}
	}
	if attached["a pasted path"] < len(oneMenus()) || attached["ctrl+v"] == 0 {
		t.Errorf("attached %v: every menu takes a pasted path, and ⌃V must reach the paste over at least one", attached)
	}
}
