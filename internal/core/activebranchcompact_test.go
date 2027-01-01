package core

// A /compact after a rewind. testdata/transcript/rewind-then-compact.jsonl is
// hand-built, in the shape claude 2.1.358 writes: the compaction's boundary is a
// system record with no parent that names the record it follows in
// logicalParentUuid, and everything after it chains from the boundary.

import (
	"fmt"
	"testing"
)

// The fixture's records by number; see the file for what each says.
func compactFixtureID(n int) string { return fmt.Sprintf("c%07d-0000-4000-8000-%012d", n, n) }

// compactFixtureNodes is the fixture's tree nodes, minus the records numbered in drop
// and the rewind marker when dropMarker is set - how the control cases below are cut
// from it.
func compactFixtureNodes(t *testing.T, dropMarker bool, drop ...int) []TranscriptNode {
	t.Helper()
	gone := map[string]bool{}
	for _, n := range drop {
		gone[compactFixtureID(n)] = true
	}
	var nodes []TranscriptNode
	for _, l := range readLines(t, "testdata/transcript/rewind-then-compact.jsonl") {
		n, ok := DecodeTranscriptNode(l)
		if !ok || gone[n.UUID] || (dropMarker && n.Rewound) {
			continue
		}
		nodes = append(nodes, n)
	}
	return nodes
}

// The bug: a rewind marker starts the walk forward from its leaf, and a forward
// walk cannot cross the parentless boundary, so the live leaf stopped at the last
// record before the compaction and every turn after it was dropped on a reopen.
func TestActiveBranchCrossesACompactionAfterARewind(t *testing.T) {
	set := ActiveBranch(compactFixtureNodes(t, false))
	for _, n := range []int{10, 11, 14, 15, 16, 17, 18} { // the boundary, the summary, "Compacted", both post-compaction turns
		if !set[compactFixtureID(n)] {
			t.Errorf("record %d is after the compaction on the live branch, but the reconstruction dropped it", n)
		}
	}
	for _, n := range []int{3, 4} { // the turn rewound away
		if set[compactFixtureID(n)] {
			t.Errorf("record %d was rewound away, but the reconstruction kept it", n)
		}
	}
}

// Held for the fix not to move: a compaction with no rewind walks back from the last
// record written and stops at the boundary, so what came before the compaction is not
// on the live branch (the turns after it are).
func TestActiveBranchOfACompactionAloneIsTheChainFromItsBoundary(t *testing.T) {
	set := ActiveBranch(compactFixtureNodes(t, true, 3, 4))
	for _, n := range []int{10, 11, 14, 15, 16, 17, 18} {
		if !set[compactFixtureID(n)] {
			t.Errorf("record %d is after the compaction, but the reconstruction dropped it", n)
		}
	}
	for _, n := range []int{1, 2, 5, 6, 9} {
		if set[compactFixtureID(n)] {
			t.Errorf("record %d is before the compaction, and was on the live branch", n)
		}
	}
}
