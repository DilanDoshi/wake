package core

// A /compact after a rewind. testdata/transcript/rewind-then-compact.jsonl is
// hand-built, in the shape claude 2.1.358 writes: the compaction's boundary is a
// system record with no parent that names the record it follows in
// logicalParentUuid, and everything after it chains from the boundary.

import (
	"fmt"
	"maps"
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
// What was said before the compaction is on the branch too, summarized.
func TestActiveBranchCrossesACompactionAfterARewind(t *testing.T) {
	b := ActiveBranch(compactFixtureNodes(t, false))
	for _, n := range []int{10, 11, 14, 15, 16, 17, 18} { // the boundary, the summary, "Compacted", both post-compaction turns
		if !b.Rewindable(compactFixtureID(n)) {
			t.Errorf("record %d is after the compaction on the live branch, but the reconstruction dropped it", n)
		}
	}
	for _, n := range []int{1, 2, 5, 6, 9} { // said before it: live, and no rewind can name them
		if id := compactFixtureID(n); !b.Live[id] || !b.Summarized[id] {
			t.Errorf("record %d is before the compaction: live %v, summarized %v, want both", n, b.Live[id], b.Summarized[id])
		}
	}
	for _, n := range []int{3, 4} { // the turn rewound away
		if b.Live[compactFixtureID(n)] {
			t.Errorf("record %d was rewound away, but the reconstruction kept it", n)
		}
	}
}

// A compaction with no rewind walks back from the last record written, across its
// boundary: what came before it is on the live branch, summarized, and the records
// from the boundary on are the ones a rewind can name - the range it had before
// the turns before a compaction were drawn on a reopen.
func TestActiveBranchOfACompactionAloneReachesBackPastItsBoundary(t *testing.T) {
	b := ActiveBranch(compactFixtureNodes(t, true, 3, 4))
	for _, n := range []int{10, 11, 14, 15, 16, 17, 18} {
		if !b.Rewindable(compactFixtureID(n)) {
			t.Errorf("record %d is after the compaction, but a rewind cannot name it", n)
		}
	}
	for _, n := range []int{1, 2, 5, 6, 7, 8, 9} {
		if id := compactFixtureID(n); !b.Live[id] || !b.Summarized[id] || b.Rewindable(id) {
			t.Errorf("record %d is before the compaction: live %v, summarized %v, rewindable %v, want true, true and false", n, b.Live[id], b.Summarized[id], b.Rewindable(id))
		}
	}
}

// boundary is a compaction's boundary: no parent, the record it follows in logical.
func boundary(uuid, logical string) TranscriptNode {
	return TranscriptNode{UUID: uuid, Kind: "system", LogicalParentUUID: logical}
}

// The decoder hands the walk the boundary's link, and a record with a parent has none.
func TestDecodeTranscriptNodeReadsACompactionBoundarysLogicalParent(t *testing.T) {
	var got, plain TranscriptNode
	for _, l := range readLines(t, "testdata/transcript/rewind-then-compact.jsonl") {
		n, ok := DecodeTranscriptNode(l)
		switch {
		case ok && n.UUID == compactFixtureID(10):
			got = n
		case ok && n.UUID == compactFixtureID(11):
			plain = n
		}
	}
	if got.ParentUUID != "" || got.LogicalParentUUID != compactFixtureID(9) {
		t.Errorf("the boundary decoded as parent %q, logical parent %q, want no parent and %q", got.ParentUUID, got.LogicalParentUUID, compactFixtureID(9))
	}
	if plain.LogicalParentUUID != "" || plain.ParentUUID != compactFixtureID(10) {
		t.Errorf("the summary decoded as parent %q, logical parent %q, want %q and none", plain.ParentUUID, plain.LogicalParentUUID, compactFixtureID(10))
	}
}

// The live branch, built by hand, across shapes the fixture does not have.
func TestActiveBranchAcrossCompactions(t *testing.T) {
	cases := []struct {
		name string
		in   []TranscriptNode
		// want is what a rewind can name, summarized what was said before the newest
		// boundary, gone what is not on the live branch; together they are every record.
		want, summarized, gone []string
	}{
		{
			name: "two compactions after a rewind",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				u("c", "b"), a("d", "c"), marker("b"),
				u("e", "b"), a("f", "e"),
				boundary("g", "f"), u("h", "g"), a("i", "h"),
				boundary("j", "i"), u("k", "j"), a("l", "k"),
			},
			want:       []string{"j", "k", "l"},
			summarized: []string{"a", "b", "e", "f", "g", "h", "i"},
			gone:       []string{"c", "d"},
		},
		{
			name: "a rewind after a compaction keeps its own replacement",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				boundary("c", "b"), u("d", "c"), a("e", "d"),
				u("f", "e"), a("g", "f"), marker("e"),
				u("h", "e"), a("i", "h"),
			},
			want:       []string{"c", "d", "e", "h", "i"},
			summarized: []string{"a", "b"},
			gone:       []string{"f", "g"},
		},
		{
			name: "a rewind to the first prompt, then a compaction",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), marker(""),
				u("c", ""), a("d", "c"),
				boundary("e", "d"), u("f", "e"), a("g", "f"),
			},
			want:       []string{"e", "f", "g"},
			summarized: []string{"c", "d"},
			gone:       []string{"a", "b"},
		},
		{
			// 2.1.278, .283 and .303 name a record written after the boundary, one that hangs off
			// the boundary itself: no link is made, and the boundary is a root as it always was.
			name: "a boundary naming a record written after it stays a parentless record",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), marker(""),
				u("c", ""), a("d", "c"),
				boundary("e", "x"), att("f", "e"), u("g", "f"), att("x", "g"), u("h", "x"), a("i", "h"),
			},
			want: []string{"e", "f", "g", "x", "h", "i"},
			gone: []string{"a", "b", "c", "d"}, // no link was made: nothing before the boundary is reached
		},
		{
			// x is a sibling branch written after the boundary: naming it makes no link, and it is no
			// part of the conversation.
			name: "a boundary naming a sibling branch written after it reaches nothing before it",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				boundary("e", "x"), u("f", "e"), a("g", "f"),
				a("x", "b"), marker("g"), u("h", "g"),
			},
			want: []string{"e", "f", "g", "h"},
			gone: []string{"a", "b", "x"},
		},
		{
			name: "a record that has a parent keeps it whatever it names",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				u("c", "b"), a("d", "c"), marker("b"),
				u("e", "b"), a("f", "e"),
				{UUID: "g", ParentUUID: "f", LogicalParentUUID: "d", Kind: "system"}, u("h", "g"),
			},
			want: []string{"a", "b", "e", "f", "g", "h"}, // no compaction on the path
			gone: []string{"c", "d"},
		},
		{
			name: "a rewind, then a compaction with nothing after it yet",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				u("c", "b"), a("d", "c"), marker("b"),
				u("e", "b"), a("f", "e"),
				boundary("g", "f"), u("h", "g"),
			},
			want:       []string{"g", "h"},
			summarized: []string{"a", "b", "e", "f"},
			gone:       []string{"c", "d"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b := ActiveBranch(tc.in)
			for _, id := range tc.want {
				if !b.Rewindable(id) {
					t.Errorf("%s is after the newest compaction on the live branch (live %v, summarized %v)", id, b.Live[id], b.Summarized[id])
				}
			}
			for _, id := range tc.summarized {
				if !b.Live[id] || !b.Summarized[id] {
					t.Errorf("%s is before the newest compaction on the live branch (live %v, summarized %v)", id, b.Live[id], b.Summarized[id])
				}
			}
			for _, id := range tc.gone {
				if b.Live[id] {
					t.Errorf("%s is not on the live branch but the reconstruction kept it", id)
				}
			}
			if n := len(tc.want) + len(tc.summarized); len(b.Live) != n {
				t.Errorf("%d records are live, want the %d named", len(b.Live), n)
			}
		})
	}
}

