package ui

// Reading an image off the system clipboard: what each platform's reader asks
// for, and what it makes of the answer. No real clipboard anywhere - every
// test hands the reader a runner that answers from a table, and one asserts
// the macOS script never writes.

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

// pngBytes is the 1x1 PNG the drop tests use, as the raw bytes a clipboard tool
// would hand over.
func pngBytes(t *testing.T) []byte {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(onePixelPNG)
	if err != nil {
		t.Fatalf("decode test png: %v", err)
	}
	return raw
}

// jpegBytes is a payload that sniffs as image/jpeg, whatever follows the magic.
func jpegBytes(n int) []byte {
	b := make([]byte, n)
	b[0], b[1], b[2] = 0xFF, 0xD8, 0xFF
	return b
}

// call is one command the reader ran.
type call struct {
	argv  []string
	limit int
}

// fakeRun answers each command from answer, and keeps what it was asked.
type fakeRun struct {
	calls  []call
	answer func(argv []string) ([]byte, error)
}

func (f *fakeRun) run(_ context.Context, argv []string, limit int) ([]byte, error) {
	f.calls = append(f.calls, call{argv: argv, limit: limit})
	return f.answer(argv)
}

// envOf is a lookup over a fixed environment.
func envOf(kv map[string]string) func(string) string {
	return func(k string) string { return kv[k] }
}

// installed is a PATH lookup that finds exactly the named programs.
func installed(names ...string) func(string) (string, error) {
	return func(n string) (string, error) {
		for _, have := range names {
			if have == n {
				return "/usr/bin/" + n, nil
			}
		}
		return "", exec.ErrNotFound
	}
}

// exitError is what a clipboard tool's non-zero exit looks like to the runner.
func exitError(t *testing.T) error {
	t.Helper()
	err := exec.Command("sh", "-c", "exit 1").Run()
	var ee *exec.ExitError
	if !errors.As(err, &ee) {
		t.Fatalf("could not make an ExitError: %v", err)
	}
	return err
}

func TestMacReadsAnImageAsPNGOffTheClipboard(t *testing.T) {
	f := &fakeRun{answer: func([]string) ([]byte, error) {
		return []byte("public.tiff " + onePixelPNG + "\n"), nil
	}}
	block, err := readClipboardImage(context.Background(), "darwin", envOf(nil), installed(), f.run)
	if err != nil {
		t.Fatalf("a clipboard image was refused: %v", err)
	}
	if block.MediaType != "image/png" || block.Data != onePixelPNG {
		t.Errorf("block = %q %.20q..., want the clipboard's PNG as it came", block.MediaType, block.Data)
	}
	if len(f.calls) != 1 || f.calls[0].argv[0] != "osascript" {
		t.Fatalf("ran %v, want one osascript call", f.calls)
	}
}

func TestMacWithNoImageSaysSo(t *testing.T) {
	f := &fakeRun{answer: func([]string) ([]byte, error) { return []byte("none\n"), nil }}
	_, err := readClipboardImage(context.Background(), "darwin", envOf(nil), installed(), f.run)
	if !errors.Is(err, errNoClipboardImage) {
		t.Errorf("err = %v, want errNoClipboardImage", err)
	}
}

func TestMacFailuresAreUnavailableNotNoImage(t *testing.T) {
	for name, answer := range map[string]func([]string) ([]byte, error){
		"osascript missing": func([]string) ([]byte, error) { return nil, exec.ErrNotFound },
		"script error":      func([]string) ([]byte, error) { return nil, errors.New("osascript: execution error") },
		"unreadable answer": func([]string) ([]byte, error) { return []byte("public.png not base64 !!"), nil },
		"answer with no data": func([]string) ([]byte, error) {
			return []byte("public.png"), nil
		},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeRun{answer: answer}
			_, err := readClipboardImage(context.Background(), "darwin", envOf(nil), installed(), f.run)
			var un clipboardUnavailable
			if !errors.As(err, &un) {
				t.Errorf("err = %v, want clipboardUnavailable so the text paste still runs", err)
			}
		})
	}
}

