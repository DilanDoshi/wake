// An agent the manager started in a directory the fleet had no agent in, as
// spawn_agent's answer records it and main chat reads it back. Wake's own record,
// not Claude's: it rides in a tool result on the manager's stream and transcript,
// so it is drawn live and restored with the rest of main chat, and no state of
// Wake's holds it.

package core

import (
	"encoding/json"
	"strings"
)

// ManagerStart is that agent: its pool name, when the daemon gave one, and the
// directory it was started in.
type ManagerStart struct {
	Agent string `json:"agent,omitempty"`
	Dir   string `json:"directory"`
}

// managerStartPrefix opens the record. A tool answer's first line is Wake's own
// words on every other tool, so only spawn_agent's can open with this.
const managerStartPrefix = "new directory for this fleet: "

// Record is the first line of spawn_agent's answer. JSON, so a name or a path
// cannot carry a second line.
func (m ManagerStart) Record() string {
	raw, err := json.Marshal(m)
	if err != nil {
		return "" // two strings always marshal
	}
	return managerStartPrefix + string(raw)
}

// ReadManagerStart reads the record off the first line of a tool's result.
func ReadManagerStart(result string) (ManagerStart, bool) {
	line, _, _ := strings.Cut(result, "\n")
	raw, ok := strings.CutPrefix(line, managerStartPrefix)
	if !ok {
		return ManagerStart{}, false
	}
	var m ManagerStart
	if json.Unmarshal([]byte(raw), &m) != nil || m.Dir == "" {
		return ManagerStart{}, false
	}
	return m, true
}
