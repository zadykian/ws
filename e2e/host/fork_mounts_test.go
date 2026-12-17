package host

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// forkMounts holds the cases of a fork's disk in its ancestors, which see its root while it runs,
// once it stops, and after the service's restart.
func forkMounts(t *testing.T) {
	dropping(t, "m1", "m2")
	ctx := t.Context()
	e2e.Must(t, "a fork m1 of main commits on the branch m1", booting(inMain("/usr/local/bin/fork", "--label", "m1", "--", "bash", "-c",
		"git init -q -b m1 /root/m1 && git -C /root/m1 -c user.name=m1 -c user.email=m1@main commit -q --no-gpg-sign --allow-empty -m m1")...))
	a, err := labelled(ctx, "m1")
	halt(t, err)
	e2e.Check(t, "the host keeps no mount of m1's root", func(ctx context.Context) error { return unmounted(ctx, a) })
	e2e.Check(t, "main sees m1's root as its own root's", printing("0", inMain("stat", "-c", "%u", "/forks/"+a+"/root")...))
	e2e.Check(t, "main fetches m1's branch while m1 runs", fetched(a))
	// bash's test asks the kernel, which refuses a write to a read-only mount. Ubuntu 26.04's
	// /usr/bin/test reads the mode bits alone, and so holds -w for root.
	e2e.Check(t, "main writes nothing in m1's root", ran(inMain("bash", "-c", "test ! -w /forks/"+a)...))
	e2e.Must(t, "m1 makes a fork of its own", booting("incus", "exec", a, "--", "/usr/local/bin/fork", "--label", "m11", "--", "true"))
	a1, err := text(ctx, "incus", "list", "user.ws.parent="+a, "--format", "csv", "--columns", "n")
	halt(t, err)
	var ids []string
	for _, f := range []string{a, a1} {
		uid, err := text(ctx, "incus", "config", "get", f, "user.ws.uid")
		halt(t, err)
		n, err := strconv.Atoi(uid)
		halt(t, err)
		ids = append(ids, fmt.Sprintf("fork-%d", n-900000))
	}
	e2e.Check(t, "main sees m1's fork", ran(inMain("test", "-d", "/forks/"+a1+"/root")...))
	e2e.Check(t, "m1 sees its fork", ran("incus", "exec", a, "--", "test", "-d", "/forks/"+a1+"/root"))
	e2e.Check(t, "m1's fork sees no fork's root", ran("incus", "exec", a1, "--", "bash", "-c",
		`for d in /forks/*/root; do [ ! -e "$d" ] || exit 1; done`))
	e2e.Must(t, "a second fork m2 of main runs true", booting(inMain("/usr/local/bin/fork", "--label", "m2", "--", "true")...))
	e2e.Check(t, "m2 sees nothing of its sibling m1", func(ctx context.Context) error {
		m2, err := labelled(ctx, "m2")
		if err != nil {
			return err
		}
		return e2e.Run(ctx, "incus", "exec", m2, "--", "test", "!", "-e", "/forks/"+a+"/root").Exits(0)
	})
	// Its copy of main took the devices of m1 and its fork, which bind an empty directory where kept.
	e2e.Check(t, "m2 holds no device of m1 or its fork", func(ctx context.Context) error {
		m2, err := labelled(ctx, "m2")
		if err != nil {
			return err
		}
		return none(ctx, ids, "incus", "config", "device", "list", m2)
	})
	e2e.Must(t, "m1 stops", func(ctx context.Context) error { return guestFork(ctx, "stop", a).Exits(0) })
	e2e.Check(t, "main fetches m1's branch while m1 is stopped", fetched(a))
	e2e.Must(t, "the service restarts", ran("systemctl", "restart", "ws-forks.service"))
	e2e.Check(t, "main fetches m1's branch after the restart", fetched(a))
	// Incus binds the host's empty directory as m1 starts. The service binds the root once it hears.
	e2e.Must(t, "m1, started again, sees its fork's root", booting(inMain("/usr/local/bin/fork", "--label", "m1", "--", "bash", "-c",
		"end=$((SECONDS + 120)); until test -d /forks/"+a1+`/root; do [ "$SECONDS" -le "$end" ] || exit 1; sleep 1; done`)...))
	e2e.Check(t, "the host keeps no mount of m1's fork's root", func(ctx context.Context) error { return unmounted(ctx, a1) })
	e2e.Must(t, "m1 and its fork go", func(ctx context.Context) error { return guestFork(ctx, "remove", "--tree", "--force", a).Exits(0) })
	e2e.Check(t, "main holds no device of either", func(ctx context.Context) error {
		return none(ctx, ids, "incus", "config", "device", "list", "main")
	})
	e2e.Check(t, "the host holds neither mount nor directory", func(ctx context.Context) error {
		for _, f := range []string{a, a1} {
			if err := notMounted(ctx, f); err != nil {
				return err
			}
			if _, err := os.Lstat("/var/lib/ws/forks/" + f); err == nil {
				return fmt.Errorf("the host still holds /var/lib/ws/forks/%s", f)
			}
		}
		return nil
	})
	e2e.Check(t, "Incus holds neither fork", func(ctx context.Context) error {
		return none(ctx, []string{a, a1}, "incus", "list", "--format", "csv", "--columns", "n")
	})
	drop(ctx, "m2")
	e2e.Check(t, "the plan is empty after the removal", hostPlan)
}

// none holds where the command exits 0 and prints no line that is one of lines whole. A check of
// the output alone would pass where the command fails, as it prints nothing.
func none(ctx context.Context, lines []string, args ...string) error {
	r := e2e.Run(ctx, args...)
	if err := r.Exits(0); err != nil {
		return err
	}
	for line := range strings.Lines(r.Stdout) {
		for _, l := range lines {
			if strings.TrimSuffix(line, "\n") == l {
				return fmt.Errorf("%s: got the line %q, want none of %q", strings.Join(args, " "), l, lines)
			}
		}
	}
	return nil
}

// fetched checks that main fetches the branch m1 of the fork's repository, at its one commit.
func fetched(fork string) func(context.Context) error {
	return ran(inMain("bash", "-c", "rm -rf /root/fetch-m1 && git init -q /root/fetch-m1 && git -C /root/fetch-m1 fetch -q /forks/"+
		fork+`/root/m1 m1 && [ "$(git -C /root/fetch-m1 log -1 --format=%s FETCH_HEAD)" = m1 ]`)...)
}

// unmounted checks that the host keeps the fork's directory, and no mount there once a bind ends.
func unmounted(ctx context.Context, fork string) error {
	info, err := os.Stat("/var/lib/ws/forks/" + fork + "/rootfs")
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("got /var/lib/ws/forks/%s/rootfs of the mode %s, want a directory", fork, info.Mode())
	}
	return e2e.Poll(ctx, 30*time.Second, e2e.Step, func(ctx context.Context) error { return notMounted(ctx, fork) })
}

// notMounted holds where findmnt finds no mount at the fork's directory.
func notMounted(ctx context.Context, fork string) error {
	if err := refused(e2e.Run(ctx, "findmnt", "/var/lib/ws/forks/"+fork)); err != nil {
		return fmt.Errorf("want no mount at the fork's directory: %w", err)
	}
	return nil
}
