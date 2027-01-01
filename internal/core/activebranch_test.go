package core

// The active-branch reconstruction: given a conversation's on-disk transcript
// nodes, which uuids lie on the path from root to the live leaf. Rewind leaves
// the rewound turns as a dead branch under an earlier node and writes the
// continuation after the marker, so newest-branch-wins recovers the live one.

import (
	"bytes"
	"encoding/json"
	"maps"
	"strings"
	"testing"
	"time"
)

// u, a and marker build the three node shapes ActiveBranch reads: a user node,
// an assistant node, and a rewind marker - a rewound last-prompt line whose
// leafUuid names the node the conversation was rewound to.
func u(uuid, parent string) TranscriptNode {
	return TranscriptNode{UUID: uuid, ParentUUID: parent, Kind: "user"}
}

func a(uuid, parent string) TranscriptNode {
	return TranscriptNode{UUID: uuid, ParentUUID: parent, Kind: "assistant"}
}

func marker(leaf string) TranscriptNode {
	return TranscriptNode{Kind: "last-prompt", Rewound: true, LeafUUID: leaf}
}

// att and sys are the two records claude chains between a rewind marker's leaf
// and the prompt it cut: a turn-end attachment, a local command's output.
func att(uuid, parent string) TranscriptNode {
	return TranscriptNode{UUID: uuid, ParentUUID: parent, Kind: "attachment"}
}

func sys(uuid, parent string) TranscriptNode {
	return TranscriptNode{UUID: uuid, ParentUUID: parent, Kind: "system"}
}

