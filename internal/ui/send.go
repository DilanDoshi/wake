package ui

// Sending: where a draft goes, and how many turns that costs.
//
// # Everything this file writes goes out as one command
//
// bubbletea runs every tea.Cmd on its own goroutine, and rpc's write lock is
// process-wide and held across the socket write. So a broadcast built as N
// commands would be thirty goroutines queueing on one lock for one keystroke,
// with the UI still echoing messages that are going nowhere. write takes the
// frames rather than a frame, and there is one place for that to be true.

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/google/uuid"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/notice"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// sendFailed and interruptFailed name the write that could not happen, so
	// the notice row says which key was pressed rather than only what the
	// socket said about it.
	sendFailed      = "sending that message"
	interruptFailed = "interrupting that turn"
	answerFailed    = "answering that request"

	// escDismissReason is what the model is told when esc dismisses a question.
	// esc on a question is a deny rather than an interrupt (see interrupt), so
	// this reaches the model verbatim as the tool result the way any refusal
	// does - a blank one reads as a tool that failed for no reason.
	escDismissReason = "the operator dismissed this question without answering"

	// NoAddressee is what the room says about a draft addressed to nobody. It
	// is a refusal rather than a guess: with thirty agents listening, inventing
	// a recipient is the misroute core.Route.Resolved exists to prevent.
	//
	// It names the verb that removes the refusal, which is the legend rule read
	// into a sentence: an operator who is told only that the room will not guess
	// has no way to learn that there is a thing whose whole job is being the
	// answer.
	//
	// **It named `wake manager` until /manager shipped, and the change is the
	// rung-7 rule getting cheaper rather than being dropped.** A shell verb is a
	// claim about a part of the build this package never reads, which is why
	// cmd/wake grew a scan holding every `wake <verb>` any sentence in here
	// offers to the verbs it actually dispatches. This names a command in *this*
	// package instead, built from managerVerb rather than spelled - so a
	// sentence that outlived its command is a compile error rather than a check.
	// It stays exported because the room is not the only thing that reads it.
	NoAddressee = "address this with @name, or @all - this chat does not guess who you meant. " + managerVerb + " starts the manager, and an unaddressed message then goes to it"

	// managerParked is the same refusal when the manager exists and is parked.
	//
	// A second sentence rather than a widening of the one above, for
	// parkedAdvice's reason: NoAddressee's remedy used to be **wrong** here. The
	// name is still claimed, so `wake manager` failed - and it failed saying "a
	// manager is already running; @manager reaches it", which is false on both
	// clauses. Each sentence sent the operator to the other and neither named
	// the verb that works. That is the loop `wake attach`'s parked refusal was
	// rewritten for in Phase 3, arriving in two sentences written after the
	// lesson was recorded.
	//
	// **Both sentences name `/manager` now, and that is what ends the loop
	// rather than merely correcting it.** They still differ, because they are
	// about different states - one manager is missing and one is parked, which
	// is the difference between a spawn and a wake - but the *remedy* no longer
	// does, so a refusal that picked the wrong sentence would no longer send
	// anybody to a command that would be refused. `/resume manager` still works
	// and is no longer advertised: it is the general verb, and this is the one
	// word that is right in every state.
	managerParked = "the manager is parked, so this chat has no default addressee. " + managerVerb +
		" brings it back, or address this with @name or @all"

	// noneListening is a broadcast with nobody live to receive it. A different
	// sentence, because core.Resolve produces an empty target list for both and
	// telling somebody who typed @all to address it with @all is advice about a
	// thing they already did.
	noneListening = "nobody is listening: every agent has ended, or none has started"

	// endedAdvice is a message with nowhere to go.
	endedAdvice = "this session has ended, so nothing more can be sent to it. " + detachAdvice

	// parkedAdvice is a message to a conversation that is one command from
	// coming back. It is a second sentence beside endedAdvice rather than a
	// widening of it: an ended session is over and a parked one is waiting, and
	// the difference between those two is a verb the operator can type.
	parkedAdvice = "%s%s is parked. " + resumeVerb + " %s brings it back."

	// noInterruptTarget is ⎋ with no agent in front of it. ⎋ stops one agent's
	// turn; the room is not one agent, and stopping the whole fleet is not what
	// anybody pressing it meant.
	noInterruptTarget = "esc stops one agent's turn. " + noPaneAdvice

	// interruptedFormat says whose turn was stopped, and it is said only from
	// the room. A DM names its agent in its own header, so success there is
	// silent - but in the room the target is whoever the roster cursor is on,
	// which closeDM does not clear, so it can be an agent chosen by a selection
	// the operator made some time ago. A key that stops work somewhere the eye
	// is not resting has to say where.
	interruptedFormat = "stopped %s%s's turn"
)

