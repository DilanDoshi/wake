package termsetup

import (
	"path/filepath"
	"strings"
)

// A read-only look at a config Wake does not rewrite for clicks: two Ghostty
// settings can refuse every click or only Wake's request for Shift-click, and
// neither is Wake's line to edit, so the audit says which and what to do.

// ClickWarnings is what e's own config says that would keep a click from
// Wake, or nil: for a terminal with no audit, or a clean or missing config. It
// reads the environment's HOME and config home, and never writes.
func ClickWarnings(e Emulator, env map[string]string) ([]string, error) {
	info := InfoFor(e)
	if info.clickAudit == nil {
		return nil, nil
	}
	return info.clickAudit(env)
}

// ghosttyClickAudit reads the files Ghostty loads, in its order - config.ghostty
// then config under XDG, then under macOS's Application Support, a later file
// overriding an earlier one (ghostty.org/docs/config) - as one text, so the last
// assignment wins across them. A file that is not there is skipped on any
// system. It reads these files only, not one they include with `config-file`.
func ghosttyClickAudit(env map[string]string) ([]string, error) {
	xdg := filepath.Join(ConfigHome(env), "ghostty")
	appSupport := filepath.Join(env["HOME"], "Library", "Application Support", "com.mitchellh.ghostty")
	var all []byte
	for _, dir := range []string{xdg, appSupport} {
		for _, name := range []string{"config.ghostty", "config"} {
			content, err := readIfExists(filepath.Join(dir, name))
			if err != nil {
				return nil, err
			}
			all = append(append(all, content...), '\n')
		}
	}
	return ghosttyClickWarnings(all), nil
}

// ghosttyClickWarnings reads Ghostty's `key = value` lines, the last assignment
// to a key winning as Ghostty does. A boolean is false as 0, f, F or false, as
// its parser reads it; a bare key is true and an empty value is the default.
func ghosttyClickWarnings(content []byte) []string {
	last := map[string]string{}
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, _ := strings.Cut(line, "=")
		last[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"`)
	}
	var out []string
	switch last["mouse-reporting"] {
	case "false", "f", "F", "0":
		out = append(out, "Ghostty's config has `mouse-reporting = "+last["mouse-reporting"]+"`, so no click reaches any program, "+
			"Wake included. Remove the line, or set it to `true`.")
	}
	if last["mouse-shift-capture"] == "never" {
		out = append(out, "Ghostty's config has `mouse-shift-capture = never`, which refuses Wake's request to receive Shift-click. "+
			"Remove the line, or set it to `false`.")
	}
	return out
}
