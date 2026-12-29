//go:build unix && pgorecord

package main

// A recording-only build (`make pgo`, which sets the tag): a process started with
// pgoDirEnv set writes a CPU profile of the span between SIGUSR1 and SIGUSR2 into that
// directory, the window's and the daemon's alike. No release build sets the tag.

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/pprof"
	"syscall"
)

const (
	// pgoDirEnv names the directory the profiles go to; pgoErrorsFile is where a process
	// that could not record says why, and pgoProfileFile the profile of one process.
	pgoDirEnv     = "WAKE_PGO_DIR"
	pgoErrorsFile = "errors.txt"
)

func pgoProfileFile(pid int) string { return fmt.Sprintf("cpu-%d.pprof", pid) }

func init() {
	dir := os.Getenv(pgoDirEnv)
	if dir == "" {
		return
	}
	c := make(chan os.Signal, 2)
	signal.Notify(c, syscall.SIGUSR1, syscall.SIGUSR2)
	go recordProfile(dir, c)
}

// recordProfile starts a profile on SIGUSR1 and ends it on SIGUSR2. A failure goes to
// a file beside the profiles, since stderr is the screen.
func recordProfile(dir string, c <-chan os.Signal) {
	var out *os.File
	for sig := range c {
		var err error
		switch {
		case sig == syscall.SIGUSR1 && out == nil:
			out, err = startProfile(dir)
		case sig == syscall.SIGUSR2 && out != nil:
			pprof.StopCPUProfile()
			err = out.Close()
			out = nil
		}
		if err != nil {
			noteProfileError(dir, err)
		}
	}
}

func startProfile(dir string) (*os.File, error) {
	f, err := os.Create(filepath.Join(dir, pgoProfileFile(os.Getpid())))
	if err != nil {
		return nil, err
	}
	if err := pprof.StartCPUProfile(f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func noteProfileError(dir string, err error) {
	f, openErr := os.OpenFile(filepath.Join(dir, pgoErrorsFile), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if openErr != nil {
		return
	}
	_, _ = fmt.Fprintf(f, "pid %d: %v\n", os.Getpid(), err)
	_ = f.Close()
}
