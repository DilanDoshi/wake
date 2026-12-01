package ui

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// /park and /quit take their target with or without the `@`, as /resume does:
// `/quit backend` is `/quit @backend`. One aimAt serves both verbs and both
// spellings, so what these hold is that nothing can tell the spellings apart.

// aimVerbs are the commands that take a target, each with the usage it says for
// a target it cannot read.
var aimVerbs = []struct{ verb, usage string }{
	{parkVerb, parkUsage},
	{quitVerb, quitUsage},
}

// aimed is what one typed command did: the frames it wrote ("kind session", in
// order), the sentence it said, the confirm it opened, and whether it left the
// draft in the box to be fixed.
type aimed struct {
	frames []string
	said   string
	picker Picker
	kept   bool
}

func typedInto(t *testing.T, a App, draft string) aimed {
	t.Helper()
	a = a.withDraft(draft)
	notice.Reset() // what it says is only what the command said, never what building the room did
	next, cmd, handled := a.slash(draft)
	if !handled {
		t.Fatalf("the router did not take %q", draft)
	}
	out := aimed{picker: next.picker, kept: next.composer().Value() != ""}
	if n, ok := notice.Latest(); ok {
		out.said = n.Text
	}
	if cmd != nil {
		for _, f := range sentFrames(t, next, cmd) {
			out.frames = append(out.frames, f.Kind+" "+f.SessionID)
		}
	}
	return out
}

// aimWant is what `/verb @who` is held to, so the table cannot pass on two
// spellings that both do nothing.
type aimWant struct {
	frames []string
	said   string // a substring of the sentence
	picker bool   // the team quit confirm is open
}

type aimCase struct {
	name string
	room func(*testing.T) App
	who  string
	want map[string]aimWant // by verb; a verb with no entry is held to the match alone
}

func frameFor(verb, id string) string {
	if verb == quitVerb {
		return rpc.FrameStop + " " + id
	}
	return rpc.FramePark + " " + id
}

func aimCases() []aimCase {
	room := func(extra ...rpc.SessionStatus) func(*testing.T) App {
		return func(t *testing.T) App { return backendRoom(t, extra...) }
	}
	restingBackend := func(t *testing.T) App {
		return backendRoom(t).withRoster(
			rpc.SessionStatus{ID: "s1", Name: "sydney", Team: "backend", State: rpc.StateParked},
			rpc.SessionStatus{ID: "s2", Name: "thea", Team: "backend", State: rpc.StateParked},
		)
	}
	blockedThea := func(t *testing.T) App {
		return backendRoom(t).withRoster(rpc.SessionStatus{ID: "s2", Name: "thea", Team: "backend", State: rpc.StateBlocked})
	}
	nobody := map[string]aimWant{parkVerb: {said: noSuchAgent}, quitVerb: {said: noSuchAgent}}
	theManager := map[string]aimWant{quitVerb: {said: quitIsTheManager}}
	drawnManager := func(t *testing.T) App { a, _ := namedManagerRoom(t); return a }
	inSydneysConversation := func(t *testing.T) App {
		fresh(t)
		return dmApp(newRecorder(t), Stream{}, "s1", "sydney").withSize(200, 40).
			applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: backendReport()})
	}
	return []aimCase{
		{"a live agent", room(), "sydney", map[string]aimWant{
			parkVerb: {frames: []string{frameFor(parkVerb, "s1")}},
			quitVerb: {frames: []string{frameFor(quitVerb, "s1")}},
		}},
		{"a live team", room(), "backend", map[string]aimWant{
			parkVerb: {frames: []string{frameFor(parkVerb, "s1"), frameFor(parkVerb, "s2")}},
			quitVerb: {picker: true},
		}},
		{"a live team typed in capitals", room(), "Backend", map[string]aimWant{
			parkVerb: {frames: []string{frameFor(parkVerb, "s1"), frameFor(parkVerb, "s2")}},
			quitVerb: {picker: true},
		}},
		{"a live agent named like a team", room(rpc.SessionStatus{ID: "s6", Name: "backend", State: rpc.StateIdle}), "backend", map[string]aimWant{
			parkVerb: {frames: []string{frameFor(parkVerb, "s6")}},
			quitVerb: {frames: []string{frameFor(quitVerb, "s6")}},
		}},
		{"a parked agent", room(rpc.SessionStatus{ID: "s6", Name: "otto", State: rpc.StateParked}), "otto", map[string]aimWant{
			parkVerb: {said: "is parked already"},
			quitVerb: {said: "is parked, and a stop only reaches"},
		}},
		{"a team with nothing running", restingBackend, "backend", map[string]aimWant{
			parkVerb: {said: "nothing of @backend is running"},
			quitVerb: {said: "nothing of @backend is running"},
		}},
		{"a blocked agent", blockedThea, "thea", map[string]aimWant{
			parkVerb: {said: "blocked"},
			quitVerb: {frames: []string{frameFor(quitVerb, "s2")}},
		}},
		{"a live team over a parked agent of its name", room(rpc.SessionStatus{ID: "s6", Name: "backend", State: rpc.StateParked}), "backend", map[string]aimWant{
			parkVerb: {frames: []string{frameFor(parkVerb, "s1"), frameFor(parkVerb, "s2")}},
			quitVerb: {picker: true},
		}},
		{"the manager", room(), core.ManagerName, theManager},
		{"the manager under the name claude knows it by", drawnManager, harborManager, theManager},
		{"the manager typed as the drawn row", drawnManager, core.ManagerName, theManager},
		{"an agent that has ended", room(rpc.SessionStatus{ID: "s6", Name: "otto", State: rpc.StateEnded}), "otto", nobody},
		{"nobody", room(), "nobody", nobody},
		{"all", room(), core.BroadcastName, nobody},

		// The keys are in a conversation, not the room: the word still names who it names,
		// never the pane's own agent by default.
		{"from a conversation, another agent", inSydneysConversation, "thea", map[string]aimWant{
			parkVerb: {frames: []string{frameFor(parkVerb, "s2")}},
			quitVerb: {frames: []string{frameFor(quitVerb, "s2")}},
		}},
		{"from a conversation, its own agent", inSydneysConversation, "sydney", map[string]aimWant{
			parkVerb: {frames: []string{frameFor(parkVerb, "s1")}},
			quitVerb: {frames: []string{frameFor(quitVerb, "s1")}},
		}},
		{"from a conversation, its team", inSydneysConversation, "backend", map[string]aimWant{
			parkVerb: {frames: []string{frameFor(parkVerb, "s1"), frameFor(parkVerb, "s2")}},
			quitVerb: {picker: true},
		}},
		{"from a conversation, all", inSydneysConversation, core.BroadcastName, nobody},
	}
}

