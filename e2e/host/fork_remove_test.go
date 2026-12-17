package host

import (
	"context"
	"errors"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// forkRemove holds the cases of remove. main's repository holds a commit and a dirty file that its
// forks are born with, which guard none. A fork's own change or commit guards it.
func forkRemove(t *testing.T) {
	dropping(t, "g0", "g1", "g2", "t1")
	ctx := t.Context()
	e2e.Must(t, "main holds a repository with a commit and a dirty file", ran(inMain("sh", "-c",
		"mkdir -p /root/g && cd /root/g && git init -q && git -c user.name=ci -c user.email=ci@ci.invalid commit -q --allow-empty -m one && echo x >dirty")...))
	g0 := madeIn(t, "g0", "/root/g", "true")
	e2e.Must(t, "a fork with its parent's dirt alone goes", removing(0, g0))
	e2e.Check(t, "main lists it no more", func(ctx context.Context) error { return unlisted(ctx, g0) })

	g1 := madeIn(t, "g1", "/root/g", "true")
	e2e.Must(t, "the fork changes a file", inRepo(g1, "echo y >new"))
	e2e.Must(t, "remove refuses a fork with a changed file, with exit 3", removing(3, g1))
	e2e.Check(t, "main lists the fork still", func(ctx context.Context) error {
		held, err := column(ctx, 0, g1)
		if err == nil && held == "" {
			err = errors.New("main lists the fork no more")
		}
		return err
	})
	e2e.Must(t, "--force removes it", removing(0, "--force", g1))

	g2 := madeIn(t, "g2", "/root/g", "true")
	e2e.Must(t, "the fork commits", inRepo(g2, "git -c user.name=ci -c user.email=ci@ci.invalid commit -q --allow-empty -m two"))
	e2e.Must(t, "remove refuses a fork with a commit that no remote holds, with exit 3", removing(3, g2))
	e2e.Must(t, "--force removes it", removing(0, "--force", g2))

	t1 := madeIn(t, "t1", "/root/g", "true")
	e2e.Must(t, "the fork makes a fork of its own", booting(inMain(ws, "ubuntu", "guest", "fork", "exec", t1, "--",
		"/usr/local/bin/fork", "--label", "t2", "--", "true")...))
	t2, err := childOf(ctx, t1)
	halt(t, err)
	e2e.Must(t, "main lists the fork's fork", func(context.Context) error {
		if t2 == "" {
			return errors.New("main lists no fork below " + t1)
		}
		return nil
	})
	e2e.Must(t, "remove refuses a fork with forks, with exit 3", removing(3, t1))
	e2e.Must(t, "--tree removes both, the deepest first", func(ctx context.Context) error {
		return printed(booted(ctx, inMain(ws, "ubuntu", "guest", "fork", "remove", "--tree", t1)...),
			"fork: removed "+t2+"\nfork: removed "+t1)
	})
}

// madeIn makes main's fork of the label for the directory, runs the rest there, and gives its name.
// Its failure stops the scripted case, as the shell's assignment of it did.
func madeIn(t *testing.T, label, dir string, args ...string) string {
	t.Helper()
	ctx := t.Context()
	halt(t, booted(ctx, inMain(append([]string{"/usr/local/bin/fork", "--label", label, "--dir", dir, "--"}, args...)...)...).Exits(0))
	name, err := labelled(ctx, label)
	halt(t, err)
	return name
}

// removing is a case that runs fork remove in main with the arguments, and wants the exit code.
func removing(code int, args ...string) func(context.Context) error {
	return func(ctx context.Context) error {
		return booted(ctx, inMain(append([]string{ws, "ubuntu", "guest", "fork", "remove"}, args...)...)...).Exits(code)
	}
}

// inRepo is a case that runs a shell line in /root/g of the fork.
func inRepo(fork, line string) func(context.Context) error {
	return booting(inMain(ws, "ubuntu", "guest", "fork", "exec", fork, "--", "sh", "-c", "cd /root/g && "+line)...)
}
