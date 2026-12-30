package ui

// The flags `/new` takes, stripped out of the draft before the words that are
// left are counted as a name and a directory.
//
// Split out of new.go, which owns the grammar - `[name] [in <dir>]` - and the
// frame. These are the shell verb's own tokens rather than a keyword like `in`,
// because every keyword shape is ambiguous against a value: `/new sydney
// worktree fix` cannot be told from an agent called worktree.
//
// **Validated here as well as at the daemon, and neither check is redundant**:
// this turns a typo into a sentence before a socket is dialled, and the
// daemon's is what makes the wire field safe against a client that never ran
// this code. Same rule cmd/wake/spawnflags.go states for the shell verb.
//
// A value is one whitespace-separated word, which is what a composer can give
// it: `in <dir>` joins its trailing fields because a directory may hold spaces
// and there is nothing after it, and a flag has no such luxury.

import (
	"fmt"
	"strings"

	"github.com/DilanDoshi/wake/internal/core"
	"github.com/DilanDoshi/wake/internal/rpc"
)

const (
	// worktreeFlag is how `/new` asks for a worktree, addDirFlag for a
	// directory outside the session's own, and the two debug flags for a log.
	// The shell verb spells the same six; internal/ui and cmd/wake may not
	// import each other, and the manual holds them to one grammar.
	worktreeFlag  = "--worktree"
	addDirFlag    = "--add-dir"
	debugFlag     = "--debug"
	debugFileFlag = "--debug-file"

	// The spend pair, spelled as the shell verb spells them. They are here
	// because the room is the ordinary spawn path and neither has a runtime
	// command - an agent spawned without a budget is uncapped for its whole
	// life, which is deferred.md's 2026-08-20 entry.
	budgetNewFlag   = "--max-budget-usd"
	fallbackNewFlag = "--fallback-model"

	// bypassNewFlag opts the agent in to bypassPermissions, as the shell verb's
	// own switch does: ⇧⇥ can reach it, with a confirm before plan and bypass, and
	// it starts in auto.
	bypassNewFlag = "--bypass-permissions"

	// The cloud words, spelled as the shell verb spells them. --cloud starts a session on
	// Claude's cloud (or takes up one whose address follows it); the rest say where and
	// what, and --task takes the rest of the line, as `in <dir>` does.
	cloudFlag        = "--cloud"
	envFlag          = "--env"
	instructionsFlag = "--instructions"
	saveFlag         = "--save"
	taskFlag         = "--task"
	titleFlag        = "--title"
)

// newFlags is what `/new` collected out of the draft.
type newFlags struct {
	Worktree      string
	AddDir        []string
	Debug         string
	DebugFile     string
	MaxBudgetUSD  string
	FallbackModel string
	AllowBypass   bool

	// Cloud starts the agent on Claude's cloud, and Words is what it is started with. Title is the
	// title an attached session is listed under (--title, only with an attach).
	Cloud bool
	Words rpc.CloudFrame
	Title string
}

