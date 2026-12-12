package ui

// A machine whose claude is not signed in still gets the room - a warning blocks
// nothing - with the one thing to do pinned under the timed notices (the owner's
// 2026-12-12 pick): the manager would answer every message "Not logged in", and
// before this nothing said so until somebody typed. The pin is lifted on proof of
// a sign-in and never by a clock or a poll:
//
//   - /login reporting signed in (authapp.go);
//   - any agent's turn the API accepted, the proof that clears a 401 pin
//     (apiAnswered);
//   - Claude's config file changing to name an account, which a login anywhere
//     rewrites - the daemon's own wait on that file (kqueue or inotify), held here
//     only while the pin stands, and claude asked before it is believed.
//
// The check is `/login`'s: `claude auth status --json` through the same bounded
// shell, decoded by core.DecodeAuthStatus. Anything it cannot read - claude not
// found, one too old to know `auth`, a timeout - pins nothing.

import (
	"os"
	"sync"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
)

// SignInWatch waits on Claude's config file for the room: it signals each time
// the file may have changed, until stop. cmd/wake gives it the daemon's watch, as
// the update check is cmd/wake's; nil (a test, or no watch on this platform) is
// no changes, and the pin is then lifted by the other two proofs alone.
type SignInWatch func() (changes <-chan struct{}, stop func())

// signInPin is the pinned row. 76 cells: it fits whole in an 80-column window's
// 78, the notice prefix's two included, so no cut can leave a shorter command.
const signInPin = "Claude Code is not signed in. Run " + authLoginCmd + " in a terminal, or /login"

// signInState is the room's side: how to watch the config file, whether the pin
// stands, and the end of the waiter holding that watch.
type signInState struct {
	watch SignInWatch
	out   bool
	end   *signInEnd
}

// signInEnd is how the pin tells its waiter to let the watch go. A pointer, since
// an App is copied by value and one pin has one waiter; finish is idempotent.
type signInEnd struct {
	done chan struct{}
	once sync.Once
}

func newSignInEnd() *signInEnd { return &signInEnd{done: make(chan struct{})} }

func (e *signInEnd) finish() { e.once.Do(func() { close(e.done) }) }

// signInCheckedMsg is the startup check's answer: claude's own text.
type signInCheckedMsg struct{ Text string }

// signInProvedMsg is the waiter's proof: the config names an account and claude
// agrees it is signed in.
type signInProvedMsg struct{}

// WithSignInWatch gives the room its watch and turns the startup check on; nil
// never checks.
func (a App) WithSignInWatch(w SignInWatch) App { a.signIn.watch = w; return a }

// checkSignIn is the startup check as a Cmd, run once from Init: off the draw
// goroutine, bounded like any bang.
func (a App) checkSignIn() tea.Cmd {
	if a.signIn.watch == nil {
		return nil
	}
	return func() tea.Msg {
		return signInCheckedMsg{Text: askAuthStatus("")}
	}
}

// signInChecked folds the check: a parsed loggedIn:false pins the warning and
// starts the waiter; signed in lifts a pin; an answer that is not claude's says
// nothing either way.
func (a App) signInChecked(m signInCheckedMsg) (App, tea.Cmd) {
	st, ok := core.DecodeAuthStatus(m.Text)
	switch {
	case !ok:
		return a, nil
	case st.LoggedIn:
		return a.signInProved(), nil
	}
	a.signIn.out, a.signIn.end = true, newSignInEnd()
	return a, awaitSignIn(a.signIn.watch, a.signIn.end)
}

// signInProved lifts the pin and ends its waiter. Every proof comes here.
func (a App) signInProved() App {
	if !a.signIn.out {
		return a
	}
	if a.signIn.end != nil {
		a.signIn.end.finish()
	}
	a.signIn.out, a.signIn.end = false, nil
	return a
}

// awaitSignIn holds the watch for as long as the pin stands. A change is a login
// only if the file now names an account - claude's own rewrites are not, and
// reading the file costs no process - and then claude is asked, so a stale
// account in the file is not believed. It ends on its proof, or when end says
// another proof came first; either way the watch is let go here.
func awaitSignIn(watch SignInWatch, end *signInEnd) tea.Cmd {
	return func() tea.Msg {
		changes, stop := watch()
		defer stop()
		for {
			select {
			case <-end.done:
				return nil
			case <-changes:
				if configNamesAnAccount() && signedInNow() {
					return signInProvedMsg{}
				}
			}
		}
	}
}

// configNamesAnAccount is whether Claude's config file now holds a signed-in
// account. A file that is missing, unreadable or half written is no.
func configNamesAnAccount() bool {
	path, err := core.ConfigFile()
	if err != nil {
		return false
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return false
	}
	_, ok := core.DecodeAccount(raw)
	return ok
}

// signedInNow asks claude, as the startup check does.
func signedInNow() bool {
	st, ok := core.DecodeAuthStatus(askAuthStatus(""))
	return ok && st.LoggedIn
}
