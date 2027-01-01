package host

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// guardedDir holds the repositories in main of the guard's cases: top, with the submodule sub and the
// linked worktree trees/w, which top ignores. Their commits are on no remote, and are main's.
const guardedDir = "/root/w70"

// guardedWork is work that a command of the fork leaves, and the line that undoes it. The repository
// dir holds it.
var guardedWork = []struct{ what, dir, leave, undo string }{
	{"a commit by fork exec", guardedDir + "/top", "git -C $1 " + guardedCommit, "git -C $1 reset -q --hard HEAD~1"},
	{"a file in a linked worktree", guardedDir + "/top/trees/w", "echo n >$1/n", "rm $1/n"},
	{"a commit in a submodule", guardedDir + "/top/sub", "git -C $1 " + guardedCommit, "git -C $1 reset -q --hard HEAD~1"},
	{"a repository in /tmp", "/tmp/w70", "git init -q $1 && echo n >$1/n", "rm -rf $1"},
}

const guardedCommit = "-c user.name=ci -c user.email=ci@ci.invalid commit -q --no-gpg-sign --allow-empty -m w70"

// forkGuard holds the cases of the guard, whose search meets a real fork's root on ZFS. The fork
// starts in no repository. Each kind of work refuses its removal, and with each undone it goes.
func forkGuard(t *testing.T) {
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) { e2e.Run(ctx, inMain("rm", "-rf", guardedDir)...) })
	dropping(t, "g1")
	ctx := t.Context()
	e2e.Must(t, "main holds a repository with a submodule and a linked worktree", ran(inMain("sh", "-ec", strings.Join([]string{
		"mkdir " + guardedDir, "cd " + guardedDir, "git init -q lib", "git -C lib " + guardedCommit,
		"git init -q top", "echo trees >top/.gitignore", "git -C top add .gitignore",
		"git -C top -c protocol.file.allow=always submodule --quiet add " + guardedDir + "/lib sub",
		"git -C top " + guardedCommit, "git -C top worktree add -q trees/w",
	}, "\n"))...))
	e2e.Must(t, "a fork starts in no repository of it", booting(inMain("/usr/local/bin/fork", "--label", "g1", "--dir", "/root", "--", "true")...))
	fork, err := labelled(ctx, "g1")
	e2e.Fatal(t, err)
	for _, w := range guardedWork {
		e2e.Must(t, "the fork takes "+w.what, func(ctx context.Context) error {
			return inFork(ctx, fork, "sh", "-ec", w.leave, "sh", w.dir).Exits(0)
		})
		e2e.Check(t, "fork remove refuses "+w.what+", with exit 3", func(ctx context.Context) error {
			began := time.Now()
			r := booted(ctx, inMain(ws, "ubuntu", "guest", "fork", "remove", fork)...)
			t.Logf("the refusal took %s", time.Since(began).Round(time.Millisecond))
			if err := r.Exits(3); err != nil {
				return err
			}
			if want := fork + " holds work in " + w.dir + " ("; !strings.Contains(r.Stdout+r.Stderr, want) {
				return fmt.Errorf("fork remove printed %q, want %q", r.Stdout+r.Stderr, want)
			}
			return nil
		})
		e2e.Must(t, "the fork undoes "+w.what, func(ctx context.Context) error {
			return inFork(ctx, fork, "sh", "-ec", w.undo, "sh", w.dir).Exits(0)
		})
	}
	e2e.Must(t, "fork remove takes the fork, which holds main's commits alone", booting(inMain(ws, "ubuntu", "guest", "fork", "remove", fork)...))
	e2e.Check(t, "the fork with no work is gone", absent(fork))
}
