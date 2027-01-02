// The four ending verbs and the status report, as they appear on the wire.
//
// The verbs are separate kinds for the same reason FrameAllow and FrameDeny
// are: an unrecognized kind does nothing, while one kind with a mode field
// needs a default, and every default here is destructive. A stop that arrived
// as a kill takes an agent down mid-Edit.

package rpc

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// frameKinds is every frame kind this package declares, by constant name.
//
// Hand-written, and TestNoFrameKindIsMissingFromTheDistinctnessMap is what
// keeps it honest: the distinctness check below cannot fail for a kind that is
// not listed here, so without that guard adding a constant whose value
// collided with an existing one would be green. Two tests over one map rather
// than a map per test, so a kind cannot be in one and not the other.
var frameKinds = map[string]string{
	"FrameEvent":              FrameEvent,
	"FrameHistory":            FrameHistory,
	"FrameHistoryReply":       FrameHistoryReply,
	"FrameRoomHistory":        FrameRoomHistory,
	"FrameRoomHistoryReply":   FrameRoomHistoryReply,
	"FrameRewindTargets":      FrameRewindTargets,
	"FrameRewindTargetsReply": FrameRewindTargetsReply,
	"FrameSend":               FrameSend,
	"FrameRecall":             FrameRecall,
	"FrameSpawn":              FrameSpawn,
	"FrameFork":               FrameFork,
	"FrameImport":             FrameImport,
	"FrameResume":             FrameResume,
	"FrameHello":              FrameHello,
	"FrameError":              FrameError,
	"FrameAllow":              FrameAllow,
	"FrameAnswer":             FrameAnswer,
	"FrameDeny":               FrameDeny,
	"FrameInterrupt":          FrameInterrupt,
	"FrameStop":               FrameStop,
	"FramePark":               FramePark,
	"FrameWake":               FrameWake,
	"FrameKill":               FrameKill,
	"FrameQuit":               FrameQuit,
	"FrameParkAll":            FrameParkAll,
	"FrameReopen":             FrameReopen,
	"FrameSetMaxAgents":       FrameSetMaxAgents,
	"FrameNoAPIKey":           FrameNoAPIKey,
	"FrameRenameFleet":        FrameRenameFleet,
	"FrameStatus":             FrameStatus,
	"FrameStatusReply":        FrameStatusReply,
	"FrameStatusPush":         FrameStatusPush,
	"FrameRename":             FrameRename,
	"FrameLabel":              FrameLabel,
	"FrameColor":              FrameColor,
	"FrameMode":               FrameMode,
	"FrameRewind":             FrameRewind,
	"FrameRewindPreview":      FrameRewindPreview,
	"FrameRewindFiles":        FrameRewindFiles,
	"FrameRewindBoth":         FrameRewindBoth,
	"FrameTeam":               FrameTeam,
	"FrameTeamLeave":          FrameTeamLeave,
	"FrameMCPList":            FrameMCPList,
	"FrameMCPReconnect":       FrameMCPReconnect,
	"FrameMCPEnable":          FrameMCPEnable,
	"FrameMCPDisable":         FrameMCPDisable,
	"FrameMCPSignIn":          FrameMCPSignIn,
	"FrameMCPCallback":        FrameMCPCallback,
	"FrameMCPSignOut":         FrameMCPSignOut,
	"FramePeers":              FramePeers,
	"FramePeersReply":         FramePeersReply,
	"FrameSearch":             FrameSearch,
	"FrameSearchReply":        FrameSearchReply,
	"FrameUsage":              FrameUsage,
	"FrameUsageReply":         FrameUsageReply,
	"FrameCommandNotes":       FrameCommandNotes,
	"FrameCommandNotesReply":  FrameCommandNotesReply,
	"FramePRStatus":           FramePRStatus,
	"FramePRStatusStop":       FramePRStatusStop,
	"FramePRStatusReply":      FramePRStatusReply,
	"FrameStopRun":            FrameStopRun,
	"FrameWorkflows":          FrameWorkflows,
	"FrameWorkflowsReply":     FrameWorkflowsReply,
	"FrameWorkflowAgent":      FrameWorkflowAgent,
	"FrameWorkflowAgentReply": FrameWorkflowAgentReply,
	"FrameSubagent":           FrameSubagent,
	"FrameSubagentReply":      FrameSubagentReply,
	"FrameSaveWorkflow":       FrameSaveWorkflow,
	"FrameWorkflowSaved":      FrameWorkflowSaved,
	"FrameCloudHome":          FrameCloudHome,
	"FrameCloudWatch":         FrameCloudWatch,
	"FrameCloudConfig":        FrameCloudConfig,
	"FramePin":                FramePin,
	"FrameUnpin":              FrameUnpin,
}

