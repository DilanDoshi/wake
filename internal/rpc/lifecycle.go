// The ending verbs and the fleet report. Split from wire.go, which owns the
// frame and the two directions it travels; this is the vocabulary a client
// uses to end things and to ask what is still running.

package rpc

import (
	"slices"
	"strings"
)

// Ending a session, and ending the daemon. Spec §5 names four verbs and they
// are deliberately four: park, detach (nothing on the wire - the client just
// disconnects), stop, and quit. Kill is the fifth thing, and it is not a verb
// the spec offers an operator by default: it exists for an agent that is
// already wedged.
//
// One kind each, never one kind with a mode field. A frame that arrived with
// an empty mode would need a default, and here every default destroys
// something: defaulting to kill takes an agent down mid-Edit and leaves a
// half-written file in someone's repo, defaulting to stop makes a wedged
// agent unkillable, defaulting to quit ends the fleet. An unrecognized kind
// does nothing at all, which is the only safe end of that failure - the same
// reasoning that made FrameAllow and FrameDeny two kinds.
//
// FrameInterrupt is here for the opposite reason: it is the one verb in this
// file that does **not** end anything, and it is next to the ones that do
// because that is where somebody would otherwise confuse them.
//
// FrameWake and FrameParkAll are the two the 2026-08-10 lifecycle spec added,
// and they are the recoverable half: one brings a parked session back, and one
// parks the whole fleet on the way out. FrameParkAll is where the "one kind
// each" rule earns its keep twice over - it and FrameQuit both end the daemon
// and they disagree about what happens to the sessions it had parked, so a
// mode field on one kind would put a fleet's recoverability behind a default.
const (
	// FrameInterrupt aborts the turn a session is running. It does not end
	// the session, and that distinction is recorded rather than assumed: an
	// interrupted process keeps its session_id, takes the next message
	// normally, and resumes later with the aborted turn's context intact
	// (docs/superpowers/notes/2026-08-08-interrupt-findings.md §6). "Stop
	// this turn" and "stop this session" are different operations on
	// Claude's wire, so they are different kinds on Wake's.
	//
	// It carries only a SessionID. There is deliberately no field for
	// Claude's cancel_queued - see core.interruptCancelQueued for the
	// argument, and note the shape of it: a transport that cannot express a
	// choice nobody has made is the same protection omitempty gives
	// UpdatedInput.
	//
	// The correlator is minted below this frame, not on it. core.Session
	// mints the request_id as it writes, because that is the only layer
	// that can promise the id it reports is the id that went out - and the
	// receipt comes back on the event stream as a
	// core.KindControlReceipt, not as a reply to this.
	FrameInterrupt = "interrupt"

	// FrameStop ends one session the way the spec says a session ends:
	// interrupt it as Esc does, close its stdin and sweep what it started.
	// Only a session that ignored both is killed, by the daemon once the grace
	// has run (owner's 2026-11-22 ruling); the frame is never routed to the
	// kill path itself.
	FrameStop = "stop"

	// FramePark stops one session's process and keeps everything else about
	// it: its id, its transcript on disk, its name, its label and the
	// directory it ran in. It is the recoverable ending, and it is what made
	// ⌃C safe to rebind - a stop is irreversible, a park is `/resume`. That
	// rebinding has happened, and this is the frame ⌃C writes.
	//
	// A separate kind from FrameStop for the reason FrameStop and FrameKill
	// are separate: no default is safe. A stop that arrived meaning park loses
	// an agent an operator expected back; a park that arrived meaning stop
	// leaves a session in the fleet forever with no process behind it. An
	// unrecognized kind does neither.
	//
	// It carries only a SessionID. Where the session resumes is not on this
	// frame and must never be: the daemon knows the directory it recorded,
	// and resuming in a different working directory is completely unrecorded
	// (2026-08-10 findings §12).
	FramePark = "park" // client → daemon: stop a session's process, keep the session

	// FrameWake brings a parked session back: the same process argv it had,
	// with a bare `--resume <id>` in place of `--session-id`. It keeps its name,
	// its label and the directory it ran in, because resuming anywhere else is
	// unrecorded - and its id, unless a /clear moved it onto a new conversation:
	// then it resumes that one and comes back under its id, which
	// SessionStatus.Conversation named.
	//
	// It carries only a SessionID, for FramePark's reason: where it resumes is
	// the daemon's memory and not a client's to supply.
	FrameWake = "wake" // client → daemon: bring a parked session back

	// FrameKill is the hard ending at once - SIGKILL to the agent's whole
	// process group, mid-tool, whatever it was writing. Separate from FrameStop
	// precisely so it cannot happen by accident; a stop's own kill is the
	// daemon's, after the grace.
	FrameKill = "kill"

	// FrameQuit stops every session, then the daemon exits. It is what
	// `wake stop` sends, and it is the deliberate ending: it also forgets
	// what this daemon had parked, because spec §2 makes stop the one verb
	// there is no way back from and a book that survived it would give it one
	// by accident.
	FrameQuit = "quit"

	// FrameParkAll parks every session and then exits, which is ⌃Q. It is what
	// makes the next start able to offer the fleet back: a fleet that was
	// parked on the way out is one Wake knows how to restore, and a fleet that
	// was merely abandoned is a guess.
	//
	// A separate kind from FrameQuit, and the difference is the whole reason
	// there are two. FrameQuit is `wake stop` - the deliberate ending, which
	// also forgets what is parked. This one is the recoverable one. A single
	// kind with a mode field would need a default for a frame that arrived
	// without one, and both defaults destroy something: defaulting to stop
	// throws away a fleet somebody meant to keep, defaulting to park leaves
	// twenty sessions the next `wake` offers back after somebody deliberately
	// ended them. Same reasoning as stop / kill / quit.
	//
	// It carries nothing at all - not even a SessionID - because it is about
	// the fleet rather than about a session. Where each one resumes is the
	// daemon's own memory, exactly as it is for FramePark.
	FrameParkAll = "park_all"

	// FrameReopen asks the daemon to bring back the fleet a ⌃Q or a signal parked:
	// every agent it left, woken or listed as parked as it was left. A verb that
	// opens the room writes it before its status request; it carries nothing, and
	// a second one finds nothing left to do. A daemon never reopens on its own.
	FrameReopen = "reopen"

	// FrameSetMaxAgents sets how many sessions this fleet runs at once - the
	// operator's `--max-agents` - to Frame.MaxAgents, 1 to MaxAgentsCeiling. It
	// lasts the daemon's life and stops nothing already running.
	FrameSetMaxAgents = "set_max_agents"

	// FrameNoAPIKey makes every agent this fleet starts from now on run without
	// the environment credentials (core.EnvCredentials), so it uses the claude.ai
	// login - the operator's `--no-api-key`. One way, like the cap: it lasts the
	// daemon's life, carries nothing and stops nothing already running.
	FrameNoAPIKey = "no_api_key"

	// FrameRenameFleet renames this fleet to Frame.Text - `/wake-name`. A
	// refusal comes back as a FrameError to the asker; the rename itself arrives
	// as every window's next report naming the new Status.Fleet.
	FrameRenameFleet = "rename_fleet"

	// FrameStatus asks what is running and FrameStatusReply answers it. A
	// reply is only ever an answer to a request on that same connection.
	FrameStatus      = "status"
	FrameStatusReply = "status_reply"

	// FrameStatusPush is the same Status sent unasked, when a session changes
	// state or ends - so a client learns that an agent went silent without
	// polling for it.
	//
	// A separate kind rather than a correlator on the reply, and the two are
	// not equivalent. These frames differ in *meaning*, not merely in
	// provenance: one answers a question and the other announces a change, and
	// a client wants different things from them - a TUI renders every push and
	// ignores replies it did not ask for, while `wake status` wants exactly
	// one answer and must not accept an announcement that was already in
	// flight when it asked.
	//
	// Sharing one kind made that impossible to express. daemon.Status returned
	// the first status frame on a fresh connection, which could be a broadcast
	// that landed between the hello and the request - an answer that predates
	// the question by up to a liveness tick. It is also what made two of this
	// package's own guards vacuous: they slept, asked once, and read a frame
	// pushed before the state they were asserting about had changed.
	//
	// A correlator would have closed the same hole, at the cost of an id
	// minted by every client and echoed by the daemon on a field that already
	// means something else here (RequestID is a permission ask). The kind is
	// where "what is this frame" belongs, and it costs no wire surface and no
	// state on either side.
	FrameStatusPush = "status_push"
)

