// Command wake is the terminal client, and the daemon it forks.
//
// Eleven verbs, and the split between them is the product rather than a CLI
// convention:
//
//   - wake                  the front door: start a new fleet, name it, and
//     open its room with the manager and no agent.
//   - wake new [name]       spawn: a new agent, with a name chosen rather
//     than drawn.
//   - wake attach <who>     the same conversation with an agent already
//     running, found by name or by session id.
//   - wake fork <who>       branch one: a new agent that inherits the named
//     session's conversation so far and then diverges. Its own id, its own
//     name, its own DM - and the parent's transcript is not touched.
//   - wake import [<id>]    adopt a session Wake never started: a transcript
//     from a `claude` somebody ran in a terminal. With no id it lists what is
//     on the machine, which is the picker.
//   - wake manager          start the manager: one session with tools over
//     the fleet, addressed as @manager from the room. It opens no
//     conversation of its own, because it is a service rather than a
//     participant.
//   - wake fleets           the named fleets on this machine.
//   - wake setup-terminal   make Shift+Enter send a newline and Cmd+Left/Right
//     jump to line start/end in the composer, by configuring the host terminal
//     to send the byte sequences Wake reads for them; and say which clicks the
//     terminal gives Wake, with a check of what arrives. See internal/termsetup.
//   - wake daemon           serve: what EnsureRunning forks. Not a user
//     command.
//   - wake mcp              serve the manager's tools on stdin and stdout.
//     Spawned by a claude session through --mcp-config, so also not a user
//     command.
//   - wake status           what is running, including a fleet whose daemon
//     died.
//   - wake stop             end every session and the daemon, and wait for
//     it.
//
// Detach is not a verb here. ⌃O leaves the TUI and the fleet carries on,
// which is the property the whole architecture exists to provide, so it
// reaches the daemon as nothing at all - the client simply disconnects. It was
// ⌃C until park shipped: ⌃C detached because stopping was irreversible, and
// now that a park is recoverable it parks the focused agent instead. ⌃Q parks
// the whole fleet and closes Wake, which is the one exit that does reach the
// daemon.
//
// `wake attach` is the way back in for one agent, and it is the half of detach
// that was missing: a detached conversation, or one the daemon hung up on, was
// unreachable until it existed. **Bare `wake` used to be the only way back into
// the room, and it spawned to get there** - so seeing the fleet meant naming a
// person, and every `wake` typed to look at the room left a new agent nobody
// asked for. It spawns no agent now: every bare `wake` opens the room, and the
// manager is the only session it starts. See openroom.go.
//
// `wake new` is the verb that spawns, with a name on it if one is given, and it
// opens the conversation too. It is a verb rather than a flag, and a verb rather
// than a bare `wake <name>`, because the dispatch below refuses an unrecognized
// word: a bare name would make `wake atach` a new agent instead of a typo, which
// is the one failure this command line is built to avoid.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/daemon"
	"github.com/DilanDoshi/wake/internal/version"
)

// The subcommands. `daemon` is spelled by internal/daemon as well, which forks
// this binary with exactly that argument; the two must agree.
const (
	cmdDaemon = "daemon"
	cmdStatus = "status"

	// cmdFleets lists the named fleets. Zero arguments and no side effects: it
	// is the answer to "which of these did I start", which is the question a
	// second fleet creates the moment it exists.
	cmdFleets = "fleets"
	cmdStop   = "stop"
	cmdAttach = "attach"
	cmdNew    = "new"
	cmdFork   = "fork"

	// cmdImport adopts a transcript on this machine that Wake did not write.
	// With no argument it lists them, which is why it is the one verb whose
	// zero-argument form does something rather than being an arity error: the
	// listing is the picker, and a picker you have to already know the answer
	// to is not one.
	cmdImport = "import"

	// cmdManager starts the one session that can operate the fleet. It is a
	// user command, unlike the two below: `@manager` is what the room's
	// composer routes an unaddressed message to, and this is the only thing
	// that makes there be one.
	cmdManager = "manager"

	// cmdPin is for an agent, not a person: it pins one line above the operator's
	// message box, as the session its environment names. See pin.go.
	cmdPin = "pin"

	// cmdMCP serves the manager's tools on this process's own stdin and
	// stdout. Like `daemon` it is not a user command and is not in the usage
	// text below: it is spawned by a claude session through --mcp-config and
	// speaks JSON-RPC, so a person who runs it by hand gets a program that
	// appears to hang. It is in the verb list all the same, because the switch
	// refuses anything not in it - and a verb that is not a verb is a typo that
	// starts an agent.
	cmdMCP = "mcp"

	// cmdSetupTerminal configures the host terminal rather than the fleet -
	// the one verb here that dials no socket at all. See setupterminal.go.
	cmdSetupTerminal = "setup-terminal"
)

