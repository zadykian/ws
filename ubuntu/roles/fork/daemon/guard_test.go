package daemon

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// born is the birth of the fork that the guard's tests check, a Unix second that git and stat
// print.
var born = time.Unix(1796400000, 0).UTC()

// gitLine is the command line of git in the fork a-2, on the repository at dir.
func gitLine(dir string, args ...string) string { return gitIn("a-2", dir, args...) }

// gitIn is the command line of git in the fork name, on the repository at dir.
func gitIn(name, dir string, args ...string) string {
	return "incus exec " + name + " -- env LC_ALL=C git -c safe.directory=* -c core.fsmonitor=false --no-optional-locks -C " + dir + " " + strings.Join(args, " ")
}

// statLine is the command line of stat in a-2 over the paths, and / after them.
func statLine(paths ...string) string {
	return `incus exec a-2 -- stat --printf=%Z\t%n\0 -- ` + strings.Join(paths, " ") + " /"
}

// repoAt answers a-2's git as a repository at /src, for each directory given. Its reflog held c1
// at the birth, its rev-list counts commits, and its status prints status.
func repoAt(m *effecttest.Machine, dirs []string, commits, status string) {
	const before = "c1"
	for _, d := range dirs {
		m.Results[gitLine(d, "rev-parse", "--show-toplevel")] = effecttest.Result{Out: []byte("/src\n")}
	}
	reflog := "HEAD@{1796400500}\tnew\nHEAD@{1796399000}\t" + before + "\nmain@{1796399000}\t" + before + "\n"
	m.Results[gitLine("/src", "log", "--walk-reflogs", "--all", "--date=unix", "--format=%gD%x09%H")] = effecttest.Result{Out: []byte(reflog)}
	m.Results[gitLine("/src", "rev-list", "--count", "--all", "--not", "--remotes", before)] = effecttest.Result{Out: []byte(commits + "\n")}
	m.Results[gitLine("/src", "status", "--porcelain=v1", "-z", "--untracked-files=all")] = effecttest.Result{Out: []byte(status)}
}

// gitExits answers a-2's git rev-parse at dir with exit, and with msg on its standard error.
func gitExits(m *effecttest.Machine, dir string, exit int, msg string) {
	if m.Streamers == nil {
		m.Streamers = map[string]effecttest.Streamer{}
	}
	m.Streamers[gitLine(dir, "rev-parse", "--show-toplevel")] = func(_ context.Context, spec effect.StreamSpec) (int, error) {
		_, err := io.WriteString(spec.Stderr, msg)
		return exit, err
	}
}

// guardHost is a service whose fork a-2 runs and started in dirs.
func guardHost(t *testing.T, dirs ...string) (*Service, *effecttest.Machine, Node) {
	t.Helper()
	m := effecttest.NewMachine()
	svc := service(t, m, &fakeListen{})
	svc.Now = func() time.Time { return stampAt }
	return svc, m, Node{Name: "a-2", Status: "Running", State: State{ID: 900007, Parent: "a", Born: born, Dirs: dirs}}
}

// A parent's dirty tree, whose paths changed before the birth or in its second, and its commits,
// which a reflog held at the birth, guard no fork.
func TestGuardParentsDirtGuardsNothing(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t, "/src")
	repoAt(m, []string{"/src"}, "0", " M a\x00?? b\x00?? c\x00")
	m.Results[statLine("/src/a", "/src/b", "/src/c")] = effecttest.Result{Out: []byte("1796399000\t/src/a\x001796399999\t/src/b\x001796400000\t/src/c\x00")}
	if g := svc.check(t.Context(), n); !g.Clean || g.Unchecked || len(g.Repos) != 0 || !g.At.Equal(stampAt) {
		t.Errorf("check = %+v, want clean", g)
	}
}

// A path that changed past the birth's second guards the fork, by its name. A rename's first path,
// in the index or in the worktree, is its source, which names no path of its own.
func TestGuardChangedPathGuards(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t, "/src")
	repoAt(m, []string{"/src"}, "0", " M a\x00R  new\x00old\x00 R moved\x00old.go\x00")
	m.Results[statLine("/src/a", "/src/new", "/src/moved")] = effecttest.Result{Out: []byte("1796399000\t/src/a\x001796400001\t/src/new\x001796400001\t/src/moved\x00")}
	g := svc.check(t.Context(), n)
	if want := []wire.Repo{{Path: "/src", Changed: []string{"new", "moved"}}}; g.Clean || !slices.EqualFunc(g.Repos, want, sameRepo) {
		t.Errorf("check = %+v, want new and moved changed", g)
	}
}

