package ui

// `/new --cloud`: starting an agent on Claude's cloud from inside main chat. The
// words are the shell verb's (cmd/wake/spawnflags.go) and the two grammars are held
// equal by the manual; the daemon re-checks every shape this one does.

import (
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestNewCloudStartsACloudAgentUnderTheNameGiven(t *testing.T) {
	for _, draft := range []string{"/new nora --cloud", "/new --cloud nora", "/new --cloud   nora  "} {
		_, f := newFrom(t, channelRoom(t), draft)
		if f.Kind != rpc.FrameSpawn || f.Text != "nora" || f.Cloud == nil || *f.Cloud != (rpc.CloudFrame{}) {
			t.Errorf("%q wrote %+v (cloud %+v), want a cloud spawn named nora with nothing to attach", draft, f, f.Cloud)
		}
	}
	if _, f := newFrom(t, channelRoom(t), "/new nora"); f.Cloud != nil {
		t.Errorf("a plain /new carries cloud words: %+v", f.Cloud)
	}
}

// A word after --cloud that is a session's address attaches it; any other stays a word.
func TestNewCloudTakesAnAddressOnlyWhenTheWordIsOne(t *testing.T) {
	const link = "https://claude.ai/code/session_01AbCdEf23?from=cli&m=0"
	for draft, want := range map[string]struct{ name, attach string }{
		"/new --cloud " + link:              {"", link},
		"/new nora --cloud " + link:         {"nora", link},
		"/new --cloud session_01AbCdEf23":   {"", "session_01AbCdEf23"},
		"/new --cloud https://example.com/": {"https://example.com/", ""},
	} {
		_, f := newFrom(t, channelRoom(t), draft)
		if f.Cloud == nil || f.Cloud.Attach != want.attach || f.Text != want.name {
			t.Errorf("%q wrote name %q and %+v, want name %q and attach %q", draft, f.Text, f.Cloud, want.name, want.attach)
		}
	}
}

func TestNewCloudCarriesItsWordsToTheFrame(t *testing.T) {
	_, f := newFrom(t, channelRoom(t),
		"/new nora --cloud --repo acme/widgets --env env_01Abc --instructions /tmp/harbor/in.md --save /tmp/harbor/out --task fix the  flaky test")
	want := rpc.CloudFrame{Repo: "acme/widgets", Environment: "env_01Abc", Instructions: "/tmp/harbor/in.md", SaveDir: "/tmp/harbor/out", Task: "fix the flaky test"}
	if f.Cloud == nil || *f.Cloud != want {
		t.Errorf("the frame carries %+v, want %+v", f.Cloud, want)
	}
	// The task takes the rest of the line, as `in <dir>` does: a word that looks like a flag is a word of it.
	_, f = newFrom(t, channelRoom(t), "/new nora --cloud --task add a --repo flag")
	if f.Cloud == nil || f.Cloud.Task != "add a --repo flag" || f.Cloud.Repo != "" {
		t.Errorf("a flag inside the task was read as a flag: %+v", f.Cloud)
	}
	// And `in <dir>` still says where, for the repository the session is started on.
	_, f = newFrom(t, channelRoom(t), "/new nora --cloud in /tmp/harbor")
	if f.Dir != "/tmp/harbor" || f.Cloud == nil {
		t.Errorf("/new nora --cloud in /tmp/harbor wrote dir %q cloud %+v", f.Dir, f.Cloud)
	}
}

func TestNewCloudInATeamChatStartsTheAgentOnThatTeam(t *testing.T) {
	_, f := newFrom(t, backendChat(t), "/new nora --cloud")
	if f.Team != "backend" || f.Cloud == nil {
		t.Errorf("wrote team %q cloud %+v, want the chat's team and a cloud spawn", f.Team, f.Cloud)
	}
}

// --cloud cannot be a worktree, a directory beside, a debug log, a budget, a fallback or a bypass: each
// is about a process on this machine, and the refusal names the pair.
func TestNewCloudRefusesWhatARemoteSessionCannotHave(t *testing.T) {
	for flag, args := range map[string]string{
		worktreeFlag:    worktreeFlag + " fix",
		addDirFlag:      addDirFlag + " /tmp/harbor",
		debugFileFlag:   debugFileFlag + " qa",
		budgetNewFlag:   budgetNewFlag + " 5",
		fallbackNewFlag: fallbackNewFlag + " sonnet",
		bypassNewFlag:   bypassNewFlag,
		debugFlag:       debugFlag + " api " + debugFileFlag + " qa",
	} {
		for _, draft := range []string{"/new nora --cloud " + args, "/new nora " + args + " --cloud"} {
			notice.Reset()
			if _, err := parseNew(strings.TrimPrefix(draft, "/new ")); err == nil || !strings.Contains(err.Error(), cloudFlag) || !strings.Contains(err.Error(), flag) {
				t.Errorf("%q: %v, want a sentence naming %s and %s", draft, err, cloudFlag, flag)
			}
		}
	}
}

func TestNewCloudWordsNeedCloud(t *testing.T) {
	for _, arg := range []string{"nora --repo acme/widgets", "nora --env env_01", "nora --instructions /tmp/a.md", "nora --save /tmp/s", "nora --task go"} {
		if _, err := parseNew(arg); err == nil || !strings.Contains(err.Error(), cloudFlag) {
			t.Errorf("%q: %v, want a sentence saying it needs %s", arg, err, cloudFlag)
		}
	}
}

func TestNewCloudRefusesABadShapeBeforeASocketIsDialled(t *testing.T) {
	for arg, want := range map[string]string{
		"--cloud --repo acme":                         "repository",
		"--cloud --repo acme/widgets/extra":           "repository",
		"--cloud --repo":                              "needs a value",
		"--cloud --env bad/env":                       "environment",
		"--cloud --instructions relative/a.md":        "absolute",
		"--cloud --save relative":                     "absolute",
		"--cloud --instructions /tmp/a\x07b":          "control",
		"--cloud --task":                              "needs",
		"--cloud --task " + strings.Repeat("x", 9000): "at most",
		"--cloud --repo acme/widgets --repo b/c":      "twice",
	} {
		if _, err := parseNew(arg); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: %v, want %q in the refusal", arg, err, want)
		}
	}
}

// The help line is derived from the table, so every cloud flag is in it.
func TestTheNewHelpNamesTheCloudFlags(t *testing.T) {
	line := commandHelp[newCommand].what
	for _, flag := range []string{cloudFlag, repoFlag, envFlag, instructionsFlag, saveFlag, taskFlag} {
		if !strings.Contains(line, flag) {
			t.Errorf("the help line for %s never names %s: %q", newVerb, flag, line)
		}
	}
}
