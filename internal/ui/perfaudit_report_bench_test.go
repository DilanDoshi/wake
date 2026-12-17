package ui

// What one status report costs the client at fleet scale (docs/notes/perf-audit-2026-12.md):
// its size on the wire, the decode, and the fold. Every session's report row carries its
// whole slash-command list (rpc.SessionStatus.Commands), so a report is N times that.
//
// The command names are synthetic and of realistic length (skills and plugin
// commands, "plugin:name-with-words"); a real list varies with what is installed.
//
// Run: go test ./internal/ui -run XXX -bench AuditStatusReport -benchtime 200x

import (
	"bytes"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func auditStatus(n, commands, ended int) *rpc.Status {
	names := make([]string, commands)
	for i := range names {
		names[i] = fmt.Sprintf("plugin-%02d:a-skill-name-with-some-words-%03d", i%12, i)
	}
	st := &rpc.Status{Running: true}
	for i := range n + ended {
		state := rpc.StateIdle
		if i%6 == 0 {
			state = rpc.StateWorking
		}
		if i >= n {
			state = rpc.StateEnded
		}
		st.Sessions = append(st.Sessions, rpc.SessionStatus{
			ID: benchAgentID(i), Name: benchAgentName(i), Label: "main", Dir: "/work/api-v2", Cwd: "/work/api-v2",
			State: state, Model: "claude-sonnet-5-5", Effort: "high", Commands: names,
		})
	}
	return st
}

func BenchmarkAuditStatusReport(b *testing.B) {
	for _, c := range []struct{ agents, commands, ended int }{
		{36, 0, 0}, {36, 150, 0}, {36, 150, 32}, {16, 150, 0},
	} {
		st := auditStatus(c.agents, c.commands, c.ended)
		// The wire is one JSON object a line; json.Marshal is what rpc's writer encodes with
		// (rpc.WriteFrame is internal/daemon's to call, per the linter).
		raw, err := json.Marshal(rpc.Frame{Kind: rpc.FrameStatusPush, Status: st})
		if err != nil {
			b.Fatal(err)
		}
		wire := bytes.NewBuffer(append(raw, '\n'))
		size := wire.Len()
		name := fmt.Sprintf("agents=%d/commands=%d/ended=%d", c.agents, c.commands, c.ended)
		b.Run(name+"/encode", func(b *testing.B) {
			for b.Loop() {
				_, _ = json.Marshal(rpc.Frame{Kind: rpc.FrameStatusPush, Status: st})
			}
			b.ReportMetric(float64(size)/1024, "KB/report")
		})
		b.Run(name+"/decode", func(b *testing.B) {
			for b.Loop() {
				frames, _ := rpc.ReadFrames(bytes.NewReader(wire.Bytes()))
				<-frames
			}
			b.ReportMetric(float64(size)/1024, "KB/report")
		})
		b.Run(name+"/fold", func(b *testing.B) {
			a := auditApp(b, 0)
			// Two reports that differ the way consecutive ones do (a quiet counter
			// moved), so each fold has something to compare and copy.
			other := *st
			other.Sessions = append([]rpc.SessionStatus(nil), st.Sessions...)
			for i := range other.Sessions {
				other.Sessions[i].QuietMS += 1000
			}
			reports := []*rpc.Status{st, &other}
			a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: st})
			b.ResetTimer()
			for i := 0; b.Loop(); i++ {
				a = a.applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: reports[i%2]})
			}
		})
	}
}
