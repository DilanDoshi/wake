package ui

import (
	"strings"
	"time"
	"unicode"
	// A zone name must load on a machine with no zoneinfo (a minimal Linux image
	// has none, and a static build cannot look one up): the data is embedded,
	// about 450 KB, and used only when the system has no copy.
	_ "time/tzdata"
)

// zoneLocal is the word that puts a window back on the machine's own zone.
const zoneLocal = "local"

// zoneChoice is a zone as a window holds it: the label its notice names, and the
// location. The zero value is the machine's zone.
type zoneChoice struct {
	label string
	loc   *time.Location
}

// location is the zone to read a time in; the zero value is the machine's.
func (z zoneChoice) location() *time.Location {
	if z.loc == nil {
		return time.Local
	}
	return z.loc
}

// zoneAliases are the abbreviations an operator types, each to the zone the
// whole family means: an abbreviation names one half of a daylight-saving pair,
// so `PST` is read as Los Angeles and a July time comes out in PDT, which is what
// somebody typing it means. The label is the family's, never the half typed.
var zoneAliases = map[string]struct{ label, name string }{
	"pst": {"PT", "America/Los_Angeles"}, "pdt": {"PT", "America/Los_Angeles"}, "pt": {"PT", "America/Los_Angeles"},
	"mst": {"MT", "America/Denver"}, "mdt": {"MT", "America/Denver"}, "mt": {"MT", "America/Denver"},
	"cst": {"CT", "America/Chicago"}, "cdt": {"CT", "America/Chicago"}, "ct": {"CT", "America/Chicago"},
	"est": {"ET", "America/New_York"}, "edt": {"ET", "America/New_York"}, "et": {"ET", "America/New_York"},
	"utc": {"UTC", "UTC"}, "gmt": {"GMT", "UTC"},
}

// zoneWords names the forms /timestamps takes, for the refusal.
const zoneWords = "local, UTC, GMT, PT, MT, CT, ET (or PST, PDT, MST, MDT, CST, CDT, EST, EDT) or an IANA name such as Europe/London"

// parseZone reads what follows /timestamps: an abbreviation (any case), `local`,
// or an IANA name the time package can load. false for anything else, which the
// caller refuses by name rather than guessing.
func parseZone(arg string) (zoneChoice, bool) {
	word := strings.TrimSpace(arg)
	if word == "" || strings.ContainsAny(word, " \t") {
		return zoneChoice{}, false
	}
	key := strings.ToLower(word)
	if key == zoneLocal {
		return zoneChoice{label: zoneLocal, loc: time.Local}, true
	}
	if alias, ok := zoneAliases[key]; ok {
		loc, err := time.LoadLocation(alias.name)
		return zoneChoice{label: alias.label, loc: loc}, err == nil
	}
	return ianaZone(word)
}

// ianaZone loads a literal name. A name typed in lower case is tried as
// Region/City first, so a case-blind filesystem cannot hand back the lower-case
// spelling as the zone's name; time.LoadLocation itself refuses a path that climbs
// out of the zone directory.
func ianaZone(word string) (zoneChoice, bool) {
	tries := []string{word}
	if word == strings.ToLower(word) {
		tries = []string{titled(word), word}
	}
	for _, name := range tries {
		if loc, err := time.LoadLocation(name); err == nil {
			return zoneChoice{label: name, loc: loc}, true
		}
	}
	return zoneChoice{}, false
}

// titled is europe/london as Europe/London and america/new_york as
// America/New_York: the name and each part after a separator capitalised.
func titled(name string) string {
	out, up := []rune(name), true
	for i, r := range out {
		if up {
			out[i] = unicode.ToUpper(r)
		}
		up = !unicode.IsLetter(r) && !unicode.IsDigit(r)
	}
	return string(out)
}