func TestAnImageOverTheCapIsRefusedNotPasted(t *testing.T) {
	big := base64.StdEncoding.EncodeToString(jpegBytes(maxImageBytes + 1))
	for name, answer := range map[string]func([]string) ([]byte, error){
		"decoded size over the cap": func([]string) ([]byte, error) { return []byte("public.jpeg " + big), nil },
		"the runner hit its limit":  func([]string) ([]byte, error) { return nil, errClipLimit },
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeRun{answer: answer}
			_, err := readClipboardImage(context.Background(), "darwin", envOf(nil), installed(), f.run)
			if err == nil || !strings.Contains(err.Error(), "larger than 8MB") {
				t.Fatalf("err = %v, want a refusal naming the 8MB cap", err)
			}
			var un clipboardUnavailable
			if errors.As(err, &un) || errors.Is(err, errNoClipboardImage) {
				t.Errorf("err = %v: an image found and refused is neither unavailable nor absent", err)
			}
		})
	}
}

func TestBytesThatAreNotAnImageAreRefusedWhateverTheTypeSaid(t *testing.T) {
	text := base64.StdEncoding.EncodeToString([]byte("hello, not a picture"))
	f := &fakeRun{answer: func([]string) ([]byte, error) { return []byte("public.png " + text), nil }}
	_, err := readClipboardImage(context.Background(), "darwin", envOf(nil), installed(), f.run)
	if err == nil || !strings.Contains(err.Error(), "not a PNG, JPEG, GIF, or WebP") {
		t.Errorf("err = %v, want the sniff's refusal", err)
	}
}

func TestLinuxWaylandAsksForTypesThenTheBestImage(t *testing.T) {
	f := &fakeRun{answer: func(argv []string) ([]byte, error) {
		if argv[1] == "--list-types" {
			return []byte("text/plain\nimage/jpeg\nimage/png\n"), nil
		}
		return pngBytes(t), nil
	}}
	env := envOf(map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"})
	block, err := readClipboardImage(context.Background(), "linux", env, installed("wl-paste", "xclip"), f.run)
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
	if block.MediaType != "image/png" {
		t.Errorf("media type = %q, want PNG preferred over JPEG", block.MediaType)
	}
	if len(f.calls) != 2 {
		t.Fatalf("ran %d commands, want the type listing and one read", len(f.calls))
	}
	if got := strings.Join(f.calls[1].argv, " "); got != "wl-paste --no-newline --type image/png" {
		t.Errorf("read = %q, want wl-paste to be asked for the one PNG type", got)
	}
}

func TestLinuxX11UsesXclipForTypesAndData(t *testing.T) {
	f := &fakeRun{answer: func(argv []string) ([]byte, error) {
		if argv[len(argv)-2] == "TARGETS" {
			return []byte("TARGETS\nimage/webp\n"), nil
		}
		return append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), make([]byte, 16)...), nil
	}}
	env := envOf(map[string]string{"DISPLAY": ":0"})
	block, err := readClipboardImage(context.Background(), "linux", env, installed("xclip"), f.run)
	if err != nil {
		t.Fatalf("refused: %v", err)
	}
	if block.MediaType != "image/webp" {
		t.Errorf("media type = %q, want image/webp", block.MediaType)
	}
	if got := strings.Join(f.calls[1].argv, " "); got != "xclip -selection clipboard -t image/webp -o" {
		t.Errorf("read = %q", got)
	}
}

