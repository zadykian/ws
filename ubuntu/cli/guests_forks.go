package cli

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/zadykian/ws/engine/core/effect"
	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/daemon"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/incus"
)

// guestForks is what guests remove asks of the host's fork service, on root's socket.
type guestForks interface {
	// Reload reads the guests' directories again, so that a removed guest's listener goes.
	Reload(ctx context.Context) error
	// List lists every fork of every guest.
	List(ctx context.Context) ([]wire.Entry, error)
	// Remove removes a fork, or with Check names the forks that hold work.
	Remove(ctx context.Context, req wire.RemoveRequest) (wire.RemoveReply, error)
}

// rootForks is the host's fork service, as root asks it.
type rootForks struct{}

func (rootForks) Reload(ctx context.Context) error {
	_, err := client.Reload(ctx, daemon.RootSocket, false)
	return err
}

func (rootForks) List(ctx context.Context) ([]wire.Entry, error) {
	return client.List(ctx, daemon.RootSocket)
}

func (rootForks) Remove(ctx context.Context, req wire.RemoveRequest) (wire.RemoveReply, error) {
	return client.Remove(ctx, daemon.RootSocket, req)
}

// guestSubtree is what a guest's removal takes of its forks, as the question names them: whether
// the service answered, every fork it takes, and those that hold work.
type guestSubtree struct {
	listed  bool
	all     []string
	guarded []wire.Work
}

// subtreeOf asks the fork service for the guest's forks, and checks each of its own forks' subtree.
// A service that does not answer fails where Incus holds a fork of the guest, so that no fork
// outlives its guest. A guest's forks are instances apart from it, so a guest that is stopped or
// broken holds them all the same.
func subtreeOf(ctx context.Context, forks guestForks, held []incus.Instance, name string) (guestSubtree, error) {
	var sub guestSubtree
	entries, err := forks.List(ctx)
	if err != nil {
		if slices.ContainsFunc(held, func(i incus.Instance) bool { return i.Config[handles.ParentKey] == name }) {
			return sub, fmt.Errorf("forks of %s stay in Incus, and the fork service that removes them does not answer: %w", name, err)
		}
		return sub, nil
	}
	sub.listed = true
	for _, e := range entries {
		if e.Parent != name {
			continue
		}
		check, err := forks.Remove(ctx, wire.RemoveRequest{Name: e.Name, Tree: true, Check: true})
		if goneFork(err) {
			continue
		}
		if err != nil {
			return sub, fmt.Errorf("check the forks of %s: %w", e.Name, err)
		}
		sub.all = append(sub.all, check.Forks...)
		sub.guarded = append(sub.guarded, check.Guarded...)
	}
	return sub, nil
}

// question is the subtree's part of the question that remove asks, after lead, or "" for a guest
// with no fork.
func (sub guestSubtree) question(lead string) string {
	if len(sub.all) == 0 {
		return ""
	}
	q := lead + strings.Join(sub.all, ", ")
	if len(sub.guarded) == 0 {
		return q + ", none of which holds work"
	}
	return q + ", whose work goes too: " + daemon.DescribeWork(sub.guarded)
}

// remove removes each fork of the guest name with its subtree, whatever work it holds, as the
// person said yes to them all. It lists them anew, as the guest runs on and may have made one since
// the list that the question named. A fork that went meanwhile is no fault, and one that fails
// stops no other, as after the guest each one that stays waits for a rerun.
func (sub guestSubtree) remove(ctx context.Context, forks guestForks, name string, say func(string)) error {
	if !sub.listed {
		return nil
	}
	entries, err := forks.List(ctx)
	if err != nil {
		return fmt.Errorf("list the forks of %s: %w", name, err)
	}
	var errs []error
	for _, e := range entries {
		if e.Parent != name {
			continue
		}
		reply, err := forks.Remove(ctx, wire.RemoveRequest{Name: e.Name, Tree: true, Force: true})
		for _, f := range reply.Forks {
			say("removed the fork " + f)
		}
		if err != nil && !goneFork(err) {
			errs = append(errs, fmt.Errorf("remove the fork %s with its forks: %w", e.Name, err))
		}
	}
	return errors.Join(errs...)
}

// goneFork tells a fork that went since the list, as the guest runs on: no fault of the removal.
func goneFork(err error) bool {
	var fail *client.Error
	return errors.As(err, &fail) && fail.Fail.Code == wire.CodeNotFound
}

// removeLeft removes the forks of a guest that is gone, which a sweep after it failed to remove, so
// that a rerun mends what the first left. Its shared volumes go after them, as a guest of the same
// name would take them whole. A name that Incus holds is no such guest.
func removeLeft(c *cobra.Command, m effect.Machine, forks guestForks, held []incus.Instance, name string) error {
	notGuest := fmt.Errorf("no guest of ws's named %s in Incus", name)
	if slices.ContainsFunc(held, func(i incus.Instance) bool { return i.Name == name }) {
		return notGuest
	}
	sub, err := subtreeOf(c.Context(), forks, held, name)
	if err != nil {
		return err
	}
	vols, err := incus.CustomVolumes(c.Context(), m)
	if err != nil {
		return err
	}
	var left, named []string
	for _, v := range []struct{ vol, what string }{
		{handles.ClaudeVolume(name), "claude volume"}, {handles.HistoryVolume(name), "history volume"},
	} {
		if slices.Contains(vols, v.vol) {
			left, named = append(left, v.vol), append(named, "its "+v.what+" "+v.vol)
		}
	}
	if len(sub.all) == 0 && len(left) == 0 {
		return notGuest
	}
	what := sub.question("its forks ")
	if len(left) > 0 {
		what = strings.Join(named, ", ") + sub.question(", and its forks ")
	}
	if err := askYes(c, bufio.NewReader(c.InOrStdin()), "Remove what the deleted guest "+name+" left: "+what, "what "+name+" left stays"); err != nil {
		return err
	}
	say := func(line string) { _, _ = fmt.Fprintln(c.OutOrStdout(), line) }
	if err := sub.remove(c.Context(), forks, name, say); err != nil {
		return err
	}
	var errs []error
	for i, vol := range left {
		if err := incus.DeleteVolume(c.Context(), m, vol); err != nil {
			errs = append(errs, err)
			continue
		}
		say("deleted " + named[i])
	}
	return errors.Join(errs...)
}