// Every way a target can resolve, for both verbs: the bare spelling does what the
// `@` one does - the same frames in the same order, the same sentence, the same
// confirm, the same fate for the draft.
func TestParkAndQuitTakeTheirTargetWithoutTheAt(t *testing.T) {
	for _, c := range aimCases() {
		for _, av := range aimVerbs {
			t.Run(c.name+" "+av.verb, func(t *testing.T) {
				at := typedInto(t, c.room(t), av.verb+" @"+c.who)
				bare := typedInto(t, c.room(t), av.verb+" "+c.who)

				if !slices.Equal(bare.frames, at.frames) {
					t.Errorf("%s %s wrote %v, but with the @ it wrote %v", av.verb, c.who, bare.frames, at.frames)
				}
				if bare.said != at.said {
					t.Errorf("%s %s said %q, but with the @ it said %q", av.verb, c.who, bare.said, at.said)
				}
				if !reflect.DeepEqual(bare.picker, at.picker) {
					t.Errorf("%s %s opened %+v, but with the @ it opened %+v", av.verb, c.who, bare.picker, at.picker)
				}
				if bare.kept != at.kept {
					t.Errorf("%s %s kept the draft = %v, but with the @ it was %v", av.verb, c.who, bare.kept, at.kept)
				}

				want, held := c.want[av.verb]
				if !held {
					return
				}
				if !slices.Equal(at.frames, want.frames) {
					t.Errorf("%s @%s wrote %v, want %v", av.verb, c.who, at.frames, want.frames)
				}
				if !strings.Contains(at.said, want.said) {
					t.Errorf("%s @%s said %q, want it to hold %q", av.verb, c.who, at.said, want.said)
				}
				if at.picker.Open() != want.picker {
					t.Errorf("%s @%s opened the confirm = %v, want %v", av.verb, c.who, at.picker.Open(), want.picker)
				}
			})
		}
	}
}

// A bare `all` is no more a target than `@all` is: /resume all invites it, and
// nothing may park or stop the fleet on it. The refusal lists who could be named.
func TestNoSpellingOfAllParksOrStopsTheFleet(t *testing.T) {
	for _, av := range aimVerbs {
		for _, who := range []string{"all", "@all", "All", "@ALL"} {
			t.Run(av.verb+" "+who, func(t *testing.T) {
				got := typedInto(t, backendRoom(t), av.verb+" "+who)

				if len(got.frames) != 0 {
					t.Errorf("%s %s wrote %v, want nothing", av.verb, who, got.frames)
				}
				if got.picker.Open() {
					t.Errorf("%s %s opened %+v, want no confirm", av.verb, who, got.picker)
				}
				for _, want := range []string{noSuchAgent, "live:", "@sydney"} {
					if !strings.Contains(got.said, want) {
						t.Errorf("%s %s said %q, want it to hold %q", av.verb, who, got.said, want)
					}
				}
				if !got.kept {
					t.Errorf("%s %s cleared the draft, so the handle cannot be fixed", av.verb, who)
				}
			})
		}
	}
}