// The states a session can be in, as reported in a SessionStatus.
//
// The distinction that matters, and the one nothing below the daemon can
// make: a *silent* session is not an *idle* one. An idle agent has finished
// its turn and is waiting for a human, which is the ordinary resting state of
// most of a fleet. A silent agent owes Wake a turn end and has produced
// nothing at all for a long time - the shape a session takes when its process
// has exited while something it spawned holds stdout, which leaves core's
// pump parked in Scan with Err() nil and Events() open. From outside those
// two look identical: no events, no error, channel open. They are told apart
// by whether anything is owed, which only the daemon knows, because only the
// daemon knows what it sent.
const (
	// StateIdle is running with no turn in flight. Nothing is owed.
	StateIdle = "idle"

	// StateWorking is a turn in flight and events still arriving.
	StateWorking = "working"

	// StateBlocked is a permission request outstanding. The agent is
	// stopped dead until someone answers, which is not a fault - it is the
	// highest-priority thing in the fleet.
	StateBlocked = "blocked"

	// StateSilent is a turn in flight and nothing arriving. Reported, never
	// acted on: Wake is not entitled to kill an agent on a timer, because
	// the agent might be in the middle of an Edit. The operator gets the
	// distinction and the kill verb; the daemon does not guess.
	StateSilent = "silent"

	// StateEnded is the process gone. The session stays in the report for
	// as long as a client might still ask about it, carrying Error.
	StateEnded = "ended"

	// StateParked is a session whose process was stopped on purpose and whose
	// transcript is kept. It is neither working nor idle nor ended: nothing is
	// running, and `--resume <its own id>` brings it back with the
	// conversation intact (resume-park.jsonl / resume-wake.jsonl, two
	// processes over one session id).
	//
	// It is reported ahead of ended by agent.stateLocked, and that ordering is
	// load-bearing rather than cosmetic: parking works by ending the process,
	// so a parked agent is also an ended one from every angle below the
	// daemon. Reporting it as ended would tell an operator their ⌃C destroyed
	// an hour of context, which is precisely the fear ⌃C used to mean detach
	// because of.
	StateParked = "parked"

	// StateOrphaned is a session recorded on disk with no daemon holding
	// it: the trees a SIGKILLed daemon left behind. It appears only in the
	// status of a machine whose daemon is gone.
	StateOrphaned = "orphaned"
)

