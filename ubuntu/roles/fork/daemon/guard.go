package daemon

import (
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	incusrole "github.com/zadykian/ws/ubuntu/roles/incus"
)

// The bounds of a guard's check. A removal and a stop wait on the whole check, for guardLimit at
// most.
const (
	guardLimit = 5 * time.Minute
	// guardOutput bounds what the check reads of one call of git or stat: an answer past it leaves
	// the fork unchecked.
	guardOutput = 4 << 20
	// keptPaths is how many changed paths a repository's answer names, and statBatch how many
	// paths one stat reads.
	keptPaths = 8
	statBatch = 512
)

// check reads each repository that a directory of the running fork sits in, against the fork's
// birth. Work is a commit that no remote holds and no reflog held at the birth, or a path changed
// since. So a parent's work guards nothing, save a commit that only a tag holds, or a branch whose
// reflog gc expired: no reflog names it at the birth.
func (s *Service) check(ctx context.Context, n Node) Guard {
	ctx, cancel := context.WithTimeout(ctx, guardLimit)
	defer cancel()
	g := Guard{At: s.Now().UTC(), Clean: true}
	seen := map[string]bool{}
	for _, dir := range n.State.Dirs {
		top, moved, err := s.repoOf(ctx, n.Name, dir)
		// A repository's top that a command renamed leaves no repository above its gone dirs: one
		// reads clean only where its record found it outside any.
		if in, noted := n.State.InRepo[dir]; err == nil && moved && top == "" && (in || !noted) {
			err = fmt.Errorf("%w: %s", errGone, dir)
		}
		if err != nil {
			return unchecked(g.At, err.Error())
		}
		if top == "" || seen[top] {
			continue
		}
		seen[top] = true
		r, err := s.work(ctx, n.Name, top, n.State.Born)
		if err != nil {
			return unchecked(g.At, fmt.Sprintf("%s: %v", top, err))
		}
		if r.Commits > 0 || len(r.Changed) > 0 {
			g.Clean = false
			g.Repos = append(g.Repos, r)
		}
	}
	return fitGuard(g)
}

// git runs git in the fork, on the repository at dir, and returns its exit code and its output.
// Optional locks stay off, so that a check writes no index; safe.directory lets root read a
// repository of another owner, which git would refuse as no repository. LC_ALL keeps the messages
// that tell no repository from a fault in one language.
func (s *Service) git(ctx context.Context, name, dir string, args ...string) (int, []byte, error) {
	argv := append([]string{"env", "LC_ALL=C", "git", "-c", "safe.directory=*", "-c", "core.fsmonitor=false", "--no-optional-locks", "-C", dir}, args...)
	out, err := s.in(name).Run(ctx, incusrole.Probe.UpTo(guardOutput), argv...)
	var exit *incusrole.Exit
	switch {
	case err == nil:
		return 0, out, nil
	case errors.As(err, &exit) && exit.Code == gitNoRepo && strings.Contains(exit.Stderr, "fatal: not a git repository (or any"):
		return exit.Code, out, nil
	case errors.As(err, &exit) && exit.Code == gitNoRepo && strings.Contains(exit.Stderr, "fatal: cannot change to"):
		return exit.Code, nil, fmt.Errorf("%w: %s", errGone, dir)
	}
	return -1, nil, fmt.Errorf("git %s: %w", args[0], err)
}

// gitNoRepo is git's exit code where a directory holds no repository. A directory that is gone and
// a broken repository exit so too, which only git's message tells apart.
const gitNoRepo = 128

// errGone is git's answer where the directory it should start in is gone.
var errGone = errors.New("the directory is gone")

// repoOf returns the top of the repository that dir sits in, or "" for none. A directory that is
// gone reads by the nearest one above it, as a command in the fork may move the one it started in,
// and moved says so.
func (s *Service) repoOf(ctx context.Context, name, dir string) (top string, moved bool, err error) {
	exit, out, err := s.git(ctx, name, dir, "rev-parse", "--show-toplevel")
	if errors.Is(err, errGone) && path.Dir(dir) != dir {
		top, _, err = s.repoOf(ctx, name, path.Dir(dir))
		return top, true, err
	}
	if err != nil || exit != 0 {
		return "", false, err
	}
	return strings.TrimSuffix(string(out), "\n"), false, nil
}

