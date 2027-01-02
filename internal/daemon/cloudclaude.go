package daemon

// The real cloudRunner: the operator's own claude, run as a bounded command that
// ends by itself, or the one long-lived helper (cloudhelper.go). Nothing here
// reads or keeps a credential: every command inherits the environment an agent
// runs in, less the API keys a cloud session cannot use.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/DilanDoshi/wake/internal/core"
)

const (
	// cloudSendDeadline bounds one message: claude answers in about a second.
	cloudSendDeadline = 30 * time.Second
	// cloudCopyDeadline bounds one copy-down: it measured 2 s.
	cloudCopyDeadline = 60 * time.Second
	// cloudCopyBytes bounds a copy Wake keeps: a measured one is about 1 MB.
	cloudCopyBytes = 256 << 20
)

type claudeCloud struct {
	s      *server
	helper cloudHelper
}

func newClaudeCloud(s *server) *claudeCloud { return &claudeCloud{s: s} }

// helperDir is where the helper and the copies run: a directory Wake owns beside
// the socket, empty of a repository, so claude finds nothing of the operator's to
// load there.
func (c *claudeCloud) workRoot() string {
	return filepath.Join(filepath.Dir(c.s.socket), cloudDirName, cloudWorkDirName)
}

func (c *claudeCloud) Rows(ctx context.Context) ([]core.CloudRow, error) {
	if err := os.MkdirAll(c.workRoot(), 0o700); err != nil {
		return nil, fmt.Errorf("the cloud directory: %w", err)
	}
	return c.helper.rows(ctx, func(ctx context.Context) (*exec.Cmd, error) {
		return core.CloudHelperCommand(c.s.life, c.workRoot()), nil
	})
}

func (c *claudeCloud) Close() { c.helper.stop() }

// Send runs `claude --print --cloud <id>` with the message. claude prints its
// answer as JSON even when it refuses, so that is read first; a run that printed
// none is reported with what it said on stderr.
func (c *claudeCloud) Send(ctx context.Context, id, text string) error {
	ctx, cancel := c.s.boundedByDaemon(ctx, cloudSendDeadline)
	defer cancel()
	cmd := core.CloudSendCommand(ctx, c.workRoot(), id, text)
	var out, errOut capped
	cmd.Stdout, cmd.Stderr = &out, &errOut
	runErr := cmd.Run()
	endGroup(cmd)
	if reply, ok := core.CloudSendFromOutput(out.buf.Bytes()); ok {
		if reply.OK {
			return nil
		}
		return errors.New(reply.Error)
	}
	if runErr != nil {
		return fmt.Errorf("claude could not send it: %v: %s", runErr, tailOf(errOut.buf.String()))
	}
	return errors.New("claude answered neither that it took the message nor why not")
}

// Copy teleports the session into a folder Wake made, reads the copy claude wrote under
// its projects tree and keeps it as dst, removing claude's own. The copy-down needs a
// local command to make claude write the file; the bare /list-agents is the cheapest, and
// a run that reached a model is refused.
//
// **A session cloned from GitHub is copied down only from a checkout of that repository**
// (verified 2.1.358): Wake keeps one bare-bones folder per repository for it (`git init`
// and an origin, no commits and no fetch: the user's own checkout is never touched), and a
// session with no repository, or an uploaded one, is copied from an empty folder. A refusal
// that names the repository it needs is retried once in that folder.
func (c *claudeCloud) Copy(ctx context.Context, id, repo, dst string) (string, error) {
	if err := os.MkdirAll(c.workRoot(), 0o700); err != nil {
		return "", fmt.Errorf("the cloud directory: %w", err)
	}
	needs, tried := repo, map[string]bool{}
	for range 2 {
		if tried[needs] {
			break
		}
		tried[needs] = true
		local, hint, err := c.copyIn(ctx, id, needs)
		if err == nil {
			return needs, keepCopy(local, dst)
		}
		next, said := core.TeleportCheckoutRepo(hint)
		switch {
		case said && next != needs:
			needs = next
		case needs != "":
			needs = "" // an uploaded session wants no repository's folder
		default:
			return "", err
		}
	}
	return "", errors.New("claude would not copy that session down from a folder of its repository or from an empty one")
}

// copyIn runs the copy-down in the folder for repo and returns the local conversation it
// opened, or what claude said instead.
func (c *claudeCloud) copyIn(ctx context.Context, id, repo string) (local, said string, err error) {
	dir, cleanup, err := c.readingDir(ctx, repo)
	if err != nil {
		return "", "", err
	}
	defer cleanup()
	ctx, cancel := c.s.boundedByDaemon(ctx, cloudCopyDeadline)
	defer cancel()
	ask, err := core.EncodeUserMessage(slashPrefix+listAgentsVerb, nil, "", false)
	if err != nil {
		return "", "", err
	}
	cmd := core.TeleportCommand(ctx, dir, id)
	cmd.Stdin = bytes.NewReader(ask)
	var out, errOut capped
	cmd.Stdout, cmd.Stderr = &out, &errOut
	runErr := cmd.Run()
	endGroup(cmd)
	if core.ModelRan(out.buf.Bytes()) {
		return "", "", errModelTurn
	}
	if local = copiedSessionID(out.buf.Bytes()); local != "" {
		return local, "", nil
	}
	said = errOut.buf.String() + " " + out.buf.String()
	if runErr != nil {
		return "", said, fmt.Errorf("claude could not copy that session down: %v: %s", runErr, tailOf(said))
	}
	return "", said, errors.New("claude copied nothing down")
}