// Status is what `wake status` reports. A background process nobody can see
// or stop is a liability rather than a feature, and at 20 agents "is it still
// running" is the first question anyone asks.
type Status struct {
	// Running distinguishes a daemon that answered from one that did not.
	// It is not redundant with a nil Status: a status assembled from the
	// on-disk roster after the daemon died has sessions and no daemon.
	Running bool `json:"running"`

	PID    int    `json:"pid,omitempty"`
	Socket string `json:"socket,omitempty"`

	// Build is the running daemon's version.Build(). A client with another
	// build is talking to older or newer code; empty is a daemon from before
	// builds were reported.
	Build string `json:"build,omitempty"`

	// ManagerClaude is what claude calls this fleet's manager, `manager-<part>`,
	// so a client knows it under the name a Claude session's peer list shows;
	// Wake's own name for it stays core.ManagerName. The part is the fleet's
	// until the operator renames it; the daemon holds the name (the manager's
	// agent, or its park record) and reads a client's rename into it only through
	// managerClaudeNameOf's fence.
	ManagerClaude string `json:"manager_claude,omitempty"`

	// Fleet is what this fleet is called - the name `wake --fleet` takes, the
	// unnamed one's word for ~/.wake - and empty for a socket $WAKE_SOCKET set
	// by hand outside that layout, which names no fleet. A client says so when it
	// changes.
	Fleet string `json:"fleet,omitempty"`

	// MaxAgents is how many sessions this fleet runs at once, the manager
	// included; zero is a daemon from before it was reported.
	MaxAgents int `json:"max_agents,omitempty"`

	// NoAPIKey is whether this fleet starts its agents without the environment
	// credentials (FrameNoAPIKey), so `wake status` can say so.
	NoAPIKey bool `json:"no_api_key,omitempty"`

	// SessionUsage is the account's five-hour window off the newest reading any
	// agent's API response carried, nil until one has. See usage.go.
	SessionUsage *SessionUsage `json:"session_usage,omitempty"`

	// Sessions is every session the daemon holds, or - when Running is
	// false - every one the last daemon recorded before it died, each
	// StateOrphaned.
	Sessions []SessionStatus `json:"sessions,omitempty"`

	// CloudSettings is the machine's cloud settings, nil on a daemon from before them.
	CloudSettings *CloudSettings `json:"cloud_settings,omitempty"`

	// Parked is the park book: sessions a previous daemon left behind, which
	// this one is holding nothing for. **Disjoint from Sessions**, and that
	// separation is the whole point - a daemon that restored these into the
	// fleet put a roster row and a whole conversation in front of somebody who
	// had just quit, which is what ⌃Q is for getting rid of.
	//
	// They are addressable and nothing else: /resume resolves a name here and
	// the daemon launches from the record. Until then no name is claimed, no
	// row is drawn and no process exists, so a fleet with a full park book and
	// nothing running reports zero sessions - which is what `wake status`
	// should say about a machine where nothing is running.
	//
	// A session parked by ⌃C *within* a live session stays in Sessions as
	// StateParked instead: its daemon is still holding it, and losing that row
	// would lose the one thing on screen saying where it went.
	Parked []SessionStatus `json:"parked,omitempty"`

	// Teams is the live teams in the order the roster and board draw their
	// sections - creation order, held by the daemon because only it sees the whole
	// fleet. A client's own order would differ: the report is UUID-sorted and
	// ui.Fleet.order is first-seen, so two clients would draw sections in two
	// orders (see the teams spec). Only teams a live session wears appear; the
	// manager and un-tagged sessions carry none and sit in a header-less block
	// above the sections.
	Teams []string `json:"teams,omitempty"`

	// Pins is every note an agent has pinned and nobody has dismissed, oldest
	// first. The daemon holds them in memory only (nothing on disk), so a fleet that
	// was parked and reopened has none; a client scopes them to a pane. Agent-authored
	// text, which is why it is a list of its own and not a SessionStatus field: the
	// manager's tools read sessions, and none of them carries a pin.
	Pins []Pin `json:"pins,omitempty"`

	// ProbeIncomplete is a fail-closed signal owned SOLELY by FleetOnDisk: the
	// roster/liveness half of this report is not authoritative, because the
	// sweep hit its deadline before every record was verified. A consumer that
	// reads Sessions to assert a *negative* - "nothing is running", so it is safe
	// to proceed - must refuse to when this is set, because a dropped record is
	// an under-count and `wake stop && rm -rf` is what trusting it costs. The
	// daemon's live path never sets it, so a real daemon's report is unchanged;
	// the park-book half needs no ps and is unaffected. omitempty drops false, so
	// every frame that was byte-identical before still is - this is additive.
	ProbeIncomplete bool `json:"probe_incomplete,omitempty"`
}

