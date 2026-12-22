// Who Claude is signed in as, whether it is signed in at all, how much of its
// session window it has used, when a usage limit says it resets, and which
// folders its trust dialog was accepted for - part of the airlock; see
// protocol.go.
//
// All are Claude Code's formats: the account is a key of its config file,
// which every claude process rewrites, and the reset is the English of its
// usage-limit message. The daemon uses them to resume agents a limit stopped
// once a login elsewhere or the reset lifts it (owner's 2026-10-17 ruling). The
// session window is a rate_limit_event's, drawn under the roster (2026-10-24).
// Whether claude is signed in is `claude auth status --json`'s answer, which
// the config file cannot give: an API key, a token and a cloud provider sign in
// without an account in it (2026-12-12).

package core

import (
	"bytes"
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// Account is the signed-in account and organisation ids. A login to another
// account changes them; a rewrite of the same profile does not.
type Account struct{ ID, Org string }

// wireConfig is the account key of Claude's config file.
type wireConfig struct {
	OAuthAccount *struct {
		AccountUUID      string `json:"accountUuid"`
		OrganizationUUID string `json:"organizationUuid"`
	} `json:"oauthAccount"`
}

// DecodeAccount reads the signed-in account off Claude's config file. False
// for a file naming no account - signed out, or caught half written.
func DecodeAccount(raw []byte) (Account, bool) {
	var c wireConfig
	if json.Unmarshal(raw, &c) != nil || c.OAuthAccount == nil || c.OAuthAccount.AccountUUID == "" {
		return Account{}, false
	}
	return Account{ID: c.OAuthAccount.AccountUUID, Org: c.OAuthAccount.OrganizationUUID}, true
}

// wireTrust is the other key of that file Wake reads: the folders claude's
// trust dialog was accepted for.
type wireTrust struct {
	Projects map[string]struct {
		Accepted bool `json:"hasTrustDialogAccepted"`
	} `json:"projects"`
}

// DecodeTrustedDirs is every directory Claude's config file records its trust
// dialog accepted for, keyed as claude wrote it (absolute and resolved). None
// for a file that does not say, or was caught half written.
func DecodeTrustedDirs(raw []byte) []string {
	var w wireTrust
	if json.Unmarshal(raw, &w) != nil {
		return nil
	}
	var dirs []string
	for dir, p := range w.Projects {
		if p.Accepted && filepath.IsAbs(dir) {
			dirs = append(dirs, dir)
		}
	}
	return dirs
}

// AuthStatus is what `claude auth status --json` says of the sign-in, and only
// that: it also names the account's email and organisation, which this public
// repository never decodes, so they cannot reach a screen. Method is a category
// (claude.ai, api_key, third_party), not the account.
type AuthStatus struct {
	LoggedIn bool
	Method   string
}

// wireAuthStatus is the two keys of that answer Wake reads. LoggedIn is a
// pointer so an object that does not say is told from one that says false.
type wireAuthStatus struct {
	LoggedIn *bool  `json:"loggedIn"`
	Method   string `json:"authMethod"`
}

// DecodeAuthStatus reads `claude auth status --json` as the bounded shell
// returns it. False for anything that is not that answer - a command that
// failed, a claude that said something else, an object with no loggedIn - so a
// caller that acts on "signed out" never acts on a guess.
//
// It starts at the line that opens the object and decodes exactly one value, so a
// CLI notice combined into the same stream does not defeat the parse - not even
// one carrying a brace of its own, which a first-`{` to last-`}` slice would
// swallow. claude pretty-prints the object across lines, so this is line-aware
// rather than a per-line parse.
func DecodeAuthStatus(out string) (AuthStatus, bool) {
	start := jsonObjectStart(out)
	if start < 0 {
		return AuthStatus{}, false
	}
	var w wireAuthStatus
	if err := json.NewDecoder(strings.NewReader(out[start:])).Decode(&w); err != nil || w.LoggedIn == nil {
		return AuthStatus{}, false
	}
	// Contained after the decode: json turns a \uXXXX escape back into the
	// control character the bounded shell had already removed from the raw bytes.
	return AuthStatus{LoggedIn: *w.LoggedIn, Method: Contained(w.Method)}, true
}

// jsonObjectStart is the byte offset of the first line whose first non-blank
// character opens a JSON object, or -1. A notice line before the object is
// skipped whether or not it carries a brace, and the whitespace before the `{` is
// left for the decoder to skip.
func jsonObjectStart(out string) int {
	off := 0
	for _, line := range strings.SplitAfter(out, "\n") {
		if strings.HasPrefix(strings.TrimLeftFunc(line, unicode.IsSpace), "{") {
			return off
		}
		off += len(line)
	}
	return -1
}

// claudeConfigDirEnv moves Claude's config directory, file included.
const claudeConfigDirEnv = "CLAUDE_CONFIG_DIR"

// claudeConfigName is the config file's name in that directory, or in home.
const claudeConfigName = ".claude.json"

// ConfigFile is the file a /login in any claude process rewrites.
func ConfigFile() (string, error) {
	if dir := os.Getenv(claudeConfigDirEnv); dir != "" {
		return filepath.Join(dir, claudeConfigName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, claudeConfigName), nil
}

// resetClause is the reset a usage-limit message names: a session limit's
// clock time, "resets 6:50pm (America/Los_Angeles)", or a weekly limit's date
// and time, "resets Oct 20 at 9am (America/Los_Angeles)".
var resetClause = regexp.MustCompile(`resets (?:([A-Z][a-z]{2}) (\d{1,2}) at )?(\d{1,2})(?::(\d{2}))?(am|pm) \(([^)]+)\)`)

// UsageLimitReset is when a usage-limit message says the limit resets: the next
// time it names at or after the hit, to the minute. False for wording it does
// not recognise, or a zone this machine cannot load.
func UsageLimitReset(text string, hit time.Time) (time.Time, bool) {
	m := resetClause.FindStringSubmatch(text)
	if m == nil {
		return time.Time{}, false
	}
	hour, minute, ok := clockOf(m[3], m[4], m[5])
	loc, err := time.LoadLocation(m[6])
	if !ok || err != nil {
		return time.Time{}, false
	}
	from := hit.In(loc).Truncate(time.Minute)
	month, day := from.Month(), from.Day()
	if m[1] != "" {
		named, err := time.Parse("Jan 2", m[1]+" "+m[2])
		if err != nil {
			return time.Time{}, false
		}
		month, day = named.Month(), named.Day()
	}
	reset := time.Date(from.Year(), month, day, hour, minute, 0, 0, loc)
	switch {
	case !reset.Before(from):
	case m[1] != "":
		reset = reset.AddDate(1, 0, 0)
	default:
		reset = reset.AddDate(0, 0, 1)
	}
	return reset, true
}

// clockOf is a 12-hour clock reading as an hour and minute of the day.
func clockOf(hour, minute, half string) (int, int, bool) {
	h, _ := strconv.Atoi(hour)
	mm := 0
	if minute != "" {
		mm, _ = strconv.Atoi(minute)
	}
	if h < 1 || h > 12 || mm > 59 {
		return 0, 0, false
	}
	h %= 12
	if half == "pm" {
		h += 12
	}
	return h, mm, true
}

// wireUsageWindow is one of rate_limit_info.unifiedWindows: the share used and
// the reset, in Unix seconds. A field missing is no figure, not a zero.
type wireUsageWindow struct {
	Used   *float64 `json:"utilization"`
	Resets int64    `json:"resetsAt"`
}

// rateLimitSevenDay names the plan's weekly window, both as a rateLimitType and
// as a key of unifiedWindows.
const rateLimitSevenDay = "seven_day"

// rateLimitSevenDayOverage is the weekly window that counts overage, a
// rateLimitType older claudes name (partial-turn.jsonl).
const rateLimitSevenDayOverage = "seven_day_overage_included"

// planUsage is the five-hour window a rate_limit_info reports, its Week the
// seven-day one and its Named the window a warning is about; nil for none.
func planUsage(r *wireRateLimit) *SessionUsage {
	session, week, named := planWindow(r, rateLimitFiveHour), planWindow(r, rateLimitSevenDay), namedWindow(r)
	if week == nil && named == nil {
		return session
	}
	if session == nil {
		session = &SessionUsage{}
	}
	if week != nil {
		session.Week = &WeekUsage{Used: week.Used, Resets: week.Resets, Warned: week.Warned, Limited: week.Limited}
	}
	session.Named = named
	return session
}

// namedWindow is the window a warning or a limit is about, off the top level of
// rate_limit_info; nil for a benign status. A figure or a reset of an unexpected
// shape costs itself, never the frame.
func namedWindow(r *wireRateLimit) *NamedWindow {
	if r == nil || rateLimitNotice(r.Status) == "" {
		return nil
	}
	n := &NamedWindow{Warned: r.Status == rateLimitWarning}
	switch r.Type {
	case rateLimitFiveHour:
		n.Which = LimitSession
	case rateLimitSevenDay, rateLimitSevenDayOverage:
		n.Which = LimitWeek
	}
	var used *float64
	if json.Unmarshal(r.Used, &used) == nil && used != nil && *used >= 0 && *used <= maxUsedShare {
		n.Used = used
	}
	var resets *int64
	if json.Unmarshal(r.Resets, &resets) == nil && resets != nil {
		n.Resets, _ = resetTime(*resets)
	}
	return n
}

// maxUsedShare bounds a window's share used (1 is the limit): past it, or below
// zero, a figure is a malformed frame's, and would print as a garbage percent.
const maxUsedShare = 100

// The Unix times a reset may hold, which are the calendar's years 1 to 9999.
var (
	firstReset = time.Date(1, 1, 1, 0, 0, 0, 0, time.UTC).Unix()
	lastReset  = time.Date(9999, 12, 31, 23, 59, 59, 0, time.UTC).Unix()
)

// resetTime is a window's reset off a Unix time, false for none: zero, or one no
// calendar holds. Time.MarshalJSON refuses a year past 9999 (claude's
// milliseconds read as seconds), and a frame the daemon cannot marshal drops
// every window it is sent to.
func resetTime(sec int64) (time.Time, bool) {
	if sec == 0 || sec < firstReset || sec > lastReset {
		return time.Time{}, false
	}
	return time.Unix(sec, 0), true
}

// planWindow is one of unifiedWindows, nil when the frame names no figure for
// it - or one of a shape Wake does not know, which costs that reading and not
// the frame. Claude's verdict is the top-level status, and only while Type
// names this window: a weekly warning says nothing about the session.
func planWindow(r *wireRateLimit, name string) *SessionUsage {
	var windows map[string]json.RawMessage
	if r == nil || json.Unmarshal(r.Windows, &windows) != nil {
		return nil
	}
	var w wireUsageWindow
	if json.Unmarshal(windows[name], &w) != nil || w.Used == nil {
		return nil
	}
	resets, ok := resetTime(w.Resets)
	if !ok {
		return nil
	}
	u := &SessionUsage{Used: *w.Used, Resets: resets}
	if r.Type == name {
		u.Warned = r.Status == rateLimitWarning
		u.Limited = r.Status != "" && r.Status != rateLimitAllowed && !u.Warned
	}
	return u
}

// wireModel is one entry of modelUsage, on a result frame and on a
// transcript's cost-state record. The cost beside these is left unread.
type wireModel struct {
	ContextWindow int `json:"contextWindow"`
	Input         int `json:"inputTokens"`
	Output        int `json:"outputTokens"`
	CacheRead     int `json:"cacheReadInputTokens"`
	CacheWrite    int `json:"cacheCreationInputTokens"`
}

// withSpend is a result's facts with what each model has used.
func withSpend(facts SessionFacts, usage map[string]wireModel) *SessionFacts {
	facts.Spend = modelSpend(usage)
	return &facts
}

// modelSpend is modelUsage as Wake's own rows, by model id; nil for none.
func modelSpend(usage map[string]wireModel) []ModelSpend {
	var out []ModelSpend
	for model, m := range usage {
		out = append(out, ModelSpend{Model: Contained(model), Input: m.Input, Output: m.Output, CacheWrite: m.CacheWrite, CacheRead: m.CacheRead})
	}
	slices.SortFunc(out, func(a, b ModelSpend) int { return cmp.Compare(a.Model, b.Model) })
	return out
}

// costStateType marks the record claude appends to a transcript when a
// conversation's process ends or /clears: its totals, which a resume or a fork
// restores.
const costStateType = "cost-state"

// DecodeCostState reads one transcript line as a cost-state record naming at
// least one model's tokens.
func DecodeCostState(line []byte) ([]ModelSpend, bool) {
	if !bytes.Contains(line, []byte(costStateType)) {
		return nil, false
	}
	var r struct {
		Type       string               `json:"type"`
		ModelUsage map[string]wireModel `json:"modelUsage"`
	}
	if json.Unmarshal(line, &r) != nil || r.Type != costStateType {
		return nil, false
	}
	spend := modelSpend(r.ModelUsage)
	return spend, spend != nil
}

// derivedFromType marks the record claude writes into a transcript naming the
// conversation it was copied from - by a fork, or a /clear.
const derivedFromType = "derived-from"

// forkDerivation is its "via" for a fork, which copies the source's totals; a
// /clear's successor starts from nothing.
const forkDerivation = "fork"

// DecodeForkSource reads one transcript line as a fork's record of the
// conversation it was copied from.
func DecodeForkSource(line []byte) (string, bool) {
	if !bytes.Contains(line, []byte(derivedFromType)) {
		return "", false
	}
	var r struct {
		Type     string `json:"type"`
		Sessions []struct {
			ID  string `json:"id"`
			Via string `json:"via"`
		} `json:"sessions"`
	}
	if json.Unmarshal(line, &r) != nil || r.Type != derivedFromType {
		return "", false
	}
	for _, s := range r.Sessions {
		if s.Via == forkDerivation && s.ID != "" {
			return s.ID, true
		}
	}
	return "", false
}
