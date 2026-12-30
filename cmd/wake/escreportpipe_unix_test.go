//go:build unix

package main

import (
	"os"
	"testing"
)

// escLast runs on the pipe's reads and, like focusLast, not inside a paste:
// every byte there is the paste's, however it looks.
//
// Mutation check: running escLast in a paste fails the "body" step; not running
// it outside one fails the first and the last.
func TestTheInputPipeMovesAnEscBehindMotionExceptInsideAPaste(t *testing.T) {
	pipe, feed, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = pipe.Close(); _ = feed.Close() })
	r := &alignedPipe{File: pipe}
	read := func(in string) string {
		t.Helper()
		if _, err := feed.WriteString(in); err != nil {
			t.Fatal(err)
		}
		buf := make([]byte, 256)
		n, err := r.Read(buf)
		if err != nil {
			t.Fatal(err)
		}
		return string(buf[:n])
	}

	for _, step := range []struct{ what, in, want string }{
		{"an Esc and a drag's motion", "\x1b" + motionReport, motionReport + "\x1b"},
		{"two escapes and the wheel", "\x1b\x1b" + wheelReport, wheelReport + "\x1b\x1b"},
		{"the start of a paste", pasteBegin + "abc", pasteBegin + "abc"},
		{"a body that looks like that", "\x1b" + motionReport, "\x1b" + motionReport},
		{"its end", pasteClose, pasteClose},
		{"an Esc and a click's press", "\x1b" + pressReport, "\x1b" + pressReport},
		{"an Esc and motion again", "\x1b" + motionReport, motionReport + "\x1b"},
	} {
		if got := read(step.in); got != step.want {
			t.Errorf("%s: read %q, want %q", step.what, got, step.want)
		}
	}
}
