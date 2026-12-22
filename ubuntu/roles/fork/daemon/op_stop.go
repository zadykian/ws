package daemon

import (
	"context"
	"fmt"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// stopOpBound bounds a stop: the count of the scopes, the guard's check and incus stop.
const stopOpBound = 10 * time.Minute

// stopOp is stop: a fork below the caller. A command of an exec that still runs there refuses it,
// unless Force. A stopped fork is left alone.
func stopOp() Operation {
	return Handle(wire.OpStop, OnSubtree, func(a *wire.StopRequest) []*string { return []*string{&a.Name} },
		func(c *Call, args wire.StopRequest) (any, error) {
			// The stop runs past the client's end, as one cut after incus stop would keep no answer.
			// A detached context keeps no bound of Within, so the stop holds its own.
			ctx, cancel := context.WithTimeout(context.WithoutCancel(c.Ctx), stopOpBound)
			defer cancel()
			return c.Svc.StopFork(ctx, args)
		})
}

// StopFork stops the fork under its lock, so that no exec starts it meanwhile, and returns it as
// list shows it. A scope that lives, or an exec that a client holds open, refuses it unless Force.
func (s *Service) StopFork(ctx context.Context, args wire.StopRequest) (wire.Entry, error) {
	unlock := s.forkLocks.Lock(args.Name)
	defer unlock()
	n, tree, err := s.liveNode(ctx, args.Name)
	if err != nil {
		return wire.Entry{}, err
	}
	if n.Status != "Running" {
		return entryOf(tree, args.Name), nil
	}
	if !args.Force {
		scopes, err := s.ActiveScopes(ctx, args.Name)
		if err != nil {
			return wire.Entry{}, fmt.Errorf("count the commands of %s: %w. Pass --force to stop it all the same", args.Name, err)
		}
		if running := max(scopes, s.OpenExecs(args.Name)); running > 0 {
			return wire.Entry{}, fail("busy", wire.ExitRunning, "%s runs %d commands of fork exec or fork run, which its stop ends", args.Name, running)
		}
	}
	if err := s.Stop(ctx, nodeFork(n)); err != nil {
		return wire.Entry{}, fmt.Errorf("stop %s: %w", args.Name, err)
	}
	return s.entryNow(ctx, args.Name)
}