// submit sends the focused draft; now is send-now (⌃]), which hurries it past a
// working agent's tool calls rather than leaving it for the next boundary.
//
// # The single-source rule
//
// A sent message must appear either as a frame the transcript replayed or as a
// local echo, never both, and Wake owns which. It is the local echo, because
// today it is the only one that exists: core.Session's argv does not carry
// --replay-user-messages, so nothing comes back for the user's own turn, and
// without an echo a person's message is invisible in their own conversation the
// moment they press enter.
//
// Neither pane de-duplicates - both draw exactly what they are handed - so
// whoever adds that flag has to delete these echoes in the same change. What
// the flag emits has never been recorded, which is precisely why the
// authoritative half is the one Wake can see.
func (a App) submit(now bool) (tea.Model, tea.Cmd) {
	text := a.composer().Value()
	// Attachments still referenced by a chip in the draft. A blank draft has no
	// chips, so it also has no images - the empty guard below stays honest.
	images := a.composer().Images()
	if strings.TrimSpace(text) == "" {
		return a, nil
	}
	// Every send of a draft passes here, so a draft a card's page has scrolled out
	// of view is brought back and not sent: the next ↵ is the one that sends.
	if a.boxAway(a.focus) {
		return a.pageHome(a.focus), nil
	}
	// A bang is a local command, not a message, and it is asked before
	// anything else: `!ls` is addressed to nobody, and a session that has
	// ended is still a session somebody wants to run `!git status` in.
	if a, cmd, ok := a.bang(text); ok {
		return a, cmd
	}
	// A slash command is addressed to Wake, exactly as a bang is - and for the
	// same reason it is asked before the ended check: `/resume` is the one
	// thing you type into a conversation whose agent is not running.
	if a, cmd, ok := a.slash(text); ok {
		return a, cmd
	}
	if !a.inRoom() {
		return a.sendDM(text, images, now)
	}
	return a.sendRoom(text, images, now)
}

// sendDM writes one message to the one agent a DM is with. There is nothing to
// route: the pane names its recipient in its own header.
func (a App) sendDM(text string, images []core.ImageBlock, now bool) (tea.Model, tea.Cmd) {
	if a.parkedAgent(a.focus) {
		// Above the ended arm, because a parked session is an ended one from
		// every angle below the daemon and would otherwise be answered with
		// "nothing more can be sent to it" - which is wrong by one command.
		//
		// The draft is kept, for endedAdvice's reason - and here it is worth
		// more, because the thing to do next is one command and then send it.
		notice.Report(parkedAdvice, agentPrefix, a.agentName(a.focus), a.agentName(a.focus))
		return a, nil
	}
	if a.endedAgent(a.focus) {
		// The draft is kept rather than cleared: there is nothing to send it
		// to, and clearing it would destroy what someone just typed on top of
		// telling them it went nowhere.
		notice.Report("%s", endedAdvice)
		return a, nil
	}
	// After the refusals and before the send: a configure command needs a
	// session that can receive text, and the two arms above are the two ways
	// there is not one. The pane names its own recipient, so there is nothing
	// to resolve.
	if next, cmd, ok := a.configure([]string{a.focus}, text); ok {
		return next, cmd
	}
	id := a.focus
	a = a.withMessaged(id)
	// A message typed while this agent is busy is written now, stamped so its
	// lifecycle can be tracked, and pinned until claude takes it up (queue.go).
	// The echo keeps the chips (image markers and all); the wire text has them
	// stripped and their images ride beside it.
	//
	// A `/rename bob` is claude's own word, so the router leaves it a message -
	// and Wake mirrors it onto its own handle, so the roster and claude's title
	// do not drift (renameMirror). The mirror goes with its passthrough: held
	// with it, or sequenced just ahead of it, never batched - the daemon must
	// read it first (renamesync.go), and park.go is the precedent.
	msg := newQueued(uuid.NewString(), a.composer().WireText(text), text, images, false)
	msg.rename = a.renameMirror(text)
	if a.shouldQueue(id) {
		var frames []rpc.Frame
		a, frames = a.toBusy(id, msg, now)
		a = a.clearDraft()
		if len(frames) == 0 {
			return a, nil
		}
		return a, a.write(sendFailed, frames...)
	}
	a = a.clearDraft().markSent(id, msg)
	return a, tea.Sequence(a.mirrorNow(id, msg.rename), a.write(sendFailed, sendFrame(id, msg)))
}