// The verbs must not collide with each other or with the existing kinds. A
// duplicated constant would silently route one verb to another's handler -
// and the pairs that would hurt are stop/kill, quit/stop, and now
// interrupt/stop, which differ by whether an agent survives.
func TestEveryFrameKindIsDistinct(t *testing.T) {
	kinds := frameKinds
	seen := make(map[string]string, len(kinds))
	for name, kind := range kinds {
		if kind == "" {
			t.Errorf("%s is the empty string, which is what an absent kind decodes to", name)
		}
		if other, dup := seen[kind]; dup {
			t.Errorf("%s and %s are both %q", name, other, kind)
		}
		seen[kind] = name
	}
}

// The distinctness check above reads a hand-written map, so it cannot fail for
// a kind nobody added to it - which makes "add a constant, forget the map" a
// silent way to reintroduce exactly the collision it exists to catch. This
// reads the declarations instead.
//
// It is the guard that stops that test from being one more of the shape this
// project keeps finding: a check whose subject can walk out from under it.
func TestNoFrameKindIsMissingFromTheDistinctnessMap(t *testing.T) {
	declared := frameKindConstants(t, packageFiles(t)...)
	if len(declared) < len(frameKinds) {
		t.Fatalf("found %d Frame* constants across the package, but the map holds %d: the scan is broken and this test is asserting nothing", len(declared), len(frameKinds))
	}
	for name, value := range declared {
		got, ok := frameKinds[name]
		if !ok {
			t.Errorf("%s = %q is declared but is in no distinctness map: a kind nobody listed cannot collide with anything, which is how a duplicate ships", name, value)
			continue
		}
		if got != value {
			t.Errorf("the map has %s = %q, the declaration says %q", name, got, value)
		}
	}
}

// packageFiles is every non-test file of this package, so a file that declares
// a kind cannot walk out from under the scan the way workflow.go once did.
func packageFiles(t *testing.T) []string {
	t.Helper()
	all, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatalf("glob the package: %v", err)
	}
	return slices.DeleteFunc(all, func(f string) bool { return strings.HasSuffix(f, "_test.go") })
}

// frameKindConstants reads every `Frame… = "…"` constant declared in the named
// files of this package.
func frameKindConstants(t *testing.T, files ...string) map[string]string {
	t.Helper()
	out := map[string]string{}
	fset := token.NewFileSet()
	for _, file := range files {
		f, err := parser.ParseFile(fset, file, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", file, err)
		}
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok || gen.Tok != token.CONST {
				continue
			}
			for _, spec := range gen.Specs {
				name, value, ok := stringConst(spec)
				if ok && strings.HasPrefix(name, "Frame") {
					out[name] = value
				}
			}
		}
	}
	return out
}

// stringConst pulls one `Name = "value"` out of a const spec.
func stringConst(spec ast.Spec) (string, string, bool) {
	vs, ok := spec.(*ast.ValueSpec)
	if !ok || len(vs.Names) != 1 || len(vs.Values) != 1 {
		return "", "", false
	}
	lit, ok := vs.Values[0].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", "", false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", "", false
	}
	return vs.Names[0].Name, value, true
}

