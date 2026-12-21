//go:build unix

package core

import "testing"

// Through the supervisor, as every agent the daemon starts is: what the target
// claude finds in its environment, not what a helper computed. With the switch
// on neither credential reaches it; with it off both do, as they always have.
func TestTheSupervisedAgentFindsNoEnvironmentCredentialsWhenAskedAndBothWhenNot(t *testing.T) {
	t.Setenv(EnvAPIKey, "not-a-key")
	t.Setenv(EnvAuthToken, "not-a-token")

	for _, tc := range []struct {
		name  string
		strip bool
		want  bool
	}{{"asked", true, false}, {"not asked", false, true}} {
		_, _, got := startRecordedAgentLauncherWith(t, func(c *Config) { c.NoEnvCredentials = tc.strip })
		if got.APIKeyPresent != tc.want || got.AuthTokenPresent != tc.want {
			t.Errorf("%s: the target found key %v and token %v, want both %v", tc.name, got.APIKeyPresent, got.AuthTokenPresent, tc.want)
		}
	}
}