// takeNewFlags strips the flags out of the words and returns the rest, so the
// shapes in new.go still count names and directories in the words the operator
// meant as names and directories.
//
// A table rather than an arm each, so a flag added later is an entry rather
// than a second copy of the loop - and so the four cannot drift in how they
// refuse a missing value.
func takeNewFlags(fields []string) (rest []string, flags newFlags, err error) {
	rest = make([]string, 0, len(fields))
	var used []*newFlag
	for i := 0; i < len(fields); i++ {
		flag := newFlagNamed(fields[i])
		if flag == nil {
			rest = append(rest, fields[i])
			continue
		}
		used = append(used, flag)
		if flag.set != nil {
			flag.set(&flags)
			if flag.soft != nil && i+1 < len(fields) && flag.soft(&flags, fields[i+1]) {
				i++
			}
			continue
		}
		if flag.rest != nil {
			if err := flag.rest(&flags, fields[i+1:]); err != nil {
				return nil, newFlags{}, fmt.Errorf("%s: %w", flag.name, err)
			}
			break
		}
		if i+1 >= len(fields) {
			return nil, newFlags{}, fmt.Errorf("%s needs a value: %s", flag.name, newUsage)
		}
		i++
		// A flag standing where a value should be is a sentence somebody did
		// not finish, and --add-dir is the one that would otherwise swallow it
		// in silence: absoluteDir turns any word into a path, so `--add-dir
		// --worktree fix` would start an agent called fix with a directory
		// called --worktree. The other three refuse a leading dash for
		// themselves; this says which word was the problem.
		if next := newFlagNamed(fields[i]); next != nil {
			return nil, newFlags{}, fmt.Errorf("%s needs a value and %s is another flag: %s", flag.name, next.name, newUsage)
		}
		if err := flag.take(&flags, fields[i]); err != nil {
			return nil, newFlags{}, fmt.Errorf("%s: %w", flag.name, err)
		}
	}
	if flags.Debug != "" && flags.DebugFile == "" {
		// The one combination whose parts are each legal. `--debug` on its own
		// writes no log anywhere that can be read - see internal/core/debug.go.
		return nil, newFlags{}, fmt.Errorf("%s needs %s <name>: on its own it writes no log anywhere that can be read", debugFlag, debugFileFlag)
	}
	if err := cloudAgrees(used, flags); err != nil {
		return nil, newFlags{}, err
	}
	return rest, flags, nil
}

// newFlag is one flag `/new` understands: where its value lands, and what may
// be one.
type newFlag struct {
	name string
	take func(*newFlags, string) error
	// set is a switch: it takes no value, so the word after it stays a word.
	set func(*newFlags)
	// soft is a switch that also takes the next word when that word is one it can use,
	// and leaves it a word otherwise: `--cloud` alone starts a session, `--cloud <address>`
	// takes one up.
	soft func(*newFlags, string) bool
	// rest takes every word after the flag, as `in <dir>` takes its directory.
	rest func(*newFlags, []string) error
	// cloudOnly flags mean something only beside --cloud, and notCloud flags are about a
	// process on this machine, which a cloud session is not. An attached session is already
	// running, so noAttach flags (where and with what it starts) mean nothing beside
	// `--cloud <link>`, and attachOnly ones mean nothing without one.
	cloudOnly, notCloud, noAttach, attachOnly bool
}

// newFlagNamed is the flag this word is, or nil for a word that is not one.
//
// Case-insensitive, which is the composer's own rule for `in`: what is typed
// into a chat surface is not an argv.
func newFlagNamed(word string) *newFlag {
	for i := range newFlagTable {
		if strings.EqualFold(newFlagTable[i].name, word) {
			return &newFlagTable[i]
		}
	}
	return nil
}

