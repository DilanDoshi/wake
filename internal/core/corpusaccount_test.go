package core

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

// credentialSources is the closed set of words a recorded source may be: where a
// login came from is a variable Wake knows by name, or none. It is closed on
// purpose. A shape test ("looks like a name") passes any all-letters secret, so a
// word nobody listed fails instead and somebody decides: a new source claude
// names is added here deliberately, and anything else is a key to be deleted.
var credentialSources = append(slices.Clone(EnvCredentials), CredentialNone, "CLAUDE_CODE_OAUTH_TOKEN")

// unknownSource is a recorded source's word when it is none of credentialSources.
func unknownSource(raw json.RawMessage) (string, bool) {
	var word string
	if json.Unmarshal(raw, &word) != nil {
		return string(raw), true
	}
	return word, !slices.Contains(credentialSources, word)
}

// An initialize reply from a signed-in session names the person, their
// organization and plan under `account`. A recording is made into a sterile HOME or
// scrubbed (scripts/scrub-fixtures.py's REPLY_ACCOUNT_KEEP); either way what
// is committed says only how the session authenticated.
func TestNoRecordedInitializeReplyNamesAnAccount(t *testing.T) {
	allowed := map[string]bool{"tokenSource": true, "apiKeySource": true, "apiProvider": true}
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
				if word, unknown := unknownSource(value); (key == "tokenSource" || key == "apiKeySource") && unknown {
					t.Errorf("%s:%d: the reply's %s is %q, which is none of %q: if claude names a new source add it to "+
						"credentialSources; if that is a credential, delete the recording", path, n+1, key, word, credentialSources)
				}
			}
		}
	}
	if replies == 0 {
		t.Fatal("no initialize reply names an account: this test proves nothing")
	}
}

// The same word on every init frame, in the corpus and in the findings notes that
// paste frames: init's apiKeySource is read by core and drawn by nothing, so
// nothing else would notice a key recorded there.
func TestNoRecordedInitNamesAKeyInItsKeySource(t *testing.T) {
	checked := 0
	for _, path := range corpusFiles(t) {
		body, err := os.ReadFile(path)
		if err != nil || !utf8.Valid(body) {
			continue
		}
		for n, line := range strings.Split(string(body), "\n") {
			var f struct {
				Subtype string          `json:"subtype"`
				Source  json.RawMessage `json:"apiKeySource"`
			}
			if json.Unmarshal([]byte(line), &f) != nil || f.Subtype != "init" || f.Source == nil {
				continue
			}
			checked++
			if word, unknown := unknownSource(f.Source); unknown {
				t.Errorf("%s:%d: an init's apiKeySource is %q, which is none of %q: if claude names a new source add it to "+
					"credentialSources; if that is a credential, delete the recording", path, n+1, word, credentialSources)
			}
		}
	}
	if checked == 0 {
		t.Fatal("no init frame was checked: either the corpus lost them or the walk missed them")
	}
}

// A credential is one of these shapes whatever frame it is recorded in. The prefix
// alone is not a finding: the findings notes name it in prose, so what is looked for
// is the prefix followed by what a key is made of.
var anthropicKeyShape = regexp.MustCompile(`sk-ant-[A-Za-z0-9_-]{16,}`)

func TestNoCorpusFileCarriesAnAnthropicKey(t *testing.T) {
	for _, path := range corpusFiles(t) {
		body, err := os.ReadFile(path)
		if err != nil || !utf8.Valid(body) {
			continue
		}
		if at := anthropicKeyShape.FindIndex(body); at != nil {
			line := 1 + strings.Count(string(body[:at[0]]), "\n")
			t.Errorf("%s:%d carries something shaped like an Anthropic API key: delete it, and rotate the key if it was real", path, line)
		}
	}
}