// A Wayland session whose wl-paste is missing still has XWayland's clipboard
// when xclip and DISPLAY are there.
func TestLinuxFallsBackToXclipWhenWlPasteIsMissing(t *testing.T) {
	f := &fakeRun{answer: func(argv []string) ([]byte, error) { return []byte("text/plain"), nil }}
	env := envOf(map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"})
	_, err := readClipboardImage(context.Background(), "linux", env, installed("xclip"), f.run)
	if !errors.Is(err, errNoClipboardImage) {
		t.Fatalf("err = %v, want no image", err)
	}
	if f.calls[0].argv[0] != "xclip" {
		t.Errorf("ran %v, want xclip since wl-paste is not installed", f.calls[0].argv)
	}
}

func TestLinuxWithNoToolsNamesWhatToInstall(t *testing.T) {
	f := &fakeRun{answer: func([]string) ([]byte, error) { t.Fatal("nothing should run"); return nil, nil }}
	env := envOf(map[string]string{"WAYLAND_DISPLAY": "wayland-0", "DISPLAY": ":0"})
	_, err := readClipboardImage(context.Background(), "linux", env, installed(), f.run)
	var un clipboardUnavailable
	if !errors.As(err, &un) {
		t.Fatalf("err = %v, want clipboardUnavailable", err)
	}
	if !strings.Contains(err.Error(), "wl-clipboard") || !strings.Contains(err.Error(), "xclip") {
		t.Errorf("err = %q, want both tools named", err)
	}
}

func TestLinuxWithNoDisplayHasNoClipboardToRead(t *testing.T) {
	f := &fakeRun{answer: func([]string) ([]byte, error) { t.Fatal("nothing should run"); return nil, nil }}
	_, err := readClipboardImage(context.Background(), "linux", envOf(nil), installed("wl-paste", "xclip"), f.run)
	var un clipboardUnavailable
	if !errors.As(err, &un) || !strings.Contains(err.Error(), "display") {
		t.Errorf("err = %v, want clipboardUnavailable naming the missing display", err)
	}
}

// A clipboard with nothing to list answers with a non-zero exit - the same as
// no image, and no reason for a notice.
func TestLinuxANonZeroExitFromTheListingIsNoImage(t *testing.T) {
	ee := exitError(t)
	f := &fakeRun{answer: func([]string) ([]byte, error) { return nil, ee }}
	env := envOf(map[string]string{"DISPLAY": ":0"})
	_, err := readClipboardImage(context.Background(), "linux", env, installed("xclip"), f.run)
	if !errors.Is(err, errNoClipboardImage) {
		t.Errorf("err = %v, want no image", err)
	}
}

func TestLinuxATextOnlyClipboardIsNoImage(t *testing.T) {
	f := &fakeRun{answer: func([]string) ([]byte, error) { return []byte("text/plain\nUTF8_STRING\n"), nil }}
	env := envOf(map[string]string{"WAYLAND_DISPLAY": "w"})
	_, err := readClipboardImage(context.Background(), "linux", env, installed("wl-paste"), f.run)
	if !errors.Is(err, errNoClipboardImage) {
		t.Errorf("err = %v, want no image", err)
	}
}

// A BMP is what WSLg hands over for a Windows screenshot. Wake has no BMP
// decoder, so it says what it found and, on WSL, what to do instead.
func TestLinuxAnImageTypeWakeCannotSendIsNamed(t *testing.T) {
	f := &fakeRun{answer: func([]string) ([]byte, error) { return []byte("image/bmp\n"), nil }}
	plain := envOf(map[string]string{"WAYLAND_DISPLAY": "w"})
	_, err := readClipboardImage(context.Background(), "linux", plain, installed("wl-paste"), f.run)
	if err == nil || !strings.Contains(err.Error(), "image/bmp") {
		t.Fatalf("err = %v, want the unsupported type named", err)
	}
	if strings.Contains(err.Error(), "WSL") {
		t.Errorf("err = %q, mentions WSL off WSL", err)
	}
	wsl := envOf(map[string]string{"WAYLAND_DISPLAY": "w", "WSL_DISTRO_NAME": "Ubuntu"})
	_, err = readClipboardImage(context.Background(), "linux", wsl, installed("wl-paste"), f.run)
	if err == nil || !strings.Contains(err.Error(), "WSL") {
		t.Errorf("err = %v, want WSL's way round (save the picture as a file, drop it in)", err)
	}
	var un clipboardUnavailable
	if errors.As(err, &un) {
		t.Error("an image found and refused must not fall through to a text paste")
	}
}

func TestLinuxReadOverTheLimitIsRefused(t *testing.T) {
	f := &fakeRun{answer: func(argv []string) ([]byte, error) {
		if argv[1] == "--list-types" {
			return []byte("image/png"), nil
		}
		return nil, errClipLimit
	}}
	_, err := readClipboardImage(context.Background(), "linux", envOf(map[string]string{"WAYLAND_DISPLAY": "w"}), installed("wl-paste"), f.run)
	if err == nil || !strings.Contains(err.Error(), "larger than 8MB") {
		t.Errorf("err = %v, want the 8MB refusal", err)
	}
	if got := f.calls[1].limit; got != maxImageBytes {
		t.Errorf("read limit = %d, want the cap, %d", got, maxImageBytes)
	}
}

func TestOtherSystemsHaveNoImagePaste(t *testing.T) {
	f := &fakeRun{answer: func([]string) ([]byte, error) { t.Fatal("nothing should run"); return nil, nil }}
	_, err := readClipboardImage(context.Background(), "windows", envOf(nil), installed(), f.run)
	var un clipboardUnavailable
	if !errors.As(err, &un) {
		t.Errorf("err = %v, want clipboardUnavailable", err)
	}
}

// The real runner, on harmless programs: it returns what a command printed, cuts
// one that prints past its limit and stops one that never ends.
func TestExecClipReturnsStdout(t *testing.T) {
	out, err := execClip(context.Background(), []string{"sh", "-c", "printf abc"}, 100)
	if err != nil || string(out) != "abc" {
		t.Errorf("out, err = %q, %v", out, err)
	}
}

func TestExecClipStopsAtTheLimit(t *testing.T) {
	_, err := execClip(context.Background(), []string{"head", "-c", "1000000", "/dev/zero"}, 1000)
	if !errors.Is(err, errClipLimit) {
		t.Errorf("err = %v, want errClipLimit", err)
	}
}

func TestExecClipStopsOnTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := execClip(ctx, []string{"sleep", "30"}, 100)
	if err == nil {
		t.Fatal("a command that never ends returned no error")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %v: the timeout did not stop the command", took)
	}
}