// work reads the repository at top for what the fork did since born.
func (s *Service) work(ctx context.Context, name, top string, born time.Time) (wire.Repo, error) {
	r := wire.Repo{Path: wire.Printable(top)}
	tips, err := s.tipsAt(ctx, name, top, born)
	if err != nil {
		return r, err
	}
	exit, out, err := s.git(ctx, name, top, append([]string{"rev-list", "--count", "--all", "--not", "--remotes"}, tips...)...)
	if err != nil {
		return r, err
	}
	if exit != 0 {
		return r, fmt.Errorf("git rev-list: exit %d", exit)
	}
	if r.Commits, err = strconv.Atoi(strings.TrimSpace(string(out))); err != nil {
		return r, fmt.Errorf("git rev-list's count %q does not read", out)
	}
	if exit, out, err = s.git(ctx, name, top, "status", "--porcelain=v1", "-z", "--untracked-files=all"); err != nil {
		return r, err
	}
	if exit != 0 {
		return r, fmt.Errorf("git status: exit %d", exit)
	}
	changed, err := s.changedSince(ctx, name, top, statusPaths(out), born)
	if err != nil {
		return r, err
	}
	for _, p := range changed {
		r.Changed = append(r.Changed, wire.Printable(p))
	}
	return r, nil
}

// tipsAt returns the commits that the repository's refs held at born, as each reflog's last entry
// at or before it says. A ref made since has none, so its commits are the fork's.
func (s *Service) tipsAt(ctx context.Context, name, top string, born time.Time) ([]string, error) {
	exit, out, err := s.git(ctx, name, top, "log", "--walk-reflogs", "--all", "--date=unix", "--format=%gD%x09%H")
	if err != nil || exit != 0 {
		return nil, err
	}
	return reflogTips(string(out), born), nil
}

// reflogTips reads git log -g's lines, REF@{TIME} and a commit, each ref's newest entry first, and
// keeps each ref's newest commit at or before born.
func reflogTips(out string, born time.Time) []string {
	var tips []string
	done := map[string]bool{}
	held := map[string]bool{}
	for line := range strings.Lines(out) {
		selector, commit, ok := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		at := strings.LastIndex(selector, "@{")
		if !ok || at < 0 || !strings.HasSuffix(selector, "}") {
			continue
		}
		ref := selector[:at]
		unix, err := strconv.ParseInt(selector[at+2:len(selector)-1], 10, 64)
		if err != nil || done[ref] || time.Unix(unix, 0).After(born) {
			continue
		}
		done[ref] = true
		if !held[commit] {
			held[commit] = true
			tips = append(tips, commit)
		}
	}
	return tips
}

// statusPaths reads git status --porcelain=v1 -z: XY and a path, NUL-ended. A rename or a copy, in
// the index or in the worktree, has its first path after it.
func statusPaths(out []byte) []string {
	var paths []string
	fields := strings.Split(string(out), "\x00")
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		paths = append(paths, f[3:])
		if strings.ContainsAny(f[:2], "RC") {
			i++
		}
	}
	return paths
}

// changedSince returns the paths, keptPaths at most, whose ctime is past born's second. born holds
// whole seconds and the copy follows it, so a change in that second is the parent's. A path that
// is gone reads by the nearest directory above it that stands, whose ctime its removal set.
func (s *Service) changedSince(ctx context.Context, name, top string, paths []string, born time.Time) ([]string, error) {
	var changed []string
	for start := 0; start < len(paths) && len(changed) < keptPaths; start += statBatch {
		batch := paths[start:min(start+statBatch, len(paths))]
		at := map[string]string{}
		for _, p := range batch {
			at[p] = path.Join(top, p)
		}
		for len(at) > 0 {
			var ask []string
			for _, p := range batch {
				if full, open := at[p]; open && !slices.Contains(ask, full) {
					ask = append(ask, full)
				}
			}
			times, err := s.ctimes(ctx, name, ask)
			if err != nil {
				return nil, err
			}
			for _, p := range batch {
				full, open := at[p]
				if !open {
					continue
				}
				if t, ok := times[full]; ok || full == top || full == "/" {
					delete(at, p)
					if t.After(born) && len(changed) < keptPaths {
						changed = append(changed, p)
					}
					continue
				}
				at[p] = path.Dir(full)
			}
		}
	}
	return changed, nil
}

// ctimes reads the ctime of each path in the fork. A path that stat cannot read is left out. stat
// exits 1 for one, and so does incus itself in a fork that stopped. So / comes last, which always
// stands: an exit of 1 without it fails.
func (s *Service) ctimes(ctx context.Context, name string, paths []string) (map[string]time.Time, error) {
	argv := slices.Concat([]string{"stat", "--printf=%Z\\t%n\\0", "--"}, paths, []string{"/"})
	out, err := s.in(name).Run(ctx, incusrole.Probe.UpTo(guardOutput), argv...)
	times := map[string]time.Time{}
	for _, rec := range strings.Split(string(out), "\x00") {
		secs, p, ok := strings.Cut(rec, "\t")
		if unix, err := strconv.ParseInt(secs, 10, 64); ok && err == nil {
			times[p] = time.Unix(unix, 0)
		}
	}
	var exit *incusrole.Exit
	if _, whole := times["/"]; err != nil && (!errors.As(err, &exit) || exit.Code != 1 || !whole) {
		return nil, fmt.Errorf("stat: %w", err)
	}
	return times, nil
}
