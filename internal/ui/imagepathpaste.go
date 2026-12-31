package ui

// PastesAnImagePath is whether a paste is what the composer attaches as an image: the
// decision imageDropPaths makes, shared with `wake setup-terminal --check-paste` so
// the check names a paste by the rule Wake acts on.
func PastesAnImagePath(paste string) bool { return len(imageDropPaths(paste)) > 0 }