func TestActiveBranch(t *testing.T) {
	cases := []struct {
		name string
		in   []TranscriptNode
		want []string // uuids expected IN the active set, order-independent
		gone []string // uuids expected NOT in it (dead branch)
	}{
		{
			name: "no rewind is linear",
			in:   []TranscriptNode{u("a", ""), u("b", "a"), u("c", "b")},
			want: []string{"a", "b", "c"},
		},
		{
			name: "one rewind drops the dead branch",
			// a -> b(assistant leaf). dead: c(user) -> d, written first.
			// marker -> b. active: e(user) -> f, written after the marker.
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				u("c", "b"), a("d", "c"),
				marker("b"),
				u("e", "b"), a("f", "e"),
			},
			want: []string{"a", "b", "e", "f"},
			gone: []string{"c", "d"},
		},
		{
			name: "stacked rewinds keep only the newest branch",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				u("c", "b"), a("d", "c"), marker("b"),
				u("e", "b"), a("g", "e"), marker("b"), // rewound to b again
				u("h", "b"), a("i", "h"), // newest branch
			},
			want: []string{"a", "b", "h", "i"},
			gone: []string{"c", "d", "e", "g"},
		},
		{
			name: "rewind with no continuation excludes the dead branch",
			// a -> b(leaf, rewound to). dead: c(user) -> d, written before the
			// marker. No node after the marker: the reply hasn't been sent yet.
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				u("c", "b"), a("d", "c"),
				marker("b"),
			},
			want: []string{"a", "b"},
			gone: []string{"c", "d"},
		},
		{
			name: "stacked rewind with no continuation keeps only the prefix",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				u("c", "b"), a("d", "c"), marker("b"),
				u("e", "b"), a("g", "e"), marker("b"), // rewound to b again, nothing sent since
			},
			want: []string{"a", "b"},
			gone: []string{"c", "d", "e", "g"},
		},
		{
			// Adversarial review, 2026-08-26: a marker whose LeafUUID names no
			// node - malformed, never written by a real rewind, since the
			// target has to already exist to be rewound to - used to fall
			// straight through to lastWritten with no cutoff at all.
			// lastWritten's own backward walk climbs parent pointers
			// unconditionally, so it resurrected c/d wholesale (the branch the
			// FIRST, valid marker had already killed) and x with them, while
			// dropping e/f - the actual live branch - entirely.
			name: "a garbage marker after a valid rewind does not resurrect the dead branch",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"),
				u("c", "b"), a("d", "c"), // dead: killed by the marker below
				marker("b"),
				u("e", "b"), a("f", "e"), // live: written after the marker
				marker("does-not-exist"), // malformed: no node carries this uuid
				u("x", "d"),              // grafted onto the dead branch afterwards
			},
			want: []string{"a", "b", "e", "f"},
			gone: []string{"c", "d", "x"},
		},
		{
			// 2.1.288 on: the marker names the last assistant (b), but the cut
			// prompt - and so the replacement - hangs off the turn-end attachment
			// t written under it, before the marker.
			name: "a turn-end attachment between the leaf and the cut is a hop",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), att("t", "b"),
				u("c", "t"), a("d", "c"),
				marker("b"),
				u("e", "t"), a("f", "e"),
			},
			want: []string{"a", "b", "t", "e", "f"},
			gone: []string{"c", "d"},
		},
		{
			// A local command: its user record is the leaf, its output the
			// system record the next prompt hangs off.
			name: "a local command's system record after the leaf is a hop",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), att("t", "b"),
				u("cav", "t"), u("cmd", "cav"), sys("out", "cmd"),
				u("c", "out"), a("d", "c"),
				marker("cmd"),
				u("e", "out"), a("f", "e"),
			},
			want: []string{"a", "b", "t", "cav", "cmd", "out", "e", "f"},
			gone: []string{"c", "d"},
		},
		{
			name: "hops chain: a system record under an attachment under the leaf",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), att("t", "b"), sys("s", "t"),
				u("c", "s"), a("d", "c"),
				marker("b"),
				u("e", "s"), a("f", "e"),
			},
			want: []string{"a", "b", "t", "s", "e", "f"},
			gone: []string{"c", "d"},
		},
		{
			name: "a rewind through a hop with no continuation stays on the marker's leaf",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), att("t", "b"),
				u("c", "t"), a("d", "c"),
				marker("b"),
			},
			want: []string{"a", "b"},
			gone: []string{"c", "d", "t"},
		},
		{
			// The dead branch's own trailing attachment (x, under the dead
			// answer d) is no hop: a hop never enters a user or assistant record
			// written before the marker, so nothing grafted onto x lives.
			name: "the dead branch's trailing attachment is not a hop into the old turn",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), att("t", "b"),
				u("c", "t"), a("d", "c"), att("x", "d"),
				marker("b"),
				u("e", "t"), a("f", "e"),
				u("y", "x"), a("z", "y"), // newer still, and naming the dead branch
			},
			want: []string{"a", "b", "t", "e", "f"},
			gone: []string{"c", "d", "x", "y", "z"},
		},
		{
			name: "stacked rewinds through hops keep only the newest branch",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), att("t", "b"),
				u("c", "t"), a("d", "c"), att("t2", "d"),
				marker("b"),
				u("e", "t"), a("f", "e"), att("t3", "f"), // first continuation
				marker("b"), // rewound to b again
				u("g", "t"), a("h", "g"),
			},
			want: []string{"a", "b", "t", "g", "h"},
			gone: []string{"c", "d", "t2", "e", "f", "t3"},
		},
		{
			// Two prompts sent after a rewind through a hop: the newer one lives.
			name: "the newest of two continuations through a hop wins",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), att("t", "b"),
				u("c", "t"), a("d", "c"),
				marker("b"),
				u("e", "t"), a("f", "e"),
				u("g", "t"), a("h", "g"),
			},
			want: []string{"a", "b", "t", "g", "h"},
			gone: []string{"c", "d", "e", "f"},
		},
		{
			// 2.1.347: a rewind to the first prompt writes leafUuid null, and what
			// is sent next is a new root.
			name: "a rewind to the first prompt leaves nothing live",
			in:   []TranscriptNode{u("a", ""), a("b", "a"), u("c", "b"), a("d", "c"), marker("")},
			gone: []string{"a", "b", "c", "d"},
		},
		{
			name: "a rewind to the first prompt continues from a new root",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), u("c", "b"), a("d", "c"),
				marker(""),
				u("g", ""), a("h", "g"),
			},
			want: []string{"g", "h"},
			gone: []string{"a", "b", "c", "d"},
		},
		{
			name: "a rewind to the first prompt after an earlier rewind keeps only the new root",
			in: []TranscriptNode{
				u("a", ""), a("b", "a"), u("c", "b"), a("d", "c"), marker("b"),
				u("e", "b"), a("f", "e"),
				marker(""),
				u("g", ""), a("h", "g"),
			},
			want: []string{"g", "h"},
			gone: []string{"a", "b", "c", "d", "e", "f"},
		},
		{
			name: "a rewind to the first prompt continues under a root attachment",
			in: []TranscriptNode{
				att("t0", ""), u("a", "t0"), a("b", "a"),
				marker(""),
				u("g", "t0"), a("h", "g"),
			},
			want: []string{"t0", "g", "h"},
			gone: []string{"a", "b"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			set := ActiveBranch(tc.in).Live
			for _, w := range tc.want {
				if !set[w] {
					t.Errorf("%s: %q missing from the active set", tc.name, w)
				}
			}
			for _, g := range tc.gone {
				if set[g] {
					t.Errorf("%s: %q should be dead but is active", tc.name, g)
				}
			}
		})
	}
}

