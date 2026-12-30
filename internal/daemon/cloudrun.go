package daemon

import (
	"context"

	"github.com/DilanDoshi/wake/internal/core"
)

// cloudRunner is everything Wake does to a cloud session, and the one seam the
// tests replace. The real one runs the operator's own claude (cloudclaude.go);
// none of these touches the login, which is claude's.
type cloudRunner interface {
	// Rows lists the account's cloud sessions through the long-lived helper, which
	// it starts on first use.
	Rows(ctx context.Context) ([]core.CloudRow, error)
	// Start creates a cloud session from dir, under a terminal claude insists on.
	Start(ctx context.Context, dir string, cfg core.CloudStartConfig) (core.CloudStart, error)
	// Send hands one message to a session, or says why claude refused it.
	Send(ctx context.Context, id, text string) error
	// Copy copies a session's conversation down into the file dst, which Wake owns. repo is
	// the repository the session was cloned from when known ("" otherwise): claude only copies
	// such a session down from a checkout of it. The repository claude said it needed, if it
	// said, comes back so the row can keep it.
	Copy(ctx context.Context, id, repo, dst string) (needs string, err error)
	// CopyHome copies a session down as a local conversation in dir, a clean checkout of its
	// repository, and leaves it where claude keeps conversations, so `--resume` finds it. It
	// returns the local conversation's id.
	CopyHome(ctx context.Context, id, dir string) (string, error)
	// Close ends the helper. Idempotent.
	Close()
}
