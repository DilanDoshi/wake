package ui

// Reading an image off the system clipboard, for ⌃V (imagepaste.go): read-only, on the key, with the tool
// each platform already has - osascript on a Mac, wl-paste or xclip on Linux - and through the drop path's own
// sniff (imageBlockOf). The runner is a parameter, so a test answers from a table and touches no clipboard.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	// clipboardReadTimeout bounds one read, and clipboardWaitDelay how long a child still holding the output
	// may hold it past that: a hung tool is killed at the first and the read returns by the sum.
	clipboardReadTimeout = 3 * time.Second
	clipboardWaitDelay   = time.Second

	// macTypeRoom is what osascript prints besides the base64: a type word and a space.
	macTypeRoom = 64

	// clipboardTypesLimit bounds a tool's list of the clipboard's types, and clipboardStderrLimit the stderr
	// kept to say what went wrong.
	clipboardTypesLimit  = 64 << 10
	clipboardStderrLimit = 512
)

// macOutputLimit is the most osascript is let print: a full-size image as base64 and its type word.
const macOutputLimit = (maxImageBytes+2)/3*4 + macTypeRoom

var (
	// errNoClipboardImage is a clipboard holding nothing Wake could send as an
	// image - empty, text, or a selection the tool answers with a non-zero exit.
	errNoClipboardImage = errors.New("no image on the clipboard")

	// errClipLimit is a read cut off at its limit.
	errClipLimit = errors.New("clipboard output past its limit")

	// errClipboardImageTooBig is an image found and refused for its size.
	errClipboardImageTooBig = fmt.Errorf("the clipboard image is larger than %dMB", maxImageBytes>>20)
)

// clipboardUnavailable is a clipboard Wake could not ask: the tool is missing or
// failed, or there is no display. Unlike a refusal it says nothing about what
// the clipboard holds, so ⌃V still tries its text paste behind the notice.
type clipboardUnavailable struct{ why string }

func (e clipboardUnavailable) Error() string { return e.why }

// runClip runs one command and returns what it printed, or errClipLimit when
// that would be more than limit bytes.
type runClip func(ctx context.Context, argv []string, limit int) ([]byte, error)

// clipboardImageReader is one read of the system clipboard's image.
type clipboardImageReader func(ctx context.Context) (core.ImageBlock, error)

// systemClipboardImage is the read on this machine.
func systemClipboardImage(ctx context.Context) (core.ImageBlock, error) {
	return readClipboardImage(ctx, runtime.GOOS, os.Getenv, exec.LookPath, execClip)
}

// readClipboardImage is the clipboard's image: a block, errNoClipboardImage,
// clipboardUnavailable, or a refusal that says why the image it found cannot go.
func readClipboardImage(ctx context.Context, goos string, env func(string) string,
	look func(string) (string, error), run runClip) (core.ImageBlock, error) {
	switch goos {
	case "darwin":
		return readMacImage(ctx, run)
	case "linux":
		return readLinuxImage(ctx, env, look, run)
	}
	return core.ImageBlock{}, clipboardUnavailable{"image paste is not available on " + goos}
}

// macReadScript prints the pasteboard's best image as `<type> <base64>`, or
// `none`. A TIFF-only pasteboard (what some apps copy) is converted to PNG, and
// the script reads only: it never names a call that writes the pasteboard.
const macReadScript = `ObjC.import("AppKit");
var pb = $.NSPasteboard.generalPasteboard;
var found = "none";
["public.png", "public.jpeg", "com.compuserve.gif", "public.tiff"].some(function (t) {
  var d = pb.dataForType(t);
  if (d.isNil()) return false;
  if (t == "public.tiff") {
    var rep = $.NSBitmapImageRep.imageRepWithData(d);
    if (rep.isNil()) return false;
    d = rep.representationUsingTypeProperties($.NSBitmapImageFileTypePNG, $());
  }
  found = t + " " + ObjC.unwrap(d.base64EncodedStringWithOptions(0));
  return true;
});
found;`

// macClipboardTool is the Mac's one reader; ClipboardImageReadable looks for it by this name.
const macClipboardTool = "osascript"

func readMacImage(ctx context.Context, run runClip) (core.ImageBlock, error) {
	out, err := run(ctx, []string{macClipboardTool, "-l", "JavaScript", "-e", macReadScript}, macOutputLimit)
	if err != nil {
		return core.ImageBlock{}, clipFailure(macClipboardTool, err)
	}
	answer := strings.TrimSpace(string(out))
	if answer == "none" {
		return core.ImageBlock{}, errNoClipboardImage
	}
	_, encoded, ok := strings.Cut(answer, " ")
	if !ok {
		return core.ImageBlock{}, clipboardUnavailable{"osascript gave an answer Wake could not read"}
	}
	data, err := base64.StdEncoding.DecodeString(encoded)
	if err != nil {
		return core.ImageBlock{}, clipboardUnavailable{"osascript gave an answer Wake could not read"}
	}
	return clipboardBlock(data)
}

// clipboardBlock is image bytes as a block, refused past the cap or when they
// are no image Wake sends.
func clipboardBlock(data []byte) (core.ImageBlock, error) {
	if len(data) == 0 {
		return core.ImageBlock{}, errNoClipboardImage // listed, then gone: the clipboard changed between the two asks
	}
	if len(data) > maxImageBytes {
		return core.ImageBlock{}, errClipboardImageTooBig
	}
	return imageBlockOf(data, "the clipboard image")
}

