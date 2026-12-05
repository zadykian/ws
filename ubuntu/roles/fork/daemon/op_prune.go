package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// pruneBound bounds a prune: the removals of every fork stopped past keep.
const pruneBound = 30 * time.Minute

// pruneOp is prune, root's alone, which a daily timer runs.
func pruneOp() Operation {
	return Handle(wire.OpPrune, OnRoot, nil, func(c *Call, _ struct{}) (any, error) {
		ctx, cancel := context.WithTimeout(c.Ctx, pruneBound)
		defer cancel()
		return c.Svc.Prune(ctx)
	})
}

// Prune removes each fork that the service stopped longer than WS_FORKS keep ago, whose stop found
// it clean and that holds no fork. It starts no fork: one stopped outside the service, or whose
// stop found work, stays, and the reply names it. A fork that holds forks waits for them to go.
func (s *Service) Prune(ctx context.Context) (wire.PruneReply, error) {
	reply := wire.PruneReply{Removed: []string{}}
	s.reader.Invalidate()
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return reply, err
	}
	var errs []error
	for _, name := range slices.Backward(tree.Forks()) {
		if n, _ := tree.Node(name); !s.pastKeep(n) {
			continue
		}
		err := s.holdSubtree(ctx, name, func(tree *Tree, names []string) error {
			n, held := tree.Node(name)
			if !held || len(names) > 1 || !s.pastKeep(n) {
				return nil
			}
			if g := kept(n.State); !g.Clean {
				reply.Kept = append(reply.Kept, wire.Work{Name: name, Unchecked: g.Unchecked, Fault: g.Fault, Repos: g.Repos})
				return nil
			}
			removed, err := s.removeAll(ctx, names)
			reply.Removed = append(reply.Removed, removed...)
			return err
		})
		// A fork that fails, or that a create's room holds, keeps none after it from the prune.
		if err != nil && !errors.Is(err, errNotFound) {
			errs = append(errs, fmt.Errorf("prune %s: %w", name, err))
		}
	}
	return reply, errors.Join(errs...)
}

// pastKeep reports whether the fork is stopped, and was stopped longer than WS_FORKS keep ago. A
// fork that the service never stopped counts from its birth.
func (s *Service) pastKeep(n Node) bool {
	since := n.State.Stopped
	if since.IsZero() {
		since = n.State.Born
	}
	return n.Status != "Running" && !since.IsZero() && s.Now().Sub(since) > s.Limits().Keep
}