// A status reply carries the whole fleet, and every field has to survive the
// round trip: `wake status` exists so a background process the user cannot
// see is still accountable, and a field that silently drops makes it lie.
//
// The first row is filled from the declaration rather than written out here.
// A hand-written row pins the fields whoever wrote it remembered and enforces
// nothing about the next one added - the shape docs/notes/decisions.md names
// first, and this test was an instance of it: three fields (Dir, Tool,
// ToolArg) joined SessionStatus and it went on passing without them. The
// failure it now covers is not hypothetical either, and it is silent in both
// directions: two fields sharing a json name make encoding/json drop *both*,
// with no error anywhere.
func TestStatusReplyRoundTripsThroughTheWire(t *testing.T) {
	filled := filledSessionStatus(t)
	want := Frame{
		Kind: FrameStatusReply,
		Status: &Status{
			Running:       true,
			PID:           4242,
			Socket:        "/tmp/wake/daemon.sock",
			ManagerClaude: "manager-harbor",
			Sessions: []SessionStatus{
				filled,
				{ID: "s2", Name: "alex", State: StateBlocked, RequestIDs: []string{"req-7"}},
				{ID: "s3", State: StateSilent, QuietMS: 600_000},
			},
		},
	}

	var buf bytes.Buffer
	if err := WriteFrame(&buf, want); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}
	got := readOne(t, &buf)

	// Field by field before the whole-frame comparison, so a failure names the
	// field that dropped instead of printing two reports to diff by eye.
	if got.Status == nil || len(got.Status.Sessions) == 0 {
		t.Fatalf("no sessions came back: %+v", got)
	}
	back := reflect.ValueOf(got.Status.Sessions[0])
	sent := reflect.ValueOf(filled)
	for i := range sent.NumField() {
		f := sent.Type().Field(i)
		if !reflect.DeepEqual(back.Field(i).Interface(), sent.Field(i).Interface()) {
			t.Errorf("SessionStatus.%s (json tag %q) did not survive the wire: sent %v, read back %v",
				f.Name, f.Tag.Get("json"), sent.Field(i).Interface(), back.Field(i).Interface())
		}
	}

	if !reflect.DeepEqual(got, want) {
		t.Fatalf("status did not survive the wire:\n got %+v\nwant %+v", got.Status, want.Status)
	}
}

// filledSessionStatus gives every field SessionStatus declares a distinct
// non-zero value, so the round trip above covers the struct as it is rather
// than as somebody once listed it.
//
// A kind it cannot fill is a build failure rather than a skip. Skipping is how
// the check would decay back into a hand-written list: a field of some new type
// would cross the wire with nothing looking at it, and the test would still be
// green and still be named after covering everything.
func filledSessionStatus(t *testing.T) SessionStatus {
	t.Helper()

	var st SessionStatus
	v := reflect.ValueOf(&st).Elem()

	// Scan integrity, sitting just under the twelve fields the struct carries
	// today. Without it a struct gutted to nothing would round-trip perfectly
	// and this would report success over an empty loop.
	const minFields = 9
	if v.NumField() < minFields {
		t.Fatalf("SessionStatus declares %d fields, want at least %d - the scan is broken or the report has shrunk, and either way this test is asserting nothing", v.NumField(), minFields)
	}

	for i := range v.NumField() {
		f := v.Type().Field(i)
		switch v.Field(i).Kind() {
		case reflect.String:
			// Distinct per field, so a pair that swapped places is a failure
			// rather than two equal strings agreeing with each other.
			v.Field(i).SetString("value of " + f.Name)
		case reflect.Int, reflect.Int64:
			v.Field(i).SetInt(int64(i) + 1)
		case reflect.Bool:
			v.Field(i).SetBool(true) // BypassAvailable: a false would cross the wire as an absent key
		case reflect.Slice:
			// []string (RequestIDs, Commands) and []PR (PRs). Distinct per field for
			// the same reason the string case is, so a mis-wired field is a failure.
			switch v.Field(i).Type().Elem() {
			case reflect.TypeOf(""):
				v.Field(i).Set(reflect.ValueOf([]string{"value of " + f.Name}))
			case reflect.TypeOf(PR{}):
				v.Field(i).Set(reflect.ValueOf([]PR{{Repo: "value of " + f.Name, Num: i + 1, Own: true}}))
			default:
				t.Fatalf("SessionStatus.%s is a slice of %s and this filler only knows []string and []PR: teach it that element type", f.Name, v.Field(i).Type().Elem())
			}
		case reflect.Pointer:
			// *GoalStatus and *LoopStatus, the report's two pointer fields. Filled
			// explicitly so the pointer and the struct behind it both cross the
			// wire; an unknown pointer type is a fatal rather than a skip, the
			// filler's own rule.
			switch v.Field(i).Type() {
			case reflect.TypeOf((*GoalStatus)(nil)):
				v.Field(i).Set(reflect.ValueOf(&GoalStatus{Condition: "value of " + f.Name, Active: true}))
			case reflect.TypeOf((*LoopStatus)(nil)):
				v.Field(i).Set(reflect.ValueOf(&LoopStatus{Active: true, SelfPaced: true, Cron: "value of " + f.Name, Iter: 4, Quiet: 2, NextFire: 1_700_000_300}))
			case reflect.TypeOf((*CloudStatus)(nil)):
				v.Field(i).Set(reflect.ValueOf(&CloudStatus{ID: "session_value", URL: "value of " + f.Name, Repo: "value of Repo", StateKnown: true, Waiting: true, ReadAt: 1_700_000_000_000, SaveDir: "value of SaveDir", Home: "value of Home"}))
			default:
				t.Fatalf("SessionStatus.%s is a pointer this filler does not know: teach it that type", f.Name)
			}
		default:
			t.Fatalf("SessionStatus.%s is a %s and this filler cannot populate it: teach it that kind, because a field it leaves zero crosses the wire with nothing checking it", f.Name, v.Field(i).Kind())
		}
	}
	return st
}

