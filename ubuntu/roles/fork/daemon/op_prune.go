package daemon

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/zadykian/ws/ubuntu/roles/fork/wire"
)

// pruneBound bounds a prune: the removals of every fork stopped past keep.
const pruneBound = 30 * time.Minute

// pruneOp is prune, root's alone, which a daily timer runs. Prune reads its own tree, so the
// dispatcher reads none.
func pruneOp() Operation {
	op := Handle(wire.OpPrune, OnRoot, nil, func(c *Call, _ struct{}) (any, error) {
		ctx, cancel := context.WithTimeout(c.Ctx, pruneBound)
		defer cancel()
		return c.Svc.Prune(ctx)
	})
	op.needsTree = false
	return op
}

// Prune removes each fork that the service stopped longer than WS_FORKS keep ago, whose stop found
// it clean and that holds no fork. It starts no fork: one stopped outside the service, or whose
// stop found work, stays, and the reply names it. A fork that holds forks waits for them to go.
func (s *Service) Prune(ctx context.Context) (wire.PruneReply, error) {
	reply := wire.PruneReply{Removed: []string{}}
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		return reply, err
	}
	var failed []string
	for _, name := range slices.Backward(tree.Forks()) {
		if n, _ := tree.Node(name); !s.pastKeep(n) {
			continue
		}
		err := s.holdSubtree(ctx, name, func(tree *Tree, names []string) error {
			n, held := tree.Node(name)
			if !held || len(names) > 1 || !s.pastKeep(n) {
				return nil
			}
			g := kept(n.State)
			// Incus stamps each start: one past the answer ran outside the service, which stamped none.
			if g.Clean && n.LastUsed.After(g.At) {
				g = unchecked(g.At, "it started outside the service since its last check")
			}
			if !g.Clean {
				reply.Kept = append(reply.Kept, workOf(name, g))
				return nil
			}
			removed, err := s.removeAll(ctx, names)
			reply.Removed = append(reply.Removed, removed...)
			return err
		})
		// A fork that fails, or that a create's room holds, keeps none after it from the prune.
		if err != nil && !errors.Is(err, errNotFound) {
			s.Log(fmt.Sprintf("fork: prune %s: %v", name, err))
			failed = append(failed, name)
		}
	}
	if len(failed) == 0 {
		return reply, nil
	}
	// A failure carries no reply, so it names the forks gone, and the journal each cause.
	gone := ""
	if len(reply.Removed) > 0 {
		gone = "removed " + strings.Join(reply.Removed, ", ") + ", then "
	}
	return reply, fail("internal", wire.ExitSoftware, "%sthe prune failed at %s: its journal says why", gone, strings.Join(failed, ", "))
}

// pastKeep reports whether the fork is stopped, and was stopped longer than WS_FORKS keep ago. A
// fork that the service never stopped counts from its birth. A keep of 0 or less, as a span past a
// duration's range loads, keeps each fork, as one who writes it means forever.
func (s *Service) pastKeep(n Node) bool {
	since, keep := n.State.Stopped, s.Limits().Keep
	if since.IsZero() {
		since = n.State.Born
	}
	return keep > 0 && n.Status != "Running" && !since.IsZero() && s.Now().Sub(since) > keep
}
