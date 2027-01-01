package guestremoval

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/zadykian/ws/ubuntu/handles"
	"github.com/zadykian/ws/ubuntu/roles/fork/client"
	"github.com/zadykian/ws/ubuntu/roles/fork/daemon"
	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
	"github.com/zadykian/ws/ubuntu/roles/incus"
)

// Forks is what a removal asks of the host's fork service, on root's socket.
type Forks interface {
	// Reload reads the guests' directories again, so that a removed guest's listener goes.
	Reload(ctx context.Context) error
	// List lists every fork of every guest.
	List(ctx context.Context) ([]wire.Entry, error)
	// Remove removes a fork, or with Check names the forks that run a command or hold work.
	Remove(ctx context.Context, req wire.RemoveRequest) (wire.RemoveReply, error)
}

// subtree is what a guest's removal takes of its forks: whether the service answered, and every
// fork it takes. commands counts those that run a command, and guarded holds those with work.
type subtree struct {
	listed   bool
	all      []string
	commands map[string]int
	guarded  []wire.Work
}

// subtreeOf asks the fork service for the guest's forks, and checks each of its own forks' subtree.
// A service that does not answer fails where Incus holds a fork of the guest, so that no fork
// outlives its guest. A guest's forks are instances apart from it, so a guest that is stopped or
// broken holds them all the same.
func subtreeOf(ctx context.Context, forks Forks, held []incus.Instance, name string) (subtree, error) {
	sub := subtree{commands: map[string]int{}}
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
		if client.Gone(err) {
			continue
		}
		if err != nil {
			return sub, fmt.Errorf("check the forks of %s: %w", e.Name, err)
		}
		sub.all = append(sub.all, check.Forks...)
		maps.Copy(sub.commands, check.Commands)
		sub.guarded = append(sub.guarded, check.Guarded...)
	}
	return sub, nil
}

// String names the forks, the work that they hold and the commands that run in them.
func (sub subtree) String() string {
	forks := "its forks " + strings.Join(sub.all, ", ")
	if len(sub.guarded) == 0 {
		forks += ", none of which holds work"
	} else {
		forks += ", whose work goes too: " + daemon.DescribeWork(sub.guarded)
	}
	if len(sub.commands) > 0 {
		forks += "; " + daemon.DescribeCommands(sub.all, sub.commands)
	}
	return forks
}

// removeForks removes each fork of the guest with its subtree, whatever it runs and holds, as the
// person said yes to them all. It lists them anew, as the guest runs on and may have made one since
// the list that the question named. A fork that went meanwhile is no fault, and one that fails
// stops no other, as after the guest each one that stays waits for a rerun.
func (r Removal) removeForks(ctx context.Context, say func(string)) error {
	if !r.forks.listed {
		return nil
	}
	entries, err := r.host.Forks.List(ctx)
	if err != nil {
		return fmt.Errorf("list the forks of %s: %w", r.name, err)
	}
	var errs []error
	for _, e := range entries {
		if e.Parent != r.name {
			continue
		}
		reply, err := r.host.Forks.Remove(ctx, wire.RemoveRequest{Name: e.Name, Tree: true, Force: true})
		for _, f := range reply.Forks {
			say("removed the fork " + f)
		}
		if err != nil && !client.Gone(err) {
			errs = append(errs, fmt.Errorf("remove the fork %s with its forks: %w", e.Name, err))
		}
	}
	return errors.Join(errs...)
}