// More than one word is still the usage line, as is a lone `@`: an empty handle
// names nobody, and aimAt used to read it as the team called "" - every agent
// with no team.
func TestAnEmptyOrDoubledTargetIsUsageAndWritesNothing(t *testing.T) {
	for _, av := range aimVerbs {
		for _, args := range []string{"@", "sydney thea", "@sydney thea", "sydney @thea", "@sydney @thea"} {
			t.Run(av.verb+" "+args, func(t *testing.T) {
				got := typedInto(t, backendRoom(t), av.verb+" "+args)

				if got.said != av.usage {
					t.Errorf("%s %s said %q, want the usage %q", av.verb, args, got.said, av.usage)
				}
				if len(got.frames) != 0 || got.picker.Open() {
					t.Errorf("%s %s wrote %v and opened %+v, want neither", av.verb, args, got.frames, got.picker)
				}
				if !got.kept {
					t.Errorf("%s %s cleared the draft, so it cannot be fixed", av.verb, args)
				}
			})
		}
	}
}

// The confirm is the guard on a team, and the missing `@` takes none of it: the
// cursor opens on never mind, so ↵ alone stops nobody, and ↓ ↵ stops the members
// once, each as a stop frame.
func TestABareTeamQuitAsksBeforeItStopsAnyone(t *testing.T) {
	opened := func(t *testing.T) App {
		m, _ := backendRoom(t).withDraft(quitVerb + " backend").submit(false)
		a := m.(App)
		p := a.picker
		if !p.Open() || p.Word != quitCommand || p.Team != "backend" {
			t.Fatalf("/quit backend opened %+v, want the quit confirm over the backend team", p)
		}
		if p.Options[p.Cursor] != quitNeverMind {
			t.Fatalf("the confirm opened on %q, want %q", p.Options[p.Cursor], quitNeverMind)
		}
		if !slices.Equal(p.Targets, []string{"s1", "s2"}) {
			t.Fatalf("the confirm targets %v, want sydney and thea and never the manager", p.Targets)
		}
		return a
	}

	t.Run("↵ on never mind", func(t *testing.T) {
		a, cmd := keyed(opened(t), tea.KeyMsg{Type: tea.KeyEnter})
		if cmd != nil {
			t.Errorf("↵ on never mind wrote %+v", sentFrames(t, a, cmd))
		}
		if a.picker.Open() {
			t.Error("↵ on never mind left the confirm up")
		}
	})

	t.Run("↓ ↵", func(t *testing.T) {
		a, _ := keyed(opened(t), tea.KeyMsg{Type: tea.KeyDown})
		a, cmd := keyed(a, tea.KeyMsg{Type: tea.KeyEnter})
		if got := kindIDs(sentFrames(t, a, cmd), rpc.FrameStop); !slices.Equal(got, []string{"s1", "s2"}) {
			t.Errorf("the confirm stopped %v, want sydney and thea (s1 s2)", got)
		}
		for _, id := range []string{"s1", "s2"} {
			if _, asked := a.quitting[id]; !asked {
				t.Errorf("%s's stop was not awaited, so its ending cannot drop the row", id)
			}
		}
	})
}

// No menu for a bare word after /park or /quit: the `@` form keeps its own, and
// a menu that mirrors aimAt's resolution for the bare one is deferred
// (deferred.md, 2026-11-09's "menus offer what the team verbs refuse").
func TestABareNameAfterParkOrQuitOffersNoMenu(t *testing.T) {
	for _, draft := range []string{quitVerb + " ot", parkVerb + " ot", quitVerb + " back", parkVerb + " syd"} {
		// A room of its own per draft: typing into a reused one would pile the drafts up. Parked
		// sessions answer to each partial, so a menu that offered a bare name would show them.
		a := backendRoom(t,
			rpc.SessionStatus{ID: "s6", Name: "otto", Team: "ops", State: rpc.StateParked},
			rpc.SessionStatus{ID: "s7", Name: "sydra", State: rpc.StateParked},
			rpc.SessionStatus{ID: "s8", Name: "bram", Team: "backend", State: rpc.StateParked},
		)
		if offers := a.withDraft(draft).completion.offers; len(offers) != 0 {
			t.Errorf("%q offered %v, want no menu for a bare name", draft, offers)
		}
	}
}