// A path that is gone reads by the nearest directory that stands, whose ctime its removal set.
func TestGuardDeletedPathByItsDirectory(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t, "/src")
	repoAt(m, []string{"/src"}, "0", " D d/e/x\x00")
	for _, gone := range []string{"/src/d/e/x", "/src/d/e"} {
		m.Results[statLine(gone)] = effecttest.Result{Out: []byte("1796390000\t/\x00"), Err: effecttest.ExitError(1)}
	}
	m.Results[statLine("/src/d")] = effecttest.Result{Out: []byte("1796400100\t/src/d\x00")}
	if g := svc.check(t.Context(), n); g.Clean || len(g.Repos) != 1 || !slices.Equal(g.Repos[0].Changed, []string{"d/e/x"}) {
		t.Errorf("check = %+v, want d/e/x changed", g)
	}
}

// A commit that no remote holds and no reflog held at the birth guards the fork, by its count.
func TestGuardUnpushedCommitGuards(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t, "/src")
	repoAt(m, []string{"/src"}, "2", "")
	g := svc.check(t.Context(), n)
	if want := []wire.Repo{{Path: "/src", Commits: 2}}; g.Clean || !slices.EqualFunc(g.Repos, want, sameRepo) {
		t.Errorf("check = %+v, want 2 commits", g)
	}
}

// The commits that the refs held at the birth are each reflog's newest entry at or before it. A
// ref made since holds none, and a commit two refs held counts once.
func TestGuardSnapshotsCommitsGuardNothing(t *testing.T) {
	t.Parallel()
	out := "HEAD@{1796400001}\tc3\nHEAD@{1796400000}\tc2\nHEAD@{1796399000}\tc1\n" +
		"refs/heads/main@{1796399500}\tc2\nrefs/heads/new@{1796400200}\tc3\nrefs/heads/x@y@{1796300000}\tc0\nno selector\n"
	if got := reflogTips(out, born); !slices.Equal(got, []string{"c2", "c0"}) {
		t.Errorf("tips = %q, want c2 and c0", got)
	}
}

// Two directories of one repository read it once.
func TestGuardOneRepositoryForTwoDirectories(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t, "/src", "/src/sub")
	repoAt(m, []string{"/src", "/src/sub"}, "1", "")
	g := svc.check(t.Context(), n)
	if len(g.Repos) != 1 || strings.Count(strings.Join(m.Calls, "\n"), "rev-list") != 1 {
		t.Errorf("check = %+v, calls %q, want /src read once", g, m.Calls)
	}
}

// A directory outside git guards nothing. A git that fails otherwise, by a broken config too,
// leaves the fork unchecked, which is not clean.
func TestGuardOutsideGitGuardsNothing(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t, "/tmp")
	gitExits(m, "/tmp", gitNoRepo, "fatal: not a git repository (or any of the parent directories): .git\n")
	if g := svc.check(t.Context(), n); !g.Clean {
		t.Errorf("check = %+v, want clean", g)
	}
	for exit, msg := range map[int]string{127: "env: 'git': No such file or directory\n", gitNoRepo: "fatal: bad config line 6 in file .git/config\n"} {
		gitExits(m, "/tmp", exit, msg)
		if g := svc.check(t.Context(), n); g.Clean || !g.Unchecked || !strings.Contains(g.Fault, fmt.Sprintf("exit status %d", exit)) {
			t.Errorf("check = %+v, want unchecked by %q", g, msg)
		}
	}
}

// An answer past the cap leaves the fork unchecked, as a cut one hides a change. A cut stat would
// read a changed path by its directory, and a cut status would leave the path out.
func TestGuardAnswerPastTheCapIsUnchecked(t *testing.T) {
	t.Parallel()
	const filler, changed = 4 << 20, "1796400001\t/src/a\x00"
	for name, c := range map[string]struct{ status, stat string }{
		"a status": {strings.Repeat("x", filler) + "\x00 M a\x00", changed},
		"a stat":   {" M a\x00", strings.Repeat("x", filler) + "\x00" + changed},
	} {
		svc, m, n := guardHost(t, "/src")
		repoAt(m, []string{"/src"}, "0", c.status)
		m.Results[statLine("/src/a")] = effecttest.Result{Out: []byte(c.stat)}
		m.Results[statLine("/src")] = effecttest.Result{Out: []byte("1796399000\t/src\x00")}
		if g := svc.check(t.Context(), n); g.Clean || !g.Unchecked || !strings.Contains(g.Fault, "printed past 4194304 bytes") {
			t.Errorf("%s: check = %+v, want unchecked by the cap", name, g)
		}
	}
}

