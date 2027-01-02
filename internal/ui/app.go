package ui

// The root model: the room, the DMs open beside it, the two sidebars, and the
// only thing in this package that holds a connection. Everything below it
// receives messages and draws.
//
// # What made this a room
//
// One line. daemon.fanOut already broadcasts every session's events to every
// attached client, and apply used to drop the ones whose SessionID was not its
// own. That discard *was* the room: turning it into a fold costs one consumer
// replacing one filter - no daemon change, no new frame kind, no second
// connection. See Fleet, which is the consumer.

import (
	"errors"
	"io"
	"net"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	tea "github.com/charmbracelet/bubbletea"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// noticeHeight is the one row App reserves for the error surface.
	//
	// Reserved unconditionally, and that is the point. Taking the row only
	// when there is something to say would change the panes' height at an
	// arbitrary moment, and SetSize returns the reader to the newest line -
	// so a failure arriving would silently end somebody's scrollback. One row
	// always costs less than that.
	noticeHeight = 1

	// noticePrefix marks the reserved row as a report about Wake rather than
	// something the agent said.
	noticePrefix = "! "

	// pageFraction is the share of the window a page key moves: half, so the
	// reader keeps context on both sides of the jump rather than landing in a
	// screenful of text with nothing recognisable in it.
	pageFraction = 2

	// detachAdvice is what to do about a conversation that cannot continue.
	//
	// An *ended* session is the one thing /resume cannot bring back - stop is
	// the deliberate ending and spec §2 makes it the one there is no way back
	// from - so the honest instruction is still to leave, and the key that
	// leaves is ⌃O. It was ⌃C, which parks now: a sentence naming ⌃C here would
	// send somebody to park a session that has already ended.
	detachAdvice = "⌃O to detach"
)

// errDaemonHungUp is the stream ending with nothing wrong on the wire - the
// daemon exited, or closed this client. It is not a read failure, and it is
// not silence either: every later keystroke goes nowhere, so it is reported.
var errDaemonHungUp = errors.New("the daemon hung up; this session is no longer attached")

// Stream is the daemon's half of an attached connection: the frames read off
// it, and the error that ended them.
//
// It is injected rather than opened here, and that is deliberate twice over.
//
// rpc.ReadFrames starts a goroutine and a scanner that buffers ahead of its
// caller, so calling it inside the tea.Cmd that waits for one frame would mean
// a new goroutine and a fresh 64KB scanner per received event, each abandoned
// after a single receive - an unbounded goroutine leak, plus silent frame loss
// from bytes stranded in the abandoned buffers. One reader, for the life of
// the connection.
//
// And the client must consume rpc.FrameHello before it may spawn anything: a
// dial to a daemon in graceful shutdown succeeds into the listen backlog and
// is never accepted, so the handshake is the only thing that tells an attached
// connection from a connection to a daemon that will never answer. That read
// happens before there is a model, which means the reader cannot belong to
// one. See cmd/wake.
//
// The zero value is a model with no daemon behind it, which renders and sends
// nothing - the shape the unit tests use.
type Stream struct {
	Frames <-chan rpc.Frame
	Errs   <-chan error
}

// Dialer opens a fresh connection to the same daemon and to the session it is
// handed - the attached one now, which a wake after /clear re-keys - and reports it.
//
// It is injected rather than written here, for the reason Stream is: this
// package may not dial. Which socket, whether an unanswering daemon is shutting
// down or crashed, and whether the session still exists are all questions
// cmd/wake already answers (connect() and daemon.Status) - a second hello-or-EOF
// handshake inside a view is exactly the parallel implementation this forbids.
//
// Nil means "no way back": the hang-up is reported and nothing else happens,
// exactly as before - what the unit tests and any un-wired future caller get.
type Dialer func(sessionID string) (net.Conn, Stream, rpc.SessionStatus, *rpc.Status, error)

// eventMsg carries one session event into the Bubble Tea loop, addressed to
// the conversation that is open.
type eventMsg struct{ Event core.Event }

// errMsg carries a transport or session failure into the view.
// Unsent is a failed write's frames from the one that failed on; recall.go
// releases any take-back among them, since nothing will answer it.
type errMsg struct {
	Err    error
	Unsent []rpc.Frame
}

// frameMsg is one frame off the daemon, undecided.
//
// Update decides what a kind means, not the reader. It is the single-frame form
// of streamMsg and folds through the same apply, so the two cannot drift.
type frameMsg struct{ Frame rpc.Frame }