// sendRoom routes a draft the way §7 says: a leading @name that matches a live
// agent, @all for everybody, and nothing else addressed at all.
//
// The echo goes in once however many agents the message went to. One broadcast
// is one thing you said, and thirty copies of it would be the room reporting
// its own postage.
// teamCommandRefused is said when a Wake target-command is aimed at a team,
// which the per-agent bridge cannot fan out - see the ruling in sendRoom.
const teamCommandRefused = "/%s can't fan out to @%s — it is per-agent; send it to one member instead"

func (a App) sendRoom(text string, images []core.ImageBlock, now bool) (tea.Model, tea.Cmd) {
	// The room's own commands first: a bare /clear is this room's, addressed to
	// nobody, so it is asked before there is anybody to route to.
	if next, cmd, ok := a.roomCommand(text); ok {
		return next, cmd
	}
	// The manager is the default addressee when there is one, and nothing is
	// when there is not - never whichever agent this window happens to have
	// attached, which is the misroute Route.Resolved exists to prevent.
	//
	// Through App.route rather than core.Resolve, because mention mode decides
	// what a leading @name means and the composer has already drawn that
	// answer. Two callers of the router would be two answers to one question,
	// with the promise on screen and the turns on the wire free to disagree.
	//
	// Routed on the chip-stripped text, not the raw draft: a leading `[Image
	// #1]` chip would otherwise sit before an `@name` and defeat leadingMention,
	// silently sending a drop-then-mention to the manager instead of the named
	// agent. WireText also produces the wire body, so what routes and what sends
	// are one string - r.Text below is already chip-free.
	chat, typed := a.roomAt(a.focus).chat, a.composer().WireText(text)
	wire, empty := a.teamLineOf(chat, typed)
	if empty {
		// Never past the router: core.Resolve sends a team nobody is running on to
		// the manager, as the words typed here for the team.
		a.reportEmptyChat(chat)
		return a, nil
	}
	r := a.route(wire)
	// A mention with nothing after it says nothing: held as typed, so the draft can
	// be finished. No echo, no write, no notice - as ↵ on a blank draft (submit).
	if r.blank(wire, len(images)) {
		return a, nil
	}
	// `@who !cmd` is a bang aimed at who (bangapp.go), never the literal text.
	if next, cmd, ok := a.roomBang(r, wire); ok {
		return next, cmd
	}
	if next, cmd, ok := a.mentionedTarget(r, wire); ok {
		return next, cmd
	}
	if len(r.Targets) == 0 {
		switch {
		case r.Broadcast:
			notice.Report("%s", noneListening)
		case a.hasParkedManager():
			// Before the general refusal, because the general one's remedy is
			// wrong here: the name is still claimed, so `wake manager` fails.
			notice.Report("%s", managerParked)
		default:
			notice.Report("%s", NoAddressee)
		}
		return a, nil
	}
	// After the no-targets refusals above, so a picker is only ever opened over
	// something it can be confirmed against. It reads the *knob* route: a slash
	// command is already direct (route never widens one), and a bare `@thea
	// /model` in open mode aims the picker at thea alone rather than the fleet.
	if cr := r.configureRoute(); len(cr.Targets) > 0 {
		if next, cmd, ok := a.configure(cr.Targets, cr.Text); ok {
			return next.aimed(r, wire, cr.Text), cmd
		}
	}
	// A team fan-out carries claude's own command as an explicit N-way send
	// (`@backend /compact` reaches every member), but a Wake target-command must
	// not: `@backend /color` would reach N claude processes as the literal text,
	// because the single-agent bridge below is gated on r.mentioned, which a team
	// route is not. Refuse it and name the per-agent form. (`@all` has the same
	// hole; a team does not inherit it.) /park, /pause and /quit take a team
	// themselves, so theirs folds into `/park @backend` - the exception, decisions.md
	// (2026-11-09, 2026-12-19); /quit's still asks before it stops anybody.
	if r.Team != "" {
		if word, ok := leadingRoomTargetCommand(r.Text); ok {
			if _, team := teamTargetCommands[word]; team {
				next, cmd, _ := a.mentionCommand(r.Resolved, r.Text)
				return next, cmd
			}
			notice.Report(teamCommandRefused, word, r.Resolved)
			return a, nil
		}
	}
	// A room mention can also aim a Wake target-command: `@thea /color green` is
	// `/color @thea green`. Gated on r.mentioned - a leading @name that resolved
	// to a live fleet member, the one route mention mode decides - so it fires for
	// exactly the single agent the command can act on. @all is a broadcast and the
	// manager is the service rather than a mention, so both fall through to an
	// ordinary send. The knob route (configureRoute) so the command aims at the
	// one named.
	if r.mentioned {
		if next, cmd, ok := a.mentionCommand(r.Resolved, r.configureRoute().Text); ok {
			return next, cmd
		}
	}
	a = a.clearDraft().withMessaged(r.messaged(wire))
	// A hurry takes its targets' queues back and writes them again with the draft, so
	// the lines they held enter the chat first, in the order sent - asked before
	// roomSends marks those messages as being recalled, which a recall cannot repeat.
	if now && !leadingCommand(r.Text) {
		a = a.releaseHeldBy(r.Targets)
	}
	since := a.queueSeq // what this send queues is what is newer than this
	a, frames, mirror := a.roomSends(r, text, images, now)
	// Echoed as it was typed, mention and all: the room is the record of who you
	// said it to, chips included, while the agents get r.Text - already routed
	// off the chip-stripped draft above, so it carries the images' words and not
	// their markers.
	//
	// The echo is stamped with the thread a lone direct @name or @team
	// addressed, or else the sessions it reached (the manager, by @manager or
	// as the default addressee; every agent, for @all or open mode, which widen
	// the message and not the view), so the view filter can tell it from a turn
	// aimed elsewhere, and an agent that appears afterwards does not show a
	// broadcast it never read. It always draws in the channel it was typed in.
	to := r.sentTo()
	echo := core.Event{Kind: core.KindUserText, Text: text}
	told := echo // what every other room records of a line typed in a team's chat: whose it was
	if wire != typed {
		told.Text = agentPrefix + chat + " " + text
	}
	sentIn := a.roomAt(a.focus).channel // where it was typed, kept with a held line: focus may move before it is read
	// Drawn now, or - when every agent it reached has it queued at claude - held
	// in the chat's pin until the first of them reads it (roomqueue.go). Either way
	// it is drawn by echoInRooms, the one place a line enters the chats.
	a = a.sendLine(heldLine{text: text, pane: a.focus, echo: echo, told: told, to: to, sentIn: sentIn, chat: chat}, len(r.Targets), since, now)
	if !r.Broadcast { // after withRoom, whose trim notice would otherwise replace it
		a.noteOutside(to, r.Resolved)
	}
	return a, tea.Sequence(mirror, a.write(sendFailed, frames...)) // the mirror first, as in sendDM
}

