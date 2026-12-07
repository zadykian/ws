package cli

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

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
		if slices.ContainsFunc(held, func(i incus.Instance) bool { return i.Config[daemon.KeyParent] == name }) {
			return sub, fmt.Errorf("the fork service, which removes the forks of %s first, does not answer, and Incus holds some: %w", name, err)
		}
		return sub, nil
	}
	sub.listed = true
	for _, e := range entries {
		if e.Parent != name {
			continue
		}
		check, err := forks.Remove(ctx, wire.RemoveRequest{Name: e.Name, Tree: true, Check: true})
		if err != nil {
			return sub, fmt.Errorf("check the forks of %s: %w", e.Name, err)
		}
		sub.all = append(sub.all, check.Forks...)
		sub.guarded = append(sub.guarded, check.Guarded...)
	}
	return sub, nil
}

// question is the subtree's part of the question that remove asks, or "" for a guest with no fork.
func (sub guestSubtree) question() string {
	if len(sub.all) == 0 {
		return ""
	}
	q := ", and its forks " + strings.Join(sub.all, ", ")
	if len(sub.guarded) == 0 {
		return q + ", none of which holds work"
	}
	var work []string
	for _, w := range sub.guarded {
		if w.Unchecked {
			work = append(work, w.Name+" unchecked")
			continue
		}
		var repos []string
		for _, r := range w.Repos {
			repos = append(repos, r.Path)
		}
		work = append(work, w.Name+" in "+strings.Join(repos, ", "))
	}
	return q + ", whose work goes too: " + strings.Join(work, "; ")
}

// remove removes each fork of the guest name with its subtree, whatever work it holds, as the
// person said yes to them all. It lists them anew, as the guest runs on and may have made one since
// the list that the question named. A fork that went meanwhile is no fault.
func (sub guestSubtree) remove(ctx context.Context, forks guestForks, name string, say func(string)) error {
	if !sub.listed {
		return nil
	}
	entries, err := forks.List(ctx)
	if err != nil {
		return fmt.Errorf("list the forks of %s: %w", name, err)
	}
	for _, e := range entries {
		if e.Parent != name {
			continue
		}
		reply, err := forks.Remove(ctx, wire.RemoveRequest{Name: e.Name, Tree: true, Force: true})
		for _, f := range reply.Forks {
			say("removed the fork " + f)
		}
		var gone *client.Error
		if err != nil && (!errors.As(err, &gone) || gone.Fail.Code != wire.CodeNotFound) {
			return fmt.Errorf("remove the fork %s with its forks: %w", e.Name, err)
		}
	}
	return nil
}
