package ui

// Where Wake asks the machine to open an address, and the only place it does: `o` in /prs (a GitHub
// pull request), the /mcp sign-in page (the address an MCP server's own sign-in lives at) and /app (a
// cloud agent's session in the Claude app). All share the opener and differ in the fence an address
// passes first.

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
)

// browserCommands are the programs that open an address on each system, in the order tried: macOS's own, then on
// Linux the desktop's opener and, under WSL2, the one that hands the address to Windows.
func browserCommands(goos string) []string {
	switch goos {
	case "darwin":
		return []string{"open"}
	case "linux":
		return []string{"xdg-open", "wslview"}
	}
	return nil
}

// openerArgv is the command that opens url, from the first of the goos's openers lookPath finds.
func openerArgv(goos, url string, lookPath func(string) (string, error)) ([]string, error) {
	for _, name := range browserCommands(goos) {
		if path, err := lookPath(name); err == nil {
			return []string{path, url}, nil
		}
	}
	if len(browserCommands(goos)) == 0 {
		return nil, errors.New("this system has no known way to open a browser")
	}
	return nil, fmt.Errorf("none of %s is installed", strings.Join(browserCommands(goos), ", "))
}

// browserArgv is openerArgv for a pull request: only a GitHub address, which is all Wake records. An
// opener reads a leading dash as its own flag and a file: address as a file.
func browserArgv(goos, url string, lookPath func(string) (string, error)) ([]string, error) {
	if !strings.HasPrefix(url, "https://github.com/") {
		return nil, fmt.Errorf("not a github.com address: %q", url)
	}
	return openerArgv(goos, url, lookPath)
}

// signInArgv is openerArgv for a sign-in address: any web address. The airlock already refused one that is
// not (core's webAddress), and this is the second fence, since a leading dash is a flag to the opener.
func signInArgv(goos, url string, lookPath func(string) (string, error)) ([]string, error) {
	if !strings.HasPrefix(url, "https://") && !strings.HasPrefix(url, "http://") {
		return nil, fmt.Errorf("not a web address: %q", url)
	}
	return openerArgv(goos, url, lookPath)
}

// cloudArgv is openerArgv for a cloud session's address: only the one core reads as a session's
// (https, claude.ai, /code/<id>), never fetched, and never a bare id or a flag-shaped word.
func cloudArgv(goos, url string, lookPath func(string) (string, error)) ([]string, error) {
	if _, ok := core.CloudIDFromLink(url); !ok || !strings.HasPrefix(url, "https://") {
		return nil, fmt.Errorf("not a Claude app address: %q", url)
	}
	return openerArgv(goos, url, lookPath)
}

// openCloudApp opens a cloud session's address.
func openCloudApp(url string) error {
	return startOpener(cloudArgv(runtime.GOOS, url, exec.LookPath))
}

// openInBrowser opens a pull request's address.
func openInBrowser(url string) error {
	return startOpener(browserArgv(runtime.GOOS, url, exec.LookPath))
}

// openSignIn opens a sign-in address.
func openSignIn(url string) error {
	return startOpener(signInArgv(runtime.GOOS, url, exec.LookPath))
}

// startOpener starts the opener and does not wait for the browser: the opener returns once the page is handed
// over, and is reaped in the background.
func startOpener(argv []string, err error) error {
	if err != nil {
		return err
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() { _ = cmd.Wait() }()
	return nil
}