// clipFailure is what a failed read means: past its limit is a refusal, and
// anything else is a tool that could not run.
func clipFailure(tool string, err error) error {
	if errors.Is(err, errClipLimit) {
		return errClipboardImageTooBig
	}
	return clipboardUnavailable{tool + ": " + err.Error()}
}

// nothingCopied are the words wl-paste and xclip give a clipboard with nothing of the kind asked for - an
// empty one, or a type that is not on it - recorded 2026-12-29 (`Nothing is copied`, `target TARGETS not
// available`, `not available as requested type`). Their other failures (no display, no server) are not these.
var nothingCopied = []string{"Nothing is copied", "not available"}

// linuxFailure is clipFailure with one more case: a tool that exits 1 with those words, or none, has nothing
// to give, which is no image and no reason for a notice. A tool killed by a signal exits -1 and is not that.
func linuxFailure(tool string, err error) error {
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() > 0 {
		words := strings.TrimPrefix(err.Error(), exit.Error())
		if words == "" || slices.ContainsFunc(nothingCopied, func(w string) bool { return strings.Contains(words, w) }) {
			return errNoClipboardImage
		}
	}
	return clipFailure(tool, err)
}

// linuxImageTypes are the clipboard types Wake takes, best first.
var linuxImageTypes = []string{"image/png", "image/jpeg", "image/gif", "image/webp"}

// linuxReader is one clipboard tool's two questions: what types are on it, and
// the bytes of one.
type linuxReader struct {
	name string
	list []string
	get  func(mime string) []string
}

// linuxReaders are the tools in the order tried, each for the display it serves.
var linuxReaders = []struct {
	display string
	linuxReader
}{
	{"WAYLAND_DISPLAY", linuxReader{"wl-paste", []string{"wl-paste", "--list-types"},
		func(t string) []string { return []string{"wl-paste", "--no-newline", "--type", t} }}},
	{"DISPLAY", linuxReader{"xclip", []string{"xclip", "-selection", "clipboard", "-t", "TARGETS", "-o"},
		func(t string) []string { return []string{"xclip", "-selection", "clipboard", "-t", t, "-o"} }}},
}

func readLinuxImage(ctx context.Context, env func(string) string,
	look func(string) (string, error), run runClip) (core.ImageBlock, error) {
	tool, err := linuxClipboardReader(env, look)
	if err != nil {
		return core.ImageBlock{}, err
	}
	listed, err := run(ctx, tool.list, clipboardTypesLimit)
	if errors.Is(err, errClipLimit) {
		return core.ImageBlock{}, clipboardUnavailable{tool.name + " listed more clipboard types than Wake reads"}
	}
	if err != nil {
		return core.ImageBlock{}, linuxFailure(tool.name, err)
	}
	mime, err := chooseImageType(strings.Fields(string(listed)), env)
	if err != nil {
		return core.ImageBlock{}, err
	}
	data, err := run(ctx, tool.get(mime), maxImageBytes)
	if err != nil {
		return core.ImageBlock{}, linuxFailure(tool.name, err)
	}
	return clipboardBlock(data)
}

// linuxClipboardReader is the first installed tool whose display this session has.
func linuxClipboardReader(env func(string) string, look func(string) (string, error)) (linuxReader, error) {
	for _, r := range linuxReaders {
		if hasDisplayTool(env, look, r.display, r.name) {
			return r.linuxReader, nil
		}
	}
	if env("WAYLAND_DISPLAY") == "" && env("DISPLAY") == "" {
		return linuxReader{}, clipboardUnavailable{"no display: the clipboard can only be read inside a graphical session"}
	}
	return linuxReader{}, clipboardUnavailable{"image paste needs wl-clipboard (Wayland) or xclip (X11), and neither is installed"}
}

// chooseImageType is the best type Wake takes among the clipboard's, or why
// there is none: nothing image-shaped is no image, and an image of a type Wake
// cannot send is named, since a refusal that says what it found can be acted on.
func chooseImageType(types []string, env func(string) string) (string, error) {
	have := map[string]bool{}
	other := ""
	for _, t := range types {
		have[t] = true
		if other == "" && strings.HasPrefix(t, "image/") {
			other = t
		}
	}
	for _, want := range linuxImageTypes {
		if have[want] {
			return want, nil
		}
	}
	if other == "" {
		return "", errNoClipboardImage
	}
	hint := ""
	if env("WSL_DISTRO_NAME") != "" {
		hint = "; on WSL, save the picture as a file and drop that in"
	}
	return "", fmt.Errorf("the clipboard image is %s, which Wake cannot send (it takes PNG, JPEG, GIF and WebP)%s", other, hint)
}

// execClip is the real runner. Output past the limit is dropped as it arrives and reported once the command
// ends (bangOutput: the command is not killed for what it printed, and the deadline bounds one that prints for
// ever); clipboardWaitDelay keeps a child holding the pipe from holding the read.
func execClip(ctx context.Context, argv []string, limit int) ([]byte, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.WaitDelay = clipboardWaitDelay
	out, stderr := &bangOutput{limit: limit}, &bangOutput{limit: clipboardStderrLimit}
	cmd.Stdout, cmd.Stderr = out, stderr
	err := cmd.Run()
	switch {
	case out.truncated:
		return nil, errClipLimit
	case ctx.Err() != nil:
		return nil, fmt.Errorf("%s did not answer in time", argv[0])
	case err != nil:
		if msg, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n"); msg != "" {
			return nil, fmt.Errorf("%w: %s", err, msg)
		}
		return nil, err
	}
	return out.buf, nil
}