// An ordinary event frame must not grow a status object. At 15-30 sessions
// every event carries the envelope, and a nil payload has to stay absent
// rather than serialize as null on every frame.
func TestStatusIsAbsentFromAnEventFrame(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteFrame(&buf, Frame{Kind: FrameEvent, SessionID: "s1"}); err != nil {
		t.Fatalf("WriteFrame: %v", err)
	}
	if got := buf.String(); strings.Contains(got, "status") {
		t.Errorf("event frame carries a status key: %s", got)
	}
}

// A session with an active goal carries its condition and active flag across the
// wire; an inactive one omits the key whole, so an ordinary report is not padded
// with a goal object per session.
func TestGoalRoundTripsAndOmitsWhenAbsent(t *testing.T) {
	absent, err := json.Marshal(SessionStatus{ID: "s1", State: StateIdle})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(absent), "goal") {
		t.Errorf("a session with no goal serialized a goal key: %s", absent)
	}

	st := SessionStatus{ID: "s1", State: StateWorking, Goal: &GoalStatus{Condition: "ship the PR", Active: true}}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back SessionStatus
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if back.Goal == nil || back.Goal.Condition != "ship the PR" || !back.Goal.Active {
		t.Errorf("goal did not round-trip: %+v", back.Goal)
	}
}

// Agents rides Commands' own route and reason: a session with none omits the
// key so an ordinary report is not padded with an empty array per session, and
// one that named some has them survive the wire in order.
func TestAgentsRoundTripsAndOmitsWhenAbsent(t *testing.T) {
	absent, err := json.Marshal(SessionStatus{ID: "s1", State: StateIdle})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(absent), "agents") {
		t.Errorf("a session with no agents serialized an agents key: %s", absent)
	}

	st := SessionStatus{ID: "s1", State: StateWorking, Agents: []string{"general-purpose", "Explore"}}
	b, err := json.Marshal(st)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var back SessionStatus
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !reflect.DeepEqual(back.Agents, st.Agents) {
		t.Errorf("agents did not round-trip: got %v, want %v", back.Agents, st.Agents)
	}
}

// readOne decodes exactly one frame and insists the stream held only that.
func readOne(t *testing.T, r *bytes.Buffer) Frame {
	t.Helper()

	frames, errs := ReadFrames(r)
	f, open := <-frames
	if !open {
		t.Fatal("no frame decoded")
	}
	if extra, open := <-frames; open {
		t.Fatalf("a second frame appeared: %+v", extra)
	}
	if err := <-errs; err != nil {
		t.Fatalf("ReadFrames: %v", err)
	}
	return f
}

// The way back names the fleet as it is now: a bare `wake` starts a new fleet,
// and a bare verb reaches the unnamed one. Only a socket set by hand, which names
// no fleet, is reached bare.
func TestAFleetCommandNamesTheFleet(t *testing.T) {
	for _, tc := range []struct {
		fleet string
		words []string
		want  string
	}{
		{fleet: "dev", want: "wake --fleet dev"},
		{fleet: "dev", words: []string{"status"}, want: "wake status --fleet dev"},
		{fleet: "dev", words: []string{"attach", "4f78b3d7"}, want: "wake attach 4f78b3d7 --fleet dev"},
		{fleet: "default", want: "wake --fleet default"},
		{fleet: "", want: "wake"},
		{fleet: "", words: []string{"stop"}, want: "wake stop"},
	} {
		if got := FleetCommand(tc.fleet, tc.words...); got != tc.want {
			t.Errorf("FleetCommand(%q, %q) = %q, want %q", tc.fleet, tc.words, got, tc.want)
		}
	}
}

