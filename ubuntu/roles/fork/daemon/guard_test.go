package daemon

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// born is the birth of the fork that the guard's tests check, a Unix second that git and stat
// print.
var born = time.Unix(1796400000, 0).UTC()

// statLine is the command line of stat in a-2 over the paths, and / after them.
func statLine(paths ...string) string {
	return `incus exec a-2 -- stat --printf=%Z\t%n\0 -- ` + strings.Join(paths, " ") + " /"
}

// searchLine is the command line of the guard's search in the fork name, born at at.
func searchLine(name string, at time.Time) string {
	return fmt.Sprintf("incus exec %s -- bash -c %s bash / %d", name, guardSearch, at.Unix())
}

// repoAt answers a-2's search with the one repository /src, of commits and the records of status.
func repoAt(m *effecttest.Machine, commits, status string) {
	m.Results[searchLine("a-2", born)] = effecttest.Result{Out: []byte("/src\x00" + commits + "\x00" + status + "\x00")}
}

// guardHost is a service whose fork a-2 runs.
func guardHost(t *testing.T) (*Service, *effecttest.Machine, Node) {
	t.Helper()
	m := effecttest.NewMachine()
	svc := service(t, m, &fakeListen{})
	svc.Now = func() time.Time { return stampAt }
	return svc, m, Node{Name: "a-2", Status: "Running", State: State{ID: 900007, Parent: "a", Born: born}}
}

// A parent's dirty tree, whose paths changed before the birth or in its second, guards no fork.
func TestGuardParentsDirtGuardsNothing(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t)
	repoAt(m, "0", " M a\x00?? b\x00?? c\x00")
	m.Results[statLine("/src/a", "/src/b", "/src/c")] = effecttest.Result{Out: []byte("1796399000\t/src/a\x001796399999\t/src/b\x001796400000\t/src/c\x00")}
	if g := svc.check(t.Context(), n); !g.Clean || g.Unchecked || len(g.Repos) != 0 || !g.At.Equal(stampAt) {
		t.Errorf("check = %+v, want clean", g)
	}
}

// A path that changed past the birth's second guards the fork, by its name. A rename's first path,
// in the index or in the worktree, is its source, which names no path of its own.
func TestGuardChangedPathGuards(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t)
	repoAt(m, "0", " M a\x00R  new\x00old\x00 R moved\x00old.go\x00")
	m.Results[statLine("/src/a", "/src/new", "/src/moved")] = effecttest.Result{Out: []byte("1796399000\t/src/a\x001796400001\t/src/new\x001796400001\t/src/moved\x00")}
	g := svc.check(t.Context(), n)
	if want := []wire.Repo{{Path: "/src", Changed: []string{"new", "moved"}}}; g.Clean || !slices.EqualFunc(g.Repos, want, sameRepo) {
		t.Errorf("check = %+v, want new and moved changed", g)
	}
}

// A path that is gone reads by the nearest directory that stands, whose ctime its removal set.
func TestGuardDeletedPathByItsDirectory(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t)
	repoAt(m, "0", " D d/e/x\x00")
	for _, gone := range []string{"/src/d/e/x", "/src/d/e"} {
		m.Results[statLine(gone)] = effecttest.Result{Out: []byte("1796390000\t/\x00"), Err: effecttest.ExitError(1)}
	}
	m.Results[statLine("/src/d")] = effecttest.Result{Out: []byte("1796400100\t/src/d\x00")}
	if g := svc.check(t.Context(), n); g.Clean || len(g.Repos) != 1 || !slices.Equal(g.Repos[0].Changed, []string{"d/e/x"}) {
		t.Errorf("check = %+v, want d/e/x changed", g)
	}
}

// The search's count of commits guards the fork.
func TestGuardUnpushedCommitGuards(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t)
	repoAt(m, "2", "")
	g := svc.check(t.Context(), n)
	if want := []wire.Repo{{Path: "/src", Commits: 2}}; g.Clean || !slices.EqualFunc(g.Repos, want, sameRepo) {
		t.Errorf("check = %+v, want 2 commits", g)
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
		svc, m, n := guardHost(t)
		repoAt(m, "0", c.status)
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
		svc, m, n := guardHost(t)
		repoAt(m, "0", " M a\x00?? new.go\x00")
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

// A search that fails, or whose answer does not read, leaves the fork unchecked, which is not clean.
// So does one that hangs, whose answer names the bound.
func TestGuardSearchThatFailsIsUnchecked(t *testing.T) {
	t.Parallel()
	whole := "/a\x001\x00\x00"
	for name, c := range map[string]struct {
		play effecttest.Streamer
		want string
	}{
		"a failure": {func(_ context.Context, spec effect.StreamSpec) (int, error) {
			_, err := io.WriteString(spec.Stderr, "find: '/x': Input/output error\n")
			return 1, err
		}, "Input/output error"},
		"an answer cut in a status":  {printing(whole + "/b\x000\x00 M a\x00"), errCutSearch.Error()},
		"an answer cut in a path":    {printing(whole + "/b"), errCutSearch.Error()},
		"an answer with no count":    {printing("/b\x00\x00"), errCutSearch.Error()},
		"an answer with a bad count": {printing("/b\x00x\x00\x00"), "count of commits"},
		"a hang": {func(ctx context.Context, _ effect.StreamSpec) (int, error) {
			<-ctx.Done()
			return -1, ctx.Err()
		}, "did not end in 5m0s"},
	} {
		synctest.Test(t, func(t *testing.T) {
			svc, m, n := guardHost(t)
			m.Streamers = map[string]effecttest.Streamer{searchLine("a-2", born): c.play}
			if g := svc.check(t.Context(), n); g.Clean || !g.Unchecked || !strings.Contains(g.Fault, c.want) {
				t.Errorf("%s: check = %+v, want unchecked by %q", name, g, c.want)
			}
		})
	}
}

// printing plays a command that prints out.
func printing(out string) effecttest.Streamer {
	return func(_ context.Context, spec effect.StreamSpec) (int, error) {
		_, err := io.WriteString(spec.Stdout, out)
		return 0, err
	}
}

// One search answers for every repository of the fork, and those with no work are left out.
func TestGuardReadsEachRepositoryOfOneSearch(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t)
	m.Results[searchLine("a-2", born)] = effecttest.Result{Out: []byte("/a\x001\x00\x00/b\x000\x00\x00/c\x000\x00?? n\x00\x00")}
	m.Results[statLine("/c/n")] = effecttest.Result{Out: []byte("1796400001\t/c/n\x00")}
	g := svc.check(t.Context(), n)
	if want := []wire.Repo{{Path: "/a", Commits: 1}, {Path: "/c", Changed: []string{"n"}}}; g.Clean || !slices.EqualFunc(g.Repos, want, sameRepo) {
		t.Errorf("check = %+v, want the work of /a and of /c", g)
	}
	if len(m.Calls) != 2 {
		t.Errorf("%d calls, want one search and one stat", len(m.Calls))
	}
}

// A fork's own paths reach the host's root with no control character.
func TestGuardTextIsPrintable(t *testing.T) {
	t.Parallel()
	svc, m, n := guardHost(t)
	repoAt(m, "0", "?? \x1b[2Jx\x00")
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