// claudeOnPath is the check bare `wake` makes before a new fleet: that
// daemon is forked from here and inherits this PATH. A seam so the suite,
// whose daemons are fakes, does not need claude installed.
var claudeOnPath = core.ClaudeOnPath

// The answers that touch no fleet: which build this is, and the usage.
var (
	versionArgs = []string{"--version", "version"}
	helpArgs    = []string{"help", "--help", "-h"}
)

// The description column is a column. `wake fork <who> [name]` is five
// characters wider than the widest verb before it, so every line moved rather
// than one line hanging off the end of a block somebody reads by scanning down
// the left of the descriptions.
// A var rather than a const because the flag block below derives what it says
// from core and from spawningVerbs. A hand-written copy of the levels here
// would be the second spelling core/effort.go's own guard exists to prevent,
// and a hand-written list of verbs would drift from the one that is enforced.
var usage = `usage:
  wake                    start a new fleet, name it, and open it
  wake new [name]         open a conversation with a new agent, with a name you choose
  wake attach <who>       open a conversation with one already running, by name or id
  wake fork <who> [name]  branch a conversation: a new agent with the same history so far
  wake import [<id>]      list the claude sessions on this machine, or adopt one
  wake manager            start the manager: the session that can see and operate the whole fleet
  wake status             what is running, and each agent's team
  wake pin "<text>"       for an agent: pin one line above the operator's message box; --clear takes yours down
  wake stop               stop every session and the daemon
  wake fleets             the named fleets on this machine
  wake setup-terminal     Shift+Enter newline, Cmd+Left/Right line start/end, and which clicks reach Wake
  wake upgrade            install the newest release over this binary
  wake --version          the build installed here

flags, anywhere:
  --fleet <name>          which fleet to talk to; several can run in one directory
  --max-agents <n>        how many sessions the fleet runs at once, 1 to 50 (50 unless set);
                          with wake, new, attach or manager, until the fleet stops
  --no-api-key            agents ignore ` + list(core.EnvCredentials) + ` and use your
                          claude.ai login; also WAKE_NO_API_KEY=1; same verbs, until the fleet stops

flags, on the verbs that start a session (` + list(spawningVerbs) + `):
  --effort <level>        ` + list(core.EffortLevels) + `
  --model <model>         an alias such as ` + list(core.ModelAliases) + `, or a model's full name
  --worktree <name>       create a git worktree of this name and run the session in it
  --max-budget-usd <amt>  stop the session once it has spent this much, in dollars
  --fallback-model <m,m>  models to fail over to, in order, when the first is overloaded
  --add-dir <dir>         let this session's tools reach a directory outside its own; repeatable
  --debug-file <name>     write this session's debug log there, under the fleet's own debug directory
  --debug <categories>    narrow that log, as api,hooks or !1p,!file; needs --debug-file
  --bypass-permissions    let ⇧⇥ reach bypass for this agent, with a confirm before plan and bypass; it still starts in auto; not for manager
  --cloud [<link>]        run the agent on Claude's cloud, or take up the session a claude.ai/code address or id names; not for manager
  --env <id>              with --cloud: the cloud environment (your default when left out; not with a <link>)
  --instructions <path>   with --cloud: the file whose text opens this session's first message (not with a <link>)
  --save <dir>            with --cloud: where this session's conversation is copied
  --task <words>          with --cloud: what the session starts on, or its next message with a <link>; every word after it is one
  --title <word>          with --cloud <link>: the title the attached session is found by

flags, on wake status:
  --team <name>           only the agents on that team

flags, on wake setup-terminal:
  --yes, -y               skip the confirmation prompt
  --undo                  remove what wake setup-terminal added
  --check-clicks          click, Shift-click, Ctrl-click and drag in a box, and say which reach Wake; changes nothing
  --check-paste           paste a copied image with ⌘V and press ⌃V, and say what each sends; changes nothing`