// SessionStatus is one agent's line in that report.
// GoalStatus is the native /goal a session has active, carried on the fleet
// report. Condition is what the agent is working toward; Active is redundant with
// the pointer being set today, but kept so the fold has a single value to read
// and a future terminal state (achieved, impossible) has somewhere to live
// without a wire change. Value fields so ui.Agent stays comparable.
type GoalStatus struct {
	Condition string `json:"condition,omitempty"`
	Active    bool   `json:"active,omitempty"`
}

// LoopStatus is the native /loop a session has active, carried on the fleet
// report. SelfPaced tells the two modes apart - a ScheduleWakeup where Claude
// picks each delay, versus a recurring CronCreate on a fixed cadence; Cron is
// that cadence, empty for self-paced. Value fields so ui.Agent stays comparable.
// See internal/core/loop.go.
type LoopStatus struct {
	Active    bool `json:"active,omitempty"`
	SelfPaced bool `json:"self_paced,omitempty"`
	// Cron is the fixed cadence's expression. The json tag avoids the bare wire
	// literal "cron" - that is Claude's CronCreate key, policed to the airlock, and
	// this is Wake's own report wire, free to name its field anything.
	Cron string `json:"cron_expr,omitempty"`

	// Iter, Quiet and NextFire are a self-paced run's live figures, all zero for a
	// fixed loop. Iter is how many iterations have completed (each ends with a
	// ScheduleWakeup); Quiet is the current run of noop ticks; NextFire is when the
	// next wakeup is due, unix seconds, 0 when unscheduled. The "iter" tag avoids
	// the policed wire literal "iterations" for Cron's own reason.
	Iter     int   `json:"iter,omitempty"`
	Quiet    int   `json:"quiet,omitempty"`
	NextFire int64 `json:"next_fire,omitempty"`
}

