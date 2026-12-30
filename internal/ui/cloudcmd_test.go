package ui

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// openedApp swaps the browser for a recorder.
func openedApp(t *testing.T) *[]string {
	t.Helper()
	var opened []string
	prev := appOpen
	appOpen = func(url string) error { opened = append(opened, url); return nil }
	t.Cleanup(func() { appOpen = prev })
	return &opened
}

func TestAppOpensTheCloudAgentsAddressAndNothingElse(t *testing.T) {
	for _, draft := range []string{appVerb + " @nora", "@nora " + appVerb, appVerb} {
		opened := openedApp(t)
		a := cloudRoom(t) // the roster cursor is on nora, which is what bare /app means in main chat
		m, cmd := a.withDraft(draft).submit(false)
		if cmd != nil {
			cmd()
		}
		_ = m
		if len(*opened) != 1 || (*opened)[0] != "https://claude.ai/code/session_01Nora" {
			t.Errorf("%q opened %v, want nora's address once", draft, *opened)
		}
		if frames := framesOf(t, m.(App), nil); len(frames) != 0 {
			t.Errorf("%q wrote %s: opening an address touches no agent", draft, brief(frames))
		}
	}
}

func TestAppRefusesALocalAgentAndATeamWithASentence(t *testing.T) {
	for draft, want := range map[string]string{
		appVerb + " @sydney":  "@sydney is a local agent",
		appVerb + " @backend": "no live agent",
		"@backend " + appVerb: appVerb,
	} {
		opened := openedApp(t)
		a := cloudRoom(t)
		_, cmd := a.withDraft(draft).submit(false)
		if cmd != nil {
			cmd()
		}
		if len(*opened) != 0 {
			t.Errorf("%q opened %v", draft, *opened)
		}
		if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, want) {
			t.Errorf("%q said %q, want %q in it", draft, n.Text, want)
		}
	}
}

// An address that is not a Claude app one is never handed to the opener.
func TestTheAppOpenerTakesOnlyAClaudeAppAddress(t *testing.T) {
	look := func(string) (string, error) { return "/usr/bin/open", nil }
	for _, bad := range []string{"", "file:///etc/passwd", "-a Calculator", "https://example.com/code/session_01Ab", "http://claude.ai/code/session_01Ab", "session_01Ab"} {
		if argv, err := cloudArgv("darwin", bad, look); err == nil {
			t.Errorf("%q is opened as %v", bad, argv)
		}
	}
	if argv, err := cloudArgv("darwin", "https://claude.ai/code/session_01Ab?from=cli&m=0", look); err != nil || len(argv) != 2 {
		t.Errorf("a session address is refused: %v %v", argv, err)
	}
}

func TestHomeAsksTheDaemonToBringACloudAgentHome(t *testing.T) {
	a := cloudRoom(t)
	frames := submittedFrames(t, a, homeVerb+" @nora")
	if len(frames) != 1 || frames[0].Kind != rpc.FrameCloudHome || frames[0].SessionID != "c1" {
		t.Fatalf("/home @nora wrote %s", brief(frames))
	}
	noticeIs(t, "@nora", "keeps running")
	frames = submittedFrames(t, cloudRoom(t), "@nora "+homeVerb)
	if len(frames) != 1 || frames[0].Kind != rpc.FrameCloudHome {
		t.Errorf("@nora /home wrote %s", brief(frames))
	}
}

func TestHomeRefusesALocalAgentWithASentence(t *testing.T) {
	a := cloudRoom(t)
	if frames := submittedFrames(t, a, homeVerb+" @sydney"); len(frames) != 0 {
		t.Fatalf("wrote %s", brief(frames))
	}
	noticeIs(t, "@sydney is a local agent", "cloud agent")
}

func TestCloudBareShowsTheSettingsTheReportCarries(t *testing.T) {
	a := cloudRoom(t).applyFrame(rpc.Frame{Kind: rpc.FrameStatusPush, Status: &rpc.Status{Running: true, CloudSettings: &rpc.CloudSettings{
		Instructions: "/tmp/harbor/default.md", Teams: map[string]string{"backend": "/tmp/harbor/backend.md"}, SaveDir: "/tmp/harbor/saved",
	}}})
	if frames := submittedFrames(t, a, cloudVerb); len(frames) != 0 {
		t.Fatalf("a bare /cloud wrote %s", brief(frames))
	}
	noticeIs(t, "/tmp/harbor/default.md", "backend", "/tmp/harbor/backend.md", "/tmp/harbor/saved")

	notice.Reset()
	submittedFrames(t, cloudRoom(t), cloudVerb)
	noticeIs(t, "no instructions", "not saved")
}

