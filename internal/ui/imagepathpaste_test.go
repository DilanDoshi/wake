package ui

import "testing"

// cmd/wake's paste check names a paste an image's path by the rule the composer
// attaches one by, so what the check reports is what Wake does.
func TestPastesAnImagePathIsTheDropsOwnDecision(t *testing.T) {
	for _, tc := range []struct {
		paste string
		want  bool
	}{
		{"/tmp/shot.png", true},
		{`/tmp/Screenshot\ 2026-12-30.png`, true},
		{"'/tmp/a b.JPG' /tmp/c.webp", true},
		{"", false},
		{"hello", false},
		{"shot.png", false},
		{"/tmp/notes.txt", false},
		{"/tmp/shot.png and then some words", false},
	} {
		if got := PastesAnImagePath(tc.paste); got != tc.want {
			t.Errorf("PastesAnImagePath(%q) = %v, want %v", tc.paste, got, tc.want)
		}
		if got := len(imageDropPaths(tc.paste)) > 0; got != tc.want {
			t.Errorf("imageDropPaths(%q) disagrees with the table (%v): the check and the drop would differ", tc.paste, got)
		}
	}
}
