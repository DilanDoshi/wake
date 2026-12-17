//go:build unix

package daemon

// The large-fleet audit's daemon probe (its C4): fleet() runs
// parkedStatuses on every status push and every `wake status`, and each park-book
// row used to cost a transcriptPath lookup - a ReadDir of the projects directory
// and an lstat per project directory until the file was found. This prices a
// report, in CPU time (which the machine's load does not inflate the way wall
// time is). Adapted from the audit's BenchmarkAuditParkedStatuses (a1d16252) for
// transcriptIndex: "settled" is a fleet at rest, where reports are the common case;
// "touched" is the worst case, a project directory written inside the settle
// window, where a miss is asked again every report.
//
// Run: go test ./internal/daemon -run XXX -bench AuditParkedStatuses -benchtime 40x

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
	for _, c := range []struct {
		dirs, rows int
		touched    bool
	}{
		{139, 10, false}, {139, 50, false}, {139, 100, false}, {300, 50, false}, {50, 50, false},
		{139, 50, true},
	} {
		arm := "settled"
		if c.touched {
			arm = "touched"
		}
		b.Run(fmt.Sprintf("dirs=%d/rows=%d/%s", c.dirs, c.rows, arm), func(b *testing.B) {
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
			old := time.Now().Add(-10 * settleWindow)
			entries, err := os.ReadDir(projects)
			if err != nil {
				b.Fatal(err)
			}
			for _, e := range entries {
				if err := os.Chtimes(filepath.Join(projects, e.Name()), old, old); err != nil {
					b.Fatal(err)
				}
			}
			if c.touched {
				// In the future, so it is inside the settle window for the whole run
				// rather than for its first two seconds.
				soon := time.Now().Add(time.Hour)
				if err := os.Chtimes(filepath.Join(projects, entries[0].Name()), soon, soon); err != nil {
					b.Fatal(err)
				}
			}
			idx := newTranscriptIndex()
			if got := len(parkedStatuses(recs, idx)); got != (c.rows+1)/2 {
				b.Fatalf("%d rows reported, want %d: the probe is not exercising what it claims", got, (c.rows+1)/2)
			}
			b.ResetTimer()
			cpu0 := auditCPU()
			for b.Loop() {
				_ = parkedStatuses(recs, idx)
			}
			b.ReportMetric(1e6*(auditCPU()-cpu0)/float64(b.N), "cpu-µs/report")
		})
	}
}

// auditCPU is this process's user+system CPU seconds: a number the machine's load
// does not inflate the way wall time is.
func auditCPU() float64 {
	var ru syscall.Rusage
	_ = syscall.Getrusage(syscall.RUSAGE_SELF, &ru)
	return float64(ru.Utime.Nano()+ru.Stime.Nano()) / 1e9
}
