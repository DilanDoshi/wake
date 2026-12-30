//go:build !unix

package testtmp

// pidAlive reads no process table here, so every owner is taken to be alive and
// Reap removes nothing.
func pidAlive(int) bool { return true }