var newFlagTable = []newFlag{
	{name: worktreeFlag, notCloud: true, take: func(f *newFlags, v string) error {
		if err := rpc.ValidWorktreeName(v); err != nil {
			return err
		}
		return once(&f.Worktree, v)
	}},
	// The one repeatable flag: claude's own is variadic, and a session's reach
	// is a list rather than a choice. Resolved against this client's own
	// directory first, for absoluteDir's reason - the daemon refuses a relative
	// path rather than resolving it against the wrong process's cwd.
	{name: addDirFlag, notCloud: true, take: func(f *newFlags, v string) error {
		dir, err := absoluteDir(v)
		if err != nil {
			return err
		}
		if err := rpc.ValidAddDir(dir); err != nil {
			return err
		}
		f.AddDir = append(f.AddDir, dir)
		return nil
	}},
	{name: debugFlag, notCloud: true, take: func(f *newFlags, v string) error {
		if !core.ValidDebugFilter(v) {
			return fmt.Errorf("%q is not a filter: categories separated by commas, each optionally negated with !, as in api,hooks or !1p,!file", v)
		}
		return once(&f.Debug, v)
	}},
	{name: debugFileFlag, notCloud: true, take: func(f *newFlags, v string) error {
		if err := rpc.ValidDebugFileName(v); err != nil {
			return err
		}
		return once(&f.DebugFile, v)
	}},
	{name: budgetNewFlag, notCloud: true, take: func(f *newFlags, v string) error {
		if !core.ValidBudget(v) {
			return fmt.Errorf("%q is not a dollar amount: digits with at most one dot, above zero, as in 5 or 0.25", v)
		}
		return once(&f.MaxBudgetUSD, v)
	}},
	{name: fallbackNewFlag, notCloud: true, take: func(f *newFlags, v string) error {
		if !core.ValidFallbackModel(v) {
			return fmt.Errorf("%q is not a model chain: model names separated by commas, as in sonnet or opus,sonnet", v)
		}
		return once(&f.FallbackModel, v)
	}},
	{name: bypassNewFlag, notCloud: true, set: func(f *newFlags) { f.AllowBypass = true }},
	{name: cloudFlag, set: func(f *newFlags) { f.Cloud = true }, soft: func(f *newFlags, next string) bool {
		if _, ok := core.CloudIDFromLink(next); !ok {
			return false
		}
		f.Words.Attach = next
		return true
	}},
	{name: envFlag, cloudOnly: true, noAttach: true, take: func(f *newFlags, v string) error {
		if err := ValidCloudEnv(v); err != nil {
			return err
		}
		return once(&f.Words.Environment, v)
	}},
	{name: instructionsFlag, cloudOnly: true, noAttach: true, take: func(f *newFlags, v string) error {
		path, err := ValidCloudPath("the instructions file", v)
		if err != nil {
			return err
		}
		return once(&f.Words.Instructions, path)
	}},
	{name: saveFlag, cloudOnly: true, take: func(f *newFlags, v string) error {
		path, err := ValidCloudPath("the save directory", v)
		if err != nil {
			return err
		}
		return once(&f.Words.SaveDir, path)
	}},
	{name: titleFlag, cloudOnly: true, attachOnly: true, take: func(f *newFlags, v string) error {
		if err := ValidCloudTitle(v); err != nil {
			return err
		}
		return once(&f.Title, v)
	}},
	{name: taskFlag, cloudOnly: true, rest: func(f *newFlags, words []string) error {
		task := strings.Join(words, " ")
		if err := ValidCloudTask(task); err != nil {
			return err
		}
		return once(&f.Words.Task, task)
	}},
}

// cloudAgrees refuses a combination whose parts are each legal: a cloud word with no
// --cloud to start, and --cloud beside a flag that is about a process here.
func cloudAgrees(used []*newFlag, f newFlags) error {
	for _, flag := range used {
		switch {
		case flag.cloudOnly && !f.Cloud:
			return fmt.Errorf("%s needs %s: it says where a cloud agent starts, and this is no cloud agent (%s)", flag.name, cloudFlag, cloudNewUsage)
		case flag.notCloud && f.Cloud:
			return fmt.Errorf("%s cannot be combined with %s: a cloud session runs on Claude's machines, not on this one", cloudFlag, flag.name)
		case flag.noAttach && f.Words.Attach != "":
			return fmt.Errorf("%s has no meaning with %s <link>: an attached session is already running", flag.name, cloudFlag)
		case flag.attachOnly && f.Words.Attach == "":
			return fmt.Errorf("%s is for %s <link>: it names the title an attached session is found by", flag.name, cloudFlag)
		}
	}
	return nil
}

// cloudFrame is what the spawn frame carries for a cloud agent, nil for any other.
func (f newFlags) cloudFrame() *rpc.CloudFrame {
	if !f.Cloud {
		return nil
	}
	words := f.Words
	words.Title = f.Title
	return &words
}

// once takes a value that may be given at most one way, refusing a second that
// disagrees: one of the two would otherwise be silently ignored.
func once(held *string, value string) error {
	if *held != "" && *held != value {
		return fmt.Errorf("given twice, as %q and %q", *held, value)
	}
	*held = value
	return nil
}
