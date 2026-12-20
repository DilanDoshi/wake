package core

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"
)

// `make ci` is a second copy of the workflow's step list, and this is what
// stops it from becoming a lie.
//
// The target exists because a macOS runner minute bills at ten times a Linux
// one and a spend cap stops CI dead, so there has to be a way to run what CI
// runs without a runner. The cost of that is the thing CLAUDE.md otherwise
// forbids outright: two places stating the same list, either of which can be
// edited alone. A step added to the workflow and not to the target would leave
// `make ci` reporting green over a check it never ran - and it would report it
// most confidently on exactly the days it is being trusted instead of CI.
//
// So the two are read against each other, both directions. A workflow step
// missing from the target is the drift above; a target command missing from
// the workflow is a local check nobody is actually gated on, which is the same
// defect wearing the other hat.
//
// It lives in `internal/core` beside the conflict-marker and airlock guards
// for that guard's own stated reason: it is a property of the whole tree,
// asserted from the one package that already walks it, and has nothing to do
// with Claude's JSON.
const (
	workflowFile = ".github/workflows/ci.yml"
	makefileFile = "Makefile"
)

// ciOnlySteps are workflow steps `make ci` deliberately does not run, keyed by
// the name the workflow gives them and carrying the reason.
//
// Keyed on the step name rather than counted, because a count says a step was
// skipped and not which one - and the whole question here is which. A step
// that leaves this map, or one that arrives in the workflow without being
// added to it, fails below: the exemption is a ruling somebody has to make
// rather than a hole that widens on its own.
var ciOnlySteps = map[string]string{
	"Pin TMPDIR": "it exports the runner's own temp root into $GITHUB_ENV. " +
		"Locally TMPDIR is already set, and whether it is short enough for darwin's " +
		"104-byte sun_path is measured by internal/daemon's " +
		"TestEverySocketPathThisSuiteBuildsFitsInSunPath against the paths the suite " +
		"really builds - so there is nothing for this target to decide.",
}

// TestMakeCIRunsEveryStepTheWorkflowRuns holds the two lists together.
func TestMakeCIRunsEveryStepTheWorkflowRuns(t *testing.T) {
	workflow, _ := workflowCommands(t)
	target := makeRecipeCommands(t, "ci")

	inTarget := make(map[string]bool, len(target))
	for _, cmd := range target {
		inTarget[cmd] = true
	}
	for _, cmd := range workflow {
		if !inTarget[cmd] {
			t.Errorf("the workflow runs %q and `make ci` does not.\n"+
				"Add it to the ci target in the Makefile, or - if it cannot run off a runner - "+
				"give its step a name and an entry in ciOnlySteps saying why.\n"+
				"`make ci` exists to stand in for CI when CI cannot run, and a stand-in that "+
				"skips a step in silence is worse than none.", cmd)
		}
	}

	inWorkflow := make(map[string]bool, len(workflow))
	for _, cmd := range workflow {
		inWorkflow[cmd] = true
	}
	for _, cmd := range target {
		if !inWorkflow[cmd] {
			t.Errorf("`make ci` runs %q and the workflow does not.\n"+
				"Either CI should be running it too - in which case add the step - or it does "+
				"not belong in a target whose whole claim is that it is what CI runs.", cmd)
		}
	}
}

// TestEveryCIOnlyStepIsOneTheWorkflowStillHas keeps the exemptions honest from
// the other side. An entry left behind after its step was renamed or deleted
// reads as a considered decision and is worth nothing.
func TestEveryCIOnlyStepIsOneTheWorkflowStillHas(t *testing.T) {
	_, blocked := workflowCommands(t)

	present := make(map[string]bool, len(blocked))
	for _, name := range blocked {
		present[name] = true
		if _, ok := ciOnlySteps[name]; !ok {
			t.Errorf("the workflow step %q runs a shell block that `make ci` does not reproduce, "+
				"and nothing says whether that is deliberate.\n"+
				"Either give the target the same commands, or add %q to ciOnlySteps with the "+
				"reason it cannot run off a runner.", name, name)
		}
	}
	for name := range ciOnlySteps {
		if !present[name] {
			t.Errorf("ciOnlySteps exempts the workflow step %q, and the workflow has no such step.\n"+
				"It was renamed or removed; delete the exemption or point it at the new name. "+
				"A stale exemption is indistinguishable from a considered one.", name)
		}
	}
}