// roomSends takes a routed room message to each target, returning the frames
// for the free ones and the `/rename` mirror when its target takes it now.
//
// `@who /rename bob` is claude's own word, so it passes through to the agent
// like any message - and Wake mirrors it onto its handle for who, the room
// half of renameMirror's focused case, the mirror going with who's passthrough
// as sendDM's does - and onto the manager, which the room reaches as the service
// rather than a mention, so `@manager /rename ops` (or an unaddressed one) moves
// its name too. "" for every other draft, so an ordinary broadcast is still one
// command. See renameMirrorFor.
//
// r.mode is MentionDirect for any slash command now - route never widens a
// knob - so `@who /rename bob` reaches who alone and the mirror moves who's
// handle beside it, whatever the mention mode. A plain `@who hello` in open
// mode is MentionOpen and takes no mirror, which is right: it is a broadcast
// keeping the @name in the text, and no agent gets a leading /rename.
//
// A busy target is written the broadcast too and pins it until claude takes it
// up (queue.go), fromRoom so its held-DM echo reads `from chat`; send-now
// hurries it (recall.go). The room's own line is drawn by the caller regardless -
// you said it once, whoever is busy - and only the free targets are echoed to
// their DMs here; each frame carries its own stamped uuid.
func (a App) roomSends(r roomRoute, text string, images []core.ImageBlock, now bool) (App, []rpc.Frame, tea.Cmd) {
	var mirrorID, mirror string
	var who string
	switch svc := a.service(); {
	case r.mentioned && r.mode == MentionDirect:
		who = r.Resolved
	case svc.ID != "" && len(r.Targets) == 1 && r.Targets[0] == svc.ID:
		who = svc.Name // the manager is the service, no mention, but its /rename moves its name too
	}
	if who != "" {
		mirrorID, mirror = a.renameMirrorFor(who, r.configureRoute().Text)
	}
	var frames []rpc.Frame
	var mirrorNow tea.Cmd
	// One send for every target, so the restore can draw it once; marked direct
	// (a lone @name), a team's or solo (one session), which is what a restore
	// addresses a turn by.
	send := newRoomSend(r.mentioned && r.mode == MentionDirect && len(r.Targets) > 0 || r.viaService)
	if r.Team != "" {
		send = send.ForTeam()
	}
	if len(r.Targets) == 1 {
		send = send.ForSolo()
	}
	for _, id := range r.Targets {
		msg := newQueued(send.ID(), r.Text, text, images, true)
		msg.pane = a.focus
		if id == mirrorID {
			msg.rename = mirror
		}
		if a.shouldQueue(id) {
			var busy []rpc.Frame
			a, busy = a.toBusy(id, msg, now)
			frames = append(frames, busy...)
			continue
		}
		a = a.markSent(id, msg)
		if msg.rename != "" {
			mirrorNow = a.mirrorNow(id, msg.rename)
		}
		frames = append(frames, sendFrame(id, msg))
	}
	return a, frames, mirrorNow
}

