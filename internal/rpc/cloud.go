package rpc

import "time"

// Cloud agents on the wire: a session that runs on Claude's cloud, not on this
// machine. It rides the same report as every session (SessionStatus.Cloud marks
// it), so the roster, teams, colours and @name routing are unchanged, and the
// daemon answers every frame for one in a single place (daemon/cloudhook.go):
// the local-only verbs are refused there with a sentence, the rest are served.

// FrameCloudHome brings a cloud session home: its conversation is copied down
// and resumed here as an ordinary local agent, in a clean checkout of its
// repository. SessionID is the cloud row's. The cloud session is left running.
const FrameCloudHome = "cloud_home" // client → daemon: turn a cloud agent into a local one

// FrameCloudWatch says a window has this cloud row's conversation on screen. It is
// the daemon's only reason to keep copying that conversation down while the row is
// working: one frame on open and one every WatchEvery after it, nothing else. A
// frame for a session that is no cloud row is ignored.
const FrameCloudWatch = "cloud_watch" // client → daemon: this conversation is being read

// CloudWatchEvery is how often a window repeats FrameCloudWatch; the daemon keeps
// a row watched for CloudWatchFor after the last one, so one lost frame costs nothing.
const (
	CloudWatchEvery = 15 * time.Second
	CloudWatchFor   = 40 * time.Second
)

// FrameCloudConfig sets one of the machine's cloud settings (Frame.Cloud's
// Setting and Value; see CloudFrame) and is answered by the report.
const FrameCloudConfig = "cloud_config" // client → daemon: change a cloud setting

// The settings a FrameCloudConfig names.
const (
	// CloudSettingInstructions is the file whose text opens every cloud agent's
	// first message; Team (empty for the default) says whose.
	CloudSettingInstructions = "instructions"
	// CloudSettingSaveDir is the directory each cloud agent's conversation is
	// copied into when it goes idle or finishes; empty turns saving off.
	CloudSettingSaveDir = "save_dir"
)

// CloudFrame is what a cloud verb carries beyond a frame's own fields. A pointer
// on Frame: a frame is copied by value on every event, and almost none of them
// are cloud's.
type CloudFrame struct {
	// Attach is a claude.ai/code address or a session id: the spawn takes up a
	// session started elsewhere (in the Claude app) instead of starting one.
	Attach string `json:"attach,omitempty"`
	// Task is the words that follow the instructions in a new session's first
	// message. Empty starts the session waiting for its task as a next message.
	Task string `json:"task,omitempty"`
	// Repo and Environment are the repository (an owner/name) and the cloud
	// environment a new session runs in; empty is the directory's own remote and
	// the account's default.
	Repo        string `json:"repo,omitempty"`
	Environment string `json:"environment,omitempty"`
	// Title is, with an attach, the title the session has in the cloud: the listing that
	// tells a session's state carries titles and no ids, and an attached session's title is
	// whatever the Claude app named it. Empty uses the name given to it here.
	Title string `json:"title,omitempty"`
	// Instructions overrides the instructions file for this one start; an
	// absolute path, fenced by the daemon.
	Instructions string `json:"instructions,omitempty"`
	// SaveDir overrides the directory this agent's conversation is saved into.
	SaveDir string `json:"save_dir,omitempty"`

	// Setting, Value and Team are a FrameCloudConfig's: which setting, its new
	// value, and for instructions whose (a team's name, empty for the default).
	Setting string `json:"setting,omitempty"`
	Value   string `json:"value,omitempty"`
	Team    string `json:"team,omitempty"`
}

// CloudStatus is what a cloud agent's row carries beyond a local one's. The row's
// State is the nearest local state (running is working, waiting on its operator
// is blocked, idle is idle), and StateKnown says whether claude said so at all.
type CloudStatus struct {
	// ID is claude's id for the session, `session_…`: what a message, a copy-down
	// and the app's address are built from. The row's own SessionID is Wake's.
	ID string `json:"id"`
	// URL is where the Claude app shows the session. Opened by the window, never
	// fetched.
	URL string `json:"address,omitempty"`
	// Repo is the repository the session was started on, when Wake was told.
	Repo string `json:"repo,omitempty"`
	// StateKnown is false until the state helper has listed this session, and
	// whenever it cannot (a title two sessions share, a reply it cannot read): the
	// row then draws no state and no one is told it is idle.
	StateKnown bool `json:"state_known,omitempty"`
	// Waiting is a session asking its operator something. Only the Claude app can
	// answer, so the row says so and offers the link.
	Waiting bool `json:"waiting,omitempty"`
	// ReadAt is when its conversation was last copied down, in unix milliseconds,
	// 0 before the first copy. Drawn as how stale what is on screen can be.
	ReadAt int64 `json:"read_at,omitempty"`
	// SaveDir is where this agent's conversation is saved, or "" for nowhere.
	SaveDir string `json:"save_dir,omitempty"`
	// Home is set once the conversation has been brought home as a local agent.
	Home string `json:"home,omitempty"`
}

// CloudSettings are the machine's cloud settings, on the report so `/cloud` can
// show them. The paths are the operator's own and stay on this machine.
type CloudSettings struct {
	// Instructions is the default instructions file, and Teams has a file per team
	// that overrides it for an agent on that team.
	Instructions string            `json:"instructions,omitempty"`
	Teams        map[string]string `json:"teams,omitempty"`
	// SaveDir is where conversations are saved by default.
	SaveDir string `json:"save_dir,omitempty"`
}
