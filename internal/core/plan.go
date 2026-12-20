package core

import "time"

// The account's plan limits as claude's /usage names them. Not an airlock file:
// the reply is parsed in localreply.go, and these are Wake's shapes for it.

// PlanWindow is one limit's share used, a whole percent, and when it resets.
type PlanWindow struct {
	Percent int
	Resets  time.Time
}

// ModelWeek is the weekly limit of one model that has its own, by claude's name.
type ModelWeek struct {
	Name string
	PlanWindow
}

// PlanReading is one /usage reply: a nil window is one claude left out, and
// NoPlan a login that has none (signed out, or an API key).
type PlanReading struct {
	Session, Week *PlanWindow
	Models        []ModelWeek
	NoPlan        bool
}

// The windows one API response reports, off its rate_limit_event (account.go).

// WeekUsage is the seven-day window, in SessionUsage's terms. Its own type:
// SessionUsage holding its own kind would recurse forever for anything walking
// an Event.
type WeekUsage struct {
	Used    float64   `json:"used"`
	Resets  time.Time `json:"resets"`
	Warned  bool      `json:"warned,omitempty"`
	Limited bool      `json:"limited,omitempty"`
}

// SessionUsage is the signed-in account's five-hour session window as one API
// response reported it: the share used, 0 to 1, and when the window resets.
// Warned and Limited are Claude's own verdict on that window.
type SessionUsage struct {
	Used    float64   `json:"used"`
	Resets  time.Time `json:"resets"`
	Warned  bool      `json:"warned,omitempty"`
	Limited bool      `json:"limited,omitempty"`

	// Week is the same response's seven-day window, nil when it names none; a
	// response naming the week alone leaves Resets zero. Here rather than on
	// Event, which every retained room line copies.
	Week *WeekUsage `json:"week,omitempty"`
}
