package rpc

import (
	"fmt"
	"os"
	"testing"

	"github.com/DilanDoshi/wake/internal/testtmp"
)

func TestMain(m *testing.M) {
	// Clear the socket directories of runs that were killed before their cleanup; never a live run's.
	if _, err := testtmp.Reap(); err != nil {
		fmt.Fprintln(os.Stderr, "reap dead runs' scratch directories:", err)
	}
	os.Exit(m.Run())
}