// A boundary whose name matches no record written before it - nothing, or itself - is a
// parentless record and nothing more: the branch is what it is with the name left off. The
// rewind to the first prompt is the arm where it matters, since a parentless record is then a
// candidate root.
func TestActiveBranchIgnoresALogicalParentThatNamesNothingEarlier(t *testing.T) {
	sessions := map[string][]TranscriptNode{
		"no rewind":                    {u("a", ""), a("b", "a")},
		"a rewind":                     {u("a", ""), a("b", "a"), u("c", "b"), a("d", "c"), marker("b"), u("e", "b"), a("f", "e")},
		"a rewind to the first prompt": {u("a", ""), a("b", "a"), marker(""), u("c", ""), a("d", "c")},
	}
	for name, before := range sessions {
		for _, logical := range []string{"not-a-record", "g"} { // nothing, and itself
			t.Run(name+" naming "+logical, func(t *testing.T) {
				in := append(append([]TranscriptNode(nil), before...), boundary("g", logical), u("h", "g"), a("i", "h"))
				bare := append([]TranscriptNode(nil), in...)
				for i := range bare {
					bare[i].LogicalParentUUID = ""
				}
				got, want := ActiveBranch(in), ActiveBranch(bare)
				if !maps.Equal(got.Live, want.Live) || !maps.Equal(got.Summarized, want.Summarized) {
					t.Errorf("the branch moved with the name: live %v summarized %v, want %v and %v", got.Live, got.Summarized, want.Live, want.Summarized)
				}
			})
		}
	}
}
