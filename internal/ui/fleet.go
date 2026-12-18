package ui

// The client-side fleet: every agent the daemon has told this client about,
// folded from a stream it was already receiving.
//
// # Why this exists at all
//
// daemon.fanOut broadcasts every session's events to every attached client,
// and App.apply throws away the ones whose SessionID is not its own. The room
// is that discard turned into a fold. No daemon change, no new frame kind, no
// second connection - a room is a second consumer of a stream that is already
// arriving.
//
// # One pass, three consumers
//
// Observe is the only place an event is inspected. It updates the per-agent
// record the right sidebar draws, the unread counts the left sidebar draws,
// and it returns the events the room draws. Three views, one pass, and no way
// for them to disagree about what arrived.
//
// # The filter is Decision 1B, relocated
//
// The brief settled on prose plus boundaries and its amendment relocated the
// two: the prose goes in the chat, the boundary goes in the sidebar. So the
// room gets the agent's own words, the operator's own turn, and anything an
// agent needs answered - and nothing else. Subagent prose is excluded: it is 9
// of 54 assistant_text events and it reintroduces the interleaving that
// dm_blocks.go needed a gutter and a per-block header to solve. The DM has
// that machinery; the room would need its own copy.
//
// A turn end returns an event only when the turn produced no prose. Wake does
// not author "finished": a turn ending does not mean the work stopped - 3 of
// 46 recorded results are turns nobody asked for, and an async subagent
// streams past its own result - so a Wake-written completion would be false
// 3 times in 46. The agent's words are the agent's claim; Wake only relays.
// The marker is for the 8 of 52 turns that produce no words at all.
//
// The corpus's own discriminator for those three - a result's origin - is not
// decoded, and nothing here may read it: it is a policed word the airlock has
// never spelled. Which is the point. Wake asserts nothing about completion, so
// it needs no field to be right about it.
//
// # Cost
//
// Its methods take value receivers and return a new Fleet, and the copy that
// makes that safe is gated on something having changed. More than half the
// stream is lifecycle chatter that changes nothing about any agent, and a
// fleet-sized copy per chatter frame would be exactly the "work per frame that
// could be work per change" the non-negotiables forbid.

