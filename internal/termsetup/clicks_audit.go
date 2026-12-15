package termsetup

import "strings"

// A read-only look at a config Wake does not rewrite for clicks: two Ghostty
// settings can refuse every click or only Wake's request for Shift-click, and
// neither is Wake's line to edit, so the audit says which and what to do.

// ClickWarnings is what e's own config says that would keep a click from
// Wake, or nil: for a terminal with no audit, an unreadable-as-missing
// config, or a clean one. It never writes.
func ClickWarnings(e Emulator, configHome string) ([]string, error) {
	info := InfoFor(e)
	if info.clickAudit == nil {
		return nil, nil
	}
	content, err := readIfExists(info.ConfigPath(configHome))
	if err != nil {
		return nil, err
	}
	return info.clickAudit(content), nil
}

// ghosttyClickWarnings reads Ghostty's `key = value` lines, the last
// assignment to a key winning as Ghostty does. It reads only this file, not
// one it includes with `config-file`.
func ghosttyClickWarnings(content []byte) []string {
	last := map[string]string{}
	for _, line := range strings.Split(string(content), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		last[strings.TrimSpace(key)] = strings.Trim(strings.TrimSpace(value), `"`)
	}
	var out []string
	if last["mouse-reporting"] == "false" {
		out = append(out, "Ghostty's config has `mouse-reporting = false`, so no click reaches any program, Wake included. "+
			"Remove the line, or set it to `true`.")
	}
	if last["mouse-shift-capture"] == "never" {
		out = append(out, "Ghostty's config has `mouse-shift-capture = never`, which refuses Wake's request to receive Shift-click. "+
			"Remove the line, or set it to `false`.")
	}
	return out
}
