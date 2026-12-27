package host

import (
	"context"
	"fmt"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/zadykian/ws/internal/e2e"
)

// The calls and probes that the fork cases share. A call runs with the harness's bound of a
// minute, so that a service that hangs fails its case. A call that starts a fork runs with boot's.

// boot bounds a call that starts a fork, whose boot and cloud-init take longer than a call.
const boot = 900 * time.Second

// ws is the machine's ws, in the host and in each guest.
const ws = "/usr/local/bin/ws"

// booted runs a command with boot's bound.
func booted(ctx context.Context, args ...string) e2e.Result {
	return e2e.Cmd{Args: args, Bound: boot}.Run(ctx)
}

// inMain gives the arguments that run a command in main.
func inMain(args ...string) []string {
	return append([]string{"incus", "exec", "main", "--"}, args...)
}

// guestFork runs ws's fork command in main.
func guestFork(ctx context.Context, args ...string) e2e.Result {
	return e2e.Run(ctx, inMain(append([]string{ws, "ubuntu", "guest", "fork"}, args...)...)...)
}

// hostForks runs ws's forks command on the host.
func hostForks(ctx context.Context, args ...string) e2e.Result {
	return e2e.Run(ctx, append([]string{ws, "ubuntu", "host", "forks"}, args...)...)
}

// hostPlan holds where the host's plan exits 0, as it does where nothing is to do. It runs the tree
// in place, as the host's cases do: the tree's build names no release for setup to fetch.
func hostPlan(ctx context.Context) error {
	return e2e.Run(ctx, ws, "ubuntu", "host", "setup", "--in-place", "--plan").Exits(0)
}

// rootPath is the PATH of a command that runs as root with no session's env, as a probe of Rex's:
// Rex finds root's socket by the uid.
const rootPath = "PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// inAt gives the arguments that run a command as root in the instance, with no session's env.
func inAt(at string, args ...string) []string {
	return append([]string{"incus", "exec", at, "--", "env", "-i", "HOME=/root", rootPath}, args...)
}

// rexMain runs rex in main as root with no session's env.
func rexMain(ctx context.Context, args ...string) e2e.Result {
	return e2e.Run(ctx, inAt("main", append([]string{"rex"}, args...)...)...)
}

// ran is a case whose command exits 0 within a call's bound.
func ran(args ...string) func(context.Context) error {
	return func(ctx context.Context) error { return e2e.Run(ctx, args...).Exits(0) }
}

// booting is a case whose command exits 0 within boot's bound.
func booting(args ...string) func(context.Context) error {
	return func(ctx context.Context) error { return booted(ctx, args...).Exits(0) }
}

// hostNames is a case whose host names a piece of work by a line that want matches whole, and exits 1
// for it.
func hostNames(want string) func(context.Context) error {
	line := regexp.MustCompile("(?m)^" + want + "$")
	return func(ctx context.Context) error {
		r := e2e.Run(ctx, ws, "ubuntu", "host", "work")
		if err := r.Exits(1); err != nil {
			return err
		}
		if !line.MatchString(r.Stdout) {
			return fmt.Errorf("got the host's work %q, want a line %s", r.Text(), line)
		}
		return nil
	}
}

// empty is a case whose command exits 0 and prints nothing. A list that fails prints nothing too, so
// it fails.
func empty(args ...string) func(context.Context) error {
	return func(ctx context.Context) error { return e2e.Run(ctx, args...).Empty() }
}

// printing is a case whose command exits 0 and prints want.
func printing(want string, args ...string) func(context.Context) error {
	return func(ctx context.Context) error { return prints(ctx, want, args...) }
}

// prints holds where the command exits 0 and prints want, less its trailing newlines.
func prints(ctx context.Context, want string, args ...string) error {
	return printed(e2e.Run(ctx, args...), want)
}

// printed holds where the command of r exited 0 and printed want, less its trailing newlines.
func printed(r e2e.Result, want string) error {
	if err := r.Exits(0); err != nil {
		return err
	}
	if err := e2e.Equal(r.Text(), want); err != nil {
		return fmt.Errorf("%s: %w", strings.Join(r.Args, " "), err)
	}
	return nil
}

// text gives the command's output where it exits 0.
func text(ctx context.Context, args ...string) (string, error) {
	r := e2e.Run(ctx, args...)
	return r.Text(), r.Exits(0)
}

// deviceIs holds where each key of the instance's device has the value beside it.
func deviceIs(ctx context.Context, at, device string, pairs ...string) error {
	for i := 0; i+1 < len(pairs); i += 2 {
		if err := prints(ctx, pairs[i+1], "incus", "config", "device", "get", at, device, pairs[i]); err != nil {
			return err
		}
	}
	return nil
}

// devices is a case of deviceIs.
func devices(at, device string, pairs ...string) func(context.Context) error {
	return func(ctx context.Context) error { return deviceIs(ctx, at, device, pairs...) }
}

// forks gives main's list of forks, a line a fork: its name, its parent and its label.
func forks(ctx context.Context) ([][]string, error) {
	r := guestFork(ctx, "list")
	if err := r.Exits(0); err != nil {
		return nil, err
	}
	var rows [][]string
	for line := range strings.Lines(r.Stdout) {
		rows = append(rows, strings.Fields(line))
	}
	return rows, nil
}

// mainLists holds where main lists n forks.
func mainLists(ctx context.Context, n int) error {
	rows, err := forks(ctx)
	if err != nil {
		return err
	}
	if err := e2e.Equal(len(rows), n); err != nil {
		return fmt.Errorf("main's forks: %w", err)
	}
	return nil
}

// column gives the first field of each of main's forks whose field at is want, a line each.
func column(ctx context.Context, at int, want string) (string, error) {
	rows, err := forks(ctx)
	if err != nil {
		return "", err
	}
	var names []string
	for _, row := range rows {
		if len(row) > at && row[at] == want {
			names = append(names, row[0])
		}
	}
	return strings.Join(names, "\n"), nil
}

// labelled gives the name of main's fork that holds the label.
func labelled(ctx context.Context, label string) (string, error) {
	return column(ctx, 2, label)
}

// childOf gives the names of main's forks whose parent is the fork name.
func childOf(ctx context.Context, name string) (string, error) {
	return column(ctx, 1, name)
}

// dropping drops main's forks of the labels as the scripted case ends.
func dropping(t *testing.T, labels ...string) {
	t.Helper()
	e2e.Cleanup(t, time.Duration(len(labels))*(boot+5*time.Minute), func(ctx context.Context) {
		drop(ctx, labels...)
	})
}

// drop removes main's fork of each label, with its subtree and its work, through the service, or by
// Incus where that fails. A fork that is stopped is not started for it.
func drop(ctx context.Context, labels ...string) {
	for _, label := range labels {
		name, err := labelled(ctx, label)
		if err != nil || name == "" {
			continue
		}
		if booted(ctx, inMain(ws, "ubuntu", "guest", "fork", "remove", "--force", "--tree", name)...).Exits(0) != nil {
			rows, _ := forks(ctx)
			purge(ctx, name, rows)
		}
	}
}

// purge deletes the fork name by Incus after its forks, the deepest first, by the parents of main's
// list. Incus deletes no fork's forks with it.
func purge(ctx context.Context, name string, rows [][]string) {
	for _, row := range rows {
		if len(row) > 1 && row[1] == name {
			purge(ctx, row[0], rows)
		}
	}
	e2e.Run(ctx, "incus", "delete", "--force", name)
}