import (
	"cmp"
	"slices"
	"strings"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

// Agent is one agent as the client knows it: what the daemon reported, plus
// what this client has counted.
//
// Every field is comparable on purpose - Observe decides whether an event
// changed anything by comparing two of these, so a slice or a map here is a
// compile error rather than a silent copy on every frame.
type Agent struct {
	ID    string
	Name  string
	Label string

	// Color is this agent's identity hue - one of rpc.ColorNames, or empty for
	// none - chosen by /color and reported by the daemon. It heads the agent's
	// turns in the room, tints its status bar and its roster row. A string rather
	// than a resolved style so the field stays comparable for Observe; theme.go's
	// identityStyle maps it to a hue at draw time.
	Color string

	// teams is every team this agent is on - the operator's own grouping of the
	// fleet, chosen by /team and reported by the daemon - space-joined in the
	// agent's own order (rpc.JoinTeams, since a team name holds no space) and read
	// through TeamList and OnTeam. Each one heads a roster and board section the
	// agent is drawn under, and `@team` reaches it. A string rather than a slice so
	// the field stays comparable for Observe (the advertised/prs precedent, which
	// is why it is not Teams); empty for the un-tagged block above the sections.
	teams string

	// Cwd is where this session is running now, which is not where it was
	// started once an agent has used EnterWorktree. Every surface here wants
	// the first; the startup directory is the daemon's business - park, unpark
	// and fork - and reaches no view.
	Cwd string

	// ParentID is the session this agent was forked from, or empty. It comes
	// from the report alone - nothing on Claude's wire says a session was
	// forked or from what, in either direction, so there is no event to derive
	// it from and no staleness to worry about: it never changes.
	ParentID string

	// Conversation is the claude conversation a /clear moved this agent onto,
	// or empty; a wake comes back under it. See rpc.SessionStatus.Conversation.
	Conversation string

	// State is one of the rpc.State constants. Empty until a report arrives -
	// an agent first seen through an event is real but not yet described.
	State string

	QuietMS int64

	// startedAt is when the current turn began, and drives the heartbeat's age.
	// Zero for an agent that was already working when this client attached -
	// see Agent.turnAge, which reads that as a turn just begun rather than
	// backdating it to the zero time.
	startedAt time.Time

	// doneAt and turnDur are when the last turn finished and how long it ran, for a
	// DM's done line - `✻ Cooked for 1m 59s · done 6:48 PM`. Zero until a witnessed
	// turn finishes; a park, an end and a gap each forget them. See DM.heartbeat.
	doneAt  time.Time
	turnDur time.Duration
	failed  bool // the API failed the agent's own last turn, so it is not done; a park, an end or a gap forgets it. See turnoutcome.go.
	// box is the team box a drawn copy of this agent stands in, as a 1-based
	// position in teams (0 is the block of agents on no team), read through Box. Set
	// by Fleet.sections on the copies it draws and never by the fold, so an agent on
	// two teams is two rows with one id and two boxes. A position and not the name
	// because the room keeps two Agents in every line it holds, and a string here
	// would take most of what a retained event is budgeted
	// (TestRoomBeforeMetadataAllocationStaysBoundedAtTheCap). It sits beside the
	// bool above to take its padding: placed after a string it grows the struct.
	box uint16

	// watchedStart is whether the current turn's start was observed - false when
	// the agent's first report was already working, a turn begun before this client
	// attached. It gates the capture, so an unwatched turn earns no line rather than
	// one dated to attach time.
	watchedStart bool

	Tool    string
	ToolArg string

	// Effort is the reasoning level this session runs at, or "" for one Wake
	// chose nothing for. It comes from the report alone: nothing on claude's
	// wire says it, so the daemon's record is the only source there is.
	Effort string

	// Budget is the spend ceiling this session was started under, from the
	// report for Effort's reason. It is what Wake **asked for** - see
	// rpc.SessionStatus.Budget, which refuses to let it be drawn as progress.
	Budget string

	// MCPNeedsAuth is how many of this session's MCP servers are waiting to be
	// authenticated - the count Claude Code puts a warning row on.
	//
	// **A count and not the roster**, which is this type's own rule rather than
	// a shortcut: every field here is comparable because Observe decides whether
	// an event changed anything by comparing two Agents, and a slice would make
	// that a compile error - or, worse, a fleet-sized copy on every one of the
	// lifecycle frames that are more than half the stream. The airlock carries
	// the whole roster because it does not decide; reducing it to the number one
	// surface needs is the decision, and it belongs here.
	//
	// Off the event stream like Model and the context figures, and zero for the
	// same reason: a session this client has not watched take a turn has not
	// described itself yet. init arrives at the start of every turn, so the row
	// appears within seconds of a live agent doing anything.
	MCPNeedsAuth int

	// Credential is where this session's login came from (core.Credential): an
	// environment variable's name, "none" for a claude.ai login, another source of
	// claude's, or "" before it has said. The report carries the resolved word
	// (rpc.SessionStatus.Credential); an init that names an environment credential
	// sets it ahead of the report, so the turn that failed on it already knows.
	Credential string

	// advertised is every slash command this session's claude announced on its
	// last init, or nil for one that has not taken a turn yet. The completion
	// menu offers it; nothing routes on it.
	//
	// **A pointer to an immutable set, which is the one shape that keeps this
	// struct comparable.** Every other field here is a value because Observe
	// decides whether an event moved anything by comparing two Agents, and a
	// slice would make that a compile error - or a fleet-sized copy on every
	// lifecycle frame. withFacts replaces the pointer only when the words
	// differ, so re-advertising the same 133 commands each turn compares equal.
	advertised    *commandSet
	subagentTypes *agentSet // init.agents, pointer-held for advertised's reason. See fleetagents.go.
	prs           *prSet    // GitHub PRs opened, off the report, pointer-held for advertised's reason. See prSet, statusbar.go.

	// goal is the native /goal this agent has active, folded from the live
	// KindGoal event and from the report. A value struct so Agent stays
	// comparable; the ◆ marker and its detail line read it. Unexported and folded
	// under a name of its own - the advertised/prs precedent - because the report
	// carries it as *rpc.GoalStatus and WithStatus's provenance guard compares its
	// fields to Agent's by name. See goal.go.
	goal GoalState

	// loop is the native /loop this agent has active, folded from the live
	// scheduler tool_use (ev.Tool.Loop) and from the report. A value struct for
	// goal's reason; the ↻ marker and its detail read it. See loop.go.
	loop LoopState

	// Doing is the label of whatever task the agent last marked in progress:
	// its activeForm, else its subject (see activeForm). Empty for an agent that
	// keeps no task list, which is most of them; the heartbeat falls back to
	// its word pool there.
	Doing string

	// LastLine is the last line of the agent's own most recent prose, bounded
	// at the fold so a fleet of thirty holds thirty rows and not thirty
	// paragraphs. The board's row draws it; a subagent's prose does not move
	// it, the room's own exclusion.
	LastLine string

	// What the session runs as and how full its window is, folded from the
	// lifecycle frames that carry them. Each is kept until something says
	// otherwise: init names a model and no window, a result names both, and a
	// zero from either would blank a status bar once per turn.
	//
	// These come off the event stream and not off the report, so they are
	// empty for a session this client has not yet watched take a turn. init
	// arrives at the *start* of every turn, so a model appears within seconds
	// of a live agent doing anything; a context figure waits for the first turn
	// to end. Putting them on rpc.SessionStatus is what would close that, and
	// it is daemon work.
	Model         string
	ContextTokens int
	ContextWindow int

	// ConfirmedModel is the model's display name a /model probe read back, off
	// the report rather than the event stream - the one route that stays current
	// through a runtime /model, which changes the model with no init to carry the
	// new id. The status bar prefers it over Model, falling back to Model until
	// the probe answers. See rpc.SessionStatus.ConfirmedModel.
	ConfirmedModel string

	// Tokens is what this session has produced, summed over its turns. A total
	// rather than a level, because that is what the wire gives: each result
	// reports its own turn's output, so this is a sum of increments and not a
	// delta of a running figure - which is what keeps it clear of the trap
	// CLAUDE.md records against total_cost_usd.
	//
	// It restarts at a /clear, because that is what /clear does to the session
	// the number describes. See fold's KindSessionReset.
	Tokens int

	// TurnTokens is what the turn *in flight* has produced, summed from the
	// message_delta frames as they arrive and cleared when the turn ends.
	//
	// A different figure from Tokens above rather than a fresher one, and the
	// two are never added: Tokens is every completed turn and this is the one
	// still running, so a surface wanting "what is this costing me right now"
	// reads this and one wanting "what has this session cost" reads that. It
	// exists only under --include-partial-messages; without those frames it
	// stays zero and the surfaces that draw it draw nothing.
	TurnTokens int

	// turnDone and turnCur are how TurnTokens is arrived at: the messages of
	// this turn that have finished, and the newest cumulative figure for the one
	// in flight. Unexported because the sum is the only thing worth reading -
	// see withFacts for why it is not one addition.
	turnDone int
	turnCur  int

	// Unread is room lines from this agent that arrived while its DM was not
	// the focused pane. An hour inside one DM must not cost you what
	// accumulated everywhere else.
	Unread int

	// spoke records that this agent has produced prose in the turn it is
	// currently inside, which is what decides whether its turn end needs a
	// marker. Unexported: it is bookkeeping, not something a view renders.
	spoke bool

	// inDM records that the turn this agent is currently inside was sent from
	// its own DM, so the room draws none of it. A turn nobody started that way
	// - an agent speaking on its own, or anything addressed from the room - is
	// public, which is the right default: the room is where an agent that needs
	// you says so.
	inDM bool
}

// Fleet is every agent this client knows about.
type Fleet struct {
	// agents is copied on every write - and only on a write. A caller can hold
	// an older Fleet and it stays the fleet it had, which is the same contract
	// DM and transcript keep.
	agents map[string]Agent

	// order preserves first-seen order, so two agents with identical
	// attention rank do not swap places between frames. Rank sorts within it.
	order []string

	// teamOrder is the daemon's team creation order, off the report
	// (rpc.Status.Teams), and the order sections() draws team headers in. Replaced
	// wholesale on every WithStatus, never appended in place, so copy() carries the
	// header - checklists' own rule.
	teamOrder []string

	// focused is the agent whose DM is open, or "" for none. Its arrivals are
	// read the moment they land.
	focused string

	// tasks is what each session has dispatched, keyed on session id. A second
	// map rather than a field on Agent because Agent must stay comparable -
	// see fleettasks.go, which owns the fold and the argument.
	tasks map[string]Tasks

	// checklists is each session's live task list, accumulated from the run of
	// TaskCreate/TaskUpdate ops that build it, where TodoWrite sent the whole
	// list every call. A second map for tasks' reason, and folded by
	// foldChecklist. See checklist.go.
	checklists map[string]checklist

	// subs is each session's subagent backlog, folded whether or not a DM is
	// open for it. See fleetsubs.go.
	subs map[string]map[string]chunked[core.Event]

	// parked is the daemon's park book: sessions nothing is holding, which this
	// client can name and resume and cannot do anything else with.
	//
	// **Deliberately not in agents**, and that separation is the feature. These
	// draw no roster row, open no conversation and take no cursor - a daemon
	// that put them in the fleet handed back the whole roster after a ⌃Q. They
	// exist here so `/resume <name>` has something to resolve against, which is
	// the only surface that reads them.
	parked []Agent

	managerClaude string // the report's rpc.Status.ManagerClaude: see shown and isManager
}

func NewFleet() Fleet {
	return Fleet{
		agents: map[string]Agent{}, tasks: map[string]Tasks{}, checklists: map[string]checklist{},
		subs: map[string]map[string]chunked[core.Event]{},
	}
}

// WithStatus folds a fleet report. Both kinds are folded: a reply and a push
// are the same snapshot, and a snapshot can miss a change but never invent one.
//
// An ended session is kept rather than deleted, so the roster does not lose a
// row the moment an agent dies - daemon.recentEndings exists for the same
// reason, so a client that missed the announcement can still learn a session
// ended. What it ended *of* is on the report and is not carried here; see
// notCarriedOntoAnAgent, which is checked against rpc.SessionStatus's own
// fields.
func (f Fleet) WithStatus(st *rpc.Status) Fleet {
	if st == nil {
		return f
	}
	f = f.copy()
	// The daemon's team order, replacing this fleet's wholesale: it is the whole
	// live-team list every report, so a fold rather than an append is right, and a
	// team that emptied stops drawing by leaving it. See sections().
	f.teamOrder, f.managerClaude = st.Teams, st.ManagerClaude
	for _, s := range st.Sessions {
		a := f.agents[s.ID]
		if a.ID == "" {
			a.ID = s.ID
			f.order = append(f.order, s.ID)
		}
		a.Name, a.Label, a.Color, a.teams, a.Cwd, a.ParentID = f.shown(s.Name), s.Label, s.Color, rpc.JoinTeams(s.TeamList()), runningIn(s), s.ParentID
		a.Conversation = s.Conversation
		a.Effort, a.Budget, a.ConfirmedModel = s.Effort, s.Budget, s.ConfirmedModel
		// Only when the report names one, so a report assembled before the daemon
		// saw an init does not blank a model the event stream already gave. Model
		// rides both wires now; last-writer-wins keeps them consistent. The event
		// path (withFacts) is the live source; this backfills a late attach. See
		// rpc.SessionStatus.Model.
		if s.Model != "" {
			a.Model = s.Model
		}
		// The resolved login, on the same footing: a report that has not heard yet
		// says nothing, and does not blank what an init named.
		if s.Credential != "" {
			a.Credential = s.Credential
		}
		// The context figure rides a result frame (withFacts) for a connected
		// client; the report backfills one that never saw it - the same route and
		// guard as Model, so a report assembled before the daemon saw a result does
		// not blank a figure the event stream already gave. See rpc.SessionStatus.ContextTokens.
		if s.ContextWindow > 0 {
			a.ContextWindow = s.ContextWindow
		}
		if s.ContextTokens > 0 {
			a.ContextTokens = s.ContextTokens
		}
		// The report is the only route to these - and to PRs - for a client that
		// attached after they were set. See rpc.SessionStatus.Commands.
		a = a.withCommands(s.Commands).withAgents(s.Agents).withPRs(s.PRs)
		// The goal both sets and clears from the report (unlike Commands): the
		// daemon holds it authoritatively, so its snapshot is never spuriously
		// empty. The live KindGoal fold is the fresher source for a watching client.
		a.goal = goalFromReport(s.Goal)
		a.loop = loopFromReport(s.Loop)

		// Stamped on the way *into* working, so the heartbeat measures the turn
		// rather than the report: reports fire on a state change, but an agent
		// stays working across ten tool calls and several of them.
		if s.State == rpc.StateWorking && !turnInFlight(a.State) {
			a.startedAt = clock()
			// A Working *first* report (empty prior state) is a turn already in
			// flight at attach, whose start we did not see - so it earns no done line.
			a.watchedStart = a.State != ""
			// A new turn owns the count as well as the clock, and clearing it
			// *here* is what covers the ends fold cannot see. Every `result`
			// frame reaches KindTurnEnd, interrupted ones included - but a turn
			// can end with no result at all: ⌃C closes stdin on a working agent,
			// and the next thing that session does is a new turn under this same
			// record. Clearing only at the end carried the parked turn's figure
			// into it and every turn after.
			a.TurnTokens, a.turnDone, a.turnCur = 0, 0, 0
		}
		// The working→idle edge of a witnessed turn. Two facts ride it. The done
		// line's duration, gated on watchedStart (a turn whose start we saw). And
		// inDM: fold clears it on the KindTurnEnd event, but a frame gap can eat
		// that event and leave it stale, wrongly holding this agent's next turn's
		// prose out of the room - so the report is the gap-robust second observable
		// of the same turn-end. Not gated on watchedStart: a turn joined mid-flight
		// still ended here. spoke is left to fold - clearing it before a late
		// KindTurnEnd would draw a spurious finished marker. See docs/notes/bugs.md.
		if s.State == rpc.StateIdle && turnInFlight(a.State) {
			a.inDM = false
			if a.watchedStart {
				a.doneAt, a.turnDur = clock(), clock().Sub(a.startedAt)
			}
		}
		// A park or an end forgets it: a wake starts fresh and reports idle directly
		// (no working report between), so the pre-park summary must not reappear.
		// inDM goes too - a woken session's first turn must not inherit a stale one.
		if s.State == rpc.StateParked || s.State == rpc.StateEnded {
			a.doneAt, a.turnDur, a.failed, a.watchedStart, a.inDM = time.Time{}, 0, false, false, false
			delete(f.tasks, s.ID) // its shells died with it; their endings may never have come
		}
		a.State, a.QuietMS = s.State, s.QuietMS
		// Only when the report has one. The event stream is the fresher
		// source between state changes - see rpc.SessionStatus.Tool - so a
		// report assembled before the current call must not blank the row.
		if s.Tool != "" {
			a.Tool, a.ToolArg = s.Tool, s.ToolArg
		}
		f.agents[s.ID] = a
	}

	// Replaced wholesale rather than merged, unlike the agents above. The book
	// is the daemon's and a resume removes an entry from it, so a fold that kept
	// what a previous report named would keep offering a session that has
	// already come back.
	f.parked = nil
	for _, s := range st.Parked {
		f.parked = append(f.parked, Agent{
			ID: s.ID, Name: f.shown(s.Name), Label: s.Label, Color: s.Color, teams: rpc.JoinTeams(s.TeamList()), Cwd: runningIn(s),
			Effort: s.Effort, State: s.State,
		})
	}
	return f
}

// Parked is the park book, for the one caller that resumes out of it.
func (f Fleet) Parked() []Agent { return f.parked }

// Observe folds one event and returns what the room should draw for it.
//
// The copy happens last and only if the agent's record actually moved. An
// event that changes nothing - which is most of them - returns the receiver
// itself, so leaving Wake open beside a busy fleet costs a map lookup and a
// struct comparison per frame rather than a fleet-sized copy.
//
// An agent this client has never heard of is added here rather than waiting
// for a report: fan-out starts before the spawn's confirmation is enqueued, so
// an event can precede every report there will ever be. Both halves of that -
// the map entry and the order slice - are written after the copy, because an
// append to order on a Fleet held by value is lost while the write through the
// map lands, which leaves an agent the map knows and the roster never lists.
func (f Fleet) Observe(ev core.Event, sessionID string) (Fleet, []core.Event) {
	was, known := f.agents[sessionID]
	if !known {
		was = Agent{ID: sessionID}
	}

	// A copy enriched from the row (named, fleettasks.go) rather than ev
	// itself: fold's own KindSystem case needs to know a workflow ending's
	// Kind, which the wire frame does not carry, but foldTask below must still
	// see exactly what the frame said, or an ending with no label of its own
	// would overwrite the row's live status text.
	now, out := fold(was, f.named(sessionID, ev), sessionID)
	// Attribute room events by the spawn id, not the id they carried: /clear
	// re-keys it (fanout.go) and a permission ask carries none, so focusAdmits
	// and linesFor - which key on the spawn id - would hide a focused agent's
	// own lines. KindTurnEnd already stamped it; this makes the rest agree.
	for i := range out {
		out[i].SessionID = sessionID
	}
	if len(out) > 0 && countsAsUnread(ev.Kind) && sessionID != f.focused {
		now.Unread++
	}
	// Folded before the return below and tested by it: a dispatch frame moves
	// nothing on Agent, so `now == was` holds for every one of them and a
	// return taken on that alone would drop the whole fold. Same for a
	// forwarded frame, which is a subagent's rather than this session's own,
	// and for a reset, which may leave Agent's own fold a no-op (a /clear with
	// nothing accumulated since the last one) while tasks and subs still need
	// their finished rows dropped below.
	tasks, dispatched := f.foldTask(ev, sessionID)
	subs, forwarded := f.foldSub(ev, sessionID)
	reset := ev.Kind == core.KindSessionReset
	if known && now == was && !dispatched && !forwarded && !reset {
		return f, out
	}

	f = f.copy()
	if !known {
		f.order = append(f.order, sessionID)
	}
	f.agents[sessionID] = now
	if dispatched {
		f.tasks[sessionID] = tasks
	}
	if forwarded {
		f.subs[sessionID] = subs
	}
	if reset {
		f.keepRunning(sessionID)
	}
	return f, out
}

// activeForm is the label of the first item a task list marks in progress, and
// "" for a list with none: its activeForm, else its subject (blank ones do not
// count), since claude's CHANGELOG makes activeForm optional (2.1.69). The first
// wins: claude's own tool description says at least one task is in progress at
// all times, and two would be the model contradicting itself rather than a case
// to render.
func activeForm(todos []core.Todo) string {
	for _, t := range todos {
		if t.Status == core.TodoActive {
			return cmp.Or(strings.TrimSpace(t.ActiveForm), strings.TrimSpace(t.Text))
		}
	}
	return ""
}

// withFacts folds what a frame said about the session itself, keeping what it
// did not mention. Every field is last-writer-wins over the frames that name
// it, and a frame naming none returns the agent untouched.
func (a Agent) withFacts(f *core.SessionFacts) Agent {
	if f == nil {
		return a
	}
	if f.Model != "" {
		a.Model = f.Model
	}
	if core.IsEnvCredential(f.KeySource) {
		a.Credential = f.KeySource
	}
	if f.ContextWindow > 0 {
		a.ContextWindow = f.ContextWindow
	}
	if f.ContextTokens > 0 {
		a.ContextTokens = f.ContextTokens
	}
	// Recounted only when the frame carried a roster: a result frame names no
	// servers, so counting unconditionally would zero the warning once per turn
	// - the same trap Model and the window are guarded against just above.
	if len(f.MCPServers) > 0 {
		a.MCPNeedsAuth = needsAuth(f.MCPServers)
	}
	a = a.withCommands(f.SlashCommands).withAgents(f.Agents)
	// Summed, not replaced: every result reports its own turn's output.
	a.Tokens += f.OutputTokens
	// **Replaced within a message and summed across them**, which is the one
	// piece of arithmetic in this feature that is easy to get wrong: the figure
	// is cumulative for the message it belongs to, and a message emits one or
	// more of them. Adding them up reported 250 for a message that produced 150.
	// turnDone carries the messages already finished; see turnMessage.
	if f.TurnOutputTokens > 0 {
		a.turnCur = max(a.turnCur, f.TurnOutputTokens)
		a.TurnTokens = a.turnDone + a.turnCur
	}
	return a
}

// withCommands replaces the advertised set when a frame or a report names a new
// one, and keeps the pointer when the words have not changed so an unchanging
// init costs no copy. Shared by withFacts, off the live init event, and by
// WithStatus, off the report - which is the only route a client that attached
// late has to them, so folding it in both is what keeps the completion menu from
// emptying on a reattach. See rpc.SessionStatus.Commands.
func (a Agent) withCommands(names []string) Agent {
	if len(names) > 0 && !a.advertised.same(names) {
		a.advertised = &commandSet{names: slices.Clone(names)}
	}
	return a
}

// turnMessage closes whatever message was in flight and opens the next.
//
// The boundary is what makes a turn's figure addable at all - without it there
// is no telling one message's cumulative count from the next one's. See
// core.KindMessageStart.
func (a Agent) turnMessage() Agent {
	a.turnDone += a.turnCur
	a.turnCur = 0
	a.TurnTokens = a.turnDone
	return a
}

// runningIn is where a session is now rather than where it started. Every
// reader of Agent.Cwd wants the first - the workspace strip, the banner's path,
// and bangDir, which is where `!cmd` runs. The startup directory is the
// daemon's business (park, unpark, fork) and reaches no surface here.
func runningIn(s rpc.SessionStatus) string {
	if s.Cwd != "" {
		return s.Cwd
	}
	return s.Dir
}

// fold is the filter itself: what one event does to an agent's record, and
// what the room draws for it. Pure, so the room's whole policy is one function
// a table test can drive.
func fold(a Agent, ev core.Event, sessionID string) (Agent, []core.Event) {
	a = a.withFacts(ev.Session)
	switch ev.Kind {
	case core.KindToolUse:
		// What an agent is doing, which is the sidebar's column and never the
		// room's. A subagent's tool call is not the agent's own activity: 26
		// of the corpus's 44 tool calls are a subagent's.
		if ev.Tool != nil && ev.Subagent == nil {
			a.Tool, a.ToolArg = ev.Tool.Name, ev.Tool.Display
			// Kept rather than replaced when a call carries no list: this is
			// what the agent said it was doing, and most of its tool calls are
			// not the one that said it.
			if doing := activeForm(ev.Tool.Todos); doing != "" {
				a.Doing = doing
			}
			a = a.notDone()
			// The native /loop: a recurring CronCreate or a ScheduleWakeup this
			// agent (not a subagent) made. The room draws none of it.
			if ev.Tool.Loop != nil {
				a = a.withLoop(*ev.Tool.Loop)
			}
		}
		return a, nil

	case core.KindToolResult:
		// A granted tool's result is the agent's own turn continuing past a
		// permission (or question) answer, which for an unowed turn flips it
		// blocked→idle - the edge WithStatus wrongly captures a done line on. It
		// closes that window for the length of the granted tool, where waiting
		// for the model's next block would leave the summary up all through a
		// long bash. A subagent's result is not the agent's own turn.
		if ev.Subagent == nil {
			a = a.notDone()
		}
		return a, nil

	case core.KindAssistantText:
		if ev.Subagent != nil || blank(ev.Text) {
			return a, nil
		}
		a.spoke = true
		a.LastLine = lastProseLine(ev.Text)
		a = a.notDone()
		return a, []core.Event{ev}

	case core.KindThinking:
		// The agent's own reasoning is this turn's output the way its prose is,
		// and it lands before the prose - so it forgets a prior turn's done line
		// (thinking deltas are dropped, so no preview covers this). A subagent's
		// is not the agent's turn. The room draws none of it, so no event out.
		if ev.Subagent == nil {
			a = a.notDone()
		}
		return a, nil

	case core.KindUserText:
		// The same question the prompt walk asks of the same frames, so the two
		// cannot come to different answers about whose words they are - see
		// typedByHand in prompts.go.
		if !typedByHand(ev) && ev.Notice != core.NoticeAutoResumed { // Wake's resume is drawn too
			return a, nil
		}
		return a, []core.Event{ev}

	case core.KindCrossSession:
		// A peer's message to this session. It belongs in the room attributed to
		// the sender (observe resolves FromName), not to the receiving agent, so
		// it goes through the same admit an agent's own speech does.
		return a, []core.Event{ev}

	case core.KindPermissionRequest, core.KindRequestWithdrawn:
		// Both go to the room, which promotes them into cards; the agent record
		// keeps no ask id of its own - Cards owns that, seeded from events here
		// and reconciled against the report's rpc.SessionStatus.RequestIDs.
		return a, []core.Event{ev}

	case core.KindTurnEnd:
		// Empty between turns, the same rule Tool keeps: this is what the agent
		// said it was doing *now*, and carried into a later turn it becomes a
		// claim about work that is not happening.
		//
		// TurnTokens goes with them, and it is the whole of what makes it a
		// *turn's* figure rather than a session total arriving more often. The
		// result that ends this turn has already been added to Tokens above, by
		// withFacts, so nothing is lost by clearing it here.
		a.Tool, a.ToolArg, a.Doing = "", "", ""
		a.TurnTokens, a.turnDone, a.turnCur = 0, 0, 0
		spoke := a.spoke
		a.spoke, a.inDM = false, false
		if spoke {
			return a, nil
		}
		return a, []core.Event{{Kind: core.KindTurnEnd, SessionID: sessionID}}

	case core.KindMessageStart:
		// One message of this turn ended and the next began, which is the only
		// thing that makes the counts on the deltas addable. See turnMessage.
		return a.turnMessage(), nil

	case core.KindGoal:
		// The native /goal, folded for the watching client; the report backfills a
		// late attach (WithStatus). The room draws none of it, so no event out.
		if ev.Goal != nil {
			a = a.withGoal(*ev.Goal)
		}
		return a, nil

	case core.KindSystem:
		// workflowroom.go, kept out of this file for the hard max.
		return a, workflowRoomEvent(ev)

	case core.KindSessionReset:
		// /clear. The conversation the totals describe is gone, so the totals
		// go with it - a token count that survived would be a figure for a
		// session the model no longer has, and a context level would be a
		// percentage of a window that has just been emptied. The room still
		// draws the reset itself; this only forgets the accounting.
		//
		// The turn's own figure goes with them and for the same sentence: it
		// describes a turn in a conversation the model no longer has.
		a.Tokens, a.ContextTokens = 0, 0
		a.TurnTokens, a.turnDone, a.turnCur = 0, 0, 0
		return a, nil

	default:
		return a, nil
	}
}

// ForgetTurns drops what this client believed about every turn in flight: the
// tool it was running, the task it named, how much it has produced, and when it
// began.
//
// Called by App.notedGap, the one invalidation both frame-gap producers reach:
// the window's own ring (App.stream) and the daemon's client queue, which reports
// its overflow as a FrameError carrying rpc.Frame.Dropped. Either is the same
// hole, so both forget the same beliefs.
//
// **Only what the stream told it.** fold's KindTurnEnd clears two more - spoke
// and inDM - and neither belongs here, because a gap is no reason to doubt
// either. `dropped` is one counter for the whole fleet, so a frame lost for *any*
// agent lands here for *every* agent:
//
//   - **inDM is not stream-derived at all.** It is set by Fleet.sending the
//     moment the operator presses send in a DM, and cleared the same way for a
//     broadcast. Clearing it on a gap discards a fact this client still knows,
//     and the turn it belongs to may still be running - so the rest of that
//     private turn's prose would go into the room.
//   - **spoke cleared mid-turn draws a second ending.** It is what suppresses
//     the room's finished marker for a turn that already produced words; reset
//     before the real KindTurnEnd arrives, the marker is drawn under prose that
//     plainly finished.
//
// A stale inDM after an ending nobody saw used to be a real residual - a gap
// eats the KindTurnEnd fold clears it on, and this ForgetTurns deliberately does
// not touch it (clearing it mid-turn would leak the rest of a private turn's
// prose into the room). It is closed now not here but at the report's own
// working→idle edge in WithStatus: the report is a gap-robust second observable
// of the same turn-end, so a missed KindTurnEnd no longer holds an agent's next
// turn out of the room. Both gap producers route through notedGap for the mode
// and turn state above; inDM is the report's to reconcile.
//
// **A reset needs a boundary this client saw**, and two things make one
// missable: the inbox drops the oldest frame when a window is too slow to keep
// up, and a reattach comes back onto a daemon that keeps no replay buffer. Miss
// a turn's result *and* the idle report behind it, and the next turn's deltas
// land on top of the last one's - with nothing to correct it until a boundary
// that does arrive.
//
// So a gap forgets instead. It is forgotModes' ruling about the same class of
// thing: a belief that survived the gap is one nothing can confirm. What it
// costs is a working agent reading as having just begun and having produced
// nothing, which is exactly what a client that has just attached shows - and
// turnAge already spells that case out.
func (f Fleet) ForgetTurns() Fleet {
	f = f.copy()
	for id, a := range f.agents {
		a.Tool, a.ToolArg, a.Doing = "", "", ""
		a.TurnTokens, a.turnDone, a.turnCur, a.startedAt = 0, 0, 0, time.Time{}
		a.doneAt, a.turnDur, a.failed, a.watchedStart = time.Time{}, 0, false, false
		f.agents[id] = a
	}
	return f
}

// turnInFlight is whether a state means "this session owes a turn", which is