func main() {
	// Before any verb dispatch: a wake binary re-exec'd as an agent's supervisor
	// carries WAKE_AGENT_LAUNCHER in its environment and --wake-agent-launcher as
	// its first argument, and it must become that supervisor rather than be read
	// as an unknown verb. The daemon is the only thing that starts one; see
	// internal/daemon's launch. Direct and non-unix spawns never take this path.
	if core.AgentLauncherRequested() {
		if err := core.RunAgentLauncher(); err != nil {
			fmt.Fprintln(os.Stderr, "wake:", err)
			os.Exit(1)
		}
		return
	}
	if err := core.AgentLauncherMismatch(); err != nil {
		fmt.Fprintln(os.Stderr, "wake:", err)
		os.Exit(1)
	}
	if err := run(os.Args[1:], os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "wake:", err)
		os.Exit(1)
	}
}

// run dispatches one invocation. It takes its arguments and its output rather
// than reading os.Args and writing to os.Stdout so the commands that print
// something are testable without a subprocess.
func run(args []string, out io.Writer) error {
	// Before the fleet flag, because resolving a fleet creates its directory.
	if len(args) == 1 && slices.Contains(versionArgs, args[0]) {
		return say(out, "wake %s", version.Build())
	}
	if len(args) == 1 && slices.Contains(helpArgs, args[0]) {
		return say(out, "%s", usage)
	}
	// The fleet comes off before anything else, including the verb: it decides
	// *which daemon* every verb below is about, so a flag read after dispatch
	// would be a flag half the paths had already ignored. It is also the one
	// flag that is legal on every verb rather than only on the spawning ones -
	// `wake status --fleet x` is exactly as meaningful as `wake --fleet x`.
	args, fleet, err := fleetFlag(args)
	if err != nil {
		return err
	}
	// The cap, fleetFlag's way: it is about the fleet rather than a session.
	if args, fleetMaxAgents, err = maxAgentsFlag(args); err != nil {
		return err
	}
	if fleetMaxAgents > 0 {
		if err := maxAgentsGoesWith(args); err != nil {
			return err
		}
	}
	// The switch for the environment credentials, the cap's way, with its variable
	// beside it: one place sets it, from either. The variable is read only where it
	// applies, so a mistyped one cannot stop `wake stop`.
	args, noKeyGiven, err := noAPIKeyFlag(args)
	if err != nil {
		return err
	}
	switch {
	case noAPIKeyApplies(args):
		if fleetNoAPIKey, err = noAPIKeyOn(noKeyGiven, os.Getenv(noAPIKeyEnv)); err != nil {
			return err
		}
	case noKeyGiven:
		return fmt.Errorf("%s sets how a fleet starts its agents, so it goes with wake, %s - not %s",
			noAPIKeyFlagName, list(noAPIKeyVerbs), args[0])
	default:
		fleetNoAPIKey = false
	}
	// A bare `wake` with no fleet named starts a **new** one, which is the whole
	// of the difference between this and every verb below it.
	//
	// The model is claude's: running the command again gives you another one,
	// and coming back to a particular one is a thing you ask for by name. The
	// cost is real and was chosen rather than overlooked - the obvious command
	// stops being the way back, so `wake --fleet <name>` and `wake fleets` are
	// the way back and openNewFleet prints the name it just made.
	//
	// Only for a bare `wake`: `wake status` and `wake new` with no fleet still
	// mean the unnamed one, because a verb that made a fleet to report on it
	// would report on an empty fleet every time.
	//
	// **Not when $WAKE_SOCKET is set**, and that is not a detail: that variable
	// names one exact socket, so a bare `wake` under it has always meant "the
	// fleet on this socket" and making a new one somewhere else instead points
	// the client at a different daemon from the one the caller set up. It is how
	// `make run` works, how the screen tests drive the real binary, and how the
	// scratch-socket rule in CLAUDE.md keeps a test off the owner's own fleet.
	// The pty suite caught this: nine tests timed out talking to a daemon that
	// was never on the socket they had started one on.
	if makesNewFleet(args, fleet, os.Getenv(daemon.SocketEnv)) {
		if err := claudeOnPath(); err != nil {
			return err
		}
		return openNewFleet(out)
	}

	// wake upgrade and wake setup-terminal touch no fleet at all - handled here, before
	// daemon.FleetSocketPath below, because for the unnamed fleet that call makes
	// ~/.wake as a side effect of resolving a path these verbs have no use for.
	// A named fleet's directory is made by its daemon, never by resolving it.
	if len(args) > 0 && args[0] == cmdUpgrade {
		return runUpgrade(args, out)
	}
	if len(args) > 0 && args[0] == cmdSetupTerminal {
		if _, err := setupTerminalFlags(args[1:]); err != nil {
			return err
		}
		return runSetupTerminal(args[1:], os.Stdin, out)
	}

	socket, err := daemon.FleetSocketPath(fleet)
	if err != nil {
		return err
	}

	if len(args) == 0 {
		return openRoom(socket, out)
	}

	// Flags come off before anything looks at the words, so a verb's arity is
	// still counted in names rather than in flags. See spawnflags.go.
	args, opts, err := spawnFlags(args)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		// Every word was a flag. `wake --effort max` is a plausible typo for
		// `wake new --effort max`, and it used to index an empty slice and dump
		// a stack trace where every other malformed invocation here returns a
		// sentence. It is the one case spawnFlags cannot refuse for itself:
		// there is no verb left to name.
		return fmt.Errorf("%s are for %s, and no verb was given\n\n%s",
			list(flagNames()), list(spawningVerbs), usage)
	}

	// The verb is checked before the arity, so a typo is reported as a typo.
	// The other way round, `wake bogus arg` complains that "bogus" takes no
	// arguments, which quietly asserts that bogus is a command.
	switch args[0] {
	case cmdDaemon, cmdStatus, cmdStop, cmdAttach, cmdNew, cmdFork, cmdImport, cmdMCP, cmdManager, cmdFleets, cmdPin:
	default:
		// Not attached-with-extra-words. An unrecognized verb that silently
		// spawned a session would make every typo a new agent.
		return fmt.Errorf("unknown command %q\n\n%s", args[0], usage)
	}
	args, team, err := statusFlags(args)
	if err != nil {
		return err
	}
	if err := checkArity(args); err != nil {
		return err
	}

	switch args[0] {
	case cmdDaemon:
		return serveDaemon(socket)
	case cmdMCP:
		return serveMCP(socket, os.Stdin, os.Stdout)
	case cmdFleets:
		return printFleets(out)
	case cmdStatus:
		return printStatus(socket, team, out)
	case cmdStop:
		return stopFleet(socket, out)
	case cmdAttach:
		return reattach(socket, args[1], out)
	case cmdNew:
		return attach(socket, chosenName(args), opts, out)
	case cmdFork:
		return forkSession(socket, args[1], forkName(args), out)
	case cmdImport:
		if len(args) == 1 {
			return printImportable(out)
		}
		return importSession(socket, args[1], out)
	case cmdManager:
		return startManager(socket, opts, out)
	case cmdPin:
		return pinNote(socket, args[1:], out)
	default:
		// Unreachable: the switch above admits nothing else. Stated rather
		// than routed, because a `default` that runs a verb turns "I added a
		// command and forgot this switch" into that command silently stopping
		// the fleet.
		return fmt.Errorf("unhandled command %q\n\n%s", args[0], usage)
	}
}