// streamMsg is what the drain goroutine hands the draw loop: every frame that
// arrived while it was busy, how many were lost before them, and the end of the
// stream when it comes.
//
// A batch rather than a frame, and that is a cost decision with a measurement
// behind it. Bubble Tea calls View after every single message and View is a
// fixed ~400µs whatever the transcript holds, so one message per frame meant
// one whole frame drawn per event the fleet produced - at a busy fleet's rate
// that is more than a core spent drawing frames nobody could read. Folding a
// batch draws once for all of them.
type streamMsg struct {
	batch

	// gen identifies the connection this batch came off. A reattach replaces
	// the inbox, and a read still outstanding against the old one must not
	// re-arm the new one - two live reads would each take half the frames.
	gen uint64
}

// reattachedMsg is the connection and fleet report a reattach came back with.
type reattachedMsg struct {
	conn    net.Conn
	stream  Stream
	session rpc.SessionStatus
	fleet   *rpc.Status
}

// App is the root model. It owns the RPC connection; no view below it touches
// a socket or a process.
//
// Its methods take value receivers and return a new App, which is Bubble Tea's
// contract as well as this project's: a branch of Update that returns the
// receiver silently discards whatever it just did.
type App struct {
	conn net.Conn

	// fleet is every agent this client knows about, and the only thing that
	// inspects an event. See fleet.go.
	fleet    Fleet
	daemon   daemonFacts // the last report's daemon and account facts; see report.go
	statusUI StatusView  // /status's view; see statuscmd.go
	usageUI  UsageView   // /usage's view; see usagemenu.go
	prsUI    PRsView     // /prs's view, and the ask ids it has used; see prsmenu.go
	prsSeq   int
	prsStop  string     // the ask a close left running, stopped at Update's seam (takePRsStop)
	corner   corner     // the friend on the usage bar; see friends.go
	stamps   stampStyle // whether a head wears the time, and where its clock is; see stamps.go

	pins pinState // the bar's memory in this window: opened pins, lines drawn; see pinbarapp.go

	// presence is whether the reader is at the window and awayAfter how long with
	// no input makes them away (0 is the default); every room is handed both as
	// lines arrive and at the draw. See presence.go, roomrule.go.
	presence  presence
	awayAfter time.Duration

	// stampSave remembers a change of stamps for the next window; nil keeps nothing.
	stampSave func(on bool, zone string) error

	room       Room
	teamChats  map[string]Room // the team chats open, by pane id; see teamchat.go
	cards      Cards
	roster     Roster
	rosterView rosterView // where the sidebar's window stands; see rosterscroll.go
	groups     Groups

	// picker is the menu Wake draws for a bare /effort or /model; the zero value is none. Beside
	// cards rather than in them: it is Wake's own and appears in no fleet report. See picker.go.
	picker       Picker
	rewind       RewindPicker  // esc esc's own picker, on an idle empty conversation; see rewind.go
	resumePicker ResumePicker  // a bare /resume's own picker, over the composer; see resumepicker.go
	resumeSeq    uint64        // which /resume the walk in flight answers; see resume.go
	workflow     workflowState // the /workflows view and the runs it draws; see workflowview.go
	mcpUI        mcpState      // /mcp's menu and its sign-in; see mcpmenu.go
	help         helpState     // /wake-help's view and the shell usage it lists; see help.go
	jumpPicker   JumpPicker    // ⌃F and /jump: a few letters of a name, ↵ opens the agent; see jumppicker.go
	sideSearch   SideSearch    // the sidebar's search bar: its filter and whether it holds the keys; see sidebarsearch.go
	searchBox    SearchBox     // /search: words to find in any agent's conversation; see searchbox.go
	searchAsk    *searchAsk    // what the box queued for Update's next drain
	searchReqs   uint64        // searches asked, so no two requests share an id
	searchSeq    uint64        // edits made to any search box, so a pause is never taken for another box's

	// rewindAfterRestore is the session whose both just restored its files, until
	// its conversation rewind answers. See rewindmenu.go's restoreReported.
	rewindAfterRestore string

	// completion is the menu under the focused draft: what could finish the
	// word at the cursor. Rebuilt per keystroke, never per frame, and its `@`
	// half is read off this goroutine. See completion.go.
	completion completion

	// dms are the conversations that are open, keyed by session id. A map
	// because multiple DMs open at once is a mode rather than a nice-to-have:
	// thinking *with* two agents is the case the design's amendment named, and
	// the DM a person returns to must still hold what it held.
	//
	// It is one an App copy shares rather than owns, like in, so it is copied on
	// write. Keyed on *DM: a write replaces the pointer, never mutating a value.
	dms map[string]*DM

	// boardDMs holds one rendered conversation per on-screen tile of the tiled
	// board, and boardHistoryAsked records which have a disk-history ask
	// outstanding (how many events each held at ask time - historyArrived's rule).
	// Both are built while board.Up && board.Tiled and dropped whole on close -
	// the board's own lifecycle - and isolated from the pane map (a.dms): App.wants
	// never sees these, so a tile costs nothing where a pane
	// is counted. See boardtranscript.go.
	boardDMs          map[string]*DM
	boardHistoryAsked map[string]int

	// compacting is which sessions are mid-compaction and when each began, so a
	// DM can draw `✻ Compacting conversation…` while it runs. On App and keyed by
	// session id for tails' reason. Folded from two notices; see compacting.go.
	compacting map[string]time.Time

	// retrying is which sessions claude is retrying a request for, and what the
	// last retry said, so the working line can say so. On App beside compacting,
	// for its reason. See apiretry.go.
	retrying map[string]apiRetry

	// askedHistory is which sessions this client has already asked for a
	// transcript, and pendingHistory is the asks Update has not yet written.
	// Both are copied on write for dms' reason. See history.go. subTranscripts
	// is the same for a subagent's own file (subtranscript.go).
	askedHistory   map[string]struct{}
	pendingHistory []string

	// cloudWatched is when the daemon was last told each drawn cloud conversation is being
	// read, replaced whole on every change. See cloudwatch.go.
	cloudWatched   map[string]time.Time
	subTranscripts subTranscripts

	// pendingOlder is the older pages Update has not yet written, and bookmarks
	// are the readers of the conversations this window let go of, by session id.
	// Both copied on write. See dmload.go and dmbookmark.go.
	pendingOlder []historyAsk
	bookmarks    map[string]bookmark

	// grid is which of those conversations are on screen and where. See grid.go.
	grid Grid

	// board is the fleet overview, drawn instead of the grid while up. See
	// board.go.
	board Board

	// focus is the conversation with the keys, "" for the room.
	//
	// One field rather than a pane enum beside an id: with a grid there is no
	// bounded set of panes to enumerate, and two fields saying which pane is
	// live is the disagreement App.withFocus exists to prevent. Every pane in
	// the grid has a composer, so "which one takes a keystroke" is exactly
	// "which conversation".
	focus string

	// windowBlurred is the terminal window lacking the keyboard, as its focus
	// reports say; false until told. See windowfocus.go.
	windowBlurred bool

	// pinger is /ping's: whether it is on, when it last rang, the agents waited
	// on. See ping.go.
	pinger pinger

	// sessionID is the session this client attached to: the one a hang-up
	// reattaches to, and the one whose ending closes its composer. It is not
	// "the session this App is about" - the room is about all of them - which
	// is why apply no longer reads it.
	sessionID string

	// in is the drain: a goroutine filling a bounded buffer that Update reads
	// in batches. It is a pointer, and it is one of the two things in this
	// package a copy of an App shares rather than owns - because there is one
	// connection however many copies of the model exist. See inbox.go for why
	// the drain may not be the goroutine that draws.
	in *inbox

	// gen counts connections. It rises on every reattach so a read still
	// outstanding against the connection that hung up is discarded rather than
	// re-arming the new one.
	gen uint64

	// dial is how this model gets back to its session after the daemon hangs
	// up. Nil disables reattaching entirely.
	dial Dialer

	// sessions is how this model sees the claude sessions on this machine that
	// Wake did not start. Nil means it cannot look, and says so. See adopt.go.
	sessions Sessions

	// adoptOut keeps a stalled machine walk to one goroutine. See adopt.go.
	adoptOut bool

	// reattaching stops a second attempt starting while one is in flight. The
	// stream ends exactly once per connection so this is belt and braces, and
	// it is what makes "reattaching…" a state rather than a message.
	reattaching bool

	// layout is the geometry the panes are currently *laid out* for, and
	// pending is the newest one the terminal has reported or the operator has
	// dragged to. They differ only during a drag: re-wrapping is the expensive
	// thing this model does, so it happens once the drag stops, and until then
	// the frame is drawn at the old wrap and clipped to the new terminal.
	// Height needs no such treatment - it moves a window over lines that are
	// already rendered. See geometry.go.
	layout  Layout
	pending geometry

	// geoGen identifies the newest geometry change, so the timer belonging to
	// an older one is ignored when it lands. One counter, because there is one
	// pending geometry: a window drag and a divider drag are the same change to
	// the same value, and racing two of them is the defect this replaced.
	geoGen uint64

	// dragAt is which divider a drag is in flight on, noDrag for none: the
	// button went down on that divider's column and has not come up. Motion
	// means nothing without it - mouse mode 1002 reports motion whenever a
	// button is held, wherever the pointer is. An index rather than a flag
	// because a grid has one divider per pair of columns.
	dragAt int

	// dragRows says the hand is on a stacked column's rule rather than on the
	// divider right of it. Both are dragAt's column, and only one can be held,
	// so this is which - not a second drag that could race the first.
	dragRows bool

	// sel is the text a drag has taken, selTop the screen row that pane's
	// transcript starts at, selRows how many rows of it are drawn, and
	// selecting whether the button is still down. One selection for the whole
	// app. See mouse.go, which is all four.
	sel          selection
	selTop       int
	selRows      int
	selecting    bool
	cdrag        composerDrag // query-box drag geometry, captured at its start; see composersel.go
	edge         edgeScroll   // a transcript drag held at a pane's edge; see edgescroll.go
	rosterHit    rosterHit    // the roster row resolved at a press, opened on an empty release; see screensel.go
	dragged      agentDrag    // a sidebar agent row held down, and where it is; see agentdrag.go
	afterDragEsc bool         // an alt+esc just ended a drag: a stray mouse report may follow
	upgrade      updateCue    // whether a newer wake is out, and when to ask; see updatecue.go
	clicks       clickRun     // the presses landing on one cell in quick succession; see multiclick.go

	// out is the terminal, for what Wake writes that is not a frame - a copy,
	// the friends' pictures, the title. Nil writes nowhere. See clipboard.go
	// and cmd/wake/output.go.
	out io.Writer

	// clipImage reads the system clipboard's image for ⌃V, nil for the machine's own (a test swaps in a
	// fake); clipReading is a read still out; attached is the image attached last. See imagepaste.go.
	clipImage   clipboardImageReader
	clipReading bool
	attached    imageAttached

	titled string // the title last written to the terminal; see title.go

	fleetNamed func(string) // told each name the fleet is reported under; see fleetname.go

	beating bool   // a heartbeat tick is already scheduled; see beat.go
	beatGen uint64 // the generation of the tick that counts; an older one is stale

	notices noticeState // the notice row's linger and pins; see noticelinger.go
	signIn  signInState // whether claude is signed in, as a pin; see signin.go

	// envNoticed is whether this window has said the fleet runs on an environment
	// credential; see envcredential.go.
	envNoticed bool

	// ended records that the daemon has reported this client's own session
	// gone. It is what stops its composer from accepting messages nothing will
	// ever read, and it latches: a later report cannot un-end a session, and
	// re-reporting the same ending on every subsequent push would be a flood.
	ended bool

	// pendingStarts are the sessions this client has asked the daemon to start
	// and not seen arrive: a fork from /fork, a fresh agent from `/new`. It is how
	// either one opens its own conversation - the session does not exist until
	// the daemon has started it, so each minted id is remembered and the next
	// report that names one is the signal. A member leaves when it arrives and
	// when the daemon refuses it - a refusal is addressed to the *new* session's
	// own id, which is the property daemon.fork's comment is about.
	//
	// A set rather than one slot because two presses are the feature rather
	// than a slip, and one slot lost the first fork. Copied on write, like dms;
	// awaitingStart and startSettled are its only two writers and a
	// guard derives that. **One set for both verbs** and why: starts.go. Each
	// maps to the pane a `/new` was typed in, or "" for a start that has none to
	// remember (a fork, an import, the manager): where the arrival's mention goes.
	pendingStarts map[string]string

	// parking are the sessions this client asked to park and has not yet seen
	// parked. pendingStarts' shape, for pendingStarts' reason - see parkArrived.
	parking  map[string]struct{}
	quitting map[string]struct{} // asked to /quit, not yet ended; departedQuit (quit.go) drops each from the fleet on the confirming report
	// teamParks files each park a team verb asked for under its team, so the
	// reports confirm the team once (teamverbs.go).
	teamParks map[string]string

	// queued is what claude has queued for each agent and not yet taken up (and a
	// held /rename), inflight the Wake messages it has started and not finished,
	// and recalls a take-back or send-now waiting on claude. Per window,
	// copy-on-write like quitting. See queue.go and recall.go.
	queued   map[string][]queuedMsg
	inflight map[string]map[string]bool
	recalls  map[string]recall
	// queueSeq stamps each message enqueued, so lines queued at different agents
	// come back in the order they were sent (recallchat.go).
	queueSeq uint64

	// held is what main chat and a team's chat sent that claude has not read yet,
	// by send: its line waits in a pin and is not in the chat (roomqueue.go).
	// Copy-on-write like queued.
	held map[string]heldLine

	// authFailed are sessions whose last turn failed on the API - an expired
	// login, a rejected key, an overload (core.KindAPIError). observe marks each
	// instead of letting the error render as agent speech; /reauth (reauth.go)
	// restarts them in place. Copy-on-write, like quitting. A token expires for
	// the whole fleet at once, so this is usually several ids together.
	authFailed map[string]struct{}

	// authFailRetries counts a session's consecutive 401 api_retry events, so
	// Wake auto-parks it once a dead OAuth token is clearly not a blip
	// (authRetryParkAttempt) - ending Claude Code's ~5-min retry hang - while a
	// single 401 that recovers on a later attempt never parks. Copy-on-write like
	// authFailed; cleared with the mark on recovery, a wake, or /reauth.
	authFailRetries map[string]int
	recovery        recoveryState // parked for a failing API and owed a wake; see apirecover.go

	// roomAsked is every (agentID, requestID) the room has already announced a
	// permission ask for, so a re-delivered ask - the daemon replaying at attach
	// one this client also got live - does not draw a second "needs you". A
	// Cards.Reconcile stand-in (built from a report's RequestIDs) never enters
	// it, since only a real room append records here; that is what keeps the
	// canonical reattach announcing once rather than nought. Reconciled against
	// each report by pruneRoomAsked, the way Cards is, so it stays bounded to the
	// fleet's outstanding asks. See observe.go.
	roomAsked map[[2]string]struct{}

	// drawnSends are the SendMessage calls main chat drew whose result has not come
	// back, so a refusal can be said under the line. See sendfailed.go.
	drawnSends []drawnSend

	// waking: asked to wake, not yet seen back. See wakeArrived.
	waking map[string]struct{}

	// movedTo is where an agent a wake re-keyed went, by the id it was filed under:
	// what names the old id (a history reply asked for before the wake) follows it.
	// Copy-on-write; see movedOnto.
	movedTo map[string]string

	// modes is the permission mode this client believes each session is in,
	// written only by what the daemon reported - a receipt, or a turn's init.
	// Never by the keystroke that asked. Absent means the spawn mode. See
	// mode.go, which is the whole argument.
	modes map[string]string

	// asking is the mode this client last *requested* per session and has not
	// been answered about. A different question from modes, and deliberately a
	// different field: one is what the session is in, the other is what was
	// asked for. Only the cycle reads it. See mode.go's cyclingFrom.
	asking map[string]string

	// quit is ⌃Q: what it asked for, and what the daemon said back. park.go is
	// the whole of why it is a wait rather than a flag, and what may settle
	// one; nothing about it belongs in this file's line count.
	quit parkAll

	// mention is what a leading @name means, and its zero value is the cheap
	// reading. mention.go is the whole of why it is a mode and what it may not
	// touch; nothing about it belongs in this file's line count.
	mention MentionMode

	// messaged is the session ids of the agents this window has messaged, newest
	// first and each once: set by withMessaged and rekeyed, read by addressees.
	messaged []string

	// detachArmed is a ⌃O pressed once and not yet confirmed. detach.go is why
	// leaving takes two, and App.disarmed takes this back with the card's arm.
	detachArmed bool

	// escArmed is whether the next ⎋ clears the draft or opens the rewind
	// picker, rather than stopping the turn again. See escape.go.
	escArmed bool

	// quitArmed is a ⌃Q pressed once and not yet confirmed. park.go is why the
	// fleet park takes two presses now, and App.disarmed takes this back with the
	// other arms. Removing ⌃Q from the emergency kill-switch is the matching half
	// - see cmd/wake/killswitch.go.
	quitArmed bool

	// roomAsk is the room's own history ledger, which is not the DM's. See
	// roomhistory.go.
	roomAsk roomAsk
}

