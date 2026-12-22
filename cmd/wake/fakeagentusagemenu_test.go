package main

// The agent behind the /usage screen test: it offers /usage in its init, spends
// tokens on every turn and carries both plan windows; the daemon's one-shot,
// told apart by the --safe-mode in its argv, answers with the recording.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// scriptUsageMenu is fakeAgentEcho with usage on every turn.
const scriptUsageMenu = "usagemenu"

// usageReplyFixture is the recorded /usage one-shot.
const usageReplyFixture = "usage.jsonl"

// fakeUsageReply reads its stdin to EOF, then answers with the recording as if it
// were taken now (fakeusagereplay_test.go), so its windows are open on any date.
func fakeUsageReply() int {
	_, _ = io.Copy(io.Discard, os.Stdin)
	_, here, _, _ := runtime.Caller(0)
	b, err := os.ReadFile(filepath.Join(filepath.Dir(here), "..", "..", "testdata", "stream", usageReplyFixture))
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake: read fixture:", err)
		return 1
	}
	shifted, err := shiftedResets(b, time.Now())
	if err != nil {
		fmt.Fprintln(os.Stderr, "fake: shift fixture:", err)
		return 1
	}
	fmt.Print(string(shifted))
	return 0
}

func fakeAgentUsageMenu(sid string) int {
	sayText(sid, "ready")
	sayResult(sid)
	spent := 0
	for line := range agentStdin() {
		text, ok := userTextOf(line)
		if !ok {
			continue
		}
		if strings.HasPrefix(text, "/") { // the daemon's probes: no turn
			fmt.Printf(`{"type":"result","subtype":"success","session_id":%q,"num_turns":0,"result":""}`+"\n", sid)
			continue
		}
		spent += 1_500_000
		resets := time.Now().Add(3 * time.Hour).Unix()
		fmt.Printf(`{"type":"system","subtype":"init","session_id":%q,"model":"claude-sonnet-5-5","slash_commands":["usage"]}`+"\n", sid)
		fmt.Printf(`{"type":"rate_limit_event","session_id":%q,"rate_limit_info":{"status":"allowed","rateLimitType":"five_hour","unifiedWindows":{"five_hour":{"utilization":0.3,"resetsAt":%d},"seven_day":{"utilization":0.2,"resetsAt":%d}}}}`+"\n", sid, resets, resets+86400)
		sayText(sid, heardPrefix+text)
		fmt.Printf(`{"type":"result","subtype":"success","session_id":%q,"num_turns":1,"result":"done",`+
			`"usage":{"input_tokens":100000,"output_tokens":1},`+
			`"modelUsage":{"claude-sonnet-5-5":{"outputTokens":%d,"contextWindow":200000}}}`+"\n", sid, spent)
	}
	return 0
}