func TestCloudSettingsSendTheConfigFrame(t *testing.T) {
	for draft, want := range map[string]rpc.CloudFrame{
		cloudVerb + " instructions /tmp/harbor/a.md":                  {Setting: rpc.CloudSettingInstructions, Value: "/tmp/harbor/a.md"},
		cloudVerb + " instructions /tmp/harbor/a.md --team backend":   {Setting: rpc.CloudSettingInstructions, Value: "/tmp/harbor/a.md", Team: "backend"},
		cloudVerb + " instructions none":                              {Setting: rpc.CloudSettingInstructions},
		cloudVerb + " instructions NONE --team backend":               {Setting: rpc.CloudSettingInstructions, Team: "backend"},
		cloudVerb + " save /tmp/harbor/saved":                         {Setting: rpc.CloudSettingSaveDir, Value: "/tmp/harbor/saved"},
		cloudVerb + " save off":                                       {Setting: rpc.CloudSettingSaveDir},
		cloudVerb + " instructions /tmp/harbor/my notes.md":           {Setting: rpc.CloudSettingInstructions, Value: "/tmp/harbor/my notes.md"},
		cloudVerb + " instructions /tmp/harbor/my notes.md --team qa": {Setting: rpc.CloudSettingInstructions, Value: "/tmp/harbor/my notes.md", Team: "qa"},
	} {
		frames := submittedFrames(t, cloudRoom(t), draft)
		if len(frames) != 1 || frames[0].Kind != rpc.FrameCloudConfig || frames[0].Cloud == nil || *frames[0].Cloud != want {
			t.Errorf("%q wrote %s, want a config frame carrying %+v", draft, brief(frames), want)
		}
	}
}

func TestCloudSettingsRefuseABadShapeBeforeASocketIsDialled(t *testing.T) {
	for draft, want := range map[string]string{
		cloudVerb + " instructions relative/a.md":                  "absolute",
		cloudVerb + " instructions":                                "needs",
		cloudVerb + " instructions /tmp/a.md --team":               "--team needs",
		cloudVerb + " instructions /tmp/a.md --team Bad!Team":      "team",
		cloudVerb + " instructions /tmp/a.md --team backend extra": "--team",
		cloudVerb + " save":                                        "needs",
		cloudVerb + " save relative":                               "absolute",
		cloudVerb + " save /" + strings.Repeat("a", 5000):          "at most",
		cloudVerb + " mystery":                                     "instructions",
		cloudVerb + " instructions /tmp/a.md --team none":          "team",
	} {
		frames := submittedFrames(t, cloudRoom(t), draft)
		if len(frames) != 0 {
			t.Errorf("%q wrote %s", draft, brief(frames))
			continue
		}
		if n, ok := notice.Latest(); !ok || !strings.Contains(n.Text, want) {
			t.Errorf("%q said %q, want %q in it", draft, n.Text, want)
		}
	}
}

func TestACloudPathHoldsNoControlCharacter(t *testing.T) {
	if _, err := ValidCloudPath("the save directory", "/tmp/a\x07b"); err == nil || !strings.Contains(err.Error(), "control") {
		t.Errorf("a path with a bell is %v", err)
	}
}

// What the opener gets is rebuilt from the session's id, not the report's string as written.
func TestAppOpensTheCanonicalAddressNotTheReportsString(t *testing.T) {
	if id, ok := core.CloudIDFromLink(cloudAppAddress + "session_01AbCd"); !ok || id != "session_01AbCd" {
		t.Fatalf("cloudAppAddress is not the address core reads: %q %v", id, ok)
	}
	opened := openedApp(t)
	a := cloudRoom(t).withRoster(rpc.SessionStatus{ID: "c1", Name: "nora", Team: "backend", State: rpc.StateWorking, Dir: "/tmp/harbor",
		Cloud: &rpc.CloudStatus{ID: "session_01Nora", URL: "https://claude.ai/code/session_01Nora?from=cli&m=0", StateKnown: true}})
	_, cmd := a.withDraft(appVerb + " @nora").submit(false)
	if cmd != nil {
		cmd()
	}
	if len(*opened) != 1 || (*opened)[0] != "https://claude.ai/code/session_01Nora" {
		t.Errorf("opened %v, want the canonical address without the query", *opened)
	}
}