type SessionStatus struct {
	ID   string `json:"id"`
	Name string `json:"name,omitempty"`

	// Conversation is the claude conversation this session is writing, when a
	// /clear has moved it off ID. A park records it and a wake resumes it, so a
	// woken session comes back under this id - the one join a client holds.
	Conversation string `json:"conversation,omitempty"`

	// Label is what this session is working on - the branch or the directory
	// it was started in - so a row reads `sydney <> dev-5748` rather than a
	// bare name. Display only, and separate from Name rather than folded into
	// it: `wake attach` resolves a name, and a name with a label glued to it
	// is not one anybody would type.
	//
	// Empty is legitimate. A session started somewhere that names nothing
	// renders as a bare name, which is what it was before this field existed.
	Label string `json:"label,omitempty"`

	// Color is this session's identity hue - the name from rpc.ColorNames its
	// name-tag, status bar and roster row are drawn in. Client-chosen (only the
	// operator knows how they want the fleet grouped by eye), so unlike Name it is
	// a display string a client sets rather than the daemon derives. Empty means
	// no colour, which is every session before /color touches it.
	Color string `json:"color,omitempty"`

	// Teams is this session's teams, in the order it joined them - the
	// operator's own grouping of the fleet: each heads a roster and board section
	// the session is drawn in, and each is addressed as `@team`. Client-chosen
	// like Color and for the same reason: only the operator knows how they want
	// the fleet grouped by hand. Empty means no team, which is where the manager
	// and every un-tagged session sit, above the sections. Written by SetTeams
	// and read by TeamList, never by field.
	Teams []string `json:"teams,omitempty"`

	// Team is the first of Teams, written for a client or a daemon from before a
	// session could have several, which reads this one and no list. Only SetTeams
	// writes it and only TeamList reads it.
	Team string `json:"team,omitempty"`

	// Dir is the absolute directory this session runs in, and it is the
	// workspace identity the room's left sidebar groups by.
	//
	// Label cannot do that job. Label is the git branch, so two repositories
	// both on `main` are one row - which is the ordinary case for somebody
	// running agents across seven repos, and it is the case the sidebar exists
	// for. The pair reads `api-v2` (directory) over `main` (branch).
	//
	// Empty is legitimate for a session started somewhere the daemon could not
	// name, exactly as Label is.
	Dir string `json:"dir,omitempty"`

	// Cwd is where the session is running **now**, which stops being Dir the
	// moment an agent uses EnterWorktree - a tool every session Wake spawns
	// carries. Empty until the session has said where it is; a consumer wanting
	// "where is it" should read Cwd or Dir, in that order.
	//
	// **Two fields rather than one, and the split is load-bearing.** Dir is the
	// directory the process was *started* in, which is what park writes down,
	// what unpark launches from and what a fork runs in - because claude
	// locates a transcript by that one even when every frame names a worktree
	// (discover.go's 58-of-428 case). Cwd is display: the roster row, the
	// status bar's branch, the workspaces sidebar. Following the cwd into Dir
	// made a park record the worktree and a wake resume against the wrong
	// project slug, which is an empty conversation under a live session id.
	Cwd string `json:"cwd,omitempty"`

	// ParentID is the session this one was forked from, or empty for a session
	// that is nobody's fork. A parent a wake re-keyed onto its conversation is
	// named by that id, where it is filed now, not the id the fork was cut from.
	//
	// Wake's own memory, and it has to be: **nothing on Claude's wire says a
	// session was forked or from what.** A fork's `init` carries 23 top-level
	// keys and not one names an ancestor, the parent emits nothing at all
	// while a fork is taken from it, and this is true for a live parent
	// exactly as for a dead one (2026-08-10 findings §6).
	//
	// It lives here and on daemon.agent, and deliberately **not** in the
	// on-disk roster. roster.go is the minimum needed to *find a process
	// again*, and ancestry helps nobody do that; worse, a persisted parent id
	// outlives the parent's name, because nothing turns a roster record back
	// into an agent - so a later daemon would report an edge to a session it
	// holds nothing about. The durable copy already exists and is not Wake's:
	// a fork's transcript preserves the parent's per-message uuids across both
	// recorded generations (2026-08-10 findings §8), which is a forensic route
	// to lineage after the fact rather than a substitute for recording it now.
	//
	// An id and not a name, because a name is never an address. Whoever draws
	// it resolves the id through the report it is already holding.
	ParentID string `json:"parent_id,omitempty"`

	// Tool and ToolArg are the tool call this session is currently inside -
	// the tool's name, and the one argument worth showing beside it, already
	// resolved behind the airlock as core.ToolCall.Display.
	//
	// Two fields rather than one joined string, because the two consumers want
	// different things from them: a TUI passes them to render.ToolCall, which
	// measures the argument against the name to bound the line, and an MCP
	// tool wants them as data a model can compare. Joining here would decide
	// for both.
	//
	// Empty between turns. It is set on a tool call and cleared on a turn end,
	// and deliberately *not* cleared on the tool's own result: a result is the
	// answer to the call, not a new activity, and blanking the row for the
	// moment between them makes the sidebar flicker at exactly the rate a busy
	// agent works.
	//
	// This is carried on the report and *also* derived from the event stream
	// by internal/ui, and both are deliberate. The stream is what keeps the
	// sidebar current, because a status push fires on a state *change* and an
	// agent stays `working` across ten tool calls. The report is what lets a
	// freshly started `wake mcp` answer list_agents at all - it has no history,
	// and "peter and john are both editing auth/token.go" is a string
	// comparison the manager can only make if the daemon carries it.
	Tool    string `json:"tool,omitempty"`
	ToolArg string `json:"tool_arg,omitempty"`

	// Effort is the reasoning level this session runs at, or "" for the one
	// Wake chose nothing for.
	//
	// It is on the report because nothing on Claude's wire ever says it back:
	// "effort" appears in the recorded corpus only as an entry in
	// init.slash_commands, never as a value. So this is Wake's own memory of
	// what it passed - the same shape CLAUDE.md requires for permissionMode,
	// which init normalizes rather than echoes - and the report is the only
	// route by which a client that attached late can learn it.
	Effort string `json:"effort,omitempty"`

	// ConfirmedModel is the model's display name a bare /model probe read back
	// ("Opus 5 (1M context)"), or "" before one has answered.
	//
	// Here for a reason the init model is not enough on its own: the model *id*
	// rides the init event, which keeps a connected client current, but the
	// operator changes the model with /model - a command handled without a turn -
	// so the init on the wire is a turn stale until the next one. The daemon
	// re-probes on that change and carries the answer here, so a client prefers
	// this over the init id and the status bar moves the moment the probe lands.
	// The event's id is the fallback until then, and this is not park-persisted:
	// a woken session re-probes, the way Effort's confirmed half does.
	ConfirmedModel string `json:"confirmed_model,omitempty"`

	// Model is the model id this session was observed running on its init frame -
	// the resolved id, e.g. "claude-opus-4-8". It rides the init *event* (the UI
	// folds it via withFacts), which keeps a connected client current; this is the
	// only route by which a client that never saw the init - a late attach, a board
	// tile - learns it. Distinct from the spawn alias, which is empty for a
	// default-model spawn, so this is the source that works there. Empty until the
	// daemon has seen an init; ConfirmedModel is still preferred over it when a
	// probe has answered. Not park-persisted: a woken session re-observes on init.
	Model string `json:"model,omitempty"`

	// ContextTokens and ContextWindow are how full the context is after the last
	// turn - the input side of its final API call, and the window it ran against.
	// The status bar draws them as `ctx:74%`. Here for Model's reason and by the
	// same route: the figure rides a *result* frame (resultFacts), which the UI
	// folds via withFacts and which keeps a connected client current, but a client
	// that never witnessed one - a late attach, a board tile, a woken session that
	// reports idle before its first turn - had no context to show and dropped the
	// segment. This is the only route by which such a client learns it. The daemon
	// keeps the last result's figures (its own > 0 guard, cleared on /clear); not
	// park-persisted, since a woken session re-accounts on its next turn.
	ContextTokens int `json:"context_tokens,omitempty"`
	ContextWindow int `json:"context_window,omitempty"`

	// Budget is the spend ceiling this session was started under, or "" for one
	// with none. Here for Effort's reason and by the same route: nothing on
	// Claude's wire reports a cap, so this is Wake's own memory of what it
	// passed and the only way a client that attached late can learn it.
	//
	// **It is the cap and never the spend.** A client may say what Wake asked
	// for; it may not present this as progress toward anything, because the
	// number that would make that a measurement - total_cost_usd - resets to
	// zero on /clear and is accumulated per session-id epoch elsewhere.
	//
	// The failover chain is deliberately not here. It would be a second field
	// no surface draws: a session running its second-choice model is
	// indistinguishable on this wire from one running its first, so a chain on
	// the report could only ever repeat what was asked for beside a model field
	// that already says what is in use.
	Budget string `json:"budget,omitempty"`

	// BypassAvailable is whether this session's process was started allowing
	// bypassPermissions, so ⇧⇥ may offer it. Wake's own memory of the opt-in:
	// nothing on claude's wire reports it, and a late client learns it only here.
	BypassAvailable bool `json:"bypass_available,omitempty"`

	// PermissionMode is the mode the daemon last saw this session in, off a
	// receipt, a status frame or an init, for a client that has no belief of its
	// own: one that attached late, or lost frames. In memory only and "" for a
	// parked or ended session, whose next process starts in auto. A client fills a
	// belief it lacks from it and never replaces one it holds - a report built
	// before a receipt can arrive after it.
	PermissionMode string `json:"permission_mode,omitempty"`

	// Commands is every slash command this session advertised on its init - what
	// the completion menu offers. Here for Effort's reason and by the same route:
	// it rides the init *event*, which keeps a connected client current but tells
	// a client that attached late nothing, since no event is replayed. The report
	// is the only route by which such a client learns it, so a reattach used to
	// leave the menu empty for every agent. The daemon's own memory of the last
	// init it decoded, or of the handshake's reply before the first; the word is
	// Wake's ("commands"), never claude's wire `slash_commands`, which only the
	// airlock may name. Left out of a parked or ended session's row (nothing can
	// be sent to one); a client folds an empty list as no news, never as none.
	Commands []string `json:"commands,omitempty"`

	// Credential is where this session's login came from, resolved from what its
	// init and its handshake's reply said (core.Credential): a variable's name
	// such as ANTHROPIC_API_KEY, "none" for a claude.ai login, any other source
	// claude names, or "" before it has said. Commands' route and reason: the
	// report is the only word a window that attached late has on it.
	Credential string `json:"credential,omitempty"`

	// Agents is the subagent types this session can run, off its last init - what
	// the conversation's `@` menu offers as `@agent-<type>`. Commands' route and
	// reason: the report is the only way a client that attached late learns them.
	Agents []string `json:"agents,omitempty"`

	// PRs is the GitHub pull requests this session's tools printed, the newest last, each with its
	// repository and whether that is the session's own (daemon/prs.go). Here for Commands' reason: the
	// report is the only way a client that attached later learns them. A key of its own: the list of
	// numbers this replaced was `prs`, and one shape read as the other fails the whole report.
	PRs []PR `json:"pull_requests,omitempty"`

	// Goal is the native /goal this session has active, or nil for none. Here for
	// Commands' reason and by the same route: the daemon folds the KindGoal events
	// (core/goal.go) and the report is the only way a client that attached after
	// the goal was set learns of it. A pointer so an inactive session omits it
	// whole; see GoalStatus. Achieve is silent on the wire, so an achieved goal
	// reads active until an explicit clear.
	Goal *GoalStatus `json:"goal,omitempty"`

	// Loop is the native /loop this session has active, or nil for none. Goal's
	// route exactly: the daemon folds the scheduler tool_use calls (core/loop.go)
	// and the report backfills a late attach. A pointer so an idle session omits
	// it whole; see LoopStatus. A fixed loop ends only on a CronDelete; a
	// self-paced one also when its wakeup turn reschedules nothing (daemon/loop.go).
	Loop *LoopStatus `json:"loop,omitempty"`

	// State is one of the State constants above.
	State string `json:"state"`

	// QuietMS is how long since this session last produced an event, in
	// milliseconds. Milliseconds rather than a time.Duration because a
	// duration marshals as a bare nanosecond count that a second client -
	// the SwiftUI app in a later phase - has to know to divide; and a
	// wall-clock timestamp because two processes' clocks are the same clock
	// here but will not always be.
	//
	// It is the evidence behind State, not a decoration: silent and idle
	// differ by what is owed, and how long it has been quiet is what says
	// whether the difference has started to matter.
	QuietMS int64 `json:"quiet_ms,omitempty"`

	// RequestIDs are every ask a StateBlocked session is waiting on, oldest
	// first, so a client that reattached after the events went past can still
	// answer them.
	//
	// A slice rather than one id because a session can be blocked on several
	// asks at once - parallel tool calls in one turn, or two subagents each
	// asking - and one id here dropped the rest: the client's Reconcile took
	// down every card the report could not name, stranding a live ask with
	// nothing on screen and the agent stopped dead behind it.
	//
	// Empty is therefore load-bearing, because an ask can die without ever
	// being answered: interrupting a session with one outstanding **withdraws**
	// it, and an answer written afterwards is silently ignored - no frame, no
	// error, no tool run. So a client must read this whole set on every report
	// rather than remembering the ones it saw, or it offers a prompt whose
	// answer goes nowhere.
	//
	// The daemon drops one on core.KindRequestWithdrawn and clears all on a
	// turn end; see agent.observe for why only the id a withdrawal names is
	// retired.
	RequestIDs []string `json:"request_ids,omitempty"`

	// Error is why a StateEnded session ended, already formatted. Empty for
	// a clean exit - and non-empty is not necessarily a crash: core's
	// WaitDelay turns a clean exit 0 into an error whenever something the
	// agent spawned held stderr past the bound.
	Error string `json:"error,omitempty"`

	// Cloud is set for a session that runs on Claude's cloud, whose process none of this
	// machine holds: its Tool, Model, Context and PID fields are empty. See cloud.go.
	Cloud *CloudStatus `json:"cloud,omitempty"`

	// PID is the process group the agent leads, recorded so a later daemon
	// can find what a crashed one left behind. Zero where the platform has
	// no process groups.
	PID int `json:"pid,omitempty"`
}