// workflowCommands returns every command the workflow runs as a single-line
// `run:`, and the names of the steps whose `run:` is a block scalar.
//
// A line scan and not a YAML parse, deliberately: the alternative is a
// dependency in go.mod for one test, and what is being read here is a fixed
// handful of lines in a file this repository owns. The scan is strict about
// what it will not understand - a block whose step has no name arrives as ""
// and fails the exemption check above rather than passing quietly.
func workflowCommands(t *testing.T) (cmds []string, blockSteps []string) {
	t.Helper()

	path := filepath.Join(repoRoot, workflowFile)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", workflowFile, err)
	}

	name := ""
	for _, line := range strings.Split(string(b), "\n") {
		item := strings.TrimPrefix(strings.TrimSpace(line), "- ")
		switch {
		case strings.HasPrefix(item, "name:"):
			// Also matches the workflow's own top-level name, which is
			// harmless: it is overwritten by the first step's name, and a
			// block run is only ever reported under the name most recently
			// seen above it.
			name = strings.TrimSpace(strings.TrimPrefix(item, "name:"))
		case strings.HasPrefix(item, "run:"):
			rest := strings.TrimSpace(strings.TrimPrefix(item, "run:"))
			if rest == "" || strings.HasPrefix(rest, "|") || strings.HasPrefix(rest, ">") {
				blockSteps = append(blockSteps, name)
			} else {
				cmds = append(cmds, rest)
			}
			// Cleared so a nameless step cannot inherit the previous step's
			// name and land on its exemption.
			name = ""
		}
	}

	if len(cmds) == 0 {
		t.Fatalf("no single-line `run:` commands found in %s - the scan below no longer "+
			"understands the file it is reading, so this test proves nothing", workflowFile)
	}
	return cmds, blockSteps
}

