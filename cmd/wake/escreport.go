package main

// sgrMotion and sgrWheel are the bits of an SGR mouse report's button number that
// say the report is a pointer moving (with or without a button held) or the wheel.
const (
	sgrMotion = 32
	sgrWheel  = 64
	sgrButton = 255 // the largest a button number can be and still be one
)

// orderFree says whether a mouse report (as mouseReportLen found it) means the
// same wherever it sits among the keys: a press or a release does not, since
// what an Esc does depends on which pane the click focused, but a drag's motion
// and the wheel only say where the pointer is or that it scrolled.
func orderFree(report []byte) bool {
	if report[len(report)-1] != 'M' { // a release
		return false
	}
	button := 0
	for _, c := range report[len("\x1b[<"):] {
		if c < '0' || c > '9' {
			break
		}
		if button = button*10 + int(c-'0'); button > sgrButton {
			return false
		}
	}
	return button&(sgrMotion|sgrWheel) != 0
}

// escLast is chunk with its Escape keypresses moved behind the mouse reports that
// follow them, when the rest of the read is mouse reports and those are motion
// or wheel (BUG-98).
//
// An Esc and the next report are two reads of the tty and the pipe gives them back
// as one whenever Bubble Tea reads late, as `\x1b\x1b[<32;61;6M`: ESC then any
// byte is that byte with Alt held, so Bubble Tea sees alt+esc - two fast escapes,
// which clear a draft and open the rewind picker - and types the rest of the
// report, `[<32;61;6M`, into the box. With the report first the same bytes are a
// mouse message and then an Esc ending the read, which is a keypress. A press or
// a release is left as it is, since what Esc means depends on what the click
// focused; so is anything else sharing the read (typed text, a paste, an arrow,
// two Escape runs), which would take the Esc as its Alt. Like focusLast it only
// ever reorders, and the keypresses keep their order among themselves.
func escLast(chunk []byte) []byte {
	start, end := -1, -1 // the keypresses: chunk[start:end]
	for i := 0; i < len(chunk); {
		switch n := mouseReportLen(chunk[i:]); {
		case n > 0:
			if start >= 0 && !orderFree(chunk[i:i+n]) {
				return chunk
			}
			i += n
		case chunk[i] == keyEsc && (start < 0 || end == i):
			if start < 0 {
				start = i
			}
			i++
			end = i
		default:
			return chunk
		}
	}
	if start < 0 || end == len(chunk) {
		return chunk // no keypress, or it already ends the read
	}
	out := make([]byte, 0, len(chunk))
	out = append(out, chunk[:start]...)
	out = append(out, chunk[end:]...)
	return append(out, chunk[start:end]...)
}