// A stat that Incus fails leaves the fork unchecked, though it exits 1 as stat does for a path that
// is gone. One such stat is enough, as its directory's old time would hide a file edited in place.
func TestGuardStatThatIncusFailsIsUnchecked(t *testing.T) {
	t.Parallel()
	stopped := func(_ context.Context, spec effect.StreamSpec) (int, error) {
		_, err := io.WriteString(spec.Stderr, "Error: Instance is not running\n")
		return 1, err
	}
	for name, failed := range map[string][]string{
		"each stat":      {statLine("/src/a", "/src/new.go"), statLine("/src")},
		"the first stat": {statLine("/src/a", "/src/new.go")},
	} {
		svc, m, n := guardHost(t, "/src")
		repoAt(m, []string{"/src"}, "0", " M a\x00?? new.go\x00")
		m.Results[statLine("/src")] = effecttest.Result{Out: []byte("1796399000\t/src\x00")}
		m.Streamers = map[string]effecttest.Streamer{}
		for _, line := range failed {
			m.Streamers[line] = stopped
		}
		if g := svc.check(t.Context(), n); g.Clean || !g.Unchecked || !strings.Contains(g.Fault, "Instance is not running") {
			t.Errorf("%s: check = %+v, want unchecked by the stat", name, g)
		}
	}
}

// A directory that is gone reads by the nearest one above it that stands, so the repository that
// held it still guards the fork.
func TestGuardGoneDirectoryReadsItsRepository(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t, "/src/pkg/sub")
	repoAt(m, []string{"/src"}, "2", "")
	gitExits(m, "/src/pkg/sub", gitNoRepo, "fatal: cannot change to '/src/pkg/sub': No such file or directory\n")
	gitExits(m, "/src/pkg", gitNoRepo, "fatal: cannot change to '/src/pkg': No such file or directory\n")
	g := svc.check(t.Context(), n)
	if want := []wire.Repo{{Path: "/src", Commits: 2}}; g.Clean || !slices.EqualFunc(g.Repos, want, sameRepo) {
		t.Errorf("check = %+v, want 2 commits in /src", g)
	}
}

// A gone dir whose walk up meets no repository reads clean where its record found it outside git.
// It reads unchecked where the record found it in a repository, or never read it.
func TestGuardGoneDirectoryOutsideGitByItsRecord(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t, "/app")
	gitExits(m, "/app", gitNoRepo, "fatal: cannot change to '/app': No such file or directory\n")
	gitExits(m, "/", gitNoRepo, "fatal: not a git repository (or any of the parent directories): .git\n")
	for _, inRepo := range []map[string]bool{nil, {"/app": true}, {"/app": false}} {
		n.State.InRepo = inRepo
		g := svc.check(t.Context(), n)
		if plain := inRepo["/app"] == false && inRepo != nil; g.Clean != plain || g.Unchecked == plain {
			t.Errorf("record %v: check = %+v, want clean %v", inRepo, g, plain)
		}
	}
}

// A fork's own paths reach the host's root with no control character.
func TestGuardTextIsPrintable(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t, "/src")
	repoAt(m, []string{"/src"}, "0", "?? \x1b[2Jx\x00")
	m.Results[statLine("/src/\x1b[2Jx")] = effecttest.Result{Out: []byte("1796400100\t/src/\x1b[2Jx\x00")}
	if g := svc.check(t.Context(), n); len(g.Repos) != 1 || !slices.Equal(g.Repos[0].Changed, []string{"?[2Jx"}) {
		t.Errorf("check = %+v, want the escape shown as ?", g)
	}
	if got := unchecked(born, "a\nb"+strings.Repeat("x", 2*maxFault)).Fault; strings.Contains(got, "\n") || len(got) != maxFault {
		t.Errorf("fault of %d bytes, want %d with no newline", len(got), maxFault)
	}
}

// An answer past its bound drops paths, then repositories, and stays unclean.
func TestGuardFitsItsBound(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("p", 4000)
	g := Guard{At: born}
	for range 4 {
		g.Repos = append(g.Repos, wire.Repo{Path: long, Changed: []string{long, long, long, long, long, long, long, long}})
	}
	if got := fitGuard(g); guardJSONLen(got) > maxGuardJSONLen || got.Clean || len(got.Repos) == 0 {
		t.Errorf("fit = %d bytes, %d repositories, want at most %d", guardJSONLen(got), len(got.Repos), maxGuardJSONLen)
	}
}

func sameRepo(a, b wire.Repo) bool {
	return a.Path == b.Path && a.Commits == b.Commits && slices.Equal(a.Changed, b.Changed)
}
