package ui

// `@who /cmd` for a Wake target-command (roomTargetCommands) is `/cmd @who` for any
// who - a parked or ended agent, a word nobody answers to, `@all` - so it is done or
// refused as the typed form is. core.Resolve hands a mention nothing live answers to
// to the manager as the draft's own words, and `@all` to every agent as `/park`: Wake's
// command sent as text, which no claude reads and a manager might act on.

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// submittedFrames submits one draft in main chat and returns the frames it wrote.
func submittedFrames(t *testing.T, a App, draft string) []rpc.Frame {
	t.Helper()
	m, cmd := a.withDraft(draft).submit(false)
	if cmd == nil {
		return nil
	}
	return sentFrames(t, m.(App), cmd)
}

// brief is each frame as kind→session "text", for a failure line.
func brief(frames []rpc.Frame) string {
	var parts []string
	for _, f := range frames {
		parts = append(parts, fmt.Sprintf("%s→%s %q", f.Kind, f.SessionID, f.Text))
	}
	return strings.Join(parts, "; ")
}

func sendsOf(frames []rpc.Frame) []rpc.Frame {
	return slices.DeleteFunc(slices.Clone(frames), func(f rpc.Frame) bool { return f.Kind != rpc.FrameSend })
}

// targetRoom is pauseRoom with sydney parked and delta ended.
func targetRoom(t *testing.T) App {
	t.Helper()
	return pauseRoom(t).withRoster(
		rpc.SessionStatus{ID: "s1", Name: "sydney", Team: "backend", State: rpc.StateParked},
		rpc.SessionStatus{ID: "s3", Name: "delta", Team: "frontend", State: rpc.StateEnded},
	)
}

func TestAMentionedTargetCommandIsNeverSentAsTextToAnyoneNobodyLiveAnswersTo(t *testing.T) {
	words := slices.Sorted(maps.Keys(roomTargetCommands))
	for _, word := range words {
		for _, who := range []string{"sydney", "delta", "nobody", "all", core.NoTeamName} {
			notice.Reset()
			draft := agentPrefix + who + " " + SlashPrefix + word
			frames := submittedFrames(t, targetRoom(t), draft)
			if got := sendsOf(frames); len(got) != 0 {
				t.Errorf("%q sent %s: a Wake command went to claude as text", draft, brief(got))
			}
			if who == "sydney" {
				continue // a parked agent may be named, woken, asked about or have a menu drawn
			}
			if len(frames) != 0 {
				t.Errorf("%q wrote %s, want a refusal and no frame", draft, brief(frames))
			}
			if _, said := notice.Latest(); !said {
				t.Errorf("%q wrote nothing and said nothing", draft)
			}
		}
	}
}

// The manager is the service, and `@manager /status` is a message to it as every
// `@manager /cmd` is; pause is the one ruling that takes it (TestPauseReachesTheManagerByEitherForm).
func TestAMentionedTargetCommandAtTheManagerStaysAMessage(t *testing.T) {
	for _, draft := range []string{"@manager /status", "@manager /park", "@manager /fork"} {
		got := sendsOf(submittedFrames(t, targetRoom(t), draft))
		if len(got) != 1 || got[0].SessionID != "s5" || !strings.Contains(got[0].Text, "/") {
			t.Errorf("%q wrote %s, want one message to the manager (s5)", draft, brief(got))
		}
	}
}

// A file or a quoted session name is no agent's name: the words after it are the
// operator's, and the manager relays them.
func TestAMentionedPathOrQuotedNameIsStillAMessage(t *testing.T) {
	for _, draft := range []string{`@src/main.go /fork the repo`, `@"release notes" /park`} {
		got := sendsOf(submittedFrames(t, targetRoom(t), draft))
		if len(got) != 1 || got[0].SessionID != "s5" {
			t.Errorf("%q wrote %s, want one message to the manager (s5)", draft, brief(got))
		}
	}
}

// The fold is for who nobody live answers to: a live agent and a live team keep their own paths.
func TestAMentionedTargetCommandAtALiveAgentOrTeamKeepsItsOwnPath(t *testing.T) {
	if got := submittedFrames(t, targetRoom(t), "@rhea /park"); brief(got) != `park→s6 ""` {
		t.Errorf("@rhea /park wrote %s, want rhea (s6) parked", brief(got))
	}
	if got := kindIDs(submittedFrames(t, targetRoom(t), "@backend /park"), rpc.FramePark); !slices.Equal(got, []string{"s6", "s2"}) {
		t.Errorf("@backend /park parked %v, want rhea and thea (s6 s2): the members that can be, in name order", got)
	}
	notice.Reset()
	if got := submittedFrames(t, targetRoom(t), "@backend /color green"); len(got) != 0 {
		t.Errorf("@backend /color green wrote %s, want it refused: a team takes no /color", brief(got))
	}
	// The team refusal that names the per-agent form (send.go), not the unknown-name one the fold would give.
	if note, _ := notice.Latest(); note.String() != fmt.Sprintf(teamCommandRefused, "color", "backend") {
		t.Errorf("@backend /color green said %q, want %q", note.String(), fmt.Sprintf(teamCommandRefused, "color", "backend"))
	}
}