// toBusy sends one message to a busy agent: hurried for a send-now (a command
// still waits its turn), queued otherwise.
func (a App) toBusy(id string, msg queuedMsg, now bool) (App, []rpc.Frame) {
	if now && !leadingCommand(msg.wire) {
		return a.hurry(id, msg)
	}
	return a.queue(id, msg)
}

// clearDraft empties the focused composer, re-reads where ↵ would now send, and
// closes the menu, so a send or ⎋⎋ ends its opening. An empty draft's menu is
// the closed one; see completion.carried for why this is not recompleted.
func (a App) clearDraft() App {
	a = a.withComposer(a.composer().Reset()).retarget()
	a.completion = completion{pane: a.focus}.carried(a.completion)
	return a
}

// retarget recomputes the room composer's target line.
//
// It runs on the two things that can change the answer and on nothing else: a
// keystroke, which is what turns "hello" into "@all hello", and a fleet report,
// which is what turns "@john" from a word into an agent. Running it per drawn
// frame instead would be work per frame that is already work per change, which
// the non-negotiables forbid - and running it per *event* would be a fleet-wide
// name scan for every line thirty agents produce.
//
// Only the room's. A DM has one recipient and its header names them.
func (a App) retarget() App {
	a = a.retargeted("")
	for id := range a.teamChats {
		a = a.retargeted(id)
	}
	return a
}

// retargeted is one group chat's target line, for the draft in its own composer:
// a team chat's plain line is routed as a line to its team (teamLineOf), as it is sent.
func (a App) retargeted(id string) App {
	room := a.roomAt(id)
	draft := room.Composer().Value()
	prev := room.filter()
	if strings.TrimSpace(draft) == "" {
		target, turns := roomRoute{}, 0
		if room.chat != "" { // a plain line here is the team's, and the box says so
			target, turns = roomRoute{Route: core.Route{Team: room.chat, Resolved: room.chat}}, len(a.teamLive(room.chat))
		}
		room = room.WithComposer(room.Composer().WithTarget(target, turns)).WithFocus("", "")
		return a.withRoomAt(id, room).withRoomBar(id).clearedSelIn(id, prev)
	}
	// Routed on the chip-stripped text so the preview matches sendRoom: a leading
	// chip must not hide the `@name` behind it. The empty check stays on the raw
	// draft, so an image-only draft (chip, no words) still previews its default
	// addressee rather than reading as nothing typed.
	wire, empty := a.teamLineOf(room.chat, room.Composer().WireText(draft))
	r := a.route(wire)
	turns := len(r.Targets)
	if empty { // the send is refused: the line says whose it is and that nobody is there
		r, turns = roomRoute{Route: core.Route{Team: room.chat, Resolved: room.chat}}, 0
	}
	room = room.WithComposer(room.Composer().WithTarget(r, turns))
	// A lone direct @name narrows the view to that agent, a lone @team to its
	// live members. Open mode is a broadcast (it widens the message, not the
	// view), and @all/@manager/no mention are neither - none of them narrow.
	focusID, focusName := r.thread(), r.Team
	if r.Team == "" && focusID != "" {
		ag, ok := a.fleet.Agent(focusID)
		if !ok {
			focusID = ""
		}
		focusName = ag.Name
	}
	if room.chat != "" && r.Team == room.chat { // a chat is already its team: naming it narrows nothing
		focusID, focusName = "", ""
	}
	return a.withRoomAt(id, room.WithFocus(focusID, focusName)).withRoomBar(id).clearedSelIn(id, prev)
}

