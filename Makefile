.PHONY: build test cover lint ci quick soak live drift pgo run tidy clean help

BIN        := bin/wake
PKG        := ./...

# The coverage floor, applied to every package rather than to the total. The
# reasoning is in scripts/covergate.awk.
COVER_MIN  := 80

# There is no exemption. cmd/wake had one at 76% while `attach` was untestable -
# it opened a terminal on the first line that mattered - and the gate was built
# to fail once the package outgrew it so the exemption would be deleted rather
# than forgotten. That is what happened: `attach` now waits for the daemon to
# confirm the spawn before it builds a TUI, so its refusal paths are reachable
# from a test, and the package cleared the floor on its own.

# How long `make soak` runs. Short enough to be worth running in a review,
# and the only thing that changes for the advertised hour: SOAK_DURATION=1h.
SOAK_DURATION ?= 30s

# The race lane's package timeout. internal/ui takes 630-790s under -race (648s
# measured on a quiet machine, 2026-11-07) and ~900s under load, past go test's
# 10m default, which failed a bare `make ci` with no failing test. 20m is a
# third over the worst; with COVER_TIMEOUT it adds up to no more than the workflow
# job's timeout-minutes (citarget_test.go holds that). A recipe flag beats GOFLAGS,
# so a gate on a machine too loaded for it says RACE_TIMEOUT=40m.
RACE_TIMEOUT ?= 20m

# The plain lane's package timeout: go test's own 10m default, which is what the lane
# has always run under, so CI's budget is unchanged. cmd/wake, its slowest package,
# ran 382s at a load average of 34-61 (2026-12-18) and past 10m in gates at 20-100
# (`panic: test timed out`, no failing test), so a gate on a machine that loaded says
# COVER_TIMEOUT=40m: a recipe flag beats GOFLAGS. Raising the default needs the
# workflow job's timeout-minutes raised first (the owner's call; citarget_test.go
# holds the two lanes, added up, within it, and that each lane names its knob).
COVER_TIMEOUT ?= 10m

help: ## Show available targets
	@grep -hE '^[a-z-]+:.*?## ' $(MAKEFILE_LIST) | awk 'BEGIN{FS=":.*?## "}{printf "  \033[33m%-8s\033[0m %s\n", $$1, $$2}'

# WAKE_SOCKET points every target that can start a daemon at a scratch path,
# so nothing run through this Makefile can reach the socket a real fleet uses.
#
# This exists because it did not. An agent cleaning up a daemon its own test had
# leaked ran `go run ./cmd/wake stop` with no WAKE_SOCKET set, so it resolved to
# ~/.wake/daemon.sock and stopped the owner's fleet - three sessions, two of
# whose transcripts were not on disk to recover. `wake stop` is the one
# irreversible verb in this project, and the safe path required remembering an
# environment variable while the dangerous one was the default.
#
# The default is right for a user and wrong for a working tree. This closes the
# working tree. It does NOT close a bare `go run ./cmd/wake ...` typed by hand -
# see the rule in CLAUDE.md, which is the only thing that covers that.
WAKE_SOCKET ?= $(shell mktemp -d)/wake.sock
export WAKE_SOCKET

build: ## Compile the wake binary
	go build -o $(BIN) ./cmd/wake

run: build ## Build and start wake
	$(BIN)

# Two lanes, one per target, and `make ci` runs both. Never coverage under -race:
# atomic cover counters can hide real races (decisions.md, 2026-10-14).
test: ## Run the suite under the race detector (`make cover` is the plain lane)
	go test $(PKG) -race -count=1 -timeout=$(RACE_TIMEOUT)

cover: ## Run the suite without the detector and enforce the coverage gate on every package
	go test $(PKG) -count=1 -timeout=$(COVER_TIMEOUT) -coverprofile=coverage.out
	@go tool cover -func=coverage.out | tail -1
	@# Nothing is exempt. The gate still takes the two exemption variables
	@# because that is its interface, and empty is how "no package is exempt" is
	@# spelled - which keeps the seam visible for the next package that needs a
	@# temporary floor.
	@#
	@# Deleting the exemption is also what makes the gate's *own* first guard
	@# load-bearing. covergate.awk says so in its END block: an unset or renamed
	@# COVER_MIN arrives as the empty string, compares as 0 and passes every
	@# package, and while an exemption existed that was caught only by accident -
	@# the ratchet fired first, because any package is at or above a floor of
	@# zero. With no exemption the ratchet never runs, and the min check is the
	@# only thing between a typo here and a gate that reports green over nothing.
	@awk -v min=$(COVER_MIN) -v xpkg='' -v xmin='' \
	  -f scripts/covergate.awk coverage.out

# golangci-lint's cache is keyed by package contents, not paths, so a shared one
# hands this checkout another worktree's findings under that worktree's paths;
# once that worktree is removed, its //nolint cannot be read and the finding is
# reported here. A cache per checkout goes with its worktree; a set one still wins.
lint: ## Run golangci-lint
	GOLANGCI_LINT_CACHE="$${GOLANGCI_LINT_CACHE:-$(CURDIR)/.lintcache}" golangci-lint run

