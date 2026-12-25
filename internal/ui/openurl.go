package ui

// The one place Wake asks the machine to open an address: `o` in /prs. There was none before (Wake hands the
// terminal over for a sign-in, but never opens a page itself), so this is it, and it is deliberately small.

import (
	"errors"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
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

// browserArgv is the command that opens url, from the first of the goos's openers lookPath finds.
func browserArgv(goos, url string, lookPath func(string) (string, error)) ([]string, error) {
	// Only a GitHub address, which is all Wake records: an opener reads a leading dash as its own flag and a file:
	// address as a file.
	if !strings.HasPrefix(url, "https://github.com/") {
		return nil, fmt.Errorf("not a github.com address: %q", url)
	}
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

// openInBrowser starts the opener and does not wait for the browser: the opener returns once the page is handed
// over, and is reaped in the background.
func openInBrowser(url string) error {
	argv, err := browserArgv(runtime.GOOS, url, exec.LookPath)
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
