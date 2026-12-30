//go:build unix

package testtmp

import (
	"errors"
	"syscall"
)

// pidAlive is whether a process by that pid exists. A process this user may not
// signal answers EPERM and is alive; only ESRCH says it is gone.
func pidAlive(pid int) bool {
	return !errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}
