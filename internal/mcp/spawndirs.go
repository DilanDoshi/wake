package mcp

// Where spawn_agent may start an agent, and how a manager learns it.
//
// One function is both the bound and what is shown. The bound was always the
// directories the fleet's sessions were started in, the manager's own included;
// what a fresh fleet lacked was any tool that named one, and a manager has no
// shell to ask. Deriving the shown set from the allowed one keeps a refusal from
// offering a place the tool would refuse.

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// spawnDirsShown is how many directories one answer names. A report holds up to
// 50 live sessions and 32 recent endings, each path up to dirBytes, so the rest
// are counted rather than listed. Asserted by
// TestTheDirectoryListIsBoundedAndTheManagersOwnComesFirst.
const spawnDirsShown = 8

// fleetDirs is every directory a session in the report was started in: the
// places spawn_agent accepts. The manager's own comes first - the folder the
// operator opened Wake in, and the one a fresh fleet needs - then the rest in
// order.
//
// Every session rather than the live ones, for fleetOccupies' reason: a parked
// or ended agent's directory is still one the operator chose. Dir, never Cwd:
// an agent that moved itself must not widen the set.
func fleetDirs(st rpc.Status) []string {
	dirs := make([]string, 0, len(st.Sessions))
	own := ""
	for _, s := range st.Sessions {
		if s.Dir == "" {
			continue
		}
		dirs = append(dirs, s.Dir)
		if s.Name == core.ManagerName {
			own = s.Dir
		}
	}
	slices.Sort(dirs)
	dirs = slices.Compact(dirs)
	if own == "" {
		return dirs
	}
	return slices.Insert(slices.DeleteFunc(dirs, func(d string) bool { return d == own }), 0, own)
}

// fleetOccupies reports whether dir is a directory the fleet is in, and returns
// the fleet's own spelling of it - the one the daemon is asked to start in, never
// the model's string.
//
// Two spellings of one directory are one directory (claude tells a model its cwd
// as the real path, the daemon's Dir keeps the spelling `wake` was started under:
// /tmp against /private/tmp), so an absolute dir is also matched by where it
// resolves to. That reaches nothing new: a match is a fleet directory that dir
// resolves to, and what is started is that directory under its own name. A
// relative path is never resolved - this process's working directory is not
// somewhere a model can see.
func fleetOccupies(st rpc.Status, dir string) (string, bool) {
	dirs := fleetDirs(st)
	if slices.Contains(dirs, dir) {
		return dir, true
	}
	if !filepath.IsAbs(dir) {
		return "", false
	}
	want := resolved(dir)
	for _, d := range dirs {
		if resolved(d) == want {
			return d, true
		}
	}
	return "", false
}

// resolved is dir with its symlinks followed, or dir as written when it does not
// resolve: two paths that do not exist are two places, not one.
func resolved(dir string) string {
	if real, err := filepath.EvalSymlinks(dir); err == nil {
		return real
	}
	return dir
}

// dirList is dirs as one bounded line: each contained and cut, the first
// spawnDirsShown named and the rest counted.
func dirList(dirs []string) string {
	shown := dirs[:min(len(dirs), spawnDirsShown)]
	named := make([]string, len(shown))
	for i, d := range shown {
		named[i] = oneLine(d, dirBytes)
	}
	out := strings.Join(named, ", ")
	if left := len(dirs) - len(shown); left > 0 {
		out += fmt.Sprintf(" (+%d more)", left)
	}
	return out
}

// emptyFleet is what list_agents and roll_up say with no agent running: that,
// and where spawn_agent can start one. Both surfaces ask here, so the two cannot
// give a manager two answers to one question. It still opens with noAgents, so a
// model can tell an empty fleet from a broken tool.
func emptyFleet(st rpc.Status) string {
	dirs := fleetDirs(st)
	if len(dirs) == 0 {
		return noAgents
	}
	return noAgents + " spawn_agent can start one in " + dirList(dirs) + "."
}

// spawnRefusal is what a directory outside the set is told. It lists the set, so
// a wrong guess corrects itself in one call.
func spawnRefusal(st rpc.Status, dir string) error {
	dirs := fleetDirs(st)
	if len(dirs) == 0 {
		return fmt.Errorf("no agent is working in %s, and the fleet reports no directory to start one in", oneLine(dir, dirBytes))
	}
	return fmt.Errorf("no agent is working in %s. spawn_agent starts one only where the fleet already is: %s", oneLine(dir, dirBytes), dirList(dirs))
}
