package ui

// /timestamps: whether a head wears the time, and in which zone (stamps.go). One
// setting for the window, so main chat, every team chat and every held
// conversation draw alike; the machine keeps it for the next window
// (cmd/wake/timestamps.go).

import (
	"strings"
	"sync/atomic"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/notice"
)

const (
	timestampsOn      = "timestamps on · %s"
	timestampsOff     = "timestamps off"
	timestampsUnknown = "no time zone %q: /timestamps takes on, off, or " + zoneWords
	timestampsNotKept = "could not keep the timestamps setting: %v"
)

// Timestamps is cmd/wake's half of the setting: what this machine keeps, and how
// a new choice is kept. Zone is the label a notice named (a word parseZone reads).
type Timestamps struct {
	On   bool
	Zone string
	Save func(on bool, zone string) error
}

// WithTimestamps opens the window on the kept setting. A zone nobody can read -
// a file somebody edited - is the machine's.
func (a App) WithTimestamps(t Timestamps) App {
	zone, ok := parseZone(t.Zone)
	if !ok {
		zone, _ = parseZone(zoneLocal)
	}
	a.stampSave = t.Save
	return a.withStampStyle(stampStyle{on: t.On, zone: zone})
}

// withStampStyle is the window under a setting: main chat and every team chat
// redrawn in place, and every conversation held (withDM carries it to the ones
// opened later).
func (a App) withStampStyle(s stampStyle) App {
	a.stamps = s
	a = a.withUsageRows() // the sidebar's reset reads the window's clock too
	a = a.eachRoomKept(func(r Room) Room { return r.withStamps(s) })
	for id, dm := range a.dms {
		a = a.withDM(id, *dm)
	}
	return a
}

// timestamps is /timestamps: bare flips it, on and off say which, and a zone
// turns it on in that zone. Anything else is refused by name - a flip firing
// under a word it did not read does the opposite of what was typed half the time.
func (a App) timestamps(arg string) (App, tea.Cmd) {
	a = a.clearDraft()
	s := a.stamps
	switch word := strings.ToLower(strings.TrimSpace(arg)); word {
	case "":
		s.on = !s.on
	case "on", "off":
		s.on = word == "on"
	default:
		zone, ok := parseZone(arg)
		if !ok {
			notice.Report(timestampsUnknown, strings.TrimSpace(arg))
			return a, nil
		}
		s = stampStyle{on: true, zone: zone}
	}
	if s.zone.label == "" {
		s.zone, _ = parseZone(zoneLocal)
	}
	if s.on {
		notice.Report(timestampsOn, s.zone.label)
	} else {
		notice.Report("%s", timestampsOff)
	}
	return a.withStampStyle(s), a.keepStamps(s)
}

// stampsAsked numbers choices as they are made and stampsKept keeps them in that
// order (friendsmenu.go's rule): a slow keep finishing after a newer one would
// leave the file on a setting the window no longer shows.
var (
	stampsAsked atomic.Uint64
	stampsKept  inOrder
)

// keepStamps asks for the setting to be remembered for the next window.
func (a App) keepStamps(s stampStyle) tea.Cmd {
	save := a.stampSave
	if save == nil {
		return nil
	}
	turn := stampsAsked.Add(1)
	return func() tea.Msg {
		stampsKept.write(turn, func() {
			if err := save(s.on, s.zone.label); err != nil {
				notice.Report(timestampsNotKept, err)
			}
		})
		return nil
	}
}