// withRoomBar refreshes a group chat's info bar for the agent its composer is
// addressing: the lone @name it has narrowed to (room.focus; a team of one is
// its member, a larger team no one), or the manager when the room has narrowed to
// none - a team chat has no default agent and draws none. A zero Agent draws no
// bar, which is how an empty room is spelled. Cached on the room via Room.withBar,
// so calling it on every retarget and resize is a key comparison rather than a
// filesystem read.
func (a App) withRoomBar(id string) App {
	room := a.roomAt(id)
	agentID := room.focus
	if agentID == "" && room.chat == "" {
		if m, ok := a.fleet.manager(); ok {
			agentID = m.ID
		}
	}
	agent, _ := a.fleet.Agent(agentID)
	return a.withRoomAt(id, room.withBar(agent, a.modeOf(agentID), room.width))
}

// clearedSelOnFocusChange drops the room's text selection when the room's
// filter changed, because the re-render renumbered the lines it is anchored to -
// a width change's own rule (CLAUDE.md). It keys on the filter (the channel and
// effectiveFocus) rather than the raw target so a ⌃A override (which re-renders
// without changing the target) clears it too, and a target that resolves under a
// filter that is off (no re-render) does not. Scoped to the room's own selection
// (pane == ""): a focus change re-renders only the room, so a selection held in a
// DM pane is untouched, unlike a width change which re-wraps every pane - and so
// is one over the frame, a roster click waiting on its release among them.
func (a App) clearedSelOnFocusChange(prev roomFilter) App { return a.clearedSelIn("", prev) }

// clearedSelIn is clearedSelOnFocusChange for the group chat a pane id names.
func (a App) clearedSelIn(id string, prev roomFilter) App {
	if a.roomAt(id).filter() != prev && a.sel.pane == id && !a.sel.onScreen {
		a.sel, a.selecting = selection{}, false
	}
	return a
}

// live is the fleet as an addressee list: every agent that could still read a
// message.
//
// An ended agent is left out rather than addressed, and so is one no report has
// named yet - a mention can only match a name, and an agent with no name has
// none to match. The daemon guarantees no two *live* sessions share a name,
// which is what makes core.Resolve's exact match unambiguous.
//
// A **parked** agent is left out for ended's reason rather than by analogy with
// it: its process has gone, so a message addressed to it is a frame the daemon
// refuses, and at thirty agents `@all` would spend one refusal per parked
// session on a single keystroke. Note the asymmetry with the name pool that is
// deliberate: a parked session keeps its name claimed, so nothing else can
// answer to it - the name is reserved *and* unaddressable, which is what makes
// it still the same agent when it comes back.
//
// **The manager is left out, and it is not an agent that failed a test here.**
// It is the service, and it arrives at core.Resolve separately - see service()
// below - which is what makes "a broadcast is to the fleet" true by
// construction. It still answers to `@manager`, from there.
func (a App) live() []core.Addressee {
	agents := a.fleet.Agents()
	out := make([]core.Addressee, 0, len(agents))
	for _, agent := range agents {
		if agent.Name == "" || a.fleet.isManager(agent.Name) ||
			agent.State == rpc.StateEnded || agent.State == rpc.StateParked {
			continue
		}
		out = append(out, core.Addressee{ID: agent.ID, Name: agent.Name, Teams: agent.TeamList()})
	}
	return out
}

// hasParkedManager reports whether the reason there is no default addressee is
// a manager somebody parked.
//
// It is asked only on the refusal path, which is what keeps it off every
// keystroke: retarget draws the composer's target line from service() alone,
// and a parked manager is simply not a target.
func (a App) hasParkedManager() bool {
	for _, agent := range a.fleet.Agents() {
		if a.fleet.isManager(agent.Name) && agent.State == rpc.StateParked {
			return true
		}
	}
	return false
}

