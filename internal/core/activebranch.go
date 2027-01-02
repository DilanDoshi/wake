package core

// Reconstructing a conversation's live branch from its on-disk tree.
//
// A rewind does not delete the rewound turns: claude writes them to disk under
// a dead branch hanging off an earlier node, and writes the continuation after
// a rewind marker. So on reopen both branches are on disk, and the reader has
// to choose the live one - or the rewound turns come back. The choice is file
// order: among a node's children the one written last is the live one.

// TranscriptNode is one on-disk transcript line's place in the tree - its own
// identity and its parent's - or, for a last-prompt line, the rewind marker
// it carries instead. It holds no message content; DecodeTranscriptLine
// still reads that for the lines the active-branch walk in daemon/history.go
// keeps.
type TranscriptNode struct {
	UUID, ParentUUID  string
	Kind              string // "user" | "assistant" | "last-prompt" | other
	Rewound           bool   // true only on a last-prompt rewind marker
	LeafUUID          string // the active leaf, on a last-prompt marker
	Source            string // the uuid Wake stamped, on a message claude took up mid-turn
	LogicalParentUUID string // the record a compaction's parentless boundary follows
}

// Branch is a conversation's live path, read once and held two ways. Live is every
// uuid on it, from the root: what was said, a compaction's earlier turns included.
// Summarized is the part of Live written before the newest compaction boundary on
// it, which the compaction's summary stands in for. The rewind picker keeps to the
// records from the boundary on, as it always has (QA read claude as refusing a rewind
// to an earlier one; unprobed), so it reads Live without Summarized, and history reads Live.
type Branch struct {
	Live, Summarized map[string]bool
}

// Rewindable is whether a rewind can name the record: live, and not summarized away.
func (b Branch) Rewindable(uuid string) bool { return b.Live[uuid] && !b.Summarized[uuid] }

// ActiveBranch returns the live path of a conversation's tree, from the root down
// to the live leaf, as a Branch. The leaf is found by descending from
// the latest rewind marker whose leaf resolves to a node - or, with no
// marker that resolves, from the last node written - taking the newest child
// at each fork that was written *after* that marker ("newest branch wins");
// the active set is that leaf's path back to the root. See spec §5.
//
// A rewind's dead branch is written before its marker, so a plain "newest
// child" walk would still descend into it the moment the marker has no
// continuation yet - the operator rewound but hasn't sent the replacement
// turn. markerOrder is the cutoff that keeps that dead branch out: only a
// child written after the latest marker may be descended into.
//
// The marker's leaf is the last user or assistant record before the cut, not
// the cut prompt's parent: the replacement prompt hangs off an attachment or a
// local command's system record written before the marker, so the walk first
// hops through those (startsFrom; testdata/transcript/rewind-hop-*). A rewind to
// the first prompt names no leaf at all (null): the root stands in for it.
//
// The latest marker is trusted only once it resolves. A marker naming a leaf
// no node carries - never written by a real rewind, since the target has to
// already exist on disk to be rewound to - used to fall straight through to
// lastWritten with no cutoff at all: the backward walk below climbs parent
// pointers unconditionally, with nothing to stop it crossing back through a
// branch an EARLIER, valid rewind had already killed. Walking the markers
// newest to oldest and taking the first whose leaf resolves keeps that
// earlier marker's own cutoff in force instead of discarding it. Not
// reachable from a real Claude Code transcript; bulletproofing all the same.
//
// A compaction's boundary has no parent and names the record it follows
// (LogicalParentUUID), so the walk forward from a marker reaches it as that
// record's child, and what came after the compaction stays on the branch. The
// walk back follows the same link, so what was said before the compaction is on
// the branch too (Live), and everything it reaches past the newest boundary is
// marked Summarized: one walk, and the boundary itself is not of the part before
// it. A name that matches no record written before the boundary leaves it a
// parentless record, as it was, and the walk stops there: claude 2.1.278, .283
// and .303 name a record written after it, so a session from those versions that
// was rewound and then compacted still loses what follows (BUG-125).
//
// Pure: nodes in, branch out. It reads only tree structure - identity,
// parentage and the rewind markers - never message content.
func ActiveBranch(nodes []TranscriptNode) Branch {
	parent := make(map[string]string, len(nodes))
	link := map[string]string{} // a boundary's uuid to the record it follows
	order := make(map[string]int, len(nodes))
	children := map[string][]string{}
	message := make(map[string]bool, len(nodes))
	type rewindMarker struct {
		leaf string
		idx  int
	}
	var markers []rewindMarker
	for i, n := range nodes {
		// Rewound is set by the airlock on a rewind marker and on nothing else,
		// so it stands in for the marker kind without naming Claude's wire word.
		// Collected in file order; which one is trusted is decided below, once
		// order is complete enough to test resolvability against.
		if n.Rewound {
			markers = append(markers, rewindMarker{leaf: n.LeafUUID, idx: i})
			continue
		}
		if n.UUID == "" {
			continue
		}
		// A boundary's link is kept apart; parent stays as written. The name is looked up
		// before this node is recorded, so one naming itself is no link.
		from := n.ParentUUID
		if _, written := order[n.LogicalParentUUID]; from == "" && written {
			from = n.LogicalParentUUID
			link[n.UUID] = from
		}
		parent[n.UUID] = n.ParentUUID
		order[n.UUID] = i
		message[n.UUID] = n.IsMessage()
		children[from] = append(children[from], n.UUID)
	}

	// The newest marker whose leaf actually names a node. None resolving - no
	// rewind at all, or every marker malformed - reads the same as no rewind:
	// start from the last node written, with no cutoff.
	start, markerOrder, found := "", -1, false
	for i := len(markers) - 1; i >= 0; i-- {
		if _, ok := order[markers[i].leaf]; ok || markers[i].leaf == "" {
			start, markerOrder, found = markers[i].leaf, markers[i].idx, true
			break
		}
	}
	if !found {
		start = lastWritten(order)
	}
	leaf := descendNewest(startsFrom(start, children, order, message, markerOrder), children, order, markerOrder)

	return walkBack(leaf, parent, link, len(nodes))
}

