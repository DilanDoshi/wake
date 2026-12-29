package ui

import (
	"errors"
	"strings"
	"testing"
)

// found is a lookPath that has exactly these programs.
func found(names ...string) func(string) (string, error) {
	return func(name string) (string, error) {
		for _, n := range names {
			if n == name {
				return "/usr/bin/" + name, nil
			}
		}
		return "", errors.New("not found")
	}
}

func TestTheOpenerIsTheMachinesOwn(t *testing.T) {
	const url = "https://github.com/acme/widgets/pull/412"
	for _, c := range []struct {
		name, goos string
		have       []string
		want       string
	}{
		{"macOS", "darwin", []string{"open"}, "/usr/bin/open"},
		{"a Linux desktop", "linux", []string{"xdg-open", "wslview"}, "/usr/bin/xdg-open"},
		{"WSL2 with only its own opener", "linux", []string{"wslview"}, "/usr/bin/wslview"},
	} {
		argv, err := browserArgv(c.goos, url, found(c.have...))
		if err != nil || len(argv) != 2 || argv[0] != c.want || argv[1] != url {
			t.Errorf("%s: %v, %v, want %s %s", c.name, argv, err, c.want, url)
		}
	}
}

func TestWithNoOpenerItSaysWhichOnesItLookedFor(t *testing.T) {
	_, err := browserArgv("linux", "https://github.com/acme/widgets/pull/1", found())
	if err == nil || !strings.Contains(err.Error(), "xdg-open") || !strings.Contains(err.Error(), "wslview") {
		t.Errorf("error %v does not name the openers it tried", err)
	}
	if _, err := browserArgv("windows", "https://github.com/acme/widgets/pull/1", found("open", "xdg-open")); err == nil {
		t.Error("an unsupported system found an opener")
	}
}

// An opener reads a leading dash as its own flag and a file: address as a file: only a github.com address, the one
// thing Wake records, is handed over.
func TestOnlyAGitHubAddressIsHandedToTheOpener(t *testing.T) {
	for _, url := range []string{"", "-a /bin/sh", "--help", "file:///etc/passwd", "http://github.com/acme/widgets/pull/1", "github.com/acme/widgets/pull/1", " https://github.com/x",
		"https://evil.example/", "https://github.com.evil.example/x", "https://notgithub.com/x"} {
		if argv, err := browserArgv("darwin", url, found("open")); err == nil {
			t.Errorf("%q was handed to the opener as %v", url, argv)
		}
	}
}

// A sign-in address is any web address: the airlock already refused anything else, and this is the second fence, since
// an opener reads a leading dash as its own flag and a file: address as a file. The opener is the same machine's own.
func TestASignInOpenerTakesAWebAddressAndNothingElse(t *testing.T) {
	for _, url := range []string{"http://127.0.0.1:18931/authorize?x=1", "https://auth.example.com/o/authorize?a=1&b=2"} {
		argv, err := signInArgv("darwin", url, found("open"))
		if err != nil || len(argv) != 2 || argv[0] != "/usr/bin/open" || argv[1] != url {
			t.Errorf("%q: %v, %v, want it handed to open as it is", url, argv, err)
		}
	}
	for _, url := range []string{"", "-a /bin/sh", "--help", "file:///etc/passwd", "javascript:alert(1)", "ftp://host/x", "127.0.0.1:18931/authorize", " http://127.0.0.1/x", "HTTP://127.0.0.1/x"} {
		if argv, err := signInArgv("darwin", url, found("open")); err == nil {
			t.Errorf("%q was handed to the opener as %v", url, argv)
		}
	}
	if _, err := signInArgv("linux", "https://auth.example.com/x", found()); err == nil || !strings.Contains(err.Error(), "xdg-open") {
		t.Errorf("with no opener the error is %v, want the openers it looked for", err)
	}
}
