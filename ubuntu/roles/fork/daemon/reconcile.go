package daemon

import (
	"context"
	"fmt"
)

// reconcileParts runs each part's Reconcile over a fresh tree, and logs what fails.
func (s *Service) reconcileParts(ctx context.Context) {
	s.reader.Invalidate()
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
