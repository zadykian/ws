package daemon

import (
	"context"
	_ "embed"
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
	// guardOutput bounds what the check reads of one stat: an answer past it leaves the fork
	// unchecked.
	guardOutput = 4 << 20
	// keptPaths is how many changed paths a repository's answer names, and statBatch how many
	// paths one stat reads.
	keptPaths = 8
	statBatch = 512
)

// guardSearch finds the fork's repositories, and reads each.
//
//go:embed guard.sh
var guardSearch string

// check reads each repository of the running fork against the fork's birth. Work is a commit that
// no remote holds and whose object was written since, or a path changed since. So a parent's work
// guards nothing, unless the fork wrote its objects again, as git gc does.
func (s *Service) check(ctx context.Context, n Node) Guard {
	ctx, cancel := context.WithTimeoutCause(ctx, guardLimit, errSlowSearch)
	defer cancel()
	g := Guard{At: s.Now().UTC(), Clean: true}
	err := s.search(ctx, n, &g)
	switch {
	case err == nil:
		return fitGuard(g)
	case errors.Is(context.Cause(ctx), errSlowSearch):
		err = errSlowSearch
	}
	return unchecked(g.At, err.Error())
}

// errSlowSearch is the fault of a check that took guardLimit.
var errSlowSearch = fmt.Errorf("the search for its repositories did not end in %s", guardLimit)

// search adds each worktree that holds work to g. One exec reads them all, so that a fork with
// many repositories costs no more starts of incus.
func (s *Service) search(ctx context.Context, n Node, g *Guard) error {
	born := strconv.FormatInt(n.State.Born.Unix(), 10)
	out, err := s.in(n.Name).Run(ctx, incusrole.Search, "bash", "-c", guardSearch, "bash", "/", born)
	if err != nil {
		return err
	}
	trees, err := worktrees(string(out))
	if err != nil {
		return err
	}
	for _, t := range trees {
		changed, err := s.changedSince(ctx, n.Name, t.top, statusPaths(t.status), n.State.Born)
		if err != nil {
			return fmt.Errorf("%s: %w", t.top, err)
		}
		if t.commits == 0 && len(changed) == 0 {
			continue
		}
		r := wire.Repo{Path: wire.Printable(t.top), Commits: t.commits}
		for _, p := range changed {
			r.Changed = append(r.Changed, wire.Printable(p))
		}
		g.Clean, g.Repos = false, append(g.Repos, r)
	}
	return nil
}

// worktree is one of the search's answer. Its repository's commits count on the worktree that holds
// the repository, or else on the first one by path.
type worktree struct {
	top     string
	commits int
	// status holds the records of git status --porcelain=v1 -z.
	status []string
}

// worktrees reads the search's answer. A worktree is its path, its count and its status, whose
// records hold no empty one, so an empty field ends it.
func worktrees(out string) ([]worktree, error) {
	if out == "" {
		return nil, nil
	}
	out, ended := strings.CutSuffix(out, "\x00")
	if !ended {
		return nil, errCutSearch
	}
	var all []worktree
	for fields := strings.Split(out, "\x00"); len(fields) > 0; {
		end := slices.Index(fields, "")
		if end < 2 {
			return nil, errCutSearch
		}
		commits, err := strconv.Atoi(fields[1])
		if err != nil {
			return nil, fmt.Errorf("%s: its count of commits does not read: %w", fields[0], err)
		}
		all = append(all, worktree{top: fields[0], commits: commits, status: fields[2:end]})
		fields = fields[end+1:]
	}
	return all, nil
}

// errCutSearch is an answer of the search that does not read.
var errCutSearch = errors.New("the search's answer ends amid a repository")

// git runs git in the fork, on the repository at dir, for the record of directories alone, and
// returns its exit code and its output. LC_ALL keeps git's message of no repository in one
// language, and safe.directory lets root read a repository of another owner.
func (s *Service) git(ctx context.Context, name, dir string, args ...string) (int, []byte, error) {
	argv := append([]string{"env", "LC_ALL=C", "git", "-c", "safe.directory=*", "-c", "core.fsmonitor=false", "--no-optional-locks", "-C", dir}, args...)
	out, err := s.in(name).Run(ctx, incusrole.Probe, argv...)
	var exit *incusrole.Exit
	switch {
	case err == nil:
		return 0, out, nil
	case errors.As(err, &exit) && exit.Code == gitNoRepo && strings.Contains(exit.Stderr, "fatal: not a git repository (or any"):
		return exit.Code, out, nil
	}
	return -1, nil, fmt.Errorf("git %s: %w", args[0], err)
}

// gitNoRepo is git's exit code where a directory holds no repository. A directory that is gone and
// a broken repository exit so too, which only git's message tells apart.
const gitNoRepo = 128

// statusPaths reads the records of git status --porcelain=v1 -z: XY and a path. A rename or a copy,
// in the index or in the worktree, has its first path after it.
func statusPaths(fields []string) []string {
	var paths []string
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