// makeRecipeCommands returns the commands in one of the Makefile's targets.
//
// `$(MAKE)` is normalised to `make`: the recipe has to use the variable so
// flags reach the sub-make, and the workflow spells the same step `make test`.
// Comments and echoes are not commands and are skipped - the ci target opens
// with one, reporting the TMPDIR that CI pins for itself.
func makeRecipeCommands(t *testing.T, target string) []string {
	t.Helper()

	path := filepath.Join(repoRoot, makefileFile)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", makefileFile, err)
	}

	var cmds []string
	found, inRecipe, continued := false, false, ""
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, target+":") {
			found, inRecipe = true, true
			continue
		}
		if !inRecipe {
			continue
		}
		// A blank line inside a recipe is ignored by make rather than ending
		// it, so it is ignored here too.
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(line, "\t") {
			break
		}
		cmd := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(line, "\t"), "@"))
		// A trailing backslash continues the command on the next line, as make reads it.
		if head, ok := strings.CutSuffix(cmd, `\`); ok {
			continued += head + " "
			continue
		}
		cmd, continued = continued+cmd, ""
		if cmd == "" || strings.HasPrefix(cmd, "#") || strings.HasPrefix(cmd, "echo ") {
			continue
		}
		cmds = append(cmds, strings.ReplaceAll(cmd, "$(MAKE)", "make"))
	}

	if !found {
		t.Fatalf("no `%s:` target in the %s, so there is no recipe to read", target, makefileFile)
	}
	if len(cmds) == 0 {
		t.Fatalf("the `%s:` target in the %s has no commands, so it would pass by running nothing", target, makefileFile)
	}
	return cmds
}

// TestMakeCIBuildsBeforeItTests pins the one ordering the workflow argues for
// in writing: the Build step runs before Test "because the tests do not build
// cmd/wake and would not notice it was broken".
//
// The set checks above are order-blind on purpose - the workflow's two jobs
// run in parallel, so there is no global order to compare against - which
// leaves this one relation to state on its own.
func TestMakeCIBuildsBeforeItTests(t *testing.T) {
	cmds := makeRecipeCommands(t, "ci")

	at := func(want string) int {
		for i, cmd := range cmds {
			if cmd == want {
				return i
			}
		}
		t.Fatalf("`make ci` does not run %q at all\nit runs: %v", want, cmds)
		return -1
	}

	if build, test := at("make build"), at("make test"); build > test {
		t.Errorf("`make ci` runs `make test` (step %d) before `make build` (step %d).\n"+
			"The workflow orders them the other way and says why: the tests do not build "+
			"cmd/wake, so a broken entrypoint passes the suite. .gitignore once excluded "+
			"that whole directory.", test, build)
	}
}

// TestTheRaceLaneCarriesNoCoverageAndTheCoverLaneNoRace holds the Makefile to
// the suite's two lanes: `make test` under -race with no coverage flag, `make
// cover` without -race and with the profile (decisions.md, 2026-10-14). Atomic
// cover counters can hide real races from the detector. This reads what the
// recipes say; racelane_race_test.go catches coverage that reaches a -race run
// any other way (GOFLAGS, a variable).
func TestTheRaceLaneCarriesNoCoverageAndTheCoverLaneNoRace(t *testing.T) {
	lane := func(target string) []string {
		var tests []string
		for _, cmd := range makeRecipeCommands(t, target) {
			if strings.HasPrefix(cmd, "go test ") {
				tests = append(tests, cmd)
			}
		}
		if len(tests) != 1 {
			t.Fatalf("`make %s` runs %d `go test` commands, want exactly one: %v\n"+
				"each target is one lane and `make ci` runs both", target, len(tests), tests)
		}
		return strings.Fields(tests[0])
	}
	isRace := func(arg string) bool { return arg == "-race" }
	isCover := func(arg string) bool { return strings.HasPrefix(arg, "-cover") }

	race := lane("test")
	if !slices.ContainsFunc(race, isRace) {
		t.Errorf("`make test` is the race lane and has no -race: %v", race)
	}
	if slices.ContainsFunc(race, isCover) {
		t.Errorf("`make test` carries a coverage flag under -race: %v\n"+
			"atomic cover counters hide real data races from the detector; coverage "+
			"belongs to `make cover`, which runs without -race", race)
	}

	cover := lane("cover")
	if slices.ContainsFunc(cover, isRace) {
		t.Errorf("`make cover` runs under -race: %v\n"+
			"that makes it a weaker race lane than `make test` and drops the "+
			"no-detector run decisions.md says the suite needs", cover)
	}
	if !slices.ContainsFunc(cover, func(arg string) bool { return strings.HasPrefix(arg, "-coverprofile=") }) {
		t.Errorf("`make cover` writes no coverage profile, so the gate would read nothing: %v", cover)
	}
}

// goTestDefaultTimeout is what `go test` uses when no -timeout is given (`go
// help testflag`).
const goTestDefaultTimeout = 10 * time.Minute

// TestEachLanesTimeoutIsUnderTheCIJobs holds the lanes' go test -timeouts, added up,
// within the workflow test job's timeout-minutes. A package timeout names the test
// that hung and dumps every goroutine; the runner killing the job says nothing, the
// failure testTimeout in cmd/wake/main_test.go was written against. The lanes run
// one after the other in that job, so a hang in the second can come after the
// first took its whole timeout; equal is the most the job allows, with both firing
// at the same minute. It reads the recipes, not GOFLAGS. The lower bound, above
// the slowest healthy package, is measured (the Makefile's RACE_TIMEOUT and
// COVER_TIMEOUT).
func TestEachLanesTimeoutIsUnderTheCIJobs(t *testing.T) {
	job := workflowJobTimeout(t, "test")
	var lanes time.Duration
	for _, target := range []string{"test", "cover"} {
		lanes += laneTimeout(t, target)
	}
	if lanes > job {
		t.Errorf("`make test` and `make cover` let packages run %v between them, and the workflow's test job is killed at %v.\n"+
			"A hang in the second lane after the first ran its whole timeout is reported by the runner's kill, "+
			"which names no test and dumps no goroutine; keep the lanes' -timeouts, added up, within the job's timeout-minutes.", lanes, job)
	}
}

// TestEachLaneTakesItsTimeoutFromAKnob holds each lane's recipe to `-timeout=$(KNOB)`:
// a recipe flag beats GOFLAGS, so a machine too loaded for the default raises it for
// one gate (`make cover COVER_TIMEOUT=40m`). Without the knob a lane runs go test's
// 10m, which a loaded cmd/wake overran with no failing test.
func TestEachLaneTakesItsTimeoutFromAKnob(t *testing.T) {
	for target, knob := range map[string]string{"test": "RACE_TIMEOUT", "cover": "COVER_TIMEOUT"} {
		want := "-timeout=$(" + knob + ")"
		if !slices.ContainsFunc(makeRecipeCommands(t, target), func(cmd string) bool {
			return strings.HasPrefix(cmd, "go test ") && slices.Contains(strings.Fields(cmd), want)
		}) {
			t.Errorf("`make %s` runs go test without %s, so a machine too loaded for the lane's "+
				"timeout cannot raise it for one gate (`make %s %s=40m`)", target, want, target, knob)
		}
	}
}

// laneTimeout is the package timeout a lane's go test runs under: its -timeout
// (or -test.timeout), with a Makefile variable resolved, else go test's default.
func laneTimeout(t *testing.T, target string) time.Duration {
	t.Helper()
	for _, cmd := range makeRecipeCommands(t, target) {
		if !strings.HasPrefix(cmd, "go test ") {
			continue
		}
		fields := strings.Fields(cmd)
		for i, f := range fields {
			name, v, joined := strings.Cut(strings.TrimLeft(f, "-"), "=")
			if !strings.HasPrefix(f, "-") || (name != "timeout" && name != "test.timeout") {
				continue
			}
			if !joined && i+1 < len(fields) {
				v = fields[i+1]
			}
			resolved := makeVariable(t, v)
			d, err := time.ParseDuration(resolved)
			if err != nil {
				t.Fatalf("`make %s` gives -timeout %s = %q, which is not a duration: %v", target, v, resolved, err)
			}
			if d <= 0 {
				t.Fatalf("`make %s` gives -timeout %s = %q, which turns go test's timeout off: a hang there is never reported",
					target, v, resolved)
			}
			return d
		}
	}
	return goTestDefaultTimeout
}

// makeVariable is v with a whole $(NAME) replaced by what the Makefile assigns
// NAME, as make expands a recipe; anything else comes back as it is.
func makeVariable(t *testing.T, v string) string {
	t.Helper()
	inner, opened := strings.CutPrefix(v, "$(")
	name, closed := strings.CutSuffix(inner, ")")
	if !opened || !closed {
		return v
	}
	b, err := os.ReadFile(filepath.Join(repoRoot, makefileFile))
	if err != nil {
		t.Fatalf("read %s: %v", makefileFile, err)
	}
	for _, line := range strings.Split(string(b), "\n") {
		lhs, rhs, assigns := strings.Cut(line, "=")
		if assigns && strings.TrimSpace(strings.TrimRight(strings.TrimSpace(lhs), "?:")) == name {
			return strings.TrimSpace(rhs)
		}
	}
	t.Fatalf("%s names %s, which the %s never assigns", v, name, makefileFile)
	return ""
}

// workflowJobTimeout reads one job's own timeout-minutes from the workflow, by
// the same line scan workflowCommands uses: the key at a job's indent, never a
// step's.
func workflowJobTimeout(t *testing.T, job string) time.Duration {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(repoRoot, workflowFile))
	if err != nil {
		t.Fatalf("read %s: %v", workflowFile, err)
	}
	in := false
	for _, line := range strings.Split(string(b), "\n") {
		if strings.HasPrefix(line, "  ") && !strings.HasPrefix(line, "   ") && strings.HasSuffix(line, ":") {
			in = strings.TrimSpace(line) == job+":"
			continue
		}
		v, ok := strings.CutPrefix(line, "    timeout-minutes:")
		if !in || !ok {
			continue
		}
		minutes, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			t.Fatalf("%s: the %s job's timeout-minutes %q is not a whole number: %v", workflowFile, job, v, err)
		}
		return time.Duration(minutes) * time.Minute
	}
	t.Fatalf("%s has no timeout-minutes on its %s job, so there is no bound to hold the lanes under", workflowFile, job)
	return 0
}
