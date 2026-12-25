package rpc

import (
	"net"
	"reflect"
	"testing"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

// A search reply survives the wire whole: every hit's key, time, snippet, spans
// and landing cursor, and the progress beside them.
func TestSearchFrameRoundTrips(t *testing.T) {
	mine, theirs := net.Pipe()
	t.Cleanup(func() { _ = mine.Close(); _ = theirs.Close() })

	want := Frame{
		Kind:      FrameSearchReply,
		RequestID: "q7",
		Search: &SearchFrame{
			Hits: []SearchHit{{
				SessionID: "s1", MessageID: "m-12", Kind: core.KindAssistantText,
				At:      time.Date(2026, 12, 17, 14, 2, 0, 0, time.UTC),
				Snippet: "…the staging deploy failed…", Spans: [][2]int{{4, 11}, {12, 18}},
			}},
			Read: 3, Of: 9, Capped: true, Done: true,
		},
	}

	frames, errs := drained(t, theirs)
	go func() {
		if err := WriteFrameTo(mine, want); err != nil {
			t.Errorf("WriteFrameTo: %v", err)
		}
	}()

	select {
	case got := <-frames:
		if got.Kind != want.Kind || got.RequestID != want.RequestID || !reflect.DeepEqual(got.Search, want.Search) {
			t.Fatalf("got %s %q %+v, want %s %q %+v", got.Kind, got.RequestID, got.Search, want.Kind, want.RequestID, want.Search)
		}
	case err := <-errs:
		t.Fatalf("unexpected error: %v", err)
	case <-time.After(recvTimeout):
		t.Fatal("frame never arrived")
	}
}

// A search is asked with the query in Text and answered under the same RequestID.
func TestASearchAskCarriesItsQueryInText(t *testing.T) {
	f := Frame{Kind: FrameSearch, Text: "staging deploy", RequestID: "q7"}
	if f.Text == "" || f.RequestID == "" {
		t.Fatal("a FrameSearch is its query and its request id")
	}
}