// walkBack is the live leaf's path to the root: up each parent, and across a boundary's
// link where a record has none. Everything reached after the first crossing - the newest
// boundary on the path - is Summarized. A link is only ever made for a parentless record,
// so the parent check matters for a malformed file that writes one uuid twice.
func walkBack(leaf string, parent, link map[string]string, size int) Branch {
	b := Branch{Live: make(map[string]bool, size), Summarized: map[string]bool{}}
	crossed := false
	for u := leaf; u != ""; {
		if b.Live[u] {
			break // a parent cycle in a malformed transcript ends the walk
		}
		b.Live[u] = true
		if crossed {
			b.Summarized[u] = true
		}
		next := parent[u]
		if l, ok := link[u]; ok && next == "" {
			next, crossed = l, true
		}
		u = next
	}
	return b
}

// lastWritten is the uuid with the greatest file order - the last node the
// transcript wrote, and the leaf of a conversation that was never rewound.
func lastWritten(order map[string]int) string {
	best, bi := "", -1
	for u, i := range order {
		if i > bi {
			best, bi = u, i
		}
	}
	return best
}

// startsFrom is where the descent from a marker's leaf begins: the newest node
// written after the marker whose parent is the leaf or a hop - a record written
// before the marker that is neither a user nor an assistant one, reached from the
// leaf through such records. None found, the leaf stands. A hop never enters a
// user or assistant record, so the cut branch stays dead.
func startsFrom(leaf string, children map[string][]string, order map[string]int, message map[string]bool, cutoff int) string {
	best, bi := leaf, cutoff
	seen := map[string]bool{}
	for stack := []string{leaf}; len(stack) > 0; {
		u := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if seen[u] {
			continue
		}
		seen[u] = true
		for _, k := range children[u] {
			switch {
			case order[k] > cutoff:
				if order[k] > bi {
					best, bi = k, order[k]
				}
			case !message[k]:
				stack = append(stack, k)
			}
		}
	}
	return best
}

// descendNewest follows the newest child at each fork down to the live leaf,
// considering only a child written after cutoff - the latest rewind marker's
// file-order index, or -1 with no rewind, so every child qualifies. A child
// at or before cutoff is a dead branch a rewind left behind; if none of a
// node's children qualify - no kids at all, or a rewind with no continuation
// written yet - that node is the live leaf itself. seen stops a child cycle
// in a malformed transcript.
func descendNewest(u string, children map[string][]string, order map[string]int, cutoff int) string {
	seen := map[string]bool{}
	for !seen[u] {
		seen[u] = true
		next, ni := "", cutoff
		for _, k := range children[u] {
			if order[k] > ni {
				next, ni = k, order[k]
			}
		}
		if next == "" {
			return u
		}
		u = next
	}
	return u
}
