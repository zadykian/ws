package daemon

import (
	"context"
	"fmt"
	"sync"
)

// reconcileParts runs each part's Reconcile over a fresh tree, and logs what fails.
func (s *Service) reconcileParts(ctx context.Context) {
	tree, err := s.reader.Tree(ctx)
	if err != nil {
		s.Log(fmt.Sprintf("fork: the parts do not reconcile, as the tree does not read: %v", err))
		return
	}
	for _, p := range s.Parts {
		if p.Reconcile == nil {
			continue
		}
		if err := p.Reconcile(ctx, tree); err != nil {
			s.Log(fmt.Sprintf("fork: %s does not reconcile: %v", p.Name, err))
		}
	}
}

// later is the reconcile that reconcileLater runs, and whether a call owes one more after it, as
// the one that runs may have read the tree before the call's change.
type later struct {
	mu            sync.Mutex
	running, owed bool
}

// reconcileLater runs the parts' reconcile on a goroutine of the service's, one at a time. A push
// waits on a running fork's lock, which would hold up the caller, the stream of events, and the
// deletes of a prune so run two reconciles at most.
func (s *Service) reconcileLater(ctx context.Context) {
	l := &s.later
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.running {
		l.owed = true
		return
	}
	l.running = true
	s.wg.Go(func() {
		for again := true; again; {
			s.reconcileParts(ctx)
			l.mu.Lock()
			again = l.owed && ctx.Err() == nil
			l.running, l.owed = again, false
			l.mu.Unlock()
		}
	})
}
