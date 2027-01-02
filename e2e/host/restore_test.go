package host

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The real machine's check 6: a snapshot older than the latest restores a wrecked guest. ZFS rolls
// back to it only where the pool lets Incus drop the snapshots after it, and where no fork was cut
// after it. The cases take the steps of ubuntu/runbook.md#restore-a-guest in their order.

const (
	// restoreBound bounds a stop, a restore or a start of review, and a fork's create or removal.
	// It ends well before the step's 5 minutes do, so that a case that hangs fails and is cleaned up.
	restoreBound = 2 * time.Minute
	// reviewSSH is review's sshd, in the host's slot.
	reviewSSH = "10.99.16.11:22"
	// olderFork and youngerFork label the forks of review cut before its first snapshot and after.
	olderFork, youngerFork = "older", "younger"
)

// restore takes two snapshots of review with a file between them, and cuts a fork before each. It
// removes the older fork, wrecks review, removes the younger fork and restores the first snapshot,
// which brings the older fork's device back. The file is gone, sshd answers, and the host's plan is
// empty.
func restore(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	e2e.Cleanup(t, restoreBound, func(ctx context.Context) {
		for _, label := range []string{olderFork, youngerFork} {
			if name, err := hostFork(ctx, "review", label); err == nil {
				_ = hostForks(ctx, "remove", "--force", "--tree", name)
			}
		}
		_ = e2e.Run(ctx, "incus", "snapshot", "delete", "review", "first")
		_ = e2e.Run(ctx, "incus", "snapshot", "delete", "review", "second")
	})
	older := cut(t, olderFork)
	e2e.Fatal(t, long(ctx, "incus", "snapshot", "create", "review", "first"))
	e2e.Fatal(t, e2e.Run(ctx, inReview("touch", "/root/after-first")...).Exits(0))
	younger := cut(t, youngerFork)
	e2e.Fatal(t, long(ctx, "incus", "snapshot", "create", "review", "second"))
	e2e.Must(t, "forks remove takes the older fork from the host", removes(older))
	e2e.Check(t, "6 the guest review holds two snapshots at least", func(ctx context.Context) error {
		listed, err := text(ctx, "incus", "snapshot", "list", "review", "--format", "csv")
		if err != nil {
			return err
		}
		if n := len(strings.Split(listed, "\n")); listed == "" || n < 2 {
			return fmt.Errorf("the guest review holds %q", listed)
		}
		return nil
	})
	e2e.Check(t, "the first snapshot holds the device of the older fork, which is gone", func(ctx context.Context) error {
		first, err := text(ctx, "incus", "query", "/1.0/instances/review/snapshots/first")
		if err == nil && !strings.Contains(first, `"fork-`) {
			err = fmt.Errorf("the snapshot holds no device of a fork: %s", first)
		}
		return err
	})
	e2e.Must(t, "Incus refuses to restore the wrecked guest past the younger fork", func(ctx context.Context) error {
		_ = e2e.Run(ctx, inReview("rm", "-rf", "/usr/lib/systemd")...)
		if err := long(ctx, "incus", "stop", "--force", "review"); err != nil {
			return err
		}
		return refusedPastAFork(ctx)
	})
	e2e.Must(t, "forks remove takes the younger fork from the host, its guest stopped", removes(younger))
	e2e.Must(t, "6 a snapshot older than the latest restores a wrecked guest", restored)
}

// restored holds where review goes back to its first snapshot and starts, once the fork service
// drops the device of the older fork, which Incus finds no root for.
func restored(ctx context.Context) error {
	if err := long(ctx, "incus", "snapshot", "restore", "review", "first"); err != nil {
		return err
	}
	if err := hostForks(ctx, "reload").Exits(0); err != nil {
		return err
	}
	if err := e2e.Poll(ctx, e2e.Bound, e2e.Step, ran(ws, "ubuntu", "host", "forks", "reload", "--check")); err != nil {
		return err
	}
	if err := long(ctx, "incus", "start", "review"); err != nil {
		return err
	}
	if err := e2e.Poll(ctx, restoreBound, e2e.Step, sshAnswers); err != nil {
		return err
	}
	if err := e2e.Run(ctx, inReview("test", "-e", "/root/after-first")...).Refused(); err != nil {
		return fmt.Errorf("the restored review holds /root/after-first: %w", err)
	}
	return plan(0)(ctx)
}

// refusedPastAFork holds where Incus refuses the first snapshot for the fork cut after it, and the
// second snapshot, which a restore deletes, is still there.
func refusedPastAFork(ctx context.Context) error {
	r := e2e.Cmd{Args: []string{"incus", "snapshot", "restore", "review", "first"}, Bound: restoreBound}.Run(ctx)
	if err := r.Refused(); err != nil {
		return err
	}
	if want := "cannot be restored due to subsequent internal snapshot"; !strings.Contains(r.Stderr, want) {
		return fmt.Errorf("the restore of first failed by %q, want %q", r.Stderr, want)
	}
	return e2e.Run(ctx, "incus", "snapshot", "show", "review", "second").Exits(0)
}

// cut makes a fork of review with the label and gives its name.
func cut(t *testing.T, label string) string {
	t.Helper()
	e2e.Must(t, "a fork of review labelled "+label+" runs true", func(ctx context.Context) error {
		return long(ctx, inReview("/usr/local/bin/fork", "--label", label, "--", "true")...)
	})
	name, err := hostFork(t.Context(), "review", label)
	e2e.Fatal(t, err)
	return name
}

// removes is a case whose host removes the clean fork by its name, with no --force.
func removes(name string) func(context.Context) error {
	return func(ctx context.Context) error {
		r := e2e.Cmd{Args: []string{ws, "ubuntu", "host", "forks", "remove", name}, Bound: restoreBound}.Run(ctx)
		return printed(r, "fork: removed "+name)
	}
}

// inReview gives the arguments that run a command in review.
func inReview(args ...string) []string {
	return append([]string{"incus", "exec", "review", "--"}, args...)
}

// long runs a command with restoreBound, and holds where it exits 0.
func long(ctx context.Context, args ...string) error {
	return e2e.Cmd{Args: args, Bound: restoreBound}.Run(ctx).Exits(0)
}

// sshAnswers holds where review's sshd sends its banner.
func sshAnswers(context.Context) error {
	got, err := greeting(reviewSSH)
	if err != nil {
		return err
	}
	return e2e.Equal(got, "SSH-")
}
