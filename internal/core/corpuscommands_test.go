package core

// What an initialize reply's commands may carry in the corpus, and the proof that the
// guard goes red on every way an operator's words could get past it.
//
// A reply's commands entry carries a description, a hint and aliases beside its name,
// and an operator's own skill writes those itself. Core decodes the name and the two
// texts the `/` menu draws, description and menuDescription, so those are kept - but
// never as claude wrote them: scripts/scrub-fixtures.py's scrub_command replaces each
// with its own sentence for that command, and every other key is stripped. The guard
// compares each text to that exact sentence, so a prefix an operator's words happen to
// share with it, or the sentence for another command, fails.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"
)

const (
	madeUpDescription = "Made-up description for /%s: the scrubber wrote this where the command's own " +
		"words were, and it runs long enough to wrap onto a second row in a narrow pane."
	madeUpMenuLine = "Made-up menu line for /%s"
)

// replyCommandProblems is what is wrong with the commands entries of an initialize
// reply on one corpus line: a key core does not decode, a text that is not the
// scrubber's sentence for that entry's own command (empty, not a string, spelled with
// look-alike characters, or somebody's words), a name that is not command-shaped, or a
// key said twice - which a map decode would read as the later value alone.
func replyCommandProblems(line string) []string {
	var problems []string
	for _, raw := range replyCommandEntries(line) {
		if key := repeatedKey(raw); key != "" {
			problems = append(problems, fmt.Sprintf("a command says %q twice, so one value hides the other", key))
			continue
		}
		var entry map[string]json.RawMessage
		var name string
		if json.Unmarshal(raw, &entry) != nil || json.Unmarshal(entry["name"], &name) != nil || !commandShaped.MatchString(name) {
			problems = append(problems, "a command that is not an object with a command-shaped name")
			continue
		}
		want := map[string]string{
			"description":     fmt.Sprintf(madeUpDescription, name),
			"menuDescription": fmt.Sprintf(madeUpMenuLine, name),
		}
		for key, value := range entry {
			var text string
			switch expected, decoded := want[key], key == "description" || key == "menuDescription"; {
			case key == "name":
			case !decoded:
				problems = append(problems, fmt.Sprintf("/%s carries %q, which core does not decode", name, key))
			case json.Unmarshal(value, &text) != nil || text != expected:
				problems = append(problems, fmt.Sprintf("/%s keeps %s words that are not the scrubber's", name, key))
			}
		}
	}
	return problems
}

// repeatedKey is the first key an object says twice, and "" for none or for anything
// that is not an object.
func repeatedKey(raw json.RawMessage) string {
	dec := json.NewDecoder(bytes.NewReader(raw))
	if open, err := dec.Token(); err != nil || open != json.Delim('{') {
		return ""
	}
	seen := map[string]bool{}
	for dec.More() {
		token, err := dec.Token()
		key, isKey := token.(string)
		if err != nil || !isKey {
			return ""
		}
		if seen[key] {
			return key
		}
		seen[key] = true
		var skipped json.RawMessage
		if dec.Decode(&skipped) != nil {
			return ""
		}
	}
	return ""
}

// replyProblemsIn is every problem of every reply command in the files, as "path:line
// problem", and how many commands it looked at.
func replyProblemsIn(paths []string) (found []string, checked int) {
	for _, path := range paths {
		body, err := os.ReadFile(path)
		if err != nil || !utf8.Valid(body) {
			continue
		}
		shown := path
		if rel, err := filepath.Rel(repoRoot, path); err == nil {
			shown = rel
		}
		for i, line := range strings.Split(string(body), "\n") {
			checked += len(replyCommandEntries(line))
			for _, problem := range replyCommandProblems(line) {
				found = append(found, fmt.Sprintf("%s:%d is an initialize reply and %s", shown, i+1, problem))
			}
		}
	}
	return found, checked
}