// MaxAgentsCeiling is the highest cap a fleet may be set to, and the cap it runs
// at when nobody set one (owner's 2026-10-20 ruling). It bounds new sessions;
// waking a parked one is exempt from any cap, as it always was.
const MaxAgentsCeiling = 50

// FleetFlag names the fleet a `wake` command is addressed to. Here rather than in
// cmd/wake because the UI's way-back lines spell it too, TeamFilterFlag's reason.
const FleetFlag = "--fleet"

// NoAPIKeyFlag is the flag behind FrameNoAPIKey, spelled once for cmd/wake, which
// parses it, and the room's notice, which points at it.
const NoAPIKeyFlag = "--no-api-key"

// FleetCommand is a `wake` command line that reaches the fleet a report names:
// `--fleet <name>` after the words, since a bare `wake` starts a new fleet and a
// bare verb reaches the unnamed one. A fleet with no name - a socket set by
// hand, which a bare `wake` under that $WAKE_SOCKET opens - gets none. Here so
// the daemon's refusals render their commands as the UI and cmd/wake do.
func FleetCommand(fleet string, words ...string) string {
	line := strings.Join(append([]string{"wake"}, words...), " ")
	if fleet == "" {
		return line
	}
	return line + " " + FleetFlag + " " + fleet
}

// SetTeams is the one writer of a session's teams: the list, and its first as
// the Team an older reader takes. It copies, so the report holds no slice a
// caller still edits.
func (s *SessionStatus) SetTeams(teams []string) {
	s.Teams, s.Team = slices.Clone(teams), ""
	if len(teams) > 0 {
		s.Team = teams[0]
	}
}

// TeamList is a session's teams, as a copy: Teams when a report has one, else the
// one Team a daemon from before several teams sent, else none. The one reader of
// both fields.
func (s SessionStatus) TeamList() []string {
	if len(s.Teams) > 0 {
		return slices.Clone(s.Teams)
	}
	if s.Team != "" {
		return []string{s.Team}
	}
	return nil
}