// readingDir is the folder a copy-down runs in: a made one for a repository, kept between
// copies, or a fresh empty one, removed after, for none.
func (c *claudeCloud) readingDir(ctx context.Context, repo string) (string, func(), error) {
	if repo == "" {
		dir, err := os.MkdirTemp(c.workRoot(), "copy-")
		if err != nil {
			return "", func() {}, fmt.Errorf("a directory to copy into: %w", err)
		}
		return dir, func() { _ = os.RemoveAll(dir) }, nil
	}
	if !core.ValidRepoName(repo) {
		return "", func() {}, fmt.Errorf("%q is not a repository name", repo)
	}
	dir := filepath.Join(c.workRoot(), "read", strings.ReplaceAll(repo, "/", "__"))
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", func() {}, fmt.Errorf("a folder for %s: %w", repo, err)
	}
	if _, err := os.Stat(filepath.Join(dir, ".git")); err != nil {
		if err := writeBareCheckout(dir, repo); err != nil {
			return "", func() {}, fmt.Errorf("a folder for %s: %w", repo, err)
		}
	}
	return dir, func() {}, nil
}

// CopyHome is Copy run in the directory the conversation is to continue in, with
// claude's own copy left where it wrote it: that file is the conversation a resume
// reads.
func (c *claudeCloud) CopyHome(ctx context.Context, id, dir string) (string, error) {
	ctx, cancel := c.s.boundedByDaemon(ctx, cloudCopyDeadline)
	defer cancel()
	ask, err := core.EncodeUserMessage(slashPrefix+listAgentsVerb, nil, "", false)
	if err != nil {
		return "", err
	}
	cmd := core.TeleportCommand(ctx, dir, id)
	cmd.Stdin = bytes.NewReader(ask)
	var out, errOut capped
	cmd.Stdout, cmd.Stderr = &out, &errOut
	runErr := cmd.Run()
	endGroup(cmd)
	if core.ModelRan(out.buf.Bytes()) {
		return "", errModelTurn
	}
	if local := copiedSessionID(out.buf.Bytes()); local != "" {
		return local, nil
	}
	if runErr != nil {
		return "", fmt.Errorf("claude could not copy that session down: %v: %s", runErr, tailOf(errOut.buf.String()+" "+out.buf.String()))
	}
	return "", errors.New("claude copied nothing down")
}

// copiedSessionID is the local conversation a teleport run opened: its first
// init's session id.
func copiedSessionID(out []byte) string {
	for line := range bytes.Lines(out) {
		events, err := core.DecodeLine(line)
		if err != nil {
			continue
		}
		for _, ev := range events {
			if ev.Session != nil && ev.SessionID != "" {
				return ev.SessionID
			}
		}
	}
	return ""
}

// keepCopy moves claude's copy of a conversation to dst, where it is Wake's: one
// file per cloud agent, replaced at each read. A file claude wrote that Wake did
// not keep would stay a megabyte beside the operator's own transcripts for ever.
func keepCopy(local, dst string) error {
	src, ok := transcriptNamed(local)
	if !ok {
		return errors.New("claude wrote no copy of that session to read")
	}
	// Whatever happens next, claude's own file does not stay among the operator's transcripts,
	// nor the project folder it made for a folder of Wake's if that is all it holds.
	defer func() {
		if err := os.Remove(src); err != nil && !os.IsNotExist(err) {
			logf("wake: could not remove claude's copy of a cloud conversation: %v", err)
		}
		_ = os.Remove(filepath.Dir(src)) // refused while anything else is in it
	}()
	info, err := os.Stat(src)
	if err != nil || info.Size() > cloudCopyBytes {
		return fmt.Errorf("the copy of that session is unreadable or larger than %d MB", cloudCopyBytes>>20)
	}
	data, err := os.ReadFile(src)
	if err != nil {
		return fmt.Errorf("reading the copy: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return fmt.Errorf("the cloud directory: %w", err)
	}
	return WriteFileAtomically(dst, "cloud conversation", data, cloudBookPerm)
}

// transcriptNamed is a transcript under any project directory by its file name,
// for an id claude minted rather than Wake (transcriptPath refuses those).
func transcriptNamed(id string) (string, bool) {
	projects := ProjectsDir()
	dirs, err := projectDirs(projects)
	if err != nil {
		return "", false
	}
	for _, e := range dirs {
		path := filepath.Join(projects, e.Name(), id+".jsonl")
		if _, ok := regularTranscript(path); ok {
			return path, true
		}
	}
	return "", false
}

// tailOf is the last of what a process said, on one line.
func tailOf(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	const most = 480
	if len(text) > most {
		text = "…" + text[len(text)-most:]
	}
	return text
}

// writeBareCheckout makes dir a git checkout of repo as git reads one - a HEAD, the object and
// ref directories and a config naming the remote - with no commit and no network: all
// claude asks of the folder is which repository it is a checkout of. Written by hand rather
// than by `git`, so Wake needs no git for it.
func writeBareCheckout(dir, repo string) error {
	for _, sub := range []string{"objects", "refs/heads", "refs/tags"} {
		if err := os.MkdirAll(filepath.Join(dir, ".git", sub), 0o700); err != nil {
			return err
		}
	}
	config := "[core]\n\trepositoryformatversion = 0\n\tbare = false\n[remote \"origin\"]\n\turl = https://github.com/" + repo + "\n"
	for name, text := range map[string]string{"HEAD": "ref: refs/heads/main\n", "config": config} {
		if err := os.WriteFile(filepath.Join(dir, ".git", name), []byte(text), 0o600); err != nil {
			return err
		}
	}
	return nil
}