func TestAReplyCommandCarriesOnlyWhatIsDecodedAndMadeUp(t *testing.T) {
	found, checked := replyProblemsIn(corpusFiles(t))
	for _, problem := range found {
		t.Errorf("%s. Run scripts/scrub-fixtures.py", problem)
	}
	if checked == 0 {
		t.Fatal("no reply command was checked: the corpus lost its initialize reply or the walk missed it")
	}
}

// The walk over the corpus only proves the corpus is clean today. This plants a file with
// a bad line, one at a time, outside the repository, and wants the same walk to find it.
func TestTheCorpusWalkFindsAPlantedReplyCommand(t *testing.T) {
	dir := t.TempDir()
	clean := filepath.Join(dir, "clean.jsonl")
	dirty := filepath.Join(dir, "dirty.jsonl")
	binary := filepath.Join(dir, "binary.jsonl")
	line := func(entry string) string {
		return `{"type":"control_response","response":{"subtype":"success","request_id":"r1","response":{"commands":[` + entry + `]}}}`
	}
	writes := map[string]string{
		clean:  line(`{"name":"alpha"}`) + "\n",
		dirty:  line(`{"name":"alpha"}`) + "\n" + line(`{"name":"alpha","description":"Deploy billing"}`) + "\n",
		binary: "\xff\xfe" + line(`{"name":"alpha","description":"Deploy billing"}`),
	}
	for path, text := range writes {
		if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	found, checked := replyProblemsIn([]string{clean, dirty, binary})
	if len(found) != 1 || !strings.Contains(found[0], "dirty.jsonl:2 ") || checked != 3 {
		t.Errorf("the walk found %v over %d commands, want exactly dirty.jsonl:2 over three (a file that is not UTF-8 is skipped)", found, checked)
	}
}

func TestTheCommandGuardFailsAnythingTheScrubberDidNotWrite(t *testing.T) {
	reply := func(entry string) string {
		return `{"type":"control_response","response":{"subtype":"success","request_id":"r1","response":{"commands":[` + entry + `]}}}`
	}
	good := fmt.Sprintf(`{"name":"alpha","description":%q,"menuDescription":%q}`,
		fmt.Sprintf(madeUpDescription, "alpha"), fmt.Sprintf(madeUpMenuLine, "alpha"))
	for name, line := range map[string]string{
		"the scrubber's own entry": reply(good),
		"a name alone":             reply(`{"name":"alpha"}`),
		"claude's internal name":   reply(`{"name":"__remote-workflow"}`),
		"a line that is no reply":  `{"type":"assistant"}`,
	} {
		if got := replyCommandProblems(line); len(got) != 0 {
			t.Fatalf("%s is refused: %v", name, got)
		}
	}
	for name, entry := range map[string]string{
		"a real-looking description":                 `{"name":"alpha","description":"Deploy the billing service to production"}`,
		"a real-looking menu line":                   `{"name":"alpha","menuDescription":"Deploy billing"}`,
		"the prefix with the operator's words after": `{"name":"alpha","description":"Made-up of the billing deploy steps and the staging token"}`,
		"the scrubber's menu line for another name":  `{"name":"alpha","menuDescription":"Made-up menu line for /bravo"}`,
		"the right words in the wrong key":           `{"name":"alpha","description":"Made-up menu line for /alpha"}`,
		"an extra key, the hint":                     `{"name":"alpha","argumentHint":"<ticket>"}`,
		"an extra key, the ending":                   `{"name":"alpha","descriptionEnding":" (user)"}`,
		"an extra key, aliases":                      `{"name":"alpha","aliases":["a"]}`,
		"a key spelled in another case":              `{"name":"alpha","Description":"Made-up menu line for /alpha"}`,
		"a key spelled in snake case":                `{"name":"alpha","menu_description":"Made-up menu line for /alpha"}`,
		"an empty text":                              `{"name":"alpha","description":""}`,
		"a null text":                                `{"name":"alpha","description":null}`,
		"a text that is not a string":                `{"name":"alpha","description":{"nested":"Made-up menu line for /alpha"}}`,
		"a list for a text":                          `{"name":"alpha","menuDescription":["Made-up menu line for /alpha"]}`,
		"a look-alike hyphen in the prefix":          "{\"name\":\"alpha\",\"menuDescription\":\"Made\u2011up menu line for /alpha\"}",
		"a trailing operator sentence":               `{"name":"alpha","menuDescription":"Made-up menu line for /alpha. Also deploys billing."}`,
		"a name that is not a string":                `{"name":7,"description":"Made-up menu line for /7"}`,
		"a nameless entry":                           `{"description":"Made-up menu line for /"}`,
		"a name with a space, an operator's skill":   `{"name":"My Private Skill"}`,
		"a name in capitals":                         `{"name":"BillingDeploy","menuDescription":"Made-up menu line for /BillingDeploy"}`,
		"a name with a path in it":                   `{"name":"plugin:billing/secret"}`,
		"a name in unicode":                          "{\"name\":\"d\u00e9ploie\"}",
		"a key said twice, the name":                 `{"name":"acme-private","name":"alpha"}`,
		"a key said twice, a text":                   `{"name":"alpha","menuDescription":"Deploy billing","menuDescription":"Made-up menu line for /alpha"}`,
		"an entry that is not an object":             `"acme-private"`,
	} {
		t.Run(name, func(t *testing.T) {
			if got := replyCommandProblems(reply(entry)); len(got) == 0 {
				t.Errorf("the guard let %s through:\n%s", name, entry)
			}
		})
	}
}

// A command name has to be on the allowlist whatever the frame, and an operator's own
// skill is command-shaped however it begins: `_acme-skill` is not an elision.
func TestTheAllowlistGuardFailsAnOperatorsCommandWhateverItsShape(t *testing.T) {
	allow := slashAllowlist(t)
	reply := func(name string) string {
		return `{"type":"control_response","response":{"subtype":"success","request_id":"r1","response":{"commands":[{"name":"` + name + `"}]}}}`
	}
	init := func(name string) string {
		return `{"type":"system","subtype":"init","slash_commands":["` + name + `"]}`
	}
	for _, name := range []string{"acme-billing-deploy", "_acme-underscore-skill", "__acme-double"} {
		for kind, line := range map[string]string{"a reply": reply(name), "an init": init(name)} {
			if _, unlisted := commandsAgainst(line, allow); len(unlisted) != 1 || unlisted[0] != name {
				t.Errorf("%s naming %q: unlisted = %v, want it", kind, name, unlisted)
			}
		}
	}
	for _, name := range []string{"__remote-workflow", "compact"} {
		if _, unlisted := commandsAgainst(reply(name), allow); len(unlisted) != 0 {
			t.Errorf("claude's own %q is refused: %v", name, unlisted)
		}
	}
	if checked, unlisted := commandsAgainst(init("...ELIDED (133 entries)..."), allow); checked != 0 || len(unlisted) != 0 {
		t.Errorf("an elision in a pasted frame was held to the list: %d checked, %v", checked, unlisted)
	}
}

// The scrubber's COMMAND and this guard's commandShaped are one pattern: the scrubber
// placeholders what the guard would hold to the list, and nothing between them.
func TestTheScrubberAndThisGuardAgreeOnWhatACommandNameLooksLike(t *testing.T) {
	body := readSource(t, filepath.Join(repoRoot, "scripts", "scrub-fixtures.py"))
	m := regexp.MustCompile(`(?m)^COMMAND = re\.compile\(r"([^"]+)"\)`).FindSubmatch(body)
	if m == nil {
		t.Fatal("read no COMMAND out of the scrubber: the literal moved and this check is passing over nothing")
	}
	if got := string(m[1]); got != commandShaped.String() {
		t.Errorf("scrub-fixtures.py's COMMAND is %q and commandShaped is %q; one was edited without the other", got, commandShaped.String())
	}
}