func TestExecClipNamesAMissingProgram(t *testing.T) {
	_, err := execClip(context.Background(), []string{"wake-no-such-clipboard-tool"}, 100)
	if !errors.Is(err, exec.ErrNotFound) {
		t.Errorf("err = %v, want exec.ErrNotFound", err)
	}
}

// exitWith is a non-zero exit that said something on stderr, as execClip returns one.
func exitWith(t *testing.T, msg string) error {
	t.Helper()
	return fmt.Errorf("%w: %s", exitError(t), msg)
}

// What the tools really say, recorded 2026-12-29 in a throwaway container: xclip under Xvfb, wl-paste under
// a headless sway, each against an empty clipboard, a text one and one holding a PNG. A clipboard with nothing
// of the kind asked for is a non-zero exit with these words, and is no image.
func TestLinuxToolsSayingThereIsNothingThereAreNoImage(t *testing.T) {
	for name, tool := range map[string]struct{ env, installed, stderr string }{
		"xclip, an empty clipboard":      {"DISPLAY", "xclip", "Error: target TARGETS not available"},
		"wl-paste, an empty clipboard":   {"WAYLAND_DISPLAY", "wl-paste", "Nothing is copied"},
		"wl-paste, the type went away":   {"WAYLAND_DISPLAY", "wl-paste", `Clipboard content is not available as requested type "image/png"`},
		"a tool that exits 1 and is mum": {"DISPLAY", "xclip", ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeRun{answer: func([]string) ([]byte, error) {
				if tool.stderr == "" {
					return nil, exitError(t)
				}
				return nil, exitWith(t, tool.stderr)
			}}
			_, err := readClipboardImage(context.Background(), "linux", envOf(map[string]string{tool.env: "x"}), installed(tool.installed), f.run)
			if !errors.Is(err, errNoClipboardImage) {
				t.Errorf("err = %v, want no image: %q is a clipboard with nothing to give", err, tool.stderr)
			}
		})
	}
}

// A tool that cannot reach the clipboard says why, and the notice carries its words.
func TestLinuxToolsThatCannotReachTheClipboardSaySo(t *testing.T) {
	for name, tool := range map[string]struct{ env, installed, stderr string }{
		"xclip, a stale DISPLAY":    {"DISPLAY", "xclip", "Error: Can't open display: :77"},
		"wl-paste, no server":       {"WAYLAND_DISPLAY", "wl-paste", "Failed to connect to a Wayland server: No such file or directory"},
		"wl-paste, no seat":         {"WAYLAND_DISPLAY", "wl-paste", "The compositor does not seem to implement seat, which is required for wl-clipboard to work"},
		"a tool killed by a signal": {"DISPLAY", "xclip", ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := &fakeRun{answer: func([]string) ([]byte, error) {
				if tool.stderr == "" {
					return nil, killedError(t)
				}
				return nil, exitWith(t, tool.stderr)
			}}
			_, err := readClipboardImage(context.Background(), "linux", envOf(map[string]string{tool.env: "x"}), installed(tool.installed), f.run)
			var un clipboardUnavailable
			if !errors.As(err, &un) {
				t.Fatalf("err = %v, want clipboardUnavailable: nothing is known about what the clipboard holds", err)
			}
			if tool.stderr != "" && !strings.Contains(err.Error(), tool.stderr) {
				t.Errorf("err = %q, want the tool's own words in the notice", err)
			}
		})
	}
}