// A session's teams ride as a list, and the first of them rides again as the
// single `team` a client from before several teams reads: written together by
// SetTeams, read back by TeamList alone.
func TestSetTeamsWritesTheListAndTheFirstAsTheLegacyTeam(t *testing.T) {
	var s SessionStatus
	s.SetTeams([]string{"backend", "frontend"})
	if s.Team != "backend" || !slices.Equal(s.Teams, []string{"backend", "frontend"}) {
		t.Fatalf("SetTeams left Team=%q Teams=%v", s.Team, s.Teams)
	}
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"team":"backend"`) || !strings.Contains(string(raw), `"teams":["backend","frontend"]`) {
		t.Errorf("the wire carries %s, want the first as team and the list as teams", raw)
	}
	var back SessionStatus
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	if got := back.TeamList(); !slices.Equal(got, []string{"backend", "frontend"}) {
		t.Errorf("TeamList after a round trip = %v", got)
	}

	// It copies: a caller that edits its list afterwards does not edit the report.
	given := []string{"a", "b"}
	s.SetTeams(given)
	given[0] = "x"
	if s.Teams[0] != "a" || s.Team != "a" {
		t.Errorf("SetTeams kept the caller's slice: Teams=%v Team=%q", s.Teams, s.Team)
	}

	s.SetTeams(nil)
	if s.Team != "" || s.Teams != nil {
		t.Errorf("SetTeams(nil) left Team=%q Teams=%v, want both clear", s.Team, s.Teams)
	}
	if raw, _ := json.Marshal(s); strings.Contains(string(raw), "team") {
		t.Errorf("a session on no team carries %s, want neither key", raw)
	}
}

// A report from a daemon that predates several teams names one and no list: it
// reads as that one team. And the list wins when both are there, so a stale
// `team` can never put a session on a team it left.
func TestTeamListReadsALegacyTeamAndPrefersTheList(t *testing.T) {
	var old SessionStatus
	if err := json.Unmarshal([]byte(`{"id":"s1","team":"backend"}`), &old); err != nil {
		t.Fatal(err)
	}
	if got := old.TeamList(); !slices.Equal(got, []string{"backend"}) {
		t.Errorf("TeamList of an old report = %v, want [backend]", got)
	}
	both := SessionStatus{Team: "backend", Teams: []string{"frontend"}}
	if got := both.TeamList(); !slices.Equal(got, []string{"frontend"}) {
		t.Errorf("TeamList with both = %v, want the list's [frontend]", got)
	}
	if got := (SessionStatus{}).TeamList(); len(got) != 0 {
		t.Errorf("TeamList of a session on no team = %v", got)
	}
	// The list is a copy: a caller that edits it does not edit the report.
	src := SessionStatus{Teams: []string{"a", "b"}}
	edited := src.TeamList()
	edited[0] = "x"
	if src.Teams[0] != "a" {
		t.Errorf("editing TeamList's result edited the report: %v", src.Teams)
	}
}

// The pull requests ride a key of their own: the list of numbers this replaced was `prs`, and a build that read
// one shape as the other would fail to decode the whole report, where a build that does not know the key draws
// no PRs. An old daemon's report decodes with none and no error; a new one's key is not the old one.
func TestAReportKeepsItsPullRequestsUnderTheirOwnKey(t *testing.T) {
	var fresh SessionStatus
	if err := json.Unmarshal([]byte(`{"id":"s1","pull_requests":[{"repo":"acme/widgets","num":7,"own":true},{"repo":"acme/wake-landing","num":16}]}`), &fresh); err != nil {
		t.Fatalf("a report with PRs did not decode: %v", err)
	}
	if want := []PR{{Repo: "acme/widgets", Num: 7, Own: true}, {Repo: "acme/wake-landing", Num: 16}}; !reflect.DeepEqual(fresh.PRs, want) {
		t.Errorf("PRs = %v, want %v", fresh.PRs, want)
	}

	var old SessionStatus
	if err := json.Unmarshal([]byte(`{"id":"s1","prs":[29,30]}`), &old); err != nil {
		t.Fatalf("an older daemon's report did not decode: %v", err)
	}
	if old.PRs != nil {
		t.Errorf("an older daemon's numbers were read as PRs: %v", old.PRs)
	}

	out, err := json.Marshal(SessionStatus{ID: "s1", PRs: []PR{{Repo: "acme/widgets", Num: 7, Own: true}}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(out), `"pull_requests":[{"repo":"acme/widgets","num":7,"own":true}]`) || strings.Contains(string(out), `"prs"`) {
		t.Errorf("the report is written as %s", out)
	}
}
