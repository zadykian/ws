package host

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/zadykian/ws/internal/e2e"
)

// command runs a command with a call's bound: e2e.Run in a case, and a stand-in in a test of the
// steps alone.
type command func(ctx context.Context, args ...string) e2e.Result

// step is a case that a function gives, with its name. A probe only reads, so its failure lets the
// steps after it run.
type step struct {
	name  string
	probe bool
	call  func(context.Context) error
}

// snapshotSteps gives the cases that make a snapshot of main, check that no snapshot holds the
// volume, a custom volume of the pool ws on the dataset, and delete it. With root, a ZFS dataset,
// they check first that the snapshot holds it.
func snapshotSteps(run command, volume, dataset, snapshot, root string) []step {
	steps := []step{{"a snapshot of main is made", false, func(ctx context.Context) error {
		return run(ctx, "incus", "snapshot", "create", "main", snapshot).Exits(0)
	}}}
	if root != "" {
		steps = append(steps, step{"the snapshot holds the root", true, func(ctx context.Context) error {
			return run(ctx, "zfs", "list", "-H", root+"@snapshot-"+snapshot).Exits(0)
		}})
	}
	return append(steps, step{"no snapshot holds the volume", true, func(ctx context.Context) error {
		// Incus and ZFS each list the volume's snapshots, and print nothing for none.
		listed := run(ctx, "incus", "storage", "volume", "snapshot", "list", "ws", volume, "--format", "csv")
		if err := listed.Exits(0); err != nil {
			return err
		}
		held := run(ctx, "zfs", "list", "-H", "-t", "snapshot", "-r", dataset)
		if err := held.Exits(0); err != nil {
			return err
		}
		if err := e2e.Equal(listed.Stdout+held.Stdout, ""); err != nil {
			return fmt.Errorf("the snapshots of %s and %s: %w", volume, dataset, err)
		}
		return nil
	}}, step{"the snapshot is deleted", false, func(ctx context.Context) error {
		return run(ctx, "incus", "snapshot", "delete", "main", snapshot).Exits(0)
	}})
}

// The cases of case-checks-test.sh's snapshot_leaves_out, on stand-ins for incus and zfs: incus
// lists the snapshots in held, and zfs fails on a snapshot's name. A failed probe lets the steps
// after it run, so the snapshot is deleted where the shell's must stopped before it.
func TestSnapshotSteps(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, held, root string
		calls            []string
		failed           string
	}{
		{"a snapshot that leaves the volume out is made, checked and deleted", "", "", []string{
			"incus snapshot create main snap", "incus storage volume snapshot list ws vol --format csv",
			"zfs list -H -t snapshot -r ds", "incus snapshot delete main snap"}, ""},
		{"a snapshot that holds the volume fails the case", "vol/snap", "", []string{
			"incus snapshot create main snap", "incus storage volume snapshot list ws vol --format csv",
			"zfs list -H -t snapshot -r ds", "incus snapshot delete main snap"}, "no snapshot holds the volume"},
		{"a root that the snapshot lacks fails the case", "", "root", []string{
			"incus snapshot create main snap", "zfs list -H root@snapshot-snap",
			"incus storage volume snapshot list ws vol --format csv", "zfs list -H -t snapshot -r ds",
			"incus snapshot delete main snap"}, "the snapshot holds the root"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var calls []string
			run := func(_ context.Context, args ...string) e2e.Result {
				line := strings.Join(args, " ")
				calls = append(calls, line)
				switch {
				case strings.HasPrefix(line, "incus storage volume snapshot list"):
					return e2e.Result{Args: args, Stdout: c.held}
				case args[0] == "zfs" && strings.Contains(line, "@"):
					return e2e.Result{Args: args, Code: 1}
				}
				return e2e.Result{Args: args}
			}
			failed := ""
			for _, s := range snapshotSteps(run, "vol", "ds", "snap", c.root) {
				if s.call(t.Context()) == nil {
					continue
				}
				if failed == "" {
					failed = s.name
				}
				if !s.probe {
					break
				}
			}
			if err := e2e.Equal(strings.Join(calls, "\n"), strings.Join(c.calls, "\n")); err != nil {
				t.Errorf("calls: %v", err)
			}
			if err := e2e.Equal(failed, c.failed); err != nil {
				t.Errorf("the case that failed: %v", err)
			}
		})
	}
}
