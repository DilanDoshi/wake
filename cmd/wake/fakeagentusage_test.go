package main

// The agent behind the session-usage screen test: every turn's API response
// carries the five-hour window, 47% used, resetting three hours on.

import (
	"fmt"
	"time"
)

// scriptUsageReadings is fakeAgentEcho with a usage reading on every turn.
const scriptUsageReadings = "usagereadings"

func fakeAgentUsageReadings(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)
	for line := range agentStdin() {
		text, ok := userTextOf(line)
		if !ok {
			continue
		}
		resets := time.Now().Add(3 * time.Hour).Unix()
		fmt.Printf(`{"type":"rate_limit_event","session_id":%q,"rate_limit_info":{"status":"allowed","rateLimitType":"five_hour","resetsAt":%d,"unifiedWindows":{"five_hour":{"utilization":0.47,"resetsAt":%d}}}}`+"\n", sid, resets, resets)
		sayText(sid, heardPrefix+text)
		sayResult(sid)
	}
	return 0
}

// scriptUsageWarning is fakeAgentEcho with the week's warning on every turn: the
// frame's shape is task-checklist.jsonl's, the top-level window alone.
const scriptUsageWarning = "usagewarning"

// nextWednesday is midnight, local time, on the first Wednesday at least a day
// away: a reset whose weekday and clock the warning line must say wherever and
// whenever the test runs.
func nextWednesday(now time.Time) time.Time {
	d := now.AddDate(0, 0, 1)
	for d.Weekday() != time.Wednesday {
		d = d.AddDate(0, 0, 1)
	}
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, d.Location())
}

func fakeAgentUsageWarning(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)
	for line := range agentStdin() {
		text, ok := userTextOf(line)
		if !ok {
			continue
		}
		fmt.Printf(`{"type":"rate_limit_event","session_id":%q,"rate_limit_info":{"status":"allowed_warning","rateLimitType":"seven_day","utilization":0.78,"resetsAt":%d,"surpassedThreshold":0.75}}`+"\n",
			sid, nextWednesday(time.Now()).Unix())
		sayText(sid, heardPrefix+text)
		sayResult(sid)
	}
	return 0
}
