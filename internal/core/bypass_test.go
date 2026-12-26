// Bypass permissions: the one mode a session can reach only if its process was
// started allowing it. These hold the three halves of that in core: the argv
// word, the words the airlock reads back, and the floor that no other word for
// it is ever spelled.
//
// Fixtures, recorded 2026-12-22 against claude 2.1.354 in a scratch HOME ($0,
// no model turn): mode-bypass-allowed.jsonl (a process started with the allow
// flag, moved into bypass, out and back in) and mode-bypass-refused.jsonl (the
// same request to a process started without it).

package core

import (
	"bufio"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const (
	allowBypassFlag    = "--allow-dangerously-skip-permissions"
	dangerousFlagStem  = "dangerously-skip-permissions"
	bypassAllowedFixed = "../../testdata/stream/mode-bypass-allowed.jsonl"
	bypassRefusedFixed = "../../testdata/stream/mode-bypass-refused.jsonl"
)

func argvOf(t *testing.T, cfg Config) []string {
	t.Helper()
	args, err := NewSession(cfg).buildArgs()
	if err != nil {
		t.Fatalf("buildArgs(%+v): %v", cfg, err)
	}
	return args
}

// The opt-in is one flag, and it only makes bypass reachable: the session
// still starts in the mode it was given (auto), never in bypass.
func TestAllowBypassMakesBypassReachableAndStartsNowhereNew(t *testing.T) {
	args := argvOf(t, Config{SessionID: "uuid-1", PermissionMode: PermissionModeAuto, AllowBypass: true})
	if n := countWord(args, allowBypassFlag); n != 1 {
		t.Fatalf("argv carries %s %d times, want once: %v", allowBypassFlag, n, args)
	}
	i := slices.Index(args, "--permission-mode")
	if i < 0 || i+1 >= len(args) || args[i+1] != PermissionModeAuto {
		t.Errorf("the opted-in session does not start in auto: %v", args)
	}
}

func TestNoOptInMeansNoAllowFlag(t *testing.T) {
	args := argvOf(t, Config{SessionID: "uuid-1", PermissionMode: PermissionModeAuto})
	if slices.Contains(args, allowBypassFlag) {
		t.Errorf("a session that did not opt in carries %s: %v", allowBypassFlag, args)
	}
}

// Whatever a Config says about the opt-in, the argv never carries claude's
// start-in-bypass flag, or any other spelling of it. (Whether a Config may name
// bypass as its start mode is the daemon's launch door: it is a value this layer
// passes through, like a model.)
func TestNoConfigBuildsAnArgvWithTheFlagThatStartsInBypass(t *testing.T) {
	for _, opt := range []bool{false, true} {
		for _, mode := range []string{"", PermissionModeAuto, PermissionModePlan, PermissionModeDefault, PermissionModeAcceptEdits, PermissionModeDontAsk} {
			args := argvOf(t, Config{SessionID: "uuid-1", PermissionMode: mode, AllowBypass: opt})
			for _, a := range args {
				if strings.Contains(a, dangerousFlagStem) && a != allowBypassFlag {
					t.Errorf("optIn=%v mode=%q: argv word %q starts a session in bypass", opt, mode, a)
				}
			}
		}
	}
}

// The flag has one home, argv.go, and only as the allow form; and nothing in
// the tree names the environment switch that would allow bypass everywhere.
func TestTheBypassFlagsAreSpelledOnlyInArgvAndOnlyAsTheAllowForm(t *testing.T) {
	found := 0
	for _, rel := range nonTestGoFiles(t) {
		for _, lit := range stringsIn(t, filepath.Join(repoRoot, rel)) {
			if lit.fromTag {
				continue
			}
			if strings.Contains(strings.ToUpper(lit.text), "EVEN_MORE_DANGEROUSLY") {
				t.Errorf("%s:%d names the environment switch that allows bypass for every session; Wake never sets it", rel, lit.line)
			}
			if !strings.Contains(lit.text, dangerousFlagStem) {
				continue
			}
			if rel != argvFile || lit.text != allowBypassFlag {
				t.Errorf("%s:%d spells %q; only %s spells %q, and only as the opt-in form", rel, lit.line, lit.text, argvFile, allowBypassFlag)
				continue
			}
			found++
		}
	}
	if found != 1 {
		t.Fatalf("found %d spellings of %s in %s, want exactly one: the scan is broken, or the flag moved", found, allowBypassFlag, argvFile)
	}
}

func TestBypassIsAModeWordAndEncodesAsASetModeRequest(t *testing.T) {
	if PermissionModeBypass != "bypassPermissions" {
		t.Fatalf("PermissionModeBypass = %q, want the receipt's own spelling", PermissionModeBypass)
	}
	got, err := EncodeSetMode("req-1", PermissionModeBypass)
	if err != nil {
		t.Fatalf("EncodeSetMode: %v", err)
	}
	want := `{"type":"control_request","request_id":"req-1","request":{"subtype":"set_permission_mode","mode":"bypassPermissions"}}` + "\n"
	if string(got) != want {
		t.Errorf("got %s, want %s", got, want)
	}
}

func decodeFixtureFile(t *testing.T, path string) []Event {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}
	defer func() { _ = f.Close() }()
	var out []Event
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, initialLineBytes), maxLineBytes)
	for sc.Scan() {
		evs, err := DecodeLine(sc.Bytes())
		if err != nil {
			t.Fatalf("decode %s: %v", path, err)
		}
		out = append(out, evs...)
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}
	return out
}