// The recorded rewind fixture proves the reconstruction on a real transcript.
// It rewinds past a "remember 42" turn and its "7,42" answer; the active set
// must hold the branch written after the rewind marker and drop the one before.
func TestActiveBranchOverTheRecordedRewind(t *testing.T) {
	lines := readLines(t, "testdata/transcript/rewind-tree.jsonl")
	var nodes []TranscriptNode
	for _, l := range lines {
		if n, ok := DecodeTranscriptNode(l); ok {
			nodes = append(nodes, n)
		}
	}
	set := ActiveBranch(nodes).Live

	const (
		liveTarget = "e1a3188f-12d6-4b11-9ba5-86f2a346ac32" // "ok" - the rewind leaf
		liveReask  = "54bef517-1e4c-48a2-a09b-0fc6fbac2841" // the re-asked question
		liveLeaf   = "6e106760-7e6a-41dc-85f2-4042d7aa954d" // the live answer, "7"

		deadAsk42 = "209bcbe6-f911-4de6-8316-f8c4a7b2cfbb" // "remember 42"
		deadOK    = "fa30dd21-072c-4912-a276-014a9fdc60a1"
		deadList  = "83767235-9760-449c-a942-5c30a6681dd6"
		deadAns   = "0e30d10d-61ba-4ec6-8dc0-7acdacf6efcd" // "7,42"
	)
	for _, id := range []string{liveTarget, liveReask, liveLeaf} {
		if !set[id] {
			t.Errorf("%s is on the live branch but the reconstruction dropped it", id)
		}
	}
	for _, id := range []string{deadAsk42, deadOK, deadList, deadAns} {
		if set[id] {
			t.Errorf("%s was rewound away but the reconstruction kept it: the rewound turn comes back on reopen", id)
		}
	}
}

// A checkpointing session writes file-history-snapshot and file-history-delta
// lines between its turns (file-history.jsonl). Neither is a tree node nor an
// event, so neither moves the active branch or reaches a pane.
func TestFileHistoryLinesAreNeitherNodesNorEvents(t *testing.T) {
	lines := readLines(t, "testdata/transcript/file-history.jsonl")
	var all, without []TranscriptNode
	history := 0
	for _, l := range lines {
		isHistory := bytes.Contains(l, []byte(`"type":"file-history-`))
		if isHistory {
			history++
			if evs, err := DecodeTranscriptLine(l); err != nil || len(evs) != 0 {
				t.Errorf("a file-history line decoded to %v (err %v), want nothing: %.80s", evs, err, l)
			}
		}
		n, ok := DecodeTranscriptNode(l)
		if !ok {
			continue
		}
		if isHistory {
			t.Errorf("a file-history line is a tree node %+v", n)
		}
		all = append(all, n)
		if !isHistory {
			without = append(without, n)
		}
	}
	if history < 5 {
		t.Fatalf("found %d file-history lines, want the fixture's snapshots and deltas", history)
	}
	if got, want := ActiveBranch(all).Live, ActiveBranch(without).Live; !maps.Equal(got, want) || len(got) == 0 {
		t.Errorf("the active branch moved with file-history lines in it: %d nodes, want %d", len(got), len(want))
	}
}