// service is the manager, or a zero Addressee when the fleet has none.
//
// Keyed on the name, which is safe for the reason internal/mcp keys on it:
// daemon/names.go refuses core.ManagerName to every ordinary spawn and
// names_test.go holds the daemon's reserved set equal to this package's own
// routing constants, so a session called `manager` is one the daemon
// deliberately named. It is a name doing display's job and not an address -
// what crosses the socket is still the id this returns.
//
// The same state filter as live(), and for the same reasons rather than for
// symmetry: a parked or ended manager has no process, so an unaddressed draft
// would be a message the daemon refuses - and a room whose manager has ended
// should say what is missing, which is exactly what a zero service makes it do.
func (a App) service() core.Addressee {
	for _, agent := range a.fleet.Agents() {
		if !a.fleet.isManager(agent.Name) ||
			agent.State == rpc.StateEnded || agent.State == rpc.StateParked {
			continue
		}
		if agent.Name != core.ManagerName {
			return core.Addressee{ID: agent.ID, Name: agent.Name, Alias: core.ManagerName}
		}
		return core.Addressee{ID: agent.ID, Name: agent.Name}
	}
	return core.Addressee{}
}

// sendFrames is one message addressed to each of N agents, carrying any dropped
// images alongside the text. images is nil for every ordinary send, and its
// omitempty tag keeps those frames byte-for-byte what they were.
func sendFrames(targets []string, text string, images []core.ImageBlock) []rpc.Frame {
	out := make([]rpc.Frame, 0, len(targets))
	for _, id := range targets {
		out = append(out, rpc.Frame{Kind: rpc.FrameSend, SessionID: id, Text: text, Images: images})
	}
	return out
}

// interrupt asks the daemon to stop the turn one agent is running.
//
// Esc, because that is the key Claude Code itself uses and this view's whole
// promise is that it feels like Claude Code. It is bound rather than left to
// the composer because the text area has no meaning for it, and because "stop
// what you are doing" is the thing an operator needs most urgently and least
// wants to go hunting for.
//
// It does not touch the model. The draft stays exactly where it was - a person
// types the correction and stops the turn in either order, and losing what they
// were writing would be a second thing gone wrong in the same keystroke - and
// nothing is echoed into either transcript, because Claude reports the abort
// itself, on both shapes, and drawing a second account of it would put two
// lines in the conversation for one event.
//
// A session that has ended has no turn to stop and nothing at the other end of
// the socket, so that case is silent. That is deliberately unlike submit, which
// reports: a message that is not sent is lost, an interrupt that is not sent
// costs nothing. Having no agent at all is *not* that case and does report -
// the operator pressed a key and nothing happened, which is the one outcome
// this project treats as worse than a refusal.
//
// The request_id is minted where the write happens, in core.Session, and not
// here. This layer has no way to know whether its frame ever reached a process,
// so an id invented here would name a request that might never exist.
func (a App) interrupt() (tea.Model, tea.Cmd, bool) {
	// In the room, ⎋ is about the draft. The room is not one agent, so the
	// alternative was stopping whichever one a cursor rested on - which is what
	// it did, and an operator who pressed ⎋ over a half-typed broadcast had a
	// turn stopped somewhere they were not looking. Claude Code's own ⎋ clears
	// the input, which is what the hands expect.
	if a.inRoom() && !a.composerEmpty() {
		return a.clearDraft(), nil, true
	}
	id, ok := a.interruptTarget()
	if !ok {
		notice.Report("%s", noInterruptTarget)
		return a, nil, true
	}
	if a.endedAgent(id) || a.cloudRefused(id, cloudInterrupt) {
		return a, nil, true
	}
	// A question is not withdrawn by an interrupt the way a permission is. The
	// CLI cancels a pending permission on a control_cancel_request the moment
	// esc lands, so its card clears; an AskUserQuestion is preserved instead
	// (question-findings.md §9, still unrecorded), so the ask stays open and
	// the card never clears. So esc on a question settles it with a deny - the
	// same frame [d] writes, adding no unrecorded dependency [d] does not
	// already carry - which unblocks the agent and takes the card down here,
	// the way commitAnswer does. And it leaves the room the same "question
	// cancelled" record [d] does (recordQuestionResolved false): esc is a
	// refusal too, so without it the ask's warn line goes stale and any earlier
	// "question answered" stays on screen. See cardroom.go.
	//
	// Only the focused pane's card, which is the one surface a card is drawn on
	// at all. And only a card whose shape is *known* to be a question: one
	// rebuilt from a fleet report on reattach carries no Ask and reads as a
	// permission, so esc interrupts it - which is right for the permission it
	// usually is, and leaves [d] as the way to clear the rarer report-only
	// question. cardOf is what the pane actually draws, so the card denied is
	// the one on screen.
	if !a.inRoom() {
		if card, ok := a.cardOf(a.focus); ok && card.Shape() == ShapeQuestion {
			a.cards = a.cards.Settle(card.AgentID, card.RequestID)
			a = a.recordQuestionResolved(card.AgentID, card.RequestID, false, nil)
			return a, a.write(answerFailed, card.Deny(escDismissReason)), true
		}
	}
	if a.inRoom() {
		notice.Report(interruptedFormat, agentPrefix, a.agentName(id))
	}
	return a, a.write(interruptFailed, rpc.Frame{Kind: rpc.FrameInterrupt, SessionID: id}), true
}