// An accepted bypass shows up the three ways claude reports a mode: the
// receipt, the status frame after it, and the next turn's init.
func TestAnAcceptedBypassIsReadFromTheReceiptTheStatusAndTheInit(t *testing.T) {
	receipts, statuses, inits := []string{}, []string{}, []string{}
	for _, ev := range decodeFixtureFile(t, bypassAllowedFixed) {
		switch {
		case ev.Kind == KindControlReceipt && ev.Text == "success":
			receipts = append(receipts, ev.PermissionMode)
		case ev.Kind == KindSystem && ev.Text == "status":
			statuses = append(statuses, ev.PermissionMode)
		case ev.Kind == KindSystem && ev.Text == "init":
			inits = append(inits, ev.PermissionMode)
		}
	}
	wantReceipts := []string{PermissionModeBypass, PermissionModePlan, PermissionModeBypass, PermissionModeAuto, PermissionModeDefault}
	if !slices.Equal(receipts, wantReceipts) {
		t.Errorf("receipts name %v, want %v", receipts, wantReceipts)
	}
	if len(statuses) < 3 || statuses[0] != PermissionModeBypass {
		t.Errorf("status frames name %v, want the first to be bypass", statuses)
	}
	if !slices.Equal(inits, []string{PermissionModeBypass}) {
		t.Errorf("init frames name %v, want one, in bypass", inits)
	}
}

// A process started without the allow flag refuses bypass, and the refusal
// carries claude's own code beside its words, so a reader can tell this refusal
// from any other without matching English.
func TestARefusedBypassCarriesClaudesOwnCodeAndWords(t *testing.T) {
	evs := decodeFixtureFile(t, bypassRefusedFixed)
	if len(evs) != 1 || evs[0].Kind != KindControlReceipt {
		t.Fatalf("got %+v, want one KindControlReceipt", evs)
	}
	ev := evs[0]
	if ev.Text != "error" || ev.PermissionMode != "" {
		t.Errorf("text=%q mode=%q, want a refusal that moved nothing", ev.Text, ev.PermissionMode)
	}
	if ev.Control == nil || ev.Control.Error == "" {
		t.Fatalf("the refusal's words were dropped: %+v", ev.Control)
	}
	if ev.Control.RefusalCode != "bypass_not_launched" {
		t.Errorf("RefusalCode = %q, want claude's own bypass_not_launched", ev.Control.RefusalCode)
	}
}

func countWord(args []string, word string) int {
	n := 0
	for _, a := range args {
		if a == word {
			n++
		}
	}
	return n
}

// An opt-in changes the argv by exactly its own flag: the identity block - the
// two of three shapes that fail silently - is the same built either way, over
// every combination of the identity fields. This is what lets the argv path
// test the opt-in at all (argvSwitches).
func TestAnOptInNeverChangesTheIdentityBlock(t *testing.T) {
	cells := 0
	for _, from := range identityDomain() {
		for _, res := range identityDomain() {
			for _, id := range identityDomain() {
				cfg := Config{ForkFrom: from.spelling, ResumeFrom: res.spelling, SessionID: id.spelling, PermissionMode: PermissionModeAuto}
				without, errWithout := NewSession(cfg).buildArgs()
				cfg.AllowBypass = true
				with, errWith := NewSession(cfg).buildArgs()
				if (errWithout == nil) != (errWith == nil) {
					t.Fatalf("the opt-in changes whether %+v builds an argv at all: %v vs %v", cfg, errWithout, errWith)
				}
				if errWith != nil {
					continue
				}
				cells++
				var stripped []string
				for _, a := range with {
					if a != allowBypassFlag {
						stripped = append(stripped, a)
					}
				}
				if !slices.Equal(stripped, without) {
					t.Fatalf("the opt-in changes more than its own flag for %+v:\n without: %v\n with:    %v", cfg, without, with)
				}
			}
		}
	}
	if cells == 0 {
		t.Fatal("no identity combination built an argv, so this proved nothing")
	}
}