// NewRoomApp returns the root model: a room over the whole fleet, seeded with
// the report this client already holds.
//
// conn is written to and never read from - stream is the read side, opened
// once by whoever performed the handshake. Both may be zero, which gives a
// model that renders and does nothing else.
//
// seed is the fleet report the caller already has: the spawn's own confirmation
// carries every session, and a reattach fetched one on the way in, so the room
// opens with a roster rather than with an empty one that fills in over the next
// thirty seconds. Nil is legitimate and means "wait for the first push".
//
// The drain starts here rather than in Init, and the difference is not
// cosmetic: rpc.ReadFrames is already running by the time this is called, and
// every moment between the handshake and Bubble Tea's first message is a moment
// in which the daemon is writing to a socket nobody is reading. Init runs after
// the terminal handshake, which is not a bounded amount of time.
func NewRoomApp(conn net.Conn, stream Stream, seed *rpc.Status) App {
	a := App{
		conn:   conn,
		fleet:  NewFleet().WithStatus(seed),
		room:   NewRoom(),
		dms:    map[string]*DM{},
		grid:   NewGrid(),
		dragAt: noDrag,
		// The right sidebar starts open - what the room is for, who is there and
		// what they are doing; Layout hides it by width anyway. The left
		// workspaces sidebar (ShowGroups) is hidden for now - kept in the code
		// (groups.go, Regions) but never enabled and with no ⌃G. See groups.go.
		layout: Layout{ShowRoster: true},
	}
	// A blocked agent in the seed is answerable immediately rather than after
	// the next push: the report carries a request id for exactly the client
	// that was not there when the ask went past.
	a.cards = a.cards.Reconcile(seed)
	a.daemon = a.daemon.with(seed)
	if seed != nil { // the seed is this window's first report: what it holds is no news to ping
		a.pinger.seen = true
	}
	// The room over a fleet that has been talking since before this window
	// existed opens with nothing in it. This is where it asks; see
	// roomhistory.go for the other moment and for why there are only two.
	a = a.askRoomHistory(liveSessions(seed)...)
	if stream.Frames != nil {
		a.in = newInbox()
		go a.in.pump(stream)
	}
	return a.withFleetName(seed).retarget()
}

