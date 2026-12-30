package main

// `wake new --cloud`: the shell half of the grammar /new takes (internal/ui/newflags.go).
// The two are held equal by the manual, and every shape is checked here before a
// socket is dialled; the daemon checks them again.

import (
	"reflect"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/rpc"
)

func TestSpawnFlagsStartsACloudAgent(t *testing.T) {
	for _, c := range []struct {
		args []string
		rest []string
		want spawnOpts
	}{
		{[]string{"new", "nora", "--cloud"}, []string{"new", "nora"}, spawnOpts{Cloud: true}},
		{[]string{"new", "--cloud", "nora"}, []string{"new", "nora"}, spawnOpts{Cloud: true}},
		{[]string{"new", "--cloud", "https://claude.ai/code/session_01AbCd"}, []string{"new"},
			spawnOpts{Cloud: true, CloudAttach: "https://claude.ai/code/session_01AbCd"}},
		{[]string{"new", "nora", "--cloud", "session_01AbCd"}, []string{"new", "nora"}, spawnOpts{Cloud: true, CloudAttach: "session_01AbCd"}},
		{strings.Fields("new nora --cloud --repo acme/widgets --env env_01 --instructions /tmp/harbor/in.md --save /tmp/harbor/out --task fix the test"),
			[]string{"new", "nora"}, spawnOpts{Cloud: true, CloudRepo: "acme/widgets", CloudEnv: "env_01",
				CloudInstructions: "/tmp/harbor/in.md", CloudSave: "/tmp/harbor/out", CloudTask: "fix the test"}},
	} {
		rest, opts, err := spawnFlags(c.args)
		if err != nil {
			t.Errorf("%q was refused: %v", c.args, err)
			continue
		}
		if !reflect.DeepEqual(opts, c.want) || !reflect.DeepEqual(rest, c.rest) {
			t.Errorf("%q chose %+v and left %v, want %+v and %v", c.args, opts, rest, c.want, c.rest)
		}
	}
}

// A word after --cloud that is not a session's address stays the name.
func TestSpawnFlagsLeavesAWordThatIsNoAddressAsTheName(t *testing.T) {
	rest, opts, err := spawnFlags([]string{"new", "--cloud", "https://example.com/code/session_01AbCd"})
	if err != nil || len(rest) != 2 || rest[1] != "https://example.com/code/session_01AbCd" || opts.CloudAttach != "" {
		t.Errorf("rest %v attach %q err %v", rest, opts.CloudAttach, err)
	}
}

func TestSpawnFlagsRefusesWhatARemoteSessionCannotHave(t *testing.T) {
	for _, bad := range [][]string{
		{worktreeFlag, "fix"}, {addDirFlag, "/repo/lib"}, {debugFileFlag, "alex"}, {debugFlag, "api", debugFileFlag, "alex"},
		{budgetFlag, "5"}, {fallbackFlag, "sonnet"}, {bypassFlag},
	} {
		for _, args := range [][]string{append([]string{"new", cloudFlag}, bad...), append(append([]string{"new"}, bad...), cloudFlag)} {
			_, _, err := spawnFlags(args)
			if err == nil || !strings.Contains(err.Error(), cloudFlag) || !strings.Contains(err.Error(), bad[0]) {
				t.Errorf("%v: %v, want a sentence naming %s and %s", args, err, cloudFlag, bad[0])
			}
		}
	}
}

func TestSpawnFlagsRefusesACloudWordWithNoCloud(t *testing.T) {
	for _, args := range [][]string{{repoFlag, "acme/widgets"}, {envFlag, "env_01"}, {instructionsFlag, "/tmp/a.md"}, {saveFlag, "/tmp/s"}, {taskFlag, "go"}} {
		if _, _, err := spawnFlags(append([]string{"new"}, args...)); err == nil || !strings.Contains(err.Error(), cloudFlag) {
			t.Errorf("%v: %v, want a sentence saying it needs %s", args, err, cloudFlag)
		}
	}
}

func TestSpawnFlagsRefusesABadCloudShape(t *testing.T) {
	for _, args := range [][]string{
		{repoFlag, "acme"}, {repoFlag, "acme/widgets/x"}, {envFlag, "bad/env"}, {instructionsFlag, "relative.md"},
		{saveFlag, "relative"}, {taskFlag}, {repoFlag},
	} {
		if _, _, err := spawnFlags(append([]string{"new", cloudFlag}, args...)); err == nil {
			t.Errorf("%v was accepted", args)
		}
	}
}

func TestTheManagerNeverStartsOnTheCloud(t *testing.T) {
	_, _, err := spawnFlags([]string{"manager", cloudFlag, taskFlag, "go"})
	if err == nil || !strings.Contains(err.Error(), cloudFlag) || !strings.Contains(err.Error(), taskFlag) {
		t.Errorf("wake manager --cloud --task go: %v, want both flags named", err)
	}
}

// Every cloud word reaches the frame as the cloud half, and a plain spawn carries none.
func TestACloudSpawnCarriesItsWordsAndAPlainOneNone(t *testing.T) {
	frame := frameFromSpawn(t, spawnOpts{Cloud: true, CloudAttach: "session_01AbCd", CloudTask: "go"})
	if frame.Cloud == nil || *frame.Cloud != (rpc.CloudFrame{Attach: "session_01AbCd", Task: "go"}) {
		t.Errorf("the frame carries %+v", frame.Cloud)
	}
	if plain := frameFromSpawn(t, spawnOpts{Effort: "max"}); plain.Cloud != nil {
		t.Errorf("a plain spawn carries cloud words: %+v", plain.Cloud)
	}
}
