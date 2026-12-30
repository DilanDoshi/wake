package core

import (
	"reflect"
	"strings"
	"testing"
)

func TestAStartIsOneCloudFlagWithTheMessageAndANameInAutoMode(t *testing.T) {
	got := cloudStartArgv(CloudStartConfig{Message: "do the thing", Name: "nora"})
	want := []string{"--cloud", "do the thing", "--name", "nora", "--permission-mode", "auto"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("cloudStartArgv = %q, want %q", got, want)
	}
	got = cloudStartArgv(CloudStartConfig{Message: "m", Name: "n", Environment: "env_01", Model: "sonnet"})
	if !strings.HasSuffix(strings.Join(got, " "), "--environment env_01 --model sonnet") {
		t.Fatalf("an environment and a model are named last: %q", got)
	}
}

func TestAMessageToACloudSessionFollowsTheEndOfOptions(t *testing.T) {
	got := cloudSendArgv("session_01A", "--force it")
	if got[len(got)-2] != "--" || got[len(got)-1] != "--force it" {
		t.Fatalf("a message opening with a dash is no option: %q", got)
	}
}

func TestTheHelperRunsInSafeModeWithNoToolsAndNothingKept(t *testing.T) {
	joined := " " + strings.Join(cloudHelperArgv(), " ") + " "
	for _, want := range []string{" --safe-mode ", " --no-session-persistence ", " --tools  ", " --name " + CloudHelperName + " "} {
		if !strings.Contains(joined, want) {
			t.Errorf("the helper's argv lacks %q: %s", want, joined)
		}
	}
}

func TestACloudCommandNeverCarriesAnEnvironmentCredential(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
	for _, kv := range cloudEnv() {
		if strings.HasPrefix(kv, "ANTHROPIC_API_KEY=") {
			t.Fatal("a cloud session is the claude.ai login's: the key must not ride along")
		}
	}
}