// checkArity rejects an invocation with the wrong number of words in it.
//
// Two verbs take an argument and they are deliberately different about it.
//
// `wake attach` requires one. With no id it could plausibly mean "attach to the
// only one running", and that guess is wrong the moment there are two - which
// is the ordinary case for a product whose whole premise is 15-30 of them. It
// asks instead, and the answer lists what there is.
//
// `wake new` takes at most one, because there *is* a right answer for the
// missing half: the daemon draws a name. Bare `wake new` is bare `wake`, which
// is what makes the two verbs one thing with an optional name rather than two
// ways to spawn.
func checkArity(args []string) error {
	switch args[0] {
	case cmdAttach:
		if len(args) != 2 {
			return fmt.Errorf("`wake attach` takes one session id or name\n\n%s", usage)
		}
	case cmdNew:
		if len(args) > 2 {
			return fmt.Errorf("`wake new` takes at most one name\n\n%s", usage)
		}
	case cmdFork:
		if len(args) < 2 || len(args) > 3 {
			return fmt.Errorf("`wake fork` takes one session id or name, and optionally a name for the fork\n\n%s", usage)
		}
	case cmdImport:
		// At most one, and the zero case is the listing rather than an error -
		// the only verb here for which "you did not say which" has a better
		// answer than a refusal, because the answer *is* the question they
		// were about to ask. No name argument, unlike `wake fork`: an import
		// already has more to say on its first line than a name would add, and
		// the daemon draws one from the pool.
		if len(args) > 2 {
			return fmt.Errorf("`wake import` takes at most one session id\n\n%s", usage)
		}
	case cmdPin:
		// The note's words, or --clear: pinNote says which is wrong, in words an
		// agent reads.
	default:
		if len(args) > 1 {
			return fmt.Errorf("%q takes no arguments\n\n%s", args[0], usage)
		}
	}
	return nil
}