# Everything CI runs, in one command, for the days CI cannot run it - a spend
# cap, an outage, or a change nobody wants to burn ten-times-billed macOS
# minutes iterating on. The runner is macos-latest and so is the machine this
# is for, which is the whole reason it can stand in at all: the workflow header
# says the platform is the point.
#
# It is a second copy of that step list, which is the thing this project
# otherwise forbids. What makes it allowed is that it cannot drift in silence:
# internal/core's TestMakeCIRunsEveryStepTheWorkflowRuns reads both files and
# requires the same set of commands, so a step added to one and not the other
# is a build failure rather than a local check that quietly proves less than it
# claims. A stand-in nobody can trust is worse than no stand-in.
#
# The cheap jobs go first so a typo fails in seconds rather than after two
# suite runs. Within the test job the workflow's own order is kept: build
# before test, because the tests do not build cmd/wake and would not notice it
# was broken.
#
# Two things it does not replicate, both of them structural. A clean checkout:
# this runs the working tree, which is the point. And a second machine: the
# runner is slower and busier, which is where load-sensitive tests fail and
# this cannot make them.
ci: ## Run every step CI runs (see .github/workflows/ci.yml)
	@echo "TMPDIR=$$TMPDIR ($$(printf %s "$$TMPDIR" | wc -c | tr -d ' ') bytes) - CI pins its own; whether it fits sun_path is measured by internal/daemon"
	golangci-lint config verify
	$(MAKE) lint
	go mod tidy -diff
	$(MAKE) build
	GOOS=windows go build ./...
	$(MAKE) test
	$(MAKE) cover

# NOT the gate, and nothing cites it. Go's test cache keys on the environment a
# test reads, so WAKE_SOCKET is pinned to a stable scratch path (decisions.md).
quick: export WAKE_SOCKET := $(or $(patsubst %/,%,$(TMPDIR)),/tmp)/wake-quick/wake.sock
quick: ## NOT the gate: build, lint and a cached plain suite, for iterating
	@mkdir -p $(dir $(WAKE_SOCKET))
	$(MAKE) build
	$(MAKE) lint
	go test $(PKG)

soak: ## 20 fake sessions replaying fixtures, then the same through a daemon (SOAK_DURATION=1h make soak for the long one)
	@# The guard exists because this target was a green no-op for the whole of
	@# Phase 1: there was no TestSoak anywhere in the tree, and `go test -run`
	@# reports "ok ... [no tests to run]" and exits 0 when its pattern matches
	@# nothing. -list matches without running, so this fails loudly instead.
	@go test ./internal/core -tags=soak -list='^TestSoak$$' | grep -qx TestSoak \
	  || { echo "no TestSoak under -tags=soak: this target would pass without running anything"; exit 1; }
	@go test ./internal/daemon -tags=soak -list='^TestSoakDaemon$$' | grep -qx TestSoakDaemon \
	  || { echo "no TestSoakDaemon under -tags=soak: this target would pass without running anything"; exit 1; }
	go test ./internal/core -race -run TestSoak -timeout 90m -tags=soak -v -soak.duration=$(SOAK_DURATION)
	@# The daemon lane. core churns sessions in-process; a leak that costs one
	@# goroutine per connection or one process per lifecycle only accumulates
	@# once there is a socket and clients on it.
	go test ./internal/daemon -race -run TestSoakDaemon -timeout 90m -tags=soak -v -soak.duration=$(SOAK_DURATION)

# The release gate's scenarios (cmd/wake/livegate_*_unix_test.go): one per bug the
# v0.1.20 live QA found by hand, and the reopen. Named here so the guard below can
# fail a target whose scenario was renamed away.
LIVE_GATE_TESTS := TestLiveRewindRedrawsThePaneAndKeepsTheReplacement \
  TestLiveRewindToTheOnlyPromptIsAcceptedAndEmptiesThePane \
  TestLiveRewindBehindASteerIsAccepted \
  TestLiveTakeBackInMainChatNeverRunsTheLine \
  TestLiveQuitReopensTheFleetAsLeft
LIVE_GATE_RUN := ^($(shell echo $(LIVE_GATE_TESTS) | tr ' ' '|'))$$
# What every live `go test` starts without: an API key would bill, a session marker stops
# transcripts being saved, and an inherited WAKE_SOCKET is the operator's own fleet.
LIVE_ENV := env $$(env | cut -d= -f1 | grep -E '^(ANTHROPIC|CLAUDE|CMUX)' | sed 's/^/-u /') -u WAKE_SOCKET

