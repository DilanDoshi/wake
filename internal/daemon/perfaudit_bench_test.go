package daemon

// The audit's daemon probe (docs/notes/perf-audit-2026-12.md): fleet() runs
// parkedStatuses on every status push and every `wake status`, and each park-book
// row costs a transcriptPath lookup - a ReadDir of the projects directory and an
// lstat per project directory until the file is found. This prices that.
//
// Run: go test ./internal/daemon -run XXX -bench AuditParkedStatuses -benchtime 20x

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/google/uuid"
)

func BenchmarkAuditParkedStatuses(b *testing.B) {
	for _, c := range []struct{ dirs, rows int }{
		{139, 10}, {139, 50}, {139, 100}, {300, 50}, {50, 50},
	} {
		b.Run(fmt.Sprintf("dirs=%d/rows=%d", c.dirs, c.rows), func(b *testing.B) {
			projects := b.TempDir()
			b.Setenv("WAKE_PROJECTS", projects)
			for i := range c.dirs {
				if err := os.Mkdir(filepath.Join(projects, fmt.Sprintf("-work-project-%03d", i)), 0o755); err != nil {
					b.Fatal(err)
				}
			}
			var recs []parkedRecord
			for i := range c.rows {
				id := uuid.NewString()
				// Half have a transcript, in a directory spread across the listing; the
				// rest are the routine "parked before its first turn" row, whose lookup
				// scans every directory and finds nothing.
				if i%2 == 0 {
					dir := filepath.Join(projects, fmt.Sprintf("-work-project-%03d", (i*7)%c.dirs))
					if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte("{}\n"), 0o644); err != nil {
						b.Fatal(err)
					}
				}
				recs = append(recs, parkedRecord{ID: id, Name: fmt.Sprintf("agent-%d", i), Dir: "/work", Parked: time.Now()})
			}
			if got := len(parkedStatuses(recs)); got != (c.rows+1)/2 {
				b.Fatalf("%d rows reported, want %d: the probe is not exercising what it claims", got, (c.rows+1)/2)
			}
			b.ResetTimer()
			cpu0 := auditCPU()
			for b.Loop() {
				_ = parkedStatuses(recs)
			}
			b.ReportMetric(1e6*(auditCPU()-cpu0)/float64(b.N), "cpu-µs/report")
		})
	}
}

// auditCPU is this process's user+system CPU seconds: a number the machine's load does
// not inflate the way wall time is.
func auditCPU() float64 {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return float64(ru.Utime.Nano()+ru.Stime.Nano()) / 1e9
}
