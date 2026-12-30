//go:build unix

package daemon

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/testproc"
)

// A one-shot whose group holds only zombies is swept, not reported (BUG-122): macOS answers EPERM for such a group
// until its zombies are reaped, and the sweep used to log "could not be swept" about a group with nothing left in it.
func TestEndGroupDoesNotReportAGroupOfOnlyZombiesThatAreReapedAMomentLater(t *testing.T) {
	logs := captureLog(t)
	cmd, reap, err := testproc.ZombieGroup(leaveProcessGroup)
	if errors.Is(err, testproc.ErrSignalsZombies) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatalf("start the fixture: %v", err)
	}
	t.Cleanup(reap)

	time.AfterFunc(30*time.Millisecond, reap)
	endGroup(cmd)

	if got := logs.String(); strings.Contains(got, "could not be swept") {
		t.Errorf("a group of zombies reaped 30ms later was reported:\n%s", got)
	}
}
