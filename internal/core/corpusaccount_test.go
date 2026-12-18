package core

import (
	"encoding/json"
	"regexp"
	"testing"
)

// An initialize reply from a signed-in session names the person, their
// organization and plan under `account`. A recording is made into a sterile HOME or
// scrubbed (scripts/scrub-fixtures.py's REPLY_ACCOUNT_KEEP); either way what
// is committed says only how the session authenticated.
func TestNoRecordedInitializeReplyNamesAnAccount(t *testing.T) {
	allowed := map[string]bool{"tokenSource": true, "apiKeySource": true, "apiProvider": true}
	// The two sources say where a credential came from: a variable's name or
	// "none", never its value. A key has hyphens and digits a name does not.
	sourceWord := regexp.MustCompile(`^"[A-Za-z_][A-Za-z_]*"$`)
	replies := 0
	for _, path := range fixtureFiles(t) {
		for n, line := range fixtureLines(t, path) {
			var f struct {
				Type     string `json:"type"`
				Response struct {
					Response struct {
						Account map[string]json.RawMessage `json:"account"`
					} `json:"response"`
				} `json:"response"`
			}
			if json.Unmarshal([]byte(line), &f) != nil || f.Type != "control_response" || f.Response.Response.Account == nil {
				continue
			}
			replies++
			for key, value := range f.Response.Response.Account {
				if !allowed[key] {
					t.Errorf("%s:%d: the reply's account carries %q: run scripts/scrub-fixtures.py", path, n+1, key)
				}
				if (key == "tokenSource" || key == "apiKeySource") && !sourceWord.Match(value) {
					t.Errorf("%s:%d: the reply's %s is not a variable's name or none: run scripts/scrub-fixtures.py", path, n+1, key)
				}
			}
		}
	}
	if replies == 0 {
		t.Fatal("no initialize reply names an account: this test proves nothing")
	}
}
