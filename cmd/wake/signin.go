// The room's wait on Claude's config file, for its "not signed in" pin.
//
// It is the daemon's own watch - the one that resumes an agent a usage limit
// stopped once a login elsewhere lands - so there is one implementation of the
// wait on that file, not two. Each process that holds it has its own watch: the
// daemon, and a room while its pin stands (internal/ui/signin.go).

package main

import (
	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/daemon"
	"github.com/DilanDoshi/wake/internal/ui"
)

// signInWatch is the room's: no watch when the config file's place cannot be
// named, and a refused one says nothing - the room is a terminal program, so
// stderr is its screen, and the pin is lifted by /login or a turn instead.
func signInWatch() ui.SignInWatch {
	return func() (<-chan struct{}, func()) {
		path, err := core.ConfigFile()
		if err != nil {
			return nil, func() {}
		}
		return daemon.WatchConfig(path, func(string, ...any) {})
	}
}
