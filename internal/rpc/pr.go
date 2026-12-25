package rpc

// PR is one pull request a session's tools printed the address of: the repository it is in, its number, and
// whether that repository is the one the session runs in. A number alone names no repository, and a session
// that read another one's pull request showed it as its own.
type PR struct {
	// Repo is "owner/repo" as the address wrote it, drawn by the status bar: the daemon keeps only GitHub's own
	// characters in it, so it carries no control character.
	Repo string `json:"repo"`

	// Num is the pull request's number in Repo.
	Num int `json:"num"`

	// Own is whether Repo is the repository the session was running in when its tool printed the address:
	// the origin remote of its directory, read once per directory.
	Own bool `json:"own,omitempty"`
}