live: ## SPENDS MONEY: real `claude` agents through the pty harness: the wire probe, the release-gate scenarios, one fleet journey
	@# The only target here that costs anything, and the only one needing a
	@# network, credentials and a `claude` on disk. It is not in `ci` and never
	@# will be - CLAUDE.md's rule is that a live model may not sit on a gate, and
	@# the build tag is what keeps that true rather than this comment.
	@#
	@# Every go test below starts without ANTHROPIC*/CLAUDE*/CMUX* or WAKE_SOCKET
	@# (LIVE_ENV), and every cmd/wake test then runs on its own scratch fleet
	@# (never ~/.wake) on $$WAKE_LIVE_MODEL (a full id; Sonnet) at low effort, and
	@# removes what it put in ~/.claude (cmd/wake/livegate_unix_test.go).
	@#
	@# Read it with -v: every phase logs its rendered frame, and the frames are
	@# the deliverable. A green run nobody read has answered nothing.
	@#
	@# Same anti-vacuous guard as soak, for the same reason: `-run` against a
	@# pattern matching nothing exits 0 and reports "ok".
	@for t in TestLiveJourney $(LIVE_GATE_TESTS); do \
	  go test ./cmd/wake -tags=live -list="^$$t$$" | grep -qx "$$t" \
	    || { echo "no $$t under -tags=live: this target would pass without running it"; exit 1; }; \
	done
	@go test ./internal/core -tags=live -list='^TestLiveWire$$' | grep -qx TestLiveWire \
	  || { echo "no TestLiveWire under -tags=live: this target would pass without running anything"; exit 1; }
	@echo "This spends real money on a real model. Ctrl-C within 3s to stop."
	@sleep 3
	$(LIVE_ENV) go test ./internal/core -tags=live -run '^TestLiveWire$$' -timeout 10m -v -count=1
	@# The scenarios before the journey, so a red one stops the run before the
	@# expensive part starts.
	$(LIVE_ENV) go test ./cmd/wake -tags=live -run '$(LIVE_GATE_RUN)' -timeout 30m -v -count=1
	$(LIVE_ENV) go test ./cmd/wake -tags=live -run '^TestLiveJourney$$' -timeout 20m -v -count=1

# cmd/wake/default.pgo is the profile `go build`, `go install` and goreleaser apply to the
# binary (-pgo=auto reads default.pgo from the main package's directory). This records a new
# one: the real binary and a scripted fleet (cmd/wake/fakeagentpgo_test.go, no claude) do a
# session's mix of work for PGO_SECONDS while the window and the daemon each write a CPU
# profile (cmd/wake/pgorecord_unix.go, built only under the pgorecord tag), and the test
# merges the two into $(PGO_FILE). -trimpath keeps the machine's paths out of a public file
# and -pgo=off records the unoptimised program, so a profile never rests on the one before
# it. TMPDIR=/tmp puts the built binary, which a profile names, on a path that says nothing
# of whose machine it was. Run it on a quiet machine, from a checkout under your home
# directory (the screen tests fail under /tmp).
PGO_SECONDS ?= 240
PGO_FILE    := cmd/wake/default.pgo

pgo: ## Re-record cmd/wake/default.pgo from the real binary and scripted agents (about 6 minutes)
	@# Same anti-vacuous guard as soak: -run against a pattern matching nothing exits 0.
	@go test ./cmd/wake -tags=pgorecord -list='^TestRecordPGOProfile$$' | grep -qx TestRecordPGOProfile \
	  || { echo "no TestRecordPGOProfile under -tags=pgorecord: this target would record nothing"; exit 1; }
	TMPDIR=/tmp WAKE_PGO_OUT=$(CURDIR)/$(PGO_FILE) WAKE_PGO_SECONDS=$(PGO_SECONDS) GOFLAGS='-tags=pgorecord -trimpath -pgo=off' \
	  go test ./cmd/wake -run '^TestRecordPGOProfile$$' -count=1 -timeout 20m -v
	@ls -l $(PGO_FILE)

drift: ## Audit this machine's own claude transcripts for what the corpus would have caught (free, local, not a gate)
	@# Reads ~/.claude/projects (or WAKE_PROJECTS), which no other machine has,
	@# so it can never sit on a gate. Run it after a claude upgrade: a recording
	@# is one version, this is every version since. Prints counts and the first
	@# words of a line, which are the operator's own: never paste them anywhere public.
	@go test ./internal/core -tags=drift -list='^TestDrift$$' | grep -qx TestDrift \
	  || { echo "no TestDrift under -tags=drift: this target would pass without running anything"; exit 1; }
	go test ./internal/core -tags=drift -run '^TestDrift$$' -count=1 -v
	@go test ./internal/daemon -tags=drift -list='^TestDriftDiscovery$$' | grep -qx TestDriftDiscovery \
	  || { echo "no TestDriftDiscovery under -tags=drift: this target would pass without running anything"; exit 1; }
	go test ./internal/daemon -tags=drift -run '^TestDriftDiscovery$$' -count=1 -v

tidy: ## Sync go.mod and go.sum
	go mod tidy

clean: ## Remove build output and coverage data
	rm -rf bin dist coverage.out coverage.html