// WithOpenDM opens a conversation with one agent beside the room and makes it
// this client's own session - the one a hang-up reattaches to.
//
// `wake` and `wake attach` both land here: they spawned or resolved exactly one
// session, and that conversation is what the operator asked for. The room is
// beside it rather than instead of it.
func (a App) WithOpenDM(sessionID, name string) App {
	if sessionID == "" {
		return a
	}
	a.sessionID = sessionID
	return a.openDMWith(sessionID, name)
}

// WithDialer returns an App that reattaches after a hang-up. Without one, a
// hang-up is reported and the conversation is over - which is what it was.
func (a App) WithDialer(d Dialer) App { a.dial = d; return a }

// Init starts the read loop and the cursor.
//
// The blink is scheduled here because Composer focuses itself in its
// constructor and has no Init of its own to return the command from; without
// this the cursor is drawn once and never moves again.
func (a App) Init() tea.Cmd {
	return tea.Batch(textarea.Blink, a.listen(), a.transmitFriends(), a.checkSignIn())
}

// listen waits for the drain to have something and takes everything it has.
//
// One read outstanding at a time, re-armed by Update. It never blocks Update:
// the wait happens on the tea.Cmd's own goroutine, and the frames it collects
// were taken off the socket by the pump long before this ran.
func (a App) listen() tea.Cmd {
	in, gen := a.in, a.gen
	if in == nil {
		return nil
	}
	return func() tea.Msg {
		<-in.ready
		return streamMsg{batch: in.take(takeLimit), gen: gen}
	}
}

