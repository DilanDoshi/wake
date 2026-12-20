// The text replies of local commands Wake parses - part of the airlock; see
// protocol.go.
//
// A local command answers with no model turn (num_turns 0): its reply is Claude
// Code's rendered English in the result text. That English is a wire format as
// surely as a JSON key, so the three Wake reads - /model, /list-agents and
// /rename - are recognised here and nowhere else.
//
// The airlock is these eight files and nothing else in Wake knows Claude
// Code's stream-json format:
//
//	protocol.go    decoding - one wire line in, core.Events out
//	wire.go        the shapes it decodes into
//	vocabulary.go  Claude's words resolved into Wake's
//	encode.go      the frames Wake writes back
//	localreply.go  the text replies of local commands Wake parses
//	control.go     control requests Wake writes, and their receipts
//	ask.go         an interactive ask's kind and payload, resolved
//	account.go     the signed-in account, and when a usage limit resets
//
// internal/core/airlock_test.go enforces that over the whole tree and reads
// the same list. protocol.go's header carries the full rule.

package core

import (
	"bytes"
	"encoding/json"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

// A bare /model reply names the session's model and reasoning level:
//
//	Current model: Opus 5 (1M context) (effort: xhigh)
//
// It is the one place a session's effort is reported back at all
// (testdata/stream/bare-model.jsonl) - nothing Wake receives unasked carries
// it - so the daemon sends the bare command and reads the level out of this
// line to confirm the effort it asked for. Recognised here because it is
// Claude's rendered output shape, which is exactly what the airlock quarantines.
const modelReplyPrefix = "Current model:"

// effortClause matches the parenthesised level in a /model reply.
var effortClause = regexp.MustCompile(`\(effort:\s*([a-zA-Z]+)\)`)

// IsModelReply reports whether text is a bare /model reply. Used to suppress the
// probe's own frames and to filter its line out of a restored transcript.
func IsModelReply(text string) bool {
	return strings.HasPrefix(strings.TrimSpace(text), modelReplyPrefix)
}

// modelNameQuote wraps the name in a live /model reply, the clause or no
// clause after it (bare-model-effort.jsonl, bare-model-no-effort.jsonl).
const modelNameQuote = "`"

// ModelFromModelReply reads the model's display name out of a /model reply, or
// reports false when the text is not one.
//
// It is the model name Claude Code itself renders ("Opus 5 (1M context)"),
// which is why the status bar prefers it over the init frame's raw id: after a
// runtime /model the id on the wire is a turn stale, and this is read back at
// once by re-probing. The name may carry its own parentheses, so the effort
// clause is removed by pattern rather than by cutting at the first "(".
//
// Beside the prefix, a reply is known by one name in backticks, or in the older
// shape without them (bare-model.jsonl) by a valid effort clause. That is shape
// alone; that the line is Claude's own reply is the caller's to know - the
// daemon reads only a local command's (confirmModelLocked).
func ModelFromModelReply(text string) (string, bool) {
	if !IsModelReply(text) {
		return "", false
	}
	line := strings.TrimSpace(text)
	if i := strings.IndexByte(line, '\n'); i >= 0 {
		line = line[:i]
	}
	line = strings.TrimSpace(strings.TrimPrefix(line, modelReplyPrefix))
	line = strings.TrimSpace(effortClause.ReplaceAllString(line, ""))
	name, opened := strings.CutPrefix(line, modelNameQuote)
	name, closed := strings.CutSuffix(name, modelNameQuote)
	if name = strings.TrimSpace(name); opened && closed && name != "" && !strings.Contains(name, modelNameQuote) {
		return name, true
	}
	if _, effort := EffortFromModelReply(text); effort && !opened && line != "" {
		return line, true
	}
	return "", false
}

// EffortFromModelReply reads the reasoning level out of a /model reply, or
// reports false when there is no clause or the level is not one /effort takes.
func EffortFromModelReply(text string) (string, bool) {
	m := effortClause.FindStringSubmatch(text)
	if m == nil {
		return "", false
	}
	level := strings.ToLower(m[1])
	if !ValidEffortCommand(level) {
		return "", false
	}
	return level, true
}

// A bare /list-agents reply lists every other Claude session on the machine
// (testdata/stream/list-agents-bare.jsonl):
//
//	Other Claude sessions (<n>):
//	  [<state>]  ·  <name>  ·  <cwd>  ·  started <age>
//	  [<state>]  ·  <name>  ·  says it was <old> until <age> ago  ·  <cwd>  ·  started <age>
//
// the second for a session renamed after holding its name a while
// (list-agents-bare-renamed.jsonl), or, with nobody else, one line opening with
// listAgentsNone. Claude's docs name subagent and teammate sections too; a bare
// one-shot has neither, but any `<Title> (<n>):` section is counted and skipped
// as tolerance of CLI drift. It is human text rather than a schema, so any other
// line - a live session's self line included - refuses the reply whole: a wrong
// row is worse than none. A `[state]` row of another shape is only dropped, so
// the next column claude adds costs one session rather than the whole listing.
const (
	listAgentsOthers = "Other Claude sessions"
	listAgentsNone   = "No subagents, teammates or other Claude sessions"
	listAgentsColumn = "  ·  "

	listAgentsFormer = "says it was "
	listAgentsUntil  = " until "
	listAgentsAgo    = " ago"
)

// listAgentsHeader is a section's unindented title and count.
var listAgentsHeader = regexp.MustCompile(`^(\S.*) \(([0-9]+)\):$`)

// PeersFromListAgents reads the other sessions out of a bare /list-agents
// reply, in the order it lists them, and counts the rows it dropped. ok is
// false, with nothing else, for any other line it does not recognise.
func PeersFromListAgents(text string) (peers []Peer, dropped int, ok bool) {
	var lines []string
	for line := range strings.Lines(strings.TrimSpace(text)) {
		lines = append(lines, strings.TrimRightFunc(line, unicode.IsSpace))
	}
	if len(lines) == 0 {
		return nil, 0, false
	}
	if onlyNoPeers(lines) {
		return nil, 0, true
	}
	return peersFromSections(lines)
}

// onlyNoPeers reports whether the body is the no-peers line and nothing else.
func onlyNoPeers(body []string) bool {
	said := 0
	for _, line := range body {
		if line != "" {
			said++
			if !strings.HasPrefix(line, listAgentsNone) {
				return false
			}
		}
	}
	return said == 1
}

// peersFromSections walks the sections of a listing. Each header's count must
// match the indented rows that follow it up to the next blank line or header;
// rows are read only under listAgentsOthers, the rest only counted.
func peersFromSections(lines []string) (peers []Peer, dropped int, ok bool) {
	sections := 0
	for i := 0; i < len(lines); i++ {
		if lines[i] == "" {
			continue
		}
		m := listAgentsHeader.FindStringSubmatch(lines[i])
		rows := indentedRun(lines[i+1:])
		// The count as written, so "02" is a shape this was not shown.
		if m == nil || strconv.Itoa(len(rows)) != m[2] {
			return nil, 0, false
		}
		if m[1] == listAgentsOthers {
			found, skipped, ok := peersFromRows(rows)
			if !ok {
				return nil, 0, false
			}
			peers = append(peers, found...)
			dropped += skipped
		}
		sections++
		i += len(rows)
	}
	return peers, dropped, sections > 0
}

// indentedRun is the run of indented lines that opens lines: a section's rows.
func indentedRun(lines []string) []string {
	n := 0
	for n < len(lines) && strings.TrimLeftFunc(lines[n], unicode.IsSpace) != lines[n] {
		n++
	}
	return lines[:n]
}

// peersFromRows reads a section's rows, dropping and counting one it cannot
// read. A line that does not open with a `[state]` column is no row, so it
// refuses the listing rather than being dropped.
func peersFromRows(rows []string) (peers []Peer, dropped int, ok bool) {
	for _, row := range rows {
		row = strings.TrimSpace(row)
		if !hasState(row) {
			return nil, 0, false
		}
		p, ok := peerFromRow(row)
		if !ok {
			dropped++
			continue
		}
		peers = append(peers, p)
	}
	return peers, dropped, true
}

// hasState reports whether a row opens with a non-empty `[state]` column.
func hasState(row string) bool {
	head, _, _ := strings.Cut(row, listAgentsColumn)
	state, opened := strings.CutPrefix(head, "[")
	state, closed := strings.CutSuffix(state, "]")
	return opened && closed && state != ""
}

// peerFromRow reads one `[state]  ·  name  ·  cwd  ·  started age` row, or the
// renamed form with its former name between name and cwd. The state, former
// name and age are required for the shape and unread: a session answers only to
// its current name.
func peerFromRow(row string) (Peer, bool) {
	cols := strings.Split(row, listAgentsColumn)
	if len(cols) == 5 && renamedFrom(cols[2]) {
		cols = slices.Delete(cols, 2, 3)
	}
	if len(cols) != 4 {
		return Peer{}, false
	}
	for _, c := range cols {
		if c == "" || c != strings.TrimSpace(c) {
			return Peer{}, false
		}
	}
	if !filepath.IsAbs(cols[2]) {
		return Peer{}, false
	}
	return Peer{Name: cols[1], Dir: cols[2]}, true
}

// renamedFrom reports whether a column is the `says it was <old> until <age>
// ago` a renamed session's row carries; it names only the newest former name.
func renamedFrom(col string) bool {
	former, ok := strings.CutPrefix(col, listAgentsFormer)
	return ok && strings.Contains(former, listAgentsUntil) && strings.HasSuffix(former, listAgentsAgo)
}

// A bare /rename replies with the name it took (list-agents.jsonl), which the
// next /list-agents names the session by.
const renamedPrefix = "Session renamed to: "

// RenamedFromReply reads the new name out of a /rename reply, or reports false
// when the text is not one.
func RenamedFromReply(text string) (string, bool) {
	name, ok := strings.CutPrefix(firstLine(text), renamedPrefix)
	if name = strings.TrimSpace(name); !ok || name == "" {
		return "", false
	}
	return name, true
}

// firstLine is text's first line, trimmed.
func firstLine(text string) string {
	text = strings.TrimSpace(text)
	if i := strings.IndexByte(text, '\n'); i >= 0 {
		text = text[:i]
	}
	return strings.TrimSpace(text)
}

// Claude Code's bash mode records `!cmd` as string-content user lines: the
// command in one, what it printed in the next, merged into stdout - or into
// stderr when it failed (bash-mode.jsonl). Wake writes its own bang in the same
// tags, both in one line, so the agent reads it as it reads Claude Code's.
const (
	bashInputOpen   = "<bash-input>"
	bashInputClose  = "</bash-input>"
	bashStdoutOpen  = "<bash-stdout>"
	bashStdoutClose = "</bash-stdout>"
	bashStderrOpen  = "<bash-stderr>"
	bashStderrClose = "</bash-stderr>"
)

// shellRecordText is one command and its merged output in bash mode's tags.
func shellRecordText(command, output string) string {
	return bashInputOpen + command + bashInputClose +
		bashStdoutOpen + output + bashStdoutClose + bashStderrOpen + bashStderrClose
}

// shellRecord reads a bash-mode line back as the block a live bang draws: a
// whole command record, a whole output record, or Wake's one-line pair. Either
// half may quote the tags (`!cat` of a transcript): the command closes at the
// first close that opens the output, the output at the last.
func shellRecord(s string) (string, bool) {
	if body, ok := strings.CutPrefix(s, bashInputOpen); ok {
		if command, ok := strings.CutSuffix(body, bashInputClose); ok {
			return ShellBlock(command, ""), true
		}
		command, streams, ok := strings.Cut(body, bashInputClose+bashStdoutOpen)
		if !ok {
			return "", false
		}
		output, ok := shellStreams(streams)
		return ShellBlock(command, output), ok
	}
	streams, ok := strings.CutPrefix(s, bashStdoutOpen)
	if !ok {
		return "", false
	}
	output, ok := shellStreams(streams)
	return ShellBlock("", output), ok
}

// shellStreams is a record's stdout and stderr, merged, from what follows its
// stdout's open tag.
func shellStreams(s string) (string, bool) {
	s, closed := strings.CutSuffix(s, bashStderrClose)
	i := strings.LastIndex(s, bashStdoutClose+bashStderrOpen)
	if !closed || i < 0 {
		return "", false
	}
	out := strings.TrimRight(s[:i], "\n")
	errs := strings.TrimRight(s[i+len(bashStdoutClose+bashStderrOpen):], "\n")
	if out != "" && errs != "" {
		out += "\n"
	}
	return out + errs, true
}

// unwrapSkillCall reads back a skill or custom command's record as the command
// that was typed, `/name args`. Claude records its name as the message and as the
// command, then the arguments if any (workflow-saved-command.jsonl:4,
// loop-self-paced-end.jsonl:4); a built-in opens with <command-name> instead and
// is plumbing, below. Whole records only: any other text is returned as it is.
func unwrapSkillCall(s string) string {
	rest, ok := strings.CutPrefix(strings.TrimSpace(s), "<command-message>")
	if !ok {
		return s
	}
	if _, rest, ok = strings.Cut(rest, "</command-message>"); !ok {
		return s
	}
	rest, ok = strings.CutPrefix(strings.TrimSpace(rest), "<command-name>")
	if !ok {
		return s
	}
	name, rest, ok := strings.Cut(rest, "</command-name>")
	if !ok || len(name) < 2 || name[0] != '/' || strings.ContainsAny(name, " <") || strings.IndexFunc(name, unicode.IsControl) >= 0 {
		return s
	}
	if rest = strings.TrimSpace(rest); rest == "" {
		return name
	}
	args, ok := strings.CutPrefix(rest, "<command-args>")
	args, closed := strings.CutSuffix(args, "</command-args>")
	if !ok || !closed {
		return s
	}
	if args = strings.TrimSpace(args); args != "" {
		return name + " " + args
	}
	return name
}

// IsLocalCommandRecord reports whether a transcript line is a built-in local
// command's invocation (<command-name>/model</command-name>...): a user record
// no one typed text into, which claude still counts as its newest turn when it
// checks a rewind's last-seen message. Its caveat and its output are not it.
func IsLocalCommandRecord(line []byte) bool {
	var f struct {
		Type    string `json:"type"`
		IsMeta  bool   `json:"isMeta"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	var content string
	if !bytes.Contains(line, []byte("<command-name>")) { // every line of a transcript is asked
		return false
	}
	if json.Unmarshal(line, &f) != nil || f.Type != "user" || f.IsMeta || json.Unmarshal(f.Message.Content, &content) != nil {
		return false
	}
	return isLocalCommandPlumbing(content) && strings.HasPrefix(strings.TrimSpace(content), "<command-name>")
}

// UsageVerb is claude's /usage command, which its one-shot is sent and an agent
// must offer before one is run.
const UsageVerb = "usage"

// A /usage reply's lines, matched against claude 2.1.353 by hand:
// "Current session: 34% used · 3h 1m of 5h · resets Dec 20 at 12:40am (zone)",
// "Current week (all models): …" and "Current week (<model>): …". A login with
// no plan answers with cost statistics instead.
var planLine = regexp.MustCompile(`^Current (session|week \(([^)]+)\)): ([0-9]+)% used`)

const (
	planAllModels  = "all models"
	costStatsStart = "Estimated cost:"
)

// PlanFromReply reads the limits out of a /usage reply made at now, each line on
// its own since claude leaves a window out at times. ok is false for a reply
// with none that this build can read and that is not cost statistics either.
func PlanFromReply(text string, now time.Time) (PlanReading, bool) {
	var out PlanReading
	for _, line := range strings.Split(text, "\n") {
		m := planLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		percent, err := strconv.Atoi(m[3])
		resets, ok := UsageLimitReset(line, now)
		if err != nil || !ok {
			continue
		}
		window := PlanWindow{Percent: percent, Resets: resets}
		switch {
		case m[1] == "session":
			out.Session = &window
		case m[2] == planAllModels:
			out.Week = &window
		default:
			out.Models = append(out.Models, ModelWeek{Name: Contained(m[2]), PlanWindow: window})
		}
	}
	if out.Session == nil && out.Week == nil && out.Models == nil {
		out.NoPlan = strings.HasPrefix(text, costStatsStart)
		return out, out.NoPlan
	}
	return out, true
}
