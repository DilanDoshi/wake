package daemon

import "github.com/DilanDoshi/wake/internal/rpc"

// A fork's ParentID is the roster id of the row it was cut from, and a wake after a /clear
// files that row under its conversation instead (replaceParked). The report names the
// parent where it is filed now, so a window attached after the wake still finds a row under
// the fork's ParentID and draws `forked from` (BUG-119).
//
// By identity, never by looking an id up again: the id a wake left is free, and a session
// resumed under it is another agent whose forks are its own. So the row's filing is shared,
// not named - the row, and each row a wake of it files in its place, hold one *filing; a fork
// holds its parent's when it is admitted. A holder of the old id gets a filing of its own, and
// an import gets none, because its source is a transcript no row holds (importSource refuses a
// held one) and so fileUnder finds no row.
//
// agent.parent never changes (a woken fork carries it as it was). The filing is daemon memory
// only: the park book holds no parent, and every row that holds a filing dies with the daemon.

// filing is where one roster row is filed now. Written only under server.mu.
type filing struct{ id string }

// fileUnder gives a row being admitted the filing of the row it was forked from, when a row
// holds that id. The caller holds s.mu.
func (s *server) fileUnder(a *agent) {
	if row, ok := s.agents[a.parent]; ok {
		a.parentFiled = row.filed
	}
}

// parentNow is the id of the row this one was forked from, where that row is filed now. The
// caller holds s.mu.
func (a *agent) parentNow() string {
	if a.parentFiled != nil {
		return a.parentFiled.id
	}
	return a.parent
}

// movedParents is the forks whose parent was filed under another id since, and where. Nil
// when none was, which is every report of a fleet no wake re-keyed. The caller holds s.mu.
func movedParents(agents []*agent) map[*agent]string {
	var moved map[*agent]string
	for _, a := range agents {
		if now := a.parentNow(); now != a.parent {
			if moved == nil {
				moved = make(map[*agent]string)
			}
			moved[a] = now
		}
	}
	return moved
}

// snapshotThrough is this row's report line with its ParentID where its parent is filed now:
// the report's own copy, never the agent's edge.
func (a *agent) snapshotThrough(moved map[*agent]string) rpc.SessionStatus {
	snap := a.snapshot()
	if parent, ok := moved[a]; ok {
		snap.ParentID = parent
	}
	return snap
}
