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
// back to it only where the pool lets Incus drop the snapshots after it.

const (
	// restoreBound bounds a stop, a restore or a start of review.
	restoreBound = 5 * time.Minute
	// reviewSSH is review's sshd, in the host's slot.
	reviewSSH = "10.99.16.11:22"
)

// restore takes two snapshots of review with a file between them, wrecks review, restores the
// first and starts it. The file is gone, sshd answers, and the host's plan is empty.
func restore(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	in := func(args ...string) []string { return append([]string{"incus", "exec", "review", "--"}, args...) }
	long := func(args ...string) error { return e2e.Cmd{Args: args, Bound: restoreBound}.Run(ctx).Exits(0) }
	e2e.Cleanup(t, e2e.Bound, func(ctx context.Context) {
		_ = e2e.Run(ctx, "incus", "snapshot", "delete", "review", "first")
		_ = e2e.Run(ctx, "incus", "snapshot", "delete", "review", "second")
	})
	e2e.Fatal(t, long("incus", "snapshot", "create", "review", "first"))
	e2e.Fatal(t, e2e.Run(ctx, in("touch", "/root/after-first")...).Exits(0))
	e2e.Fatal(t, long("incus", "snapshot", "create", "review", "second"))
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
	e2e.Must(t, "6 a snapshot older than the latest restores a wrecked guest", func(ctx context.Context) error {
		_ = e2e.Run(ctx, in("rm", "-rf", "/usr/lib/systemd")...)
		for _, args := range [][]string{
			{"incus", "stop", "--force", "review"},
			{"incus", "snapshot", "restore", "review", "first"},
			{"incus", "start", "review"},
		} {
			if err := long(args...); err != nil {
				return err
			}
		}
		if err := e2e.Poll(ctx, restoreBound, e2e.Step, sshAnswers); err != nil {
			return err
		}
		if err := e2e.Run(ctx, in("test", "-e", "/root/after-first")...).Refused(); err != nil {
			return fmt.Errorf("the restored review holds /root/after-first: %w", err)
		}
		return plan(0)(ctx)
	})
}

// sshAnswers holds where review's sshd sends its banner.
func sshAnswers(context.Context) error {
	got, err := greeting(reviewSSH)
	if err != nil {
		return err
	}
	return e2e.Equal(got, "SSH-")
}