// streamEnd is why the daemon's stream ended.
func streamEnd(errs <-chan error) error {
	if errs == nil {
		return errDaemonHungUp
	}
	if err := <-errs; err != nil {
		return err
	}
	return errDaemonHungUp
}

// apply folds one frame into the model.
//
// # The discard that was the room
//
// Every session's events reach every attached client - that is what makes a
// reattaching TUI join the stream mid-conversation - and this used to drop the
// ones whose SessionID was not its own. Nothing new crosses the socket to make
// a group chat: one consumer replaces one filter, and Fleet.Observe is that
// consumer. It updates the record the right sidebar draws, the counts the left
// sidebar draws, and it returns the events the room draws - one pass, so the
// three cannot disagree about what arrived.
//
// The frame's SessionID is the id Wake spawned under and is the right one to
// attribute by: an event's own id changes under the session after a /clear, and
// the frame's does not.
func (a App) apply(f rpc.Frame) App {
	switch f.Kind {
	case rpc.FrameEvent:
		if f.Event == nil {
			return a
		}
		return a.observe(f.SessionID, *f.Event)

	case rpc.FrameHistoryReply:
		f.Events = a.withManagerPeers(f.Events) // the manager's words, not the operator's (managersend.go)
		return a.historyArrived(f)
	case rpc.FrameRoomHistoryReply:
		return a.roomHistoryArrived(f)
	case rpc.FrameRewindTargetsReply:
		return a.rewindTargetsArrived(f)
	case rpc.FramePeersReply:
		return a.peersArrived(f)
	case rpc.FrameCommandNotesReply:
		return a.commandNotesArrived(f)
	case rpc.FrameSearchReply:
		return a.searchArrived(f)
	case rpc.FrameUsageReply:
		return a.usageArrived(f)
	case rpc.FramePRStatusReply:
		return a.prsArrived(f)
	case rpc.FrameSubagentReply:
		return a.subagentArrived(f)
	case rpc.FrameWorkflowsReply, rpc.FrameWorkflowAgentReply, rpc.FrameWorkflowSaved:
		return a.workflowReplied(f)

	case rpc.FrameError:
		// The daemon's own queue overflowed: it dropped frames for this client
		// and says so with a typed count. That is the same hole the window's ring
		// produces one layer up, so it routes through the one invalidation rather
		// than being recognised by the daemon's sentence - the text-matching
		// client.go's gapNotice already complains two other callers do. See
		// notedGap. (This frame carries no SessionID, so nothing below is owed it.)
		if f.Dropped > 0 {
			return a.notedGap(f.Dropped)
		}
		if next, ok := a.commandNotesRefused(f); ok {
			return next
		}
		a = a.olderAbandoned(f.SessionID).landingAbandoned(f.SessionID).searchRefused(f) // a refused read is a page that will not come

		// A refused spawn arrives this way rather than as a dropped connection, so a client that
		// ignored these would show an empty conversation for a session that never started.
		//
		// Every one of them is reported now, not only this client's own. A DM filtered these because it
		// was 1:1 and another agent's failure was somebody else's window; the room is every agent, so an
		// error about any of them is about something on this screen.
		// If this refusal names a fork, stop waiting for a conversation that
		// will never arrive - most often because the parent is mid-turn. Keyed
		// on the id and nothing else: an error about *another* agent must leave
		// the wait alone, or one unrelated crash while a fork is starting
		// cancels it and the fork then opens nothing. startSettled is a no-op
		// for an id nothing is waiting on, which is most error frames.
		//
		// The text says when it could be forked instead; that is the daemon's
		// sentence and it is reported below unchanged.
		a = a.startSettled(f.SessionID).mcpRefused(f.SessionID, f.Text).wakeRefused(f.SessionID).resumeRefused(f.SessionID).rewindRefused(f.SessionID)
		// A refusal of a mode request is its answer: the step asked for did not happen, so
		// the next ⇧⇥ asks for it again and does not cycle past it (answered is a no-op
		// for a session with nothing unanswered).
		a = a.answered(f.SessionID)
		notice.Report("%s", a.errorText(f))
		return a

	case rpc.FrameStatusPush, rpc.FrameStatusReply:
		return a.applyStatus(f.Status).parkAllTaken(f.Kind)

	case rpc.FrameHello:
		// Consumed before this model existed - whoever opened the connection
		// had to see it to know the connection was accepted at all.
		return a

	default:
		// Not silence: the daemon and this binary ship together, so a kind
		// this build does not know is a version skew worth seeing once.
		notice.Report("the daemon sent a frame this build does not understand: %q", f.Kind)
		return a
	}
}