// killedError is what a command ended by a signal looks like to the runner: an ExitError whose code is -1.
func killedError(t *testing.T) error {
	t.Helper()
	cmd := exec.Command("sleep", "30")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = cmd.Process.Kill()
	err := cmd.Wait()
	var ee *exec.ExitError
	if !errors.As(err, &ee) || ee.ExitCode() != -1 {
		t.Fatalf("could not make a killed ExitError: %v", err)
	}
	return err
}

// A type listing past its limit is a clipboard Wake cannot read, not an image over the cap.
func TestLinuxAListingPastItsLimitIsNotAnImageRefusal(t *testing.T) {
	f := &fakeRun{answer: func([]string) ([]byte, error) { return nil, errClipLimit }}
	_, err := readClipboardImage(context.Background(), "linux", envOf(map[string]string{"WAYLAND_DISPLAY": "w"}), installed("wl-paste"), f.run)
	var un clipboardUnavailable
	if !errors.As(err, &un) {
		t.Errorf("err = %v, want clipboardUnavailable", err)
	}
	if err != nil && strings.Contains(err.Error(), "8MB") {
		t.Errorf("err = %q: no image was involved", err)
	}
	if got := f.calls[0].limit; got != clipboardTypesLimit {
		t.Errorf("listing limit = %d, want %d", got, clipboardTypesLimit)
	}
}

// A clipboard that changed between the listing and the read hands over nothing.
func TestLinuxAnImageListedAndThenNotThereIsNoImage(t *testing.T) {
	f := &fakeRun{answer: func(argv []string) ([]byte, error) {
		if argv[1] == "--list-types" {
			return []byte("image/png"), nil
		}
		return nil, nil
	}}
	_, err := readClipboardImage(context.Background(), "linux", envOf(map[string]string{"WAYLAND_DISPLAY": "w"}), installed("wl-paste"), f.run)
	if !errors.Is(err, errNoClipboardImage) {
		t.Errorf("err = %v, want no image rather than \"not a PNG\"", err)
	}
}

