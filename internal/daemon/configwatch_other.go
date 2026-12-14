//go:build !darwin && !linux

package daemon

// WatchConfig has no kernel watch to wait on here, so a login elsewhere is not
// seen; the reset timer still resumes a limited agent.
func WatchConfig(string, func(string, ...any)) (<-chan struct{}, func()) { return nil, func() {} }