// The recordings of a rewind followed by a new prompt, on claude 2.1.288, 2.1.310
// and 2.1.347 (skeletons: ids, parents, text and markers only). In each the marker
// names the last assistant, a local command's own user record, or - for a rewind
// to the first prompt - nothing, while the replacement hangs off a record written
// after that and before the marker, or is a new root: every re-read lost it.
func TestActiveBranchKeepsTheReplacementAfterARewindOnEveryRecordedVersion(t *testing.T) {
	cutAtThree := [2][]string{{"one", "threeb"}, {"two", "three"}}
	for _, tc := range []struct {
		name       string
		live, dead []string
	}{
		{"rewind-hop-attachment-2.1.288", cutAtThree[0], cutAtThree[1]},
		{"rewind-hop-localcommand-2.1.310", cutAtThree[0], cutAtThree[1]},
		{"rewind-hop-attachment-2.1.347", cutAtThree[0], cutAtThree[1]},
		{"rewind-hop-localcommand-2.1.347", cutAtThree[0], cutAtThree[1]},
		{"rewind-first-prompt-2.1.347", []string{"oneb"}, []string{"one", "two"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lines := readLines(t, "testdata/transcript/"+tc.name+".jsonl")
			var nodes []TranscriptNode
			for _, l := range lines {
				if n, ok := DecodeTranscriptNode(l); ok {
					nodes = append(nodes, n)
				}
			}
			set := ActiveBranch(nodes).Live
			byText := recordedPrompts(t, lines)
			for _, word := range tc.live {
				if !set[byText[word]] {
					t.Errorf("the prompt %q is on the live branch but the reconstruction dropped it", word)
				}
			}
			for _, word := range tc.dead {
				if set[byText[word]] {
					t.Errorf("the prompt %q was rewound away but the reconstruction kept it", word)
				}
			}
			if cut, parent := recordedCut(t, lines); cut != "" && parent[cut] != "" && !set[parent[cut]] {
				t.Errorf("the cut prompt's parent %s is not on the live branch", parent[cut])
			}
		})
	}
}

// recordedPrompts maps each typed prompt's last word to its record's uuid -
// "reply with the word two and nothing else" is "two".
func recordedPrompts(t *testing.T, lines [][]byte) map[string]string {
	t.Helper()
	out := map[string]string{}
	for _, l := range lines {
		var f struct {
			Type, UUID string
			Message    struct{ Content []struct{ Text string } }
		}
		if err := json.Unmarshal(l, &f); err != nil || f.Type != "user" || len(f.Message.Content) == 0 {
			continue
		}
		fields := strings.Fields(f.Message.Content[0].Text)
		if len(fields) >= 6 && fields[0] == "reply" {
			out[fields[4]] = f.UUID
		}
	}
	return out
}

// recordedCut is the marker's cutUuid (claude 2.1.335 on; empty before) and
// every record's parent, so a test can hold the hop rule to the exact answer.
func recordedCut(t *testing.T, lines [][]byte) (string, map[string]string) {
	t.Helper()
	parent, cut := map[string]string{}, ""
	for _, l := range lines {
		var f struct {
			Type, UUID, ParentUUID, CutUUID string
			Rewound                         bool
		}
		if err := json.Unmarshal(l, &f); err != nil {
			continue
		}
		if f.UUID != "" {
			parent[f.UUID] = f.ParentUUID
		}
		if f.Type == "last-prompt" && f.Rewound {
			cut = f.CutUUID
		}
	}
	return cut, parent
}

// A parent cycle among hops is a malformed transcript, and must end the walk.
func TestActiveBranchEndsOnACycleOfHops(t *testing.T) {
	done := make(chan Branch, 1)
	go func() { done <- ActiveBranch([]TranscriptNode{att("x", "y"), att("y", "x"), marker("x")}) }()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("ActiveBranch never returned over a cycle of hops")
	}
}
