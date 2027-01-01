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
		want []string
		gone []string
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
			want: []string{"j", "k", "l"},
			gone: []string{"c", "d", "g", "h", "i"},
		},
		{
			name: "a rewind after a compaction keeps its own replacement",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				boundary("c", "b"), u("d", "c"), a("e", "d"),
				u("f", "e"), a("g", "f"), marker("e"),
				u("h", "e"), a("i", "h"),
			},
			want: []string{"c", "d", "e", "h", "i"},
			gone: []string{"a", "b", "f", "g"},
		},
		{
			name: "a rewind to the first prompt, then a compaction",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), marker(""),
				u("c", ""), a("d", "c"),
				boundary("e", "d"), u("f", "e"), a("g", "f"),
			},
			want: []string{"e", "f", "g"},
			gone: []string{"a", "b", "c", "d"},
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
			gone: []string{"a", "b", "c", "d"},
		},
		{
			name: "a record that has a parent keeps it whatever it names",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				u("c", "b"), a("d", "c"), marker("b"),
				u("e", "b"), a("f", "e"),
				{UUID: "g", ParentUUID: "f", LogicalParentUUID: "d", Kind: "system"}, u("h", "g"),
			},
			want: []string{"a", "b", "e", "f", "g", "h"},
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
			want: []string{"g", "h"},
			gone: []string{"c", "d", "e", "f"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			set := ActiveBranch(tc.in)
			for _, id := range tc.want {
				if !set[id] {
					t.Errorf("%s is on the live branch but the reconstruction dropped it", id)
				}
			}
			for _, id := range tc.gone {
				if set[id] {
					t.Errorf("%s is not on the live branch but the reconstruction kept it", id)
				}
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
				if len(got) != len(want) {
					t.Errorf("%d nodes with the name, %d without it", len(got), len(want))
				}
				for id := range want {
					if !got[id] {
						t.Errorf("%s is on the branch without the name and not with it", id)
					}
				}
			})
		}
	}
}
