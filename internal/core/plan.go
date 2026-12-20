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
