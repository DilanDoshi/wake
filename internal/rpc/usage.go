package rpc

import (
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// SessionUsage is the signed-in account's five-hour session window as the
// fleet's newest API response reported it - the bar under the roster. It is
// the account's rather than any one session's, so it rides Status.
type SessionUsage struct {
	// Percent is how much of the window is used, rounded to a whole percent.
	Percent int       `json:"percent"`
	Resets  time.Time `json:"resets"`

	// Warned and Limited are Claude's own verdict on the window.
	Warned  bool `json:"warned,omitempty"`
	Limited bool `json:"limited,omitempty"`

	// Lapsed is the reset passing with no reading since: the figure is stale,
	// and the next API response says what replaced it.
	Lapsed bool `json:"lapsed,omitempty"`
}

// /usage asks the daemon for what it holds, and the asking window alone is
// answered - at once, and again when a claude one-shot has read the plan.
const (
	FrameUsage      = "plan_usage"       // client → daemon: the fleet's usage
	FrameUsageReply = "plan_usage_reply" // daemon → client: UsageReport
)

// UsageReport is FrameUsageReply's payload, on Frame.Usage.
type UsageReport struct {
	Agents []AgentUsage `json:"agents,omitempty"`
	Plan   PlanReport   `json:"limits"`
}

// AgentUsage is one live agent's turns since this daemon started, and its
// tokens: claude's own totals for its conversations.
type AgentUsage struct {
	SessionID string            `json:"session_id"`
	Turns     int               `json:"turns"`
	Spend     []core.ModelSpend `json:"spend,omitempty"`
}

// PlanReport is the account's limits as far as the daemon knows them: Session
// is the roster bar's reading, Week and Models as claude's /usage or an API
// response last named them.
type PlanReport struct {
	Session *SessionUsage `json:"session,omitempty"`
	Week    *SessionUsage `json:"week,omitempty"`
	Models  []ModelUsage  `json:"models,omitempty"`

	// ReadAt is when claude's /usage last answered, zero if it never has.
	ReadAt time.Time `json:"read_at,omitempty"`
	// Checking is that a run is in flight; a second reply follows it.
	Checking bool `json:"checking,omitempty"`
	// Problem is why there is no fresh reading, "" for none.
	Problem string `json:"problem,omitempty"`
}

// ModelUsage is one model's own weekly limit, by claude's name for it.
type ModelUsage struct {
	Name string `json:"name"`
	SessionUsage
}