// chosenName is the name `wake new` was given, or nothing.
//
// Nothing is not an error here - checkArity has already established that this
// is `wake new` with at most one word after it - and it means the same as bare
// `wake`: the daemon draws a name from the pool.
func chosenName(args []string) string {
	if len(args) < 2 {
		return ""
	}
	return args[1]
}

// serveDaemon is the forked background process.
//
// It opens the log first, because everything after this point is a process
// with no terminal: without a file behind the standard logger, what the daemon
// has to say goes to the /dev/null EnsureRunning gave it. Serve installs its
// own non-blocking sink over whatever is there and does not need a second one.
//
// SIGINT is handled as well as SIGTERM even though this process has no
// controlling terminal - a daemon started by hand from a shell, which is how
// it is debugged, still gets one.
func serveDaemon(socket string) (err error) {
	logFile, err := daemon.OpenLog(socket)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, logFile.Close()) }()

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	return daemon.Serve(ctx, socket)
}

// agents is a count with the right noun on it.
func agents(n int) string {
	if n == 1 {
		return "1 agent"
	}
	return fmt.Sprintf("%d agents", n)
}

// trimmed is a line with no trailing blanks, for the messages assembled from
// optional halves.
func trimmed(s string) string { return strings.TrimRight(s, " ") }

// say writes one line.
//
// The error is returned rather than dropped: these lines are the whole output
// of two of the four verbs, and a `wake stop` whose confirmation went nowhere
// has told nobody anything. The one caller that deliberately ignores it says
// why at the call site.
func say(out io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(out, format+"\n", args...)
	return err
}