// A tool that hangs is killed at the deadline and is reported as a clipboard that did not answer, never as
// an empty one: a kill is not "nothing there".
func TestAToolThatNeverAnswersIsUnavailableNotNoImage(t *testing.T) {
	hang := func(ctx context.Context, _ []string, limit int) ([]byte, error) {
		return execClip(ctx, []string{"sleep", "30"}, limit)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Millisecond)
	defer cancel()
	start := time.Now()
	_, err := readClipboardImage(ctx, "linux", envOf(map[string]string{"WAYLAND_DISPLAY": "w"}), installed("wl-paste"), hang)
	var un clipboardUnavailable
	if !errors.As(err, &un) || !strings.Contains(err.Error(), "in time") {
		t.Errorf("err = %v, want clipboardUnavailable saying it did not answer in time", err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("took %v", took)
	}
}

// A tool that leaves a child holding its output must not hold the read past WaitDelay.
func TestExecClipDoesNotWaitForAChildHoldingThePipe(t *testing.T) {
	start := time.Now()
	_, _ = execClip(context.Background(), []string{"sh", "-c", "sleep 4 & echo hi"}, 100)
	if took := time.Since(start); took > 3*time.Second {
		t.Errorf("took %v: a child holding the pipe held the read", took)
	}
}

// The numbers the reader is held to are asserted, not trusted.
func TestTheClipboardReadsAreBounded(t *testing.T) {
	full := base64.StdEncoding.EncodedLen(maxImageBytes)
	if macOutputLimit < full || macOutputLimit > full+1024 {
		t.Errorf("macOutputLimit = %d: it must fit a full-size image's base64 (%d) with room for its type word and no more", macOutputLimit, full)
	}
	if clipboardReadTimeout < time.Second || clipboardReadTimeout > 5*time.Second {
		t.Errorf("clipboardReadTimeout = %v, want a few seconds", clipboardReadTimeout)
	}
	f := &fakeRun{answer: func([]string) ([]byte, error) { return []byte("none"), nil }}
	_, _ = readClipboardImage(context.Background(), "darwin", envOf(nil), installed(), f.run)
	if got := f.calls[0].limit; got != macOutputLimit {
		t.Errorf("osascript's output limit = %d, want %d", got, macOutputLimit)
	}
}

// The script reads one way - dataForType - and names the general pasteboard once, so the one line a test
// swaps for a private pasteboard is the one place it can read from.
func TestTheMacScriptReadsOnlyThroughDataForType(t *testing.T) {
	for _, call := range regexp.MustCompile(`\bpb\.(\w+)`).FindAllStringSubmatch(macReadScript, -1) {
		if call[1] != "dataForType" {
			t.Errorf("the macOS script calls pb.%s: it may read through dataForType and nothing else", call[1])
		}
	}
	if got := strings.Count(macReadScript, "$.NSPasteboard.generalPasteboard"); got != 1 {
		t.Errorf("the script names the general pasteboard %d times, want once", got)
	}
}

// The real script, run by the real osascript against a pasteboard of its own - never the general one, so
// nothing the operator copied is read or changed.
func TestTheMacScriptReadsAPrivatePasteboard(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("osascript is the Mac's")
	}
	if _, err := exec.LookPath("osascript"); err != nil {
		t.Skip("no osascript")
	}
	name := fmt.Sprintf("wake-test-%d-%d", os.Getpid(), time.Now().UnixNano())
	board := fmt.Sprintf("$.NSPasteboard.pasteboardWithName(%q)", name)
	osa := func(script string) (string, error) {
		out, err := exec.Command("osascript", "-l", "JavaScript", "-e", script).Output()
		return strings.TrimSpace(string(out)), err
	}
	t.Cleanup(func() { _, _ = osa(`ObjC.import("AppKit"); ` + board + `.releaseGlobally; "ok"`) })
	read := func() string {
		t.Helper()
		out, err := osa(strings.Replace(macReadScript, "$.NSPasteboard.generalPasteboard", board, 1))
		if err != nil {
			t.Fatalf("the script failed: %v", err)
		}
		return out
	}
	seed := func(body string) {
		t.Helper()
		if _, err := osa(`ObjC.import("AppKit"); var pb = ` + board + `; pb.clearContents; ` + body + ` "ok"`); err != nil {
			t.Skipf("could not seed a private pasteboard here: %v", err)
		}
	}

	seed("")
	if got := read(); got != "none" {
		t.Errorf("an empty pasteboard read %.40q, want none", got)
	}
	seed(`pb.setStringForType("only words", "public.utf8-plain-text");`)
	if got := read(); got != "none" {
		t.Errorf("a text-only pasteboard read %.40q, want none", got)
	}
	seed(`pb.setDataForType($.NSData.alloc.initWithBase64EncodedStringOptions("` + onePixelPNG + `", 0), "public.png");`)
	if got := read(); got != "public.png "+onePixelPNG {
		t.Errorf("a PNG pasteboard read %.60q, want the PNG as it was", got)
	}
	seed(`var img = $.NSImage.alloc.initWithSize($.NSMakeSize(4,4)); img.lockFocus; $.NSColor.redColor.set;
		$.NSBezierPath.fillRect($.NSMakeRect(0,0,4,4)); img.unlockFocus;
		pb.setDataForType(img.TIFFRepresentation, "public.tiff");`)
	got := read()
	typ, encoded, _ := strings.Cut(got, " ")
	raw, err := base64.StdEncoding.DecodeString(encoded)
	if typ != "public.tiff" || err != nil || http.DetectContentType(raw) != "image/png" {
		t.Errorf("a TIFF-only pasteboard read %.60q (%v), want its PNG conversion", got, err)
	}
}