// agentName is what to call one agent in a sentence somebody reads. The id is
// the fallback rather than a blank: an agent no report has named yet is still a
// thing that was just stopped.
func (a App) agentName(sessionID string) string {
	if agent, ok := a.fleet.Agent(sessionID); ok && agent.Name != "" {
		return agent.Name
	}
	return sessionID
}

// errorText says which agent an error is about, when this client knows.
//
// A bare "exit status 1" on a notice row was answerable while a window held one
// conversation. At fifteen agents it is a sentence about nobody, and the name
// is the whole of what makes it actionable. An agent no report has named yet
// gets the text alone rather than an empty handle.
func (a App) errorText(f rpc.Frame) string {
	agent, ok := a.fleet.Agent(f.SessionID)
	if !ok || agent.Name == "" {
		return f.Text
	}
	return agentPrefix + agent.Name + ": " + f.Text
}

// interruptTarget is the one agent ⎋ stops, and ⌃C parks: the conversation the
// operator is looking at.
//
// Two sources, in the order of how explicitly each was chosen:
//
//  1. **The focused DM.** Opening a conversation and typing into it is the most
//     explicit statement there is about who you mean - and it is where every
//     card is now drawn, so a card's own ⎋ and the pane's are one target rather
//     than two that have to be reconciled.
//  2. **The roster cursor**, which is where ⇧⇥ leaves it and is the only
//     statement of intent the room has: it draws no card, so nothing else on
//     that surface names an agent. See pickedAgent - the selection is left
//     behind by whichever conversation was open last, and reading it rather
//     than the ring is what stopped ⌃C parking an agent nobody chose.
//
// There used to be a third between them - the agent whose card the room drew -
// and it went with the room's card. Its whole argument was that a card on
// screen names its agent more explicitly than a sidebar row does, which is
// still true and is now a statement about the *focused pane*: the card is in
// the conversation, so case 1 already is that case.
func (a App) interruptTarget() (string, bool) {
	if !a.inRoom() {
		return a.focus, true
	}
	if agent, ok := a.pickedAgent(); ok {
		return agent.ID, true
	}
	return "", false
}

// write is every client write in this package: one command, however many
// frames.
//
// Bounded, and this is the call site the transport's own header names. rpc's
// write lock is process-wide and is held across the socket write, so a daemon
// that has stopped draining this client parks one goroutine per keypress - each
// holding or queueing for that lock, with the UI still working and still
// echoing messages that are going nowhere. The deadline turns that into a
// reported failure. See rpc.WriteFrameTo.
func (a App) write(what string, frames ...rpc.Frame) tea.Cmd {
	if a.conn == nil || len(frames) == 0 {
		return nil
	}
	conn := a.conn
	return func() tea.Msg {
		for i, f := range frames {
			err := rpc.WriteFrameTo(conn, f)
			switch {
			case err == nil:
			case len(frames) == 1:
				return errMsg{Err: fmt.Errorf("%s: %w", what, err), Unsent: frames}
			default:
				// How far it got, in frames (a flushed /rename's mirror counts as
				// one, and its failure reads as the send's), because the local echo
				// has already drawn the message as sent and it is the single source
				// of what you said.
				// At thirty targets a deadline expiring on the fifth leaves
				// twenty-five agents unmessaged, and "it failed" does not say
				// which of those two happened. Aborting is right - the rest
				// would queue behind the same stuck lock - but silently is not.
				//
				// Only when there was more than one frame: the count is noise
				// on a single write, and the notice row is one truncated line,
				// so noise in front of the cause is the cause off the end of it.
				return errMsg{Err: fmt.Errorf("%s (%d of %d sent): %w", what, i, len(frames), err), Unsent: frames[i:]}
			}
		}
		return nil
	}
}
