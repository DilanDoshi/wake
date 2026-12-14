package ui

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	// loggedInWithPII is a signed-in status carrying the account fields claude
	// also returns. The panel must show none of them - this is a public repo - so
	// the email, org id and org name are here precisely so a test can prove they
	// never reach the screen.
	loggedInWithPII = `{"loggedIn":true,"authMethod":"claude.ai","apiProvider":"firstParty",` +
		`"email":"someone@example.com","orgId":"org-1234","orgName":"Someone's Org","subscriptionType":"max"}`

	// loggedOutJSON is the shape `claude auth status --json` returns when nobody
	// is signed in.
	loggedOutJSON = `{"loggedIn":false,"authMethod":null}`
)

// The signed-in panel says so and shows the auth method, and it shows none of
// the account PII the same status carries, and it does not tell a signed-in user
// to sign in.
func TestTheSignedInPanelNeverShowsAccountPII(t *testing.T) {
	st, ok := core.DecodeAuthStatus(loggedInWithPII)
	panel := authPanel(st, ok, 120)
	if !strings.Contains(panel, authSignedIn) {
		t.Errorf("a signed-in panel does not say so:\n%s", panel)
	}
	for _, secret := range []string{"someone@example.com", "example.com", "org-1234", "Someone's Org"} {
		if strings.Contains(panel, secret) {
			t.Errorf("the panel leaks account PII (%q) onto a public-repo surface:\n%s", secret, panel)
		}
	}
	if strings.Contains(panel, authLoginCmd) {
		t.Errorf("a signed-in panel offers the sign-in command:\n%s", panel)
	}
}

func TestASignedOutPanelSaysHowToSignIn(t *testing.T) {
	st, ok := core.DecodeAuthStatus(loggedOutJSON)
	panel := authPanel(st, ok, 120)
	if !strings.Contains(panel, authSignedOut) {
		t.Errorf("a signed-out panel does not say so:\n%s", panel)
	}
	if !strings.Contains(panel, authLoginCmd) {
		t.Errorf("a signed-out panel does not name the sign-in command:\n%s", panel)
	}
}

func TestAnUnreadablePanelSaysSoAndOffersTheCommand(t *testing.T) {
	panel := authPanel(core.AuthStatus{}, false, 120)
	if !strings.Contains(panel, authUnreadable) {
		t.Errorf("an unreadable status is not admitted:\n%s", panel)
	}
	if !strings.Contains(panel, authLoginCmd) {
		t.Errorf("an unreadable panel offers no way forward:\n%s", panel)
	}
}

// The hint names a command, and both surfaces that draw the panel - the room's
// shaded turn and the conversation's echoed one - wrap it, so the panel must not
// cut it first: cut at the panel's width, "sign in from a terminal: claude auth
// login" read as "claude", a complete command and the wrong one.
func TestANarrowPanelKeepsItsWholeCommand(t *testing.T) {
	const width = 30 // narrower than either hint row
	signedOut, ok := core.DecodeAuthStatus(loggedOutJSON)
	for _, c := range []struct {
		st   core.AuthStatus
		ok   bool
		hint string
	}{
		{signedOut, ok, authSignInHint},
		{core.AuthStatus{}, false, authCheckHint},
	} {
		ev := authEvent("s1", c.st, c.ok, width)
		want := c.hint + authLoginCmd
		for surface, drawn := range map[string]string{
			"room":         youSaid(ev.Text, width),
			"conversation": userBlock(ev, width),
		} {
			if got := strings.Join(strings.Fields(stripANSI(drawn)), " "); !strings.Contains(got, want) {
				t.Errorf("the %s at %d columns does not show %q whole:\n%s", surface, width, want, stripANSI(drawn))
			}
		}
	}
}

// The status is claude's own output, so a value carrying a terminal escape
// cannot drive the terminal - the /mcp panel's BUG-9 rule, one subcommand over.
//
// The threat the JSON path has that /mcp's plain-text one does not: the bounded
// shell contains the raw bytes, but a `\u001b` escape survives that as printable
// text and json then decodes it back into a live ESC. So the fixture carries the
// escape, not a raw byte, and the containment under test is the one after
// unmarshalling.
func TestAStatusCannotDriveTheTerminal(t *testing.T) {
	dir := t.TempDir()
	// A JSON \u001b escape inside the method value - a raw byte would be blanked
	// before the parse and prove nothing about the decode.
	hostile := `{"loggedIn":true,"authMethod":"claude\u001b[2Jai"}`
	if err := os.WriteFile(filepath.Join(dir, "status.json"), []byte(hostile), 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	st, ok := core.DecodeAuthStatus(bangRunWithin(t, bangTestLimit, dir, "cat status.json", bangTimeout, bangWaitDelay))
	if !ok || !strings.Contains(st.Method, "claude") {
		t.Fatalf("the hostile status did not parse, so this asserted nothing: ok=%v method=%q", ok, st.Method)
	}
	panel := authPanel(st, ok, 120)
	if i := strings.IndexFunc(panel, actsOnATerminal); i >= 0 {
		t.Errorf("the panel keeps a character a terminal acts on at %d:\n%q", i, panel)
	}
}
