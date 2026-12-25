package gitref

import (
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// maxConfigBytes bounds the read of a git config, which holds a section per branch and remote and
	// so outgrows a HEAD's one line; anything longer is not read to its end.
	maxConfigBytes = 64 << 10

	// commondirFile is where a linked worktree's git dir names the one whose config it shares.
	commondirFile = "commondir"
)

var (
	// originSection opens the section of the remote called origin (git's subsection names are case-sensitive;
	// the keyword is not) and captures what follows on its line, where git allows a key. urlLine is the line
	// that names where the remote is, and comment the trailing note git allows after a value.
	originSection = regexp.MustCompile(`^\[\s*(?i:remote)\s+"origin"\s*\]\s*(.*)$`)
	urlLine       = regexp.MustCompile(`(?i)^url\s*=\s*(.*)$`)
	comment       = regexp.MustCompile(`\s+[#;].*$`)

	// githubRemote reads a GitHub remote in any form git writes one - https, ssh, git and scp-like, with or
	// without userinfo, a port or a trailing `.git`, on github.com, its port-443 host or an ssh alias of it
	// (`github.com-work`) - and captures the owner and the repository. The names are GitHub's own characters
	// and lengths (an owner up to 39, a repository up to 100), since the answer is drawn and a name is not
	// free text.
	githubRemote = regexp.MustCompile(`(?i)^(?:[a-z][a-z0-9+.-]*://)?(?:[^@/]+@)?(?:ssh\.)?github\.com(?:-[a-z0-9_-]+)?(?::\d+)?[:/]([a-z0-9][a-z0-9_-]{0,38})/([a-z0-9._-]{1,100}?)(?:\.git)?/?$`)
)

// Origin is "owner/repo" of the GitHub repository dir's `origin` remote names, as written there, or ""
// when dir is in no repository, has no origin or has one that is not on GitHub.
//
// It reads the config file and runs nothing: the daemon asks when a session's directory changes, and a
// process per ask would cost every agent in a fleet of thirty. A linked worktree's config is the main repository's, found
// through the worktree's `commondir`. `include` and `includeIf` are not followed.
func Origin(dir string) string {
	gitDir := findGitDir(dir)
	if gitDir == "" {
		return ""
	}
	config := readUpTo(filepath.Join(commonDir(gitDir), "config"), maxConfigBytes)
	if len(config) == maxConfigBytes { // the bound may have cut a line; a half url can name another repository
		config = config[:strings.LastIndexByte(config, '\n')+1]
	}
	m := githubRemote.FindStringSubmatch(originURL(config))
	if m == nil || strings.Trim(m[2], ".") == "" { // `.` and `..` are no repository's name
		return ""
	}
	return m[1] + "/" + m[2]
}

// commonDir is the git dir whose config gitDir uses: its own, or the one a linked worktree's `commondir`
// names (relative to the worktree's git dir, as git writes it, or absolute).
func commonDir(gitDir string) string {
	rel := firstLine(readBounded(filepath.Join(gitDir, commondirFile)))
	switch {
	case rel == "":
		return gitDir
	case filepath.IsAbs(rel):
		return rel
	}
	return filepath.Join(gitDir, rel)
}

// originURL is the first non-empty `url` of the `[remote "origin"]` section, "" when there is none.
func originURL(config string) string {
	inOrigin := false
	for _, line := range strings.Split(config, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			m := originSection.FindStringSubmatch(line)
			if inOrigin = m != nil; inOrigin {
				line = m[1]
			} else {
				continue
			}
		}
		if inOrigin {
			if m := urlLine.FindStringSubmatch(line); m != nil {
				if url := strings.Trim(comment.ReplaceAllString(strings.TrimSpace(m[1]), ""), `"`); url != "" {
					return url
				}
			}
		}
	}
	return ""
}
