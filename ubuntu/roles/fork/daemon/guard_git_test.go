package daemon

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
	"time"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/engine/core/effect/effecttest"
)

// localFork runs a fork's commands here, with an env of its own, so that the guard meets git's
// and stat's real output.
type localFork struct {
	*effecttest.Machine
	env []string
}

func (l *localFork) Stream(ctx context.Context, spec effect.StreamSpec, _ string, args ...string) (int, error) {
	// The args are exec NAME -- ARGV.
	argv := args[3:]
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...) //nolint:gosec // the guard's own git line, run on the test's repository
	cmd.Env, cmd.Stdout, cmd.Stderr = l.env, spec.Stdout, spec.Stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return exit.ExitCode(), nil
	}
	return 0, err
}

// The guard reads a real repository. A pushed commit and the work that predates the birth guard
// nothing. Past the birth an unpushed commit, a changed, a new and a deleted path guard it.
func TestGuardReflogOnARealRepository(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("stat --printf is GNU's")
	}
	dir := t.TempDir()
	env := []string{"PATH=" + os.Getenv("PATH"), "HOME=" + dir, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CEILING_DIRECTORIES=" + filepath.Dir(dir), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com"}
	repo := filepath.Join(dir, "r")
	run := func(args ...string) {
		cmd := exec.Command("git", args...) //nolint:gosec // the test's own git lines, which make its repository
		cmd.Dir, cmd.Env = repo, env
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %q: %v: %s", args, err, out)
		}
	}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(repo, "d"), 0o700); err != nil {
		t.Fatal(err)
	}
	run("init", "-q", "-b", "main")
	run("init", "-q", "--bare", filepath.Join(dir, "origin"))
	run("remote", "add", "origin", filepath.Join(dir, "origin"))
	write("a", "1")
	write("d/x", "1")
	run("add", "a", "d/x")
	run("commit", "-q", "-m", "pushed")
	run("push", "-q", "origin", "main")
	run("commit", "-q", "--allow-empty", "-m", "local")
	write("a", "2")
	write("b c", "new")
	if err := os.Remove(filepath.Join(repo, "d/x")); err != nil {
		t.Fatal(err)
	}
	svc := service(t, effecttest.NewMachine(), &fakeListen{})
	svc.M = &localFork{Machine: effecttest.NewMachine(), env: env}
	n := Node{Name: "a-2", Status: "Running", State: State{Dirs: []string{filepath.Join(repo, "d"), repo, filepath.Join(dir, "none")}}}
	n.State.Born = time.Now().Add(time.Hour)
	if g := svc.check(t.Context(), n); !g.Clean || g.Unchecked {
		t.Errorf("born after the work: %+v, want clean", g)
	}
	n.State.Born = time.Now().Add(-time.Hour)
	g := svc.check(t.Context(), n)
	if g.Clean || len(g.Repos) != 1 || g.Repos[0].Path != repo || g.Repos[0].Commits != 1 {
		t.Fatalf("born before the work: %+v, want one commit of %s", g, repo)
	}
	if got := slices.Sorted(slices.Values(g.Repos[0].Changed)); !slices.Equal(got, []string{"a", "b c", "d/x"}) {
		t.Errorf("changed = %q, want a, b c and d/x", got)
	}
	// git exits on a broken config as on no repository, so its message alone tells them apart.
	write(".git/config", "[bad\n")
	if g := svc.check(t.Context(), n); g.Clean || !g.Unchecked {
		t.Errorf("a broken config: %+v, want unchecked", g)
	}
}
