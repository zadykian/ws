package guest

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// mark is what the first line of each file that ws writes holds.
const mark = "Written by github.com/zadykian/ws"

// signing checks claude's rules, git's signing by the host's agent, and gh's and git's way to
// GitHub by the host's git proxy.
func signing(t *testing.T) {
	t.Helper()
	// The rules that each session loads (ubuntu/roles/claude/README.md#the-rules).
	e2e.Check(t, "root's ~/.claude/rules holds ws.md, a link of ws's, and ws-guest.md", guestRules)
	e2e.Check(t, "root signs a commit, git verifies it, and it holds one co-author trailer", signedCommit)
	// The guest holds no private key, under any name, a hand-made key for GitHub included. git's
	// program names the host's agent, so a commit signs from an environment with no agent too
	// (ubuntu/roles/git/README.md#signing).
	// grep exits 1 where it finds none, and 2 where the search itself failed.
	e2e.Check(t, "the guest holds no private key in /root/.ssh", func(ctx context.Context) error {
		return e2e.Run(ctx, "grep", "-rqF", "PRIVATE KEY", "/root/.ssh").Exits(1)
	})
	e2e.Check(t, "the guest's old signing key is gone", absent("/root/.ssh/ws-sign"))
	e2e.Check(t, "git's gpg.ssh.program is the agent's script",
		printing("/etc/ws/agent-ssh-keygen", "git", "config", "--get", "gpg.ssh.program"))
	e2e.Check(t, "a commit from a cleared environment signs and verifies", clearedCommit)
	e2e.Check(t, "ws ubuntu ssh list shows the signing key ws-sign, from the host", signingKeyListed)
	// gh holds no token: its login is the placeholder, and it calls the host's git proxy by its
	// socket (ubuntu/roles/devtools/README.md#gh).
	e2e.Check(t, "gh's login holds the placeholder alone", ghPlaceholder)
	e2e.Check(t, "gh calls GitHub by the git proxy's socket", printing("/var/lib/ws/handles/git-proxy-gh.sock",
		"env", "GH_TELEMETRY=0", "gh", "config", "get", "http_unix_socket"))
	// git leads GitHub's URLs, ssh's forms too, to the git proxy's port, and holds no credential
	// program (ubuntu/roles/git/README.md#git-credentials).
	for _, url := range []string{"https://github.com/zadykian/ws", "git@github.com:zadykian/ws"} {
		e2e.Check(t, "git leads "+url+" to the git proxy",
			printing("http://127.0.0.1:14380/github.com/zadykian/ws", "git", "ls-remote", "--get-url", url))
	}
	e2e.Check(t, "root's git holds no credential program", refused("git", "config", "--get-regexp", "^credential[.]"))
}

// guestRules holds where ws.md is mise's link into the tree, and ws-guest.md is ws's file, with the
// default address. The first line of each holds ws's mark.
func guestRules(context.Context) error {
	const rules = "/root/.claude/rules"
	info, err := os.Lstat(rules + "/ws.md")
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink == 0 {
		return errors.New(rules + "/ws.md is no link")
	}
	var guest string
	for _, name := range []string{"ws.md", "ws-guest.md"} {
		body, err := os.ReadFile(rules + "/" + name) //nolint:gosec // a file of ws's that the case names
		if err != nil {
			return err
		}
		if first, _, _ := strings.Cut(string(body), "\n"); !strings.Contains(first, mark) {
			return fmt.Errorf("%s/%s: its first line %q lacks %q", rules, name, first, mark)
		}
		guest = string(body)
	}
	if !strings.Contains(guest, " 127.0.0.1.") {
		return errors.New(rules + "/ws-guest.md lacks the default address 127.0.0.1")
	}
	return nil
}

// newRepo makes a repository in a new temp dir, its branch main, and gives the dir.
func newRepo(ctx context.Context) (string, error) {
	repo, err := os.MkdirTemp("", "ws-commit.")
	if err != nil {
		return "", err
	}
	if err := e2e.Run(ctx, "git", "-C", repo, "-c", "init.defaultBranch=main", "init", "-q").Exits(0); err != nil {
		return "", errors.Join(err, os.RemoveAll(repo))
	}
	return repo, nil
}

// trailer is the co-author trailer that ws's hook adds to each commit.
const trailer = "Co-authored-by: zadykian <me@zadykian.dev>"

// signedCommit holds where an empty commit in a new repository is signed by the host's agent,
// verifies, and carries the one trailer of ws's hook. The file's text alone cannot tell that git
// opens a path, or runs the hook.
func signedCommit(ctx context.Context) (err error) {
	repo, err := newRepo(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(repo)) }()
	if err := e2e.Run(ctx, "git", "-C", repo, "commit", "-q", "--allow-empty", "-m", "check").Exits(0); err != nil {
		return err
	}
	status, err := text(ctx, "git", "-C", repo, "log", "-1", "--format=%G?")
	if err != nil {
		return err
	}
	body, err := text(ctx, "git", "-C", repo, "log", "-1", "--format=%B")
	if err != nil {
		return err
	}
	trailers := 0
	for line := range strings.Lines(body) {
		if strings.TrimSuffix(line, "\n") == trailer {
			trailers++
		}
	}
	if status != "G" || trailers != 1 {
		return fmt.Errorf("got signature %s, %d trailer(s), want signature G, 1 trailer", status, trailers)
	}
	return nil
}

// clearedCommit holds where a commit from an environment of HOME alone signs and verifies. HOME
// stays, as git finds root's config by it.
func clearedCommit(ctx context.Context) (err error) {
	repo, err := newRepo(ctx)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(repo)) }()
	cleared := []string{"env", "-i", "HOME=/root", "/usr/bin/git", "-C", repo}
	if err := e2e.Run(ctx, append(cleared, "commit", "-q", "-S", "--allow-empty", "-m", "check")...).Exits(0); err != nil {
		return err
	}
	return e2e.Run(ctx, append(cleared, "verify-commit", "HEAD")...).Exits(0)
}

// signingKeyListed holds where ws ubuntu ssh list shows ws-sign from the store host. Its .pub has
// no key file beside it, and the host's agent lists it.
func signingKeyListed(ctx context.Context) error {
	keys, err := text(ctx, ws, "ubuntu", "ssh", "list")
	if err != nil {
		return err
	}
	for line := range strings.Lines(keys) {
		fields := strings.Split(strings.TrimSuffix(line, "\n"), "\t")
		if len(fields) > 3 && fields[0] == "ws-sign" && fields[3] == "host" {
			return nil
		}
	}
	return fmt.Errorf("ws ubuntu ssh list shows no ws-sign from the host:\n%s", keys)
}

// placeholder matches gh's login line of the placeholder, which the git proxy takes.
var placeholder = regexp.MustCompile(`^[[:space:]]*oauth_token: ws-git-proxy$`)

// ghPlaceholder holds where each login line of gh's hosts.yml holds the placeholder.
func ghPlaceholder(context.Context) error {
	const hosts = "/root/.config/gh/hosts.yml"
	body, err := os.ReadFile(hosts)
	if err != nil {
		return err
	}
	logins, placeholders := 0, 0
	for line := range strings.Lines(string(body)) {
		line = strings.TrimSuffix(line, "\n")
		if strings.Contains(line, "oauth_token:") {
			logins++
		}
		if placeholder.MatchString(line) {
			placeholders++
		}
	}
	if err := e2e.Equal(placeholders, logins); err != nil {
		return fmt.Errorf("%s: lines of the placeholder against login lines: %w", hosts, err)
	}
	return nil
}
